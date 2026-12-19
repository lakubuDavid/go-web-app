---
title: Deploy
weight: 6
---

There is no Dockerfile in the repo yet; this is the recommended shape for a
container platform or VM.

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
- Never bake `.env` or keys into the image. Copy `.env.example` only as
  documentation.
- The default email sender logs messages. Plug a real sender before enabling
  verification or reset in production (see
  [plug-an-email-sender]({{< relref "/docs/how-to/plug-an-email-sender.md" >}})).

## 2. Image

Suggested multi-stage Dockerfile:

```dockerfile
FROM golang:1.27 AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/api ./cmd/api

FROM gcr.io/distroless/static-debian12
WORKDIR /app
COPY --from=build /out/api /app/api
COPY web /app/web
EXPOSE 8000
USER nonroot:nonroot
ENTRYPOINT ["/app/api"]
```

- `modernc.org/sqlite` is pure Go, so `CGO_ENABLED=0` works.
- The binary expects `web/` relative to the working directory (`./web`).
- Migrations are not run at startup. Run `goose` against the production
  database as a separate release step (`mise run db:up` with production
  `GOOSE_DRIVER`/`GOOSE_DBSTRING`, or the goose CLI in CI), before switching
  traffic to the new version.

## 3. Health checks

There is no dedicated `/health` endpoint in the template. Use a route that
reflects readiness (for example `GET /api/cars` for the API or `GET /docs` when
unprotected), or add a small chi handler returning 200 that does not query the
database.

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
