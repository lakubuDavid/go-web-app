---
title: Builtin routes
weight: 5
---

Builtin HTTP surface shipped with the boilerplate. Example resource routes
(the car marketplace under `/api/cars*`) are **not** documented here — they
are worked-example code; see the [tutorial]({{< relref "/docs/tutorial/_index.md" >}}).

| Group | Page | Base paths |
|---|---|---|
| Auth | [auth]({{< relref "/docs/routes/auth.md" >}}) | `/auth/*` |
| Uploads | [uploads]({{< relref "/docs/routes/uploads.md" >}}) | `/api/uploads`, `/uploads/{name}` (opt-in) |
| System | [system]({{< relref "/docs/routes/system.md" >}}) | `/docs`, `/openapi*`, `/schemas/*`, `/` (example SPA) |

Conventions shared by all routes:

- JSON request and response bodies (camelCase fields); uploads accept
  `multipart/form-data`.
- Errors are problem+json responses from Huma (or `writeProblem` in plain
  handlers) with a `title`, `status`, and optional `errors` detail list.
- Auth is per operation: cookie (`session`) or `Authorization: Bearer` token,
  gated by `AUTH_TRANSPORTS`.
- The global middleware chain (request id, logging, rate limit, audit, panic
  recovery, cache) wraps every route including these.
