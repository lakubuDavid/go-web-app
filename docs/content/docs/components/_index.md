---
title: Components
weight: 5
---

The codebase is split into three tiers:

| Group | Path | Purpose |
|---|---|---|
| [Core]({{< relref "/docs/components/core/app.md" >}}) | `cmd/`, `internal/` | Project-specific wiring; the car domain here is an example |
| [lib]({{< relref "/docs/components/lib/auth.md" >}}) | `lib/` | Reusable plumbing that never imports `internal` |
| [Frontend]({{< relref "/docs/components/frontend/examples.md" >}}) | `web/` + your UI | Example frontends (Alpine shipped; React/Vue/SSR documented, not included) |
| [Tooling]({{< relref "/docs/components/tooling/mise.md" >}}) | `scripts/`, `npm/`, `mise.toml`, hooks | Developer commands and generators |

## Core

- [App]({{< relref "/docs/components/core/app.md" >}}) — `lib.App` embedding, `internal/app.App`, lifecycle and wiring order.
- [Models]({{< relref "/docs/components/core/models.md" >}}) — domain structs and CRUD functions over `Querier`.
- [Services]({{< relref "/docs/components/core/services.md" >}}) — business logic over `*sql.DB`.
- [Routes]({{< relref "/docs/components/core/routes.md" >}}) — registering huma operations and chi handlers.

## lib

- [Auth]({{< relref "/docs/components/lib/auth.md" >}}) — accounts, sessions, JWTs, CSRF, guards, embedded migrations.
- [Middlewares]({{< relref "/docs/components/lib/middlewares.md" >}}) — request ID, request log, recovery, rate limit, audit, response cache.
- [OpenAPI]({{< relref "/docs/components/lib/openapi.md" >}}) — spec, Scalar docs and the protection gate.
- [Static server]({{< relref "/docs/components/lib/static-server.md" >}}) — static files with SPA fallback.
- [Dev proxy]({{< relref "/docs/components/lib/dev-proxy.md" >}}) — reverse proxy to a frontend dev server.
- [Uploads]({{< relref "/docs/components/lib/uploads.md" >}}) — optional file upload service, storage contract and routes.
- [Application logging]({{< relref "/docs/components/lib/logging.md" >}}) — shared `slog` destination and rotation (`LOG_*`).
- [Jobs & workflows]({{< relref "/docs/components/lib/jobs.md" >}}) — opt-in Redis queue and persisted workflows (`JOBS_*`).

## Frontend

The boilerplate is API-first; frontends are examples/clients, not core
features. See [Examples]({{< relref "/docs/components/frontend/examples.md" >}})
for what to keep vs replace.

- [Examples]({{< relref "/docs/components/frontend/examples.md" >}}) — boilerplate vs demo app and the frontend decision flow.
- [Example: Alpine.js SPA]({{< relref "/docs/components/frontend/web-spa.md" >}}) — shipped `web/` page, routes and API usage.
- [Example: React SPA]({{< relref "/docs/components/frontend/react.md" >}}) — React + Vite via dev proxy or built `dist/` (not included).
- [Example: Vue SPA]({{< relref "/docs/components/frontend/vue.md" >}}) — Vue 3 + Vite via dev proxy or built `dist/` (not included).
- [Server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}) — Go `html/template` and `templ` with a `RegisterViewRoutes` base, plus Next/Nuxt/SvelteKit/Astro (not included).

## Tooling

- [Create a project]({{< relref "/docs/components/tooling/create-project.md" >}}) — `npx` scaffolder for a new project, with optional `--bare` template.
- [Configure]({{< relref "/docs/components/tooling/configure.md" >}}) — generate model, service and routes for an entity.
- [Comment checker]({{< relref "/docs/components/tooling/commentcheck.md" >}}) — flag task markers in comments.
- [mise]({{< relref "/docs/components/tooling/mise.md" >}}) — tasks, tools and hook setup.
