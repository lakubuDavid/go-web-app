package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

const workflowJobName = "__workflow.run"

var (
	ErrDisabled      = errors.New("jobs: disabled")
	ErrAlreadyRun    = errors.New("jobs: already running")
	ErrNoHandler     = errors.New("jobs: no handler registered")
	ErrReservedName  = errors.New("jobs: reserved job name")
	ErrDuplicateName = errors.New("jobs: name already registered")
	ErrWorkflowGone  = errors.New("jobs: workflow not found")
)

// Job is the metadata passed to a handler.
type Job struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Payload    json.RawMessage `json:"payload"`
	Attempts   int             `json:"attempts"`
	MaxRetries int             `json:"maxRetries"`
	WorkflowID string          `json:"workflowId,omitempty"`
	CreatedAt  time.Time       `json:"createdAt"`
}

// Handler processes one job. Returning an error schedules a retry with
// exponential backoff until MaxRetries is exhausted, then moves the job to the
// dead-letter list.
type Handler func(ctx context.Context, job Job) error

// EnqueueOption customizes one enqueued job.
type EnqueueOption func(*enqueueOptions)

type enqueueOptions struct {
	maxRetries *int
	delay      time.Duration
	workflowID string
}

// WithMaxRetries overrides the queue default for one job.
func WithMaxRetries(n int) EnqueueOption {
	return func(o *enqueueOptions) { o.maxRetries = &n }
}

// WithDelay schedules the job to become visible after d.
func WithDelay(d time.Duration) EnqueueOption {
	return func(o *enqueueOptions) { o.delay = d }
}

// WithWorkflowID attaches a workflow identifier to one job.
func WithWorkflowID(id string) EnqueueOption {
	return func(o *enqueueOptions) { o.workflowID = id }
}

// Service is the Redis-backed job queue and workflow engine.
type Service struct {
	cfg    Config
	log    *slog.Logger
	rdb    *redis.Client
	prefix string

	handlersMu sync.RWMutex
	handlers   map[string]Handler

	workflowsMu sync.RWMutex
	workflows   map[string]Workflow

	running atomic.Bool
}

// New validates cfg and creates the Redis client when jobs are enabled.
func New(cfg Config, log *slog.Logger) (*Service, error) {
	cfg.normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	svc := &Service{
		cfg:       cfg,
		log:       log,
		handlers:  map[string]Handler{},
		workflows: map[string]Workflow{},
	}
	if !cfg.Enabled {
		return svc, nil
	}
	opts, err := redis.ParseURL(cfg.RedisURL)
	if err != nil {
		return nil, fmt.Errorf("jobs: parse redis url: %w", err)
	}
	svc.rdb = redis.NewClient(opts)
	svc.prefix = "jobs:" + cfg.Queue + ":"
	svc.handlers[workflowJobName] = svc.handleWorkflowRun
	return svc, nil
}

// Config returns the effective configuration.
func (s *Service) Config() Config {
	if s == nil {
		return Config{}
	}
	return s.cfg
}

// Enabled reports whether jobs are turned on.
func (s *Service) Enabled() bool { return s != nil && s.cfg.Enabled }

// Ping checks the Redis connection.
func (s *Service) Ping(ctx context.Context) error {
	if !s.Enabled() || s.rdb == nil {
		return ErrDisabled
	}
	return s.rdb.Ping(ctx).Err()
}

// Close releases the Redis client.
func (s *Service) Close() error {
	if s == nil || s.rdb == nil {
		return nil
	}
	return s.rdb.Close()
}

// Register binds a handler to a job name. It can be called while disabled so
// application wiring stays unconditional.
func (s *Service) Register(name string, handler Handler) error {
	if s == nil {
		return errors.New("jobs: nil service")
	}
	if name == "" {
		return errors.New("jobs: job name cannot be empty")
	}
	if name == workflowJobName {
		return ErrReservedName
	}
	if handler == nil {
		return errors.New("jobs: handler cannot be nil")
	}
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()
	if _, exists := s.handlers[name]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateName, name)
	}
	s.handlers[name] = handler
	return nil
}

func (s *Service) handler(name string) (Handler, bool) {
	s.handlersMu.RLock()
	defer s.handlersMu.RUnlock()
	h, ok := s.handlers[name]
	return h, ok
}

// Enqueue adds a job to the queue. When delay is positive it is placed in the
// delayed sorted set and promoted by the worker's poll loop.
func (s *Service) Enqueue(ctx context.Context, name string, payload any, opts ...EnqueueOption) (string, error) {
	if !s.Enabled() || s.rdb == nil {
		return "", ErrDisabled
	}
	if name == "" {
		return "", errors.New("jobs: job name cannot be empty")
	}
	data, err := marshalPayload(payload)
	if err != nil {
		return "", fmt.Errorf("jobs: marshal payload: %w", err)
	}
	options := enqueueOptions{delay: 0}
	for _, opt := range opts {
		opt(&options)
	}
	if options.delay < 0 {
		return "", errors.New("jobs: delay cannot be negative")
	}
	maxRetries := s.cfg.MaxRetries
	if options.maxRetries != nil {
		maxRetries = *options.maxRetries
	}
	if maxRetries < 0 {
		return "", errors.New("jobs: max retries cannot be negative")
	}

	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("jobs: generate id: %w", err)
	}
	now := time.Now().UTC()
	fields := map[string]any{
		"name":        name,
		"payload":     string(data),
		"max_retries": maxRetries,
		"attempts":    0,
		"created_at":  now.UnixMilli(),
	}
	if options.workflowID != "" {
		fields["workflow_id"] = options.workflowID
	}

	pipe := s.rdb.TxPipeline()
	pipe.HSet(ctx, s.key("job", id.String()), fields)
	if options.delay > 0 {
		pipe.ZAdd(ctx, s.key("delayed"), redis.Z{Score: float64(now.Add(options.delay).UnixMilli()), Member: id.String()})
	} else {
		pipe.LPush(ctx, s.key("ready"), id.String())
	}
	if _, err := pipe.Exec(ctx); err != nil {
		return "", fmt.Errorf("jobs: enqueue: %w", err)
	}
	return id.String(), nil
}

func marshalPayload(payload any) ([]byte, error) {
	switch v := payload.(type) {
	case nil:
		return []byte("null"), nil
	case json.RawMessage:
		if !json.Valid(v) {
			return nil, errors.New("invalid raw json payload")
		}
		return []byte(v), nil
	case []byte:
		if !json.Valid(v) {
			return nil, errors.New("invalid json payload")
		}
		return append([]byte(nil), v...), nil
	default:
		return json.Marshal(payload)
	}
}

func (s *Service) key(parts ...string) string {
	key := s.prefix
	for i, part := range parts {
		if i > 0 {
			key += ":"
		}
		key += part
	}
	return key
}
