package lib

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
)

// ProxyOptions configures the development reverse proxy. Root is the local
// prefix, TargetURL the dev server (Vite, etc.).
type ProxyOptions struct {
	Root            string // default "/"
	TargetURL       string // e.g. "http://localhost:5173"
	WithCredentials bool   // allow cross-origin cookies from the target
	Log             *slog.Logger
}

// WithProxy mounts a reverse proxy on router. The target receives the original
// path and query, so a frontend server can handle its own routing. WebSocket
// upgrades pass through because httputil.ReverseProxy handles them.
func WithProxy(router chi.Router, opts ProxyOptions) error {
	if router == nil {
		return errors.New("lib: router is required")
	}
	if opts.TargetURL == "" {
		return errors.New("lib: proxy target URL is required")
	}
	target, err := url.Parse(opts.TargetURL)
	if err != nil || target.Scheme == "" || target.Host == "" {
		return fmt.Errorf("lib: invalid proxy target URL %q", opts.TargetURL)
	}
	root, err := mountRoot(opts.Root)
	if err != nil {
		return err
	}
	log := opts.Log
	if log == nil {
		log = slog.Default()
	}

	proxy := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Error("lib: proxy request failed", "target", target.String(), "path", r.URL.Path, "error", err)
			writeProblem(w, http.StatusBadGateway, "bad gateway")
		},
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if opts.WithCredentials {
			if origin := r.Header.Get("Origin"); origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Add("Vary", "Origin")
				w.Header().Set("Access-Control-Allow-Credentials", "true")
				if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
					w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
					if h := r.Header.Get("Access-Control-Request-Headers"); h != "" {
						w.Header().Set("Access-Control-Allow-Headers", h)
					}
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
		}
		proxy.ServeHTTP(w, r)
	})

	mount(router, root, handler)
	return nil
}

func mount(router chi.Router, root string, handler http.Handler) {
	if root == "/" {
		router.Handle("/*", handler)
		return
	}
	router.Handle(root, handler)
	router.Handle(strings.TrimRight(root, "/")+"/*", handler)
}

func mountRoot(root string) (string, error) {
	if root == "" {
		return "/", nil
	}
	if !strings.HasPrefix(root, "/") {
		return "", fmt.Errorf("lib: mount root %q must start with /", root)
	}
	clean := strings.TrimRight(root, "/")
	if clean == "" {
		return "/", nil
	}
	return clean, nil
}

func writeProblem(w http.ResponseWriter, status int, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"title":%q,"status":%d}`, title, status)
}
