package middlewares

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

func newJSONLog() (*bytes.Buffer, *slog.Logger) {
	buf := &bytes.Buffer{}
	return buf, slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func decodeLine(t *testing.T, buf *bytes.Buffer) map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) == 0 || lines[len(lines)-1] == "" {
		t.Fatalf("no log lines in %q", buf.String())
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(lines[len(lines)-1]), &out); err != nil {
		t.Fatalf("decode log line %q: %v", lines[len(lines)-1], err)
	}
	return out
}

func TestRequestIDMiddleware(t *testing.T) {
	var seen string
	var seenCtx string
	h := RequestID()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = r.Header.Get("X-Request-ID")
		seenCtx = RequestIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Request-ID") == "" || rec.Header().Get("X-Request-ID") != seen || seen != seenCtx {
		t.Fatalf("generated id mismatch: header=%q req=%q ctx=%q", rec.Header().Get("X-Request-ID"), seen, seenCtx)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "incoming-123")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen != "incoming-123" || rec.Header().Get("X-Request-ID") != "incoming-123" {
		t.Fatalf("incoming id not kept: header=%q req=%q", rec.Header().Get("X-Request-ID"), seen)
	}
}

func TestRequestLogFieldsAndLevels(t *testing.T) {
	buf, log := newJSONLog()
	// RequestLog wraps an inner auth-like middleware that resolves a principal.
	h := RequestID()(
		RequestLog(DefaultLoggingConfig(), log)(
			http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r = r.WithContext(auth.WithPrincipal(r.Context(), auth.Principal{UserID: "u7", Role: "admin"}))
				switch r.URL.Path {
				case "/missing":
					w.WriteHeader(http.StatusNotFound)
				case "/boom":
					w.WriteHeader(http.StatusInternalServerError)
				default:
					_, _ = w.Write([]byte("hello"))
				}
			}),
		),
	)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/ok", nil)
	req.RemoteAddr = "192.0.2.10:5555"
	h.ServeHTTP(rec, req)
	entry := decodeLine(t, buf)
	if entry["level"] != "INFO" || entry["msg"] != "http request" {
		t.Fatalf("entry = %v", entry)
	}
	if entry["method"] != "GET" || entry["path"] != "/ok" || entry["status"] != float64(200) {
		t.Errorf("request fields = %v", entry)
	}
	if entry["bytes"] != float64(5) || entry["user_id"] != "u7" || entry["ip"] != "192.0.2.10" {
		t.Errorf("bytes/user/ip = %v", entry)
	}
	if entry["request_id"] == "" || entry["request_id"] == nil {
		t.Errorf("request_id missing: %v", entry)
	}
	if _, ok := entry["duration_ms"]; !ok {
		t.Errorf("duration_ms missing: %v", entry)
	}

	buf.Reset()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/missing", nil))
	if entry := decodeLine(t, buf); entry["level"] != "WARN" || entry["status"] != float64(404) {
		t.Errorf("404 entry = %v", entry)
	}

	buf.Reset()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if entry := decodeLine(t, buf); entry["level"] != "ERROR" || entry["status"] != float64(500) {
		t.Errorf("500 entry = %v", entry)
	}
}

func TestRequestLogStandaloneAssignsRequestID(t *testing.T) {
	buf, log := newJSONLog()
	h := RequestLog(DefaultLoggingConfig(), log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if RequestIDFromContext(r.Context()) == "" {
			t.Error("context request id missing")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Request-ID") == "" {
		t.Error("response request id missing")
	}
	if entry := decodeLine(t, buf); entry["status"] != float64(204) || entry["request_id"] == "" {
		t.Errorf("entry = %v", entry)
	}
}

func TestRequestLogDisabledAndSkip(t *testing.T) {
	buf, log := newJSONLog()
	called := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { called = true })

	cfg := DefaultLoggingConfig()
	cfg.Enabled = false
	RequestLog(cfg, log)(inner).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	cfg = DefaultLoggingConfig()
	cfg.Skip = func(*http.Request) bool { return true }
	RequestLog(cfg, log)(inner).ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))
	if !called || buf.Len() != 0 {
		t.Errorf("called=%v logs=%q", called, buf.String())
	}
}

func TestRecover(t *testing.T) {
	buf, log := newJSONLog()
	h := Recover(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("kaboom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/x", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("content type = %q", rec.Header().Get("Content-Type"))
	}
	entry := decodeLine(t, buf)
	if entry["level"] != "ERROR" || entry["panic"] != "kaboom" || entry["stack"] == nil {
		t.Errorf("recover log = %v", entry)
	}

	// Normal handler passes through untouched.
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("fine")) })
	rec = httptest.NewRecorder()
	Recover(log)(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "fine" {
		t.Errorf("normal: %d %q", rec.Code, rec.Body)
	}
}

func TestLoggingConfigFromEnv(t *testing.T) {
	t.Setenv("LOGGING_ENABLED", "false")
	t.Setenv("LOGGING_TRUST_PROXY", "true")
	cfg, err := LoggingConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled || !cfg.TrustProxy {
		t.Fatalf("unexpected cfg: %+v", cfg)
	}
	t.Setenv("LOGGING_ENABLED", "maybe")
	if _, err := LoggingConfigFromEnv(); err == nil {
		t.Error("bad bool accepted")
	}
}

func TestRequestLogContextHelpers(t *testing.T) {
	if RequestIDFromContext(context.Background()) != "" {
		t.Error("empty context returned an id")
	}
}
