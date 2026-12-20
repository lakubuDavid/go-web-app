---
title: Overview
weight: 2
---

`go-web-app` is a Go web application boilerplate built around `chi` (router),
`huma` v2 (OpenAPI-first API layer), `database/sql` and `goose` migrations. It
ships with a runnable car-marketplace **example** — including a no-build
Alpine.js SPA — that exercises the boilerplate pieces. The example app and
its frontend are not boilerplate features: replace the car domain and `web/`
with your own code (React, Vue, SSR, or no UI). See
[Examples]({{< relref "/docs/components/frontend/examples.md" >}}).

## Stack

| Concern | Choice |
|---|---|
| HTTP router | `github.com/go-chi/chi/v5` |
| API / OpenAPI | `github.com/danielgtaylor/huma/v2` (Scalar UI at `/docs`) |
| Database | `database/sql`; default driver `modernc.org/sqlite`, any driver can be blank-imported in `cmd` |
| Migrations | `goose` (project migrations + embedded auth migrations, separate version tables) |
| Auth | email/password, argon2id, opaque session cookie, JWT bearer tokens, double-submit CSRF, email verification, password reset |
| Logging | shared `slog` logger (`lib/logging`): level/format, file/stdout/both output, optional rotation; plus request-log and audit middleware |
| Jobs | opt-in Redis queue + persisted sequential workflows (`lib/jobs`, go-redis): retries with backoff, delayed jobs, dead-letter list |
| Middlewares | request IDs, panic recovery, CSRF, structured request log, audit events, rate limiting, response cache |
| Uploads | opt-in image upload service (`lib/uploads`): multipart `POST /api/uploads`, streaming `GET /uploads/{name}`, local store, size/type limits |
| Frontend | Boilerplate is API-first/OAS-first. Shipped **example**: `web/` Alpine.js SPA (no build step). React/Vue/SSR are documented integration options, not included code |
| Tooling | `mise` tasks/tooling (Go, goose, Air, usql, lefthook, gitleaks), comment checker, configure tool, `npx` project scaffolder (`npm/`) |

## Architecture at a glance

```text
cmd/api/main.go                    composition root: config, wiring, routes, static
  └─ internal/app                  project App embedding *lib.App, owns project services
       ├─ internal/models          EXAMPLE domain structs + CRUD over lib/models.Querier
       ├─ internal/services        EXAMPLE business logic over *sql.DB
       ├─ internal/routes          EXAMPLE huma/chi route registration
       └─ internal/db              EXAMPLE schema, seed, goose migrations (auth schema stays in lib)
  └─ lib                           reusable plumbing (never imports internal)
       ├─ lib/auth                 auth service, CSRF, huma routes, guards, embedded migrations
       ├─ lib/middlewares          request logging, audit, rate limit, cache
       ├─ lib/logging              shared slog destination + rotation (LOG_*)
       ├─ lib/jobs                 opt-in Redis queue + workflows (JOBS_*)
       ├─ lib/models               Querier + SQL dialect rebinding
       ├─ lib/uploads              opt-in upload service, LocalStore, Huma routes
       ├─ lib/static.go            static/SPA server
       └─ lib/proxy.go             dev reverse proxy
web/                               EXAMPLE Alpine SPA (replaceable; catalog, auth, photo upload)
data/                              local DB, uploads and logs (gitignored)
scripts/                           configure and commentcheck developer tools
npm/                               create-go-web-app npx project scaffolder (removed from generated projects)
```

See [concepts/architecture]({{< relref "/docs/concepts/architecture.md" >}}) for the dependency
rules and direction of imports.

## Feature matrix

Status legend: **Required** = always on; **Opt-out** = on by default, can be
disabled; **Opt-in** = off by default, can be enabled; **Not included** = no
implementation; **Example only** = shipped demo/reference code (car app,
Alpine SPA) that is safe to delete or replace and is not a boilerplate
feature. See the [status legend]({{< relref "/docs/_index.md#status-legend" >}}).

### Core runtime

| Feature | State | Env-backed | Config-backed | Default / notes |
|---|---|---|---|---|
| chi router + huma API shell | Required | no | no | Allocated by `lib.NewApp(cfg)`; code-only |
| HTTP server, host/port, graceful shutdown | Required | yes (`SERVICE_HOST`, `SERVICE_PORT`) | no | CLI flags `--host`/`--port` override env; defaults `127.0.0.1:8080`; 10s shutdown on SIGINT/SIGTERM |
| Config loading and startup validation | Required | yes (all variables) | yes (`lib.With*` options) | Precedence: code options > process env > `.env.local` > `.env` > defaults; invalid config fails at startup |
| `.env` file loading | Required in `cmd/api` | yes (`.env.local`, `.env`) | no | Existing process env always wins; `.env.local` loaded before `.env` |
| Database connection + pool | Required | yes (`DB_DRIVER`, `DATABASE_URL`, `DB_DSN`, `DB_MAX_*`) | yes (`DatabaseConfig`, `WithDatabase`) | Empty driver fails startup; ping timeout 10s |
| Migrations (goose) | Required operationally | yes (`GOOSE_DRIVER`, `GOOSE_DBSTRING` for mise/goose) | no | Not run at app startup; use `mise run db:up` / `db:down` / `db:status` |
| Seed data | Opt-in | uses `DATABASE_URL` | no | `mise run db:seed`; SQLite-idempotent seed for demo cars and demo account |
| Static file / SPA server | Required helper | no | yes (`StaticServerOptions` in code) | Generic helper; the example wiring mounts `./web` with `IsSPA: true` in `cmd/api` |
| Example Alpine SPA (`web/`) | Example only | no | no | Shipped demo frontend: served at `/`, no build step. Replace with React/Vue/SSR/any client — not a boilerplate feature |
| Dev reverse proxy | Opt-in (library) | no | yes (`ProxyOptions`) | Not wired in `cmd/api`; call `lib.WithProxy` in code when using Vite or similar |
| React / Vue / Svelte SPAs | Not included | no | no | Documented integration paths (Vite dev proxy or `dist/` via static server); no source shipped |
| SSR views (Go template/templ, Next, Nuxt, SvelteKit, Astro) | Not included | no | no | Documented around a `RegisterViewRoutes` base pattern; no view code shipped |
| File uploads (`lib/uploads`) | Opt-in | yes (`UPLOADS_ENABLED`, `UPLOADS_*`) | yes (`uploads.Config`, `WithUploads`) | Off by default; when enabled registers `POST /api/uploads` and `GET /uploads/{name}`, stores under `./data/uploads`, sniffs content type, 10 MiB limit |
| Listing photos | Opt-in (via uploads) | uses `UPLOADS_*` | yes (`imageUrl` field) | `cars.image_url` column (`00002_car_images.sql`); SPA uploads and sets `imageUrl` |
| Listing ownership (example) | Example only | no | yes (`sellerId` in code) | `cars.seller_id` (`00003_car_ownership.sql`); create stamps the principal, update/delete allow owner or `admin` (`403` otherwise) |

### Observability

| Feature | State | Env-backed | Config-backed | Default / notes |
|---|---|---|---|---|
| Request ID | Required | no | no | Always in chain; reuses/generates `X-Request-ID`, exposed on context and response |
| Panic recovery | Required | no | no | Always in chain; logs stack, returns `500` problem+json |
| Request logging | Opt-out | yes (`LOGGING_ENABLED`, `LOGGING_TRUST_PROXY`) | yes (`LoggingConfig`, `Skip` func) | Enabled middleware; destination/format/level come from `lib/logging` (`LOG_*`) |
| Application log destination | Required | yes (`LOG_LEVEL`, `LOG_FORMAT`, `LOG_OUTPUT`, `LOG_DIR`, `LOG_FILE`) | yes (`logging.Config`, `WithLogs`) | Default JSON to `./data/logs/app.log`; `stdout`/`both` for containers and local dev |
| Log rotation | Opt-in | yes (`LOG_ROTATION`, `LOG_MAX_SIZE_MB`, `LOG_MAX_BACKUPS`, `LOG_MAX_AGE_DAYS`, `LOG_COMPRESS`) | yes (`logging.Config`) | Off by default; size-based rotation via lumberjack when enabled |
| Audit logging | Opt-out | yes (`AUDIT_ENABLED`, `AUDIT_SINK`, `AUDIT_FILE`, `AUDIT_METHODS`, `AUDIT_TRUST_PROXY`) | yes (`AuditConfig`, `WithAuditSink`) | Enabled; sink `log` by default; `file` writes JSON lines with 0600 |
| Audit file sink | Opt-in | yes (`AUDIT_SINK=file`, `AUDIT_FILE`) | yes (`Sink`, `File`) | Off unless `AUDIT_SINK=file` |
| Request logging sample/audit skip | Opt-in | no | yes (`Skip` func fields) | Not set in template |

### Limits, caching, docs

| Feature | State | Env-backed | Config-backed | Default / notes |
|---|---|---|---|---|
| Rate limiting | Opt-out | yes (`RATELIMIT_*`) | yes (`RateLimitConfig`, `WithRateLimit`, pluggable `Limiter`) | Enabled; fixed window 300/min per IP, fail-open |
| Rate limit strategies | Opt-out (tunable) | yes (`RATELIMIT_STRATEGY`) | yes (`Strategy`) | `fixed` default; `sliding`, `token` available |
| Response cache | Opt-in | yes (`CACHE_*`) | yes (`CacheConfig`, `WithCache`, pluggable `CacheStore`) | Library default off; the template `.env.example` sets `CACHE_ENABLED=true` |
| OpenAPI spec + Scalar UI | Opt-out | yes (`OPENAPI_ENABLED`) | yes (`OpenAPIConfig`, `WithOpenAPI`) | Enabled; `/docs`, `/openapi*`, `/schemas/*`; `cmd/api` also enables it explicitly |
| Protected OpenAPI routes | Opt-in | yes (`OPENAPI_PROTECTED`) | yes (`Protected`, `WithOpenAPI`) | Off; requires cookie or bearer auth on docs/spec routes only |

### Background jobs

| Feature | State | Env-backed | Config-backed | Default / notes |
|---|---|---|---|---|
| Redis job queue | Opt-in | yes (`JOBS_ENABLED`, `JOBS_REDIS_URL`/`REDIS_URL`, `JOBS_QUEUE`) | yes (`jobs.Config`, `WithJobs`) | Off by default; when enabled `cmd/api` runs workers around `a.Run()` (drained on shutdown) |
| Retries, delay, dead-letter | Opt-in (tunable) | yes (`JOBS_MAX_RETRIES`, `JOBS_BACKOFF`, `JOBS_MAX_BACKOFF`, `JOBS_VISIBILITY_TIMEOUT`, `JOBS_POLL_INTERVAL`) | yes (`jobs.Config`, `WithDelay`, `WithMaxRetries`) | At-least-once; exponential backoff, visibility leases, dead list with `last_error` |
| Sequential workflows | Opt-in | yes (`JOBS_WORKFLOW_TTL`) | yes (`RegisterWorkflow`, `StartWorkflow`) | Persisted JSON state in Redis; retries resume at the failed step; steps must be idempotent |

### Auth

| Feature | State | Env-backed | Config-backed | Default / notes |
|---|---|---|---|---|
| Auth service + routes | Required in template | yes (`AUTH_*`) | yes (`auth.Config`, `WithAuth`) | Wired in `cmd/api`; required for protected routes |
| JWT signing | Required when auth is on | yes (`AUTH_JWT_ALG`, `AUTH_SECRET`, `AUTH_JWT_KEY_FILE`, `AUTH_AUDIENCE`, `AUTH_ACCESS_TTL`) | yes (`JWTAlgorithm`, `Secret`, `JWTKeyFile`, `WithSigner`) | `hs256` with secret ≥ 32 bytes; `eddsa` is opt-in via algorithm + key file |
| Session cookie transport | Opt-out | yes (`AUTH_COOKIE_NAME`, `AUTH_COOKIE_SECURE`, `AUTH_COOKIE_SAMESITE`) | yes (`CookieName`, `CookieSecure`, `CookieSameSite`) | Enabled by default via `AUTH_TRANSPORTS=cookie,bearer` |
| Bearer token transport | Opt-out | yes (`AUTH_TRANSPORTS`) | yes (`Transports`) | Enabled by default; also gates accepting `Authorization: Bearer` |
| CSRF protection | Opt-out | yes (`AUTH_CSRF`, `AUTH_CSRF_COOKIE_NAME`) | yes (`CSRFEnabled`, `CSRFCookieName`, `auth.CSRF`) | On by default; double-submit `X-CSRF-Token` on cookie-session mutations, `GET /auth/csrf` issues the token; bearer requests bypass |
| Email/password sign-up and sign-in | Required in template | yes (policy vars) | yes | Argon2id PHC hashes; `POST /auth/sign-up`, `/auth/sign-in` |
| Password policy | Required (tunable) | yes (`AUTH_PASSWORD_MIN`, `AUTH_PASSWORD_MAX`, `AUTH_ARGON2_*`) | yes (`PasswordMin`, `PasswordMax`, `Argon2`) | Min 12, max 128 bytes, no composition rules |
| Account lockout | Opt-out | yes (`AUTH_LOCK_AFTER`, `AUTH_LOCK_FOR`) | yes (`LockAfter`, `LockFor`) | On by default: 5 failures → 15m lock; `AUTH_LOCK_AFTER=0` disables |
| Email verification (send link + verify endpoint) | Required in auth flow | yes (`AUTH_VERIFY_TTL`, `AUTH_BASE_URL`) | yes (`VerifyTTL`, `BaseURL`) | Verification email sent at sign-up; `POST /auth/verify-email` |
| Require verified email to sign in | Opt-in | yes (`AUTH_REQUIRE_VERIFIED`) | yes (`RequireVerifiedEmail`) | Off by default; also skips auto-login at sign-up |
| Password reset | Required in auth flow | yes (`AUTH_RESET_TTL`, `AUTH_BASE_URL`) | yes (`ResetTTL`, `BaseURL`) | Always registered; revokes all sessions on reset |
| Auto-login after sign-up | Opt-out | yes (`AUTH_AUTO_LOGIN`) | yes (`AutoLogin`) | On; skipped when verification is required |
| Default role for new users | Required (tunable) | yes (`AUTH_DEFAULT_ROLE`) | yes (`DefaultRole`) | `user` |
| Role guards (`RequireRole`, `HumaRequireRole`) | Opt-in (library) | no | yes (applied in code) | Shipped but not applied to any template route |
| Custom email sender | Opt-in | no | yes (`auth.WithSender` to `auth.New`) | Default `LogSender` writes emails to the log; see how-to [plug an email sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}}) |
| Session cleanup job | Not included | no | no | `Service.PurgeExpiredSessions` exists; no scheduler wired (register a `lib/jobs` handler when jobs are enabled) |

### Tooling

| Feature | State | Env-backed | Config-backed | Default / notes |
|---|---|---|---|---|
| Project scaffolder (`npm/`, `@lakubudavid/create-go-web-app`) | Opt-in | no | CLI flags | `npx @lakubudavid/create-go-web-app <name> [--bare] [--module <path>]`; git-clone based, rewrites module, fresh repo + initial commit. See [Create a project]({{< relref "/docs/components/tooling/create-project.md" >}}) |
| Configure tool (`scripts/configure`) | Opt-in | no | CLI flags | `mise run configure <entity> --fields ...` (builds `./tmp/bin/configure` first); adds resources inside an existing project |
| Comment checker (`scripts/commentcheck`) | Opt-in | yes (`COMMENTCHECK_*`) | yes (`commentcheck.toml`) | Run manually or through hooks |
| lefthook git hooks | Opt-in | no | yes (`lefthook.yml`) | Build tools and install with `mise run hooks` |
| gitleaks secret scan | Opt-in | no | yes (`.gitleaks.toml`) | Part of the pre-commit hook or run manually |
| mise tools and tasks | Opt-in (dev tooling) | yes (loads `.env`, `.env.local`) | yes (`mise.toml`, `.air.toml`) | Go, goose, Air (`mise run dev`), lefthook, gitleaks, usql; `mise run prepare-tools` builds `./tmp/bin/commentcheck` and `./tmp/bin/configure` |
| Docs site (Hugo + Hextra) | Required for docs | no | yes (`docs/hugo.yaml`, `docs/go.mod`) | Built from `docs/` and deployed to GitHub Pages by `.github/workflows/docs.yaml` |
| Container image + compose (`Dockerfile`, `docker-compose.yml`, `docker-entrypoint.sh`) | Opt-in | yes (`RUN_MIGRATIONS`, `SEED_ON_START`, `LOG_OUTPUT`, etc.) | no | Multi-stage Go/Alpine image with goose + SQLite, persistent `app-data` volume, entrypoint migrations/optional seed, healthcheck; see [Deploy]({{< relref "/docs/how-to/deploy.md" >}}) |

## Not included

These are deliberately absent or only provided as interfaces:

| Capability | Current state |
|---|---|
| OAuth / social login providers | Not implemented; accounts table deferred to a later auth migration |
| MFA / TOTP | Not implemented |
| SMTP / Resend email delivery | Not implemented; `auth.Sender` interface with `LogSender` default |
| Redis or shared rate limiter / cache | Not implemented; `middlewares.Limiter` and `middlewares.CacheStore` interfaces with in-memory defaults |
| Database or remote audit sink | Not implemented; `middlewares.AuditSink` interface with log and JSONL sinks |
| HTTPS / TLS termination | Not included; deploy behind a platform or reverse proxy and set `AUTH_COOKIE_SECURE=true` |
| Admin UI / user management endpoints | Not included; guards and model helpers exist |
| Session purge scheduler | Not included; call `PurgeExpiredSessions` from your own job (or a `lib/jobs` handler) |
| Automatic migrations at startup | Not included; run goose as a separate step/task |
| Frontend bundler / build pipeline | Not included; the shipped Alpine example is plain files + CDN. React/Vue/Svelte builds are your project code |
| React, Vue, Svelte, Next, Nuxt, SvelteKit or Astro apps | Not included; see [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}) |
| Go `html/template` / templ view routes | Not included; use the documented `RegisterViewRoutes` pattern in project code |
| User profile tables | Not included; extend via `users.metadata` JSON or a project-owned table |
| Object storage for uploads (S3/R2/GCS) | Not included; `uploads.Store` interface ships with `LocalStore` only |
| Non-Redis job backends / scheduled (cron) jobs | Not included; `lib/jobs` is Redis-only with delayed visibility, no cron scheduler |
| Upload deletion endpoint | Not included; `uploads.Service.Delete` exists in the service layer |

## Reading order

0. [Install]({{< relref "/docs/install/_index.md" >}}) — clone the template (npx, git, degit/tiged, giget) and run it.
1. [Tutorial]({{< relref "/docs/tutorial/_index.md" >}}) — build the worked example (car marketplace + Alpine SPA) step by step; the car app is an example, not the boilerplate.
2. [concepts/architecture]({{< relref "/docs/concepts/architecture.md" >}}) — what belongs in
   `lib` vs `internal` and how wiring flows.
3. [concepts/configuration]({{< relref "/docs/concepts/configuration.md" >}}) — precedence and the
   full environment reference.
4. [components/]({{< relref "/docs/components/_index.md" >}}) — what each package does.
5. [builtin routes/]({{< relref "/docs/routes/_index.md" >}}) — builtin endpoints (auth, uploads, system); example car routes live in the tutorial.
6. [how-to/]({{< relref "/docs/how-to/_index.md" >}}) — hands-on tasks.
