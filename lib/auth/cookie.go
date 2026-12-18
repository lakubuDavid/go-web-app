package auth

import (
	"net/http"
	"strings"
	"time"
)

// SessionCookieHeader renders the Set-Cookie value that stores the opaque
// session token. The token is HttpOnly, so browser scripts cannot read it.
func (c Config) SessionCookieHeader(token string, expires time.Time) string {
	cookie := &http.Cookie{
		Name:     c.CookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires.UTC(),
		MaxAge:   int(c.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   c.CookieSecure,
		SameSite: c.CookieSameSite,
	}
	return cookie.String()
}

// ClearCookieHeader renders the Set-Cookie value that deletes the session
// cookie. Path and attributes must match the original or browsers keep it.
func (c Config) ClearCookieHeader() string {
	cookie := &http.Cookie{
		Name:     c.CookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0).UTC(),
		HttpOnly: true,
		Secure:   c.CookieSecure,
		SameSite: c.CookieSameSite,
	}
	return cookie.String()
}

// SessionTokenFromCookie extracts the session token from a Cookie header.
func (c Config) SessionTokenFromCookie(header string) (string, bool) {
	if header == "" {
		return "", false
	}
	r := &http.Request{Header: http.Header{"Cookie": []string{header}}}
	cookie, err := r.Cookie(c.CookieName)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

// BearerToken extracts a bearer token from an Authorization header.
func BearerToken(header string) (string, bool) {
	const prefix = "Bearer "
	if len(header) <= len(prefix) || !strings.EqualFold(header[:len(prefix)], prefix) {
		return "", false
	}
	token := strings.TrimSpace(header[len(prefix):])
	return token, token != ""
}
