---
title: "8. Test & extend"
weight: 8
---

**Goal:** verify the whole project with Go's test tooling, generate the next
resource with the configure tool, and know where to go before deploying.

In this final step you'll prove everything still works: run the full test suite, generate a brand-new resource with the configure tool, and see exactly which pieces you'd touch first in a real project. If every earlier checkpoint passed, this step should feel anticlimactic — that's the point.

By the end of this step, you will have:

- run `go test ./...` green across all packages,
- generated a `blogPost` resource and wired its three remaining steps,
- a shortlist of extension points (owner rules, jobs, real email) with pointers.

## Run the test suite

```sh
go test ./...
```

Expected packages all report `ok` (cached results may be reused):

```text
ok  go.lakubudavid.me/go-web-app/internal/routes
ok  go.lakubudavid.me/go-web-app/lib
ok  go.lakubudavid.me/go-web-app/lib/auth
ok  go.lakubudavid.me/go-web-app/lib/middlewares
ok  go.lakubudavid.me/go-web-app/lib/jobs
ok  go.lakubudavid.me/go-web-app/lib/logging
ok  go.lakubudavid.me/go-web-app/lib/uploads
ok  go.lakubudavid.me/go-web-app/scripts/commentcheck
ok  go.lakubudavid.me/go-web-app/scripts/configure
```

What the template tests cover:

- `internal/routes/car_test.go` — HTTP handlers through Huma with seeded/
  in-memory data and fake services, including auth failures, CSRF and
  listing-ownership (`403`) cases.
- `lib/uploads/uploads_test.go` — `ConfigFromEnv`, validation, save/open/
  delete on a temp dir, content-type sniffing, size/type errors, routes with
  and without auth, disabled routes.
- `lib/auth/` — config parsing/validation, password hashing and verification,
  signer round-trips, service flows (sign-up/in, verification, reset),
  middleware, routes and CSRF (`lib/auth/csrf_test.go`).
- `lib/logging/` — `LOG_*` parsing/validation, file/rotation writers, levels.
- `lib/jobs/` — config, enqueue/handler success, retries + dead-letter,
  delayed jobs, workflows (success/failure/resume), disabled mode.
- `lib/middlewares/` — logging, audit sinks, rate-limit strategies/keys,
  cache behavior and headers.
- `scripts/` — the configure generator and comment checker.

Also run the checks the git hooks run on push:

```sh
go vet ./...
go build ./...
```

Pre-commit hooks are optional: `mise run hooks` builds the local tools
and installs [lefthook](https://lefthook.dev/), which runs `gitleaks`,
`./tmp/bin/commentcheck` on staged files and a `gofmt` check.

## Add the next resource with configure

The configure tool behind `mise run configure` generates the three project files for a
new entity, following the same layering as cars.

```sh
mise run configure blogPost --fields title:string,published:bool
```

Generated:

| File | Contents |
|---|---|
| `internal/models/blog_post.go` | `BlogPost` struct with UUIDv7 `ID`, `CreatedAt`, `UpdatedAt`; CRUD over `lib/models.Querier` |
| `internal/services/blog_post.go` | `BlogPostService` with `*sql.DB` and `*slog.Logger` |
| `internal/routes/blog_post.go` | Huma CRUD operations at `/blog-posts` and `/blog-posts/{id}` |

Then:

1. Construct the service in `internal/app/app.go` (`InitServices`):
   ```go
   a.BlogPostService = services.NewBlogPostService(a.DB, a.Log)
   ```
2. Register the routes in `cmd/api/main.go`:
   ```go
   routes.RegisterBlogPostRoutes(a.API, a.BlogPostService, a.Log)
   ```
3. Create and edit the migration:
   ```sh
   mise run db:create create_blog_posts
   mise run db:up
   ```

The generator rejects `id`, `createdAt`, `updatedAt` in `--fields`, understands
`string`, `int`, `int64`, `float64`, `bool`, `time`, and will not overwrite
files without `--force`. Full guide:
[add a resource]({{< relref "/docs/how-to/add-a-resource.md" >}}).

## Extend ideas

| Idea | Where to change |
|---|---|
| Sellers manage only their listings | Already enforced (`sellerId`, owner-or-admin `403`); extend with transfers or per-seller filters |
| Background work (emails, thumbnails) | Enable `JOBS_ENABLED` + Redis; register handlers/workflows on `a.Jobs` |
| Rotate or ship logs | `LOG_ROTATION=true`, or `LOG_OUTPUT=both` behind your log collector |
| Serve uploads from S3/R2 | Implement `uploads.Store` (`Put`, `Open`, `Delete`) and select it in `uploads.New` |
| Send real email | Implement `auth.Sender` and pass `auth.WithSender` ([how-to]({{< relref "/docs/how-to/plug-an-email-sender.md" >}})) |
| Redis rate limit / cache | Implement `middlewares.Limiter` or `middlewares.CacheStore` |
| Postgres in production | Blank-import the driver, update `DB_DRIVER`/`DATABASE_URL` and goose vars ([how-to]({{< relref "/docs/how-to/switch-database.md" >}})) |
| Protect API docs | `OPENAPI_PROTECTED=true` |

## Before deploying

See the [deploy guide]({{< relref "/docs/how-to/deploy.md" >}}) — what matters most here:

- Replace `AUTH_SECRET` with at least 32 random bytes and set
  `AUTH_COOKIE_SECURE=true` behind HTTPS; set `APP_ENV=production` for JSON
  logs.
- Give the container a persistent volume for `./data/db` and `./data/uploads`,
  or switch the database to Postgres and swap `uploads.Store` for object
  storage.
- Run `mise run db:up` (goose) as a separate release step; the app does not
  migrate on startup.
- Plug a real email sender before enabling email verification or password
  reset in production.
- Bind `SERVICE_HOST=0.0.0.0` and the platform's exposed port.

## What you built

```mermaid
flowchart TB
  A[Step 1 · Configure + migrate + seed] --> B[Step 2 · cars schema + models.Car]
  B --> C[Step 3 · CarService]
  C --> D[Step 4 · Huma CRUD /api/cars + /docs]
  D --> E[Step 5 · auth accounts + guards]
  E --> F[Step 6 · uploads API + /uploads]
  F --> G[Step 7 · Example Alpine SPA]
  G --> H[Step 8 · tests + configure]
```

| You now know | Reference |
|---|---|
| How routes, services, models and wiring fit together | [architecture]({{< relref "/docs/concepts/architecture.md" >}}) |
| Every endpoint and its response shape | [builtin routes/auth]({{< relref "/docs/routes/auth.md" >}}), [builtin routes/uploads]({{< relref "/docs/routes/uploads.md" >}}), [builtin routes/system]({{< relref "/docs/routes/system.md" >}}) (example car routes: tutorial steps 2–4) |
| Every environment variable and default | [configuration]({{< relref "/docs/concepts/configuration.md" >}}) |
| How sessions, JWTs and passwords work | [auth model]({{< relref "/docs/concepts/auth-model.md" >}}) |
| How requests pass through middleware | [request lifecycle]({{< relref "/docs/concepts/request-lifecycle.md" >}}) |
| Which frontend fits (Alpine example, React, Vue, SSR) | [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}) |

Back to the [tutorial overview]({{< relref "/docs/tutorial/_index.md" >}}) or explore the
[how-to guides]({{< relref "/docs/how-to/_index.md" >}}).
## Checkpoint

- [ ] `go test ./...`, `go vet ./...`, `go build ./...` all pass.
- [ ] The generated `blogPost` files exist and compile after wiring.
- [ ] You can name the first three changes you'd make for a real product.
