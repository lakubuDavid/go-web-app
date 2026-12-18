# Documentation

This directory is a Hugo site using the [Hextra](https://github.com/imfing/hextra)
theme. The published docs are the markdown pages under
[`content/docs/`](content/docs/).

## Preview locally

Requires the Hugo extended build (>= 0.146) and Go (for Hugo Modules, which
fetch the theme pinned in `go.mod`).

```sh
cd docs
hugo server -D
```

Then open http://localhost:1313/.

## Build

```sh
cd docs
hugo --gc --minify
```

Output goes to `docs/public/` (gitignored). The GitHub Actions workflow at
`.github/workflows/docs.yaml` builds and deploys this site to GitHub Pages on
pushes touching `docs/`.

## Layout

| Path | Purpose |
|---|---|
| `hugo.yaml` | Site configuration and menus (full-width layout) |
| `assets/css/custom.css` | Extra styles appended to the Hextra bundle (content fills available width) |
| `content/_index.md` | Landing page |
| `content/docs/tutorial/` | Step-by-step tutorial for the worked example car marketplace (`_index.md` + `01`–`08`); examples are not boilerplate features |
| `content/docs/_index.md` | Documentation index |
| `content/docs/overview.md` | Feature matrix and overview |
| `content/docs/components/` | Core, lib, frontend examples (Alpine shipped; React/Vue/SSR documented) and tooling |
| `content/docs/routes/` | HTTP endpoint reference |
| `content/docs/concepts/` | Cross-cutting concepts and configuration |
| `content/docs/how-to/` | Task guides |

Page order in the sidebar comes from front matter `weight` (lower first).
Internal links use Hugo's `relref` shortcode, so broken links fail the build.
