---
title: Examples
weight: 1
---

The car marketplace and the Alpine.js SPA in this repository are **worked
examples**, not features you must keep. They exist so every library path has a
runnable reference. The boilerplate is the reusable Go `lib`, the composition
pattern, tooling and contracts — the car domain and any one frontend are
replaceable.

> [!IMPORTANT]
> Treat `internal/models/car.go`, `internal/services/car.go`,
> `internal/routes/car.go`, the `cars` migrations and seed rows, and `web/`
> (Alpine.js) as sample application code. Delete or rewrite them for a real
> project. Nothing in `lib` depends on cars.

## What is what

| Layer | Paths | Status | Keep or replace? |
|---|---|---|---|
| Reusable library | `lib/auth`, `lib/middlewares`, `lib/models`, `lib/uploads`, `lib/openapi.go`, `lib/static.go`, `lib/proxy.go` | **Boilerplate** | Keep; import, configure, or extend |
| App skeleton | `lib.App`, `internal/app.App` embedding pattern, `cmd/api` wiring order | **Boilerplate pattern** | Keep the shape; swap your own services and routes |
| Tooling | `mise.toml`, `.air.toml`, `scripts/configure`, `scripts/commentcheck`, `./tmp/bin/`, hooks | **Boilerplate** | Keep; extend tasks as needed |
| Car domain | `internal/models/car.go`, `internal/services/car.go`, `internal/routes/car.go`, `internal/db/migrations/00001_cars.sql`, `00002_car_images.sql`, car rows in `internal/db/seed.sql` | **Example** | Replace with your domain |
| Seed account | `seller@example.com` in `internal/db/seed.sql` | **Example** | Replace; never ship demo credentials |
| Alpine SPA | `web/index.html`, `web/app.js`, `web/app.css` | **Example frontend** | Replace with React, Vue, Svelte, SSR, native clients, or no UI |
| Photos on listings | `cars.image_url` + uploads route usage in the SPA | **Example usage** of the boilerplate `lib/uploads` module | `lib/uploads` is boilerplate; wiring a field named `imageUrl` is example code |

The composition root (`cmd/api/main.go`) currently chooses the example wiring:
it constructs `CarService`, registers car routes and mounts `web/`. A real
project keeps the *order* (config → logger → database → auth → services →
middlewares → routes → frontend mount → run) and substitutes its own steps.

## One API contract, many frontends

Every frontend below consumes the same contract, so the choice of UI does not
change the Go layers in [steps 1–6 of the tutorial]({{< relref "/docs/tutorial/_index.md" >}}):

- Huma operations with problem+json errors; machine-readable description at
  `/openapi.json` (see [OpenAPI]({{< relref "/docs/components/lib/openapi.md" >}})).
- Session cookie (same-origin) and/or `Authorization: Bearer` JWT, gated by
  `AUTH_TRANSPORTS` (see [auth model]({{< relref "/docs/concepts/auth-model.md" >}})).
- Optional multipart uploads via `POST /api/uploads` (see
  [uploads]({{< relref "/docs/components/lib/uploads.md" >}})).

```mermaid
flowchart LR
    subgraph boilerplate["go-web-app boilerplate"]
        API["chi + Huma API<br/>/api/cars · /auth/* · /api/uploads (example routes shown)"]
        STATIC["lib.WithStaticServer<br/>serves a built directory"]
        PROXY["lib.WithProxy<br/>dev-server reverse proxy"]
        DOCS["OpenAPI<br/>/openapi.json · /docs"]
    end

    ALPINE["Example: Alpine.js SPA<br/>web/ (shipped)"]
    REACT["React SPA<br/>Vite (not included)"]
    VUE["Vue SPA<br/>Vite (not included)"]
    SSR["SSR app<br/>Next / Nuxt / SvelteKit / Astro / Go templates (not included)"]
    OTHER["Other clients<br/>mobile, CLI, third-party JS"]

    ALPINE -->|"same-origin fetch"| API
    REACT -->|"axios + credentials"| API
    VUE -->|"axios + credentials"| API
    SSR -->|"server-side fetch, forwards cookie/bearer"| API
    OTHER --> API
    STATIC -.->|"serves dist/ or web/"| ALPINE
    PROXY -.->|"dev only"| REACT
    PROXY -.->|"dev only"| VUE
    DOCS -.->|"generate types/clients"| REACT
    DOCS -.->|"generate types/clients"| VUE
```

## Frontend options

| Option | Rendering | Build step | Where it runs | Fit | Docs |
|---|---|---|---|---|---|
| Alpine.js SPA (shipped example) | Client-side only | None (CDN script) | Served by `lib.WithStaticServer` from `web/` | Small internal tools and demos; fastest start | [Example: Alpine.js SPA]({{< relref "/docs/components/frontend/web-spa.md" >}}) · [alpinejs.dev](https://alpinejs.dev/start-here) |
| React SPA | Client-side only | Vite build to `dist/` | `lib.WithStaticServer` over `dist/`, or any static host | Component-rich product UIs in the React ecosystem | [Example: React SPA]({{< relref "/docs/components/frontend/react.md" >}}) · [react.dev](https://react.dev/learn) |
| Vue SPA | Client-side only | Vite build to `dist/` | `lib.WithStaticServer` over `dist/`, or any static host | Progressive, template-friendly UIs in the Vue ecosystem | [Example: Vue SPA]({{< relref "/docs/components/frontend/vue.md" >}}) · [vuejs.org](https://vuejs.org/guide/introduction.html) |
| Svelte SPA / SvelteKit | Client-side, or SSR with SvelteKit | Vite/SvelteKit build | Static host, or its own Node server for SSR | Compiler-based components with little runtime | [svelte.dev](https://svelte.dev/docs/svelte/overview) · [kit.svelte.dev](https://kit.svelte.dev/docs) (SSR row below) |
| Go templates + htmx | Server per request | None | Same Go binary (chi handlers) | SEO/admin pages, minimal JS, direct service calls | [Server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}#go-templates--htmx-in-the-same-binary) · [htmx.org](https://htmx.org/docs/) |
| templ + htmx | Server per request | `templ generate` | Same Go binary | Type-safe Go components with htmx interactivity | [Server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}#templ--htmx-in-the-same-binary) · [templ.guide](https://templ.guide/) |
| Next.js (React SSR) | Server per request / static | Next build | Separate Node server | React SEO/product pages; needs a BFF/rewrite to the Go API | [Server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}#meta-frameworks-ssr-next-nuxt-sveltekit-astro) · [nextjs.org/docs](https://nextjs.org/docs) |
| Nuxt (Vue SSR) | Server per request / static | Nuxt build | Separate Node server | Vue SEO/product pages; needs a BFF/rewrite to the Go API | [Server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}#meta-frameworks-ssr-next-nuxt-sveltekit-astro) · [nuxt.com/docs](https://nuxt.com/docs/getting-started/introduction) |
| Astro | Static by default, optional SSR adapter | Astro build | Static host, or its own server with an adapter | Content-heavy sites with islands of interactivity | [astro.build](https://astro.build/) · [docs.astro.build](https://docs.astro.build/en/tutorial/0-introduction/) |

None of the React, Vue, Svelte or SSR rows ship source code in this repo. They
are documented integration paths against the boilerplate API and helpers.

## Choosing

```mermaid
flowchart TD
    A["What does the UI need?"] --> B{"Multiple developers<br/>and a rich component tree?"}
    B -->|"Yes"| C{"Team already uses<br/>React or Vue?"}
    C -->|"React"| D["React SPA in Vite"]
    C -->|"Vue"| E["Vue SPA in Vite"]
    C -->|"Neither / undecided"| F{"SEO or first-paint<br/>HTML matters?"}
    B -->|"No"| G{"Ships with the Go binary<br/>and no build step?"}
    G -->|"Yes"| H["Alpine.js example<br/>or Go templates + htmx"]
    G -->|"No"| F
    F -->|"Yes"| I["SSR: Go templates/templ,<br/>Next, Nuxt, SvelteKit or Astro"]
    F -->|"No"| J["Any SPA: Alpine, React, Vue<br/>or Svelte"]
```

## Removing the example

1. Delete or replace `internal/models/car.go`, `internal/services/car.go`,
   `internal/routes/car.go` and their tests.
2. Remove the `cars` migrations and seed rows you do not need (or write a new
   migration if a table already shipped).
3. Drop the `CarService` field from `internal/app.App`; keep the
   embedding and `InitServices` pattern for your own services.
4. In `cmd/api/main.go`, remove `routes.RegisterCarRoutes(a)` and the
   `lib.WithStaticServer(... "./web" ...)` call (or point it at your chosen
   build output); register your own routes, uploads and frontend mount.
5. Delete `web/` or replace it with your frontend source. Keep
   `lib/auth`, `lib/middlewares`, `lib/uploads` and the OpenAPI config — those
   are the boilerplate.
