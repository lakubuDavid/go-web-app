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

## Suppressing findings

- Same line: `// TODO: ignored on this line //commentcheck:ignore`
- Next line: `// commentcheck:ignore-next-line` followed by the finding.
- Standalone directive: a line containing only `commentcheck:ignore` (for
  example `// commentcheck:ignore` or `<!-- commentcheck:ignore -->`)
  suppresses that line and the immediately following line:

```go
// commentcheck:ignore
// FIXME: God only knows how we will fix this
```

## Profiles

Profiles let hooks apply different severity and failure rules without editing
the base rules. Define them in `commentcheck.toml`:

```toml
[profiles.commit]
fail_on = "warn"

[profiles.commit-main]
fail_on = "warn"

[profiles.push]
fail_on = "error"
[[profiles.push.rule]]
# commentcheck:ignore
tag = "FIXME"
level = "warn"

[profiles.push-main]
fail_on = "error"
[[profiles.push-main.rule]]
# commentcheck:ignore
tag = "FIXME"
level = "error"
```

- A profile can override `fail_on`, `level` (default level for rules declared
  in that profile), and `rule` entries by tag. Rule levels accept `warn`,
  `error`, or `off` (removes the tag).
- Selection: `--profile push` checks for `push-<branch>` first and falls back
  to `push`. The branch comes from `--branch`, `COMMENTCHECK_BRANCH`, or the
  current git branch. With no profiles defined, the base config is used.
- Example: `push` makes FIXME a warning and `fail_on = "error"` so it passes; <!-- commentcheck:ignore -->
  on `main`, `push-main` makes FIXME an error again so pushes fail. <!-- commentcheck:ignore -->
- Precedence: CLI flags > environment > selected profile > base config.

## Usage

```sh
mise run prepare-tools           # builds ./tmp/bin/commentcheck
mise run check:comments          # staged lines, --profile commit
mise run check:comments:push     # all tracked files, --profile push
./tmp/bin/commentcheck --all --profile push --branch main
./tmp/bin/commentcheck --format github --fail-on error
```

Flags: `--staged`, `--all`, `--config`, `--profile`, `--branch`, `--fail-on`,
`--format text|github`, `--quiet`.

Exit code is 1 when errors are found, or when `fail-on` is `warn` and warnings
exist. `fail-on error` reports warnings but exits 0.

## Environment

`COMMENTCHECK_CONFIG`, `COMMENTCHECK_PROFILE`, `COMMENTCHECK_BRANCH`,
`COMMENTCHECK_LEVEL`, `COMMENTCHECK_TAGS`, `COMMENTCHECK_EXCLUDE`,
`COMMENTCHECK_FAIL_ON`. `mise.toml` sets `COMMENTCHECK_CONFIG` for tasks and
hooks; `commentcheck.toml` is also read by default when no env is set.

Status: opt-in developer tool built into `./tmp/bin/commentcheck` by
`mise run prepare-tools`; run manually or through the lefthook pre-commit
(`--profile commit`) and pre-push (`--profile push`) hooks (which rebuild it
first). Env- and config-backed (`commentcheck.toml` + flags).
