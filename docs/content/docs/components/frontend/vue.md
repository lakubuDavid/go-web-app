---
title: "Example: Vue SPA"
weight: 4
---

Vue is **not included** in this repository. This page shows how a Vue 3
single-page application plugs into the boilerplate without changing the Go
layers: Vue renders client-side and calls the same Huma API, session cookie
and upload endpoints as the shipped Alpine
[example]({{< relref "/docs/components/frontend/web-spa.md" >}}).

> [!NOTE]
> This is an integration walkthrough, not shipped source. Steps
> [1–6 of the tutorial]({{< relref "/docs/tutorial/_index.md" >}}) stay
> unchanged; only the frontend in step 7 is replaced. For Vue rendered on the
> server, see [Nuxt in the SSR page]({{< relref "/docs/components/frontend/ssr.md" >}}#meta-frameworks-ssr-next-nuxt-sveltekit-astro).

## Create the app

Requires Node.js (pinned with your usual version manager). [Vite](https://vite.dev/guide/)
scaffolds the project; [Vue](https://vuejs.org/guide/introduction.html) is the
framework. Add routing ([Vue Router](https://router.vuejs.org/)) and, if
wanted, state ([Pinia](https://pinia.vuejs.org/)):

```sh
npm create vite@latest web-vue -- --template vue-ts
cd web-vue
npm install
npm install vue-router pinia
```

## Development wiring

Keep the browser same-origin so the `session` cookie works without adding a
global CORS middleware to the Go server. Run Vite, then choose **one** of
these:

### Option A — Go dev proxy (recommended here)

In `cmd/api/main.go`, replace the Alpine static mount with a per-environment
choice. API routes are registered first, so Huma still handles `/api/*` and
`/auth/*`; everything else is forwarded to Vite:

```go
if cfg.IsDev() {
    if err := lib.WithProxy(a.Router, lib.ProxyOptions{
        Root:            "/",
        TargetURL:       "http://localhost:5173",
        WithCredentials: true,
        Log:             a.Log,
    }); err != nil {
        return err
    }
} else {
    if err := lib.WithStaticServer(a.Router, lib.StaticServerOptions{
        Root:       "/",
        TargetPath: "./web-vue/dist",
        IsSPA:      true,
    }); err != nil {
        return err
    }
}
```

Start both processes (`go`/`mise run dev` for the API, `npm run dev` in
`web-vue/`) and open <http://127.0.0.1:8080/>. Vite HMR works through the
proxy, including WebSocket upgrades.

### Option B — Vite proxy config

Proxy only the API prefixes from Vite to Go and browse on port `5173`:

```ts
// vite.config.ts
export default defineConfig({
  server: {
    proxy: {
      "/api": "http://127.0.0.1:8080",
      "/auth": "http://127.0.0.1:8080",
      "/uploads": "http://127.0.0.1:8080",
    },
  },
});
```

Do not call `http://127.0.0.1:8080` cross-origin from the browser unless you
also add credentialed CORS on the Go side — the boilerplate has no global
CORS middleware; `WithCredentials` on the dev proxy is the only CORS helper.

## Calling the API

A small composable mirrors the Alpine helper: credentialed `fetch`, CSRF
token echo on unsafe methods (fetch `GET /auth/csrf` on startup when the
`csrf` cookie is missing), plus problem+json error extraction:

```ts
// src/lib/api.ts
export function csrfToken(): string {
  const part = document.cookie.split("; ").find((c) => c.startsWith("csrf="));
  return part ? decodeURIComponent(part.slice("csrf=".length)) : "";
}

async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method ?? "GET").toUpperCase();
  const headers = new Headers(init.headers);
  if (!["GET", "HEAD", "OPTIONS"].includes(method) && csrfToken()) {
    headers.set("X-CSRF-Token", csrfToken());
  }
  const res = await fetch(path, { credentials: "include", ...init, headers });
  if (res.status === 204) return null as T;
  const data = await res.json().catch(() => null);
  if (!res.ok) {
    throw new Error(data?.detail ?? data?.errors?.[0]?.message ?? res.statusText);
  }
  return data as T;
}

export const apiJson = <T>(path: string, body: unknown, method = "POST") =>
  api<T>(path, {
    method,
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
```

Use it from a view or a Pinia store:

```ts
const session = await api<{ user: User }>("/auth/session").catch(() => null);
const cars = await apiJson<{ cars: Car[] }>("/api/cars?limit=100", undefined, "GET");
```

For bearer-only clients (mobile, third-party JS), get a pair from
`POST /auth/token` and send `Authorization: Bearer <accessToken>`. Prefer the
httpOnly session cookie for first-party browsers; it is not readable by page
scripts.

Prefer generated types? Huma serves `/openapi.json`; generate a client with
your usual OpenAPI tooling or follow Huma's
[client SDK guide](https://huma.rocks/features/client-sdks/). Treat the spec
as the contract, not the Alpine code.

## Routes and uploads

Use Vue Router history mode with the same client paths as the example SPA so
email links keep working: `/`, `/verify-email?token=...`,
`/reset-password?token=...`. In production `lib.WithStaticServer` with
`IsSPA: true` falls back to `index.html` for extensionless paths, while
missing assets still `404`.

Upload a photo with `FormData` (component state holds the returned URL for
the listing payload):

```ts
const form = new FormData();
form.append("file", fileInput.value!.files![0]);
const { file } = await api<{ file: { url: string } }>("/api/uploads", {
  method: "POST",
  body: form, // no Content-Type header: the browser sets the multipart boundary
});
imageUrl.value = file.url;
```

## Production build

```sh
npm run build
```

Serve `web-vue/dist` either from the same Go binary
(`TargetPath: "./web-vue/dist"` above) or from any static host pointed at the
API origin. If the SPA and API end up on different origins in production,
you must add credentialed CORS (and matching `AUTH_COOKIE_SECURE` /
`SameSite` settings) yourself — same-origin is the zero-config path.

## Check

```sh
npm run build
curl -s http://127.0.0.1:8080/openapi.json | jq '.paths | keys'
```

## What to expect

- `npm run build` succeeds and writes `dist/index.html` plus hashed assets.
- Browsing the Go server shows the Vue app; `/api/cars` in the network tab
  returns listings, and a `401` on writes means the cookie/bearer is missing
  (see [accounts & auth]({{< relref "/docs/tutorial/05-auth.md" >}})).
- No Vue code exists in this repo until you create `web-vue/`; deleting it
  only removes the frontend mount in `cmd/api`.
