package auth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

func testRouter(t *testing.T, svc *Service) chi.Router {
	t.Helper()
	router := chi.NewRouter()
	api := humachi.New(router, huma.DefaultConfig("test", "0.0.0"))
	RegisterRoutes(api, Deps{Service: svc, Log: discardLog()})
	return router
}

func doJSON(t *testing.T, router http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == "session" {
			return c
		}
	}
	t.Fatalf("no session cookie in response; headers=%v", rec.Header())
	return nil
}

func TestAuthRoutesEndToEnd(t *testing.T) {
	svc, _ := newTestService(t)
	router := testRouter(t, svc)

	signUp := doJSON(t, router, http.MethodPost, "/auth/sign-up",
		`{"email":"rita@example.com","name":"Rita","password":"correct horse battery staple"}`)
	if signUp.Code != http.StatusCreated {
		t.Fatalf("sign-up: status = %d, body = %s", signUp.Code, signUp.Body)
	}
	cookie := sessionCookie(t, signUp)
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Value == "" {
		t.Fatalf("unexpected cookie: %+v", cookie)
	}
	var body struct {
		User User `json:"user"`
	}
	if err := json.Unmarshal(signUp.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode sign-up body %s: %v", signUp.Body, err)
	}
	if body.User.Email != "rita@example.com" {
		t.Errorf("user email = %q", body.User.Email)
	}
	if strings.Contains(signUp.Body.String(), "passwordHash") || strings.Contains(signUp.Body.String(), "argon2") {
		t.Fatalf("sign-up body leaks credentials: %s", signUp.Body)
	}

	// The cookie authenticates the protected session endpoint.
	session := doJSON(t, router, http.MethodGet, "/auth/session", "", cookie)
	if session.Code != http.StatusOK {
		t.Fatalf("session: status = %d, body = %s", session.Code, session.Body)
	}
	if !strings.Contains(session.Body.String(), "rita@example.com") {
		t.Errorf("session body = %s", session.Body)
	}

	// Without it, the same endpoint is 401.
	if rec := doJSON(t, router, http.MethodGet, "/auth/session", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous session: status = %d, want 401", rec.Code)
	}

	// Wrong password is 401 and uses the same message as unknown email.
	wrong := doJSON(t, router, http.MethodPost, "/auth/sign-in", `{"email":"rita@example.com","password":"not the right password"}`)
	if wrong.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password: status = %d, body = %s", wrong.Code, wrong.Body)
	}

	// Bearer token endpoint for CLI clients.
	token := doJSON(t, router, http.MethodPost, "/auth/token",
		`{"email":"rita@example.com","password":"correct horse battery staple"}`)
	if token.Code != http.StatusOK {
		t.Fatalf("token: status = %d, body = %s", token.Code, token.Body)
	}
	var pair TokenPair
	if err := json.Unmarshal(token.Body.Bytes(), &pair); err != nil {
		t.Fatalf("decode token body: %v", err)
	}
	if pair.AccessToken == "" || pair.RefreshToken == "" || pair.ExpiresIn <= 0 {
		t.Fatalf("incomplete token pair: %+v", pair)
	}

	// JWT authenticates the session endpoint in bearer mode.
	req := httptest.NewRequest(http.MethodGet, "/auth/session", nil)
	req.Header.Set("Authorization", "Bearer "+pair.AccessToken)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("session with bearer: status = %d, body = %s", rec.Code, rec.Body)
	}

	// Refresh rotates once; replaying the old token fails.
	refresh := doJSON(t, router, http.MethodPost, "/auth/token/refresh", `{"refreshToken":"`+pair.RefreshToken+`"}`)
	if refresh.Code != http.StatusOK {
		t.Fatalf("refresh: status = %d, body = %s", refresh.Code, refresh.Body)
	}
	replay := doJSON(t, router, http.MethodPost, "/auth/token/refresh", `{"refreshToken":"`+pair.RefreshToken+`"}`)
	if replay.Code != http.StatusUnauthorized {
		t.Fatalf("replay: status = %d, want 401; body = %s", replay.Code, replay.Body)
	}

	// Sign-out clears the cookie and revokes the session.
	signOut := doJSON(t, router, http.MethodPost, "/auth/sign-out", "", cookie)
	if signOut.Code != http.StatusNoContent {
		t.Fatalf("sign-out: status = %d, body = %s", signOut.Code, signOut.Body)
	}
	cleared := sessionCookie(t, signOut)
	if cleared.MaxAge >= 0 {
		t.Errorf("clearing cookie MaxAge = %d, want < 0", cleared.MaxAge)
	}
	if rec := doJSON(t, router, http.MethodGet, "/auth/session", "", cookie); rec.Code != http.StatusUnauthorized {
		t.Fatalf("session after sign-out: status = %d, want 401", rec.Code)
	}
}

func TestAuthRoutesValidationAndConflict(t *testing.T) {
	svc, _ := newTestService(t)
	router := testRouter(t, svc)

	if rec := doJSON(t, router, http.MethodPost, "/auth/sign-up", `{"email":"x@example.com","password":"short"}`); rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("short password: status = %d, want 422; body = %s", rec.Code, rec.Body)
	}

	first := doJSON(t, router, http.MethodPost, "/auth/sign-up", `{"email":"sam@example.com","password":"correct horse battery staple"}`)
	if first.Code != http.StatusCreated {
		t.Fatalf("first sign-up: %d %s", first.Code, first.Body)
	}
	dup := doJSON(t, router, http.MethodPost, "/auth/sign-up", `{"email":"sam@example.com","password":"correct horse battery staple"}`)
	if dup.Code != http.StatusConflict {
		t.Fatalf("duplicate: status = %d, want 409; body = %s", dup.Code, dup.Body)
	}

	// forgot-password always answers 204, whether or not the account exists.
	for _, email := range []string{"sam@example.com", "nobody@example.com"} {
		rec := doJSON(t, router, http.MethodPost, "/auth/forgot-password", `{"email":"`+email+`"}`)
		if rec.Code != http.StatusNoContent {
			t.Fatalf("forgot-password(%s): status = %d, want 204", email, rec.Code)
		}
	}
}
