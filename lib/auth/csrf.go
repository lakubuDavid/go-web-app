package auth

import (
	"context"
	"crypto/subtle"
	"net/http"
	"time"
)

// CSRFHeader is the request header that must echo the CSRF cookie token on
// cookie-session mutations.
const CSRFHeader = "X-CSRF-Token"

type csrfTokenKey struct{}

// CSRFTokenFromContext returns the token ensured by CSRF middleware or issued
// by the /auth/csrf route.
func CSRFTokenFromContext(ctx context.Context) string {
	token, _ := ctx.Value(csrfTokenKey{}).(string)
	return token
}

// CSRFCookieHeader renders the readable (not HttpOnly) double-submit cookie.
func (c Config) CSRFCookieHeader(token string, now time.Time) string {
	cookie := &http.Cookie{
		Name:     c.CSRFCookieName,
		Value:    token,
		Path:     "/",
		Expires:  now.Add(c.SessionTTL).UTC(),
		MaxAge:   int(c.SessionTTL.Seconds()),
		HttpOnly: false,
		Secure:   c.CookieSecure,
		SameSite: c.CookieSameSite,
	}
	return cookie.String()
}

// CSRF protects cookie-authenticated mutations with a double-submit token.
// Safe methods receive a CSRF cookie when missing; bearer requests and
// requests without a session cookie are left to the auth middleware.
func CSRF(cfg Config) func(http.Handler) http.Handler {
	if !cfg.CSRFEnabled {
		return func(next http.Handler) http.Handler { return next }
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := csrfCookieToken(cfg, r)
			if !ok {
				var err error
				token, err = NewOpaqueToken()
				if err != nil {
					writeProblem(w, http.StatusInternalServerError, "internal server error")
					return
				}
				if isSafeMethod(r.Method) {
					w.Header().Add("Set-Cookie", cfg.CSRFCookieHeader(token, time.Now()))
				}
			}
			r = r.WithContext(context.WithValue(r.Context(), csrfTokenKey{}, token))

			if isSafeMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}
			if _, ok := BearerToken(r.Header.Get("Authorization")); ok && cfg.BearerEnabled() {
				next.ServeHTTP(w, r)
				return
			}
			if !cfg.CookieEnabled() {
				next.ServeHTTP(w, r)
				return
			}
			if _, ok := cfg.SessionTokenFromCookie(r.Header.Get("Cookie")); !ok {
				next.ServeHTTP(w, r)
				return
			}
			got := r.Header.Get(CSRFHeader)
			if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
				writeProblem(w, http.StatusForbidden, "invalid csrf token")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func csrfCookieToken(cfg Config, r *http.Request) (string, bool) {
	cookie, err := r.Cookie(cfg.CSRFCookieName)
	if err != nil || len(cookie.Value) < 32 {
		return "", false
	}
	return cookie.Value, true
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	default:
		return false
	}
}
