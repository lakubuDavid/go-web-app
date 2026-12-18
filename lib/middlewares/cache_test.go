package middlewares

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestMemoryCacheExpiryAndEviction(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	c := NewMemoryCache(2, WithCacheClock(func() time.Time { return now }))
	ctx := context.Background()

	c.Set(ctx, "a", CacheEntry{Status: 200, Body: []byte("a")}, time.Minute)
	c.Set(ctx, "b", CacheEntry{Status: 200, Body: []byte("b")}, 2*time.Minute)
	if _, ok := c.Get(ctx, "a"); !ok {
		t.Fatal("a missing")
	}

	c.Set(ctx, "c", CacheEntry{Status: 200, Body: []byte("c")}, 5*time.Minute)
	if c.Len() != 2 {
		t.Fatalf("len = %d, want 2", c.Len())
	}
	if _, ok := c.Get(ctx, "a"); ok {
		t.Fatal("a should have been evicted (soonest expiry)")
	}
	if _, ok := c.Get(ctx, "b"); !ok {
		t.Fatal("b evicted instead of a")
	}

	now = now.Add(3 * time.Minute)
	if _, ok := c.Get(ctx, "b"); ok {
		t.Fatal("expired entry b returned")
	}
}

func TestCacheMiddlewareHitAndMiss(t *testing.T) {
	cfg := DefaultCacheConfig()
	cfg.Enabled = true
	cfg.TTL = time.Minute
	cache := NewMemoryCache(cfg.MaxEntries)

	calls := 0
	h := Cache(cache, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("X-Counter", "kept")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("hello"))
	}))

	get := func(method string, headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "/thing?x=1", nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	miss := get(http.MethodGet, nil)
	if miss.Code != http.StatusOK || miss.Body.String() != "hello" {
		t.Fatalf("first response: %d %q", miss.Code, miss.Body)
	}
	if miss.Header().Get("X-Cache") != "MISS" {
		t.Errorf("first X-Cache = %q", miss.Header().Get("X-Cache"))
	}
	if miss.Header().Get("X-Counter") != "kept" {
		t.Errorf("handler header lost: %v", miss.Header())
	}

	hit := get(http.MethodGet, nil)
	if hit.Body.String() != "hello" {
		t.Fatalf("hit body = %q", hit.Body)
	}
	if hit.Header().Get("X-Cache") != "HIT" {
		t.Errorf("second X-Cache = %q", hit.Header().Get("X-Cache"))
	}
	if hit.Header().Get("Content-Type") != "text/plain" {
		t.Errorf("cached content type = %q", hit.Header().Get("Content-Type"))
	}
	if calls != 1 {
		t.Fatalf("handler called %d times, want 1", calls)
	}

	// Different query string is a different key.
	if rec := get(http.MethodGet, map[string]string{"X-Other": "1"}); rec.Header().Get("X-Cache") != "HIT" {
		t.Errorf("same request expected to hit")
	}
	req := httptest.NewRequest(http.MethodGet, "/thing?x=2", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get("X-Cache") != "MISS" {
		t.Errorf("different query should miss, got %q", rec.Header().Get("X-Cache"))
	}

	// POST is never cached.
	post := get(http.MethodPost, nil)
	if post.Header().Get("X-Cache") != "" {
		t.Errorf("POST got X-Cache = %q", post.Header().Get("X-Cache"))
	}
}

func TestCacheMiddlewareSkipsUncacheable(t *testing.T) {
	newHandler := func(handler http.HandlerFunc) (http.Handler, *int) {
		cfg := DefaultCacheConfig()
		cfg.Enabled = true
		cfg.TTL = time.Minute
		cache := NewMemoryCache(cfg.MaxEntries)
		calls := 0
		h := Cache(cache, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			handler(w, r)
		}))
		return h, &calls
	}

	t.Run("set-cookie", func(t *testing.T) {
		h, calls := newHandler(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Set-Cookie", "session=abc; HttpOnly")
			_, _ = w.Write([]byte("private"))
		})
		for i := 0; i < 2; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		}
		if *calls != 2 {
			t.Fatalf("handler called %d times, want 2 (response with Set-Cookie cached)", *calls)
		}
	})

	t.Run("cache-control private", func(t *testing.T) {
		h, calls := newHandler(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "private, max-age=60")
			_, _ = w.Write([]byte("private"))
		})
		for i := 0; i < 2; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		}
		if *calls != 2 {
			t.Fatalf("handler called %d times, want 2", *calls)
		}
	})

	t.Run("authorization header", func(t *testing.T) {
		h, calls := newHandler(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("secret"))
		})
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Authorization", "Bearer tok")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
		}
		if *calls != 2 {
			t.Fatalf("handler called %d times, want 2 (authenticated response cached)", *calls)
		}
	})

	t.Run("cookie header", func(t *testing.T) {
		h, calls := newHandler(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("cookie secret"))
		})
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req.Header.Set("Cookie", "session=opaque")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
		}
		if *calls != 2 {
			t.Fatalf("handler called %d times, want 2 (cookie-authenticated response cached)", *calls)
		}
	})

	t.Run("resolved principal", func(t *testing.T) {
		h, calls := newHandler(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("principal secret"))
		})
		for i := 0; i < 2; i++ {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{UserID: "u1"}))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
		}
		if *calls != 2 {
			t.Fatalf("handler called %d times, want 2 (principal response cached in shared cache)", *calls)
		}
	})

	t.Run("error status", func(t *testing.T) {
		h, calls := newHandler(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		})
		for i := 0; i < 2; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		}
		if *calls != 2 {
			t.Fatalf("handler called %d times, want 2 (500 cached)", *calls)
		}
	})

	t.Run("body too large", func(t *testing.T) {
		cfg := DefaultCacheConfig()
		cfg.Enabled = true
		cfg.MaxBodyBytes = 4
		cfg.TTL = time.Minute
		cache := NewMemoryCache(cfg.MaxEntries)
		calls := 0
		h := Cache(cache, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls++
			_, _ = w.Write([]byte(strings.Repeat("x", 10)))
		}))
		for i := 0; i < 2; i++ {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if rec.Body.Len() != 10 {
				t.Fatalf("overflow body truncated: %d", rec.Body.Len())
			}
		}
		if calls != 2 {
			t.Fatalf("handler called %d times, want 2", calls)
		}
	})
}

func TestCachePerUser(t *testing.T) {
	cfg := DefaultCacheConfig()
	cfg.Enabled = true
	cfg.TTL = time.Minute
	cfg.KeyBy = "path+user"
	cache := NewMemoryCache(cfg.MaxEntries)

	calls := 0
	h := Cache(cache, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		p, _ := auth.PrincipalFromContext(r.Context())
		_, _ = w.Write([]byte("user:" + string(p.UserID)))
	}))

	call := func(user string) string {
		req := httptest.NewRequest(http.MethodGet, "/me", nil)
		req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{UserID: auth.UserID(user)}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Body.String()
	}

	if got := call("alice"); got != "user:alice" {
		t.Fatalf("alice = %q", got)
	}
	if got := call("bob"); got != "user:bob" {
		t.Fatalf("bob got alice's cached response: %q", got)
	}
	if got := call("alice"); got != "user:alice" {
		t.Fatalf("alice second = %q", got)
	}
	if calls != 2 {
		t.Fatalf("handler called %d times, want 2", calls)
	}
}

func TestCacheConfigFromEnvAndValidate(t *testing.T) {
	t.Setenv("CACHE_ENABLED", "true")
	t.Setenv("CACHE_TTL", "10s")
	t.Setenv("CACHE_MAX_ENTRIES", "50")
	t.Setenv("CACHE_KEY", "path+user")
	t.Setenv("CACHE_METHODS", "GET")
	t.Setenv("CACHE_VARY", "Accept, Accept-Language")
	t.Setenv("CACHE_MAX_BODY_BYTES", "2048")

	cfg, err := CacheConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || cfg.TTL != 10*time.Second || cfg.MaxEntries != 50 || cfg.KeyBy != "path+user" || cfg.MaxBodyBytes != 2048 {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if len(cfg.Methods) != 1 || cfg.Methods[0] != "GET" {
		t.Errorf("methods = %v", cfg.Methods)
	}
	if len(cfg.Vary) != 2 || cfg.Vary[0] != "Accept" {
		t.Errorf("vary = %v", cfg.Vary)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("validate: %v", err)
	}

	cfg.Methods = []string{http.MethodPost}
	if err := cfg.Validate(); err == nil {
		t.Error("POST method accepted for cache")
	}
	cfg.Methods = []string{http.MethodGet}
	cfg.TTL = 0
	if err := cfg.Validate(); err == nil {
		t.Fatal("zero ttl accepted")
	}
	cfg = DefaultCacheConfig()
	cfg.KeyBy = "ip"
	if err := cfg.Validate(); err == nil {
		t.Fatal("unknown key accepted")
	}
}
