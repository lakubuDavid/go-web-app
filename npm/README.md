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
| `--bare` | Bare template: removes the car marketplace demo (model/service/routes/migrations and the Alpine SPA in `web/`, replaced by a placeholder `index.html`). Auth, uploads, jobs, middlewares and the Go entity scaffolder stay. |
| `--module <path>` | Go module path. Default: `github.com/<git-user>/<name>` (prompted interactively) |
| `--repo <url-or-path>` | Template git repo. Default: `https://github.com/lakubuDavid/go-web-app.git` |
| `--ref <ref>` | Branch, tag or commit to check out |
| `--dir <dir>` | Parent directory (default `.`) |
| `--force` | Overwrite a non-empty target directory |
| `--no-git` | Skip `git init` and the initial commit |

Requires `git` on PATH; the generated project itself only needs Go + `mise`.

After scaffolding:

```sh
cd my-app
cp .env.example .env
mise install
mise run db:up
mise run dev
```

Inside a generated project, add resources with the bundled entity
scaffolder (`mise run scaffold <entity> --fields name:string`); the two
scaffolders are independent.
