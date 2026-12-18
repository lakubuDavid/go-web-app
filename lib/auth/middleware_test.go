package auth

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
)

type fakeAuthenticator struct {
	cfg       Config
	principal Principal
	err       error
	lastToken string
	lastMode  string
}

func (f *fakeAuthenticator) AuthenticateAccessToken(_ context.Context, token string) (Principal, error) {
	f.lastToken, f.lastMode = token, "bearer"
	if f.err != nil {
		return Principal{}, f.err
	}
	return f.principal, nil
}

func (f *fakeAuthenticator) AuthenticateSession(_ context.Context, token string) (Principal, error) {
	f.lastToken, f.lastMode = token, "cookie"
	if f.err != nil {
		return Principal{}, f.err
	}
	return f.principal, nil
}

func (f *fakeAuthenticator) Config() Config { return f.cfg }

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestRequireAuthTransports(t *testing.T) {
	auth := &fakeAuthenticator{
		cfg:       DefaultConfig(),
		principal: Principal{UserID: "u1", Role: "user", SessionID: "s1"},
	}

	protected := RequireAuth(auth, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := PrincipalFromContext(r.Context())
		if !ok {
			t.Error("principal missing in handler context")
		}
		w.Header().Set("X-User", string(p.UserID))
		w.WriteHeader(http.StatusOK)
	}))

	t.Run("no credentials", func(t *testing.T) {
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("content type = %q", ct)
		}
	})

	t.Run("bearer", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer access-token")
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if auth.lastMode != "bearer" || auth.lastToken != "access-token" {
			t.Errorf("authenticator saw %s %q", auth.lastMode, auth.lastToken)
		}
		if rec.Header().Get("X-User") != "u1" {
			t.Errorf("X-User = %q", rec.Header().Get("X-User"))
		}
	})

	t.Run("cookie", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Cookie", "session=opaque-token")
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		if auth.lastMode != "cookie" || auth.lastToken != "opaque-token" {
			t.Errorf("authenticator saw %s %q", auth.lastMode, auth.lastToken)
		}
	})

	t.Run("disabled transport", func(t *testing.T) {
		disabled := *auth
		disabled.cfg.Transports = []string{TransportCookie}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Authorization", "Bearer access-token")
		RequireAuth(&disabled, discardLog())(http.NotFoundHandler()).ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401 when bearer is disabled", rec.Code)
		}
	})
}

func TestOptionalLetsAnonymousThrough(t *testing.T) {
	auth := &fakeAuthenticator{cfg: DefaultConfig(), err: ErrUnauthenticated}
	h := Optional(auth, discardLog())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := PrincipalFromContext(r.Context()); ok {
			t.Error("principal set for failed auth")
		}
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
}

func TestRequireRole(t *testing.T) {
	h := RequireRole("admin")(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name string
		ctx  context.Context
		want int
	}{
		{"anonymous", context.Background(), http.StatusUnauthorized},
		{"user", WithPrincipal(context.Background(), Principal{Role: "user"}), http.StatusForbidden},
		{"admin", WithPrincipal(context.Background(), Principal{Role: "admin"}), http.StatusOK},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil).WithContext(tc.ctx))
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}

type humaPingOutput struct {
	Body struct {
		User string `json:"user"`
	}
}

func TestHumaMiddleware(t *testing.T) {
	router := chi.NewRouter()
	api := humachi.New(router, huma.DefaultConfig("test", "0.0.0"))
	fake := &fakeAuthenticator{
		cfg:       DefaultConfig(),
		principal: Principal{UserID: "u9", Role: "admin"},
	}
	huma.Register(api, huma.Operation{
		OperationID: "ping",
		Method:      http.MethodGet,
		Path:        "/ping",
		Middlewares: huma.Middlewares{HumaMiddleware(api, fake, discardLog())},
	}, func(ctx context.Context, _ *struct{}) (*humaPingOutput, error) {
		p, err := RequirePrincipal(ctx)
		if err != nil {
			return nil, err
		}
		out := &humaPingOutput{}
		out.Body.User = string(p.UserID)
		return out, nil
	})

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/ping", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token: status = %d, want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Authorization", "Bearer tok")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("with token: status = %d, want 200; body=%s", rec.Code, rec.Body)
	}
	if got := rec.Body.String(); got == "" {
		t.Fatal("empty body")
	}
}
