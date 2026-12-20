---
title: "1. Run the app"
weight: 1
---

**Goal:** start the car marketplace locally with its seeded database and see
the API, the docs UI and the SPA respond.

**Files:** `.env.example`, `mise.toml`, `cmd/api/main.go`, `internal/db/migrations/`.

In this step you'll bring the whole stack up for the first time: environment file, tools, migrations, seed data, then the running server. Don’t skim the expected outputs — every **What to expect** block in this tutorial is a checkpoint you can verify yourself before moving on.

By the end of this step, you will have:

- a configured `.env.local` (SQLite, dev secret, terminal-visible logs),
- a migrated and seeded database (the demo seller plus six listings),
- the API answering on <http://127.0.0.1:8080> with docs at `/docs`.

## 1. Create your env file

```sh
cp .env.example .env.local
```

The example file sets SQLite as the database driver:

```dotenv
GOOSE_DRIVER=sqlite3
GOOSE_DBSTRING=./data/db/app.db
DB_DRIVER=sqlite
DATABASE_URL=./data/db/app.db
APP_ENV=development
AUTH_SECRET=dev-only-change-me-at-least-32-bytes
CACHE_ENABLED=true
LOG_FORMAT=text
LOG_OUTPUT=both
```

Configuration is layered (see
[configuration]({{< relref "/docs/concepts/configuration.md" >}})):

1. Code options (`lib.With*`)
2. Process environment variables
3. `.env.local` (loaded first, wins over `.env`)
4. `.env`
5. Library defaults

`.env.local` and `.env` are gitignored. `cmd/api/main.go` loads them with
[godotenv](https://github.com/joho/godotenv); [mise](https://mise.jdx.dev/)
also loads them for its tasks. Photo uploads stay off until
[step 6]({{< relref "/docs/tutorial/06-uploads.md" >}}).

## 2. Install tools and prepare the database

```sh
mise install
mise run prepare-tools
mise run db:up
mise run db:seed
```

What each task does (defined in `mise.toml`):

| Task | Action |
|---|---|
| `mise install` | Installs Go, goose, Air, lefthook, gitleaks and usql at the pinned versions |
| `mise run prepare-tools` | Builds `./tmp/bin/commentcheck` and `./tmp/bin/configure` (`mise run configure` and git hooks use them) |
| `mise run db:up` | Creates the SQLite parent directory, applies auth migrations to `goose_auth_version`, then project migrations (`cars`, car images, car ownership) |
| `mise run db:seed` | Runs `internal/db/seed.sql` through [usql](https://github.com/xo/usql): the demo account and six listings with photos |

## 3. Start the server

```sh
mise run dev
```

`mise run dev` runs [Air](https://github.com/air-verse/air) with `.air.toml`:
it builds to `./bin/api`, watches `.go`, `.sql` and `.tmpl` files, and
restarts on change. Without Air, run the same binary directly:

```sh
go run ./cmd/api
```

## What to expect

With `LOG_OUTPUT=both` + `LOG_FORMAT=text` above, the terminal prints one
line when the server is ready (timestamps vary):

```text
time=... level=INFO msg="lib: server listening" addr=127.0.0.1:8080
```

Without those overrides the defaults apply: JSON lines appended to
`./data/logs/app.log` (`LOG_OUTPUT=file`). See
[application logging]({{< relref "/docs/components/lib/logging.md" >}}).

The startup order is fixed by `cmd/api/main.go`:

```mermaid
flowchart LR
  A["loadEnv<br/>.env.local, .env"] --> B["lib.ConfigFromEnv<br/>overlay env + options + validate"]
  B --> L["logging.New(cfg.Logs)<br/>slog destination (file/stdout)"]
  L --> C["app.New(cfg)<br/>router + Huma API"]
  C --> D["ConnectDatabase<br/>ping with 10s timeout"]
  D --> E["InitAuth<br/>auth.Service"]
  E --> F["InitServices<br/>CarService + uploads.Service + jobs.Service"]
  F --> G["SetupMiddlewares<br/>global chain"]
  G --> H["Register routes<br/>auth, uploads, cars"]
  H --> I["WithStaticServer<br/>web/ with SPA fallback"]
  I --> K["Jobs.Run (when enabled)<br/>Redis workers in goroutine"]
  K --> J["App.Run<br/>Huma CLI + graceful shutdown"]
```

Open three URLs:

| URL | Expected |
|---|---|
| <http://127.0.0.1:8080/> | CarListings page with six seeded cars and photos |
| <http://127.0.0.1:8080/docs> | Scalar API documentation listing auth, cars and uploads operations |
| <http://127.0.0.1:8080/openapi.json> | OpenAPI document (also `/openapi.yaml` and `-3.0` variants) |

Check the API from a terminal:

```sh
curl -s 'http://127.0.0.1:8080/api/cars?limit=2' \
  | jq '{count: (.cars | length), first: (.cars[0] | {id, make, model, year, price, imageUrl})}'
```

Expected output (IDs and timestamps vary):

```json
{
  "count": 2,
  "first": {
    "id": "0190f8c0-0006-7000-8000-000000000006",
    "make": "Mazda",
    "model": "MX-5 Miata",
    "year": 2017,
    "price": 14800,
    "imageUrl": "https://images.unsplash.com/photo-1489824904134-891ab64532f1?auto=format&fit=crop&w=1200&q=80"
  }
}
```

The raw response also contains a `"$schema"` field linking to
`/schemas/CarsBody.json`; Huma adds it for clients and editors. The listings
are sorted newest first (`created_at DESC`).

Sign in on the page with the seeded demo account:

```text
email:    seller@example.com
password: correct horse battery staple
```

After signing in the header shows the email, a **Sign out** button and a
**Sell a car** button appear. (The photo input on the listing form will
respond with "File uploads are disabled." until you enable uploads in
[step 6]({{< relref "/docs/tutorial/06-uploads.md" >}}).)

## Check

```sh
mise run db:status
curl -s http://127.0.0.1:8080/api/cars | jq '.cars | length'
```

- `db:status` shows the applied version for both the project migrations and
  the auth migrations (`goose_auth_version`).
- The count is `6`.

If something fails:

| Symptom | Cause / fix |
|---|---|
| `address already in use` | Another process holds port 8080; stop it or run `SERVICE_PORT=8081 go run ./cmd/api` |
| `no such table: cars` | Migrations were not applied: `mise run db:up` |
| Empty listing page / count `0` | Seed was not loaded: `mise run db:seed` |
| `AUTH_SECRET must be at least 32 bytes` | Your `.env.local` overrides the example with a short secret |
| No log output in the terminal | Default `LOG_OUTPUT=file`: check `./data/logs/app.log`, or set `LOG_OUTPUT=both` |
| `403 invalid csrf token` on a curl write | Cookie mutations need `X-CSRF-Token` from `GET /auth/csrf` (see [step 5]({{< relref "/docs/tutorial/05-auth.md" >}})) |
| Uploads return `404` | Expected: uploads are opt-in until [step 6]({{< relref "/docs/tutorial/06-uploads.md" >}}) |

## Checkpoint

- [ ] Server log shows `lib: server listening` (terminal or `data/logs/app.log`).
- [ ] `GET /api/cars` returns the six seeded listings.
- [ ] `/docs` opens and lists the auth, cars and uploads operations.
- [ ] You can sign in as `seller@example.com` in the browser.

Next: [model the data]({{< relref "/docs/tutorial/02-models-and-migrations.md" >}}).
