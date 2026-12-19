---
title: "2. Model the data"
weight: 2
---

**Goal:** understand the `cars` table, the `models.Car` type, and how the app
changes schema without breaking existing databases.

**Files:** `internal/db/migrations/00001_cars.sql`,
`internal/db/migrations/00002_car_images.sql`,
`internal/db/migrations/00003_car_ownership.sql`, `internal/models/car.go`,
`internal/db/seed.sql`.

In this step you'll look at the data before touching any HTTP: the `cars` table, how migrations evolve it safely, and the Go model that mirrors it. Everything here — the `cars` schema included — is the worked example; the *pattern* (typed IDs, model-owned timestamps, `?` placeholders, append-only migrations) is the boilerplate part to copy.

By the end of this step, you will have:

- read all three `cars` migrations and know why they are separate files,
- mapped each column to its `models.Car` field,
- confirmed the schema through `usql` and `/openapi.json`.

## Migrations as append-only history

The tables come from [goose](https://github.com/pressly/goose) migrations. Two
families apply independently:

| Family | Directory | Version table |
|---|---|---|
| Auth (ships with the library) | `lib/auth/migrations/` | `goose_auth_version` |
| Project | `internal/db/migrations/` | default `goose_db_version` |

`00001_cars.sql` created the original listing columns:

```sql
-- +goose Up
CREATE TABLE cars (
    id TEXT PRIMARY KEY,
    make TEXT NOT NULL,
    model TEXT NOT NULL,
    year INTEGER NOT NULL,
    price INTEGER NOT NULL,
    mileage INTEGER NOT NULL DEFAULT 0,
    description TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP NOT NULL,
    updated_at TIMESTAMP NOT NULL
);

CREATE INDEX idx_cars_created_at ON cars (created_at);

-- +goose Down
DROP TABLE cars;
```

When listings gained photos, the schema changed with a **new** file instead
of editing `00001`:

```sql
-- internal/db/migrations/00002_car_images.sql
-- +goose Up
ALTER TABLE cars ADD COLUMN image_url TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE cars DROP COLUMN image_url;
```

Ownership followed the same pattern in `00003_car_ownership.sql`:

```sql
-- +goose Up
ALTER TABLE cars ADD COLUMN seller_id TEXT NOT NULL DEFAULT '';
CREATE INDEX idx_cars_seller_id ON cars (seller_id);

-- +goose Down
DROP INDEX idx_cars_seller_id;
ALTER TABLE cars DROP COLUMN seller_id;
```

The seed backfills `seller_id` to the demo seller for rows created before
this migration, and new listings store the creator's user ID (see
[service layer]({{< relref "/docs/tutorial/03-services.md" >}})).

> [!IMPORTANT]
> Applied migrations are history. Never edit a migration that has run; add the
> next numbered file (`mise run db:create <name>`). Auth migrations are embedded
> in the binary and follow the same rule. See
> [migrations]({{< relref "/docs/concepts/migrations.md" >}}).

The seed file (`internal/db/seed.sql`) uses SQLite's idempotent
`INSERT OR IGNORE` to add six listings with photo URLs, plus the demo seller
account. Re-running `mise run db:seed` is safe.

## The domain model

`internal/models/car.go` defines the entity and its SQL. The struct tags serve
both JSON and [Huma](https://huma.rocks/)'s OpenAPI generation, so no HTTP
import is needed:

```go
type CarID string

type Car struct {
    ID          CarID     `json:"id" doc:"Car listing identifier" format:"uuid"`
    Make        string    `json:"make" doc:"Manufacturer" maxLength:"80"`
    Model       string    `json:"model" doc:"Model name" maxLength:"80"`
    Year        int       `json:"year" doc:"Model year" minimum:"1900" maximum:"2100"`
    Price       int64     `json:"price" doc:"Price in whole US dollars" minimum:"0"`
    Mileage     int       `json:"mileage" doc:"Mileage in miles" minimum:"0"`
    Description string    `json:"description" doc:"Listing description" maxLength:"2000"`
    ImageURL    string    `json:"imageUrl" doc:"Listing image URL" maxLength:"2048"`
    SellerID    string    `json:"sellerId" doc:"Owner user identifier"`
    CreatedAt   time.Time `json:"createdAt"`
    UpdatedAt   time.Time `json:"updatedAt"`
}

type CreateCarParams struct {
    Make        string
    Model       string
    Year        int
    Price       int64
    Mileage     int
    Description string
    ImageURL    string
    SellerID    string
}
```

Decisions in this file:

- **Typed IDs**: `CarID` is a named string type, generated with UUIDv7
  ([google/uuid](https://github.com/google/uuid#uuidnewv7)) so IDs sort by
  creation time and index well.
- **Model-owned timestamps**: `CreateCar` and `UpdateCar` set
  `time.Now().UTC()`; callers cannot spoof `created_at` or `updated_at`.
- **No ORM**: queries are plain SQL through `lib/models.Querier`, which
  `*sql.DB` and `*sql.Tx` both satisfy. Parameters use `?`; on Postgres the
  querier can rewrite them to `$1..$n` with
  `lib/models.WithDialect` (see [switch database]({{< relref "/docs/how-to/switch-database.md" >}})).
- **Explicit column list**: `carColumns` is shared by select, insert and scan
  so adding a field is a single coordinated change.

The CRUD functions are free functions:

```go
func GetCar(ctx context.Context, q libmodels.Querier, id CarID) (Car, error)
func ListCars(ctx context.Context, q libmodels.Querier, limit, offset int) ([]Car, error)
func CreateCar(ctx context.Context, q libmodels.Querier, in CreateCarParams) (Car, error)
func UpdateCar(ctx context.Context, q libmodels.Querier, car Car) (Car, error)
func DeleteCar(ctx context.Context, q libmodels.Querier, id CarID) error
```

`CreateCar` inserts then reads the row back so the caller receives the stored
row; `UpdateCar`/`DeleteCar` inspect `RowsAffected()` and return
`ErrCarNotFound` when nothing matched. `ListCars` clamps `limit` (fallback 50)
and `offset` before running `ORDER BY created_at DESC LIMIT ? OFFSET ?`.

## Schema map

```mermaid
erDiagram
    users ||--o{ sessions : "opens"
    users ||--o{ verifications : "requests"

    users {
        TEXT id PK
        TEXT email UK
        TEXT name
        TEXT role
        TEXT password_hash
        TIMESTAMP email_verified_at
        TEXT metadata
        INTEGER failed_login_attempts
        TIMESTAMP locked_until
        TIMESTAMP created_at
        TIMESTAMP updated_at
    }

    sessions {
        TEXT id PK
        TEXT user_id FK
        TEXT token_hash UK
        TEXT audience
        TEXT user_agent
        TEXT ip
        TIMESTAMP expires_at
        TIMESTAMP created_at
        TIMESTAMP last_used_at
        TIMESTAMP revoked_at
    }

    verifications {
        TEXT id PK
        TEXT user_id FK
        TEXT purpose
        TEXT token_hash UK
        TIMESTAMP expires_at
        TIMESTAMP created_at
        TIMESTAMP used_at
    }

    cars {
        TEXT id PK
        TEXT make
        TEXT model
        INTEGER year
        INTEGER price
        INTEGER mileage
        TEXT description
        TEXT image_url
        TEXT seller_id
        TIMESTAMP created_at
        TIMESTAMP updated_at
    }
```

Listings carry a `seller_id` owner: the create route stamps it from the
authenticated principal, and update/delete allow only the owner or an
`admin`, returning `models.ErrCarForbidden` (`403`) otherwise (enforced in
`CarService`, see [service layer]({{< relref "/docs/tutorial/03-services.md" >}})).

## Check

```sh
mise run db:status
usql ./data/db/app.db -c 'select make, model, year, price, length(image_url) as img_len from cars order by created_at desc;'
curl -s http://127.0.0.1:8080/openapi.json | jq '.components.schemas.Car.properties | keys'
```

## What to expect

- `db:status` shows both migration families at their latest version.
- `usql` lists six rows; all have a non-empty `img_len`.
- The schema keys include `createdAt`, `description`, `id`, `imageUrl`,
  `make`, `mileage`, `model`, `price`, `sellerId`, `updatedAt`, `year` — the
  same set serialized by `GET /api/cars`.

## Try it: extend the model

After a change (or for your own field), you would:

1. `mise run db:create add_car_color` and edit the new SQL file.
2. Add the field to `models.Car` and `carColumns`, and to the insert/update
   queries in `internal/models/car.go`.
3. `mise run db:up`, then run the API and inspect `/openapi.json`.

The [scaffold generator]({{< relref "/docs/how-to/add-a-resource.md" >}}) does this for a whole
new entity.

## Checkpoint

- [ ] `mise run db:status` shows both migration families applied.
- [ ] `usql` lists six cars, all with photos and the demo seller as owner.
- [ ] The OpenAPI `Car` schema includes `sellerId` and `imageUrl`.

Next: [service layer]({{< relref "/docs/tutorial/03-services.md" >}}).
