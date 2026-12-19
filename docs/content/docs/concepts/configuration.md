---
title: Configuration
weight: 2
---

## Precedence

Highest to lowest:

1. **Code options** — `lib.WithName`, `WithDatabase`, `WithAuth`,
   `WithOpenAPI`, `WithRateLimit`, `WithCache`, `WithLogging`, `WithAudit`,
   `WithUploads`, `WithJobs`, `WithLogs` passed to
   `lib.ConfigFromEnv(...)`.
2. **Process environment variables**.
3. **`.env.local`** (not committed; loaded first by `cmd/api`).
4. **`.env`** (not committed; loaded second, does not override `.env.local`).
5. **Defaults** — `DefaultConfig()`, `DefaultOpenAPIConfig()`,
   `DefaultRateLimitConfig()`, `DefaultCacheConfig()`, `DefaultLoggingConfig()`,
   `DefaultAuditConfig()`, `uploads.DefaultConfig()`, `jobs.DefaultConfig()`,
   `logging.DefaultConfig()`, `auth.DefaultConfig()`.

`mise.toml` also loads `.env` and `.env.local` for tasks and goose. Existing
process environment always wins over file values.

## Validation

- `lib.ConfigFromEnv` overlays environment (without validating each piece),
  applies options, then calls `Config.Validate()` once.
- Every section validates: auth, OpenAPI, rate limit, cache, audit, uploads,
  jobs, logs. Invalid values fail at startup, never on the first request.
  Disabled uploads/jobs configs validate even with zero fields; disabled CSRF
  (`AUTH_CSRF=false`) skips its cookie-name checks.
- `auth.OverlayEnv` deliberately skips validation so a code option can supply
  required values (for example `AUTH_SECRET`) before the single final
  validation.
- `ConnectDatabase` fails on an empty driver name; `InitAuth` fails without a
  logger or database; `SetupMiddlewares` fails without a logger.

## Env reference

### App

| Variable | Default | Notes |
|---|---|---|
| `APP_NAME` | `app` | Used in Huma config and logger output (template `.env.example`: `car-listings`) |
| `APP_VERSION` | `0.1.0` | API version |
| `APP_ENV` | `development` | `development` = `Config.IsDev()`; log format/output are controlled by `LOG_*` (see [application logs](#application-logs-liblogging)), not by `APP_ENV` |
| `SERVICE_HOST` | `127.0.0.1` | Huma CLI host; `--host` flag overrides |
| `SERVICE_PORT` | `8080` | Huma CLI port; `--port` flag overrides |

### Database

| Variable | Default | Notes |
|---|---|---|
| `DB_DRIVER` | (empty) | Required; must match a blank-imported `database/sql` driver. Template: `sqlite` |
| `DATABASE_URL` | falls back to `DB_DSN` | DSN passed to `sql.Open` |
| `DB_MAX_OPEN_CONNS` | `25` | Applied when > 0 |
| `DB_MAX_IDLE_CONNS` | `5` | Applied when > 0 |
| `DB_CONN_MAX_LIFETIME` | `30m` | Duration, applied when > 0 |

The template `.env.example` uses `DB_DRIVER=sqlite` with
`DATABASE_URL=./data/db/app.db`; `./data/` is gitignored and holds the local
SQLite database, uploads and logs.

Database config is also on `DatabaseConfig` (`Driver`, `DSN`, `MaxOpenConns`,
`MaxIdleConns`, `ConnMaxLifetime`) and `WithDatabase`.

### OpenAPI

| Variable | Default | Notes |
|---|---|---|
| `OPENAPI_ENABLED` | `true` | Enables `/docs`, `/openapi*`, `/schemas/*` |
| `OPENAPI_PROTECTED` | `false` | Requires cookie/bearer auth on those paths |

Also `OpenAPIConfig{Enabled, Protected}` and `WithOpenAPI`. `cmd/api` itself
passes `WithOpenAPI(Enabled: true, Protected: false)`.

### Auth

| Variable | Default | Notes |
|---|---|---|
| `AUTH_BASE_URL` | `http://localhost:8080` | Base for links in emails |
| `AUTH_AUDIENCE` | `web` | JWT `aud` claim |
| `AUTH_JWT_ALG` | `hs256` | `hs256` or `eddsa` (`ed25519` accepted as alias) |
| `AUTH_SECRET` | (empty) | Required for `hs256`; minimum 32 bytes |
| `AUTH_JWT_KEY_FILE` | (empty) | Required for `eddsa`; PKCS#8 Ed25519 PEM path |
| `AUTH_ACCESS_TTL` | `15m` | Must be positive |
| `AUTH_SESSION_TTL` | `168h` | Must be positive |
| `AUTH_COOKIE_NAME` | `session` | Required when cookie transport is enabled |
| `AUTH_COOKIE_SECURE` | `false` | Set `true` in production HTTPS |
| `AUTH_COOKIE_SAMESITE` | `lax` | `lax`, `strict`, `none` |
| `AUTH_CSRF` | `true` | Double-submit CSRF on cookie-session mutations; bearer/anonymous requests bypass |
| `AUTH_CSRF_COOKIE_NAME` | `csrf` | Readable (non-HttpOnly) CSRF cookie; must differ from `AUTH_COOKIE_NAME` when CSRF is on |
| `AUTH_TRANSPORTS` | `cookie,bearer` | Comma list; at least one; values `cookie`, `bearer` |
| `AUTH_PASSWORD_MIN` | `12` | Minimum 8 enforced by validation |
| `AUTH_PASSWORD_MAX` | `128` | Must be >= min; longer inputs get SHA-256 normalized |
| `AUTH_ARGON2_MEMORY` | `65536` | KiB |
| `AUTH_ARGON2_TIME` | `3` | Iterations |
| `AUTH_ARGON2_THREADS` | `2` | Parallelism |
| `AUTH_LOCK_AFTER` | `5` | Consecutive failures; `0` disables lockout |
| `AUTH_LOCK_FOR` | `15m` | Lock duration; negative rejected |
| `AUTH_VERIFY_TTL` | `24h` | Verification token lifetime |
| `AUTH_RESET_TTL` | `1h` | Reset token lifetime |
| `AUTH_REQUIRE_VERIFIED` | `false` | Reject sign-in until verified; skips auto-login at sign-up |
| `AUTH_AUTO_LOGIN` | `true` | Open a session at the end of sign-up |
| `AUTH_DEFAULT_ROLE` | `user` | Must be non-empty |
| `AUTH_DB_DIALECT` | (empty) | `question` or `dollar`; empty = detect from driver |

All of these map to `auth.Config` fields (`BaseURL`, `Audience`,
`JWTAlgorithm`, `Secret`, `JWTKeyFile`, `AccessTTL`, `SessionTTL`,
`CookieName`, `CookieSecure`, `CookieSameSite`, `CSRFEnabled`,
`CSRFCookieName`, `Transports`, `PasswordMin`,
`PasswordMax`, `Argon2`, `LockAfter`, `LockFor`, `VerifyTTL`, `ResetTTL`,
`RequireVerifiedEmail`, `AutoLogin`, `DefaultRole`, `Dialect`) and
`WithAuth`.

`Argon2.KeyLen` (default 32) has no env variable; it is set only in Go code
through `auth.Config`.

### Uploads

File uploads are opt-in (`UPLOADS_ENABLED=false` by default). When disabled,
`uploads.RegisterRoutes` registers no routes and no upload directory is
created. Validation rejects invalid values at startup, except that a disabled
config ignores the remaining fields.

| Variable | Default | Notes |
|---|---|---|
| `UPLOADS_ENABLED` | `false` | Enables the service, `POST /api/uploads` and `GET {URL_PREFIX}/{name}` |
| `UPLOADS_DRIVER` | `local` | Storage driver; only `local` ships |
| `UPLOADS_DIR` | `./data/uploads` | Local storage directory; created when enabled |
| `UPLOADS_MAX_BYTES` | `10485760` | Per-file limit in bytes (10 MiB); must be positive |
| `UPLOADS_ALLOWED_TYPES` | `image/jpeg,image/png,image/webp,image/gif` | Comma-separated bare MIME types; detected from bytes, never trusted from the client |
| `UPLOADS_URL_PREFIX` | `/uploads` | URL prefix for the file route; must start with `/`, cannot be `/` |
| `UPLOADS_PUBLIC_READ` | `true` | When `false`, serving a file requires auth and omits the public cache header |

Config struct `uploads.Config` (`Enabled`, `Driver`, `Dir`, `MaxBytes`,
`AllowedTypes`, `URLPrefix`, `PublicRead`) on `lib.Config`, plus
`lib.WithUploads`. See [components/lib/uploads]({{< relref "/docs/components/lib/uploads.md" >}})
and [routes/uploads]({{< relref "/docs/routes/uploads.md" >}}).

### Jobs & workflows

Redis-backed jobs are opt-in (`JOBS_ENABLED=false` by default). When disabled,
`jobs.New` creates no Redis client, `Run` returns immediately, and
`Enqueue`/`StartWorkflow` return `ErrDisabled`. Handler/workflow registration
still works so wiring stays unconditional.

| Variable | Default | Notes |
|---|---|---|
| `JOBS_ENABLED` | `false` | Enables the Redis client and workers |
| `JOBS_REDIS_URL` | `redis://127.0.0.1:6379/0` | Parsed with go-redis; falls back to `REDIS_URL` when unset |
| `JOBS_QUEUE` | `default` | Key namespace `jobs:{queue}:...`; spaces, `:`, `*`, `?`, `&` rejected |
| `JOBS_CONCURRENCY` | `4` | Worker goroutines; must be positive when enabled |
| `JOBS_MAX_RETRIES` | `3` | Default retries per job; `attempts <= maxRetries` retries, then dead-letter |
| `JOBS_BACKOFF` | `1s` | Initial retry delay; exponential doubling, must be positive |
| `JOBS_MAX_BACKOFF` | `1m` | Retry delay cap; must be >= backoff |
| `JOBS_VISIBILITY_TIMEOUT` | `1m` | Claim lease; expired leases return to ready |
| `JOBS_POLL_INTERVAL` | `250ms` | Worker poll and delayed/lease maintenance tick |
| `JOBS_WORKFLOW_TTL` | `24h` | Persisted workflow state TTL in Redis |

Config struct `jobs.Config` (`Enabled`, `RedisURL`, `Queue`, `Concurrency`,
`MaxRetries`, `Backoff`, `MaxBackoff`, `VisibilityTimeout`, `PollInterval`,
`WorkflowTTL`) on `lib.Config`, plus `lib.WithJobs`. See
[components/lib/jobs]({{< relref "/docs/components/lib/jobs.md" >}}).

### Rate limit

| Variable | Default | Notes |
|---|---|---|
| `RATELIMIT_ENABLED` | `true` | Global middleware toggle |
| `RATELIMIT_STRATEGY` | `fixed` | `fixed`, `sliding`, `token` |
| `RATELIMIT_LIMIT` | `300` | Must be positive |
| `RATELIMIT_WINDOW` | `1m` | Must be positive |
| `RATELIMIT_BURST` | `0` | Token bucket capacity; `0` = `Limit`; cannot be negative |
| `RATELIMIT_KEY` | `ip` | `ip`, `user`, `route`, `ip+route` |
| `RATELIMIT_TRUST_PROXY` | `false` | Use `X-Forwarded-For` / `X-Real-IP` |
| `RATELIMIT_FAIL_OPEN` | `true` | Backend error allows request; `false` returns `503` |

Config struct `RateLimitConfig` and `WithRateLimit`.

### Cache

| Variable | Default | Notes |
|---|---|---|
| `CACHE_ENABLED` | `false` | Library default off; template `.env.example` sets `true` |
| `CACHE_TTL` | `30s` | Must be positive |
| `CACHE_MAX_ENTRIES` | `1000` | Must be positive |
| `CACHE_KEY` | `path` | `path` or `path+user` |
| `CACHE_METHODS` | `GET,HEAD` | Only GET/HEAD accepted |
| `CACHE_VARY` | (empty) | Comma list of request headers included in key |
| `CACHE_MAX_BODY_BYTES` | `1048576` | Must be positive |

Config struct `CacheConfig` and `WithCache`.

### Logging

| Variable | Default | Notes |
|---|---|---|
| `LOGGING_ENABLED` | `true` | Request log middleware |
| `LOGGING_TRUST_PROXY` | `false` | Use forwarded IP in log lines |

Config struct `LoggingConfig` (`Enabled`, `TrustProxy`,
`Skip func(*http.Request) bool`) and `WithLogging`.

### Application logs (`lib/logging`)

`LOG_*` builds the shared `slog` logger (`logging.New`, `lib.WithLogs`); it is
separate from the request-log middleware above. Defaults write JSON to
`./data/logs/app.log` with no rotation.

| Variable | Default | Notes |
|---|---|---|
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `LOG_FORMAT` | `json` | `json` or `text` |
| `LOG_OUTPUT` | `file` | `file`, `stdout`, or `both` (tee) |
| `LOG_DIR` | `./data/logs` | Created (`0750`) for file output |
| `LOG_FILE` | `app.log` | Base filename only (no path separators); opened `0600` |
| `LOG_ROTATION` | `false` | Enables size-based rotation via lumberjack |
| `LOG_MAX_SIZE_MB` | `50` | Must be positive when rotation is on |
| `LOG_MAX_BACKUPS` | `10` | Rotated files kept; must be >= 0 when rotation is on |
| `LOG_MAX_AGE_DAYS` | `30` | Rotated file max age; must be >= 0 when rotation is on |
| `LOG_COMPRESS` | `true` | Compress rotated files |

Config struct `logging.Config` (`Level`, `Format`, `Output`, `Dir`, `File`,
`Rotation`, `MaxSizeMB`, `MaxBackups`, `MaxAgeDays`, `Compress`) on
`lib.Config` as `Logs`, plus `lib.WithLogs`. See
[components/lib/logging]({{< relref "/docs/components/lib/logging.md" >}}).

### Audit

| Variable | Default | Notes |
|---|---|---|
| `AUDIT_ENABLED` | `true` | Audit middleware |
| `AUDIT_SINK` | `log` | `log` or `file` |
| `AUDIT_FILE` | (empty) | Required when `AUDIT_SINK=file`; `.env.example` suggests `./audit.jsonl` |
| `AUDIT_METHODS` | `POST,PUT,PATCH,DELETE` | Comma list of HTTP methods |
| `AUDIT_TRUST_PROXY` | `false` | Use forwarded IP in audit events |

Config struct `AuditConfig` (`Enabled`, `Methods`, `Sink`, `File`,
`TrustProxy`, `Skip`) and `WithAudit`.

### Tooling variables

| Variable | Read by | Notes |
|---|---|---|
| `GOOSE_DRIVER`, `GOOSE_DBSTRING` | goose via mise tasks | `sqlite3` + `./data/db/app.db` in `.env.example` |
| `COMMENTCHECK_CONFIG`, `COMMENTCHECK_PROFILE`, `COMMENTCHECK_BRANCH`, `COMMENTCHECK_LEVEL`, `COMMENTCHECK_TAGS`, `COMMENTCHECK_EXCLUDE`, `COMMENTCHECK_FAIL_ON` | comment checker / mise env | See [commentcheck]({{< relref "/docs/components/tooling/commentcheck.md" >}}) |

## Code options example

```go
cfg, err := lib.ConfigFromEnv(
    lib.WithOpenAPI(func(c *lib.OpenAPIConfig) { c.Protected = true }),
    lib.WithRateLimit(func(c *middlewares.RateLimitConfig) { c.Limit = 50 }),
)
```

Options run after environment overlay and before the single `Validate()` call.
