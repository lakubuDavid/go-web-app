---
title: mise
weight: 3
---

`mise` manages tools, environment loading and tasks for the repo.

## Tools

Go `1.27`, `goose`, `air`, `lefthook`, `gitleaks`, `usql` (all resolved by
mise).

## Environment

`mise.toml` loads `.env` and `.env.local` for tasks (`_.file`), and sets
`COMMENTCHECK_CONFIG`. The Go binary loads the same files itself via
`cmd/api/main.go` (`loadEnv`).

## Tasks

| Task | What it does |
|---|---|
| `mise run db:create <name>` | `goose -dir internal/db/migrations create "<name>" sql` |
| `mise run db:up` | Create the SQLite parent directory when using SQLite, then apply auth migrations (`goose_auth_version` table) and project migrations |
| `mise run db:down` | Roll back one project migration, then one auth migration |
| `mise run db:status` | Migration status of both families |
| `mise run db:seed` | Run `internal/db/seed.sql` with `usql` against `DATABASE_URL` |
| `mise run dev` | Run the API with Air live reload (`air -c .air.toml`, builds to `./bin/api`) |
| `mise run prepare-tools` | Build local developer tools into `./tmp/bin`: `commentcheck` and `configure` |
| `mise run configure <entity> [--fields ...] [--dir ...] [--force]` | Build tools, then run `./tmp/bin/configure` |
| `mise run check:comments` | Run the comment checker on staged lines (`--profile commit`) |
| `mise run check:comments:push` | Run the comment checker on all tracked files (`--profile push`) |
| `mise run hooks` | Build local tools and install lefthook git hooks |

`GOOSE_DRIVER` and `GOOSE_DBSTRING` in `.env` select the database goose talks
to (`sqlite3` / `./data/db/app.db` by default); keep them consistent with
`DB_DRIVER` and `DATABASE_URL`. `.air.toml` watches `.go`, `.sql` and `.tmpl`
files and ignores `bin`, `tmp`, `data`, `docs`, `scripts`, `web` and `vendor`.

## Git hooks (`lefthook.yml`)

Installed with `mise run hooks`; opt-in.

- pre-commit (parallel): `gitleaks git --pre-commit --staged --redact --verbose`,
  `mise run prepare-tools && ./tmp/bin/commentcheck --staged --profile commit`
  on staged files, `gofmt` check on staged `*.go`.
- pre-push (parallel): `go vet ./...`, `go test ./...`, `go build ./...`, and
  `mise run prepare-tools && ./tmp/bin/commentcheck --all --profile push`.
- `./tmp/bin/` is gitignored; rebuild after changing the tools with
  `mise run prepare-tools`.

`gitleaks` config is `.gitleaks.toml` (extends default rules, allowlists
`.env.example` and `internal/db/testdata/.*`).

Status: opt-in dev tooling; env-backed via mise env loading and config-backed
by `mise.toml` / `lefthook.yml` / `.gitleaks.toml`.
