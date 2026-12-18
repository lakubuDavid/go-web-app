---
title: Uploads
weight: 6
---

# Uploads (`lib/uploads`)

Opt-in file upload module made of a framework-free service, a storage
contract and thin Huma routes.

## Files

| File | Responsibility |
|---|---|
| `config.go` | `Config`, `DefaultConfig`, `ConfigFromEnv`, `Validate` (disabled is always valid) |
| `service.go` | `Service`: `Save`, `Open`, `Delete`, `Config`, `Enabled`; MIME sniffing, UUIDv7 names, limits |
| `local.go` | `LocalStore`: atomic local writes under `UPLOADS_DIR`; `Store` interface |
| `routes.go` | `RegisterRoutes(api, Deps{Service, Auth, Log})`, multipart upload and streaming file route |

## Status

- **Opt-in** (`UPLOADS_ENABLED=false` by default). When disabled no routes are
  registered and no directory is created.
- Env-backed: `UPLOADS_ENABLED`, `UPLOADS_DRIVER`, `UPLOADS_DIR`,
  `UPLOADS_MAX_BYTES`, `UPLOADS_ALLOWED_TYPES`, `UPLOADS_URL_PREFIX`,
  `UPLOADS_PUBLIC_READ` (see [configuration]({{< relref "/docs/concepts/configuration.md#uploads" >}})).
- Config-backed: `uploads.Config` on `lib.Config` and
  `lib.WithUploads(func(*uploads.Config) { ... })`.
- Wired in `internal/app.App.InitServices` and `cmd/api/main.go`
  (`uploads.RegisterRoutes`).

## Service contract

```go
type Service struct { /* cfg, log, store, allowed */ }

func New(cfg Config, log *slog.Logger) (*Service, error)
func (s *Service) Enabled() bool
func (s *Service) Save(ctx context.Context, in SaveInput) (File, error)
func (s *Service) Open(ctx context.Context, key string) (Opened, error)
func (s *Service) Delete(ctx context.Context, key string) error
```

`Save` validates the size, sniffs the first 512 bytes with
`http.DetectContentType`, enforces the allowlist, generates a UUIDv7 name with
an extension from the detected type, and writes through `Store`. The client's
`Content-Type` and filename are not trusted.

`File` JSON: `id`, `name`, `url`, `contentType`, `size`. `Opened` returns a
read-seek-closer plus size, mod time and content type for streaming.

## Error mapping

| Sentinel | HTTP |
|---|---|
| `ErrDisabled`, `ErrNotFound`, `ErrInvalidName` | `404` |
| `ErrTooLarge` | `413` |
| `ErrUnsupportedType` | `415` |
| `ErrEmptyFile` | `422` |
| anything else | logged, `500` |

## Backends

`Store` is the storage contract:

```go
type Store interface {
    Put(ctx context.Context, key string, r io.Reader, maxBytes int64) (int64, error)
    Open(ctx context.Context, key string) (io.ReadSeekCloser, int64, time.Time, error)
    Delete(ctx context.Context, key string) error
}
```

`LocalStore` is the only implementation shipped. An object store (S3, R2,
GCS) only needs to implement the same three methods and be selected in
`uploads.New`.

There is no HTTP delete route in the template; call `Service.Delete` from
cleanup code or add an operation when you need it.
