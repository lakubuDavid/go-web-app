---
title: Comment checker
weight: 2
---

Reports task markers in source comments so unfinished notes do not slip into
the codebase.

## Rules

Configured in `commentcheck.toml`:

| Tag | Level |
|---|---|
| `TODO` | warn | <!-- commentcheck:ignore -->
| `FIXME` | error | <!-- commentcheck:ignore -->
| `HACK` | warn | <!-- commentcheck:ignore -->
| `XXX` | error | <!-- commentcheck:ignore -->

- Default level for unlisted tags: `warn`.
- Scanned file types: `**/*.go`, `**/*.ts`, `**/*.tsx`, `**/*.js`, `**/*.jsx`,
  `**/*.sql`, `**/*.md`.
- Excluded: `web/node_modules/**`, `web/dist/**`,
  `internal/db/migrations/**`, `**/*_test.go`.
- Suppress one line with `//commentcheck:ignore` or
  `//commentcheck:ignore-next-line`.

## Usage

```sh
mise run check:comments          # staged lines only (uses --staged)
go run ./scripts/commentcheck --all
go run ./scripts/commentcheck --format github --fail-on error
```

Flags: `--staged`, `--all`, `--config`, `--fail-on`, `--format text|github`,
`--quiet`.

Exit code is 1 when errors are found, or when `fail-on` is `warn` and warnings
exist.

## Environment

`COMMENTCHECK_CONFIG`, `COMMENTCHECK_LEVEL`, `COMMENTCHECK_TAGS`,
`COMMENTCHECK_EXCLUDE`, `COMMENTCHECK_FAIL_ON`. `mise.toml` sets
`COMMENTCHECK_CONFIG=commentcheck.toml` and `COMMENTCHECK_FAIL_ON=warn` for
tasks; `commentcheck.toml` is also read by default when no env is set.

Status: opt-in developer tool; run manually or through the lefthook
pre-commit hook. Env- and config-backed (`commentcheck.toml` + flags).
