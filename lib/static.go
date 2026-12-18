package lib

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
)

// StaticServerOptions configures serving built frontend assets. IsSPA falls
// back to index.html for extensionless paths that are not files, which is what
// client-side routers need.
type StaticServerOptions struct {
	Root       string // default "/"
	TargetPath string // e.g. "./web/dist"
	IsSPA      bool
}

// WithStaticServer serves TargetPath from router. Unknown asset paths (with a
// file extension) still 404 so a missing script does not silently return HTML.
func WithStaticServer(router chi.Router, opts StaticServerOptions) error {
	if router == nil {
		return errors.New("lib: router is required")
	}
	if opts.TargetPath == "" {
		return errors.New("lib: static target path is required")
	}
	info, err := os.Stat(opts.TargetPath)
	if err != nil {
		return fmt.Errorf("lib: static target %q: %w", opts.TargetPath, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("lib: static target %q is not a directory", opts.TargetPath)
	}
	root, err := mountRoot(opts.Root)
	if err != nil {
		return err
	}

	files := http.Dir(opts.TargetPath)
	// ServeContent avoids http.FileServer's redirect for paths ending in
	// /index.html, which would otherwise loop with the SPA fallback.
	serve := func(w http.ResponseWriter, r *http.Request, name string) {
		f, err := files.Open(name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer func() { _ = f.Close() }()
		stat, err := f.Stat()
		if err != nil || stat.IsDir() {
			http.NotFound(w, r)
			return
		}
		seeker, ok := f.(io.ReadSeeker)
		if !ok {
			http.Error(w, "static file is not seekable", http.StatusInternalServerError)
			return
		}
		http.ServeContent(w, r, path.Base(name), stat.ModTime(), seeker)
	}
	isFile := func(name string) bool {
		f, err := files.Open(name)
		if err != nil {
			return false
		}
		stat, statErr := f.Stat()
		_ = f.Close()
		return statErr == nil && !stat.IsDir()
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeProblem(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		rel := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		switch {
		case rel == "":
			if isFile("index.html") {
				serve(w, r, "index.html")
				return
			}
		case isFile(rel):
			serve(w, r, rel)
			return
		case isFile(path.Join(rel, "index.html")):
			serve(w, r, path.Join(rel, "index.html"))
			return
		case opts.IsSPA && path.Ext(rel) == "" && isFile("index.html"):
			serve(w, r, "index.html")
			return
		}
		http.NotFound(w, r)
	})

	if root == "/" {
		router.Handle("/*", handler)
		return nil
	}
	inner := strings.TrimRight(root, "/")
	stripped := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r2 := r.Clone(r.Context())
		r2.URL.Path = strings.TrimPrefix(r.URL.Path, inner)
		handler.ServeHTTP(w, r2)
	})
	router.Handle(root, stripped)
	router.Handle(inner+"/*", stripped)
	return nil
}
