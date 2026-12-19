package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

const claimScript = `
if redis.call('EXISTS', KEYS[1]) == 0 then
  redis.call('LREM', KEYS[2], 1, ARGV[1])
  return 0
end
local attempts = redis.call('HINCRBY', KEYS[1], 'attempts', 1)
redis.call('ZADD', KEYS[3], ARGV[2], ARGV[1])
return attempts
`

const ackScript = `
redis.call('DEL', KEYS[1])
redis.call('ZREM', KEYS[3], ARGV[1])
redis.call('LREM', KEYS[2], 1, ARGV[1])
return 1
`

const failScript = `
redis.call('HSET', KEYS[1], 'last_error', ARGV[2])
redis.call('ZREM', KEYS[3], ARGV[1])
redis.call('LREM', KEYS[2], 1, ARGV[1])
if ARGV[4] == '1' then
  redis.call('ZADD', KEYS[4], ARGV[3], ARGV[1])
else
  redis.call('LPUSH', KEYS[5], ARGV[1])
end
return 1
`

const promoteScript = `
local due = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 100)
local moved = 0
for _, id in ipairs(due) do
  if redis.call('ZREM', KEYS[1], id) == 1 then
    redis.call('LPUSH', KEYS[2], id)
    moved = moved + 1
  end
end
return moved
`

const reclaimScript = `
local expired = redis.call('ZRANGEBYSCORE', KEYS[1], '-inf', ARGV[1], 'LIMIT', 0, 100)
for _, id in ipairs(expired) do
  if redis.call('ZREM', KEYS[1], id) == 1 then
    redis.call('LREM', KEYS[2], 1, id)
    redis.call('LPUSH', KEYS[3], id)
  end
end
return 1
`

// Run starts the configured number of workers and the delayed/visibility
// maintenance loop. It blocks until ctx is cancelled and in-flight handlers
// finish.
func (s *Service) Run(ctx context.Context) error {
	if !s.Enabled() || s.rdb == nil {
		return nil
	}
	if !s.running.CompareAndSwap(false, true) {
		return ErrAlreadyRun
	}
	defer s.running.Store(false)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.maintenanceLoop(ctx)
	}()
	for i := 0; i < s.cfg.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.workerLoop(ctx)
		}()
	}
	<-ctx.Done()
	wg.Wait()
	return nil
}

func (s *Service) maintenanceLoop(ctx context.Context) {
	s.maintenance(ctx)
	ticker := time.NewTicker(s.cfg.PollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.maintenance(ctx)
		}
	}
}

func (s *Service) maintenance(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	now := strconv.FormatInt(time.Now().UnixMilli(), 10)
	if err := s.rdb.Eval(ctx, promoteScript,
		[]string{s.key("delayed"), s.key("ready")}, now).Err(); err != nil && ctx.Err() == nil {
		s.log.Error("jobs: promote delayed", "error", err)
	}
	if err := s.rdb.Eval(ctx, reclaimScript,
		[]string{s.key("leases"), s.key("processing"), s.key("ready")}, now).Err(); err != nil && ctx.Err() == nil {
		s.log.Error("jobs: reclaim expired", "error", err)
	}
}

func (s *Service) workerLoop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		id, err := s.rdb.RPopLPush(ctx, s.key("ready"), s.key("processing")).Result()
		if errors.Is(err, redis.Nil) {
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.cfg.PollInterval):
			}
			continue
		}
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.log.Error("jobs: fetch", "error", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(s.cfg.PollInterval):
			}
			continue
		}
		s.process(ctx, id)
	}
}

func (s *Service) process(ctx context.Context, id string) {
	jobKey := s.key("job", id)
	deadline := strconv.FormatInt(time.Now().Add(s.cfg.VisibilityTimeout).UnixMilli(), 10)
	attempts, err := s.rdb.Eval(ctx, claimScript,
		[]string{jobKey, s.key("processing"), s.key("leases")}, id, deadline).Int64()
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("jobs: claim", "id", id, "error", err)
			s.releaseProcessing(id)
		}
		return
	}
	if attempts == 0 {
		return
	}
	fields, err := s.rdb.HGetAll(ctx, jobKey).Result()
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("jobs: load", "id", id, "error", err)
			s.failByID(id, jobKey, 1, 0, err)
		}
		return
	}
	if len(fields) == 0 {
		s.ack(jobKey, id)
		return
	}
	job := jobFromHash(id, fields, int(attempts))
	handler, ok := s.handler(job.Name)
	if !ok {
		err := fmt.Errorf("%w: %s", ErrNoHandler, job.Name)
		s.log.Warn("jobs: handler missing", "job", job.Name, "id", id)
		s.fail(job, jobKey, err)
		return
	}
	if err := callHandler(ctx, handler, job); err != nil {
		s.log.Warn("jobs: handler failed", "job", job.Name, "id", id, "attempt", job.Attempts, "error", err)
		s.fail(job, jobKey, err)
		return
	}
	s.ack(jobKey, id)
}

func callHandler(ctx context.Context, handler Handler, job Job) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("jobs: panic in %s: %v", job.Name, rec)
		}
	}()
	return handler(ctx, job)
}

func jobFromHash(id string, fields map[string]string, attempts int) Job {
	maxRetries, _ := strconv.Atoi(fields["max_retries"])
	createdMs, _ := strconv.ParseInt(fields["created_at"], 10, 64)
	return Job{
		ID:         id,
		Name:       fields["name"],
		Payload:    json.RawMessage(fields["payload"]),
		Attempts:   attempts,
		MaxRetries: maxRetries,
		WorkflowID: fields["workflow_id"],
		CreatedAt:  time.UnixMilli(createdMs).UTC(),
	}
}

func (s *Service) ack(jobKey, id string) {
	ctx, cancel := cleanupContext()
	defer cancel()
	if err := s.rdb.Eval(ctx, ackScript,
		[]string{jobKey, s.key("processing"), s.key("leases")}, id).Err(); err != nil {
		s.log.Error("jobs: ack", "id", id, "error", err)
	}
}

func (s *Service) fail(job Job, jobKey string, err error) {
	s.failByID(job.ID, jobKey, job.Attempts, job.MaxRetries, err)
}

func (s *Service) failByID(id, jobKey string, attempts, maxRetries int, jobErr error) {
	retry := attempts <= maxRetries
	dueMs := time.Now().Add(s.retryDelay(attempts)).UnixMilli()
	ctx, cancel := cleanupContext()
	defer cancel()
	args := []any{id, truncateError(jobErr), strconv.FormatInt(dueMs, 10), "0"}
	if retry {
		args[3] = "1"
	}
	if err := s.rdb.Eval(ctx, failScript, []string{
		jobKey,
		s.key("processing"),
		s.key("leases"),
		s.key("delayed"),
		s.key("dead"),
	}, args...).Err(); err != nil {
		s.log.Error("jobs: record failure", "id", id, "error", err)
	}
}

func (s *Service) releaseProcessing(id string) {
	ctx, cancel := cleanupContext()
	defer cancel()
	_ = s.rdb.LRem(ctx, s.key("processing"), 1, id).Err()
}

func (s *Service) retryDelay(attempt int) time.Duration {
	delay := s.cfg.Backoff
	for i := 1; i < attempt; i++ {
		if delay >= s.cfg.MaxBackoff/2 {
			return s.cfg.MaxBackoff
		}
		delay *= 2
		if delay > s.cfg.MaxBackoff {
			return s.cfg.MaxBackoff
		}
	}
	if delay > s.cfg.MaxBackoff {
		return s.cfg.MaxBackoff
	}
	return delay
}

func cleanupContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

func truncateError(err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	if len(msg) > 1000 {
		msg = msg[:1000]
	}
	return strings.TrimSpace(msg)
}
