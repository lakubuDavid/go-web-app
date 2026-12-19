---
title: "4. REST API & OpenAPI"
weight: 4
---

**Goal:** register the five car operations with [Huma](https://huma.rocks/),
understand how validation and docs come for free, and call them with curl.

**Files:** `internal/routes/car.go`, `cmd/api/main.go`, `lib/openapi.go`.

In this step you'll turn the service into a real API. This is where Huma earns its keep: typed structs become validation, OpenAPI and the Scalar UI with no extra code. You'll call every operation with curl and read the exact responses — including the failures.

By the end of this step, you will have:

- registered five car operations (two public reads, three protected writes),
- seen `201`/`401`/`403`/`422` responses produced by the same struct tags,
- browsed the generated docs at `/docs`.

## Operations first

Huma operations are declared with `huma.Register`. Each one carries an
Operation ID, method, path, summary, tags, default status and expected error
codes. The handler receives a typed input and returns a typed response:

```go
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

| Operation ID | Method + path | Auth | Success |
|---|---|---|---|
| `list-cars` | `GET /api/cars` | public | `200 {"cars": [...]}` |
| `get-car` | `GET /api/cars/{id}` | public | `200 {"car": {...}}` |
| `create-car` | `POST /api/cars` | required | `201 {"car": {...}}` |
| `update-car` | `PUT /api/cars/{id}` | required (owner or admin) | `200 {"car": {...}}` |
| `delete-car` | `DELETE /api/cars/{id}` | required (owner or admin) | `204` |

Protected operations add one inline middleware:

```go
Middlewares: huma.Middlewares{auth.HumaMiddleware(api, a.Auth, log)},
```

## Inputs, validation and outputs

Request data is described with normal Go structs and tags. Huma validates
before the handler runs, documents the fields in OpenAPI, and parses them from
query, path or JSON body:

```go
type listCarsInput struct {
    Limit  int `query:"limit" default:"50" minimum:"1" maximum:"100" doc:"Page size"`
    Offset int `query:"offset" default:"0" minimum:"0" doc:"Page offset"`
}

type carIDInput struct {
    ID string `path:"id" format:"uuid" doc:"Car listing identifier"`
}

type carPayload struct {
    Make        string `json:"make" required:"true" minLength:"1" maxLength:"80" doc:"Manufacturer"`
    Model       string `json:"model" required:"true" minLength:"1" maxLength:"80" doc:"Model name"`
    Year        int    `json:"year" required:"true" minimum:"1900" maximum:"2100" doc:"Model year"`
    Price       int64  `json:"price" required:"true" minimum:"0" doc:"Price in whole US dollars"`
    Mileage     int    `json:"mileage" required:"false" minimum:"0" doc:"Mileage in miles"`
    Description string `json:"description" required:"false" maxLength:"2000" doc:"Listing description"`
    ImageURL    string `json:"imageUrl" required:"false" maxLength:"2048" doc:"Listing image URL"`
}

// sellerId is never taken from the payload: the create handler stamps it
// from the authenticated principal (auth.RequirePrincipal(ctx)), and
// update/delete pass the actor ID (+ admin flag) to CarService.
```

Responses wrap the domain type in a small envelope so JSON reads naturally and
each schema has a name (`CarBody`, `CarsBody`):

```go
type carBody struct {
    Car models.Car `json:"car"`
}

type carsBody struct {
    Cars []models.Car `json:"cars"`
}

type carResponse struct {
    Body carBody
}
```

## Error mapping

Handlers translate domain errors to HTTP once, in `writeCarError`:

```go
func writeCarError(log *slog.Logger, action string, err error) error {
    if errors.Is(err, models.ErrCarNotFound) {
        return huma.Error404NotFound("car not found")
    }
    if errors.Is(err, models.ErrCarForbidden) {
        return huma.Error403Forbidden("you do not own this listing")
    }
    if log != nil {
        log.Error("routes: car "+action, "error", err)
    }
    return huma.Error500InternalServerError("internal error")
}
```

Unknown errors are logged with context and returned as a generic `500`, so
internal details never leak to clients. Errors use
[`application/problem+json`](https://www.rfc-editor.org/rfc/rfc9457).

## Registration order in cmd

Routes are registered after middlewares and before the static catch-all, so
`/api/cars` wins over `web/`:

```go
auth.RegisterRoutes(a.API, auth.Deps{Service: a.Auth, Log: a.Log})
uploads.RegisterRoutes(a.API, uploads.Deps{Service: a.Uploads, Auth: a.Auth, Log: a.Log})
routes.RegisterCarRoutes(a)

if err := lib.WithStaticServer(a.Router, lib.StaticServerOptions{
    Root:       "/",
    TargetPath: "./web",
    IsSPA:      true,
}); err != nil {
    return err
}
```

## Calling the API

Start the server ([step 1]({{< relref "/docs/tutorial/01-setup.md" >}})) and open
<http://127.0.0.1:8080/docs>. The Scalar UI lists the **cars** tag with all
five operations, generated schemas and a client to try requests.

Public read:

```sh
curl -s 'http://127.0.0.1:8080/api/cars?limit=1' | jq '.cars[0] | {id, make, model, imageUrl}'
```

```json
{
  "id": "0190f8c0-0006-7000-8000-000000000006",
  "make": "Mazda",
  "model": "MX-5 Miata",
  "imageUrl": "https://images.unsplash.com/photo-1489824904134-891ab64532f1?auto=format&fit=crop&w=1200&q=80"
}
```

Get one by ID:

```sh
curl -s http://127.0.0.1:8080/api/cars/0190f8c0-0006-7000-8000-000000000006 | jq '.car'
```

Writes need credentials. Without a cookie or bearer token:

```sh
curl -s -X POST http://127.0.0.1:8080/api/cars \
  -H 'Content-Type: application/json' \
  -d '{"make":"Mazda","model":"CX-5","year":2021,"price":26500}'
```

Expected `401` problem+json. Sign in to a cookie jar and fetch a CSRF token
(explained fully in [step 5]({{< relref "/docs/tutorial/05-auth.md" >}})):

```sh
curl -s -c /tmp/cars.cookies -X POST http://127.0.0.1:8080/auth/sign-in \
  -H 'Content-Type: application/json' \
  -d '{"email":"seller@example.com","password":"correct horse battery staple"}'

CSRF=$(curl -s -b /tmp/cars.cookies -c /tmp/cars.cookies \
  http://127.0.0.1:8080/auth/csrf | jq -r .csrfToken)
```

Create a listing with that cookie + CSRF token (without
`X-CSRF-Token`, cookie-session mutations fail with `403`; bearer clients
bypass CSRF):

```sh
curl -s -b /tmp/cars.cookies -X POST http://127.0.0.1:8080/api/cars \
  -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{"make":"Mazda","model":"CX-5","year":2021,"price":26500,"mileage":24000,"description":"Tutorial demo listing."}'
```

Expected `201` (IDs and timestamps vary; `$schema` omitted here):

```json
{
  "car": {
    "id": "01a28a16-3a9f-7213-bc5a-0bcdfa790f4c",
    "make": "Mazda",
    "model": "CX-5",
    "year": 2021,
    "price": 26500,
    "mileage": 24000,
    "description": "Tutorial demo listing.",
    "imageUrl": "",
    "sellerId": "0190f8c0-1000-7000-8000-000000000001",
    "createdAt": "2026-12-18T16:57:22.335137Z",
    "updatedAt": "2026-12-18T16:57:22.335137Z"
  }
}
```

Invalid data is rejected before the handler with `422`:

```sh
curl -s -b /tmp/cars.cookies -X POST http://127.0.0.1:8080/api/cars \
  -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{"make":"X","model":"Y","year":1800,"price":10}'
```

```json
{
  "title": "Unprocessable Entity",
  "status": 422,
  "detail": "validation failed",
  "errors": [
    { "message": "expected number >= 1900", "location": "body.year", "value": 1800 }
  ]
}
```

## Request flow for an authenticated create

```mermaid
sequenceDiagram
    participant C as Client (curl / SPA)
    participant M as Global middleware chain
    participant H as Huma POST /api/cars
    participant A as auth.HumaMiddleware
    participant S as CarService

    C->>M: POST /api/cars + session cookie + X-CSRF-Token
    M->>H: RequestID, log, rate limit, audit, recover, cache
    H->>H: Decode JSON + validate fields
    alt field validation fails
      H-->>C: 422 problem+json
    else valid input
      H->>A: authenticate cookie or bearer
      alt missing or invalid credentials
        A-->>C: 401 problem+json
      else principal found
        A->>S: CreateCar(ctx, params)
        S-->>H: models.Car
        H-->>C: 201 {"car": {...}}
      end
    end
```

## Check

```sh
curl -s http://127.0.0.1:8080/openapi.json | jq '.paths | keys'
```

## What to expect

- `/docs` renders the Scalar UI with the **cars** tag and the five operations.
- `/openapi.json` paths include `/api/cars` and `/api/cars/{id}`.
- `GET /api/cars` is public; `POST` without credentials returns `401`, and
  with a session cookie but no CSRF token returns `403`;
  `POST` with cookie + `X-CSRF-Token` (or a bearer token) returns `201` with
  the stored row including `sellerId`;
  `PUT /api/cars/{id}` by another non-admin seller returns `403`;
  `DELETE /api/cars/{id}` by the owner returns `204`.

> [!NOTE]
> `GET /api/cars/{id}` requires a UUID; an unknown UUID returns `404` with
> `{"title":"Not Found","status":404,"detail":"car not found"}`.

## Checkpoint

- [ ] `POST /api/cars` without credentials returns `401`.
- [ ] With cookie + `X-CSRF-Token` it returns `201` including `sellerId`.
- [ ] Editing another seller's listing returns `403`.
- [ ] Invalid `year` returns `422` before your handler runs.

Next: [accounts and auth]({{< relref "/docs/tutorial/05-auth.md" >}}).
