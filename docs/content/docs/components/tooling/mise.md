---
title: mise
weight: 3
---

`mise` manages tools, environment loading and tasks for the repo.

## Tools

Go `1.27`, `goose`, `lefthook`, `gitleaks`, `usql` (all resolved by mise).

## Environment

`mise.toml` loads `.env` and `.env.local` for tasks (`_.file`), and sets
`COMMENTCHECK_CONFIG` and `COMMENTCHECK_FAIL_ON`. The Go binary loads the same
files itself via `cmd/api/main.go` (`loadEnv`).

## Tasks

| Task | What it does |
|---|---|
| `mise run db:create <name>` | `goose -dir internal/db/migrations create "<name>" sql` |
| `mise run db:up` | Apply auth migrations (`goose_auth_version` table), then project migrations |
| `mise run db:down` | Roll back one project migration, then one auth migration |
| `mise run db:status` | Migration status of both families |
| `mise run db:seed` | Run `internal/db/seed.sql` with `usql` against `DATABASE_URL` |
| `mise run scaffold <entity> [--fields ...] [--dir ...] [--force]` | Wrapper around `go run ./scripts/scaffold` |
| `mise run check:comments` | Run the comment checker on staged lines |
| `mise run hooks` | Install lefthook git hooks |

`GOOSE_DRIVER` and `GOOSE_DBSTRING` in `.env` select the database goose talks
to (`sqlite3` / `./app.db` by default); keep them consistent with `DB_DRIVER`
and `DATABASE_URL`.

## Git hooks (`lefthook.yml`)

Installed with `mise run hooks`; opt-in.

- pre-commit (parallel): `gitleaks git --pre-commit --staged --redact --verbose`,
  `commentcheck --staged` on staged files, `gofmt` check on staged `*.go`.
- pre-push (parallel): `go vet ./...`, `go test ./...`, `go build ./...`.

`gitleaks` config is `.gitleaks.toml` (extends default rules, allowlists
`.env.example` and `internal/db/testdata/.*`).

Status: opt-in dev tooling; env-backed via mise env loading and config-backed
by `mise.toml` / `lefthook.yml` / `.gitleaks.toml`.
