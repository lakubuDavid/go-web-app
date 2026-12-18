package lib

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestWithProxyForwardsRequests(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Upstream", r.Method)
		w.Header().Set("X-Path", r.URL.Path)
		w.Header().Set("X-Query", r.URL.RawQuery)
		w.Header().Set("X-Auth", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte("from upstream"))
	}))
	defer upstream.Close()

	router := chi.NewRouter()
	if err := WithProxy(router, ProxyOptions{TargetURL: upstream.URL}); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/items?limit=5", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec.Body.String() != "from upstream" {
		t.Errorf("body = %q", rec.Body.String())
	}
	if rec.Header().Get("X-Upstream") != http.MethodGet {
		t.Errorf("method = %q", rec.Header().Get("X-Upstream"))
	}
	if rec.Header().Get("X-Path") != "/api/items" || rec.Header().Get("X-Query") != "limit=5" {
		t.Errorf("path=%q query=%q", rec.Header().Get("X-Path"), rec.Header().Get("X-Query"))
	}
	if rec.Header().Get("X-Auth") != "Bearer tok" {
		t.Errorf("authorization header not forwarded: %q", rec.Header().Get("X-Auth"))
	}
}

func TestWithProxyMountRoot(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("proxied:" + r.URL.Path))
	}))
	defer upstream.Close()

	router := chi.NewRouter()
	router.Get("/health", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok")) })
	if err := WithProxy(router, ProxyOptions{Root: "/api", TargetURL: upstream.URL}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ path, want string }{
		{"/api", "proxied:/api"},
		{"/api/users", "proxied:/api/users"},
		{"/health", "ok"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK || rec.Body.String() != tc.want {
			t.Errorf("%s: status=%d body=%q, want %q", tc.path, rec.Code, rec.Body.String(), tc.want)
		}
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/elsewhere", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("/elsewhere: status = %d, want 404", rec.Code)
	}
}

func TestWithProxyWithCredentials(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer upstream.Close()

	router := chi.NewRouter()
	if err := WithProxy(router, ProxyOptions{TargetURL: upstream.URL, WithCredentials: true}); err != nil {
		t.Fatal(err)
	}

	// Preflight answers locally without hitting the target.
	req := httptest.NewRequest(http.MethodOptions, "/api/x", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("preflight: status = %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" ||
		rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("preflight headers = %v", rec.Header())
	}

	// Regular request carries the CORS credentials headers.
	req = httptest.NewRequest(http.MethodGet, "/api/x", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: status = %d", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "http://localhost:5173" ||
		rec.Header().Get("Access-Control-Allow-Credentials") != "true" {
		t.Errorf("cors headers = %v", rec.Header())
	}
}

func TestWithProxyErrors(t *testing.T) {
	router := chi.NewRouter()
	if err := WithProxy(router, ProxyOptions{}); err == nil {
		t.Error("empty target accepted")
	}
	if err := WithProxy(router, ProxyOptions{TargetURL: "://bad"}); err == nil {
		t.Error("invalid target accepted")
	}
	if err := WithProxy(router, ProxyOptions{TargetURL: "http://example.com", Root: "api"}); err == nil {
		t.Error("relative root accepted")
	}
	if err := WithProxy(nil, ProxyOptions{TargetURL: "http://example.com"}); err == nil {
		t.Error("nil router accepted")
	}
}

func TestWithProxyBadGateway(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	url := dead.URL
	dead.Close()

	router := chi.NewRouter()
	if err := WithProxy(router, ProxyOptions{TargetURL: url}); err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type = %q", ct)
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(body), "bad gateway") {
		t.Errorf("body = %s", body)
	}
}
