---
title: Install
weight: 3
---

# Install / get started

Four ways to get this template onto your machine. They all end at the same
place — a fresh project directory you can configure and run — but they differ
in how much cleanup they do for you.

| Method | Needs | Strips git history | Rewrites Go module | `--bare` (no demo) |
|---|---|---|---|---|
| [npx package](#option-1--the-npx-scaffolder-recommended) | Node ≥ 18 + git | Yes, then `git init` + initial commit | Yes (`--module`, default from your git user) | Yes |
| [git clone](#option-2--plain-git-clone) | git | Only if you remove `.git` yourself | Manually | Manually |
| [degit / tiged](#option-3--degit-or-tiged) | Node (+ network) | Yes (tarball download) | Manually | No |
| [giget](#option-4--giget) | Node (no local git needed) | Yes (tarball download) | Manually | No |

## Option 1 — the npx scaffolder (recommended)

The scaffolder in [`npm/`](https://github.com/lakubuDavid/go-web-app/tree/main/npm)
clones this repository, rewrites the Go module path, strips history (and the
`npm/` directory itself), then `git init`s with an initial commit:

```sh
npx @lakubudavid/create-go-web-app my-app                    # full demo app
npx @lakubudavid/create-go-web-app my-app --bare             # no car demo
npx @lakubudavid/create-go-web-app my-app --module example.com/my-app
```

From a local checkout it works today without publishing:

```sh
node npm/bin/create-go-web-app.mjs my-app --repo .
```

What it does for you:

- Clones `https://github.com/lakubuDavid/go-web-app.git` (override with
  `--repo`/`--ref`), selecting the branch/tag/commit.
- Rewrites module `go.lakubudavid.me/go-web-app` everywhere (default
  `github.com/<your-git-user>/<name>`; override with `--module`) and sets
  `APP_NAME=<name>` in `.env.example`.
- `--bare` deletes the car demo (model/service/routes/migrations), unwires
  it from `internal/app` and `cmd/api/main.go`, replaces `web/` with a
  placeholder page, and empties the seed. Auth, uploads, jobs, middlewares
  and the entity configure tool stay.
- Removes `.git` and `npm/`, then `git init` + initial commit (skip with
  `--no-git`; skip all prompts/setup with `--yes`).
- On an interactive terminal, offers post-install setup: install mise if absent,
  `mise trust && mise install`, `mise run prepare-tools`, `mise run hooks`,
  `mise run db:up` and optional demo seed.

Full reference: [Create a project]({{< relref "/docs/components/tooling/create-project.md" >}}).

## Option 2 — plain git clone

The zero-dependency path. You own the cleanup:

```sh
git clone https://github.com/lakubuDavid/go-web-app.git my-app
cd my-app
rm -rf .git
git init
git add -A
git commit -m "initial commit from go-web-app template"
```

Then rewrite the module path by hand: replace every occurrence of
`go.lakubudavid.me/go-web-app` with your module (in `go.mod` and all
imports under `cmd/`, `internal/`, `lib/`, `scripts/`), and set
`APP_NAME=<name>` in `.env.example`. Skip the `rm -rf .git`/`git init` steps
if you want to keep the template history.

## Option 3 — degit or tiged

[degit](https://github.com/Rich-Harris/degit) downloads a tarball and leaves
no `.git` behind ([tiged](https://github.com/tiged/tiged) is its maintained
fork — prefer tiged):

```sh
npx tiged lakubuDavid/go-web-app my-app
# or the original:
npx degit lakubuDavid/go-web-app my-app
```

Add `--force` to overwrite a non-empty directory. Remember the manual steps
from the git-clone option afterwards: `git init` + initial commit, module
rewrite, and `APP_NAME`. Subdirectory mode (`degit user/repo/subdir`) exists
but this template lives at the repository root, so you don't need it.

## Option 4 — giget

[giget](https://github.com/unjs/giget) downloads templates as tarballs (no
local `git` required), with disk cache/offline support:

```sh
npx giget@latest gh:lakubuDavid/go-web-app my-app
npx giget@latest gh:lakubuDavid/go-web-app#main my-app   # explicit branch
```

Same manual follow-ups as degit: `git init` + initial commit and the module
rewrite. For private forks, pass `--auth <token>` (or set `GIGET_AUTH`).

## After cloning (all methods)

```sh
cd my-app
cp .env.example .env.local
mise install
mise run prepare-tools   # builds ./tmp/bin/commentcheck and ./tmp/bin/configure
mise run hooks           # optional: installs lefthook git hooks
mise run db:up
mise run db:seed         # optional demo data
mise run dev             # Air live reload, or: go run ./cmd/api
```

The `npx` command prompts for these setup steps interactively (mise, `mise install`, `prepare-tools`, hooks, DB migration/seed); use `--yes` to skip prompts and run them manually.

Then open <http://127.0.0.1:8080/> (car marketplace example) and
<http://127.0.0.1:8080/docs> (API docs). The
[tutorial]({{< relref "/docs/tutorial/_index.md" >}}) walks through every
layer from here; the short version is in
[getting started]({{< relref "/docs/how-to/getting-started.md" >}}).

> [!NOTE]
> `npm/` (the scaffolder source) is part of this template repo, not of
> generated projects: the npx scaffolder deletes it, and with the other
> methods you can simply delete it too. The Go app never depends on it.
