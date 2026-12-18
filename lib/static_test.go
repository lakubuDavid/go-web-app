package lib

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func writeDist(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>index</html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "assets"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "assets", "app.js"), []byte("console.log(1)"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestWithStaticServer(t *testing.T) {
	dist := writeDist(t)
	router := chi.NewRouter()
	if err := WithStaticServer(router, StaticServerOptions{TargetPath: dist}); err != nil {
		t.Fatal(err)
	}

	get := func(method, path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		return rec
	}

	if rec := get(http.MethodGet, "/"); rec.Code != http.StatusOK || rec.Body.String() != "<html>index</html>" {
		t.Errorf("root: %d %q", rec.Code, rec.Body)
	}
	if rec := get(http.MethodGet, "/assets/app.js"); rec.Code != http.StatusOK || rec.Body.String() != "console.log(1)" {
		t.Errorf("asset: %d %q", rec.Code, rec.Body)
	}
	if ct := get(http.MethodGet, "/assets/app.js").Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Errorf("asset content type = %q", ct)
	}
	if rec := get(http.MethodGet, "/missing"); rec.Code != http.StatusNotFound {
		t.Errorf("missing non-SPA: status = %d, want 404", rec.Code)
	}
	if rec := get(http.MethodPost, "/"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: status = %d, want 405", rec.Code)
	}
	if rec := get(http.MethodHead, "/assets/app.js"); rec.Code != http.StatusOK {
		t.Errorf("HEAD asset: status = %d", rec.Code)
	}
}

func TestWithStaticServerSPA(t *testing.T) {
	dist := writeDist(t)
	router := chi.NewRouter()
	if err := WithStaticServer(router, StaticServerOptions{TargetPath: dist, IsSPA: true}); err != nil {
		t.Fatal(err)
	}

	get := func(path string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec
	}

	if rec := get("/dashboard/settings"); rec.Code != http.StatusOK || rec.Body.String() != "<html>index</html>" {
		t.Errorf("SPA route: %d %q", rec.Code, rec.Body)
	}
	if rec := get("/assets/app.js"); rec.Body.String() != "console.log(1)" {
		t.Errorf("existing asset not served: %q", rec.Body)
	}
	if rec := get("/assets/missing.js"); rec.Code != http.StatusNotFound {
		t.Errorf("missing asset in SPA: status = %d, want 404 (not index.html)", rec.Code)
	}
}

func TestWithStaticServerNeverListsDirectories(t *testing.T) {
	dist := writeDist(t)
	if err := os.WriteFile(filepath.Join(dist, "assets", "secret.txt"), []byte("hidden"), 0o600); err != nil {
		t.Fatal(err)
	}
	noIndex := filepath.Join(dist, "private")
	if err := os.MkdirAll(noIndex, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(noIndex, "notes.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, spa := range []bool{false, true} {
		router := chi.NewRouter()
		if err := WithStaticServer(router, StaticServerOptions{TargetPath: dist, IsSPA: spa}); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/assets/", "/private/", "/private"} {
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			body := rec.Body.String()
			if strings.Contains(body, "app.js") || strings.Contains(body, "secret.txt") || strings.Contains(body, "notes.txt") {
				t.Errorf("spa=%v %s: directory listing leaked: %q", spa, path, body)
			}
			if !spa && rec.Code != http.StatusNotFound {
				t.Errorf("spa=%v %s: status = %d, want 404", spa, path, rec.Code)
			}
		}
	}
}

func TestWithStaticServerMountedRoot(t *testing.T) {
	dist := writeDist(t)
	router := chi.NewRouter()
	if err := WithStaticServer(router, StaticServerOptions{Root: "/app", TargetPath: dist, IsSPA: true}); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct{ path, want string }{
		{"/app", "<html>index</html>"},
		{"/app/", "<html>index</html>"},
		{"/app/dashboard", "<html>index</html>"},
		{"/app/assets/app.js", "console.log(1)"},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK || rec.Body.String() != tc.want {
			t.Errorf("%s: status=%d body=%q, want %q", tc.path, rec.Code, rec.Body.String(), tc.want)
		}
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/other", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("/other: status = %d, want 404", rec.Code)
	}
}

func TestWithStaticServerErrors(t *testing.T) {
	router := chi.NewRouter()
	if err := WithStaticServer(router, StaticServerOptions{}); err == nil {
		t.Error("empty target accepted")
	}
	if err := WithStaticServer(router, StaticServerOptions{TargetPath: filepath.Join(t.TempDir(), "nope")}); err == nil {
		t.Error("missing target accepted")
	}
	file := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WithStaticServer(router, StaticServerOptions{TargetPath: file}); err == nil {
		t.Error("file target accepted")
	}
	if err := WithStaticServer(router, StaticServerOptions{TargetPath: t.TempDir(), Root: "app"}); err == nil {
		t.Error("relative root accepted")
	}
	if err := WithStaticServer(nil, StaticServerOptions{TargetPath: t.TempDir()}); err == nil {
		t.Error("nil router accepted")
	}
}
