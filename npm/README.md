# @lakubudavid/create-go-web-app

Scaffold a new [go-web-app](https://github.com/lakubuDavid/go-web-app) project.
The template is git-cloned at run time, `git` history is stripped, the Go
module path is rewritten, and a fresh repository with an initial commit is
created.

```sh
npx @lakubudavid/create-go-web-app my-app
# equivalent npm-create form:
npm create @lakubudavid/go-web-app my-app
```

## Options

| Flag | Description |
|---|---|
| `--bare` | Bare template: removes the car marketplace demo (model/service/routes/migrations and the Alpine SPA in `web/`, replaced by a placeholder `index.html`). Auth, uploads, jobs, middlewares and the Go entity configure tool stay. |
| `--module <path>` | Go module path. Default: `github.com/<git-user>/<name>` (prompted interactively) |
| `--repo <url-or-path>` | Template git repo. Default: `https://github.com/lakubuDavid/go-web-app.git` |
| `--ref <ref>` | Branch, tag or commit to check out |
| `--dir <dir>` | Parent directory (default `.`) |
| `--force` | Overwrite a non-empty target directory |
| `--no-git` | Skip `git init` and the initial commit |
| `--yes` (`-y`) | Never prompt; skip post-install setup and print next steps |

Requires `git` on PATH; the generated project itself only needs Go + `mise`.

On an interactive terminal the CLI then prompts (each step can be declined) to:

- install mise with the official installer if it is missing,
- install project tools (`mise trust && mise install`),
- build local tools (`mise run prepare-tools`),
- install git hooks (`mise run hooks`),
- set up the local database (`mise run db:up`) and optionally seed demo data (`mise run db:seed`).

With `--yes` or a non-TTY the prompts and setup are skipped; run the printed steps manually:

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

Inside a generated project, add resources with the bundled entity configure
tool (`mise run configure <entity> --fields name:string`); it builds
`./tmp/bin/configure` via `mise run prepare-tools` automatically. Project
creation and resource configure are independent.
