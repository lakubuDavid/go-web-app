# Boilerplate

The boilerplate will use:
- `huma` with `chi`: API framework for OpenAPI
- `sqlc` for SQL query generation if possible or plain std database package
- `mise` for tools and runtime management
- `goose` for db migrations
 
*Builtin*:
- log and audit system: request IDs, panic recovery, structured request logs, audit events with pluggable sinks
- auth: email/password accounts, opaque session cookies + JWT bearer tokens, email verification, password reset
- rate limiter and response cache middlewares: configurable strategies/backends, composable with chi and huma
- Proxy (for web dev with Vite or other tools) and static server (with SPA fallback)
```go
if isDevEnv {
  if err := lib.WithProxy(app.Router, lib.ProxyOptions{
    Root:"/",
    TargetURL:"http://localhost:5173",
    WithCredentials:true,
  }); err != nil {
    return err
  }
} else {
  if err := lib.WithStaticServer(app.Router, lib.StaticServerOptions{
    Root:"/",
    TargetPath:"./web/dist",
    IsSPA:true, // fallback to index.html
  }); err != nil {
    return err
  }
}
```

## Root Concepts
### Lib
Code that can/will be reused across projects
- `lib` never imports `internal`
- Anything `lib.App` holds must be a `lib` type, so shared config lives in `lib/config`
- `lib` functions operate on components (`chi.Router`, `http.Handler`), not on the project app

### Internal
Code that is used only in this project

### Web
Frontend code that will be served as is

### Configuration
- Precedence is: code options > process environment > `.env.local` > `.env` > `DefaultConfig()`
- `cmd/api` loads `.env.local` then `.env` with `godotenv` (existing environment wins, `.env.local` beats `.env`); `mise.toml` loads both files for tasks and goose, and `.env.local` is gitignored
- `lib.ConfigFromEnv(lib.WithRateLimit(func(c *middlewares.RateLimitConfig) { c.Limit = 50 }))` overlays env then options, then validates once
- Every package that owns config exposes `DefaultConfig()`, `ConfigFromEnv()`, `Validate()`; env-only parsers (`auth.OverlayEnv`) skip validation so code options can fill required values (e.g. `AUTH_SECRET`) before the single final `Validate()`
- Invalid values fail at startup, never at first request
- Root config sections: `Database`, `Auth`, `OpenAPI`, `RateLimit`, `Cache`, `Logging`, `Audit`, `Uploads`, `Jobs`, `Logs`; options: `WithDatabase`, `WithAuth`, `WithOpenAPI`, `WithRateLimit`, `WithCache`, `WithLogging`, `WithAudit`, `WithUploads`, `WithJobs`, `WithLogs`

### Migrations
- Project migrations live in `internal/db/migrations` (goose, `mise run db:create <name>`)
- Lib migrations are embedded (`auth.Migrations`) and append-only: once a project applied a file, never edit it; new tables/columns get a new numbered file
- Lib migrations run before project migrations, each family with its own goose version table (`goose_auth_version` for `lib/auth`) so version numbers never collide
- SQL uses `?` placeholders; `models.Querier` rebinds to `$n` for postgres via `models.WithDialect`, auto-detected from the driver in `App.InitAuth` unless `AUTH_DB_DIALECT` overrides

## Components
### App
- An app "inherits" (Go embedding, not inheritance) `lib.App`
```go
type MyApp struct{
  *lib.App

  CarService *services.CarService // from internal/services/car.go
}
```
- `lib.App` owns the shared plumbing: router, huma API, logger, database, auth and audit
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
- `*MyApp` is not assignable to `*lib.App`: embedding promotes fields and methods, not identity
- No `context.Context` field on `App`; `ctx` is passed to constructors and `Run`
- Services are stored as pointers
- Components owned by `lib.App` are attached through methods, promoted to `MyApp`: `app.SetLogger(log)`, `app.ConnectDatabase(ctx, cfg)`, `app.InitAuth(cfg.Auth)`, `app.SetupMiddlewares(cfg)`
- Naming: `With*` is reserved for functions that return a derived value or option (e.g. `lib.WithProxy(app.Router, ...)`); mutating app methods use verbs (`SetLogger`, `ConnectDatabase`)
- Router-level helpers stay free functions over the router: `lib.WithProxy(app.Router, ...)`, `lib.WithStaticServer(app.Router, ...)`

#### Composition
Wiring happens outside `internal/app` (in `cmd`), so `internal/routes` may import `internal/app` without an import cycle:
```go
// cmd/api/main.go
a := app.New(cfg)                   // internal/app — allocates Router + huma API
a.SetLogger(log)
if err := a.ConnectDatabase(ctx, cfg.Database); err != nil {
  return err
}
if err := a.InitAuth(cfg.Auth); err != nil {
  return err
}
if err := a.InitServices(); err != nil {
  return err
}
if err := a.SetupMiddlewares(cfg); err != nil {
  return err
}
auth.RegisterRoutes(a.API, auth.Deps{Service: a.Auth, Log: a.Log})
RegisterCarRoutes(a)
RegisterUserRoutes(a)
if isDevEnv {
  lib.WithProxy(a.Router, lib.ProxyOptions{...})
} else {
  lib.WithStaticServer(a.Router, lib.StaticServerOptions{...})
}
a.Run() // Huma CLI: flags/env + SIGINT/SIGTERM graceful shutdown
```
- `app.New(cfg)` takes no `ctx` and returns no error: it only builds the `lib.App` shell
- Services are constructed in one place, `InitServices` on the internal `App`:
```go
// internal/app/app.go
func New(cfg lib.Config) *App {
  return &App{App: lib.NewApp(cfg)}
}

func (a *App) InitServices() error {
  if a.Log == nil {
    return errors.New("app: logger not set")
  }
  if a.DB == nil {
    return errors.New("app: database not connected")
  }
  a.CarService = services.NewCarService(a.DB, a.Log)
  a.UserService = services.NewUserService(a.DB, a.Log)
  return nil
}
```
- Order: `SetLogger`, `ConnectDatabase`, `InitAuth`, `InitServices`, `SetupMiddlewares`, register routes, then `WithProxy` / `WithStaticServer`
- `NewApp` installs one dispatcher middleware before huma registers its docs routes; `SetupMiddlewares` swaps the composed chain atomically, so it works even after routes exist. When calling `Router.Use` manually, do it before registering routes (chi panics otherwise)
- Tests may skip `InitServices` and assign fake services directly (`a.CarService = fake`)

### Models
- Models define CRUD functions and struct,
- Let's say we have a car model, `internal/models/car.go` with define the `GetCar`,`UpdateCar`,`DeleteCar`,… 
- Free functions, entity-prefixed, taking `ctx` and a narrow querier interface
- Models do not know about `huma` or `chi`: only their dependencies, domain arguments and domain results
- By default every regular model carries an `ID` (UUIDv7 `<Entity>ID`), `CreatedAt` and `UpdatedAt` (the modified-at timestamp); timestamps are UTC and owned by model functions (`CreatedAt` set on insert, `UpdatedAt` on insert and update), never trusted from callers. Postgres/SQLite queries use `created_at`, `updated_at`; tables whose rows are pure joins or append-only logs may omit `updated_at`
- The configure tool includes `ID`, `CreatedAt` and `UpdatedAt` automatically and rejects them in `--fields`
```go
// internal/models/car.go
package models

type CarID string

// Car is a domain model. Tags describe JSON and OpenAPI schema; no huma
// import is needed — huma reads the tags from the struct at registration.
type Car struct {
  ID        CarID      `json:"id" doc:"Unique car identifier" format:"uuid" example:"7f3c2a1e-9b4d-4c6e-8a2b-1d5e6f7a8b9c"`
  Brand     string     `json:"brand" doc:"Car brand" minLength:"1" maxLength:"64" example:"Toyota"`
  Model     string     `json:"model" doc:"Car model" maxLength:"64" example:"Corolla"`
  Year      int        `json:"year" doc:"Model year" minimum:"1886" example:"2024"`
  StartedAt *time.Time `json:"startedAt,omitempty" doc:"Last time the engine was started"`
  CreatedAt time.Time  `json:"createdAt"`
  UpdatedAt time.Time  `json:"updatedAt"`
}

// Querier is satisfied by *sql.DB and *sql.Tx.
type Querier interface {
  ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
  QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
  QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// GetCar returns a single car by ID.
func GetCar(ctx context.Context, q Querier, id CarID) (Car, error) { ... }

// ListCars returns all cars.
func ListCars(ctx context.Context, q Querier) ([]Car, error) { ... }

// CreateCar inserts a car and returns the stored row.
func CreateCar(ctx context.Context, q Querier, car Car) (Car, error) { ... }

// UpdateCar updates a car and returns the stored row.
func UpdateCar(ctx context.Context, q Querier, car Car) (Car, error) { ... }

// DeleteCar removes a car by ID.
func DeleteCar(ctx context.Context, q Querier, id CarID) error { ... }
```

### Services
- Services define more complex operations that may or may not modify models
- They are defined in struct of the same name (XXXService)
- Let's say we have a `CarService.StartCar` method, it should go in `internal/services/car.go`
- Services do not know about `huma` or `chi`: only their dependencies, domain arguments and domain results
- Transport types (huma input/output structs, chi handlers) live in `internal/routes`; route handlers adapt them to/from service calls
- A service may depend on another service only through a narrow interface defined at the consumer, constructor-injected by `internal/app.InitServices` (leaf services first); never construct another service inside a service, reach into `*app.App`, or keep a dependency cycle
- Keep the dependency graph acyclic; if two services need each other, extract shared logic into a model/helper or add an orchestrator/application service that coordinates the leaf services
- Use another service only for its domain rules or side effects; plain data access goes through `models` directly
- Cross-service writes that must be atomic take an explicit transaction/`models.Querier` boundary; do not rely on another service's unexported `*sql.DB`
- For async work depend on a narrow producer interface (for example `Enqueue(ctx, name, payload, opts...)` or `StartWorkflow(ctx, name, input)`) satisfied by `lib/jobs.Service`
- Route handlers call one service (or orchestrator), not a chain of services; cross-service orchestration belongs in a service
```go
type Pricing interface {
  Quote(ctx context.Context, car models.Car) (int64, error)
}

type CarService struct {
  db      *sql.DB
  log     *slog.Logger
  pricing Pricing // wired by internal/app.InitServices
}
```
```go
// internal/services/car.go
package services

type CarService struct {
  db  *sql.DB
  log *slog.Logger
}

func NewCarService(db *sql.DB, log *slog.Logger) *CarService {
  return &CarService{db: db, log: log}
}

// StartCar marks a car as started.
func (s *CarService) StartCar(ctx context.Context, id models.CarID) (models.Car, error) {
  car, err := models.GetCar(ctx, s.db, id)
  if err != nil {
    return models.Car{}, fmt.Errorf("start car %s: %w", id, err)
  }
  now := time.Now()
  car.StartedAt = &now
  car, err = models.UpdateCar(ctx, s.db, car)
  if err != nil {
    return models.Car{}, fmt.Errorf("start car %s: %w", id, err)
  }
  s.log.Info("car started", "car_id", id)
  return car, nil
}
```

### Routes
- Routes are defined in files in `internal/routes`
- No routing style is imposed: a route function receives the app and has access to the chi router and the huma API, so the dev chooses chi or huma per route
- Registered from `cmd` after the app is built, so `internal/routes` can import `internal/app` and the services on it (no cycle)
```go
// internal/routes/car.go
package routes

func RegisterCarRoutes(app *app.App) {
  app.Router.Get("/car", ...) // raw chi — not in OpenAPI
  // huma operations — documented
}
```

### OpenAPI
- `lib.OpenAPIConfig{Enabled, Protected}` lives on `lib.Config`; `lib.DefaultOpenAPIConfig()` enables the spec and Scalar UI publicly (`OPENAPI_ENABLED`, `OPENAPI_PROTECTED`, or `lib.WithOpenAPI` override)
- Disabled: Huma registers no `/docs`, `/openapi*.json|yaml` or `/schemas/*` routes (they 404), while application routes are unchanged
- Enabled: Huma uses Scalar (`huma.DocsRendererScalar`) at `/docs` reading `/openapi.json`; spec paths are fixed (`/openapi`, `/docs`, `/schemas`)
- Protected: `lib.NewApp` installs a middleware before Huma registers its routes that gates only those paths with `auth.RequireAuth` (cookie or bearer), so non-docs routes and auth routes stay untouched; it fails closed with `503` if auth was not initialized
- Docs requests still flow through the app middleware chain, so `RequestLog` sees the authenticated user when protected

### Logging output and rotation
- `lib/logging` builds the application `*slog.Logger` used by `cmd`, request logging and audit
- Env: `LOG_LEVEL` (`debug|info|warn|error`), `LOG_FORMAT` (`json|text`), `LOG_OUTPUT` (`file|stdout|both`, default `file`), `LOG_DIR=./data/logs`, `LOG_FILE=app.log`
- Default destination is `./data/logs/app.log` (`0750` dir, `0600` file); `LOG_OUTPUT=stdout` or `both` tees to stdout
- Rotation is opt-in: `LOG_ROTATION=true` enables size-based rotation with `LOG_MAX_SIZE_MB`, `LOG_MAX_BACKUPS`, `LOG_MAX_AGE_DAYS`, `LOG_COMPRESS`; rotation off uses a plain append file
- `LOGGING_*` remains the request-log middleware config; `LOG_*` controls the shared `slog` destination and level

### Jobs and workflows
- `lib/jobs` is an opt-in Redis-backed job queue and sequential workflow engine (`JOBS_ENABLED=false` by default); `JOBS_REDIS_URL` falls back to `REDIS_URL`
- Queue keys are scoped by `JOBS_QUEUE` (`jobs:{queue}:ready|processing|delayed|leases|dead|job:{id}`); jobs are pushed to a ready list, moved to processing by polling `RPopLPush`, claimed with a lease, and acked/dead-lettered via Lua scripts
- Handlers: `job, err := jobs.New(cfg, log)`, `job.Register("email.send", handler)`, `job.Enqueue(ctx, "email.send", payload, jobs.WithDelay(...), jobs.WithMaxRetries(...))`, `job.Run(ctx)`; `Run` blocks until cancellation and drains in-flight handlers; dispatchers can be separate processes
- Delivery is at-least-once. Failures retry with exponential backoff (`JOBS_BACKOFF` to `JOBS_MAX_BACKOFF`) while `attempts <= max_retries`; exhausted jobs go to the dead list with `last_error`; expired visibility leases (`JOBS_VISIBILITY_TIMEOUT`) are returned to ready by the maintenance loop (`JOBS_POLL_INTERVAL`)
- Workflows: `RegisterWorkflow(jobs.Workflow{Name, Steps})`, `StartWorkflow(ctx, name, input) (id, error)`, `WorkflowStatus(ctx, id)`; state is stored in Redis for `JOBS_WORKFLOW_TTL` and each completed step is persisted, so retries resume from the failed step. Steps receive/return JSON and must be idempotent. Workflows run sequentially in one job named `__workflow.run`
- Template app owns `App.Jobs *jobs.Service` and starts/stops its worker around `a.Run()`; add handlers/workflows before `Run`, and call `StartWorkflow`/`Enqueue` from routes/services

### Middlewares
- Builtin middleware package `lib/middlewares`; every middleware is a plain `func(http.Handler) http.Handler`, so it composes with chi, with `net/http`, and per route:
```go
app.Router.With(
  auth.RequireAuth(app.Auth, app.Log),
  middlewares.RateLimit(limiter, cfg.RateLimit, app.Log),
  middlewares.Cache(cache, cfg.Cache, app.Log),
).Get("/api/me", handler)
```
- Huma operations get the same behavior two ways: the global chain installed by `SetupMiddlewares` wraps every route (including huma), or inline `Middlewares: huma.Middlewares{RateLimitHuma(api, ...)}` on specific operations
- `lib.App.SetupMiddlewares(cfg)` installs the default global chain in this order: `RequestID`, `RequestLog`, `RateLimit`, `Audit`, `CSRF`, `Recover`, `Cache`; each checks its `Enabled` flag. `Recover` sits inside logging and audit so panics still produce a 500 request log and audit event; CSRF rejections are also logged/audited
- `app.Run()` starts the HTTP server through Huma's CLI (`humacli`), parsing `--host`/`--port` or `SERVICE_HOST`/`SERVICE_PORT`, and handles `SIGINT`/`SIGTERM` with a 10s graceful shutdown
- `middlewares.Chain(a, b, c)` composes explicitly; first argument is outermost

#### Logging and audit
- `RequestID()` reuses or generates `X-Request-ID`, puts it on the context (`middlewares.RequestIDFromContext`) and response header
- `RequestLog(cfg, log)` logs method, path, status, bytes, duration, ip, request_id, and user_id when an inner auth middleware resolved a principal; 4xx warn, 5xx error
- `Recover(log)` turns handler panics into a logged `500` problem+json response (re-panics `http.ErrAbortHandler`)
- Identity flows outward through `auth.CapturePrincipal`: `RequestLog` and `Audit` read the principal that `RequireAuth`/`HumaMiddleware` resolves later in the chain
- `Audit(auditor)` records mutating requests (`POST`, `PUT`, `PATCH`, `DELETE` by default) after the handler completes, with actor, role, status, ip, request_id and outcome (`success`/`failure`)
- Audit sinks satisfy `AuditSink { Write(ctx, AuditEvent) error }`; shipped: `LogAuditSink` (structured slog line, default) and `JSONLAuditSink` (`AUDIT_SINK=file` appends JSON lines with 0600)
- Domain events are recorded explicitly: `app.Auditor.Record(ctx, middlewares.AuditEvent{Action: "user.deleted", Outcome: "success"})`; context fields (time, request id, actor, role) are filled automatically
- Env: `LOGGING_ENABLED`, `LOGGING_TRUST_PROXY`, `AUDIT_ENABLED`, `AUDIT_SINK`, `AUDIT_FILE`, `AUDIT_METHODS`, `AUDIT_TRUST_PROXY`

#### Rate limiter
- `Limiter` is the backend contract: `Allow(ctx, key) (LimitDecision, error)`; `MemoryLimiter` is the in-process default, a shared backend (Redis, etc.) only implements the interface
- Strategies via `RATELIMIT_STRATEGY`: `fixed` (count per window, cheapest), `sliding` (accepted-request timestamps, limit holds over any rolling window), `token` (refill at `Limit` per `Window`, capacity `Burst`, smooths sustained traffic)
- Keys via `RATELIMIT_KEY`: `ip` (default), `user` (falls back to ip when anonymous), `route`, `ip+route`; `RATELIMIT_TRUST_PROXY=true` honors `X-Forwarded-For`/`X-Real-IP`
- Responses carry `X-RateLimit-Limit`, `X-RateLimit-Remaining`, `X-RateLimit-Reset`; denials are `429` problem+json with `Retry-After`
- Backend errors fail open by default (`RATELIMIT_FAIL_OPEN=true`); set false for `503` instead
- Entries are swept once per window so memory tracks active clients, not every client ever seen
- Global chain runs before route auth, so `user` keys are only known when the limiter is mounted per route after `RequireAuth`

#### Response cache
- Opt-in (`CACHE_ENABLED=false` by default): add per route where caching is safe, or enable globally after reviewing what gets cached
- `CacheStore` is the backend contract (`Get`, `Set`); `MemoryCache` is bounded and evicts the entries closest to expiry
- Only `GET`/`HEAD` (`CACHE_METHODS`, default `GET,HEAD`); responds with `X-Cache: HIT|MISS`
- Never stores `Set-Cookie` responses, `Cache-Control: private`/`no-store`, non-200 responses, or flushed/streaming responses; bodies over `CACHE_MAX_BODY_BYTES` bypass caching
- Shared cache skips requests with `Authorization`, any `Cookie` header, or a resolved principal; per-user cache (`CACHE_KEY=path+user`) requires a resolved principal and therefore must run after auth middleware
- Key is method + path + query + configured `CACHE_VARY` headers (+ user id for `path+user`)

### Auth
- Lives entirely in `lib/auth` (models, service, middleware, huma routes, embedded migrations); `internal` only holds project entities and extensions
- `internal` extends users without touching the auth schema: `users.metadata` JSON first, `internal/models/profile.go` second; an adapter interface for a separate user model was rejected
- `auth.New(db, cfg, log, opts...)` validates config before wiring; options `WithSigner`, `WithSender`, `WithClock` override defaults; `App.InitAuth(cfg.Auth)` builds it with the logger and auto-detected SQL dialect
- Opinionated defaults, all overridable through `AUTH_*` env or code options:
  - JWT `hs256` (secret >= 32 bytes) or `eddsa` (PKCS#8 Ed25519 PEM at `AUTH_JWT_KEY_FILE`); audience `web`; access TTL `15m`
  - Session TTL `168h`; cookie transport and bearer transport both enabled
  - Password policy: argon2id PHC, min 12, max 128 bytes, no composition rules; SHA-256 pre-hash above max
  - 5 consecutive failed sign-ins lock the account for `15m`; sign-in returns `ErrInvalidCredentials` for unknown email and wrong password, with a dummy argon2 verify on unknown email to equalize timing
  - Email verification advisory (`AUTH_REQUIRE_VERIFIED=false`); auto sign-in after sign-up (`AUTH_AUTO_LOGIN=true`) is skipped when verification is required
- Token model: the cookie (and refresh token) carries an opaque session token whose hash is stored, so revocation is instant; the JWT is a short-lived stateless view for native/CLI bearer clients
- Routes registered by `auth.RegisterRoutes(api, auth.Deps{Service, Log})`:
  - `POST /auth/sign-up` -> 201 user + session cookie; `POST /auth/sign-in` -> 200 user + cookie
  - `POST /auth/token` -> `{accessToken, refreshToken, expiresIn}` for API clients; `POST /auth/token/refresh` rotates the refresh token
  - `POST /auth/sign-out` revokes the session and clears the cookie; `GET /auth/session` returns the current user
  - `POST /auth/verify-email`, `POST /auth/resend-verification`; `POST /auth/forgot-password` (always 204, unknown emails ignored), `POST /auth/reset-password` (revokes all sessions)
  - Email links point to the frontend routes `/verify-email?token=...` and `/reset-password?token=...` under `AUTH_BASE_URL`; the SPA consumes the token and calls the `POST` API endpoints (the template app implements both routes)
  - `Set-Cookie` is returned through a huma output field `SetCookie []string \`header:"Set-Cookie"\``; no raw `ResponseWriter` needed
  - Password hashes never appear in JSON responses
- CSRF: `AUTH_CSRF=true` by default; `auth.CSRF(cfg.Auth)` is in the global chain and enforces double-submit protection on unsafe cookie-session requests (readable `csrf` cookie + `X-CSRF-Token` header, constant-time compare); bearer requests, anonymous requests and `AUTH_CSRF=false` bypass; safe requests issue the cookie; `GET /auth/csrf` returns `{csrfToken}` and issues the cookie via helper when middleware is not installed
- Guards: `auth.RequireAuth`, `auth.Optional`, `auth.RequireRole(roles...)` for chi routers; `auth.HumaMiddleware`, `auth.HumaOptional`, `auth.HumaRequireRole` for huma operations. They depend on `auth.Authenticator` (`AuthenticateAccessToken`, `AuthenticateSession`, `Config()`), which `*auth.Service` satisfies
- `auth.PrincipalFromContext(ctx)` works for both chi and huma middleware; huma uses `huma.WithValue` to propagate the principal
- Email: `Sender` interface with `LogSender` default (links are logged in development); plug SMTP/Resend via `WithSender`
- Migrations: `lib/auth/migrations/00001_auth.sql` (`users`, `sessions`, `verifications`, hashes only); append-only, applied by goose with table `goose_auth_version` before project migrations. OAuth/accounts table is deferred to a later migration (`00002`)
- `Config()` exposes effective config; `PurgeExpiredSessions(ctx)` deletes expired/revoked rows for a periodic job

### File uploads
- `lib/uploads` is opt-in (`UPLOADS_ENABLED=false` by default; `.env.example` documents it commented and the local `.env.local` opts in with `UPLOADS_ENABLED=true`); disabled uploads register no routes and create no directories
- Upload is a route-registerable module plus a transport-agnostic service/storage layer, not a global middleware:
  - `uploads.Service` validates and saves/opens/deletes files over `io.Reader`; no `huma` or `chi` types in the service
  - `uploads.Store` is the backend contract; `LocalStore` writes atomically under `UPLOADS_DIR` (`./data/uploads`) with UUIDv7 names and safe keys
  - `uploads.RegisterRoutes(api, uploads.Deps{Service, Auth, Log})` mounts `POST /api/uploads` (authenticated, multipart `file`, Huma `MultipartFormFiles`) and `GET {UPLOADS_URL_PREFIX}/{name}` (`/uploads/{name}` by default)
- Default policy: only `image/jpeg`, `image/png`, `image/webp`, `image/gif`; 10 MiB per file; content type is detected by sniffing bytes, never trusted from the client; public reads are on by default (`UPLOADS_PUBLIC_READ=true`)
- `GET /uploads/{name}` streams the stored file with `Content-Type`, `Content-Length`, `X-Content-Type-Options: nosniff`; private reads require auth; upload returns `{file:{id,name,url,contentType,size}}`
- Env: `UPLOADS_ENABLED`, `UPLOADS_DRIVER=local`, `UPLOADS_DIR`, `UPLOADS_MAX_BYTES`, `UPLOADS_ALLOWED_TYPES`, `UPLOADS_URL_PREFIX`, `UPLOADS_PUBLIC_READ`
- Local data layout: SQLite at `./data/db/app.db` and uploads at `./data/uploads` (`/data/` is gitignored); `mise run db:up` creates the SQLite parent directory and the upload service creates `UPLOADS_DIR` when enabled
- Template app: cars have optional `imageUrl` (`internal/db/migrations/00002_car_images.sql`); seed listings use Unsplash photo URLs; the SPA uploads photos through `POST /api/uploads` and stores the returned URL on the listing

### Proxy and static server
- Both are free functions over the router (`lib.WithProxy(app.Router, ...)`, `lib.WithStaticServer(app.Router, ...)`), registered after API routes because they mount at `/` (or a `Root` prefix) with a catch-all
- `WithProxy`: reverse proxy to `TargetURL` using `httputil.ReverseProxy` (path/query/headers and WebSocket upgrades pass through); `WithCredentials` echoes `Origin`, sets `Access-Control-Allow-Origin` + `Access-Control-Allow-Credentials`, and answers preflight locally; upstream failures log and return `502` problem+json; invalid URL/root fails at startup
- `WithStaticServer`: validates `TargetPath` at startup; serves files via `http.ServeContent` (range/conditional requests preserved); directories resolve to `index.html`; `IsSPA` falls back to `index.html` only for extensionless paths so a missing `.js` still 404s; non-GET/HEAD returns `405`; `Root` mounts under a prefix

### Template app (example, not boilerplate)
- The car marketplace and Alpine.js SPA below are a worked example demonstrating the boilerplate, not features to keep verbatim. Replace the car domain (`internal/models/car.go`, `internal/services/car.go`, `internal/routes/car.go`, car migrations/seed) and `web/` with your domain and frontend (React/Vue/Svelte SPAs, SSR views, or none). `lib/*`, the composition order in `cmd/api`, and the API/OpenAPI contract are the boilerplate.
- The repo ships a runnable car selling API in `cmd/api/main.go`, `internal/app`, `internal/models/car.go`, `internal/services/car.go`, `internal/routes/car.go` and `web/` (no-build HTML + CSS + Alpine.js SPA)
- `cmd/api/main.go` uses SQLite (`modernc.org/sqlite`), `lib.ConfigFromEnv`, `app.New`, `InitServices`, `SetupMiddlewares`, `auth.RegisterRoutes`, `routes.RegisterCarRoutes`, `lib.WithStaticServer` and then `a.Run()` through `humacli` (host/port flags or `SERVICE_HOST`/`SERVICE_PORT`, graceful `SIGINT`/`SIGTERM`)
- API: `GET /api/cars`, `GET /api/cars/{id}` public; `POST /api/cars`, `PUT /api/cars/{id}`, `DELETE /api/cars/{id}` require a session cookie or bearer token via `auth.HumaMiddleware`; uploads are wired through `internal/app` and `uploads.RegisterRoutes` (see File uploads)
- Auth API routes are mounted at `/auth/*`; the SPA at `/` handles `/verify-email?token=...` and `/reset-password?token=...` and calls the auth POST endpoints
- Cars have `sellerId`; `POST` sets it from the auth principal, and `PUT`/`DELETE` allow only the owner or an `admin` (`models.ErrCarForbidden` -> `403`); the SPA only shows Edit/Delete when `canManage(car)`
- The SPA uses the Clean design tokens (white surface, #3B82F6 primary accent, 8pt spacing, Roboto/Poppins/Inconsolata, 44px controls, visible focus, reduced-motion support) and has loading, empty, error, signed-out and signed-in states
- Cache is wired with the default in-memory store (`CACHE_ENABLED=true` in `.env.example`); entries are TTL-based and shared cache entries skip cookie/authorization requests, so mutations are not invalidated immediately (use a short TTL or disable cache per route when that matters)
- Migrations: `lib/auth/migrations/00001_auth.sql` (table `goose_auth_version`) and `internal/db/migrations/00001_cars.sql`
- Seed: `internal/db/seed.sql` (SQLite-idempotent `INSERT OR IGNORE` + image URL backfill) adds six listings with Unsplash images and the demo account `seller@example.com` / `correct horse battery staple`; `mise run db:seed` runs it with `usql` against `DATABASE_URL`
- Local data lives under `./data/db/app.db`, `./data/uploads`, `./data/logs/app.log` (gitignored); `mise run db:up` creates the SQLite parent directory before migrations
- Run:
```sh
cp .env.example .env.local
mise install
mise run prepare-tools   # builds ./tmp/bin/{commentcheck,configure}
mise run hooks           # optional: lefthook hooks
mise run db:up
mise run db:seed
mise run dev             # Air live reload, or run `go run ./cmd/api`
```
- Containers: `Dockerfile`, `docker-entrypoint.sh` and `docker-compose.yml` provide a multi-stage Go/Alpine image with goose + SQLite, persistent `/app/data` volume, entrypoint migrations, optional seed (`SEED_ON_START`) and a healthcheck; override `AUTH_SECRET`/`AUTH_COOKIE_SECURE` for production
- Configure commands add new resources to the existing project (see below)

### Configure
- `mise run prepare-tools` builds developer tools into `./tmp/bin` (`commentcheck`, `configure`); `mise run configure car --fields name:string,price:int` builds and runs the resource generator
- `./tmp/bin/configure car ...` / `go run ./scripts/configure car ...` adds a resource to an existing project (it does not create a new project)
- Generates `internal/models/car.go` (CRUD free functions over `libmodels.Querier` with UUIDv7 IDs, timestamps and `?` placeholders), `internal/services/car.go` (`CarService` with `*sql.DB` and `*slog.Logger`) and `internal/routes/car.go` (huma CRUD routes at `/cars` with response wrappers and error mapping)
- Entity accepts snake, camel or Pascal case; pluralization is deliberately simple (`y` -> `ies`, `s/x/z/ch/sh` -> `es`, otherwise `s`); table/columns are snake, URL paths and tags are plural kebab, operation IDs are verb-kebab
- `--fields` is comma-separated `name:type` (`string`, `int`, `int64`, `float64`, `bool`, `time`); defaults to `name:string`; `id`, `createdAt` and `updatedAt` exist already and are rejected as fields
- Requires `go.mod` and `lib/models/querier.go`; refuses to overwrite existing files unless `--force`; prints the service wiring, route registration and `mise run db:create create_<table>` next steps
- Generated service passes `s.db` directly; wrap with `libmodels.WithDialect` if the project targets postgres and needs `$n` placeholder rebinding
- Templates live in `scripts/configure/templates/*.tmpl` and are embedded with `//go:embed`; edit the template files, not string literals in `main.go`
- `mise run configure <entity>` depends on `prepare-tools` and wraps `./tmp/bin/configure` for the current project

