---
title: Tutorial
weight: 4
cascade:
  params:
    reversePagination: false
---

The template ships with a working car-selling **example app**: a seeded
SQLite database, a JSON API for listings, account and session auth, optional
photo uploads, and an Alpine.js single-page frontend. This tutorial takes you
through that example layer by layer, in the order you would build it.

> [!IMPORTANT]
> The car marketplace, its seed data and the Alpine.js SPA are **worked
> examples, not boilerplate features**. The boilerplate is the Go `lib`
> packages, the composition pattern in `cmd/api`, and the API/OpenAPI
> contract. Keep steps 1–6 for the Go layers, then replace step 7 with
> React, Vue, Svelte, SSR, or your own client — see
> [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}).

Each step follows the same rhythm as classic learn-by-doing tutorials
([Django](https://docs.djangoproject.com/en/5.2/intro/tutorial01/),
[Go](https://go.dev/doc/tutorial/web-service-gin),
[Astro](https://docs.astro.build/en/tutorial/0-introduction/)): a short goal,
the files to open, the code that matters, commands to run, the **expected
output** to compare against, and a **Checkpoint** checklist before moving on.
If a checkpoint fails, stop and fix it there — later steps assume it. Every
external library in the stack is linked where it first appears and collected
in the stack table below.

> [!TIP]
> **How to follow along:** run the commands against the checked-out template
> while reading each file. Prefer typing a step from scratch? The same snippets
> let you rebuild the app in a fresh copy of the boilerplate.

## What the example builds

A marketplace where visitors can browse and search cars, sign in, publish a
listing with a photo, and edit or delete their own listings.

- Public reads: `GET /api/cars`, `GET /api/cars/{id}`
- Authenticated writes: `POST /api/cars`, `PUT /api/cars/{id}`, `DELETE /api/cars/{id}`
- Accounts: sign-up, sign-in, sign-out, session lookup, email verification, password reset, bearer tokens
- Photos: `POST /api/uploads`, served from `/uploads/{name}`
- Example SPA: `web/index.html`, `web/app.css`, `web/app.js` served at `/` (Alpine.js; replaceable)
- API docs: Scalar UI at `/docs`, OpenAPI at `/openapi.json`

## Prerequisites

| Tool | Version / purpose | Link |
|---|---|---|
| Go | 1.27+ | [go.dev](https://go.dev/doc/install) |
| mise | tool and task runner | [mise.jdx.dev](https://mise.jdx.dev/) |
| curl | API checks | [curl.se](https://curl.se/) |
| jq | pretty-print JSON responses (optional) | [jqlang.org](https://jqlang.org/) |
| Browser | test the SPA and API docs | any modern browser |

Basic Go knowledge (structs, functions, `context`) is assumed. No frontend
build tools are needed.

## The stack

Every library used by the boilerplate or its example app, and what it does
here. Rows marked *(example)* are demo frontend code, not boilerplate
features:

| Library / tool | Role in the app | Source |
|---|---|---|
| [Go](https://go.dev/doc/) + `net/http` | Language, standard HTTP server and clients | [pkg.go.dev/net/http](https://pkg.go.dev/net/http) |
| [chi](https://github.com/go-chi/chi) | Lightweight router; middleware composition | [chi docs](https://github.com/go-chi/chi#readme) |
| [Huma v2](https://huma.rocks/) | Typed operations, validation, OpenAPI generation | [huma.rocks](https://huma.rocks/) |
| [OpenAPI](https://www.openapis.org/) | Generated API description (`/openapi.json`, `/openapi.yaml`, 3.0 variants) | [spec](https://spec.openapis.org/oas/latest.html) |
| [Scalar](https://github.com/scalar/scalar) | Interactive API documentation UI at `/docs` | [scalar.com](https://scalar.com/) |
| [`database/sql`](https://pkg.go.dev/database/sql) | Driver-agnostic database access, connection pool | [Go docs](https://pkg.go.dev/database/sql) |
| [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) | Pure-Go SQLite driver (no CGO) | [package docs](https://pkg.go.dev/modernc.org/sqlite) |
| [SQLite](https://sqlite.org/) | Default local database | [sqlite.org](https://sqlite.org/) |
| [goose](https://github.com/pressly/goose) | SQL migrations with up/down and version tables | [goose docs](https://github.com/pressly/goose#readme) |
| [usql](https://github.com/xo/usql) | Runs `internal/db/seed.sql` against the database | [usql docs](https://github.com/xo/usql#readme) |
| [Argon2id](https://pkg.go.dev/golang.org/x/crypto/argon2) | Password hashing in PHC string format | [package docs](https://pkg.go.dev/golang.org/x/crypto/argon2) |
| [golang-jwt](https://github.com/golang-jwt/jwt) | HS256 / EdDSA access tokens | [jwt.io](https://jwt.io/introduction) |
| [google/uuid](https://github.com/google/uuid) | UUIDv7 identifiers for listings, users, uploads | [package docs](https://pkg.go.dev/github.com/google/uuid) |
| [godotenv](https://github.com/joho/godotenv) | Loads `.env.local` then `.env` | [package docs](https://pkg.go.dev/github.com/joho/godotenv) |
| [go-redis](https://redis.io/docs/latest/develop/clients/go-redis/) | Opt-in Redis job queue and workflow state (`lib/jobs`) | [redis.io](https://redis.io/docs/latest/develop/clients/go-redis/) |
| [lumberjack](https://github.com/natefinch/lumberjack) | Size-based log rotation behind `LOG_ROTATION=true` (`lib/logging`) | [GitHub](https://github.com/natefinch/lumberjack#readme) |
| [Alpine.js](https://alpinejs.dev/) *(example frontend only)* | Example SPA interactivity without a build step (loaded from CDN). Not part of the boilerplate; React/Vue/SSR can replace it | [alpinejs.dev](https://alpinejs.dev/start-here) |
| [Air](https://github.com/air-verse/air) | Live reload for `mise run dev` | [air docs](https://github.com/air-verse/air#readme) |
| [mise](https://mise.jdx.dev/) | Pins Go/goose/Air/lefthook/gitleaks/usql and defines tasks | [mise tasks](https://mise.jdx.dev/tasks/) |
| [lefthook](https://lefthook.dev/) + [gitleaks](https://github.com/gitleaks/gitleaks) | Optional git hooks: formatting, comments, secret scan | [lefthook.dev](https://lefthook.dev/) |
| [commentcheck](https://github.com/lakubuDavid/go-web-app/blob/main/scripts/commentcheck/main.go) | Flags unfinished task markers in comments and docs | [repo docs]({{< relref "/docs/components/tooling/commentcheck.md" >}}) |
| [Hugo](https://gohugo.io/) + [Hextra](https://github.com/imfing/hextra) | The documentation site you are reading | [gohugo.io](https://gohugo.io/documentation/) |

React, Vue, Svelte and SSR meta-frameworks are **not** used by the shipped
example. They are documented alternatives against the same API:
[React]({{< relref "/docs/components/frontend/react.md" >}}),
[Vue]({{< relref "/docs/components/frontend/vue.md" >}}),
[server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}})
(including a Go `html/template` / `templ` `RegisterViewRoutes` base), and the
full [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}})
comparison.

## Architecture

```mermaid
flowchart LR
  subgraph browser["Browser"]
    SPA["Example: Alpine.js SPA<br/>web/index.html, app.js, app.css"]
    Scalar["Scalar API docs<br/>/docs"]
  end

  subgraph server["Go server (cmd/api, chi + Huma)"]
    MW["Global middleware chain<br/>RequestID → RequestLog → RateLimit → Audit → CSRF → Recover → Cache"]
    ROUTES["Huma operations<br/>/api/cars · /api/uploads · /auth/*"]
    SERVICES["Services<br/>CarService · uploads.Service · auth.Service · jobs.Service (opt-in)"]
    MODELS["Models and SQL<br/>internal/models · lib/auth"]
    DB[("SQLite<br/>data/db/app.db")]
    FILES[("Uploads<br/>data/uploads")]
  end

  SPA -->|"fetch JSON / FormData"| MW
  Scalar --> MW
  MW --> ROUTES
  ROUTES --> SERVICES
  SERVICES --> MODELS
  MODELS --> DB
  SERVICES -->|"LocalStore"| FILES
  ROUTES -->|"GET /uploads/{name}"| FILES
```

Two boundaries keep this maintainable (see
[architecture]({{< relref "/docs/concepts/architecture.md" >}})): `lib` holds reusable plumbing
(auth, middlewares, OpenAPI, static server, proxy, uploads) and never imports
`internal`; `internal` holds the example project's models, services, routes
and database (cars here are sample domain code). Wiring lives only in
`cmd/api/main.go`.

## Design decisions at a glance

| Area | Decision | Why | Alternative / trade-off |
|---|---|---|---|
| API layer | chi router + Huma operations | Typed request/response structs, automatic validation and OpenAPI; reads as Go structs | Plain chi handlers need hand-written validation and docs; Gin adds its own context style |
| Data access | `database/sql` + handwritten SQL through `models.Querier` | No ORM magic; works with SQLite and Postgres via `?` → `$n` rebinding | An ORM or sqlc could generate queries; the thin `Querier` keeps the option open |
| Layering | models (SQL) → services (rules) → routes (HTTP) | Models and services never import `huma`/`chi`; HTTP shape stays in routes | One-package handlers are faster to start but harder to test and reuse |
| IDs and time | UUIDv7 (`google/uuid`), model-owned UTC `created_at`/`updated_at` | Time-ordered IDs index well; callers cannot spoof timestamps | Auto-increment IDs leak volume and complicate sync |
| Migrations | goose, two families: `lib/auth` (embedded, `goose_auth_version`) and `internal/db/migrations` | Auth schema ships with the library without version collisions; append-only history | One migration folder is simpler but couples the app to auth releases |
| Passwords | Argon2id PHC hashes; length-only policy (min 12, max 128) | Memory-hard hashing; length beats composition rules; long inputs SHA-256 normalized | bcrypt is simpler but weaker against GPU cracking |
| Sessions and tokens | Opaque session cookie (hashed at rest) + short-lived JWT access token | Revocation is instant for browsers; native/CLI clients use stateless bearer tokens; refresh rotates the opaque token | JWT-only sessions cannot be revoked before expiry; cookie-only blocks API clients |
| CSRF | Double-submit token (`csrf` cookie + `X-CSRF-Token`), on by default | Cookie mutations are forge-proof without slowing bearer/API clients (they bypass) | SameSite alone is weaker for cross-site setups; tokenless APIs must opt out |
| App logging | `lib/logging` slog destination/rotation (`LOG_*`), separate from request-log middleware | One logger for cmd, requests and audit; file plus optional rotation/compression | Stdout-only logging loses history; rotation adds a dependency |
| Background jobs | Opt-in Redis queue + persisted sequential workflows (`lib/jobs`) | At-least-once handlers, delayed jobs, retries/backoff, dead-letter, resumable steps | Needs Redis; no cron scheduler or non-Redis backend ships |
| Uploads | Opt-in `lib/uploads` service with `Store` interface, local disk default | Feature stays off unless configured; content type is sniffed from bytes, never trusted from the client; storage can be swapped (S3/R2) | Storing base64 in the database bloats rows; unbounded uploads are a DoS risk |
| Listings ownership *(example)* | `sellerId` stamped from the principal; only owner or `admin` may update/delete (`403`) | Least-privilege writes with a tiny check in the service layer | Example-only rule: real apps may add transfers/teams on top |
| Frontend | *Example choice:* Alpine.js from CDN, plain CSS, no build step | Zero toolchain; readable single-file state; fits the static server | Replace the example with React/Vue/Svelte SPAs (Vite + `lib.WithProxy` in dev, `dist/` via static server in prod) or SSR — see [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}) |
| Configuration | Defaults → `.env` → `.env.local` → process env → code options; validated at startup | Invalid values fail immediately, not on first request; no surprise config sources | Per-variable lookups scatter validation and precedence |

## Steps

| Step | You will | Key files |
|---|---|---|
| [1. Run the app]({{< relref "/docs/tutorial/01-setup.md" >}}) | Configure, migrate, seed and start the demo | `.env.example`, `mise.toml`, `cmd/api/main.go` |
| [2. Model the data]({{< relref "/docs/tutorial/02-models-and-migrations.md" >}}) | Understand and extend the car model and schema | `internal/models/car.go`, `internal/db/migrations/` |
| [3. Service layer]({{< relref "/docs/tutorial/03-services.md" >}}) | Add business logic without HTTP dependencies | `internal/services/car.go`, `internal/app/app.go` |
| [4. REST API & OpenAPI]({{< relref "/docs/tutorial/04-routes-and-openapi.md" >}}) | Expose validated CRUD operations and docs | `internal/routes/car.go`, `/docs` |
| [5. Accounts & auth]({{< relref "/docs/tutorial/05-auth.md" >}}) | Sign up, sign in, cookies, bearer tokens, guards | `lib/auth/` |
| [6. Photo uploads]({{< relref "/docs/tutorial/06-uploads.md" >}}) | Enable uploads and attach images to listings | `lib/uploads/`, `lib/config.go` |
| [7. Example: Alpine.js SPA]({{< relref "/docs/tutorial/07-frontend.md" >}}) | Drive the UI against the API with the shipped Alpine example (replaceable) | `web/index.html`, `web/app.js`, `web/app.css` |
| [8. Test & extend]({{< relref "/docs/tutorial/08-testing-and-next.md" >}}) | Run tests, configure a resource, prepare to deploy | `*_test.go`, `scripts/configure/` |

Prefer [React]({{< relref "/docs/components/frontend/react.md" >}}),
[Vue]({{< relref "/docs/components/frontend/vue.md" >}}), or
[server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}})
(Go `html/template` / `templ` via `RegisterViewRoutes`, Next, Nuxt,
SvelteKit, Astro)? Steps 1–6 are unchanged — replace only step 7's frontend.

```mermaid
flowchart LR
  S1["1 · Run"] --> S2["2 · Models"] --> S3["3 · Services"] --> S4["4 · API"] --> S5["5 · Auth"] --> S6["6 · Uploads"] --> S7["7 · Example SPA"] --> S8["8 · Test & extend"]
```

## About this tutorial

The structure is inspired by two existing tutorials worth reading on their
own: the Go team's
[Developing a RESTful API with Go and Gin](https://go.dev/doc/tutorial/web-service-gin)
(goal → code → run → expected output for every endpoint) and the
[Astro tutorial](https://docs.astro.build/en/tutorial/0-introduction/)
(units with checkpoints and a final project). Huma's
[Your First API](https://huma.rocks/tutorial/your-first-api/) was used for the
operation/verification style around generated OpenAPI docs.

For deeper reference after the tutorial, see
[components]({{< relref "/docs/components/_index.md" >}}), [routes]({{< relref "/docs/routes/_index.md" >}}),
[concepts]({{< relref "/docs/concepts/_index.md" >}}) and [how-to guides]({{< relref "/docs/how-to/_index.md" >}}).
