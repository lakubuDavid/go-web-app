# go-web-app

A Go web application boilerplate built around `chi` and `huma` (OpenAPI), with
mise-managed tooling, goose migrations, session and JWT authentication, and
reusable middlewares. It ships with a runnable car marketplace **example**
(including a no-build Alpine.js SPA) that demonstrates the boilerplate pieces.

> The car marketplace under `internal/` and the Alpine.js app in `web/` are
> worked examples, not required boilerplate features. Replace them with your
> domain and your frontend of choice — React, Vue, Svelte, SSR (Go
> templates/templ or a JS meta-framework), or no UI. See
> `docs/content/docs/components/frontend/examples.md`.

## Stack

- **HTTP**: `chi` router, `huma` v2 API with OpenAPI spec at `/openapi` and docs at `/docs`
- **Database**: `database/sql` with `modernc.org/sqlite` by default (any driver can be blank-imported in `cmd`)
- **Migrations**: `goose` — project migrations in `internal/db/migrations`, embedded auth migrations in `lib/auth/migrations`
- **Auth**: email/password accounts, argon2id hashes, opaque session cookies, JWT bearer tokens, email verification, password reset
- **Middlewares**: request IDs, panic recovery, structured logging, audit events, rate limiting, response cache
- **Server helpers**: reverse proxy for frontend dev servers and a static server with SPA fallback
- **Frontend**: API-first — any client can consume the OpenAPI contract. Shipped example only: `web/` Alpine.js SPA (no build step); React/Vue/SSR are integration options, not included code
- **Tooling**: `mise` (Go, goose, Air, usql, lefthook, gitleaks), `godotenv` for local env files, a comment checker, and local tools in `./tmp/bin` (`commentcheck`, `configure`)
- **Containers**: multi-stage `Dockerfile`, `docker-entrypoint.sh` and `docker-compose.yml` (SQLite volume, entrypoint migrations/optional seed, healthcheck)

## Quickstart

```sh
cp .env.example .env.local
mise install
mise run prepare-tools   # builds ./tmp/bin/commentcheck and ./tmp/bin/configure
mise run hooks           # optional: installs lefthook git hooks
mise run db:up
mise run db:seed
mise run dev             # optional: Air live reload, or run `go run ./cmd/api`
```

The server listens on `http://127.0.0.1:8080` by default. OpenAPI docs are at
`http://127.0.0.1:8080/docs`.

Before deploying anywhere, replace `AUTH_SECRET` in `.env` and set
`AUTH_COOKIE_SECURE=true`.

## Mise tasks

| Task | Description |
|---|---|
| `mise run db:create <name>` | Create a new goose migration in `internal/db/migrations` |
| `mise run db:up` | Apply auth migrations, then project migrations |
| `mise run db:down` | Roll back one project migration, then one auth migration |
| `mise run db:status` | Show migration status for both families |
| `mise run prepare-tools` | Build `./tmp/bin/commentcheck` and `./tmp/bin/configure` |
| `mise run dev` | Run the API with Air live reload (builds to `./bin/api`) |
| `mise run configure <entity> --fields name:string,price:int` | Generate model, service and huma routes for a new resource |
| `mise run check:comments` | Run the comment checker (`--profile commit`) |
| `mise run check:comments:push` | Run the comment checker on all tracked files (`--profile push`) |
| `mise run hooks` | Build local tools and install lefthook git hooks |

Example:

```sh
mise run configure blogPost --fields title:string,published:bool
```

The generator prints the remaining wiring: construct the service in
`internal/app`, register the routes in `cmd/api`, and create the migration.

## Project layout

```text
cmd/api/                main entrypoint and composition root
internal/               project-only code
  app/                  App embedding lib.App, service wiring
  db/                   queries, schema and goose migrations
  models/               SQL models and queries
  routes/               huma route registration
  services/             business logic
lib/                    reusable framework code (never imports internal)
  auth/                 auth service, routes, middleware, embedded migrations
  middlewares/          logging, audit, rate limit, cache
  models/               Querier helpers and dialect rebinding
scripts/                configure and commentcheck developer tools
npm/                    @lakubudavid/create-go-web-app: npx project scaffolder (removed from generated projects)
web/                    EXAMPLE Alpine.js SPA served by the app (replaceable)
RULES.md                architecture and coding rules
```

## Configuration

Configuration precedence is code options > environment variables >
`DefaultConfig()`. Invalid values fail at startup. See `.env.example` for the
full list of `DATABASE_*`, `AUTH_*`, `OPENAPI_*`, `LOG_*`, `RATELIMIT_*`, `CACHE_*`,
`LOGGING_*`, `AUDIT_*`, `UPLOADS_*` and `JOBS_*` settings.

## Architecture

`RULES.md` documents the conventions in detail: `lib` vs `internal` boundaries,
app composition, models, services, routes, OpenAPI, middlewares, auth, the
example app, and the configure workflow. Read it before adding new
features.

The car marketplace (`internal/models/car.go`, `internal/services/car.go`,
`internal/routes/car.go`, car migrations/seed) and the Alpine.js SPA in
`web/` are examples demonstrating the boilerplate — not features to keep
verbatim. Frontends are interchangeable clients of the API: Alpine (shipped
example), React/Vue/Svelte SPAs, or SSR (Go `html/template`/templ view
routes, or Next/Nuxt/SvelteKit/Astro against the API).

## Using this as a starting point

With the Node scaffolder in `npm/` (git-clone based: clones this repo,
rewrites the Go module path, strips history, `git init`s + initial commit):

```sh
npx @lakubudavid/create-go-web-app my-app                    # full demo app
npx @lakubudavid/create-go-web-app my-app --bare             # no car demo
npx @lakubudavid/create-go-web-app my-app --module example.com/my-app
node npm/bin/create-go-web-app.mjs my-app --repo .           # from a checkout
```

Interactive runs also prompt to install mise if missing, run `mise install`,
`mise run prepare-tools`, `mise run hooks`, `mise run db:up` and seed demo data;
`--yes` skips the prompts and prints the next steps.

`--bare` removes the car marketplace demo (model/service/routes/migrations,
the Alpine SPA in `web/` replaced by a placeholder page, seed emptied) and
unwires it from `internal/app` and `cmd/api/main.go`; auth, uploads, jobs,
middlewares and the entity configure tool stay. See `npm/README.md`.

## Docker

```sh
docker compose up --build      # or: docker-compose up --build
```

The image serves the API + `web/` SPA on port 8080, runs goose migrations via
`docker-entrypoint.sh`, persists SQLite/uploads/logs in the `app-data` volume
and can seed demo data on first start (`SEED_ON_START=true` by default). See
`docs/content/docs/how-to/deploy.md` for production overrides.

Or with GitHub's template flow (clean history):

```sh
gh repo create my-app --template lakubuDavid/go-web-app --private --clone
```

Or with the local `soop` scaffolder, which does the same clone/rewrite/init:

```sh
soop new go-web-app
```

A plain `git clone` works too; remove `.git` and run `git init` if you do not
want the boilerplate history.

## License

MIT — see `LICENSE`.
