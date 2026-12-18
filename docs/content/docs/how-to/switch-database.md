---
title: Switch database
weight: 3
---

The template uses SQLite (`modernc.org/sqlite`, pure Go). Other databases use
the same `database/sql` layer.

## 1. Blank-import the driver

In `cmd/api/main.go`, replace the SQLite import with the chosen driver:

```go
import (
    _ "github.com/jackc/pgx/v5/stdlib" // driver name: pgx
)
```

(or `github.com/lib/pq` with driver name `postgres`). Install it with
`go get` — do not edit `go.mod`/`go.sum` by hand.

## 2. Point env vars at the new database

App runtime (`cmd/api`):

```sh
DB_DRIVER=pgx
DATABASE_URL=postgres://user:pass@localhost:5432/app?sslmode=disable
```

Migrations (`mise run db:*` and goose):

```sh
GOOSE_DRIVER=postgres
GOOSE_DBSTRING=postgres://user:pass@localhost:5432/app?sslmode=disable
```

Keep both pairs consistent and remember `.env.local` overrides `.env`.

## 3. Placeholder dialect

Queries in `lib` and generated models are written with `?` placeholders.
`lib/models` rebinds them to `$1..$n` for Postgres drivers:

- `models.DialectForDriver(driver)` maps `pgx`, `pgx/v5`, `postgres`,
  `postgresql`, `lib/pq` to `DialectDollar`; everything else to
  `DialectQuestion`.
- `App.InitAuth` sets `cfg.Auth.Dialect = models.DialectForDriver(a.driver)`
  when the config leaves `AUTH_DB_DIALECT` empty.
- Project code calling model functions with `*sql.DB` directly must wrap the
  querier itself:

```go
q := libmodels.WithDialect(s.db, libmodels.DialectDollar)
car, err := models.GetCar(ctx, q, id)
```

Set `AUTH_DB_DIALECT=dollar` (or `question`) only to override detection.

## 4. Migration notes

- Migrations are plain goose SQL files; auth migrations live in
  `lib/auth/migrations/` and are applied to `goose_auth_version`, project
  migrations to the default goose table. Both still run with
  `mise run db:up`.
- Column types in the shipped SQL (`TEXT`, `INTEGER`, `TIMESTAMP`) work for
  SQLite and Postgres. Review defaults and auto-increment choices for other
  engines.
- The seed file (`internal/db/seed.sql`) uses SQLite `INSERT OR IGNORE`; it
  needs adapting for Postgres (`ON CONFLICT DO NOTHING`).

## 5. Verify

```sh
mise run db:up
mise run db:status
go run ./cmd/api
```

Migrations and `db:up` should succeed, `GET /api/cars` should return JSON, and
the demo seed data (if adapted) should be visible.
