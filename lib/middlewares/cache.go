package middlewares

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

// CacheEntry is a stored response.
type CacheEntry struct {
	Status    int
	Header    http.Header
	Body      []byte
	ExpiresAt time.Time
}

// CacheStore is the backend contract. MemoryCache ships in-process; a Redis or
// memcached implementation only has to satisfy this interface.
type CacheStore interface {
	Get(ctx context.Context, key string) (CacheEntry, bool)
	Set(ctx context.Context, key string, entry CacheEntry, ttl time.Duration)
}

// CacheConfig configures the response cache middleware.
type CacheConfig struct {
	Enabled bool
	TTL     time.Duration
	// MaxEntries bounds MemoryCache.
	MaxEntries int
	// Methods are the HTTP methods eligible for caching.
	Methods []string
	// KeyBy is "path" (shared across callers) or "path+user" (per principal).
	KeyBy string
	// Vary lists request headers included in the key.
	Vary []string
	// MaxBodyBytes skips responses larger than this. Streaming responses are
	// never cached.
	MaxBodyBytes int64
	Skip         func(*http.Request) bool
}

// DefaultCacheConfig returns disabled caching: a boilerplate cannot guess
// which routes are safe to cache.
func DefaultCacheConfig() CacheConfig {
	return CacheConfig{
		Enabled:      false,
		TTL:          30 * time.Second,
		MaxEntries:   1000,
		Methods:      []string{http.MethodGet, http.MethodHead},
		KeyBy:        "path",
		MaxBodyBytes: 1 << 20,
	}
}

// CacheConfigFromEnv overlays CACHE_* variables.
func CacheConfigFromEnv() (CacheConfig, error) {
	cfg := DefaultCacheConfig()
	var err error

	if v := os.Getenv("CACHE_ENABLED"); v != "" {
		if cfg.Enabled, err = strconv.ParseBool(v); err != nil {
			return CacheConfig{}, fmt.Errorf("CACHE_ENABLED: %w", err)
		}
	}
	if v := os.Getenv("CACHE_TTL"); v != "" {
		if cfg.TTL, err = time.ParseDuration(v); err != nil {
			return CacheConfig{}, fmt.Errorf("CACHE_TTL: %w", err)
		}
	}
	if v := os.Getenv("CACHE_MAX_ENTRIES"); v != "" {
		if cfg.MaxEntries, err = strconv.Atoi(v); err != nil {
			return CacheConfig{}, fmt.Errorf("CACHE_MAX_ENTRIES: %w", err)
		}
	}
	if v := os.Getenv("CACHE_KEY"); v != "" {
		cfg.KeyBy = v
	}
	if v := os.Getenv("CACHE_METHODS"); v != "" {
		cfg.Methods = make([]string, 0, 2)
		for _, m := range splitEnvList(v) {
			cfg.Methods = append(cfg.Methods, strings.ToUpper(m))
		}
	}
	if v := os.Getenv("CACHE_VARY"); v != "" {
		cfg.Vary = splitEnvList(v)
	}
	if v := os.Getenv("CACHE_MAX_BODY_BYTES"); v != "" {
		if cfg.MaxBodyBytes, err = strconv.ParseInt(v, 10, 64); err != nil {
			return CacheConfig{}, fmt.Errorf("CACHE_MAX_BODY_BYTES: %w", err)
		}
	}
	return cfg, nil
}

// Validate rejects unusable configurations.
func (c CacheConfig) Validate() error {
	if c.TTL <= 0 {
		return errors.New("middlewares: cache ttl must be positive")
	}
	if c.MaxEntries <= 0 {
		return errors.New("middlewares: cache max entries must be positive")
	}
	if c.MaxBodyBytes <= 0 {
		return errors.New("middlewares: cache max body bytes must be positive")
	}
	if len(c.Methods) == 0 {
		return errors.New("middlewares: cache methods cannot be empty")
	}
	for _, m := range c.Methods {
		switch m {
		case http.MethodGet, http.MethodHead:
		default:
			return fmt.Errorf("middlewares: cache only supports GET and HEAD, got %q", m)
		}
	}
	switch c.KeyBy {
	case "", "path", "path+user":
	default:
		return fmt.Errorf("middlewares: unknown cache key %q", c.KeyBy)
	}
	return nil
}

type cacheOption func(*MemoryCache)

// WithCacheClock replaces time.Now, for tests.
func WithCacheClock(now func() time.Time) cacheOption {
	return func(c *MemoryCache) { c.now = now }
}

// MemoryCache is a bounded in-process CacheStore. When full it evicts the entries
// closest to expiry.
type MemoryCache struct {
	mu      sync.Mutex
	now     func() time.Time
	entries map[string]CacheEntry
	max     int
}

// NewMemoryCache builds a cache holding at most maxEntries responses.
func NewMemoryCache(maxEntries int, opts ...cacheOption) *MemoryCache {
	if maxEntries <= 0 {
		maxEntries = 1000
	}
	c := &MemoryCache{
		now:     time.Now,
		entries: map[string]CacheEntry{},
		max:     maxEntries,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// Get implements CacheStore.
func (c *MemoryCache) Get(_ context.Context, key string) (CacheEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok {
		return CacheEntry{}, false
	}
	if !c.now().Before(entry.ExpiresAt) {
		delete(c.entries, key)
		return CacheEntry{}, false
	}
	return entry, true
}

// Set implements CacheStore.
func (c *MemoryCache) Set(_ context.Context, key string, entry CacheEntry, ttl time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.now()
	entry.ExpiresAt = now.Add(ttl)

	if _, exists := c.entries[key]; !exists {
		c.evictLocked(now)
	}
	c.entries[key] = entry
}

// Len reports the number of stored entries, including expired ones not yet
// evicted.
func (c *MemoryCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.entries)
}

func (c *MemoryCache) evictLocked(now time.Time) {
	for k, e := range c.entries {
		if !now.Before(e.ExpiresAt) {
			delete(c.entries, k)
		}
	}
	for len(c.entries) >= c.max {
		var oldestKey string
		var oldest time.Time
		for k, e := range c.entries {
			if oldestKey == "" || e.ExpiresAt.Before(oldest) {
				oldestKey, oldest = k, e.ExpiresAt
			}
		}
		delete(c.entries, oldestKey)
	}
}

// Cache stores successful GET-like responses. It is opt-in: enabled through
// config, applied to chosen routes or groups, and skipped automatically for
// authenticated requests unless KeyBy is path+user.
func Cache(c CacheStore, cfg CacheConfig, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.Enabled || !cfg.cacheableRequest(r) {
				next.ServeHTTP(w, r)
				return
			}

			key := cacheKey(r, cfg)
			if entry, ok := c.Get(r.Context(), key); ok {
				for k, vv := range entry.Header {
					w.Header()[k] = append([]string(nil), vv...)
				}
				w.Header().Set("X-Cache", "HIT")
				w.WriteHeader(entry.Status)
				_, _ = w.Write(entry.Body)
				return
			}

			cw := &cacheWriter{ResponseWriter: w, max: cfg.MaxBodyBytes}
			next.ServeHTTP(cw, r)
			if cw.overflow {
				return
			}
			if !cw.wroteHeader {
				cw.WriteHeader(http.StatusOK)
			}

			header := cw.header
			body := cw.buf.Bytes()
			if cw.storable() {
				stored := CacheEntry{Status: cw.status, Header: cacheableHeaders(header), Body: append([]byte(nil), body...)}
				c.Set(r.Context(), key, stored, cfg.TTL)
			}

			for k, vv := range header {
				w.Header()[k] = vv
			}
			w.Header().Set("X-Cache", "MISS")
			w.WriteHeader(cw.status)
			_, _ = w.Write(body)
		})
	}
}

func (c CacheConfig) cacheableRequest(r *http.Request) bool {
	if c.Skip != nil && c.Skip(r) {
		return false
	}
	methodOK := false
	for _, m := range c.Methods {
		if r.Method == m {
			methodOK = true
			break
		}
	}
	if !methodOK {
		return false
	}
	if strings.Contains(strings.ToLower(r.Header.Get("Cache-Control")), "no-store") {
		return false
	}
	// A per-user cache entry without a resolved principal would collapse into
	// one shared key, so leave it uncached until auth middleware has run.
	if c.KeyBy == "path+user" {
		if _, ok := auth.PrincipalFromContext(r.Context()); !ok {
			return false
		}
	}
	// Authenticated requests skip the shared cache unless the key includes
	// the principal, otherwise one user's response would be served to another.
	// Cookie sessions are the default transport, so both the header and an
	// already-resolved principal must bypass shared entries.
	if c.KeyBy != "path+user" {
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			return false
		}
		if _, ok := auth.PrincipalFromContext(r.Context()); ok {
			return false
		}
	}
	return true
}

func cacheKey(r *http.Request, cfg CacheConfig) string {
	var b strings.Builder
	b.WriteString(r.Method)
	b.WriteByte('|')
	b.WriteString(r.URL.Path)
	if r.URL.RawQuery != "" {
		b.WriteByte('?')
		b.WriteString(r.URL.RawQuery)
	}
	for _, h := range cfg.Vary {
		b.WriteByte('|')
		b.WriteString(h)
		b.WriteByte('=')
		b.WriteString(r.Header.Get(h))
	}
	if cfg.KeyBy == "path+user" {
		if p, ok := auth.PrincipalFromContext(r.Context()); ok {
			b.WriteString("|u=")
			b.WriteString(string(p.UserID))
		}
	}
	return b.String()
}

func cacheableHeaders(h http.Header) http.Header {
	out := make(http.Header, len(h))
	for k, vv := range h {
		switch http.CanonicalHeaderKey(k) {
		case "Set-Cookie", "X-Cache", "Connection", "Keep-Alive", "Transfer-Encoding", "Trailer", "Upgrade":
			continue
		}
		out[k] = append([]string(nil), vv...)
	}
	return out
}

func noStoreResponse(h http.Header) bool {
	cc := strings.ToLower(h.Get("Cache-Control"))
	return strings.Contains(cc, "no-store") || strings.Contains(cc, "private")
}

// cacheWriter buffers a response. If it grows past max, or the handler
// flushes, it switches to streaming straight to the client and marks the
// response uncacheable.
type cacheWriter struct {
	http.ResponseWriter

	status      int
	header      http.Header
	buf         bytes.Buffer
	max         int64
	overflow    bool
	flushed     bool
	wroteHeader bool
}

func (w *cacheWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
	w.header = w.Header().Clone()
}

func (w *cacheWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if w.overflow {
		return w.ResponseWriter.Write(p)
	}
	if int64(w.buf.Len()+len(p)) > w.max {
		w.startStreaming()
		return w.ResponseWriter.Write(p)
	}
	return w.buf.Write(p)
}

func (w *cacheWriter) Flush() {
	w.flushed = true
	w.startStreaming()
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *cacheWriter) startStreaming() {
	if w.overflow {
		return
	}
	w.overflow = true
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	w.ResponseWriter.WriteHeader(w.status)
	if w.buf.Len() > 0 {
		_, _ = w.ResponseWriter.Write(w.buf.Bytes())
		w.buf.Reset()
	}
}

func (w *cacheWriter) storable() bool {
	if w.flushed || w.status != http.StatusOK {
		return false
	}
	if w.header.Get("Set-Cookie") != "" {
		return false
	}
	return !noStoreResponse(w.header)
}

func splitEnvList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
