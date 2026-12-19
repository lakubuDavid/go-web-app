---
title: Models
weight: 2
---

Project domain models live in `internal/models`. They hold structs and SQL
functions only; they never import `huma`, `chi` or `internal/services`.

> [!IMPORTANT]
> **Worked example.** The car code on this page illustrates the boilerplate
> pattern with one concrete domain. The pattern is the boilerplate; the car
> types, functions and routes are sample application code to replace with
> your own domain. See [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}).

## Conventions

- One file per entity (template: `internal/models/car.go`).
- Entity-prefixed free functions: `GetCar`, `ListCars`, `CreateCar`,
  `UpdateCar`, `DeleteCar`.
- Each takes `ctx context.Context` and a narrow querier
  `lib/models.Querier` (`*sql.DB` and `*sql.Tx` both satisfy it).
- IDs are typed strings (`type CarID string`) generated with UUIDv7
  (`uuid.NewV7()`).
- Every regular model carries `ID`, `CreatedAt`, `UpdatedAt` in UTC; the
  model sets timestamps, never the caller.
- Struct tags describe JSON and OpenAPI (`json`, `doc`, `format`, `minimum`,
  `maxLength`); Huma reads them at registration, so no Huma import is needed.
- Queries use `?` placeholders. On Postgres wrap the querier with
  `libmodels.WithDialect(q, libmodels.DialectDollar)` or use the dialect-aware
  querier that `lib/auth` builds.

## Shared helpers (`lib/models`)

- `Querier` interface.
- `Dialect` (`DialectQuestion`, `DialectDollar`), `DialectForDriver(driver)`,
  `Rebind(query)`, `WithDialect(q, dialect)`.

```go
car, err := models.GetCar(ctx, q, models.CarID(id))
if errors.Is(err, models.ErrCarNotFound) { /* 404 */ }
```

The example car model is walked through in
[tutorial step 2]({{< relref "/docs/tutorial/02-models-and-migrations.md" >}}).
