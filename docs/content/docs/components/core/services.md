---
title: Services
weight: 3
---

Services live in `internal/services` and hold business logic that may call
multiple model functions or perform side effects.

> [!IMPORTANT]
> **Worked example.** The car code on this page illustrates the boilerplate
> pattern with one concrete domain. The pattern is the boilerplate; the car
> types, functions and routes are sample application code to replace with
> your own domain. See [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}).

## Conventions

- One file and struct per aggregate: `type CarService struct`.
- Constructor `NewCarService(db *sql.DB, log *slog.Logger) *CarService`.
- Methods take `ctx`, domain arguments and return domain values/errors.
- Services do not import `huma` or `chi`; HTTP shape stays in routes.
- Services are constructed in one place: `internal/app.App.InitServices()`.
- Store services as pointers on `internal/app.App`.
- Log meaningful domain events (the template logs `car created`); wrap errors
  with context (`fmt.Errorf("services: create car: %w", err)`).

```go
type CarService struct {
    db  *sql.DB
    log *slog.Logger
}

func (s *CarService) DeleteCar(ctx context.Context, id models.CarID) error {
    if err := models.DeleteCar(ctx, s.db, id); err != nil {
        return fmt.Errorf("services: delete car %s: %w", id, err)
    }
    return nil
}
```

The template app's `CarService` forwards CRUD to `internal/models` with no
extra rules; it is the place to add validation, authorization checks, audit
calls (`app.Auditor.Record`) or cross-entity operations.
