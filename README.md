# go-web-app

A Go web application boilerplate built around `chi` and `huma` (OpenAPI), with
mise-managed tooling, goose migrations, session and JWT authentication, reusable
middlewares, and a no-build Alpine.js SPA. It ships with a runnable car
marketplace demo that doubles as a reference for the scaffolding scripts.

## Stack

- **HTTP**: `chi` router, `huma` v2 API with OpenAPI spec at `/openapi` and docs at `/docs`
- **Database**: `database/sql` with `modernc.org/sqlite` by default (any driver can be blank-imported in `cmd`)
- **Migrations**: `goose` — project migrations in `internal/db/migrations`, embedded auth migrations in `lib/auth/migrations`
- **Auth**: email/password accounts, argon2id hashes, opaque session cookies, JWT bearer tokens, email verification, password reset
- **Middlewares**: request IDs, panic recovery, structured logging, audit events, rate limiting, response cache
- **Server helpers**: reverse proxy for frontend dev servers and a static server with SPA fallback
- **Frontend**: `web/` static SPA using Alpine.js and plain CSS (no build step)
- **Tooling**: `mise` (Go, goose, Air, usql, lefthook, gitleaks), `godotenv` for local env files, and a comment checker

## Quickstart

```sh
cp .env.example .env
mise install
mise run hooks        # optional: installs lefthook git hooks
mise run db:up
mise run db:seed
mise run dev        # optional: Air live reload, or run `go run ./cmd/api`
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
| `mise run dev` | Run the API with Air live reload (builds to `./bin/api`) |
| `mise run scaffold <entity> --fields name:string,price:int` | Generate model, service and huma routes for a new resource |
| `mise run check:comments --staged` | Run the comment checker |
| `mise run hooks` | Install lefthook git hooks |

Example:

```sh
mise run scaffold blogPost --fields title:string,published:bool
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
scripts/                scaffold and commentcheck developer tools
web/                    static SPA served by the app
RULES.md                architecture and coding rules
```

## Configuration

Configuration precedence is code options > environment variables >
`DefaultConfig()`. Invalid values fail at startup. See `.env.example` for the
full list of `DATABASE_*`, `AUTH_*`, `OPENAPI_*`, `RATELIMIT_*`, `CACHE_*`,
`LOGGING_*` and `AUDIT_*` settings.

## Architecture

`RULES.md` documents the conventions in detail: `lib` vs `internal` boundaries,
app composition, models, services, routes, OpenAPI, middlewares, auth, the
template app, and the scaffolding workflow. Read it before adding new
features.

## Using this as a starting point

Create a new project with GitHub's template flow (clean history):

```sh
gh repo create my-app --template lakubuDavid/go-web-app --private --clone
```

Or with the local `soop` scaffolder, which clones the repo, strips `.git`,
rewrites the Go module path, and initializes a fresh repository:

```sh
soop new go-web-app
```

A plain `git clone` works too; remove `.git` and run `git init` if you do not
want the boilerplate history.

## License

MIT — see `LICENSE`.
