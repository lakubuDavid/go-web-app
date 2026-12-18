package lib

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.lakubudavid.me/go-web-app/lib/middlewares"
)

func TestAppRecoverLogsAndAuditsPanic(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))

	cfg := Config{
		Name:      "test",
		Version:   "0.0.0",
		RateLimit: middlewares.DefaultRateLimitConfig(),
		Cache:     middlewares.DefaultCacheConfig(),
		Logging:   middlewares.DefaultLoggingConfig(),
		Audit:     middlewares.DefaultAuditConfig(),
	}
	app := NewApp(cfg)
	app.SetLogger(log)
	if err := app.SetupMiddlewares(cfg); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = app.Close() }()

	app.Router.Post("/panic", func(http.ResponseWriter, *http.Request) {
		panic("boom")
	})

	rec := httptest.NewRecorder()
	app.Router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}

	var sawPanic, sawRequest, sawAudit bool
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var entry map[string]any
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			t.Fatalf("decode %q: %v", line, err)
		}
		switch entry["msg"] {
		case "http handler panic":
			sawPanic = true
		case "http request":
			if entry["status"] == float64(http.StatusInternalServerError) {
				sawRequest = true
			}
		case "audit":
			if entry["status"] == float64(http.StatusInternalServerError) && entry["outcome"] == "failure" {
				sawAudit = true
			}
		}
	}
	if !sawPanic || !sawRequest || !sawAudit {
		t.Errorf("logs missing handlers: panic=%v request=%v audit=%v\n%s", sawPanic, sawRequest, sawAudit, buf.String())
	}
}
