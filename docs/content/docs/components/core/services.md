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
- A service that needs another service takes a **narrow interface** in its
  constructor; `InitServices` wires the concrete service. Never construct
  another service inside a service or reach into `internal/app`.
- Keep dependencies acyclic (`A → B`, not `A ↔ B`); routes call one service or
  orchestrator, not a chain of services.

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

## Depending on another service

When `CarService` needs domain behavior from another service (pricing,
notifications, a workflow orchestrator), inject it through a narrow interface
defined in the consumer. `InitServices` constructs leaf services first and
wires the consumers:

```go
type Pricing interface {
    Quote(ctx context.Context, car models.Car) (int64, error)
}

type Notifier interface {
    ListingPublished(ctx context.Context, carID models.CarID) error
}

type CarService struct {
    db      *sql.DB
    log     *slog.Logger
    pricing Pricing
    notify  Notifier
}

func NewCarService(db *sql.DB, log *slog.Logger, pricing Pricing, notify Notifier) *CarService {
    if log == nil {
        log = slog.Default()
    }
    return &CarService{db: db, log: log, pricing: pricing, notify: notify}
}
```

```go
func (a *App) InitServices() error {
    // leaf services first
    a.PricingService = services.NewPricingService(a.DB, a.Log)
    a.NotifyService = services.NewNotifyService(a.DB, a.Log)

    // consumers depend on interfaces
    a.CarService = services.NewCarService(a.DB, a.Log, a.PricingService, a.NotifyService)
    return nil
}
```

- Depend on what the consumer calls, not `*OtherService`; this keeps unit
  tests simple with small fakes.
- Keep the graph acyclic. If two services need each other, extract shared
  logic into a model/helper or add an orchestrator service that coordinates
  both.
- Use `models` directly for plain reads/writes; call another service only for
  its rules or side effects.
- Do not pass `context.Context` to constructors or store it on the struct.
- Do not import `internal/app` or `internal/routes` from `internal/services`.
- Routes call one service/orchestrator; cross-service orchestration belongs in
  a service.

### Transactions and async work

- For writes spanning services that must be atomic, give the relevant methods
  an explicit `models.Querier`/transaction parameter and open the transaction
  in an orchestrator. Do not rely on another service's `*sql.DB`.
- For background work, depend on a producer interface instead of
  `*jobs.Service`:

```go
type Enqueuer interface {
    Enqueue(ctx context.Context, name string, payload any, opts ...jobs.EnqueueOption) (string, error)
}
```

`jobs.Service` satisfies `Enqueuer`; a `WorkflowStarter` interface can expose
`StartWorkflow(ctx, name, input) (string, error)`. Register handlers and
workflow definitions in the composition root.

### Testing dependencies

Use small fakes implementing the interface; no database or HTTP server is
needed for the consumer's unit tests. Prefer defining the interface in the
consumer file (for example `internal/services/car.go`), even when the
implementation lives in the same package or another package.
