---
title: Architecture
weight: 1
---

## Boundaries

| Layer | Path | Rule |
|---|---|---|
| `lib` | `lib/` | Reusable across projects; **never imports `internal`** |
| `internal` | `internal/` | Project-only code; may import `lib` freely |
| `cmd` | `cmd/api/` | Composition root; imports `internal` and `lib` |

Rules that follow from the boundary:

- Anything `lib.App` holds must be a `lib` type, so shared config lives on
  `lib.Config`.
- `lib` helpers operate on standard components (`chi.Router`,
  `http.Handler`) or library types, not on the project app.
- `internal` extends `lib/auth` users without touching the auth schema:
  `users.metadata` JSON first, a project-owned table second.
- No `context.Context` field on `App`; `ctx` is passed to constructors and
  calls that need it.
- Services are stored as pointers.
- Service-to-service dependencies use constructor-injected narrow interfaces
  defined by the consumer; wiring happens in `InitServices` (leaf services
  first) and the graph stays acyclic. Orchestrator services coordinate
  multi-service operations; routes call one service/orchestrator.
- Cross-service atomic writes use an explicit `models.Querier`/transaction
  boundary, and async work depends on a narrow producer interface (for
  example `Enqueue`/`StartWorkflow`) rather than `*jobs.Service` directly.

## Composition root (`cmd/api/main.go`)

Wiring happens in `cmd`, not inside `internal/app`, so `internal/routes` can
import `internal/app` (to access services and the API) without an import cycle.

Order is fixed because each step depends on the previous:

```text
load .env.local, .env
  → lib.ConfigFromEnv(options...)
  → logging.New(cfg.Logs)     default JSON file ./data/logs/app.log
  → app.New(cfg)              internal/app embeds lib.NewApp(cfg)
  → SetLogger
  → ConnectDatabase
  → InitAuth                  builds auth.Service
  → InitServices              builds project services (incl. jobs/uploads when configured)
  → SetupMiddlewares          installs RequestID→…→CSRF→…→Cache chain
  → RegisterRoutes            auth.RegisterRoutes, uploads.RegisterRoutes, routes.RegisterCarRoutes
  → WithStaticServer (or WithProxy)
  → Jobs.Run (when enabled)   worker goroutine, drained on shutdown
  → Run
```

`NewApp` allocates the router and registers one dispatcher middleware, because
Huma registers its OpenAPI/docs routes inside `NewApp` and chi panics on `Use`
after routes exist. `SetupMiddlewares` swaps the composed chain into the
dispatcher atomically, so it can run later. Calling `Router.Use` manually is
only safe before routes are registered.

`defer a.Close()` releases the audit sink and database pool; the template also
defers the log closer and the jobs worker shutdown (cancel → drain → close).

## Entities

| Entity | Responsibility | Knows about HTTP? |
|---|---|---|
| Model (`internal/models`) | Structs and CRUD SQL over `Querier` | No |
| Service (`internal/services`) | Business logic, side effects, logging | No |
| Route (`internal/routes`) | Request/response structs, Huma/chi registration, error mapping | Yes |
| Lib component (`lib/*`) | Reusable plumbing with narrow contracts | Yes where it is HTTP plumbing |

## Extension points

- `lib/auth`: `auth.Signer`, `auth.Sender`, `auth.Authenticator` interfaces and
  `auth.Option`s (`WithSigner`, `WithSender`, `WithClock`).
- `lib/middlewares`: `Limiter`, `CacheStore`, `AuditSink` interfaces.
- `lib/models`: `Querier`, `Dialect` and `WithDialect` for SQL placeholder
  rebinding.
- `lib/uploads`: `Store` interface (shipped `LocalStore`); register as a route
  module with `uploads.RegisterRoutes` when `UPLOADS_ENABLED=true`.
- `lib/jobs`: `Handler`/`WorkflowStep` functions registered on the service;
  Redis is the only shipped backend (go-redis), disabled by default.
