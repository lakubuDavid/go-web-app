---
title: lib
weight: 2
---

Reusable Go plumbing. `lib` never imports `internal`, so every package here
can be lifted into another project with only config and dependency wiring.

- [Auth]({{< relref "/docs/components/lib/auth.md" >}}) — accounts, sessions, JWTs, CSRF, guards, embedded migrations.
- [Middlewares]({{< relref "/docs/components/lib/middlewares.md" >}}) — request ID, request log, rate limit, audit, recovery, response cache.
- [OpenAPI]({{< relref "/docs/components/lib/openapi.md" >}}) — spec, Scalar docs and the protection gate.
- [Static server]({{< relref "/docs/components/lib/static-server.md" >}}) — static files with SPA fallback.
- [Dev proxy]({{< relref "/docs/components/lib/dev-proxy.md" >}}) — reverse proxy to a frontend dev server.
- [Uploads]({{< relref "/docs/components/lib/uploads.md" >}}) — opt-in image uploads (service + local store + routes).
- [Application logging]({{< relref "/docs/components/lib/logging.md" >}}) — shared `slog` destination, level/format and optional rotation (`LOG_*`).
- [Jobs & workflows]({{< relref "/docs/components/lib/jobs.md" >}}) — opt-in Redis queue and persisted sequential workflows (`JOBS_*`).
