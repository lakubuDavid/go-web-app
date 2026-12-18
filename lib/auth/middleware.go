package auth

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/danielgtaylor/huma/v2"
)

// Authenticator is the slice of Service the middleware needs. Keeping it an
// interface lets tests drive the guard without a database.
type Authenticator interface {
	AuthenticateAccessToken(ctx context.Context, token string) (Principal, error)
	AuthenticateSession(ctx context.Context, token string) (Principal, error)
	Config() Config
}

type principalKey struct{}

type principalCaptureKey struct{}

type principalCapture struct {
	mu        sync.RWMutex
	parent    *principalCapture
	principal Principal
	captured  bool
}

// WithPrincipal stores the caller identity on the context.
func WithPrincipal(ctx context.Context, p Principal) context.Context {
	recordPrincipal(ctx, p)
	return context.WithValue(ctx, principalKey{}, p)
}

// CapturePrincipal installs a slot that WithPrincipal updates, so outer
// middleware can read the identity resolved by an inner auth middleware after
// the handler returns. Nested captures all receive the principal.
func CapturePrincipal(ctx context.Context) (context.Context, func() (Principal, bool)) {
	parent, _ := ctx.Value(principalCaptureKey{}).(*principalCapture)
	slot := &principalCapture{parent: parent}
	ctx = context.WithValue(ctx, principalCaptureKey{}, slot)
	return ctx, func() (Principal, bool) {
		slot.mu.RLock()
		defer slot.mu.RUnlock()
		return slot.principal, slot.captured
	}
}

func recordPrincipal(ctx context.Context, p Principal) {
	slot, _ := ctx.Value(principalCaptureKey{}).(*principalCapture)
	for s := slot; s != nil; s = s.parent {
		s.mu.Lock()
		s.principal = p
		s.captured = true
		s.mu.Unlock()
	}
}

// PrincipalFromContext returns the caller identity set by the middleware.
func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	if p, ok := ctx.Value(principalKey{}).(Principal); ok {
		return p, true
	}
	if slot, ok := ctx.Value(principalCaptureKey{}).(*principalCapture); ok {
		slot.mu.RLock()
		defer slot.mu.RUnlock()
		if slot.captured {
			return slot.principal, true
		}
	}
	return Principal{}, false
}

// RequirePrincipal returns the caller identity or ErrUnauthenticated.
func RequirePrincipal(ctx context.Context) (Principal, error) {
	p, ok := PrincipalFromContext(ctx)
	if !ok {
		return Principal{}, ErrUnauthenticated
	}
	return p, nil
}

// authenticate tries the bearer transport first, then the session cookie.
func authenticate(ctx context.Context, a Authenticator, authorization, cookieHeader string) (Principal, error) {
	cfg := a.Config()
	if token, ok := BearerToken(authorization); ok && cfg.BearerEnabled() {
		return a.AuthenticateAccessToken(ctx, token)
	}
	if token, ok := cfg.SessionTokenFromCookie(cookieHeader); ok && cfg.CookieEnabled() {
		return a.AuthenticateSession(ctx, token)
	}
	return Principal{}, ErrUnauthenticated
}

// RequireAuth rejects unauthenticated requests with 401. It is a plain chi
// middleware, so it also composes with any net/http router.
func RequireAuth(a Authenticator, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := authenticate(r.Context(), a, r.Header.Get("Authorization"), r.Header.Get("Cookie"))
			if err != nil {
				if err != ErrUnauthenticated {
					logError(log, "auth: authenticate", err)
				}
				writeUnauthorized(w)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// Optional attaches the caller identity when present and lets anonymous
// requests through.
func Optional(a Authenticator, log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, err := authenticate(r.Context(), a, r.Header.Get("Authorization"), r.Header.Get("Cookie"))
			if err != nil {
				if err != ErrUnauthenticated {
					logError(log, "auth: authenticate", err)
				}
				next.ServeHTTP(w, r)
				return
			}
			next.ServeHTTP(w, r.WithContext(WithPrincipal(r.Context(), p)))
		})
	}
}

// RequireRole allows only the given roles. It assumes RequireAuth or Optional
// ran first.
func RequireRole(roles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				writeUnauthorized(w)
				return
			}
			if !p.HasRole(roles...) {
				writeForbidden(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// HumaMiddleware is the huma form of RequireAuth, for api.UseMiddleware and
// huma.Operation.Middlewares.
func HumaMiddleware(api huma.API, a Authenticator, log *slog.Logger) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		p, err := authenticate(ctx.Context(), a, ctx.Header("Authorization"), ctx.Header("Cookie"))
		if err != nil {
			if err != ErrUnauthenticated {
				logError(log, "auth: authenticate", err)
			}
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
			return
		}
		recordPrincipal(ctx.Context(), p)
		next(huma.WithValue(ctx, principalKey{}, p))
	}
}

// HumaOptional attaches the identity when present and lets the request through
// otherwise.
func HumaOptional(api huma.API, a Authenticator, log *slog.Logger) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		p, err := authenticate(ctx.Context(), a, ctx.Header("Authorization"), ctx.Header("Cookie"))
		if err != nil {
			if err != ErrUnauthenticated {
				logError(log, "auth: authenticate", err)
			}
			next(ctx)
			return
		}
		recordPrincipal(ctx.Context(), p)
		next(huma.WithValue(ctx, principalKey{}, p))
	}
}

// HumaRequireRole is the huma form of RequireRole.
func HumaRequireRole(api huma.API, roles ...string) func(huma.Context, func(huma.Context)) {
	return func(ctx huma.Context, next func(huma.Context)) {
		p, ok := PrincipalFromContext(ctx.Context())
		if !ok {
			_ = huma.WriteErr(api, ctx, http.StatusUnauthorized, "unauthorized")
			return
		}
		if !p.HasRole(roles...) {
			_ = huma.WriteErr(api, ctx, http.StatusForbidden, "forbidden")
			return
		}
		next(ctx)
	}
}

func writeUnauthorized(w http.ResponseWriter) {
	writeProblem(w, http.StatusUnauthorized, "unauthorized")
}

func writeForbidden(w http.ResponseWriter) {
	writeProblem(w, http.StatusForbidden, "forbidden")
}

func writeProblem(w http.ResponseWriter, status int, title string) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"title":%q,"status":%d}`, title, status)
}

func logError(log *slog.Logger, msg string, err error) {
	if log == nil {
		log = slog.Default()
	}
	log.Error(msg, "error", err)
}
