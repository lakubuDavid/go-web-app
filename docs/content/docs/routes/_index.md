---
title: Routes
weight: 4
---

HTTP surface of the template app.

| Group | Page | Base paths |
|---|---|---|
| Auth | [auth.md]({{< relref "/docs/routes/auth.md" >}}) | `/auth/*` |
| Cars | [cars.md]({{< relref "/docs/routes/cars.md" >}}) | `/api/cars*` |
| System | [system.md]({{< relref "/docs/routes/system.md" >}}) | `/docs`, `/openapi*`, `/schemas/*`, `/` (SPA) |

Conventions shared by all routes:

- JSON request and response bodies (camelCase fields).
- Errors are problem+json responses from Huma (or `writeProblem` in plain
  handlers) with a `title`, `status`, and optional `errors` detail list.
- Auth is per operation: cookie (`session`) or `Authorization: Bearer` token,
  gated by `AUTH_TRANSPORTS`.
- The global middleware chain (request id, logging, rate limit, audit, panic
  recovery, cache) wraps every route including these.
