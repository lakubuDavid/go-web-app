---
title: Deploy
weight: 6
---

The repo ships `Dockerfile`, `docker-entrypoint.sh` and `docker-compose.yml`
for the template app. The image serves the Go API and `web/` SPA, runs goose
migrations at startup, and persists SQLite, uploads and logs in `/app/data`.

## 1. Production environment

Minimum settings:

```sh
APP_ENV=production            # IsDev()=false; logging is controlled by LOG_* below
APP_NAME=my-app
LOG_OUTPUT=both               # stdout for the container log collector + file fallback
LOG_ROTATION=true             # optional size-based rotation (see lib/logging)
SERVICE_HOST=0.0.0.0          # container platforms require binding all interfaces
SERVICE_PORT=8000             # match the exposed port (or pass --host/--port)
AUTH_SECRET=<openssl rand -base64 48>
AUTH_BASE_URL=https://go-boilerplate.example.com
AUTH_COOKIE_SECURE=true
DB_DRIVER=postgres            # or sqlite only with persistent disk
DATABASE_URL=postgres://...
# JOBS_ENABLED=true           # optional Redis workers (needs JOBS_REDIS_URL/REDIS_URL)
```

Optional hardening:

```sh
OPENAPI_PROTECTED=true        # requires sign-in for /docs and /openapi*
RATELIMIT_FAIL_OPEN=false     # return 503 when the limiter backend fails
LOGGING_TRUST_PROXY=true      # only behind a trusted proxy
AUDIT_TRUST_PROXY=true
RATELIMIT_TRUST_PROXY=true
AUDIT_SINK=file               # AUDIT_FILE must be on persistent storage
AUTH_REQUIRE_VERIFIED=true
```

Notes:

- `App.Run` binds the Huma CLI host/port; it does **not** read the generic
  `PORT` variable. On platforms that inject `PORT`, either map it to
  `SERVICE_PORT` or pass `--port`.
- Prefer Postgres (or another external DB). SQLite needs a persistent volume
  because container filesystems are ephemeral.
- If uploads are enabled (`UPLOADS_ENABLED=true`), `UPLOADS_DIR` must be on a
  persistent volume too (the default `./data/uploads` shares the `./data`
  volume with SQLite), or swap `LocalStore` for an object-store `uploads.Store`.
  If uploads stay disabled, no directory is created and no routes are
  registered.
- Application logs default to a JSON file (`./data/logs/app.log`); put
  `LOG_DIR` on the same volume or set `LOG_OUTPUT=stdout|both` for the
  platform collector. Rotation (`LOG_ROTATION=true`) is opt-in.
- Jobs are opt-in Redis workers (`JOBS_ENABLED=true` + `JOBS_REDIS_URL` or
  `REDIS_URL`). Run dispatchers close to the API; workers drain on shutdown.
  No scheduler/cron ships — delayed jobs cover future visibility only.
- Never bake `.env` or keys into the image. Compose defaults use a dev
  `AUTH_SECRET`; always override it in production.
- The default email sender logs messages. Plug a real sender before enabling
  verification or reset in production (see
  [plug-an-email-sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}})).

## 2. Docker

```sh
docker compose up --build       # or: docker-compose up --build
```

Open <http://localhost:8080/>. The compose file builds the app image, mounts
the named `app-data` volume at `/app/data`, exposes port `8080` (override with
`SERVICE_PORT`), and runs:

- `docker-entrypoint.sh` — creates `./data/{db,uploads,logs}`, applies
  `lib/auth/migrations` (`goose_auth_version`) and `internal/db/migrations`
  with goose, optionally runs `internal/db/seed.sql` with `sqlite3`, then
  `exec`s `./api --host ... --port ...`.
- `Dockerfile` — multi-stage `golang:1.27-alpine` build (`CGO_ENABLED=0`,
  static binary) plus a small Alpine runtime with `ca-certificates`, `tzdata`,
  `sqlite` and the goose CLI. The runtime runs as the non-root `app` user.
- A healthcheck against `GET /api/cars`.

Compose environment knobs: `AUTH_SECRET`, `AUTH_BASE_URL`, `AUTH_COOKIE_SECURE`,
`UPLOADS_ENABLED`, `CACHE_ENABLED`, `LOG_OUTPUT`, `RUN_MIGRATIONS` and
`SEED_ON_START`. Defaults are development-friendly (SQLite, seeded on start,
`AUTH_COOKIE_SECURE=false`); override them for production. The container does
not include Redis; enable `JOBS_ENABLED` and point `JOBS_REDIS_URL` at a Redis
service if you use jobs.

Without compose:

```sh
docker build -t go-web-app .
docker run --rm -p 8080:8080 \
  -e AUTH_SECRET="$(openssl rand -base64 48)" \
  -e AUTH_COOKIE_SECURE=false \
  -v go-web-app-data:/app/data \
  go-web-app
```

Notes:

- The image expects `web/` and the migrations inside `/app`; `Dockerfile`
  copies them along with `/app/api` and `goose`.
- `modernc.org/sqlite` is pure Go, so `CGO_ENABLED=0` works.
- Migrations in the image run via `docker-entrypoint.sh` (`RUN_MIGRATIONS=true`
  by default); set `RUN_MIGRATIONS=false` and run `goose` as a separate release
  step if you prefer. The app binary itself does not migrate on startup.
- `SEED_ON_START=true` only applies to SQLite and runs the idempotent seed;
  set it to `false` for production databases.

## 3. Health checks

The compose/Dockerfile healthcheck uses `GET /api/cars` (public listings).
There is no dedicated `/health` endpoint in the template; add a small chi
handler returning 200 that does not query the database if your platform
needs a separate liveness probe.

## 4. Domains (Koyeb example)

Koyeb custom domains attach to an **App**, and routing inside an App is
path-based across its Services. Multiple custom domains on one App all hit the
same route table. To serve the web app and docs on separate subdomains:

- `go-boilerplate.example.com` → Koyeb App `go-boilerplate` (Go service,
  exposed port 8000, path `/`). CNAME to that App's
  `<org-uuid>.cname.koyeb.app` target.
- `demo-boilerplate.example.com` → a second Koyeb App (or a static host such
  as Cloudflare Pages / GitHub Pages) for the docs site. CNAME to its own
  target.

Koyeb provisions TLS automatically once DNS validates. Apex domains are not
supported directly; redirect them to a subdomain at the DNS provider.

See also [concepts/configuration]({{< relref "/docs/concepts/configuration.md" >}}) for every
variable and default.
