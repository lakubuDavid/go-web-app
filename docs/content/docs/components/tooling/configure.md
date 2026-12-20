---
title: Configure
weight: 1
---

Generates a model, a service and huma CRUD routes for a new resource inside an
existing project. It does not create a new project — for that, use
[Create a project]({{< relref "/docs/components/tooling/create-project.md" >}})
(the `npx` scaffolder in `npm/`).

## Usage

```sh
mise run configure blogPost --fields title:string,published:bool
# builds ./tmp/bin/configure via prepare-tools, then runs it
# or directly (after `mise run prepare-tools`)
./tmp/bin/configure blogPost --fields title:string,published:bool --dir .
# from source
go run ./scripts/configure blogPost --fields title:string,published:bool --dir .
```

| Flag | Meaning |
|---|---|
| `<entity>` (arg) | Entity name in snake, camel or Pascal case (`blogPost`, `blog_post`, `BlogPost`) |
| `--fields` | Comma-separated `name:type`; default `name:string` |
| `--dir` | Project root; default `.` |
| `--force` | Overwrite existing generated files |

Supported field types: `string`, `int`, `int64`, `float64`, `bool`, `time`.

## Generated files

- `internal/models/<entity>.go` — domain struct with `ID`, `CreatedAt`,
  `UpdatedAt`, CRUD free functions over `lib/models.Querier`, UUIDv7 IDs and
  `?` placeholders.
- `internal/services/<entity>.go` — `<Entity>Service` with `*sql.DB` and
  `*slog.Logger`.
- `internal/routes/<entity>.go` — huma CRUD operations at `/<plural-kebab>` and
  `/<plural-kebab>/{id}` with response wrappers and error mapping.

Naming rules:

- Table and columns are snake case, pluralized simply (`y` → `ies`,
  `s/x/z/ch/sh` → `es`, otherwise `s`).
- URL paths and tags are plural kebab; operation IDs are verb-kebab.
- `id`, `createdAt`, `updatedAt` always exist and are rejected in `--fields`;
  duplicate fields are rejected.
- Requires `go.mod` and `lib/models/querier.go` to exist.
- Existing files are not overwritten unless `--force` is passed.
- Every generated file is formatted with `go/format`; a formatting failure
  aborts the run.

## After generation

The command prints the remaining steps:

1. Wire the service into `internal/app.App.InitServices()`:
   `New<Entity>Service(a.DB, a.Log)`.
2. Register the routes in `cmd/api/main.go`:
   `routes.Register<Entity>Routes(a.API, a.<Entity>Service, a.Log)`.
3. Create the table:
   `mise run db:create create_<plural_snake>`, edit the migration, then
   `mise run db:up`.

Generated services pass `s.db` directly. Wrap with
`libmodels.WithDialect(s.db, libmodels.DialectDollar)` if the project uses
Postgres and queries need `$n` placeholder rebinding.

Templates live in `scripts/configure/templates/*.tmpl` and are embedded with
`//go:embed`; edit the templates, not string literals in `main.go`. The built
binary is ignored at `./tmp/bin/configure`; rebuild it with
`mise run prepare-tools` after changing the source.

Status: opt-in CLI tool, no env variables, flags only.
