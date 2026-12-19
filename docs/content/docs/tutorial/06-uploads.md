---
title: "6. Photo uploads"
weight: 6
---

**Goal:** turn on the opt-in uploads module, upload an image with an
authenticated request, attach its URL to a car listing, and serve it back.

**Files:** `lib/uploads/` (`config.go`, `service.go`, `local.go`, `routes.go`),
`lib/config.go`, `internal/app/app.go`, `cmd/api/main.go`.

In this step you'll switch on the opt-in uploads module and push a real image through it. Notice what the service refuses to trust: the client's filename and `Content-Type` header never decide anything — the bytes do.

By the end of this step, you will have:

- enabled uploads in `.env.local` and restarted the server,
- uploaded an image and received its canonical `/uploads/...` URL,
- attached that URL to a listing and fetched the bytes back.

## Turn it on

Uploads are disabled by default. Add these lines to `.env.local` (the
`.env.example` block is commented out):

```dotenv
UPLOADS_ENABLED=true
UPLOADS_DIR=./data/uploads
```

Then restart `mise run dev`. Configuration is read by `uploads.ConfigFromEnv`
inside `lib.ConfigFromEnv`; invalid values fail startup. Defaults:

| Variable | Default | Meaning |
|---|---|---|
| `UPLOADS_ENABLED` | `false` | Opt-in switch; disabled registers no routes and creates no directory |
| `UPLOADS_DRIVER` | `local` | Storage backend name |
| `UPLOADS_DIR` | `./data/uploads` | Local storage directory (created when enabled) |
| `UPLOADS_MAX_BYTES` | `10485760` (10 MiB) | Per-file size limit |
| `UPLOADS_ALLOWED_TYPES` | `image/jpeg,image/png,image/webp,image/gif` | Allowed detected MIME types |
| `UPLOADS_URL_PREFIX` | `/uploads` | URL prefix for the file-serving route |
| `UPLOADS_PUBLIC_READ` | `true` | When `false`, `GET` files also require auth |

The complete env reference is in
[configuration]({{< relref "/docs/concepts/configuration.md#uploads" >}}).

## How the module is built

Uploads follow the same layering as cars: a framework-free service, a storage
contract, and thin Huma routes.

- `uploads.Service` validates and stores files.
- `uploads.Store` is the storage interface; `LocalStore` writes files under
  `UPLOADS_DIR` atomically.
- `uploads.RegisterRoutes` is a no-op unless the service is enabled.

`internal/app/app.go` builds the service from the config:

```go
uploadSvc, err := uploads.New(a.cfg.Uploads, a.Log)
if err != nil {
    return err
}
a.Uploads = uploadSvc
```

`cmd/api/main.go` mounts the routes next to auth and cars:

```go
uploads.RegisterRoutes(a.API, uploads.Deps{Service: a.Uploads, Auth: a.Auth, Log: a.Log})
```

When disabled this call returns without registering anything, so
`/api/uploads` and `/uploads/{name}` are simply `404`.

## Saving a file

`Service.Save` never trusts the client's `Content-Type` or filename. It checks
the declared size, then sniffs the first 512 bytes with `http.DetectContentType`
from the standard library, checks the allowlist, generates a UUIDv7 name and an
extension derived from the detected type, and asks the store to write it:

```go
head := make([]byte, 512)
n, err := io.ReadFull(in.Reader, head)
// ... read errors other than EOF are fatal
if n == 0 {
    return File{}, ErrEmptyFile
}
contentType, _, err := mime.ParseMediaType(
    strings.ToLower(strings.TrimSpace(http.DetectContentType(head[:n]))),
)
if err != nil || contentType == "" {
    return File{}, ErrUnsupportedType
}
if _, ok := s.allowed[contentType]; !ok {
    return File{}, fmt.Errorf("%w: %s", ErrUnsupportedType, contentType)
}

id, err := uuid.NewV7()
key := id.String() + extensionFor(contentType, in.Name)
reader := io.MultiReader(bytes.NewReader(head[:n]), in.Reader)
size, err := s.store.Put(ctx, key, reader, s.cfg.MaxBytes)
```

The returned `File` is the JSON metadata:

```go
type File struct {
    ID          string `json:"id"`
    Name        string `json:"name"`
    URL         string `json:"url"`
    ContentType string `json:"contentType"`
    Size        int64  `json:"size"`
}
```

## The routes

`RegisterRoutes` uses
[Huma's multipart support](https://huma.rocks/features/request-inputs/#multipart-form-data). The
upload operation is protected by the same auth middleware as car writes:

```go
type uploadForm struct {
    File huma.FormFile `form:"file" required:"true" doc:"Image file (JPEG, PNG, WebP or GIF)"`
}

type uploadInput struct {
    RawBody huma.MultipartFormFiles[uploadForm]
}

huma.Register(api, huma.Operation{
    OperationID:   "upload-file",
    Method:        http.MethodPost,
    Path:          "/api/uploads",
    Summary:       "Upload an image",
    Tags:          []string{"uploads"},
    DefaultStatus: http.StatusCreated,
    Middlewares:   huma.Middlewares{auth.HumaMiddleware(api, deps.Auth, log)},
}, func(ctx context.Context, in *uploadInput) (*uploadResponse, error) {
    file := in.RawBody.Data().File
    out, err := deps.Service.Save(ctx, uploads.SaveInput{
        Name:   file.Filename,
        Reader: file,
        Size:   file.Size,
    })
    if err != nil {
        return nil, uploadProblem(log, err)
    }
    return &uploadResponse{Body: uploadedFileBody{File: out}}, nil
})
```

The second operation is `GET /uploads/{name}`. It streams the stored file with
`Content-Type`, `Content-Length`, `Content-Disposition: inline` and
`X-Content-Type-Options: nosniff`; when `UPLOADS_PUBLIC_READ=true` it also sets
`Cache-Control: public, max-age=3600`. With public reads off it requires auth
and omits the public cache header. See the full endpoint reference in
[routes/uploads]({{< relref "/docs/routes/uploads.md" >}}).

## Try it

Sign in first to get a cookie jar (from [step 5]({{< relref "/docs/tutorial/05-auth.md" >}})):

```sh
curl -s -c /tmp/cars.cookies -X POST http://127.0.0.1:8080/auth/sign-in \
  -H 'Content-Type: application/json' \
  -d '{"email":"seller@example.com","password":"correct horse battery staple"}'

CSRF=$(curl -s -b /tmp/cars.cookies -c /tmp/cars.cookies \
  http://127.0.0.1:8080/auth/csrf | jq -r .csrfToken)
```

Upload any JPEG, PNG, WebP or GIF:

```sh
curl -s -b /tmp/cars.cookies -X POST http://127.0.0.1:8080/api/uploads \
  -H "X-CSRF-Token: $CSRF" \
  -F 'file=@/path/to/car.png;type=image/png' | jq
```

Expected `201` (IDs vary):

```json
{
  "file": {
    "id": "01a28a16-3be5-74ab-a790-df4de89a28ab.png",
    "name": "car.png",
    "url": "/uploads/01a28a16-3be5-74ab-a790-df4de89a28ab.png",
    "contentType": "image/png",
    "size": 70
  }
}
```

Attach the URL to a new listing:

```sh
curl -s -b /tmp/cars.cookies -X POST http://127.0.0.1:8080/api/cars \
  -H "X-CSRF-Token: $CSRF" \
  -H 'Content-Type: application/json' \
  -d '{"make":"Mazda","model":"CX-5","year":2021,"price":26500,"imageUrl":"/uploads/01a28a16-3be5-74ab-a790-df4de89a28ab.png"}'
```

Fetch the file:

```sh
curl -s -o /dev/null -D - http://127.0.0.1:8080/uploads/01a28a16-3be5-74ab-a790-df4de89a28ab.png
```

Expected headers include `Content-Type: image/png`, `Content-Length: …`,
`Cache-Control: public, max-age=3600` and `X-Content-Type-Options: nosniff`.

Failure cases to verify:

| Request | Status | Body detail |
|---|---|---|
| `POST /api/uploads` without credentials | `401` | `unauthorized` |
| `POST /api/uploads` with cookie but no `X-CSRF-Token` | `403` | `invalid csrf token` |
| `POST /api/uploads` with chat or other non-image text file | `415` | `unsupported file type` |
| File larger than `UPLOADS_MAX_BYTES` | `413` | `file too large` |
| Empty file | `422` | `file is empty` |
| Uploads disabled (`/api/uploads` or `/uploads/...`) | `404` | route not registered |
| Unknown stored file name | `404` | `file not found` |

## Upload flow

```mermaid
sequenceDiagram
    participant B as Browser SPA (web/app.js)
    participant H as Huma POST /api/uploads
    participant A as auth.HumaMiddleware
    participant S as uploads.Service
    participant LS as LocalStore (data/uploads)

    B->>H: multipart/form-data {file}
    H->>A: authenticate cookie or bearer
    A-->>H: Principal
    H->>S: Save(ctx, {name, reader, size})
    S->>S: size <= MaxBytes, sniff first 512 bytes, check allowed types
    S->>S: UUIDv7 + extension from detected Content-Type
    S->>LS: Put(key, reader, MaxBytes) atomically
    LS-->>S: bytes written
    S-->>H: File{id, name, url, contentType, size}
    H-->>B: 201 {"file": {...}}
    B->>B: carForm.imageUrl = data.file.url
    B->>H: POST /api/cars {"imageUrl": "/uploads/..."}
    Note over B,LS: GET /uploads/{name} streams the image from LocalStore
```

> [!NOTE]
> The response `url` is root-relative (`/uploads/<uuid>.<ext>`), which works
> for the same-origin SPA. If the API moves behind a CDN or different origin,
> expose a public base URL or transform `file.url` in the client. There is no
> delete HTTP route in the template; `uploads.Service.Delete` exists for
> future cleanup or object-store adapters.

## What to expect

- With `UPLOADS_ENABLED=true`, `data/uploads/` exists after the first upload
  and contains files named `<uuidv7>.<ext>`.
- The upload response is `201` with a `file` object whose `url` starts with
  `/uploads/`.
- `GET` on that URL returns the image bytes with `nosniff` and the detected
  `Content-Type`, even if the client sent a fake `Content-Type` on upload.
- A new listing created with `imageUrl` displays its photo in the SPA after
  [step 7]({{< relref "/docs/tutorial/07-frontend.md" >}}).

## Checkpoint

- [ ] `POST /api/uploads` with cookie + CSRF returns `201`.
- [ ] A text file upload returns `415`; oversize returns `413`.
- [ ] `GET /uploads/{name}` serves the image with `nosniff` headers.

Next: [the Alpine.js SPA]({{< relref "/docs/tutorial/07-frontend.md" >}}).
