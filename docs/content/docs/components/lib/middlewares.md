---
title: Middlewares
weight: 2
---

Every middleware is a plain `func(http.Handler) http.Handler`, so it composes
with chi, `net/http` and Huma.

## Built-in chain

`lib.App.SetupMiddlewares(cfg)` installs, outermost first:

1. `RequestID()` — reuses inbound `X-Request-ID` or generates a UUID; sets it
   on the request context (`RequestIDFromContext`) and the response header.
2. `RequestLog(cfg.Logging, log)` — one structured line per request: request
   id, method, path, status, bytes, duration, IP, and `user_id` when an inner
   auth middleware resolved a principal. `4xx` logs warn, `5xx` error.
   Disabled via `LOGGING_ENABLED=false` or `LoggingConfig.Enabled=false`.
3. `RateLimit(limiter, cfg.RateLimit, log)` — see below.
4. `Audit(auditor)` — records mutating requests after the handler completes.
5. `auth.CSRF(cfg.Auth)` — double-submit CSRF for cookie-session mutations
   (no-op when `AUTH_CSRF=false`; bearer/anonymous requests bypass). See
   [auth model]({{< relref "/docs/concepts/auth-model.md#csrf" >}}).
6. `Recover(log)` — converts panics into a logged `500` problem+json response
   (re-panics `http.ErrAbortHandler`).
7. `Cache(store, cfg.Cache, log)` — opt-in response cache.

`middlewares.Chain(a, b, c)` composes explicitly; the first argument is
outermost.

## Rate limit

- Backend contract: `Limiter { Allow(ctx, key) (LimitDecision, error) }`.
  Shipped: `MemoryLimiter` (per-process state; use a shared backend for
  multi-instance deployments).
- Strategies: `fixed` (default), `sliding`, `token` (token bucket with `Burst`
  capacity, default `Burst = Limit`).
- Key modes: `ip` (default), `user` (falls back to IP when anonymous), `route`,
  `ip+route`.
- Response headers: `X-RateLimit-Limit`, `X-RateLimit-Remaining`,
  `X-RateLimit-Reset`; denial is `429` problem+json with `Retry-After`.
- Backend errors: fail open when `FailOpen` is true (default), else `503`.
- Memory entries are swept once per window.
- Huma form: `RateLimitHuma(api, limiter, cfg, log)` for `api.UseMiddleware`
  or `Operation.Middlewares`.

## Audit

- `Auditor` validates config and writes `AuditEvent` to an `AuditSink`.
- Sinks: `LogAuditSink` (structured slog line, default) and `JSONLAuditSink`
  (`AUDIT_SINK=file`, opens `AUDIT_FILE` in append mode with `0600`).
- Middleware records `http.request` events for configured methods (default
  `POST,PUT,PATCH,DELETE`) with outcome `success` / `failure`, actor, role,
  status, path, IP, duration and request id.
- Domain events: `app.Auditor.Record(ctx, middlewares.AuditEvent{Action: "user.deleted", Outcome: "success"})`;
  time, request id, actor and role fill from context when omitted.
- Plug a custom sink with `middlewares.WithAuditSink(sink)` passed to
  `middlewares.NewAuditor`.
- Disabled via `AUDIT_ENABLED=false`, `AuditConfig.Enabled=false` or a nil
  auditor.

## Response cache

- Off by default (`DefaultCacheConfig().Enabled == false`); the template
  `.env.example` sets `CACHE_ENABLED=true`.
- Backend contract: `CacheStore { Get, Set }`; shipped: `MemoryCache`, bounded
  by `MaxEntries`, evicting entries closest to expiry.
- Only `GET`/`HEAD` (default `CACHE_METHODS=GET,HEAD`); responses carry
  `X-Cache: HIT|MISS`.
- Never stores: non-200 responses, responses with `Set-Cookie`,
  `Cache-Control: private` or `no-store`, flushed/streaming responses, or
  bodies above `CACHE_MAX_BODY_BYTES`.
- Shared cache (`CACHE_KEY=path`) skips requests with `Authorization`, any
  `Cookie` header, or a resolved principal. Per-user cache
  (`CACHE_KEY=path+user`) requires a resolved principal, so it must run after
  auth middleware and cannot be served by the global chain for anonymous
  routes.
- Requests with `Cache-Control: no-store` bypass cache.
- Key = method + path + query + configured `VARY` headers (+ user ID for
  `path+user`).

## Per-route usage

```go
app.Router.With(
    auth.RequireAuth(app.Auth, app.Log),
    middlewares.RateLimit(limiter, cfg.RateLimit, app.Log),
    middlewares.Cache(cache, cfg.Cache, app.Log),
).Get("/api/me", handler)
```

## Configuration

Env variables and defaults: [concepts/configuration]({{< relref "/docs/concepts/configuration.md#logging" >}}),
[rate limit]({{< relref "/docs/concepts/configuration.md#rate-limit" >}}),
[audit]({{< relref "/docs/concepts/configuration.md#audit" >}}),
[cache]({{< relref "/docs/concepts/configuration.md#cache" >}}). Go config structs:
`LoggingConfig`, `RateLimitConfig`, `AuditConfig`, `CacheConfig` — each has a
`Skip func(*http.Request) bool` hook.
