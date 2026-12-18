package lib

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

func TestOpenAPIConfigEnvAndOptions(t *testing.T) {
	t.Setenv("AUTH_SECRET", strings.Repeat("s", 32))
	t.Setenv("OPENAPI_ENABLED", "")
	t.Setenv("OPENAPI_PROTECTED", "")

	oaCfg, err := OpenAPIConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !oaCfg.Enabled || oaCfg.Protected {
		t.Fatalf("defaults = %+v, want enabled and public", oaCfg)
	}

	t.Setenv("OPENAPI_ENABLED", "false")
	t.Setenv("OPENAPI_PROTECTED", "true")
	appCfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if appCfg.OpenAPI.Enabled || !appCfg.OpenAPI.Protected {
		t.Errorf("env config = %+v, want disabled and protected", appCfg.OpenAPI)
	}

	appCfg, err = ConfigFromEnv(WithOpenAPI(func(c *OpenAPIConfig) { c.Enabled = true }))
	if err != nil {
		t.Fatal(err)
	}
	if !appCfg.OpenAPI.Enabled || !appCfg.OpenAPI.Protected {
		t.Errorf("option config = %+v, want enabled and protected", appCfg.OpenAPI)
	}

	t.Setenv("OPENAPI_ENABLED", "not-a-bool")
	if _, err := OpenAPIConfigFromEnv(); err == nil {
		t.Error("invalid OPENAPI_ENABLED accepted")
	}
	t.Setenv("OPENAPI_ENABLED", "true")
	t.Setenv("OPENAPI_PROTECTED", "nope")
	if _, err := OpenAPIConfigFromEnv(); err == nil {
		t.Error("invalid OPENAPI_PROTECTED accepted")
	}
}

func TestAppOpenAPIDisabledAndScalar(t *testing.T) {
	t.Run("disabled", func(t *testing.T) {
		app := NewApp(Config{Name: "test", Version: "0.0.0", OpenAPI: OpenAPIConfig{Enabled: false}})
		app.Router.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		for _, path := range []string{"/docs", "/openapi.json", "/openapi.yaml", "/schemas/Error.json"} {
			rec := httptest.NewRecorder()
			app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusNotFound {
				t.Errorf("%s: status = %d, want 404", path, rec.Code)
			}
		}
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("/ping: status = %d, want 200", rec.Code)
		}
	})

	t.Run("scalar public", func(t *testing.T) {
		app := NewApp(Config{Name: "test", Version: "0.0.0", OpenAPI: DefaultOpenAPIConfig()})
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/docs", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("/docs: status = %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "@scalar/api-reference") || !strings.Contains(body, `data-url="/openapi.json"`) {
			t.Errorf("/docs is not Scalar UI: %s", body)
		}
		if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "script-src https://unpkg.com/@scalar/api-reference") {
			t.Errorf("docs CSP = %q", got)
		}

		rec = httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("/openapi.json: status = %d, want 200", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/openapi+json" {
			t.Errorf("spec content type = %q", ct)
		}
		if !strings.Contains(rec.Body.String(), `"openapi"`) {
			t.Errorf("spec body = %q", rec.Body.String())
		}
	})
}

func TestAppOpenAPIProtected(t *testing.T) {
	newProtectedApp := func(t *testing.T) *App {
		t.Helper()
		cfg := Config{
			Name:    "test",
			Version: "0.0.0",
			OpenAPI: OpenAPIConfig{Enabled: true, Protected: true},
		}
		app := NewApp(cfg)
		app.SetLogger(discardLog())
		app.Router.Get("/ping", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
		return app
	}

	t.Run("auth not initialized fails closed", func(t *testing.T) {
		app := newProtectedApp(t)
		for _, path := range []string{"/docs", "/openapi.json", "/schemas/Error.json"} {
			rec := httptest.NewRecorder()
			app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusServiceUnavailable {
				t.Errorf("%s: status = %d, want 503", path, rec.Code)
			}
		}
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("/ping: status = %d, want 200", rec.Code)
		}
	})

	t.Run("requires signed-in user", func(t *testing.T) {
		app := newProtectedApp(t)
		svc, db := newTestAuthService(t)
		t.Cleanup(func() { _ = db.Close() })
		app.Auth = svc
		auth.RegisterRoutes(app.API, auth.Deps{Service: svc, Log: app.Log})

		for _, path := range []string{"/docs", "/openapi.json", "/schemas/Error.json"} {
			rec := httptest.NewRecorder()
			app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusUnauthorized {
				t.Errorf("%s anonymous: status = %d, want 401", path, rec.Code)
			}
		}

		signUp := httptest.NewRequest(http.MethodPost, "/auth/sign-up",
			strings.NewReader(`{"email":"docs@example.com","name":"Docs","password":"correct horse battery staple"}`))
		signUp.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		app.Router.ServeHTTP(rec, signUp)
		if rec.Code != http.StatusCreated {
			t.Fatalf("sign-up: status = %d, body = %s", rec.Code, rec.Body)
		}
		cookies := rec.Result().Cookies()
		if len(cookies) == 0 {
			t.Fatal("sign-up returned no session cookie")
		}

		req := httptest.NewRequest(http.MethodGet, "/docs", nil)
		for _, c := range cookies {
			req.AddCookie(c)
		}
		rec = httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("/docs with cookie: status = %d, body = %s", rec.Code, rec.Body)
		}
		if !strings.Contains(rec.Body.String(), "@scalar/api-reference") {
			t.Error("/docs with cookie did not render Scalar")
		}

		req = httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
		req.AddCookie(cookies[0])
		rec = httptest.NewRecorder()
		app.Router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("/openapi.json with cookie: status = %d", rec.Code)
		}

		// Non-docs routes stay public.
		rec = httptest.NewRecorder()
		app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
		if rec.Code != http.StatusOK {
			t.Errorf("/ping: status = %d, want 200", rec.Code)
		}
	})
}

func newTestAuthService(t *testing.T) (*auth.Service, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "auth.db"))
	if err != nil {
		t.Fatal(err)
	}
	schema, err := auth.Migrations.ReadFile("migrations/00001_auth.sql")
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(schema), "-- +goose Down")
	up = strings.TrimPrefix(up, "-- +goose Up")
	for _, stmt := range strings.Split(up, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("migrate auth: %v\n%s", err, stmt)
		}
	}
	cfg := auth.DefaultConfig()
	cfg.Secret = strings.Repeat("s", 32)
	cfg.Argon2 = auth.Argon2Config{Memory: 8 * 1024, Time: 1, Threads: 1, KeyLen: 32}
	svc, err := auth.New(db, cfg, discardLog())
	if err != nil {
		_ = db.Close()
		t.Fatal(err)
	}
	return svc, db
}
