---
title: Jobs & workflows
weight: 8
---

Opt-in Redis-backed job queue and sequential workflow engine. Disabled by
default, so local setups need no Redis unless jobs are turned on.

## Usage

Wiring stays unconditional — a disabled service accepts registrations and
reports `Enabled() == false`:

```go
svc, err := jobs.New(cfg.Jobs, log)
if err != nil {
    return err
}
a.Jobs = svc

// Register handlers/workflows during startup, before Run.
err = svc.Register("email.send", func(ctx context.Context, job jobs.Job) error {
    var payload struct{ To string `json:"to"` }
    if err := json.Unmarshal(job.Payload, &payload); err != nil {
        return err
    }
    return sendMail(ctx, payload.To)
})

if svc.Enabled() {
    go func() { _ = svc.Run(ctx) }() // blocks until ctx is cancelled
}
defer func() { _ = svc.Close() }()
```

`cmd/api/main.go` follows this pattern: it builds `a.Jobs` in
`InitServices`, starts `Run` in a goroutine when enabled, and on shutdown
cancels the context, waits for in-flight handlers, then closes the client.

The queue uses [go-redis](https://redis.io/docs/latest/develop/clients/go-redis/)
against a real Redis. Tests use an in-memory fake
([miniredis](https://github.com/alicebob/miniredis)), which is why those
packages appear as indirect test dependencies in `go.mod`.

## Jobs

```go
id, err := svc.Enqueue(ctx, "email.send",
    map[string]any{"to": "user@example.com"},
    jobs.WithDelay(time.Minute),     // optional delayed visibility
    jobs.WithMaxRetries(5),          // optional per-job override
    jobs.WithWorkflowID(workflowID), // attach workflow context
)
```

- `Handler` receives `jobs.Job` (`id`, `name`, `payload`, `attempts`,
  `maxRetries`, `workflowId`, `createdAt`).
- Delivery is **at-least-once**: handlers must be idempotent.
- Redis keys are scoped by queue name:
  `jobs:{queue}:ready|processing|delayed|leases|dead|job:{id}`.
- Workers poll with `RPopLPush`, claim a job with a Lua script that bumps
  attempts and sets a visibility lease, then ack (delete) on success.
- On failure the job is retried with exponential backoff (`JOBS_BACKOFF` →
  `JOBS_MAX_BACKOFF`) while `attempts <= maxRetries`; exhausted jobs move to
  the dead list with `last_error`. Expired leases are reclaimed to `ready` by
  the maintenance loop (`JOBS_POLL_INTERVAL`).
- Handler panics are recovered and treated as failures.
- `Run` starts `JOBS_CONCURRENCY` workers plus the maintenance loop, blocks
  until context cancellation, and drains in-flight handlers. Calling `Run`
  twice returns `ErrAlreadyRun`. Dispatchers can be separate processes — only
  `Register`/`Enqueue` need to agree on names and payloads.

## Workflows

Workflows are sequential step lists persisted in Redis between attempts, so a
retry resumes at the failed step instead of restarting:

```go
err := svc.RegisterWorkflow(jobs.Workflow{
    Name: "welcome",
    Steps: []jobs.WorkflowStep{
        {Name: "create", Run: func(ctx context.Context, in json.RawMessage) (json.RawMessage, error) {
            return in, nil // return the next JSON state
        }},
        {Name: "notify", Run: notifyStep},
    },
})

id, err := svc.StartWorkflow(ctx, "welcome", map[string]any{"userId": "u1"})
state, err := svc.WorkflowStatus(ctx, id) // running | completed | failed
```

- `StepFunc` takes and returns JSON (`json.RawMessage`); steps must be
  idempotent because a step may run again after a failure.
- State (`WorkflowState`: id, name, status, step, data, error, timestamps) is
  saved after every step with TTL `JOBS_WORKFLOW_TTL`; an expired/missing
  state reads as `ErrWorkflowGone`.
- Workflows execute as one reserved job (`__workflow.run`); that name cannot
  be registered by user code (`ErrReservedName`).

## Configuration

See [configuration]({{< relref "/docs/concepts/configuration.md#jobs--workflows" >}}) for every
`JOBS_*` variable and default. Key points:

- `JOBS_ENABLED=true` is required; disabled configs validate even with zero
  fields and create no Redis client.
- `JOBS_REDIS_URL` falls back to `REDIS_URL`
  (default `redis://127.0.0.1:6379/0`); the URL is parsed with go-redis.
- `JOBS_QUEUE` namespaces all keys; invalid names (spaces, `:`, `*`, `?`, `&`)
  fail startup.
- Code options: `lib.WithJobs(func(c *jobs.Config) { ... })` on `lib.Config`
  (`Jobs` field).

## API

| Symbol | Purpose |
|---|---|
| `Config`, `DefaultConfig`, `ConfigFromEnv`, `Validate` | Queue/worker settings with `JOBS_*` overlay |
| `New(cfg, log)` | Validates; creates the Redis client only when enabled |
| `Register(name, Handler)` | Bind a job name (duplicate/reserved names rejected) |
| `Enqueue(ctx, name, payload, opts...)` | Queue a job; returns its UUIDv7 id |
| `Run(ctx)` / `Close()` / `Ping(ctx)` | Worker lifecycle and health check |
| `RegisterWorkflow`, `StartWorkflow`, `WorkflowStatus` | Sequential persisted workflows |
| `Job`, `Handler`, `Workflow`, `WorkflowStep`, `WorkflowState` | Payload and state types |
