---
title: Components
weight: 4
---

The codebase is split into three tiers:

| Group | Path | Purpose |
|---|---|---|
| [Core]({{< relref "/docs/components/core/app.md" >}}) | `cmd/`, `internal/` | Project-specific wiring and the template app |
| [lib]({{< relref "/docs/components/lib/auth.md" >}}) | `lib/` | Reusable plumbing that never imports `internal` |
| [Frontend]({{< relref "/docs/components/frontend/web-spa.md" >}}) | `web/` | No-build Alpine.js SPA |
| [Tooling]({{< relref "/docs/components/tooling/mise.md" >}}) | `scripts/`, `mise.toml`, hooks | Developer commands and generators |

## Core

- [App]({{< relref "/docs/components/core/app.md" >}}) — `lib.App` embedding, `internal/app.App`, lifecycle and wiring order.
- [Models]({{< relref "/docs/components/core/models.md" >}}) — domain structs and CRUD functions over `Querier`.
- [Services]({{< relref "/docs/components/core/services.md" >}}) — business logic over `*sql.DB`.
- [Routes]({{< relref "/docs/components/core/routes.md" >}}) — registering huma operations and chi handlers.

## lib

- [Auth]({{< relref "/docs/components/lib/auth.md" >}}) — accounts, sessions, JWTs, verification, reset, guards, embedded migrations.
- [Middlewares]({{< relref "/docs/components/lib/middlewares.md" >}}) — request ID, request log, recovery, rate limit, audit, response cache.
- [OpenAPI]({{< relref "/docs/components/lib/openapi.md" >}}) — spec, Scalar docs and the protection gate.
- [Static server]({{< relref "/docs/components/lib/static-server.md" >}}) — static files with SPA fallback.
- [Dev proxy]({{< relref "/docs/components/lib/dev-proxy.md" >}}) — reverse proxy to a frontend dev server.
- [Uploads]({{< relref "/docs/components/lib/uploads.md" >}}) — optional file upload service, storage contract and routes.

## Frontend

- [Web SPA]({{< relref "/docs/components/frontend/web-spa.md" >}}) — Alpine.js page, routes and API usage.

## Tooling

- [Scaffold]({{< relref "/docs/components/tooling/scaffold.md" >}}) — generate model, service and routes for an entity.
- [Comment checker]({{< relref "/docs/components/tooling/commentcheck.md" >}}) — flag task markers in comments.
- [mise]({{< relref "/docs/components/tooling/mise.md" >}}) — tasks, tools and hook setup.
