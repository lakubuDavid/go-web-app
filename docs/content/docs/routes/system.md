---
title: System routes
weight: 3
---

Routes provided by the framework and template wiring, not by a project
resource.

## OpenAPI and docs

Enabled / disabled by `OPENAPI_ENABLED` (default enabled), protected by
`OPENAPI_PROTECTED` (default off).

| Method | Path | Needs auth when protected |
|---|---|---|
| GET | `/docs` | yes — Scalar UI |
| GET | `/openapi.json`, `/openapi.yaml` | yes — OpenAPI document |
| GET | `/openapi-3.0.json`, `/openapi-3.0.yaml` | yes — OpenAPI 3.0 variants |
| GET | `/schemas/*` | yes — Huma schema endpoints |

Without protection these are public. With protection, valid session cookie or
bearer token is required; `503` problem+json is returned if a docs request
arrives before auth initialization. Disabled means the paths return 404.

## Static SPA

Mounted at `/` by `lib.WithStaticServer` after API routes.

| Method | Path | Response |
|---|---|---|
| GET, HEAD | `/` | `web/index.html` |
| GET, HEAD | `/app.css`, `/app.js`, other existing files | the file |
| GET, HEAD | `/verify-email`, `/reset-password`, other extensionless unknown paths | `web/index.html` (SPA fallback) |
| GET, HEAD | unknown path with extension (e.g. `/missing.js`) | `404` |
| other | any path under `/` not matched by API routes | `405` problem+json with `Allow: GET, HEAD` |

Static files are public; the SPA handles auth client-side through the auth API
routes. See [components/frontend/web-spa.md]({{< relref "/docs/components/frontend/web-spa.md" >}}).
