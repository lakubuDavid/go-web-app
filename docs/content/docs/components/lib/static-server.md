---
title: Static server
weight: 4
---

`lib.WithStaticServer(router, opts)` serves a directory of static files and
optionally behaves like an SPA host.

```go
lib.WithStaticServer(app.Router, lib.StaticServerOptions{
    Root:       "/",
    TargetPath: "./web",
    IsSPA:      true,
})
```

| Option | Meaning |
|---|---|
| `Root` | URL prefix to mount under; default `/` |
| `TargetPath` | Local directory to serve; required; validated at startup (must exist and be a directory) |
| `IsSPA` | Fall back to `index.html` for extensionless paths that are not files |

Behavior:

- Only `GET` and `HEAD`; other methods return `405` problem+json with
  `Allow: GET, HEAD`.
- `/` serves `index.html`; directories resolve to `<dir>/index.html`.
- With `IsSPA`, extensionless paths without a matching file serve
  `index.html`; unknown paths with an extension still return `404`, so a
  missing script never silently returns HTML.
- Uses `http.ServeContent`, preserving range and conditional requests.
- Registers a catch-all (`/*` or `<root>/*`), so mount it after API routes.
- No built-in auth, compression or cache headers; put it behind a proxy/CDN or
  add wrapping handlers if needed.

Required in template: the example wiring mounts the shipped Alpine demo
unconditionally with `Root: "/"`, `TargetPath: "./web"`, `IsSPA: true`
(config-backed through the Go options struct, no env variable). The helper
itself is generic boilerplate — point `TargetPath` at any built frontend
directory (`web/`, `web-react/dist`, `web-vue/dist`, …) or skip it for SSR
view routes and separate static hosting.
