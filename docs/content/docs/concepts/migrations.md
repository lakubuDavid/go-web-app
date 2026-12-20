---
title: Migrations
weight: 3
---

Schema management uses `goose`. Two migration families exist and never share
version numbers.

## Families

| Family | Directory | Goose version table | Runner |
|---|---|---|---|
| Auth (embedded in `lib`) | `lib/auth/migrations/` via `auth.Migrations` | `goose_auth_version` | `mise run db:up` |
| Project | `internal/db/migrations/` | default `goose_db_version` | `mise run db:up` |

- Auth migrations run **before** project migrations.
- Auth files are append-only: once a project applied a file, never edit it.
  New tables/columns get a new numbered file (for example deferred accounts
  table in `00002`).
- Project migrations are created with `mise run db:create <name>`.

## Tasks

```sh
mise run db:create add-users-table   # creates internal/db/migrations/<ts>_add-users-table.sql
mise run db:up                       # auth migrations, then project migrations
mise run db:status                   # both families
mise run db:down                     # one project migration, then one auth migration
mise run db:seed                     # run internal/db/seed.sql with usql
```

Goose uses `GOOSE_DRIVER` and `GOOSE_DBSTRING` from `.env` / `.env.local`
(default `sqlite3` and `./data/db/app.db`). Keep them consistent with
`DB_DRIVER` and `DATABASE_URL` (plus `DB_DSN` fallback) used by the app.
`mise run db:up` creates the SQLite parent directory before running goose.
Local data (`data/db/app.db`, `data/uploads/`) lives under `./data/`, which is
gitignored.

## Auth schema (`00001_auth.sql`)

- `users` — id, unique email, name, role, password_hash, email_verified_at,
  metadata JSON text, failed_login_attempts, locked_until, timestamps.
- `sessions` — id, user_id FK cascade, unique token_hash, audience, user_agent,
  ip, expires_at, created_at, last_used_at, revoked_at.
- `verifications` — id, user_id FK cascade, purpose (`email_verify`,
  `password_reset`), unique token_hash, expires_at, created_at, used_at.

## Project schema (example app)

The migrations below belong to the worked-example car app, not to the
boilerplate. A real project writes its own files in the same directory;
only the auth family ships with `lib`.

- `00001_cars.sql` — `cars` table: id text PK, make, model, year, price,
  mileage, description, created_at, updated_at; index on `created_at`.
- `00002_car_images.sql` — `ALTER TABLE cars ADD COLUMN image_url TEXT NOT
  NULL DEFAULT ''`.
- `00003_car_ownership.sql` — `ALTER TABLE cars ADD COLUMN seller_id TEXT NOT
  NULL DEFAULT ''` plus `idx_cars_seller_id`; the seed backfills ownership to
  the demo seller.
- Seed (`internal/db/seed.sql`) uses SQLite `INSERT OR IGNORE` and inserts six
  listings (with Unsplash photo URLs, all owned by the demo seller) plus the
  demo account `seller@example.com` / `correct horse battery staple`.

## Portability

- Migrations are plain SQL; use types and syntax supported by the target
  database when switching drivers (`INTEGER`, `TEXT`, `TIMESTAMP` work for
  SQLite and Postgres; verify for others).
- Queries in app code use `?` placeholders; `lib/models` rebinds them to `$n`
  for Postgres. See [how-to/switch-database]({{< relref "/docs/how-to/switch-database.md" >}}).
- Migrations are **not** run at application startup. Run them as a deploy step
  or release task (the Docker entrypoint in `docker-entrypoint.sh` runs them
  when `RUN_MIGRATIONS=true`).
