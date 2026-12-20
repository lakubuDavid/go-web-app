---
title: Routes
weight: 4
---

Route files live in `internal/routes` (template: `internal/routes/car.go`).
They adapt HTTP to services: request/response structs, Huma operations or chi
handlers, error mapping.

> [!IMPORTANT]
> **Worked example.** The car code on this page illustrates the boilerplate
> pattern with one concrete domain. The pattern is the boilerplate; the car
> types, functions and routes are sample application code to replace with
> your own domain. See [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}).

## Conventions

- A route package receives `*app.App` (template) or the specific dependencies
  it needs; registration functions are called from `cmd/api/main.go` after
  `SetupMiddlewares` and before the static/proxy catch-all.
- Transport types (Huma input/output structs, chi handlers) stay here; domain
  types stay in models.
- No routing style is imposed: use `huma.Register` for documented operations
  or raw chi handlers for undocumented endpoints.
- Error mapping: known domain errors become `huma.Error4xx`; unknown errors are
  logged and returned as a generic `500` so internals never leak.

## Huma operation example

```go
type listCarsInput struct {
    Limit  int `query:"limit" default:"50" minimum:"1" maximum:"100"`
    Offset int `query:"offset" default:"0" minimum:"0"`
}

type listCarsResponse struct {
    Body carsBody // struct { Cars []models.Car `json:"cars"` }
}

huma.Register(api, huma.Operation{
    OperationID: "list-cars",
    Method:      http.MethodGet,
    Path:        "/api/cars",
    Summary:     "List car listings",
    Tags:        []string{"cars"},
}, func(ctx context.Context, in *listCarsInput) (*listCarsResponse, error) {
    cars, err := svc.ListCars(ctx, in.Limit, in.Offset)
    if err != nil {
        return nil, writeCarError(log, "list", err)
    }
    return &listCarsResponse{Body: carsBody{Cars: cars}}, nil
})
```

## Per-route auth

Attach auth to individual Huma operations with the inline middleware:

```go
Middlewares: huma.Middlewares{auth.HumaMiddleware(api, a.Auth, a.Log)}
```

For chi routes use `auth.RequireAuth(a.Auth, a.Log)` on a route group or via
`Router.With(...)`. Protected handlers call `auth.RequirePrincipal(ctx)` /
`auth.PrincipalFromContext(ctx)` to read the caller.

See the endpoint reference in [routes/]({{< relref "/docs/routes/_index.md" >}}) and
the generated route template in
[components/tooling/configure]({{< relref "/docs/components/tooling/configure.md" >}}).
