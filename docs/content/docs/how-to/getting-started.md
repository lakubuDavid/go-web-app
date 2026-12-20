---
title: Getting started
weight: 1
---

## 1. Environment file

```sh
cp .env.example .env.local     # or: cp .env.example .env
```

`.env.local` is not committed and wins over `.env`; real process environment
variables win over both. The example file sets SQLite (`DB_DRIVER=sqlite`,
`DATABASE_URL=./data/db/app.db`), goose (`GOOSE_DRIVER=sqlite3`,
`GOOSE_DBSTRING=./data/db/app.db`), `AUTH_SECRET` (development value — replace
before deploying), `OPENAPI` defaults and `CACHE_ENABLED=true`. To enable
photo uploads, add `UPLOADS_ENABLED=true` and `UPLOADS_DIR=./data/uploads` to
`.env.local` (the example block is commented out). Application logs default
to JSON in `./data/logs/app.log`; add `LOG_OUTPUT=both` (and optionally
`LOG_FORMAT=text`) to also see them in the terminal. Redis jobs stay off
until `JOBS_ENABLED=true`.

## 2. Tools

```sh
mise install
mise run prepare-tools   # builds ./tmp/bin/commentcheck and ./tmp/bin/configure
```

Installs Go, goose, Air, lefthook, gitleaks, usql and builds the local developer tools.

## 3. Migrations and seed

```sh
mise run db:up       # auth migrations, then project migrations (cars, car images, car ownership)
mise run db:seed     # demo listings with photos + demo account
```

`data/db/app.db`, `data/uploads/` and `data/logs/app.log` live under
`./data/` (gitignored); `db:up` creates the SQLite directory before
migrating.

## 4. Run

```sh
mise run dev         # Air live reload, or:
go run ./cmd/api
```

| URL | What |
|---|---|
| http://127.0.0.1:8080/ | Car marketplace SPA |
| http://127.0.0.1:8080/docs | Scalar API docs (OpenAPI) |
| http://127.0.0.1:8080/openapi.json | OpenAPI document |
| http://127.0.0.1:8080/auth/session | Current user (or `401`) |
| http://127.0.0.1:8080/api/cars | Car listings JSON |
| http://127.0.0.1:8080/uploads/... | Uploaded files (when uploads are enabled) |

Demo account from the seed: `seller@example.com` / `correct horse battery
staple`. Cookie-session writes also need the CSRF token (`GET /auth/csrf` →
`X-CSRF-Token` header; the SPA handles this automatically).

The full build-along guide is the [tutorial]({{< relref "/docs/tutorial/_index.md" >}}).

## 5. Optional hooks

```sh
mise run hooks       # builds tools and installs lefthook pre-commit and pre-push hooks
```

See [components/tooling/mise]({{< relref "/docs/components/tooling/mise.md" >}}).

## Using the boilerplate for a new project

- Node scaffolder (`npm/`, needs Node ≥ 18 + `git`): `npx @lakubudavid/create-go-web-app my-app`
  clones the template, rewrites the Go module path (`--module`), strips
  history and `git init`s with an initial commit. Add `--bare` to skip the
  car marketplace demo. Details:
  [components/tooling/create-project]({{< relref "/docs/components/tooling/create-project.md" >}}).
- GitHub template: `gh repo create my-app --template lakubuDavid/go-web-app --private --clone`.
- Local `soop` scaffolder: `soop new go-web-app` clones, strips `.git`,
  rewrites the Go module path and starts a fresh repo.
- Plain clone: delete `.git`, run `git init`, then replace the module path in
  `go.mod` (currently `go.lakubudavid.me/go-web-app`) and all imports
  (`cmd/`, `internal/`, `lib/`, `scripts/`).

Config knobs are explained in
[concepts/configuration]({{< relref "/docs/concepts/configuration.md" >}}).
