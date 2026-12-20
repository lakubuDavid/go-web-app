---
title: Documentation
weight: 1
---

Documentation site for the boilerplate, built with Hugo and the Hextra theme
from the markdown in `docs/content/docs/` and deployed to GitHub Pages. Pages
stay plain markdown (no theme-specific shortcodes for content), so the tree
can be moved to another generator later without rewriting content.

## Map

| Section | Contents |
|---|---|
| [Install]({{< relref "/docs/install/_index.md" >}}) | Get the template: npx scaffolder, git clone, degit/tiged, or giget — then run it |
| [Tutorial]({{< relref "/docs/tutorial/_index.md" >}}) | Step-by-step build of the worked example: run it, model data, services, REST API, auth, uploads, SPA, tests |
| [Overview]({{< relref "/docs/overview.md" >}}) | What the boilerplate is, architecture at a glance, the feature matrix and what is not included |
| [Components]({{< relref "/docs/components/_index.md" >}}) | Code components grouped by tier: core (app, models, services, routes), lib (auth, middlewares, OpenAPI, static server, dev proxy, uploads), frontend, tooling |
| [Builtin routes]({{< relref "/docs/routes/_index.md" >}}) | Builtin HTTP reference: auth routes, upload routes, system routes (OpenAPI, example static SPA) |
| [Concepts]({{< relref "/docs/concepts/_index.md" >}}) | Configuration precedence, environment reference, architecture boundaries, composition order, migrations, auth model, request lifecycle |
| [How-to]({{< relref "/docs/how-to/_index.md" >}}) | Task guides: run locally, add a resource, switch database, configure auth, plug an email sender, deploy |

## Status legend

Used in the [feature matrix]({{< relref "/docs/overview.md#feature-matrix" >}}) and per-component
pages:

- **Required** — always active in the template app; no environment variable or
  config field disables it.
- **Opt-out** — active by default, can be disabled through environment or Go
  config.
- **Opt-in** — inactive by default, enabled through environment or Go config
  (or by calling the library helper).
- **Not included** — no built-in implementation; an interface or extension
  point may exist.
- **Example only** — shipped demo/reference code (the car marketplace and its
  Alpine.js SPA). Useful to run and copy from, but safe to delete or replace;
  not a boilerplate feature.

"Env-backed" means an environment variable is read for it. "Config-backed"
means the value lives on a Go config struct (`lib.Config` or a package config)
or is set in code through a `With*` option. Most features are both; a few
(router, request ID, recovery) are code-only.

## Conventions

- Sections map to directories: `content/docs/<group>/<page>.md`.
- Group `_index.md` pages are indexes; they should stay short and carry a
  `weight` to order the sidebar.
- Keep facts in one place: environment variables live in
  [concepts/configuration]({{< relref "/docs/concepts/configuration.md" >}}); component pages link
  to it instead of copying the tables.
- Docs do not claim behavior the code does not have. If a feature is library
  only and not wired in `cmd/api`, say so explicitly.
- Internal links use Hugo's `relref` shortcode; the build fails on a broken
  target. Use `hugo --gc --minify` or `hugo server -D` from `docs/` to verify.

## Keeping docs in sync

- Builtin routes changed → update [builtin routes]({{< relref "/docs/routes/_index.md" >}}).
- Config field or env var changed → update
  [concepts/configuration]({{< relref "/docs/concepts/configuration.md" >}}) and the feature matrix.
- New `lib` package or helper → add a page under `components/lib/` and link it
  from `content/docs/components/_index.md`.
- Project scaffolder / configure tool flags or `--bare` behavior changed → update
  [create a project]({{< relref "/docs/components/tooling/create-project.md" >}})
  and the feature matrix in [overview]({{< relref "/docs/overview.md" >}}).
