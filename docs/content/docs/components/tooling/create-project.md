---
title: Create a project (npx)
weight: 0
---

Creates a **new project** from this template over git: clone, strip history,
rewrite the Go module path, and start a fresh repository with an initial
commit. It is the Node package in `npm/`
(`@lakubudavid/create-go-web-app`, built on `citty` + `consola`). For adding
resources inside an existing project, use
[Configure]({{< relref "/docs/components/tooling/configure.md" >}}) instead —
the two tools are independent.

## Usage

```sh
npx @lakubudavid/create-go-web-app my-app
# equivalent npm-create form:
npm create @lakubudavid/go-web-app my-app
# from a local checkout (no npm registry needed):
node npm/bin/create-go-web-app.mjs my-app --repo .
```

On an interactive terminal the command then offers to install mise if it is missing (official installer), run `mise trust && mise install`, `mise run prepare-tools`, `mise run hooks`, `mise run db:up` and optionally seed demo data. With `--yes` or a non-TTY, setup is skipped and the printed Next steps can be run manually:

```sh
cd my-app
cp .env.example .env.local
mise install
mise run prepare-tools
mise run hooks
mise run db:up
mise run db:seed
mise run dev
```

Requirements for the CLI itself: Node ≥ 18 and `git` on `PATH`. The generated
project does **not** need Node — `npm/` is removed from it.

| Flag | Meaning |
|---|---|
| `<name>` (arg) | Project directory name; prompted for on an interactive terminal |
| `--bare` | Bare template: no car marketplace demo (see below) |
| `--module <path>` (`-m`) | Go module path; prompted interactively, otherwise derived (see below) |
| `--repo <url-or-path>` | Template git repo; default `https://github.com/lakubuDavid/go-web-app.git` |
| `--ref <ref>` | Branch, tag or commit to check out after cloning |
| `--dir <dir>` | Parent directory; default `.` |
| `--force` | Delete and overwrite a non-empty target directory |
| `--no-git` | Skip `git init` and the initial commit |
| `--yes` (`-y`) | Never prompt; use defaults and skip post-install setup |

## What it does

1. Validates the name (single directory segment; letters, digits, `-`, `.`,
   `_`) and refuses a non-empty target directory unless `--force` is passed
   (with `--force`, the directory is deleted first).
2. `git clone`s the repo (a local path works too, which is how CI tests it),
   checks out `--ref` if given, then deletes `.git` and the cloned `npm/`
   directory — scaffolder packaging is not part of a generated project.
3. With `--bare`, strips the demo (next section).
4. Rewrites the template module path `go.lakubudavid.me/go-web-app` to the
   new module in every text file, sets `APP_NAME=<name>` in `.env.example`,
   and retitles `README.md`.
5. Runs `git init -b main` and makes an initial commit when a git identity
   (`user.name`/`user.email`) is configured; otherwise it warns and leaves
   the commit to you.

Module path resolution, in order: `--module` → interactive prompt →
`github.user` git config or `GITHUB_USER` env (`github.com/<user>/<name>`) →
`github.com/<name>`. Prompts only happen when stdin/stdout are TTYs and
`--yes` is not set; without a name and without a TTY the command fails with
a usage error.

## `--bare`

The shipped template contains a worked car marketplace example. `--bare`
removes exactly that demo and nothing else:

| Removed / changed | Kept |
|---|---|
| `internal/models/car.go`, `internal/services/car.go`, `internal/routes/car.go` (+ test) | Auth, uploads, jobs, middlewares, `lib/` |
| Car migrations `00001_cars.sql` … `00003_car_ownership.sql` | `mise` tasks, entity configure tool, comment checker |
| `web/app.js`, `web/app.css` (Alpine demo) | Static server wiring in `cmd/api/main.go` |
| `CarService` field/wiring in `internal/app/app.go`, `RegisterCarRoutes` in `cmd/api/main.go` | `.gitkeep` placeholders in the emptied `internal/{models,services,routes}` dirs |

`web/index.html` is replaced by a minimal placeholder page (linking to
`/docs`) so `lib.WithStaticServer` keeps working, and
`internal/db/seed.sql` is emptied to a comment. The rewiring is done by
exact string anchors: if the template's `internal/app/app.go` or
`cmd/api/main.go` no longer contains them, project creation fails loudly instead
of emitting a project that does not compile.

## Alternatives

The scaffolder is one of four ways to start a project; see
[getting started]({{< relref "/docs/how-to/getting-started.md" >}}):

- GitHub template flow: `gh repo create my-app --template lakubuDavid/go-web-app --private --clone`
- Local `soop` scaffolder: `soop new go-web-app`
- Plain `git clone`, then delete `.git` and rewrite the module path by hand

## CI and publishing

Two workflows cover the scaffolder (`.github/workflows/`):

- `ci.yaml` — `go vet`/`go test` for this repo, plus a scaffolder job that
  runs the Node unit tests (`npm test`), scaffolds full and `--bare`
  projects from the current checkout, asserts the demo/module/commit
  expectations above, and builds and tests both generated projects.
- `publish.yaml` — publishes `@lakubudavid/create-go-web-app` to npm on a
  `v*` git tag (the tag must match `npm/package.json` `version`) or manual
  dispatch. It needs an `NPM_TOKEN` secret; publishing a fork requires
  renaming the package/scope in `npm/package.json` first.

Status: opt-in CLI tool, no env variables in the generated project, flags
only. Tests live in `npm/test/` (`node --test`).
