---
title: "7. Example: Alpine.js SPA"
weight: 7
---

**Goal:** see how the shipped example `web/` turns the API into a working
marketplace without a build step, and verify the browser flows.

> [!IMPORTANT]
> This step is the **example frontend**, not a boilerplate requirement. The
> Alpine.js SPA can be deleted and replaced with
> [React]({{< relref "/docs/components/frontend/react.md" >}}),
> [Vue]({{< relref "/docs/components/frontend/vue.md" >}}), Svelte, or
> [server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}})
> without changing steps 1–6. See
> [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}})
> for the comparison.

**Files:** `web/index.html`, `web/app.js`, `web/app.css`,
`lib/static.go`.

In this step you'll open the shipped Alpine.js example in a browser and drive it end to end: browse, search, sign in, publish with a photo, edit, delete. Remember the framing from the tutorial overview: this SPA is one replaceable client of the API — React, Vue and SSR variants are documented in [frontend examples]({{< relref "/docs/components/frontend/examples.md" >}}) and need no Go changes.

By the end of this step, you will have:

- traced how the static server, the `carApp` component and the API fit together,
- published a listing with a photo through the UI,
- seen Edit/Delete appear only on your own listings.

## Serving the frontend

`cmd/api/main.go` mounts `web/` with `lib.WithStaticServer`:

```go
if err := lib.WithStaticServer(a.Router, lib.StaticServerOptions{
    Root:       "/",
    TargetPath: "./web",
    IsSPA:      true,
}); err != nil {
    return err
}
```

Because it is registered last, API routes win and everything else falls
through to the static handler:

- `/` serves `web/index.html`.
- Existing files (`/app.css`, `/app.js`) are served with `http.ServeContent`.
- Extensionless unknown paths (`/verify-email`, `/reset-password`) fall back
  to `index.html` for client-side routing.
- Unknown paths with an extension (`/missing.js`) return `404`, not HTML.
- Non-`GET`/`HEAD` methods return `405`.

The page loads [Alpine.js](https://alpinejs.dev/) 3.14 from jsDelivr, plus
`/app.css` and `/app.js`. There is no `node_modules`, no bundler, and nothing
to build. Prefer React, Vue, or SSR? Keep the API wiring and swap this mount:
`lib.WithProxy(app.Router, ...)` for a Vite dev server in development, a
built `dist/` directory via `lib.WithStaticServer` in production, or
`RegisterViewRoutes` handlers for Go-rendered pages (see
[dev proxy]({{< relref "/docs/components/lib/dev-proxy.md" >}}),
[React]({{< relref "/docs/components/frontend/react.md" >}}),
[Vue]({{< relref "/docs/components/frontend/vue.md" >}}) and
[SSR]({{< relref "/docs/components/frontend/ssr.md" >}})).

## One component, all state

`web/app.js` registers a single Alpine component `carApp` on `alpine:init`.
State includes:

| Field | Purpose |
|---|---|
| `route`, `user` | Current view (`app`, `verify`, `reset`) and signed-in user |
| `cars`, `loading`, `error`, `message` | Listing data and page status banners |
| `search`, `filteredCars` | Client-side filter over make, model, year and description |
| `authMode`, `authForm`, `authError` | Sign-in / sign-up / forgot-password forms |
| `showForm`, `editingId`, `carForm`, `saving`, `formError` | Create/edit listing dialog |
| `uploadingImage` | Photo upload progress state |
| `verifying`, `verifyDone`, `verifyError` | `/verify-email` view |
| `resetting`, `resetDone`, `resetError`, `resetPassword` | `/reset-password` view |

The shared API helper keeps requests same-origin (so the session cookie is
sent), echoes the readable `csrf` cookie as `X-CSRF-Token` on unsafe methods
(fetched from `GET /auth/csrf` on startup by `ensureCsrf()` when missing),
serializes JSON unless the body is already a `FormData`, returns `null`
for `204`, and extracts friendly messages from problem+json responses:

```js
async api(path, options = {}) {
  const init = { credentials: 'same-origin', ...options };
  const method = (init.method || 'GET').toUpperCase();
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method)) {
    const token = readCookie('csrf');
    if (token) {
      init.headers = { 'X-CSRF-Token': token, ...(init.headers || {}) };
    }
  }
  if (init.body !== undefined && typeof init.body !== 'string' && !(init.body instanceof FormData)) {
    init.headers = { 'Content-Type': 'application/json', ...(init.headers || {}) };
    init.body = JSON.stringify(init.body);
  }
  const response = await fetch(path, init);
  if (response.status === 204) {
    return null;
  }
  const text = await response.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = null;
  }
  if (!response.ok) {
    const firstError = data && Array.isArray(data.errors) && data.errors[0] ? data.errors[0].message : '';
    const message = (data && (data.detail || firstError || data.title)) || response.statusText || 'Request failed';
    const err = new Error(message);
    err.status = response.status;
    throw err;
  }
  return data;
}
```

## Client routes

`init()` reads `currentRoute()` from `window.location.pathname`:

| Path | Behavior |
|---|---|
| `/` | Load cars and session in parallel; render listings and auth panel |
| `/verify-email?token=...` | `POST /auth/verify-email` with the query token, show result |
| `/reset-password?token=...` | Show new-password form; submit `POST /auth/reset-password` |

`goHome()` uses `window.history.replaceState` to navigate back to `/` without
a reload.

## Listing interactions

- **Load**: `GET /api/cars?limit=100` fills `cars`; a loading message is shown
  while fetching and an error banner with **Retry** on failure.
- **Search**: `filteredCars` is a computed getter; filtering happens entirely
  in the browser.
- **Auth**: sign-in, sign-up and forgot-password post to `/auth/*`; after
  sign-in or sign-up the app refreshes the session and listings. A `401` on a
  save or delete clears `user` and asks the user to sign in again; a `403`
  shows "You can only edit/delete your own listings."
- **CSRF**: `ensureCsrf()` calls `GET /auth/csrf` on init when no `csrf`
  cookie is present, and `api()` adds `X-CSRF-Token` on unsafe methods.
- **Create/Edit**: the **Sell a car** button (visible when `user` is set) opens
  the form. `saveCar()` validates numbers client-side (`1900..2100` year,
  non-negative price/mileage) and calls `POST /api/cars` or
  `PUT /api/cars/{id}` with the JSON payload including `imageUrl`. The
  server stamps `sellerId` from the principal on create and rejects
  non-owner writes with `403`.
- **Delete**: confirmation dialog, then `DELETE /api/cars/{id}`, reload list.
  Edit/Delete only render when `canManage(car)` — the listing's `sellerId`
  matches the signed-in user, or the user has the `admin` role.
- **Photo upload**: the file input calls `uploadImage(event)`, which posts
  `FormData` to `/api/uploads` and stores the returned `url` in
  `carForm.imageUrl`. A preview `<img>` renders it before saving; the listing
  card falls back to a placeholder if the image fails to load.

```js
async uploadImage(event) {
  const input = event.target;
  const file = input.files && input.files[0];
  if (!file) {
    return;
  }
  this.uploadingImage = true;
  this.formError = '';
  try {
    const body = new FormData();
    body.append('file', file);
    const data = await this.api('/api/uploads', { method: 'POST', body });
    this.carForm.imageUrl = data.file.url;
  } catch (err) {
    if (err.status === 404) {
      this.formError = 'File uploads are disabled.';
    } else {
      this.formError = err.message || 'Could not upload the photo.';
    }
  } finally {
    this.uploadingImage = false;
    input.value = '';
  }
}
```

## UI state flow

```mermaid
stateDiagram-v2
    [*] --> SignedOut: GET /, /auth/session returns 401
    [*] --> Verify: path /verify-email
    [*] --> Reset: path /reset-password
    Verify --> Home: POST /auth/verify-email
    Reset --> Home: POST /auth/reset-password
    SignedOut --> SignIn: open account panel
    SignedOut --> SignUp: choose Create account
    SignedOut --> Forgot: choose Forgot password
    SignIn --> SignedIn: POST /auth/sign-in 200
    SignUp --> SignedIn: POST /auth/sign-up 201 (auto-login)
    SignedIn --> ListingForm: Sell a car or Edit
    ListingForm --> Uploading: choose image
    Uploading --> ListingForm: POST /api/uploads 201
    Uploading --> ListingForm: 404 uploads disabled / error
    ListingForm --> SignedIn: Publish / Save changes
    SignedIn --> SignedOut: Sign out (POST /auth/sign-out)
```

## Styling

`web/app.css` uses design tokens in `:root`: a white surface, `#3B82F6`
primary accent, an 8pt spacing scale, Roboto/Poppins/Inconsolata fonts loaded
from Google Fonts, 44px minimum controls, visible focus rings, and
`prefers-reduced-motion` handling. States cover loading, empty, error,
signed-out and signed-in views, plus image placeholders and form previews.

## What to expect in the browser

Run the app with uploads enabled ([step 6]({{< relref "/docs/tutorial/06-uploads.md" >}})), open
<http://127.0.0.1:8080/> and walk through:

1. **Browse** — six car cards with photos, year/price/mileage and
   descriptions.
2. **Search** — type `mazda`; the grid narrows to matching listings. Clear
   the field to restore all cards.
3. **Sign in** — use `seller@example.com` / `correct horse battery staple`.
   The header shows the email and **Sign out**; **Sell a car** and
   Edit/Delete buttons appear.
4. **Publish with photo** — click **Sell a car**, fill the fields, choose an
   image. While uploading the hint says "Uploading photo…", then a preview
   appears. Submit: a success message shows and the new listing appears at the
   top with its photo and your `sellerId`.
5. **Edit / Delete** — only on your own listings (or as `admin`): **Edit**
   opens the same form prefilled (including the photo); saving updates the
   card. **Delete** asks for confirmation, then removes it. Other sellers'
   listings show no action buttons.
6. **Sign out** — the user email and listing action buttons disappear; reads
   keep working because they are public.
7. **Uploads disabled** — with `UPLOADS_ENABLED=false`, choosing a photo
   shows "File uploads are disabled."

If a page path like `/verify-email` is refreshed directly, the SPA still loads
because the static server falls back to `index.html`; a missing asset like
`/nope.js` returns `404`.

## Checkpoint

- [ ] Home page lists seeded cars with photos; search filters them.
- [ ] Sign-in reveals **Sell a car** and your listings' action buttons.
- [ ] Publishing with a photo shows the new card at the top.
- [ ] Signing out hides writes again; reads still work.

Next: [test and extend]({{< relref "/docs/tutorial/08-testing-and-next.md" >}}).
