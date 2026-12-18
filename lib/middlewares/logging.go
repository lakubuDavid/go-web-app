package middlewares

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"runtime/debug"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

const requestIDHeader = "X-Request-ID"

type requestIDKey struct{}

// RequestIDFromContext returns the request ID attached by RequestID or
// RequestLog, or "" when none was assigned.
func RequestIDFromContext(ctx context.Context) string {
	if id, ok := ctx.Value(requestIDKey{}).(string); ok {
		return id
	}
	return ""
}

// LoggingConfig configures the request logger.
type LoggingConfig struct {
	Enabled    bool
	TrustProxy bool
	Skip       func(*http.Request) bool
}

// DefaultLoggingConfig logs every request at info, warn for 4xx and error for
// 5xx.
func DefaultLoggingConfig() LoggingConfig {
	return LoggingConfig{Enabled: true}
}

// LoggingConfigFromEnv overlays LOGGING_* variables.
func LoggingConfigFromEnv() (LoggingConfig, error) {
	cfg := DefaultLoggingConfig()
	if v := os.Getenv("LOGGING_ENABLED"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return LoggingConfig{}, fmt.Errorf("LOGGING_ENABLED: %w", err)
		}
		cfg.Enabled = b
	}
	if v := os.Getenv("LOGGING_TRUST_PROXY"); v != "" {
		b, err := strconv.ParseBool(v)
		if err != nil {
			return LoggingConfig{}, fmt.Errorf("LOGGING_TRUST_PROXY: %w", err)
		}
		cfg.TrustProxy = b
	}
	return cfg, nil
}

// RequestID reuses an incoming X-Request-ID or generates one, then exposes it
// on the request context and response header.
func RequestID() func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := strings.TrimSpace(r.Header.Get(requestIDHeader))
			if id == "" {
				id = uuid.NewString()
			}
			r.Header.Set(requestIDHeader, id)
			w.Header().Set(requestIDHeader, id)
			next.ServeHTTP(w, r.WithContext(withRequestID(r.Context(), id)))
		})
	}
}

func withRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestLog logs one structured line per request. It assigns a request ID
// itself when RequestID did not run earlier.
func RequestLog(cfg LoggingConfig, log *slog.Logger) func(http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !cfg.Enabled || (cfg.Skip != nil && cfg.Skip(r)) {
				next.ServeHTTP(w, r)
				return
			}

			id := RequestIDFromContext(r.Context())
			if id == "" {
				id = strings.TrimSpace(r.Header.Get(requestIDHeader))
				if id == "" {
					id = uuid.NewString()
				}
				r.Header.Set(requestIDHeader, id)
				w.Header().Set(requestIDHeader, id)
				r = r.WithContext(withRequestID(r.Context(), id))
			}

			ctx, captured := auth.CapturePrincipal(r.Context())
			r = r.WithContext(ctx)

			sw := &statusWriter{ResponseWriter: w, started: time.Now()}
			next.ServeHTTP(sw, r)
			if !sw.wroteHeader {
				sw.status = http.StatusOK
			}

			attrs := []any{
				"request_id", id,
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"bytes", sw.bytes,
				"duration_ms", time.Since(sw.started).Milliseconds(),
				"ip", clientIP(r, cfg.TrustProxy),
			}
			if p, ok := captured(); ok {
				attrs = append(attrs, "user_id", string(p.UserID))
			}
			switch {
			case sw.status >= 500:
				log.Error("http request", attrs...)
			case sw.status >= 400:
				log.Warn("http request", attrs...)
			default:
				log.Info("http request", attrs...)
			}
		})
	}
}

// Recover converts a handler panic into a logged 500 response instead of
// tearing down the connection.
func Recover(log *slog.Logger) func(http.Handler) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if err, ok := rec.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(rec)
				}
				log.Error("http handler panic",
					"request_id", RequestIDFromContext(r.Context()),
					"method", r.Method,
					"path", r.URL.Path,
					"panic", fmt.Sprint(rec),
					"stack", string(debug.Stack()),
				)
				writeProblem(w, http.StatusInternalServerError, "internal server error")
			}()
			next.ServeHTTP(w, r)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
	started     time.Time
}

func (w *statusWriter) WriteHeader(code int) {
	if w.wroteHeader {
		return
	}
	w.wroteHeader = true
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	n, err := w.ResponseWriter.Write(p)
	w.bytes += int64(n)
	return n, err
}

// Unwrap lets http.ResponseController reach Flush and Hijack through the logs.
func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
