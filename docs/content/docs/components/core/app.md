---
title: App
weight: 1
---

`lib.App` owns the shared plumbing; the project's `internal/app.App` embeds it
and owns project services.

## `lib.App`

```go
type App struct {
    Log     *slog.Logger
    DB      *sql.DB
    Router  chi.Router
    API     huma.API
    Auth    *auth.Service
    Auditor *middlewares.Auditor
}
```

Methods:

| Method | Purpose |
|---|---|
| `NewApp(cfg lib.Config) *App` | Allocates router, huma API and OpenAPI settings; no I/O |
| `SetLogger(log *slog.Logger)` | Sets the logger used by lib components (nil falls back to `slog.Default`) |
| `ConnectDatabase(ctx, cfg DatabaseConfig) error` | Opens, configures the pool and pings the database (10s timeout) |
| `InitAuth(cfg auth.Config) error` | Builds `auth.New(...)`; derives SQL dialect from the driver when `cfg.Dialect` is empty |
| `SetupMiddlewares(cfg Config) error` | Builds auditor, limiter and cache, then installs the middleware chain |
| `Run()` | Starts the huma CLI server (`--host`, `--port`, `SERVICE_HOST`, `SERVICE_PORT`) with graceful shutdown |
| `Close() error` | Closes the audit sink and database |

Behavior details:

- `NewApp` installs one dispatcher middleware on the chi router. Huma registers
  its OpenAPI/docs routes inside `NewApp`, and chi forbids `Use` after routes
  exist, so `SetupMiddlewares` swaps the real chain behind that dispatcher
  atomically. Calling `a.Router.Use` manually is only safe before routes are
  registered.
- When `cfg.OpenAPI.Enabled && cfg.OpenAPI.Protected`, the auth gate
  middleware is installed before Huma registers routes (see
  [OpenAPI]({{< relref "/docs/components/lib/openapi.md" >}})).
- `InitAuth` fails if the logger is unset or the database is not connected; it
  fills `cfg.Dialect` from the connected driver name when the config leaves it
  empty.
- `SetupMiddlewares` validates rate limit, cache and audit config, replaces any
  previous auditor (closing it), and installs the chain in this order:
  `RequestID`, `RequestLog`, `RateLimit`, `Audit`, `CSRF`, `Recover`, `Cache`.
  `CSRF` is `auth.CSRF(cfg.Auth)` — a no-op when `AUTH_CSRF=false`.
- `Close` joins auditor and database close errors.

Required: yes. Config-backed: `lib.Config` sections (`Database`, `Auth`,
`OpenAPI`, `RateLimit`, `Cache`, `Logging`, `Audit`, `Uploads`, `Jobs`,
`Logs`) and functional options
`WithName`, `WithDatabase`, `WithAuth`, `WithOpenAPI`, `WithRateLimit`,
`WithCache`, `WithLogging`, `WithAudit`, `WithUploads`, `WithJobs`,
`WithLogs`. Env-backed through `ConfigFromEnv`.

## `internal/app.App` (example wiring)

The struct below is the shipped example's wiring: `CarService` is sample
domain code, while `Uploads`/`Jobs` show how boilerplate `lib` services are
stored. Keep the embedding pattern; substitute your own services.

```go
type App struct {
    *lib.App

    CarService *services.CarService
    Uploads    *uploads.Service
    Jobs       *jobs.Service

    cfg lib.Config
}
```

- `app.New(cfg)` embeds `lib.NewApp(cfg)` and stores the config; no I/O.
- `InitServices()` requires logger and database, then constructs project
  services (`CarService`, `uploads.New(a.cfg.Uploads, a.Log)` and
  `jobs.New(a.cfg.Jobs, a.Log)`). The uploads and jobs services are returned
  disabled when their features are off.
- Templates and tests may assign fake services directly on this struct.

## Composition order

Wiring lives in `cmd/api/main.go`:

1. `loadEnv()` — loads `.env.local` then `.env` (existing process env wins).
2. `lib.ConfigFromEnv(opts...)` — overlays env, applies options, validates once.
3. Build logger — `logging.New(cfg.Logs)` (default JSON to
   `./data/logs/app.log`; see [application logging]({{< relref "/docs/components/lib/logging.md" >}})),
   deferring its closer.
4. `app.New(cfg)`, `a.SetLogger(log)`, `defer a.Close()`.
5. `a.ConnectDatabase(ctx, cfg.Database)`.
6. `a.InitAuth(cfg.Auth)`.
7. `a.InitServices()`.
8. `a.SetupMiddlewares(cfg)`.
9. Register routes: `auth.RegisterRoutes(a.API, auth.Deps{...})`,
   `uploads.RegisterRoutes(a.API, uploads.Deps{...})`,
   `routes.RegisterCarRoutes(a)`.
10. `lib.WithStaticServer(a.Router, opts)` (or `lib.WithProxy` for a frontend
    dev server).
11. Start the jobs worker when enabled (`a.Jobs.Run(jobsCtx)` in a goroutine;
    deferred cancel + drain + `a.Jobs.Close()` around `a.Run()`; see
    [jobs & workflows]({{< relref "/docs/components/lib/jobs.md" >}})).
12. `a.Run()`.

See [concepts/architecture]({{< relref "/docs/concepts/architecture.md" >}}) for why wiring
lives in `cmd` and
[concepts/request-lifecycle]({{< relref "/docs/concepts/request-lifecycle.md" >}}) for what
happens per request.
