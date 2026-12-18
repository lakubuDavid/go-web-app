package middlewares

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

func TestAuditorRecordFillAndJSONLSink(t *testing.T) {
	var buf bytes.Buffer
	fixed := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	auditor, err := NewAuditor(DefaultAuditConfig(), discardLog(),
		WithAuditSink(NewJSONLAuditSink(&buf)),
		WithAuditClock(func() time.Time { return fixed }),
	)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ctx, _ = auth.CapturePrincipal(ctx)
	ctx = auth.WithPrincipal(ctx, auth.Principal{UserID: "u3", Role: "admin"})
	ctx = withRequestID(ctx, "req-9")

	if err := auditor.Record(ctx, AuditEvent{Action: "user.deleted", Outcome: "success"}); err != nil {
		t.Fatal(err)
	}
	var got AuditEvent
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &got); err != nil {
		t.Fatalf("decode %q: %v", buf.String(), err)
	}
	if got.Action != "user.deleted" || got.Actor != "u3" || got.Role != "admin" || got.RequestID != "req-9" {
		t.Errorf("event = %+v", got)
	}
	if !got.Time.Equal(fixed) {
		t.Errorf("time = %v, want %v", got.Time, fixed)
	}
}

func TestAuditMiddlewareRecordsMutationsOnly(t *testing.T) {
	var buf bytes.Buffer
	cfg := DefaultAuditConfig()
	auditor, err := NewAuditor(cfg, discardLog(), WithAuditSink(NewJSONLAuditSink(&buf)))
	if err != nil {
		t.Fatal(err)
	}

	h := RequestID()(Audit(auditor)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Simulate auth middleware resolving the caller inside the chain.
		r = r.WithContext(auth.WithPrincipal(r.Context(), auth.Principal{UserID: "u5", Role: "user"}))
		if r.URL.Path == "/denied" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusCreated)
	})))

	// GET is not audited by default.
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/things", nil))
	if buf.Len() != 0 {
		t.Fatalf("GET audited: %q", buf.String())
	}

	// Successful mutation.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/things", nil))
	line := strings.TrimSpace(buf.String())
	var ev AuditEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		t.Fatalf("decode %q: %v", line, err)
	}
	if ev.Action != "http.request" || ev.Method != "POST" || ev.Path != "/things" || ev.Status != 201 {
		t.Errorf("event = %+v", ev)
	}
	if ev.Actor != "u5" || ev.Role != "user" || ev.Outcome != "success" || ev.RequestID == "" {
		t.Errorf("context fields = %+v", ev)
	}
	if ev.Time.IsZero() {
		t.Error("time missing")
	}

	// Failed mutation is recorded with outcome failure.
	buf.Reset()
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/denied", nil))
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &ev); err != nil {
		t.Fatal(err)
	}
	if ev.Outcome != "failure" || ev.Status != http.StatusForbidden || ev.Method != "DELETE" {
		t.Errorf("failure event = %+v", ev)
	}
}

func TestAuditFileSink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "audit.jsonl")
	cfg := DefaultAuditConfig()
	cfg.Sink = "file"
	cfg.File = path
	auditor, err := NewAuditor(cfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	if err := auditor.Record(context.Background(), AuditEvent{Action: "login", Outcome: "success"}); err != nil {
		t.Fatal(err)
	}
	if err := auditor.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var ev AuditEvent
	if err := json.Unmarshal(bytes.TrimSpace(data), &ev); err != nil {
		t.Fatalf("file content %q: %v", data, err)
	}
	if ev.Action != "login" {
		t.Errorf("event = %+v", ev)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
}

type failingSink struct{}

func (failingSink) Write(context.Context, AuditEvent) error { return errors.New("disk full") }

func TestAuditorReportsSinkError(t *testing.T) {
	auditor, err := NewAuditor(DefaultAuditConfig(), discardLog(), WithAuditSink(failingSink{}))
	if err != nil {
		t.Fatal(err)
	}
	if err := auditor.Record(context.Background(), AuditEvent{Action: "x"}); err == nil {
		t.Fatal("sink error swallowed")
	}
}

func TestAuditConfigFromEnvAndValidate(t *testing.T) {
	t.Setenv("AUDIT_ENABLED", "false")
	t.Setenv("AUDIT_METHODS", "POST, DELETE")
	t.Setenv("AUDIT_SINK", "FILE")
	t.Setenv("AUDIT_FILE", "/tmp/audit.jsonl")
	t.Setenv("AUDIT_TRUST_PROXY", "true")

	cfg, err := AuditConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled || len(cfg.Methods) != 2 || cfg.Methods[1] != "DELETE" || cfg.Sink != "file" || cfg.File == "" || !cfg.TrustProxy {
		t.Fatalf("cfg = %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}

	bad := []func(*AuditConfig){
		func(c *AuditConfig) { c.Sink = "kafka" },
		func(c *AuditConfig) { c.Sink = "file"; c.File = "" },
		func(c *AuditConfig) { c.Methods = []string{"FETCH"} },
	}
	for i, mutate := range bad {
		c := DefaultAuditConfig()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if err := DefaultAuditConfig().Validate(); err != nil {
		t.Errorf("default config invalid: %v", err)
	}
}
