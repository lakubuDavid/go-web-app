package middlewares

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

func TestFixedWindow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter, err := NewMemoryLimiter(RateLimitConfig{
		Strategy: StrategyFixed, Limit: 2, Window: time.Minute,
	}, WithLimiterClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		d, err := limiter.Allow(ctx, "ip:1")
		if err != nil || !d.Allowed {
			t.Fatalf("request %d: allowed=%v err=%v", i+1, d.Allowed, err)
		}
		if d.Remaining != 1-i {
			t.Errorf("request %d: remaining = %d, want %d", i+1, d.Remaining, 1-i)
		}
	}

	d, err := limiter.Allow(ctx, "ip:1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Allowed {
		t.Fatal("third request allowed")
	}
	if d.RetryAfter != time.Minute {
		t.Errorf("retry after = %v, want 1m", d.RetryAfter)
	}

	// Other keys are independent.
	if d, _ := limiter.Allow(ctx, "ip:2"); !d.Allowed {
		t.Fatal("second key was limited by the first")
	}

	now = now.Add(time.Minute)
	if d, _ := limiter.Allow(ctx, "ip:1"); !d.Allowed {
		t.Fatal("request denied after window reset")
	}
}

func TestSlidingWindow(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter, err := NewMemoryLimiter(RateLimitConfig{
		Strategy: StrategySliding, Limit: 2, Window: time.Minute,
	}, WithLimiterClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if d, _ := limiter.Allow(ctx, "k"); !d.Allowed {
		t.Fatal("request 1 denied")
	}
	now = now.Add(30 * time.Second)
	if d, _ := limiter.Allow(ctx, "k"); !d.Allowed {
		t.Fatal("request 2 denied")
	}
	now = now.Add(time.Second)
	d, _ := limiter.Allow(ctx, "k")
	if d.Allowed {
		t.Fatal("request 3 allowed inside rolling window")
	}
	if d.RetryAfter != 29*time.Second {
		t.Errorf("retry after = %v, want 29s", d.RetryAfter)
	}

	now = now.Add(29 * time.Second) // first request is now at the boundary
	if d, _ := limiter.Allow(ctx, "k"); !d.Allowed {
		t.Fatal("request denied after first timestamp aged out")
	}
}

func TestTokenBucket(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	limiter, err := NewMemoryLimiter(RateLimitConfig{
		Strategy: StrategyTokenBucket, Limit: 60, Window: time.Minute, Burst: 2,
	}, WithLimiterClock(func() time.Time { return now }))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	for i := 0; i < 2; i++ {
		if d, _ := limiter.Allow(ctx, "k"); !d.Allowed {
			t.Fatalf("burst request %d denied", i+1)
		}
	}
	if d, _ := limiter.Allow(ctx, "k"); d.Allowed {
		t.Fatal("request beyond burst allowed")
	}

	now = now.Add(time.Second) // rate is 1 token per second
	if d, _ := limiter.Allow(ctx, "k"); !d.Allowed {
		t.Fatal("request denied after refill")
	}
	if d, _ := limiter.Allow(ctx, "k"); d.Allowed {
		t.Fatal("second request allowed after only one token refilled")
	}

	now = now.Add(10 * time.Second) // bucket refills to capacity
	for i := 0; i < 2; i++ {
		if d, _ := limiter.Allow(ctx, "k"); !d.Allowed {
			t.Fatalf("refilled request %d denied", i+1)
		}
	}
	if d, _ := limiter.Allow(ctx, "k"); d.Allowed {
		t.Fatal("bucket exceeded capacity after refill")
	}
}

func TestMemoryLimiterConcurrent(t *testing.T) {
	limiter, err := NewMemoryLimiter(RateLimitConfig{Strategy: StrategyFixed, Limit: 50, Window: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	allowed := 0
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d, err := limiter.Allow(context.Background(), "k")
			if err != nil {
				t.Error(err)
			}
			if d.Allowed {
				mu.Lock()
				allowed++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if allowed != 50 {
		t.Fatalf("allowed %d, want exactly 50", allowed)
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cfg.Limit = 1
	cfg.Window = time.Minute
	limiter, err := NewMemoryLimiter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	h := RateLimit(limiter, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.WriteHeader(http.StatusOK)
	}))

	do := func(headers map[string]string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	first := do(nil)
	if first.Code != http.StatusOK {
		t.Fatalf("first: status = %d", first.Code)
	}
	if first.Header().Get("X-RateLimit-Limit") != "1" || first.Header().Get("X-RateLimit-Remaining") != "0" {
		t.Errorf("headers = %v", first.Header())
	}

	second := do(nil)
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second: status = %d, want 429", second.Code)
	}
	if second.Header().Get("Retry-After") == "" {
		t.Error("Retry-After missing")
	}
	if ct := second.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Errorf("content type = %q", ct)
	}
	if calls != 1 {
		t.Errorf("handler called %d times, want 1", calls)
	}

	// Another client IP (proxied) has its own budget.
	cfg.TrustProxy = true
	limiter2, _ := NewMemoryLimiter(cfg)
	h2 := RateLimit(limiter2, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	rec := httptest.NewRecorder()
	h2.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("proxied client: status = %d", rec.Code)
	}
}

type failingLimiter struct{}

func (failingLimiter) Allow(context.Context, string) (LimitDecision, error) {
	return LimitDecision{}, errors.New("backend down")
}

func TestRateLimitFailOpenAndClosed(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

	rec := httptest.NewRecorder()
	RateLimit(failingLimiter{}, cfg, discardLog())(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("fail open: status = %d, want 200", rec.Code)
	}

	cfg.FailOpen = false
	rec = httptest.NewRecorder()
	RateLimit(failingLimiter{}, cfg, discardLog())(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("fail closed: status = %d, want 503", rec.Code)
	}
}

func TestRateLimitKeyByUser(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cfg.Limit = 1
	cfg.KeyBy = "user"
	limiter, _ := NewMemoryLimiter(cfg)
	h := RateLimit(limiter, cfg, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	call := func(user string) int {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req = req.WithContext(auth.WithPrincipal(req.Context(), auth.Principal{UserID: auth.UserID(user)}))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call("alice"); code != http.StatusOK {
		t.Fatalf("alice first: %d", code)
	}
	if code := call("alice"); code != http.StatusTooManyRequests {
		t.Fatalf("alice second: %d", code)
	}
	if code := call("bob"); code != http.StatusOK {
		t.Fatalf("bob first: %d", code)
	}
}

func TestRateLimitHuma(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cfg.Limit = 1
	limiter, _ := NewMemoryLimiter(cfg)

	router := chi.NewRouter()
	api := humachi.New(router, huma.DefaultConfig("test", "0.0.0"))
	type out struct {
		Body struct {
			OK bool `json:"ok"`
		}
	}
	huma.Register(api, huma.Operation{
		OperationID: "ping",
		Method:      http.MethodGet,
		Path:        "/ping",
		Middlewares: huma.Middlewares{RateLimitHuma(api, limiter, cfg, discardLog())},
	}, func(context.Context, *struct{}) (*out, error) {
		o := &out{}
		o.Body.OK = true
		return o, nil
	})

	first := httptest.NewRecorder()
	router.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if first.Code != http.StatusOK {
		t.Fatalf("first: status = %d, body = %s", first.Code, first.Body)
	}
	if first.Header().Get("X-RateLimit-Limit") != "1" {
		t.Errorf("missing rate limit headers: %v", first.Header())
	}
	second := httptest.NewRecorder()
	router.ServeHTTP(second, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if second.Code != http.StatusTooManyRequests {
		t.Fatalf("second: status = %d, want 429", second.Code)
	}
}

type tokenAuthenticator struct {
	users map[string]auth.Principal
}

func (a tokenAuthenticator) AuthenticateAccessToken(_ context.Context, token string) (auth.Principal, error) {
	p, ok := a.users[token]
	if !ok {
		return auth.Principal{}, auth.ErrUnauthenticated
	}
	return p, nil
}

func (a tokenAuthenticator) AuthenticateSession(context.Context, string) (auth.Principal, error) {
	return auth.Principal{}, auth.ErrUnauthenticated
}

func (a tokenAuthenticator) Config() auth.Config { return auth.DefaultConfig() }

func TestRateLimitHumaUsesUserKey(t *testing.T) {
	cfg := DefaultRateLimitConfig()
	cfg.Limit = 1
	cfg.KeyBy = "user"
	limiter, err := NewMemoryLimiter(cfg)
	if err != nil {
		t.Fatal(err)
	}

	router := chi.NewRouter()
	api := humachi.New(router, huma.DefaultConfig("test", "0.0.0"))
	type out struct {
		Body struct {
			OK bool `json:"ok"`
		}
	}
	authenticator := tokenAuthenticator{users: map[string]auth.Principal{
		"alice": {UserID: "u1"},
		"bob":   {UserID: "u2"},
	}}
	huma.Register(api, huma.Operation{
		OperationID: "ping",
		Method:      http.MethodGet,
		Path:        "/ping",
		Middlewares: huma.Middlewares{
			auth.HumaMiddleware(api, authenticator, discardLog()),
			RateLimitHuma(api, limiter, cfg, discardLog()),
		},
	}, func(context.Context, *struct{}) (*out, error) {
		o := &out{}
		o.Body.OK = true
		return o, nil
	})

	call := func(token string) int {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Code
	}
	if code := call("alice"); code != http.StatusOK {
		t.Fatalf("alice first: %d", code)
	}
	if code := call("alice"); code != http.StatusTooManyRequests {
		t.Fatalf("alice second: %d, want 429", code)
	}
	if code := call("bob"); code != http.StatusOK {
		t.Fatalf("bob first: %d, want 200 (shared ip key used)", code)
	}
}

func TestRateLimitConfigFromEnv(t *testing.T) {
	t.Setenv("RATELIMIT_LIMIT", "10")
	t.Setenv("RATELIMIT_WINDOW", "30s")
	t.Setenv("RATELIMIT_STRATEGY", "token")
	t.Setenv("RATELIMIT_ENABLED", "false")

	cfg, err := RateLimitConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Limit != 10 || cfg.Window != 30*time.Second || cfg.Strategy != StrategyTokenBucket || cfg.Enabled {
		t.Fatalf("unexpected config: %+v", cfg)
	}

	t.Setenv("RATELIMIT_LIMIT", "many")
	if _, err := RateLimitConfigFromEnv(); err == nil || !strings.Contains(err.Error(), "RATELIMIT_LIMIT") {
		t.Errorf("bad limit error = %v", err)
	}
}

func TestRateLimitConfigValidate(t *testing.T) {
	valid := DefaultRateLimitConfig()
	if err := valid.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}
	bad := []func(*RateLimitConfig){
		func(c *RateLimitConfig) { c.Strategy = "leaky" },
		func(c *RateLimitConfig) { c.Limit = 0 },
		func(c *RateLimitConfig) { c.Window = 0 },
		func(c *RateLimitConfig) { c.Burst = -1 },
		func(c *RateLimitConfig) { c.KeyBy = "cookie" },
	}
	for i, mutate := range bad {
		cfg := valid
		mutate(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("case %d: invalid config accepted", i)
		}
	}
}
