---
title: Upload routes
weight: 2
---

# Upload routes

Mounted by `uploads.RegisterRoutes(api, deps)` only when uploads are enabled.
Source: `lib/uploads/routes.go`.

| Method | Path | Auth | Success | Notes |
|---|---|---|---|---|
| POST | `/api/uploads` | required | `201 {"file": {...}}` | `multipart/form-data` with a `file` part |
| GET | `{UPLOADS_URL_PREFIX}/{name}` (default `/uploads/{name}`) | public when `UPLOADS_PUBLIC_READ=true`, otherwise required | `200` file bytes | Streams the stored file |

When `UPLOADS_ENABLED=false` neither route is registered and both paths return
`404`.

## POST /api/uploads

- Middleware: `auth.HumaMiddleware` (session cookie or bearer token).
- Form field: `file` (image file).
- Allowed types default: `image/jpeg`, `image/png`, `image/webp`, `image/gif`;
  the type is detected from the bytes, not from the request header.
- Size limit default: 10 MiB (`UPLOADS_MAX_BYTES`).

Response `file` object:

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

`url` is root-relative. Store it in a resource field such as the example
listing's `imageUrl` (see [tutorial step 6]({{< relref "/docs/tutorial/06-uploads.md" >}})).

### Errors

| Condition | Status | Detail |
|---|---|---|
| Missing credentials | `401` | `unauthorized` |
| Missing `file` part or empty file | `422` | `file is required` / `file is empty` |
| Detected type not in allowlist | `415` | `unsupported file type` |
| Larger than `UPLOADS_MAX_BYTES` | `413` | `file too large` |
| Unknown stored name or invalid name | `404` | `file not found` |
| Uploads disabled | `404` | route absent |

## GET /uploads/{name}

Streams the stored file as a `huma.StreamResponse` with:

- `Content-Type` — detected type stored at upload time
- `Content-Length` — stored size
- `Content-Disposition: inline; filename="<name>"`
- `X-Content-Type-Options: nosniff`
- `Cache-Control: public, max-age=3600` when `UPLOADS_PUBLIC_READ=true`

With `UPLOADS_PUBLIC_READ=false`, the operation requires authentication and
does not send the public cache header.
