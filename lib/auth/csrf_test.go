package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCSRFMiddleware(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Secret = strings.Repeat("s", 32)
	cfg.Argon2 = Argon2Config{Memory: 8 * 1024, Time: 1, Threads: 1, KeyLen: 32}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusNoContent)
	})
	h := CSRF(cfg)(next)

	// A safe request issues the readable double-submit cookie.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("GET: status = %d", rec.Code)
	}
	var csrfCookie *http.Cookie
	for _, c := range rec.Result().Cookies() {
		if c.Name == cfg.CSRFCookieName {
			csrfCookie = c
		}
	}
	if csrfCookie == nil || csrfCookie.HttpOnly || len(csrfCookie.Value) < 32 {
		t.Fatalf("csrf cookie not issued correctly: %+v", csrfCookie)
	}

	session := &http.Cookie{Name: cfg.CookieName, Value: "session-token"}
	post := func(cookie *http.Cookie, header, cookieCSRF string, authorization string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/cars", nil)
		if cookie != nil {
			req.AddCookie(cookie)
		}
		if cookieCSRF != "" {
			req.AddCookie(&http.Cookie{Name: cfg.CSRFCookieName, Value: cookieCSRF})
		}
		if header != "" {
			req.Header.Set(CSRFHeader, header)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	called = false
	if rec := post(session, "", "", ""); rec.Code != http.StatusForbidden || called {
		t.Errorf("cookie mutation without csrf: status=%d called=%v", rec.Code, called)
	}
	if rec := post(session, "wrong-token-with-enough-length-1234567890", csrfCookie.Value, ""); rec.Code != http.StatusForbidden {
		t.Errorf("cookie mutation with mismatched csrf: status=%d", rec.Code)
	}
	called = false
	if rec := post(session, csrfCookie.Value, csrfCookie.Value, ""); rec.Code != http.StatusNoContent || !called {
		t.Errorf("cookie mutation with csrf: status=%d called=%v", rec.Code, called)
	}
	called = false
	if rec := post(session, "", "", "Bearer token"); rec.Code != http.StatusNoContent || !called {
		t.Errorf("bearer mutation should skip csrf: status=%d called=%v", rec.Code, called)
	}
	called = false
	if rec := post(nil, "", "", ""); rec.Code != http.StatusNoContent || !called {
		t.Errorf("anonymous mutation without session should pass csrf: status=%d called=%v", rec.Code, called)
	}

	cfg.CSRFEnabled = false
	disabled := CSRF(cfg)(next)
	rec = httptest.NewRecorder()
	disabled.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/cars", nil))
	if rec.Code != http.StatusNoContent {
		t.Errorf("disabled csrf: status = %d", rec.Code)
	}
}

func TestCSRFRouteIssuesTokenWithoutMiddleware(t *testing.T) {
	svc, _ := newTestService(t)
	router := testRouter(t, svc)
	rec := doJSON(t, router, http.MethodGet, "/auth/csrf", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /auth/csrf: status=%d body=%s", rec.Code, rec.Body)
	}
	var body struct {
		CSRFToken string `json:"csrfToken"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	cookies := rec.Result().Cookies()
	if body.CSRFToken == "" || len(cookies) == 0 || cookies[0].Name != "csrf" || cookies[0].Value != body.CSRFToken {
		t.Fatalf("csrf response token=%q cookies=%v", body.CSRFToken, cookies)
	}
}

func TestCSRFConfigEnv(t *testing.T) {
	t.Setenv("AUTH_SECRET", strings.Repeat("s", 32))
	t.Setenv("AUTH_CSRF", "false")
	t.Setenv("AUTH_CSRF_COOKIE_NAME", "xsrf")
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.CSRFEnabled || cfg.CSRFCookieName != "xsrf" {
		t.Fatalf("csrf env config = %+v", cfg)
	}
	t.Setenv("AUTH_CSRF", "maybe")
	if _, err := ConfigFromEnv(); err == nil {
		t.Error("invalid AUTH_CSRF accepted")
	}
}
