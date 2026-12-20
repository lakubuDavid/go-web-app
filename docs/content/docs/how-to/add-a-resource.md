---
title: Add a resource
weight: 2
---

Uses the configure tool; see
[components/tooling/configure]({{< relref "/docs/components/tooling/configure.md" >}}) for flag
details. Build it with `mise run prepare-tools` (the `mise run configure` task does this automatically).

## 1. Generate

```sh
mise run configure blogPost --fields title:string,published:bool
```

(Equivalent to `./tmp/bin/configure blogPost --fields title:string,published:bool --dir .` or `go run ./scripts/configure ...`.)

Created files:

- `internal/models/blog_post.go`
- `internal/services/blog_post.go`
- `internal/routes/blog_post.go`

Entity names may be written in snake, camel or Pascal case. Supported field
types: `string`, `int`, `int64`, `float64`, `bool`, `time`. `id`, `createdAt`
and `updatedAt` are always included and must not be listed. Existing files are
not overwritten without `--force`.

## 2. Wire the service

In `internal/app/app.go`, add the field and construct it in `InitServices()`:

```go
type App struct {
    *lib.App

    CarService      *services.CarService
    BlogPostService *services.BlogPostService
}

func (a *App) InitServices() error {
    // ...
    a.BlogPostService = services.NewBlogPostService(a.DB, a.Log)
    return nil
}
```

## 3. Register the routes

In `cmd/api/main.go`, after `auth.RegisterRoutes`:

```go
routes.RegisterBlogPostRoutes(a.API, a.BlogPostService, a.Log)
```

Generated operations are mounted at `/<plural-kebab>` and
`/<plural-kebab>/{id}` (for example `/blog-posts`). If you want them under
`/api/...` like the template cars, edit the generated route file. Generated
routes are public; to protect mutations add the inline middleware:

```go
Middlewares: huma.Middlewares{auth.HumaMiddleware(api, a.Auth, a.Log)}
```

(inject `a.Auth` or the required dependency into the registration function).

## 4. Create and apply the migration

```sh
mise run db:create create_blog_posts
```

Edit the new file in `internal/db/migrations/`:

```sql
-- +goose Up
CREATE TABLE blog_posts (
    id TEXT PRIMARY KEY,
    title TEXT NOT NULL,
    published INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

-- +goose Down
DROP TABLE blog_posts;
```

Then:

```sh
mise run db:up
```

## 5. Check

- `GET /blog-posts` through the API, or `/docs` for the generated schema.
- `go test ./...` and `go vet ./...`.

## Notes

- The generated model uses `?` placeholders; on Postgres wrap the querier with
  `libmodels.WithDialect(s.db, libmodels.DialectDollar)` in the service
  methods (see [switch-database]({{< relref "/docs/how-to/switch-database.md" >}})).
- Services stay free of HTTP types; add business rules in the service, not in
  the route handler.
- Add audit events for important actions via `a.Auditor.Record(ctx, ...)` from
  the service or route.
