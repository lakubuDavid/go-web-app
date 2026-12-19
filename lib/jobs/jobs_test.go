package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
)

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestService(t *testing.T, mutate ...func(*Config)) (*Service, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.RedisURL = "redis://" + mr.Addr() + "/0"
	cfg.Queue = "test"
	cfg.Concurrency = 1
	cfg.MaxRetries = 2
	cfg.Backoff = 10 * time.Millisecond
	cfg.MaxBackoff = 40 * time.Millisecond
	cfg.VisibilityTimeout = time.Second
	cfg.PollInterval = 10 * time.Millisecond
	cfg.WorkflowTTL = time.Hour
	for _, fn := range mutate {
		fn(&cfg)
	}
	svc, err := New(cfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = svc.Close() })
	return svc, mr
}

func startService(t *testing.T, svc *Service) (context.Context, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- svc.Run(ctx) }()
	stop := func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Errorf("Run returned %v", err)
			}
		case <-time.After(5 * time.Second):
			t.Error("Run did not stop")
		}
	}
	return ctx, stop
}

func waitFor(t *testing.T, timeout time.Duration, check func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestConfigFromEnvAndValidate(t *testing.T) {
	keys := []string{"JOBS_ENABLED", "JOBS_REDIS_URL", "REDIS_URL", "JOBS_QUEUE", "JOBS_CONCURRENCY", "JOBS_MAX_RETRIES", "JOBS_BACKOFF", "JOBS_MAX_BACKOFF", "JOBS_VISIBILITY_TIMEOUT", "JOBS_POLL_INTERVAL", "JOBS_WORKFLOW_TTL"}
	for _, key := range keys {
		t.Setenv(key, "")
	}
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled {
		t.Fatal("jobs should be opt-in by default")
	}

	t.Setenv("JOBS_ENABLED", "true")
	t.Setenv("REDIS_URL", "redis://localhost:6380/1")
	t.Setenv("JOBS_QUEUE", "mail")
	t.Setenv("JOBS_CONCURRENCY", "2")
	t.Setenv("JOBS_MAX_RETRIES", "5")
	t.Setenv("JOBS_BACKOFF", "2s")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || cfg.RedisURL != "redis://localhost:6380/1" || cfg.Queue != "mail" || cfg.Concurrency != 2 || cfg.MaxRetries != 5 || cfg.Backoff != 2*time.Second {
		t.Fatalf("env config = %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	t.Setenv("JOBS_ENABLED", "maybe")
	if _, err := ConfigFromEnv(); err == nil {
		t.Error("bad JOBS_ENABLED accepted")
	}

	bad := DefaultConfig()
	bad.Enabled = true
	for i, mutate := range []func(*Config){
		func(c *Config) { c.RedisURL = "://bad" },
		func(c *Config) { c.Queue = "" },
		func(c *Config) { c.Concurrency = 0 },
		func(c *Config) { c.MaxRetries = -1 },
		func(c *Config) { c.Backoff = 0 },
		func(c *Config) { c.MaxBackoff = time.Millisecond },
		func(c *Config) { c.VisibilityTimeout = 0 },
		func(c *Config) { c.PollInterval = 0 },
		func(c *Config) { c.WorkflowTTL = 0 },
	} {
		c := bad
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("case %d accepted invalid config: %+v", i, c)
		}
	}
	if err := (Config{}).Validate(); err != nil {
		t.Errorf("disabled zero config rejected: %v", err)
	}
}

func TestEnqueueHandlerSuccess(t *testing.T) {
	svc, _ := newTestService(t)
	got := make(chan Job, 1)
	if err := svc.Register("test.work", func(_ context.Context, job Job) error {
		got <- job
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, stop := startService(t, svc)
	defer stop()

	id, err := svc.Enqueue(ctx, "test.work", map[string]string{"hello": "world"})
	if err != nil {
		t.Fatal(err)
	}
	var job Job
	select {
	case job = <-got:
	case <-time.After(3 * time.Second):
		t.Fatal("job was not processed")
	}
	if job.ID != id || job.Name != "test.work" || job.Attempts != 1 || job.MaxRetries != 2 {
		t.Errorf("job = %+v", job)
	}
	var payload map[string]string
	if err := json.Unmarshal(job.Payload, &payload); err != nil || payload["hello"] != "world" {
		t.Errorf("payload = %s err=%v", job.Payload, err)
	}
	if job.CreatedAt.IsZero() {
		t.Error("created_at missing")
	}
	waitFor(t, time.Second, func() bool {
		n, _ := svc.rdb.LLen(context.Background(), svc.key("processing")).Result()
		return n == 0
	})
}

func TestRetriesThenDeadLetter(t *testing.T) {
	svc, _ := newTestService(t, func(c *Config) { c.MaxRetries = 1 })
	var calls atomic.Int32
	if err := svc.Register("test.fail", func(context.Context, Job) error {
		calls.Add(1)
		return errors.New("boom")
	}); err != nil {
		t.Fatal(err)
	}
	ctx, stop := startService(t, svc)
	defer stop()

	if _, err := svc.Enqueue(ctx, "test.fail", nil); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 3*time.Second, func() bool {
		n, _ := svc.rdb.LLen(context.Background(), svc.key("dead")).Result()
		return n == 1
	})
	if calls.Load() != 2 {
		t.Fatalf("calls = %d, want 2 (initial + one retry)", calls.Load())
	}
	id, err := svc.rdb.LIndex(context.Background(), svc.key("dead"), 0).Result()
	if err != nil {
		t.Fatal(err)
	}
	fields, err := svc.rdb.HGetAll(context.Background(), svc.key("job", id)).Result()
	if err != nil {
		t.Fatal(err)
	}
	if fields["last_error"] != "boom" || fields["attempts"] != "2" {
		t.Errorf("dead job fields = %v", fields)
	}
}

func TestDelayedJob(t *testing.T) {
	svc, _ := newTestService(t)
	ran := make(chan time.Time, 1)
	if err := svc.Register("test.delayed", func(context.Context, Job) error {
		ran <- time.Now()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	ctx, stop := startService(t, svc)
	defer stop()

	start := time.Now()
	if _, err := svc.Enqueue(ctx, "test.delayed", nil, WithDelay(80*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	select {
	case at := <-ran:
		if elapsed := at.Sub(start); elapsed < 60*time.Millisecond {
			t.Fatalf("delayed job ran after %v, want >= 60ms", elapsed)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("delayed job did not run")
	}
}

func TestWorkflowSuccess(t *testing.T) {
	svc, _ := newTestService(t)
	if err := svc.RegisterWorkflow(Workflow{
		Name: "publish",
		Steps: []WorkflowStep{
			{Name: "draft", Run: func(_ context.Context, in json.RawMessage) (json.RawMessage, error) {
				var data map[string]any
				if err := json.Unmarshal(in, &data); err != nil {
					return nil, err
				}
				data["draft"] = true
				return json.Marshal(data)
			}},
			{Name: "notify", Run: func(_ context.Context, in json.RawMessage) (json.RawMessage, error) {
				var data map[string]any
				if err := json.Unmarshal(in, &data); err != nil {
					return nil, err
				}
				data["notified"] = true
				return json.Marshal(data)
			}},
		},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, stop := startService(t, svc)
	defer stop()

	id, err := svc.StartWorkflow(ctx, "publish", map[string]string{"make": "Toyota"})
	if err != nil {
		t.Fatal(err)
	}
	var state WorkflowState
	waitFor(t, 3*time.Second, func() bool {
		var err error
		state, err = svc.WorkflowStatus(ctx, id)
		return err == nil && state.Status == WorkflowCompleted
	})
	if state.Step != 2 {
		t.Errorf("step = %d, want 2", state.Step)
	}
	var data map[string]any
	if err := json.Unmarshal(state.Data, &data); err != nil {
		t.Fatal(err)
	}
	if data["make"] != "Toyota" || data["draft"] != true || data["notified"] != true {
		t.Errorf("workflow data = %v", data)
	}
	if _, err := svc.WorkflowStatus(ctx, "missing"); !errors.Is(err, ErrWorkflowGone) {
		t.Errorf("missing workflow status: %v", err)
	}
	if _, err := svc.StartWorkflow(ctx, "unknown", nil); err == nil {
		t.Error("unknown workflow started")
	}
}

func TestWorkflowRetriesThenFails(t *testing.T) {
	svc, _ := newTestService(t, func(c *Config) { c.MaxRetries = 1 })
	var calls atomic.Int32
	if err := svc.RegisterWorkflow(Workflow{
		Name: "always.fails",
		Steps: []WorkflowStep{{Name: "fail", Run: func(context.Context, json.RawMessage) (json.RawMessage, error) {
			calls.Add(1)
			return nil, errors.New("step broke")
		}}},
	}); err != nil {
		t.Fatal(err)
	}
	ctx, stop := startService(t, svc)
	defer stop()

	id, err := svc.StartWorkflow(ctx, "always.fails", nil)
	if err != nil {
		t.Fatal(err)
	}
	var state WorkflowState
	waitFor(t, 3*time.Second, func() bool {
		var err error
		state, err = svc.WorkflowStatus(ctx, id)
		return err == nil && state.Status == WorkflowFailed
	})
	if state.Error == "" || calls.Load() != 2 {
		t.Errorf("state=%+v calls=%d", state, calls.Load())
	}
}

func TestDisabledJobs(t *testing.T) {
	svc, err := New(DefaultConfig(), discardLog())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if svc.Enabled() {
		t.Fatal("default config should be disabled")
	}
	if _, err := svc.Enqueue(ctx, "x", nil); !errors.Is(err, ErrDisabled) {
		t.Errorf("enqueue: %v", err)
	}
	if err := svc.Run(ctx); err != nil {
		t.Errorf("run disabled: %v", err)
	}
	if _, err := svc.StartWorkflow(ctx, "x", nil); !errors.Is(err, ErrDisabled) {
		t.Errorf("start workflow: %v", err)
	}
}
