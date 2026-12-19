package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// Deps is what route registration needs. Passing it explicitly keeps this
// package free of any dependency on the application shell.
type Deps struct {
	Service *Service
	Log     *slog.Logger
}

type userResponse struct {
	User User `json:"user"`
}

type csrfResponse struct {
	SetCookie []string `header:"Set-Cookie"`
	Body      struct {
		CSRFToken string `json:"csrfToken"`
	}
}

// RegisterRoutes mounts the auth operations on the huma API. Every route is
// public except the ones that read the caller identity, which carry the huma
// middleware inline.
func RegisterRoutes(api huma.API, deps Deps) {
	svc := deps.Service
	cfg := svc.Config()

	if cfg.CSRFEnabled {
		huma.Register(api, huma.Operation{
			OperationID: "csrf-token",
			Method:      http.MethodGet,
			Path:        "/auth/csrf",
			Summary:     "Return the CSRF token for cookie-authenticated mutations",
			Tags:        []string{"auth"},
		}, func(ctx context.Context, _ *struct{}) (*csrfResponse, error) {
			token := CSRFTokenFromContext(ctx)
			out := &csrfResponse{}
			if token == "" {
				var err error
				token, err = NewOpaqueToken()
				if err != nil {
					return nil, deps.problem(err)
				}
				out.SetCookie = []string{cfg.CSRFCookieHeader(token, time.Now())}
			}
			out.Body.CSRFToken = token
			return out, nil
		})
	}

	huma.Register(api, huma.Operation{
		OperationID:   "sign-up",
		Method:        http.MethodPost,
		Path:          "/auth/sign-up",
		Summary:       "Register a user",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusConflict, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *signUpRequest) (*signUpResponse, error) {
		result, err := svc.SignUp(ctx, SignUpInput{
			Email:     in.Body.Email,
			Name:      in.Body.Name,
			Password:  in.Body.Password,
			UserAgent: in.UserAgent,
		})
		if err != nil {
			return nil, deps.problem(err)
		}
		out := &signUpResponse{Body: userResponse{User: result.User}}
		if result.Tokens.RefreshToken != "" && cfg.CookieEnabled() {
			out.SetCookie = []string{cfg.SessionCookieHeader(result.Tokens.RefreshToken, result.Session.ExpiresAt)}
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "sign-in",
		Method:      http.MethodPost,
		Path:        "/auth/sign-in",
		Summary:     "Sign in with email and password, sets the session cookie",
		Tags:        []string{"auth"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests},
	}, func(ctx context.Context, in *signInRequest) (*signInResponse, error) {
		result, err := svc.SignIn(ctx, SignInInput{
			Email:     in.Body.Email,
			Password:  in.Body.Password,
			UserAgent: in.UserAgent,
		})
		if err != nil {
			return nil, deps.problem(err)
		}
		out := &signInResponse{Body: userResponse{User: result.User}}
		if cfg.CookieEnabled() {
			out.SetCookie = []string{cfg.SessionCookieHeader(result.Tokens.RefreshToken, result.Session.ExpiresAt)}
		}
		return out, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "issue-token",
		Method:      http.MethodPost,
		Path:        "/auth/token",
		Summary:     "Issue an access and refresh token pair for API clients",
		Tags:        []string{"auth"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusTooManyRequests},
	}, func(ctx context.Context, in *tokenRequest) (*tokenResponse, error) {
		result, err := svc.SignIn(ctx, SignInInput{
			Email:     in.Body.Email,
			Password:  in.Body.Password,
			UserAgent: in.UserAgent,
		})
		if err != nil {
			return nil, deps.problem(err)
		}
		return &tokenResponse{Body: result.Tokens}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "refresh-token",
		Method:      http.MethodPost,
		Path:        "/auth/token/refresh",
		Summary:     "Rotate a refresh token",
		Tags:        []string{"auth"},
		Errors:      []int{http.StatusUnauthorized},
	}, func(ctx context.Context, in *refreshRequest) (*tokenResponse, error) {
		tokens, err := svc.Refresh(ctx, in.Body.RefreshToken)
		if err != nil {
			return nil, deps.problem(err)
		}
		return &tokenResponse{Body: tokens}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "sign-out",
		Method:        http.MethodPost,
		Path:          "/auth/sign-out",
		Summary:       "Revoke the current session and clear the cookie",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *signOutRequest) (*signOutResponse, error) {
		if p, err := authenticate(ctx, svc, in.Authorization, in.Cookie); err == nil {
			if err := svc.SignOut(ctx, p.SessionID); err != nil {
				deps.Log.Error("auth: sign out", "session_id", p.SessionID, "error", err)
			}
		}
		return &signOutResponse{SetCookie: []string{cfg.ClearCookieHeader()}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-session",
		Method:      http.MethodGet,
		Path:        "/auth/session",
		Summary:     "Return the authenticated user",
		Tags:        []string{"auth"},
		Errors:      []int{http.StatusUnauthorized},
		Middlewares: huma.Middlewares{HumaMiddleware(api, svc, deps.Log)},
	}, func(ctx context.Context, _ *struct{}) (*sessionResponse, error) {
		p, err := RequirePrincipal(ctx)
		if err != nil {
			return nil, deps.problem(err)
		}
		user, err := svc.User(ctx, p.UserID)
		if err != nil {
			return nil, deps.problem(err)
		}
		return &sessionResponse{Body: userResponse{User: user}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "verify-email",
		Method:        http.MethodPost,
		Path:          "/auth/verify-email",
		Summary:       "Consume an email verification token",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusBadRequest},
	}, func(ctx context.Context, in *verifyEmailRequest) (*struct{}, error) {
		if err := svc.VerifyEmail(ctx, in.Body.Token); err != nil {
			return nil, deps.problem(err)
		}
		return &struct{}{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "resend-verification",
		Method:        http.MethodPost,
		Path:          "/auth/resend-verification",
		Summary:       "Send a new verification email",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized},
		Middlewares:   huma.Middlewares{HumaMiddleware(api, svc, deps.Log)},
	}, func(ctx context.Context, _ *struct{}) (*struct{}, error) {
		p, err := RequirePrincipal(ctx)
		if err != nil {
			return nil, deps.problem(err)
		}
		if err := svc.ResendVerification(ctx, p.UserID); err != nil {
			return nil, deps.problem(err)
		}
		return &struct{}{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "forgot-password",
		Method:        http.MethodPost,
		Path:          "/auth/forgot-password",
		Summary:       "Send a password reset email",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *forgotPasswordRequest) (*struct{}, error) {
		if err := svc.ForgotPassword(ctx, in.Body.Email); err != nil {
			return nil, deps.problem(err)
		}
		return &struct{}{}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "reset-password",
		Method:        http.MethodPost,
		Path:          "/auth/reset-password",
		Summary:       "Consume a reset token and set a new password",
		Tags:          []string{"auth"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusBadRequest, http.StatusUnprocessableEntity},
	}, func(ctx context.Context, in *resetPasswordRequest) (*struct{}, error) {
		if err := svc.ResetPassword(ctx, in.Body.Token, in.Body.Password); err != nil {
			return nil, deps.problem(err)
		}
		return &struct{}{}, nil
	})
}

// problem maps domain errors to huma errors. Unknown errors are logged and
// reported as a generic 500 so internal details never leak.
func (d Deps) problem(err error) error {
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		return huma.Error401Unauthorized("invalid email or password")
	case errors.Is(err, ErrAccountLocked):
		return huma.Error429TooManyRequests("account temporarily locked, try again later")
	case errors.Is(err, ErrEmailTaken):
		return huma.Error409Conflict("email already registered")
	case errors.Is(err, ErrEmailNotVerified):
		return huma.Error403Forbidden("email not verified")
	case errors.Is(err, ErrInvalidEmail):
		return huma.Error422UnprocessableEntity("invalid email address")
	case errors.Is(err, ErrPasswordTooShort):
		return huma.Error422UnprocessableEntity("password too short")
	case errors.Is(err, ErrPasswordTooLong):
		return huma.Error422UnprocessableEntity("password too long")
	case errors.Is(err, ErrInvalidToken):
		return huma.Error400BadRequest("invalid token")
	case errors.Is(err, ErrTokenExpired):
		return huma.Error400BadRequest("token expired")
	case errors.Is(err, ErrTokenUsed):
		return huma.Error400BadRequest("token already used")
	case errors.Is(err, ErrSessionExpired):
		return huma.Error401Unauthorized("session expired")
	case errors.Is(err, ErrSessionRevoked):
		return huma.Error401Unauthorized("session revoked")
	case errors.Is(err, ErrUnauthenticated):
		return huma.Error401Unauthorized("unauthorized")
	default:
		logError(d.Log, "auth: request failed", err)
		return huma.Error500InternalServerError("internal error")
	}
}

type signUpRequest struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Email    string `json:"email" required:"true" format:"email" doc:"Email address"`
		Name     string `json:"name" required:"false" maxLength:"100" doc:"Display name"`
		Password string `json:"password" required:"true" minLength:"8" doc:"Password"`
	}
}

type signUpResponse struct {
	SetCookie []string `header:"Set-Cookie"`
	Body      userResponse
}

type signInRequest struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Email    string `json:"email" required:"true" format:"email" doc:"Email address"`
		Password string `json:"password" required:"true" doc:"Password"`
	}
}

type signInResponse struct {
	SetCookie []string `header:"Set-Cookie"`
	Body      userResponse
}

type tokenRequest struct {
	UserAgent string `header:"User-Agent"`
	Body      struct {
		Email    string `json:"email" required:"true" format:"email" doc:"Email address"`
		Password string `json:"password" required:"true" doc:"Password"`
	}
}

type tokenResponse struct {
	Body TokenPair
}

type refreshRequest struct {
	Body struct {
		RefreshToken string `json:"refreshToken" required:"true" doc:"Refresh token"`
	}
}

type signOutRequest struct {
	Cookie        string `header:"Cookie"`
	Authorization string `header:"Authorization"`
}

type signOutResponse struct {
	SetCookie []string `header:"Set-Cookie"`
}

type sessionResponse struct {
	Body userResponse
}

type verifyEmailRequest struct {
	Body struct {
		Token string `json:"token" required:"true" doc:"Verification token"`
	}
}

type forgotPasswordRequest struct {
	Body struct {
		Email string `json:"email" required:"true" format:"email" doc:"Email address"`
	}
}

type resetPasswordRequest struct {
	Body struct {
		Token    string `json:"token" required:"true" doc:"Reset token"`
		Password string `json:"password" required:"true" minLength:"8" doc:"New password"`
	}
}
