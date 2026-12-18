package auth

import (
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	_ "modernc.org/sqlite"
)

func newTestService(t *testing.T, mutate ...func(*Config)) (*Service, *sql.DB) {
	t.Helper()

	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "auth.db")+"?_pragma=synchronous(OFF)&_pragma=journal_mode(OFF)")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	schema, err := Migrations.ReadFile("migrations/00001_auth.sql")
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
			t.Fatalf("migrate: %v\n%s", err, stmt)
		}
	}

	cfg := DefaultConfig()
	cfg.Secret = strings.Repeat("s", 32)
	cfg.Argon2 = Argon2Config{Memory: 8 * 1024, Time: 1, Threads: 1, KeyLen: 32}
	for _, m := range mutate {
		m(&cfg)
	}
	svc, err := New(db, cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	return svc, db
}

type fakeSender struct {
	mu   sync.Mutex
	msgs []Message
}

func (f *fakeSender) Send(_ context.Context, msg Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.msgs = append(f.msgs, msg)
	return nil
}

func (f *fakeSender) last(t *testing.T) Message {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.msgs) == 0 {
		t.Fatal("no email sent")
	}
	return f.msgs[len(f.msgs)-1]
}

// messageLink parses the link from the message body and requires a token query
// parameter.
func messageLink(t *testing.T, msg Message) *url.URL {
	t.Helper()
	fields := strings.Fields(msg.Text)
	if len(fields) == 0 {
		t.Fatal("empty message")
	}
	link, err := url.Parse(fields[len(fields)-1])
	if err != nil {
		t.Fatalf("parse link %q: %v", fields[len(fields)-1], err)
	}
	if link.Query().Get("token") == "" {
		t.Fatalf("no token in link %q", link)
	}
	return link
}

// tokenFromMessage pulls the token query parameter out of the link in the
// message body.
func tokenFromMessage(t *testing.T, msg Message) string {
	t.Helper()
	return messageLink(t, msg).Query().Get("token")
}
