---
title: Frontend
weight: 3
---

The boilerplate is API-first: the Go server exposes versioned JSON operations
and OpenAPI, and every UI is a replaceable client of that contract. This
section separates the boilerplate helpers from the shipped example and
documents the main frontend integration paths.

| Page | What it is | Status |
|---|---|---|
| [Examples]({{< relref "/docs/components/frontend/examples.md" >}}) | Boilerplate vs worked example, decision flow, removing the demo | Start here |
| [Example: Alpine.js SPA]({{< relref "/docs/components/frontend/web-spa.md" >}}) | The shipped `web/` car marketplace, no build step | Example only |
| [Example: React SPA]({{< relref "/docs/components/frontend/react.md" >}}) | React + Vite against the same API, via dev proxy or built `dist/` | Not included |
| [Example: Vue SPA]({{< relref "/docs/components/frontend/vue.md" >}}) | Vue 3 + Vite against the same API, via dev proxy or built `dist/` | Not included |
| [Server-side rendering]({{< relref "/docs/components/frontend/ssr.md" >}}) | Go `html/template` and `templ` view routes (`RegisterViewRoutes`), plus Next/Nuxt/SvelteKit/Astro | Not included |

Boilerplate integration points used by all options:

- `lib.WithStaticServer` serves an Alpine source tree or a framework `dist/`
  build with SPA fallback.
- `lib.WithProxy` forwards unmatched paths to a Vite dev server in
  development and can echo cross-origin credentials.
- OpenAPI at `/openapi.json` can generate types/clients for any frontend.
- Auth is same-origin session cookie and/or bearer JWT; see
  [auth model]({{< relref "/docs/concepts/auth-model.md" >}}).
