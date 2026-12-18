---
title: "Example: Alpine.js SPA"
weight: 2
---

> [!IMPORTANT]
> This page documents the **shipped example frontend only**. The Alpine.js
> car marketplace in `web/` is demo code, not a boilerplate feature: replace
> it with React, Vue, Svelte, SSR or any other client. See
> [Examples]({{< relref "/docs/components/frontend/examples.md" >}}).

The example frontend is a single-page car marketplace with no build step.
Files: `web/index.html`, `web/app.css`, `web/app.js`, served by
`lib.WithStaticServer` at `/`.

## Structure

- `index.html` loads Google Fonts, `/app.css`, `/app.js`, and Alpine.js 3.14.9
  from CDN. The page is marked `x-data="carApp"` and `x-cloak`.
- `app.js` registers the Alpine component `carApp` on `alpine:init`, holds all
  state and API calls.
- `app.css` defines design tokens (colors, fonts, spacing) and component
  styles.

## Client routes

Handled in `currentRoute()` by pathname:

| Path | View |
|---|---|
| `/` | Listings, search, sign-in/sign-up/forgot forms, create/edit form for signed-in users |
| `/verify-email?token=...` | Calls `POST /auth/verify-email` on load |
| `/reset-password?token=...` | Form that calls `POST /auth/reset-password` |

Navigation between these views uses `history.replaceState` and local state; a
full reload on `/verify-email` or `/reset-password` works because the static
server falls back to `index.html` for extensionless paths.

## API calls

`api(path, options)` wraps `fetch` with `credentials: 'same-origin'`, JSON
bodies and problem+json error extraction. Endpoints used:

- `GET /api/cars?limit=100`, `POST /api/cars`, `PUT /api/cars/{id}`,
  `DELETE /api/cars/{id}`
- `POST /api/uploads` (multipart `FormData` with `file`; the response's
  `file.url` is stored in `carForm.imageUrl` and sent with the listing)
- `GET /auth/session`, `POST /auth/sign-in`, `POST /auth/sign-up`,
  `POST /auth/sign-out`, `POST /auth/forgot-password`,
  `POST /auth/verify-email`, `POST /auth/reset-password`

Listings render their `imageUrl` photo when present and fall back to a
placeholder if the image fails to load. Choosing a photo shows an upload
progress state and a preview; a `404` from `/api/uploads` displays "File
uploads are disabled."

On `401` from a mutation it clears local user state and asks the user to sign
in again.

## Design and accessibility

- Design tokens in `:root`: `#3B82F6` primary accent, white surfaces, 8pt
  spacing, Roboto/Poppins/Inconsolata.
- 44px controls, visible focus, skip link, ARIA roles/labels, reduced-motion
  check before smooth scrolling.
- States covered: loading, empty, error, signed-out, signed-in.

Example only: this Alpine SPA is the reference frontend wired in `cmd/api`
for the demo. It is not required by the boilerplate, has no env or Go config,
and is served as-is from `./web`. Alternatives:
[React]({{< relref "/docs/components/frontend/react.md" >}}),
[Vue]({{< relref "/docs/components/frontend/vue.md" >}}),
[server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}).
