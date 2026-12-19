---
title: Car routes
weight: 2
---

Registered by `routes.RegisterCarRoutes(a)` in `internal/routes/car.go`. This
is the reference resource of the boilerplate; operations are documented in the
generated OpenAPI spec under tag `cars`.

| Method | Path | Auth | Operation ID | Summary |
|---|---|---|---|---|
| GET | `/api/cars` | public | `list-cars` | List car listings |
| GET | `/api/cars/{id}` | public | `get-car` | Get one listing |
| POST | `/api/cars` | required | `create-car` | Create a listing (`201`) |
| PUT | `/api/cars/{id}` | required | `update-car` | Update a listing |
| DELETE | `/api/cars/{id}` | required | `delete-car` | Delete a listing (`204`) |

Protected operations use `auth.HumaMiddleware(api, a.Auth, log)`, so they
accept the session cookie or a bearer token according to `AUTH_TRANSPORTS`.

## List query

| Param | Type | Default | Bounds |
|---|---|---|---|
| `limit` | int | `50` | `1..100` |
| `offset` | int | `0` | `>= 0` |

Response: `{ "cars": [ Car, ... ] }` sorted newest first (`created_at DESC`).

## Car payload

| Field | Type | Required | Rules |
|---|---|---|---|
| `make` | string | yes | 1–80 chars |
| `model` | string | yes | 1–80 chars |
| `year` | int | yes | 1900–2100 |
| `price` | int64 | yes | >= 0, whole US dollars |
| `mileage` | int | no | >= 0, default 0 |
| `description` | string | no | max 2000 chars |
| `imageUrl` | string | no | max 2048 chars; usually the `url` returned by `POST /api/uploads` (see [upload routes]({{< relref "/docs/routes/uploads.md" >}})) |

## Car object

`id` (UUIDv7), `make`, `model`, `year`, `price`, `mileage`, `description`,
`imageUrl`, `sellerId`, `createdAt`, `updatedAt`. Single responses wrap it:
`{ "car": Car }`.

## Errors

- `401` problem+json for protected calls without valid credentials.
- `403` `you do not own this listing` (`models.ErrCarForbidden`) when a
  non-admin tries to update or delete another seller's listing.
- `404` `car not found` when the ID does not exist.
- `422` validation errors from Huma request decoding (for example
  `expected number >= 1900` for `year`).
- `500` generic error for unexpected failures (logged server-side).

Ownership: `POST` sets `sellerId` from the authenticated principal (`id`).
`PUT` and `DELETE` reload the listing and allow only its owner or a user
with the `admin` role; updates always rewrite the original `sellerId`, so
ownership cannot be transferred through the payload. The SPA mirrors this
with `canManage(car)` (owner or admin) for Edit/Delete visibility.
