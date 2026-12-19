---
title: Request lifecycle
weight: 5
---

What happens to an HTTP request once the server is running.

## Server entry

`App.Run()` starts Huma's CLI (`humacli`):

- Options: `--host` / `--port` flags or `SERVICE_HOST` / `SERVICE_PORT` env;
  defaults `127.0.0.1:8080`.
- HTTP server has `ReadHeaderTimeout: 5s`.
- SIGINT/SIGTERM triggers graceful shutdown with a 10s timeout.

## Middleware chain

Installed by `SetupMiddlewares` behind the dispatcher middleware from
`NewApp`, outermost first:

```text
RequestID
  → RequestLog
    → RateLimit
      → Audit
        → CSRF
          → Recover
            → Cache
              → router (huma operations + chi handlers)
```

| Layer | Reads | Writes | Disabled when |
|---|---|---|---|
| `RequestID` | incoming `X-Request-ID` | request header, context value, response header | never |
| `RequestLog` | `LoggingConfig`, principal capture, forwarded headers if `TrustProxy` | one log line (4xx warn, 5xx error) | `LoggingConfig.Enabled=false` |
| `RateLimit` | `RateLimitConfig`, `Limiter`, client IP / route / user | `X-RateLimit-*`, `429` + `Retry-After`, or `503` | `RateLimitConfig.Enabled=false` |
| `Audit` | `Auditor`, methods list, principal capture | `http.request` audit event | auditor disabled/nil |
| `CSRF` | `auth.Config`, session + CSRF cookies, `X-CSRF-Token` header | CSRF cookie on safe requests; `403` on mismatched cookie-session mutations | `AUTH_CSRF=false` (no-op); bearer/anonymous requests bypass |
| `Recover` | panic value | logged stack, `500` problem+json | never |
| `Cache` | `CacheConfig`, `CacheStore`, credentials | `X-Cache: HIT/MISS`, cached response | `CacheConfig.Enabled=false` |

`Skip func(*http.Request) bool` on logging, rate limit, audit and cache
bypasses the layer for matching requests.

## Principal propagation

Route auth runs inside the router, after the global chain. To let outer
observers see the identity:

1. `RequestLog` and `Audit` call `auth.CapturePrincipal(ctx)` and put a
   capture slot on the request context.
2. When `auth.RequireAuth` / `auth.HumaMiddleware` authenticates the request,
   it records the `Principal` on the context; recording walks any capture
   slots and updates them.
3. After the inner handler returns, `RequestLog` adds `user_id` and `Audit`
   adds actor/role when a principal was captured.

Because the global chain runs before route auth, rate limit keys of `user`
only have a principal when the limiter is mounted per route after
`RequireAuth`. Similarly `CACHE_KEY=path+user` must be mounted after auth.

## Route resolution

1. Huma operations registered via `huma.Register` (auth and cars APIs) and
   the OpenAPI/docs routes registered inside `NewApp` (unless disabled).
2. Chi handlers registered directly on `app.Router`.
3. Static server catch-all `/*` (or dev proxy when wired): GET/HEAD files, SPA
   fallback for extensionless paths, `404` for missing assets, `405` for other
   methods.
4. When OpenAPI is protected, the gate middleware created in `NewApp` matches
   only OpenAPI paths before handing off to the router.

## Error shape

Problem+json (`application/problem+json`):

```json
{ "title": "car not found", "status": 404 }
```

Huma adds a `detail` or `errors` list with per-field validation messages.
Unexpected errors log with context and return a generic `500` message so
internals never leak.
