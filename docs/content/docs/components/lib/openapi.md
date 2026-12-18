---
title: OpenAPI
weight: 3
---

Huma generates the OpenAPI description of every registered operation and
serves a Scalar UI.

## Config

```go
type OpenAPIConfig struct {
    Enabled   bool
    Protected bool
}
```

- Default: `Enabled: true`, `Protected: false` (`DefaultOpenAPIConfig`).
- Env: `OPENAPI_ENABLED`, `OPENAPI_PROTECTED` (`OpenAPIConfigFromEnv`).
- Code: `lib.WithOpenAPI(func(c *lib.OpenAPIConfig) { ... })`.
- `cmd/api/main.go` explicitly enables it with `Enabled: true, Protected: false`.

## Routes when enabled

| Path | What |
|---|---|
| `/docs` | Scalar documentation UI |
| `/openapi.json`, `/openapi.yaml` | OpenAPI document |
| `/openapi-3.0.json`, `/openapi-3.0.yaml` | OpenAPI 3.0 variants |
| `/schemas/*` | Schema endpoints registered by Huma |

When disabled, Huma registers none of these paths and they return 404;
application routes are unchanged.

## Protection

When `Enabled && Protected`, `lib.NewApp` installs a middleware before Huma
registers routes. It matches only the OpenAPI paths
(`isOpenAPIPath`) and runs `auth.RequireAuth` on them, so application and auth
routes stay untouched.

- Accepts either the session cookie or a bearer token according to
  `AUTH_TRANSPORTS`.
- Fails closed with `503` problem+json if a docs request arrives before
  `InitAuth` has run.
- Because the gate is part of the router, docs requests still pass through the
  whole app middleware chain and are logged/audited/limited like any route.

Status: Opt-out (`OPENAPI_ENABLED=true` default) and protection is opt-in
(`OPENAPI_PROTECTED=false` default). Both env- and config-backed.
