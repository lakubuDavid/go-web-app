---
title: "3. Service layer"
weight: 3
---

**Goal:** put business operations between HTTP and SQL, and see how the
composition root constructs and stores them.

**Files:** `internal/services/car.go`, `internal/app/app.go`,
`lib/uploads/service.go` (constructed the same way in step 6).

In this step you'll add the layer most tutorials skip — and the one that keeps this boilerplate testable. `CarService` is deliberately thin: it owns error wrapping, logging and the ownership rule, and it knows nothing about HTTP.

By the end of this step, you will have:

- traced a create call through routes → service → model → SQLite,
- seen why `ErrCarForbidden` must survive wrapping (`%w`),
- confirmed `internal/services` has zero HTTP dependencies.

## Why a service layer?

Models answer "how do I read/write rows?". Services answer "what does the app
do?" — validation, logging, side effects, combining models, calling other
services. Routes translate HTTP to service calls. Keeping HTTP out of services
means you can call them from a CLI, a background job or a test without a
router.

The rule is one-way: `routes → services → models`. Neither `models` nor
`services` imports `huma` or `chi`.

## CarService

`internal/services/car.go` holds a small struct with the database handle and a
logger:

```go
type CarService struct {
    db  *sql.DB
    log *slog.Logger
}

func NewCarService(db *sql.DB, log *slog.Logger) *CarService {
    if log == nil {
        log = slog.Default()
    }
    return &CarService{db: db, log: log}
}
```

Each method delegates to a model function, wraps errors with context, and
logs domain events:

```go
func (s *CarService) GetCar(ctx context.Context, id models.CarID) (models.Car, error) {
    car, err := models.GetCar(ctx, s.db, id)
    if err != nil {
        return models.Car{}, fmt.Errorf("services: get car %s: %w", id, err)
    }
    return car, nil
}

func (s *CarService) CreateCar(ctx context.Context, in models.CreateCarParams) (models.Car, error) {
    car, err := models.CreateCar(ctx, s.db, in)
    if err != nil {
        return models.Car{}, fmt.Errorf("services: create car: %w", err)
    }
    s.log.Info("car created", "car_id", car.ID)
    return car, nil
}
```

`ListCars` follows the same delegating pattern. `UpdateCar` and `DeleteCar`
add an ownership check before writing — the actor comes from the route's
authenticated principal, and admins may manage any listing:

```go
// UpdateCar updates a listing owned by actorID. Admins may edit any listing.
func (s *CarService) UpdateCar(ctx context.Context, car models.Car, actorID string, admin bool) (models.Car, error) {
    existing, err := models.GetCar(ctx, s.db, car.ID)
    if err != nil {
        return models.Car{}, fmt.Errorf("services: update car %s: %w", car.ID, err)
    }
    if !admin && existing.SellerID != actorID {
        return models.Car{}, models.ErrCarForbidden
    }
    car.SellerID = existing.SellerID // ownership never changes via payload
    updated, err := models.UpdateCar(ctx, s.db, car)
    if err != nil {
        return models.Car{}, fmt.Errorf("services: update car %s: %w", car.ID, err)
    }
    return updated, nil
}

// DeleteCar deletes a listing owned by actorID. Admins may delete any listing.
func (s *CarService) DeleteCar(ctx context.Context, id models.CarID, actorID string, admin bool) error {
    existing, err := models.GetCar(ctx, s.db, id)
    if err != nil {
        return fmt.Errorf("services: delete car %s: %w", id, err)
    }
    if !admin && existing.SellerID != actorID {
        return models.ErrCarForbidden
    }
    if err := models.DeleteCar(ctx, s.db, id); err != nil {
        return fmt.Errorf("services: delete car %s: %w", id, err)
    }
    return nil
}
```

Notice:

- Errors are wrapped with `%w`, so route handlers can still test
  `errors.Is(err, models.ErrCarNotFound)` and
  `errors.Is(err, models.ErrCarForbidden)`.
- The model errors (`ErrCarNotFound`, `ErrCarForbidden`) travel unchanged
  through the service; routes map the first to `404` and the second to `403`.
- The create log includes the new `car_id`; it appears in the server log as
  `msg="car created" car_id=...`.
- No HTTP types (`http.Request`, `huma.Context`) appear here.

For a request involving several steps, the service is the right place: for
example, a "feature listing" operation would read, validate, call
`UpdateCar`, and record an audit event with `app.Auditor.Record`.

## Request path through the layers

```mermaid
sequenceDiagram
    participant R as routes (internal/routes/car.go)
    participant S as services.CarService
    participant M as models (internal/models/car.go)
    participant DB as *sql.DB (SQLite)

    R->>S: CreateCar(ctx, CreateCarParams)
    S->>M: models.CreateCar(ctx, s.db, in)
    M->>M: NewCarID() -> UUIDv7
    M->>M: now = time.Now().UTC()
    M->>DB: INSERT INTO cars (...) VALUES (?, ?, ...)
    DB-->>M: ok
    M->>DB: SELECT ... FROM cars WHERE id = ?
    DB-->>M: row
    M-->>S: Car
    S->>S: log.Info("car created", "car_id", id)
    S-->>R: Car
```

## Wiring in internal/app

Services are constructed in one place. `internal/app/app.go` embeds `*lib.App`
and adds project services:

```go
type App struct {
    *lib.App

    CarService *services.CarService
    Uploads    *uploads.Service

    cfg lib.Config
}

func (a *App) InitServices() error {
    if a.Log == nil {
        return errors.New("app: logger not set")
    }
    if a.DB == nil {
        return errors.New("app: database not connected")
    }
    a.CarService = services.NewCarService(a.DB, a.Log)
    uploadSvc, err := uploads.New(a.cfg.Uploads, a.Log)
    if err != nil {
        return err
    }
    a.Uploads = uploadSvc
    return nil
}
```

`InitServices` runs after `InitAuth` in `cmd/api/main.go`, so services can
rely on the logger and database. `uploads.New` returns a disabled service when
`UPLOADS_ENABLED` is off, so nothing is created on disk in that case.

### Depending on another service

If a service needs another service, define a narrow interface in the consumer
and pass it through the constructor; `InitServices` wires leaf services
first. Do not construct another service inside `CarService` or import
`internal/app`.

```go
type Pricing interface {
    Quote(ctx context.Context, car models.Car) (int64, error)
}

type CarService struct {
    db      *sql.DB
    log     *slog.Logger
    pricing Pricing
}

func NewCarService(db *sql.DB, log *slog.Logger, pricing Pricing) *CarService {
    return &CarService{db: db, log: log, pricing: pricing}
}
```

```go
a.PricingService = services.NewPricingService(a.DB, a.Log)
a.CarService = services.NewCarService(a.DB, a.Log, a.PricingService)
```

Keep the dependency graph acyclic; for multi-service workflows add an
orchestrator service rather than having services call each other in a loop.
Plain reads/writes stay in `models`; cross-service atomic writes need an
explicit `models.Querier`/transaction boundary instead of reaching into another
service's `*sql.DB`. For async work, depend on a small producer interface
(`Enqueue`, `StartWorkflow`) rather than `*jobs.Service`.

## Check

```sh
go list -deps ./internal/services | grep -E 'huma|chi' || echo "no HTTP dependencies"
go test ./internal/...
```

## What to expect

- The first command prints `no HTTP dependencies`: neither `huma` nor `chi`
  is reachable from `internal/services`.
- `go test ./internal/...` reports `ok` for `internal/routes` and
  `[no test files]` for `internal/services` (the reference service only
  forwards to models).

> [!TIP]
> For a deeper test, write a test that uses a temporary SQLite database and
> calls `services.NewCarService(db, log)`. The `CarService` takes `*sql.DB`,
> so it works without starting an HTTP server.

## Checkpoint

- [ ] `go list -deps ./internal/services` shows no `huma`/`chi`.
- [ ] `go test ./internal/...` passes.
- [ ] You can point at exactly where ownership is enforced (`UpdateCar`/`DeleteCar`).

Next: [expose the REST API]({{< relref "/docs/tutorial/04-routes-and-openapi.md" >}}).
