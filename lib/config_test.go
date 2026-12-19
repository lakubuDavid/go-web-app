package lib

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"go.lakubudavid.me/go-web-app/lib/auth"
	"go.lakubudavid.me/go-web-app/lib/jobs"
	"go.lakubudavid.me/go-web-app/lib/logging"
	"go.lakubudavid.me/go-web-app/lib/middlewares"
	"go.lakubudavid.me/go-web-app/lib/models"
	"go.lakubudavid.me/go-web-app/lib/uploads"
)

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestConfigFromEnvDefaultsAndOptions(t *testing.T) {
	secret := strings.Repeat("s", 32)
	t.Setenv("AUTH_SECRET", secret)
	t.Setenv("RATELIMIT_LIMIT", "10")
	t.Setenv("CACHE_ENABLED", "true")
	t.Setenv("UPLOADS_ENABLED", "true")
	t.Setenv("JOBS_ENABLED", "true")
	t.Setenv("LOG_OUTPUT", "stdout")

	cfg, err := ConfigFromEnv(
		WithName("demo"),
		WithRateLimit(func(c *middlewares.RateLimitConfig) { c.Limit = 50 }),
		WithCache(func(c *middlewares.CacheConfig) { c.KeyBy = "path+user" }),
		WithAuth(func(c *auth.Config) { c.Audience = "api" }),
		WithUploads(func(c *uploads.Config) { c.Dir = "./custom-uploads" }),
		WithJobs(func(c *jobs.Config) { c.Queue = "demo-jobs" }),
		WithLogs(func(c *logging.Config) { c.File = "demo.log" }),
	)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Name != "demo" {
		t.Errorf("name = %q", cfg.Name)
	}
	// Options beat environment, environment beats defaults.
	if cfg.RateLimit.Limit != 50 {
		t.Errorf("rate limit = %d, env was 10", cfg.RateLimit.Limit)
	}
	if cfg.Cache.KeyBy != "path+user" {
		t.Errorf("cache key = %q", cfg.Cache.KeyBy)
	}
	if cfg.Auth.Audience != "api" || cfg.Auth.AccessTTL != auth.DefaultConfig().AccessTTL {
		t.Errorf("auth config = %+v", cfg.Auth)
	}
	if !cfg.Logging.Enabled || !cfg.Audit.Enabled || cfg.Cache.TTL == 0 {
		t.Errorf("middleware defaults missing: %+v", cfg)
	}
	if !cfg.Uploads.Enabled || cfg.Uploads.Dir != "./custom-uploads" {
		t.Errorf("uploads config = %+v", cfg.Uploads)
	}
	if !cfg.Jobs.Enabled || cfg.Jobs.Queue != "demo-jobs" || cfg.Logs.Output != "stdout" || cfg.Logs.File != "demo.log" {
		t.Errorf("jobs/logs config = %+v / %+v", cfg.Jobs, cfg.Logs)
	}
}

func TestConfigFromEnvCodeOptionSuppliesSecret(t *testing.T) {
	t.Setenv("AUTH_SECRET", "")
	_, err := ConfigFromEnv()
	if err == nil {
		t.Fatal("missing secret accepted without options")
	}
	_, err = ConfigFromEnv(WithAuth(func(c *auth.Config) { c.Secret = strings.Repeat("k", 32) }))
	if err != nil {
		t.Fatalf("option secret rejected: %v", err)
	}
}

func TestAppSetupMiddlewares(t *testing.T) {
	cfg := Config{
		Name:      "test",
		Version:   "0.0.0",
		RateLimit: middlewares.DefaultRateLimitConfig(),
		Cache:     middlewares.DefaultCacheConfig(),
		Logging:   middlewares.DefaultLoggingConfig(),
		Audit:     middlewares.DefaultAuditConfig(),
	}
	auditCfg := cfg.Audit
	auditCfg.Sink = ""
	cfg.Audit = auditCfg

	app := NewApp(cfg)
	app.SetLogger(discardLog())
	if err := app.SetupMiddlewares(cfg); err != nil {
		t.Fatal(err)
	}

	app.Router.Post("/items", func(w http.ResponseWriter, r *http.Request) {
		p := auth.WithPrincipal(r.Context(), auth.Principal{UserID: "u1", Role: "user"})
		*r = *r.WithContext(p)
		w.WriteHeader(http.StatusCreated)
	})

	rec := httptest.NewRecorder()
	app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/items", nil))
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("X-Request-ID missing")
	}
	if app.Auditor == nil {
		t.Error("auditor not attached to app")
	}
	if err := app.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestAppInitAuthUsesDriverDialect(t *testing.T) {
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.PingContext(context.Background()); err != nil {
		t.Fatal(err)
	}

	app := NewApp(Config{Name: "test", Version: "0.0.0"})
	app.SetLogger(discardLog())
	app.DB = db
	app.driver = "sqlite"

	cfg := auth.DefaultConfig()
	cfg.Secret = strings.Repeat("s", 32)
	if err := app.InitAuth(cfg); err != nil {
		t.Fatal(err)
	}
	if app.Auth == nil {
		t.Fatal("auth service not attached")
	}
	if app.Auth.Config().Dialect != models.DialectQuestion {
		t.Errorf("dialect = %q, want %q", app.Auth.Config().Dialect, models.DialectQuestion)
	}
}
