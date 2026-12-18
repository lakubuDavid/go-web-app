package middlewares

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

// Strategy selects the accounting algorithm.
type Strategy string

const (
	// StrategyFixed counts requests per window. Cheapest, allows a burst at
	// the window boundary.
	StrategyFixed Strategy = "fixed"
	// StrategySliding keeps the timestamps of accepted requests, so the limit
	// holds over any rolling window.
	StrategySliding Strategy = "sliding"
	// StrategyTokenBucket refills tokens at Limit per Window with capacity
	// Burst. Allows short bursts and smooths sustained traffic.
	StrategyTokenBucket Strategy = "token"
)

// RateLimitConfig is shared by the limiter and the middleware. Defaults are
// applied by DefaultRateLimitConfig; environment overlays in
// RateLimitConfigFromEnv.
type RateLimitConfig struct {
	Enabled    bool
	Strategy   Strategy
	Limit      int
	Window     time.Duration
	Burst      int
	KeyBy      string // ip, user, route, ip+route
	TrustProxy bool
	FailOpen   bool
	Skip       func(*http.Request) bool
}

// DefaultRateLimitConfig returns opinionated defaults: 300 requests per minute
// per client IP, fixed window, fail open so a limiter bug cannot take the
// service down.
func DefaultRateLimitConfig() RateLimitConfig {
	return RateLimitConfig{
		Enabled:  true,
		Strategy: StrategyFixed,
		Limit:    300,
		Window:   time.Minute,
		KeyBy:    "ip",
		FailOpen: true,
	}
}

// RateLimitConfigFromEnv overlays RATELIMIT_* variables.
func RateLimitConfigFromEnv() (RateLimitConfig, error) {
	cfg := DefaultRateLimitConfig()
	var err error

	if v := os.Getenv("RATELIMIT_ENABLED"); v != "" {
		if cfg.Enabled, err = strconv.ParseBool(v); err != nil {
			return RateLimitConfig{}, fmt.Errorf("RATELIMIT_ENABLED: %w", err)
		}
	}
	if v := os.Getenv("RATELIMIT_STRATEGY"); v != "" {
		cfg.Strategy = Strategy(strings.ToLower(v))
	}
	if v := os.Getenv("RATELIMIT_LIMIT"); v != "" {
		if cfg.Limit, err = strconv.Atoi(v); err != nil {
			return RateLimitConfig{}, fmt.Errorf("RATELIMIT_LIMIT: %w", err)
		}
	}
	if v := os.Getenv("RATELIMIT_WINDOW"); v != "" {
		if cfg.Window, err = time.ParseDuration(v); err != nil {
			return RateLimitConfig{}, fmt.Errorf("RATELIMIT_WINDOW: %w", err)
		}
	}
	if v := os.Getenv("RATELIMIT_BURST"); v != "" {
		if cfg.Burst, err = strconv.Atoi(v); err != nil {
			return RateLimitConfig{}, fmt.Errorf("RATELIMIT_BURST: %w", err)
		}
	}
	if v := os.Getenv("RATELIMIT_KEY"); v != "" {
		cfg.KeyBy = v
	}
	if v := os.Getenv("RATELIMIT_TRUST_PROXY"); v != "" {
		if cfg.TrustProxy, err = strconv.ParseBool(v); err != nil {
			return RateLimitConfig{}, fmt.Errorf("RATELIMIT_TRUST_PROXY: %w", err)
		}
	}
	if v := os.Getenv("RATELIMIT_FAIL_OPEN"); v != "" {
		if cfg.FailOpen, err = strconv.ParseBool(v); err != nil {
			return RateLimitConfig{}, fmt.Errorf("RATELIMIT_FAIL_OPEN: %w", err)
		}
	}
	return cfg, nil
}

// Validate rejects unusable configurations.
func (c RateLimitConfig) Validate() error {
	switch c.Strategy {
	case StrategyFixed, StrategySliding, StrategyTokenBucket:
	default:
		return fmt.Errorf("middlewares: unknown rate limit strategy %q", c.Strategy)
	}
	if c.Limit <= 0 {
		return errors.New("middlewares: rate limit must be positive")
	}
	if c.Window <= 0 {
		return errors.New("middlewares: rate limit window must be positive")
	}
	if c.Burst < 0 {
		return errors.New("middlewares: rate limit burst cannot be negative")
	}
	switch c.KeyBy {
	case "", "ip", "user", "route", "ip+route":
	default:
		return fmt.Errorf("middlewares: unknown rate limit key %q", c.KeyBy)
	}
	return nil
}

// LimitDecision is the outcome of one Allow call.
type LimitDecision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	ResetAt    time.Time
	RetryAfter time.Duration
}

// Limiter is the backend contract. Implementations may be in-process
// (MemoryLimiter) or shared across instances (Redis, etc.).
type Limiter interface {
	Allow(ctx context.Context, key string) (LimitDecision, error)
}

// LimiterOption customizes a MemoryLimiter.
type LimiterOption func(*MemoryLimiter)

// WithLimiterClock replaces time.Now, for tests.
func WithLimiterClock(now func() time.Time) LimiterOption {
	return func(m *MemoryLimiter) { m.now = now }
}

type fixedWindow struct {
	count int
	reset time.Time
}

type bucket struct {
	tokens float64
	last   time.Time
}

// MemoryLimiter implements Limiter in process. State is per instance; run one
// per replica or plug a shared Limiter for multi-instance deployments.
type MemoryLimiter struct {
	cfg RateLimitConfig

	mu        sync.Mutex
	now       func() time.Time
	lastSweep time.Time
	fixed     map[string]*fixedWindow
	sliding   map[string][]time.Time
	buckets   map[string]*bucket
}

// NewMemoryLimiter validates cfg and builds an in-memory limiter.
func NewMemoryLimiter(cfg RateLimitConfig, opts ...LimiterOption) (*MemoryLimiter, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if cfg.Burst == 0 {
		cfg.Burst = cfg.Limit
	}
	m := &MemoryLimiter{
		cfg:     cfg,
		now:     time.Now,
		fixed:   map[string]*fixedWindow{},
		sliding: map[string][]time.Time{},
		buckets: map[string]*bucket{},
	}
	for _, opt := range opts {
		opt(m)
	}
	return m, nil
}

// Allow implements Limiter.
func (m *MemoryLimiter) Allow(_ context.Context, key string) (LimitDecision, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	m.sweepLocked(now)

	switch m.cfg.Strategy {
	case StrategySliding:
		return m.allowSlidingLocked(key, now), nil
	case StrategyTokenBucket:
		return m.allowTokenLocked(key, now), nil
	default:
		return m.allowFixedLocked(key, now), nil
	}
}

func (m *MemoryLimiter) allowFixedLocked(key string, now time.Time) LimitDecision {
	w := m.fixed[key]
	if w == nil || !now.Before(w.reset) {
		w = &fixedWindow{reset: now.Add(m.cfg.Window)}
		m.fixed[key] = w
	}
	if w.count >= m.cfg.Limit {
		return LimitDecision{
			Allowed:    false,
			Limit:      m.cfg.Limit,
			ResetAt:    w.reset,
			RetryAfter: w.reset.Sub(now),
		}
	}
	w.count++
	return LimitDecision{
		Allowed:   true,
		Limit:     m.cfg.Limit,
		Remaining: m.cfg.Limit - w.count,
		ResetAt:   w.reset,
	}
}

func (m *MemoryLimiter) allowSlidingLocked(key string, now time.Time) LimitDecision {
	cutoff := now.Add(-m.cfg.Window)
	ts := m.sliding[key]
	drop := 0
	for drop < len(ts) && !ts[drop].After(cutoff) {
		drop++
	}
	if drop > 0 {
		ts = append(ts[:0], ts[drop:]...)
	}

	if len(ts) >= m.cfg.Limit {
		reset := ts[0].Add(m.cfg.Window)
		m.sliding[key] = ts
		return LimitDecision{
			Allowed:    false,
			Limit:      m.cfg.Limit,
			ResetAt:    reset,
			RetryAfter: reset.Sub(now),
		}
	}

	ts = append(ts, now)
	m.sliding[key] = ts
	return LimitDecision{
		Allowed:   true,
		Limit:     m.cfg.Limit,
		Remaining: m.cfg.Limit - len(ts),
		ResetAt:   ts[0].Add(m.cfg.Window),
	}
}

func (m *MemoryLimiter) allowTokenLocked(key string, now time.Time) LimitDecision {
	b := m.buckets[key]
	if b == nil {
		b = &bucket{tokens: float64(m.cfg.Burst), last: now}
		m.buckets[key] = b
	}

	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		rate := float64(m.cfg.Limit) / m.cfg.Window.Seconds()
		b.tokens = math.Min(float64(m.cfg.Burst), b.tokens+elapsed*rate)
		b.last = now
	}

	if b.tokens < 1 {
		rate := float64(m.cfg.Limit) / m.cfg.Window.Seconds()
		retry := time.Duration((1-b.tokens)/rate*float64(time.Second)) + time.Millisecond
		return LimitDecision{
			Allowed:    false,
			Limit:      m.cfg.Burst,
			ResetAt:    now.Add(retry),
			RetryAfter: retry,
		}
	}

	b.tokens--
	return LimitDecision{
		Allowed:   true,
		Limit:     m.cfg.Burst,
		Remaining: int(b.tokens),
		ResetAt:   now.Add(m.cfg.Window),
	}
}

// sweepLocked drops expired entries once per window so memory tracks active
// clients instead of every client ever seen.
func (m *MemoryLimiter) sweepLocked(now time.Time) {
	if !m.lastSweep.IsZero() && now.Sub(m.lastSweep) < m.cfg.Window {
		return
	}
	m.lastSweep = now
	cutoff := now.Add(-m.cfg.Window)

	for k, w := range m.fixed {
		if !now.Before(w.reset) {
			delete(m.fixed, k)
		}
	}
	for k, ts := range m.sliding {
		if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
			delete(m.sliding, k)
		}
	}
	for k, b := range m.buckets {
		if b.tokens >= float64(m.cfg.Burst) && now.Sub(b.last) >= m.cfg.Window {
			delete(m.buckets, k)
		}
	}
}

// RateLimit wraps a handler with the limiter. It is a plain middleware, so it
// composes with chi and with any other net/http handler.
func RateLimit(limiter Limiter, cfg RateLimitConfig, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.Enabled || (cfg.Skip != nil && cfg.Skip(r)) {
				next.ServeHTTP(w, r)
				return
			}
			decision, err := limiter.Allow(r.Context(), rateLimitKey(r, cfg))
			if err != nil {
				if log != nil {
					log.Error("middlewares: rate limit backend", "error", err)
				}
				if cfg.FailOpen {
					next.ServeHTTP(w, r)
					return
				}
				writeProblem(w, http.StatusServiceUnavailable, "rate limit unavailable")
				return
			}

			setRateLimitHeaders(w.Header().Set, decision)
			if !decision.Allowed {
				w.Header().Set("Retry-After", retryAfterSeconds(decision.RetryAfter))
				writeProblem(w, http.StatusTooManyRequests, "too many requests")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RateLimitHuma is the huma form, for api.UseMiddleware or
// huma.Operation.Middlewares.
func RateLimitHuma(api huma.API, limiter Limiter, cfg RateLimitConfig, log *slog.Logger) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		u := ctx.URL()
		r := &http.Request{
			Method:     ctx.Method(),
			URL:        &u,
			RemoteAddr: ctx.RemoteAddr(),
			Header:     http.Header{},
		}
		ctx.EachHeader(func(name, value string) { r.Header.Add(name, value) })
		r = r.WithContext(ctx.Context())
		if !cfg.Enabled || (cfg.Skip != nil && cfg.Skip(r)) {
			next(ctx)
			return
		}

		decision, err := limiter.Allow(ctx.Context(), humaRateLimitKey(ctx, r, cfg))
		if err != nil {
			if log != nil {
				log.Error("middlewares: rate limit backend", "error", err)
			}
			if cfg.FailOpen {
				next(ctx)
				return
			}
			_ = huma.WriteErr(api, ctx, http.StatusServiceUnavailable, "rate limit unavailable")
			return
		}

		setRateLimitHeaders(ctx.SetHeader, decision)
		if !decision.Allowed {
			ctx.SetHeader("Retry-After", retryAfterSeconds(decision.RetryAfter))
			_ = huma.WriteErr(api, ctx, http.StatusTooManyRequests, "too many requests")
			return
		}
		next(ctx)
	}
}

func setRateLimitHeaders(set func(string, string), d LimitDecision) {
	set("X-RateLimit-Limit", strconv.Itoa(d.Limit))
	set("X-RateLimit-Remaining", strconv.Itoa(d.Remaining))
	if !d.ResetAt.IsZero() {
		set("X-RateLimit-Reset", strconv.FormatInt(d.ResetAt.Unix(), 10))
	}
}

func retryAfterSeconds(d time.Duration) string {
	secs := int(math.Ceil(d.Seconds()))
	if secs < 1 {
		secs = 1
	}
	return strconv.Itoa(secs)
}

func rateLimitKey(r *http.Request, cfg RateLimitConfig) string {
	ip := clientIP(r, cfg.TrustProxy)
	route := ""
	if rc := chi.RouteContext(r.Context()); rc != nil {
		route = rc.RoutePattern()
	}
	return composeKey(cfg.KeyBy, r, ip, route)
}

func humaRateLimitKey(ctx huma.Context, r *http.Request, cfg RateLimitConfig) string {
	ip := clientIP(r, cfg.TrustProxy)
	route := ""
	if op := ctx.Operation(); op != nil {
		route = op.Method + " " + op.Path
	}
	return composeKey(cfg.KeyBy, r, ip, route)
}

func composeKey(keyBy string, r *http.Request, ip, route string) string {
	switch keyBy {
	case "user":
		if p, ok := auth.PrincipalFromContext(r.Context()); ok && p.UserID != "" {
			return "user:" + string(p.UserID)
		}
		return "ip:" + ip
	case "route":
		if route == "" {
			route = r.Method + " " + r.URL.Path
		}
		return "route:" + route
	case "ip+route":
		if route == "" {
			route = r.Method + " " + r.URL.Path
		}
		return ip + "|" + route
	default:
		return "ip:" + ip
	}
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			if first, _, ok := strings.Cut(xff, ","); ok {
				return strings.TrimSpace(first)
			}
			return strings.TrimSpace(xff)
		}
		if ip := strings.TrimSpace(r.Header.Get("X-Real-IP")); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func writeProblem(w http.ResponseWriter, status int, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"title":%q,"status":%d}`, title, status)
}

// Chain composes middlewares so the first argument is the outermost wrapper.
func Chain(middlewares ...func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(final http.Handler) http.Handler {
		for i := len(middlewares) - 1; i >= 0; i-- {
			final = middlewares[i](final)
		}
		return final
	}
}
