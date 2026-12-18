---
title: Routes
weight: 5
---

HTTP surface of the template app.

| Group | Page | Base paths |
|---|---|---|
| Auth | [auth]({{< relref "/docs/routes/auth.md" >}}) | `/auth/*` |
| Cars | [cars]({{< relref "/docs/routes/cars.md" >}}) | `/api/cars*` |
| Uploads | [uploads]({{< relref "/docs/routes/uploads.md" >}}) | `/api/uploads`, `/uploads/{name}` (opt-in) |
| System | [system]({{< relref "/docs/routes/system.md" >}}) | `/docs`, `/openapi*`, `/schemas/*`, `/` (SPA) |

Conventions shared by all routes:

- JSON request and response bodies (camelCase fields); uploads accept
  `multipart/form-data`.
- Errors are problem+json responses from Huma (or `writeProblem` in plain
  handlers) with a `title`, `status`, and optional `errors` detail list.
- Auth is per operation: cookie (`session`) or `Authorization: Bearer` token,
  gated by `AUTH_TRANSPORTS`.
- The global middleware chain (request id, logging, rate limit, audit, panic
  recovery, cache) wraps every route including these.
