---
title: Dev proxy
weight: 5
---

`lib.WithProxy(router, opts)` mounts a reverse proxy to a frontend dev server
(Vite, etc.) during development.

```go
lib.WithProxy(app.Router, lib.ProxyOptions{
    Root:            "/",
    TargetURL:       "http://localhost:5173",
    WithCredentials: true,
    Log:             app.Log,
})
```

| Option | Meaning |
|---|---|
| `Root` | Local URL prefix to proxy; default `/` |
| `TargetURL` | Upstream dev server URL; required, validated at startup |
| `WithCredentials` | Echo `Origin` for CORS with credentials and answer preflight requests locally |
| `Log` | Logger for upstream failures (default `slog.Default()`) |

Behavior:

- The target receives the original path and query via `httputil.ReverseProxy`;
  WebSocket upgrades pass through.
- Upstream failures are logged and return `502` problem+json.
- With `WithCredentials`, `OPTIONS` requests carrying
  `Access-Control-Request-Method` are answered locally with `204`, echoing
  `Access-Control-Allow-Origin`, `Access-Control-Allow-Credentials` and
  requested method/header lists.
- Mounts at the root (or prefix) as a catch-all, so register it after API
  routes.

Status: opt-in library helper, **not wired in `cmd/api`** in this template.
The template always uses the static server. The common pattern is to choose
per environment in `cmd/api`:

```go
if cfg.IsDev() {
    // lib.WithProxy(a.Router, ...) pointing at the frontend dev server
} else {
    // lib.WithStaticServer(a.Router, ...)
}
```

Config-backed (Go options only, no env variable).
