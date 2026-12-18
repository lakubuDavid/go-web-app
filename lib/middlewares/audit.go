package middlewares

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

// AuditConfig configures the audit middleware. Sink is "log" (default) or
// "file" (JSON lines at File).
type AuditConfig struct {
	Enabled    bool
	Methods    []string
	Sink       string
	File       string
	TrustProxy bool
	Skip       func(*http.Request) bool
}

// DefaultAuditConfig audits every mutating request to the structured logger so
// it works without setup.
func DefaultAuditConfig() AuditConfig {
	return AuditConfig{
		Enabled: true,
		Methods: []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete},
		Sink:    "log",
	}
}

// AuditConfigFromEnv overlays AUDIT_* variables.
func AuditConfigFromEnv() (AuditConfig, error) {
	cfg := DefaultAuditConfig()
	var err error
	if v := os.Getenv("AUDIT_ENABLED"); v != "" {
		if cfg.Enabled, err = strconv.ParseBool(v); err != nil {
			return AuditConfig{}, fmt.Errorf("AUDIT_ENABLED: %w", err)
		}
	}
	if v := os.Getenv("AUDIT_TRUST_PROXY"); v != "" {
		if cfg.TrustProxy, err = strconv.ParseBool(v); err != nil {
			return AuditConfig{}, fmt.Errorf("AUDIT_TRUST_PROXY: %w", err)
		}
	}
	if v := os.Getenv("AUDIT_METHODS"); v != "" {
		cfg.Methods = splitEnvList(v)
	}
	if v := os.Getenv("AUDIT_SINK"); v != "" {
		cfg.Sink = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("AUDIT_FILE"); v != "" {
		cfg.File = v
	}
	return cfg, nil
}

// Validate rejects configurations that cannot run.
func (c AuditConfig) Validate() error {
	switch c.Sink {
	case "", "log", "file":
	default:
		return fmt.Errorf("middlewares: unknown audit sink %q", c.Sink)
	}
	if c.Sink == "file" && c.File == "" {
		return errors.New("middlewares: audit sink file requires a path")
	}
	for _, m := range c.Methods {
		switch m {
		case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions:
		default:
			return fmt.Errorf("middlewares: unknown audit method %q", m)
		}
	}
	return nil
}

// AuditEvent is one recorded action. Services and routes can record domain
// events by calling Auditor.Record directly.
type AuditEvent struct {
	Time       time.Time      `json:"time"`
	Action     string         `json:"action"`
	Outcome    string         `json:"outcome,omitempty"`
	Actor      string         `json:"actor,omitempty"`
	Role       string         `json:"role,omitempty"`
	RequestID  string         `json:"requestId,omitempty"`
	Method     string         `json:"method,omitempty"`
	Path       string         `json:"path,omitempty"`
	Status     int            `json:"status,omitempty"`
	IP         string         `json:"ip,omitempty"`
	DurationMs int64          `json:"durationMs,omitempty"`
	Detail     map[string]any `json:"detail,omitempty"`
}

// AuditSink receives audit events. A database or remote sink only has to
// implement this interface.
type AuditSink interface {
	Write(ctx context.Context, event AuditEvent) error
}

// LogAuditSink writes each event as one structured log line.
type LogAuditSink struct {
	Log *slog.Logger
}

// Write implements AuditSink.
func (s LogAuditSink) Write(_ context.Context, ev AuditEvent) error {
	log := s.Log
	if log == nil {
		log = slog.Default()
	}
	attrs := []any{
		"action", ev.Action,
		"outcome", ev.Outcome,
		"actor", ev.Actor,
		"role", ev.Role,
		"request_id", ev.RequestID,
		"method", ev.Method,
		"path", ev.Path,
		"status", ev.Status,
		"ip", ev.IP,
	}
	if ev.DurationMs > 0 {
		attrs = append(attrs, "duration_ms", ev.DurationMs)
	}
	if len(ev.Detail) > 0 {
		attrs = append(attrs, "detail", ev.Detail)
	}
	log.Info("audit", attrs...)
	return nil
}

// JSONLAuditSink writes newline-delimited JSON, safe for concurrent use.
type JSONLAuditSink struct {
	mu sync.Mutex
	w  io.Writer
}

// NewJSONLAuditSink wraps w.
func NewJSONLAuditSink(w io.Writer) *JSONLAuditSink {
	return &JSONLAuditSink{w: w}
}

// Write implements AuditSink.
func (s *JSONLAuditSink) Write(_ context.Context, ev AuditEvent) error {
	data, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err = s.w.Write(data)
	return err
}

// AuditorOption customizes an Auditor.
type AuditorOption func(*auditorOptions)

type auditorOptions struct {
	sink AuditSink
	now  func() time.Time
}

// WithAuditSink replaces the sink derived from AuditConfig.
func WithAuditSink(sink AuditSink) AuditorOption {
	return func(o *auditorOptions) { o.sink = sink }
}

// WithAuditClock replaces time.Now, for tests.
func WithAuditClock(now func() time.Time) AuditorOption {
	return func(o *auditorOptions) { o.now = now }
}

// Auditor validates once and fans events out to its sink.
type Auditor struct {
	cfg    AuditConfig
	sink   AuditSink
	log    *slog.Logger
	now    func() time.Time
	closer io.Closer
}

// NewAuditor builds the auditor and, for the file sink, opens the file in
// append mode with 0600 permissions.
func NewAuditor(cfg AuditConfig, log *slog.Logger, opts ...AuditorOption) (*Auditor, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	o := auditorOptions{now: time.Now}
	for _, opt := range opts {
		opt(&o)
	}

	a := &Auditor{cfg: cfg, log: log, now: o.now}
	if o.sink != nil {
		a.sink = o.sink
		return a, nil
	}
	switch cfg.Sink {
	case "file":
		f, err := os.OpenFile(cfg.File, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, fmt.Errorf("middlewares: open audit file: %w", err)
		}
		a.sink = NewJSONLAuditSink(f)
		a.closer = f
	default:
		a.sink = LogAuditSink{Log: log}
	}
	return a, nil
}

// Config returns the effective configuration.
func (a *Auditor) Config() AuditConfig { return a.cfg }

// Record fills context-derived fields and writes the event. Sink failures are
// returned and also logged so audit loss is never silent.
func (a *Auditor) Record(ctx context.Context, ev AuditEvent) error {
	if ev.Time.IsZero() {
		ev.Time = a.now().UTC()
	}
	if ev.RequestID == "" {
		ev.RequestID = RequestIDFromContext(ctx)
	}
	if p, ok := auth.PrincipalFromContext(ctx); ok {
		if ev.Actor == "" {
			ev.Actor = string(p.UserID)
		}
		if ev.Role == "" {
			ev.Role = p.Role
		}
	}
	if err := a.sink.Write(ctx, ev); err != nil {
		a.log.Error("middlewares: write audit event", "action", ev.Action, "error", err)
		return err
	}
	return nil
}

// Close releases the sink, if it owns a file.
func (a *Auditor) Close() error {
	if a == nil || a.closer == nil {
		return nil
	}
	return a.closer.Close()
}

// Audit records mutating requests after the handler completes. Combine it
// with RequestID and RequestLog from the same package.
func Audit(auditor *Auditor) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if auditor == nil || !auditor.cfg.Enabled {
			return next
		}
		cfg := auditor.cfg
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if (cfg.Skip != nil && cfg.Skip(r)) || !containsMethod(cfg.Methods, r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			ctx, captured := auth.CapturePrincipal(r.Context())
			r = r.WithContext(ctx)
			sw := &statusWriter{ResponseWriter: w, started: time.Now()}
			next.ServeHTTP(sw, r)
			if !sw.wroteHeader {
				sw.status = http.StatusOK
			}

			ev := AuditEvent{
				Action:     "http.request",
				Outcome:    "success",
				Method:     r.Method,
				Path:       r.URL.Path,
				Status:     sw.status,
				IP:         clientIP(r, cfg.TrustProxy),
				DurationMs: time.Since(sw.started).Milliseconds(),
			}
			if sw.status >= 400 {
				ev.Outcome = "failure"
			}
			if p, ok := captured(); ok {
				ev.Actor = string(p.UserID)
				ev.Role = p.Role
			}
			_ = auditor.Record(ctx, ev)
		})
	}
}

func containsMethod(methods []string, method string) bool {
	for _, m := range methods {
		if m == method {
			return true
		}
	}
	return false
}
