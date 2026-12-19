---
title: Server-side rendering
weight: 5
---

Server-side rendering means HTML is produced on the server per request (or
pre-rendered at build time) instead of an SPA shell calling JSON APIs from
the browser. This boilerplate ships **no SSR implementation** — the Alpine
app in `web/` is a client-side
[example]({{< relref "/docs/components/frontend/web-spa.md" >}}). What follows
is the integration base for adding views, plus the meta-framework options.

> [!IMPORTANT]
> The snippets below use the worked-example car domain (`CarService`,
> `/cars`) so they stay concrete. Substitute your own services and paths —
> the `RegisterViewRoutes` shape is the reusable part.

## The base pattern: `RegisterViewRoutes`

View routes follow the same registration shape as the example API routes
(`RegisterCarRoutes(a)` in `internal/routes/car.go`), but they are plain chi
handlers, not Huma operations: they render HTML, so they do not appear in
OpenAPI. Put them in project code, for example `internal/routes/views.go`:

```go
package routes

import (
	"net/http"

	"go.lakubudavid.me/go-web-app/internal/app"
	"go.lakubudavid.me/go-web-app/lib/auth"
)

// RegisterViewRoutes mounts the server-rendered pages. It is the base
// pattern for html/template and templ alike: handlers call services
// directly and render HTML.
func RegisterViewRoutes(a *app.App) {
	a.Router.Get("/", listCarsView(a))
	a.Router.Get("/cars/{id}", carView(a))

	// Writes require a signed-in user; reads above stay public (or use
	// auth.Optional(a.Auth, a.Log) to personalize anonymous pages).
	a.Router.With(auth.RequireAuth(a.Auth, a.Log)).
		Post("/cars", createCarForm(a))
}
```

Wire it in `cmd/api/main.go` after the API routes and **before** the static
or dev-proxy catch-all, so exact view paths win over `/*`:

```go
auth.RegisterRoutes(a.API, auth.Deps{Service: a.Auth, Log: a.Log})
uploads.RegisterRoutes(a.API, uploads.Deps{Service: a.Uploads, Auth: a.Auth, Log: a.Log})
routes.RegisterCarRoutes(a)
routes.RegisterViewRoutes(a) // HTML pages: / and /cars/{id}

if err := lib.WithStaticServer(a.Router, lib.StaticServerOptions{
	Root:       "/static",
	TargetPath: "./web/static",
}); err != nil {
	return err
}
```

`RegisterViewRoutes` does not exist in this repository today; the two
variants below plug into the same signature. They are **alternatives — pick
one** `RegisterViewRoutes`, do not stack both. Handlers call services
directly (`a.CarService`) instead of HTTP-calling the API from the same
process.

```mermaid
sequenceDiagram
    participant B as Browser
    participant V as RegisterViewRoutes (chi)
    participant S as Service (e.g. CarService)
    participant T as html/template or templ component

    B->>V: GET / (Cookie: session=... if signed in)
    V->>S: ListCars(ctx, 50, 0)
    S-->>V: []models.Car
    V->>T: render page + data model
    T-->>V: HTML bytes
    V-->>B: 200 text/html; charset=utf-8
```

## Go templates + htmx in the same binary

Use the standard library [`html/template`](https://pkg.go.dev/html/template)
package — contextual autoescaping is built in — and optionally
[htmx](https://htmx.org/docs/) for fragments without a frontend build.
Templates can live on disk during development or be embedded with
`//go:embed` for a single binary; parse once at registration, render into a
buffer first so a template error becomes a clean `500` instead of a partial
page.

```go
package routes

import (
	"bytes"
	"embed"
	"html/template"
	"net/http"

	"go.lakubudavid.me/go-web-app/internal/app"
	"go.lakubudavid.me/go-web-app/internal/models"
	"go.lakubudavid.me/go-web-app/lib/auth"
)

//go:embed templates/*.html
var viewFS embed.FS

type carsViewData struct {
	Cars []models.Car
	User *auth.Principal // nil when anonymous
}

func RegisterViewRoutes(a *app.App) {
	tmpl, err := template.ParseFS(viewFS, "templates/*.html")
	if err != nil {
		panic(err) // fail at startup, not per request
	}

	render := func(w http.ResponseWriter, r *http.Request, name string, data any) {
		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, name, data); err != nil {
			a.Log.Error("views: render", "template", name, "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = buf.WriteTo(w)
	}

	a.Router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		cars, err := a.CarService.ListCars(r.Context(), 50, 0)
		if err != nil {
			a.Log.Error("views: list cars", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		data := carsViewData{Cars: cars}
		if p, ok := auth.PrincipalFromContext(r.Context()); ok {
			data.User = &p
		}
		render(w, r, "cars.html", data)
	})
}
```

A minimal template (`internal/routes/templates/cars.html`) with an htmx
fragment endpoint is enough to start:

```html
<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Cars</title>
  <script src="https://unpkg.com/htmx.org@2"></script>
</head>
<body>
  <h1>Cars for sale</h1>
  {{if .User}}<p>Signed in as {{.User.UserID}}</p>{{end}}
  <div id="cars" hx-get="/" hx-trigger="click" hx-target="#cars" hx-swap="innerHTML">
    {{range .Cars}}
      <article>
        <h2>{{.Make}} {{.Model}} ({{.Year}})</h2>
        <p>${{.Price}} · {{.Mileage}} mi</p>
      </article>
    {{else}}
      <p>No listings yet.</p>
    {{end}}
  </div>
</body>
</html>
```

Form posts follow Post/Redirect/Get: parse the form, call the service,
redirect (`303`) on success, re-render with errors (`422`) on invalid input.
The global `auth.CSRF` middleware already covers cookie-session mutations
in this chain — but it checks the `X-CSRF-Token` **header**, so plain HTML
forms must send it (for example via htmx `hx-headers`, reading the `csrf`
cookie in a small script) or handle the token in the view handler. Bearer
requests bypass the check. See [auth model]({{< relref "/docs/concepts/auth-model.md" >}}#csrf).

## templ + htmx in the same binary

[templ](https://github.com/a-h/templ) compiles `.templ` components to typed
Go, giving compile-time checking of templates and data. The
`RegisterViewRoutes` base is unchanged; only the render call differs.
Generate code with the templ CLI ([templ.guide](https://templ.guide/)):

```sh
go install github.com/a-h/templ/cmd/templ@latest
templ generate
```

```go
// internal/views/cars.templ (package views, generated to cars_templ.go)
package views

import "go.lakubudavid.me/go-web-app/internal/models"

templ Layout(title string) {
	<!DOCTYPE html>
	<html lang="en">
		<head>
			<meta charset="utf-8"/>
			<title>{ title }</title>
			<script src="https://unpkg.com/htmx.org@2"></script>
		</head>
		<body>
			{ children... }
		</body>
	</html>
}

templ CarsPage(cars []models.Car) {
	@Layout("Cars") {
		<main>
			<h1>Cars for sale</h1>
			for _, car := range cars {
				<article>
					<h2>{ car.Make } { car.Model } ({ car.Year })</h2>
					<p>${ car.Price } · { car.Mileage } mi</p>
				</article>
			}
		</main>
	}
}
```

```go
func RegisterViewRoutes(a *app.App) {
	a.Router.Get("/", func(w http.ResponseWriter, r *http.Request) {
		cars, err := a.CarService.ListCars(r.Context(), 50, 0)
		if err != nil {
			a.Log.Error("views: list cars", "error", err)
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		renderComponent(w, r, views.CarsPage(cars))
	})
}

func renderComponent(w http.ResponseWriter, r *http.Request, c templ.Component) {
	var buf bytes.Buffer
	if err := c.Render(r.Context(), &buf); err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = buf.WriteTo(w)
}
```

Choose `html/template` for zero extra tooling, or templ when component
composition and compile-time safety are worth a generate step.

## Meta-frameworks (SSR): Next, Nuxt, SvelteKit, Astro

JavaScript meta-frameworks render on their own Node runtime and call the Go
API over HTTP. They are separate applications, not part of the Go binary:

| Framework | Stack | Docs | Integration notes |
|---|---|---|---|
| [Next.js](https://nextjs.org/docs) | React on the server | [nextjs.org](https://nextjs.org/docs) | Server components fetch from a server-only API base URL; rewrite `/api/*` (and `/auth/*`, `/uploads/*`) to Go, or call Go directly |
| [Nuxt](https://nuxt.com/docs/getting-started/introduction) | Vue on the server | [nuxt.com](https://nuxt.com/docs/getting-started/introduction) | `useFetch` with forwarded headers; Nitro route rules proxy API prefixes to Go |
| [SvelteKit](https://kit.svelte.dev/docs) | Svelte, optional SSR | [kit.svelte.dev](https://kit.svelte.dev/docs) | `load` functions fetch server-side; hooks forward cookies |
| [Astro](https://astro.build/) | Static-first, islands, optional SSR adapter | [docs.astro.build](https://docs.astro.build/en/tutorial/0-introduction/) | Static pages need no runtime; SSR builds need an adapter and the same API forwarding |

Rules that apply to all of them:

- **Forward credentials explicitly.** Server-side fetches do not carry the
  browser's cookie automatically: copy `Cookie` (and any `Authorization`
  header) from the incoming request, or use a backend-for-frontend (BFF)
  route that talks to Go with the caller's credentials. Never expose
  `AUTH_SECRET` to a frontend runtime — signing happens in Go.
- **Keep one origin if you can.** A rewrite/proxy (`/api`, `/auth`,
  `/uploads` → Go) preserves same-origin cookies and avoids adding CORS.
- **Handle problem+json once**, in the server fetch layer and again in the
  browser client after hydration.
- Public pages can be pre-rendered/static; only authenticated or fresh-data
  pages need per-request rendering.

## SSR vs SPA

| | SSR in the Go binary (`html/template` / templ) | Meta-framework SSR | SPA (Alpine/React/Vue) |
|---|---|---|---|
| HTML source | Go handlers call services directly | Node server calls the API over HTTP | Browser calls the API |
| Build step | None, or `templ generate` | Node build | None (Alpine) or Vite build |
| Deploy | One Go binary | Go API + Node app (or one domain via proxy) | Go binary serves `dist/`, or static host |
| Best for | Admin/internal pages, SEO with minimal JS | SEO/product pages in React/Vue/Svelte/Astro ecosystems | App-like UIs and existing JS teams |
| Auth | Global `auth.CSRF` (header check) + chi guards | Forward cookie/bearer server-side (BFF) | Same-origin cookie + `X-CSRF-Token`, or bearer token |

## What to expect

- `GET /` returns `text/html` rendered by Go; no JavaScript is required to
  see listings.
- With htmx, fragment swaps update only `#cars`; disabling JS still shows the
  full page.
- A template parse/render error logs server-side and returns a generic
  `500` — never a stack trace or partial HTML.
- Nothing in this page ships in the repo: `RegisterViewRoutes`, templates and
  meta-framework apps are project code you add on top of the boilerplate
  helpers (`auth` guards, services, `lib.WithStaticServer` for assets).
