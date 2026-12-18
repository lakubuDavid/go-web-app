package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

const testPassword = "correct horse battery staple"

func TestSignUpCreatesSessionAndTokens(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	result, err := svc.SignUp(ctx, SignUpInput{Email: "Alice@Example.com", Name: "Alice", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if result.User.Email != "alice@example.com" {
		t.Errorf("email = %q, want lowercased", result.User.Email)
	}
	if result.User.Role != "user" {
		t.Errorf("role = %q, want user", result.User.Role)
	}
	if result.Tokens.AccessToken == "" || result.Tokens.RefreshToken == "" {
		t.Fatal("auto-login did not issue tokens")
	}
	if result.User.PasswordHash == "" {
		t.Fatal("password hash not stored")
	}

	p, err := svc.AuthenticateSession(ctx, result.Tokens.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if p.UserID != result.User.ID || p.Role != "user" {
		t.Errorf("principal = %+v", p)
	}

	jwtPrincipal, err := svc.AuthenticateAccessToken(ctx, result.Tokens.AccessToken)
	if err != nil {
		t.Fatal(err)
	}
	if jwtPrincipal.UserID != result.User.ID || jwtPrincipal.SessionID != result.Session.ID {
		t.Errorf("jwt principal = %+v", jwtPrincipal)
	}
}

func TestSignUpDuplicateEmailIsCaseInsensitive(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	if _, err := svc.SignUp(ctx, SignUpInput{Email: "bob@example.com", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.SignUp(ctx, SignUpInput{Email: "BOB@example.com", Password: testPassword})
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("got %v, want ErrEmailTaken", err)
	}
}

func TestSignUpRejectsShortPasswordAndBadEmail(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()

	if _, err := svc.SignUp(ctx, SignUpInput{Email: "a@example.com", Password: "short"}); !errors.Is(err, ErrPasswordTooShort) {
		t.Errorf("short password: got %v, want ErrPasswordTooShort", err)
	}
	if _, err := svc.SignUp(ctx, SignUpInput{Email: "not-an-email", Password: testPassword}); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("bad email: got %v, want ErrInvalidEmail", err)
	}
}

func TestSignUpAutoLoginCanBeDisabled(t *testing.T) {
	svc, _ := newTestService(t, func(c *Config) { c.AutoLogin = false })
	result, err := svc.SignUp(context.Background(), SignUpInput{Email: "a@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if result.Tokens.RefreshToken != "" || result.Session.ID != "" {
		t.Fatalf("session issued with AutoLogin disabled: %+v", result)
	}
}

func TestSignInWrongPasswordLocksAccount(t *testing.T) {
	svc, _ := newTestService(t, func(c *Config) { c.LockAfter = 3; c.LockFor = time.Hour })
	ctx := context.Background()
	if _, err := svc.SignUp(ctx, SignUpInput{Email: "carol@example.com", Password: testPassword}); err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 3; i++ {
		_, err := svc.SignIn(ctx, SignInInput{Email: "carol@example.com", Password: "wrong password"})
		if !errors.Is(err, ErrInvalidCredentials) {
			t.Fatalf("attempt %d: got %v, want ErrInvalidCredentials", i+1, err)
		}
	}

	_, err := svc.SignIn(ctx, SignInInput{Email: "carol@example.com", Password: testPassword})
	if !errors.Is(err, ErrAccountLocked) {
		t.Fatalf("locked account: got %v, want ErrAccountLocked", err)
	}
}

func TestSignInUnknownEmailIsIndistinguishable(t *testing.T) {
	svc, _ := newTestService(t)
	_, err := svc.SignIn(context.Background(), SignInInput{Email: "nobody@example.com", Password: testPassword})
	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("got %v, want ErrInvalidCredentials", err)
	}
}

func TestSignInResetsFailureCounter(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	result, err := svc.SignUp(ctx, SignUpInput{Email: "dave@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = svc.SignIn(ctx, SignInInput{Email: "dave@example.com", Password: "wrong password"})
	if _, err := svc.SignIn(ctx, SignInInput{Email: "dave@example.com", Password: testPassword}); err != nil {
		t.Fatal(err)
	}

	user, err := GetUser(ctx, db, result.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if user.FailedLoginAttempts != 0 || user.LockedUntil != nil {
		t.Errorf("failures not reset: %d %v", user.FailedLoginAttempts, user.LockedUntil)
	}
}

func TestRequireVerifiedEmailSkipsAutoLogin(t *testing.T) {
	svc, _ := newTestService(t, func(c *Config) {
		c.RequireVerifiedEmail = true
		c.AutoLogin = true
	})
	sender := &fakeSender{}
	svc.mail = sender
	ctx := context.Background()

	result, err := svc.SignUp(ctx, SignUpInput{Email: "eve@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if result.Tokens.RefreshToken != "" || result.Session.ID != "" {
		t.Fatalf("session issued before verification: %+v", result)
	}
	if _, err := svc.SignIn(ctx, SignInInput{Email: "eve@example.com", Password: testPassword}); !errors.Is(err, ErrEmailNotVerified) {
		t.Fatalf("got %v, want ErrEmailNotVerified", err)
	}

	token := tokenFromMessage(t, sender.last(t))
	if err := svc.VerifyEmail(ctx, token); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SignIn(ctx, SignInInput{Email: "eve@example.com", Password: testPassword}); err != nil {
		t.Fatalf("sign-in after verification: %v", err)
	}
}

func TestEmailLinksPointToFrontendRoutes(t *testing.T) {
	svc, _ := newTestService(t)
	sender := &fakeSender{}
	svc.mail = sender
	ctx := context.Background()

	if _, err := svc.SignUp(ctx, SignUpInput{Email: "links@example.com", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	verifyLink := messageLink(t, sender.last(t))
	if verifyLink.Path != "/verify-email" || verifyLink.Query().Get("token") == "" {
		t.Errorf("verify link = %s", verifyLink)
	}

	if err := svc.ForgotPassword(ctx, "links@example.com"); err != nil {
		t.Fatal(err)
	}
	resetLink := messageLink(t, sender.last(t))
	if resetLink.Path != "/reset-password" || resetLink.Query().Get("token") == "" {
		t.Errorf("reset link = %s", resetLink)
	}
}

func TestRequireVerifiedEmail(t *testing.T) {
	svc, _ := newTestService(t, func(c *Config) { c.RequireVerifiedEmail = true; c.AutoLogin = false })
	ctx := context.Background()
	if _, err := svc.SignUp(ctx, SignUpInput{Email: "eve@example.com", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.SignIn(ctx, SignInInput{Email: "eve@example.com", Password: testPassword})
	if !errors.Is(err, ErrEmailNotVerified) {
		t.Fatalf("got %v, want ErrEmailNotVerified", err)
	}
}

func TestRefreshRotatesAndOldTokenStopsWorking(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	result, err := svc.SignUp(ctx, SignUpInput{Email: "frank@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}

	pair, err := svc.Refresh(ctx, result.Tokens.RefreshToken)
	if err != nil {
		t.Fatal(err)
	}
	if pair.RefreshToken == result.Tokens.RefreshToken || pair.AccessToken == "" {
		t.Fatal("refresh did not rotate the refresh token")
	}

	if _, err := svc.Refresh(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("old refresh token: got %v, want ErrSessionExpired", err)
	}
	if _, err := svc.Refresh(ctx, pair.RefreshToken); err != nil {
		t.Fatalf("new refresh token rejected: %v", err)
	}
	if _, err := svc.AuthenticateSession(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("old session token still authenticates: %v", err)
	}
}

func TestExpiredSessionRejected(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	result, err := svc.SignUp(ctx, SignUpInput{Email: "grace@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE sessions SET expires_at = ? WHERE id = ?`, time.Now().Add(-time.Hour).UTC(), result.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateSession(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("expired session authenticated: %v", err)
	}
	if _, err := svc.Refresh(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrSessionExpired) {
		t.Fatalf("expired session refreshed: %v", err)
	}
}

func TestSignOutRevokesSession(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	result, err := svc.SignUp(ctx, SignUpInput{Email: "heidi@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.SignOut(ctx, result.Session.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.AuthenticateSession(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("revoked session authenticated: %v", err)
	}
	if _, err := svc.Refresh(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrSessionRevoked) {
		t.Fatalf("revoked session refreshed: %v", err)
	}
	// Signing out twice is a no-op.
	if err := svc.SignOut(ctx, result.Session.ID); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyEmailSingleUse(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	sender := &fakeSender{}
	svc.mail = sender

	result, err := svc.SignUp(ctx, SignUpInput{Email: "ivan@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	token := tokenFromMessage(t, sender.last(t))
	if token == "" {
		t.Fatal("no verification token in email")
	}

	if err := svc.VerifyEmail(ctx, token); err != nil {
		t.Fatal(err)
	}
	user, err := GetUser(ctx, db, result.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if user.EmailVerifiedAt == nil {
		t.Fatal("email_verified_at not set")
	}
	if err := svc.VerifyEmail(ctx, token); !errors.Is(err, ErrTokenUsed) {
		t.Fatalf("second verify: got %v, want ErrTokenUsed", err)
	}
	if err := svc.VerifyEmail(ctx, "unknown-token"); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("unknown token: got %v, want ErrInvalidToken", err)
	}
}

func TestResendVerificationReplacesOldToken(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	sender := &fakeSender{}
	svc.mail = sender

	result, err := svc.SignUp(ctx, SignUpInput{Email: "judy@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	first := tokenFromMessage(t, sender.last(t))

	if err := svc.ResendVerification(ctx, result.User.ID); err != nil {
		t.Fatal(err)
	}
	second := tokenFromMessage(t, sender.last(t))
	if first == second {
		t.Fatal("resend reused the token")
	}
	if err := svc.VerifyEmail(ctx, first); !errors.Is(err, ErrTokenUsed) {
		t.Fatalf("old token: got %v, want ErrTokenUsed", err)
	}
	if err := svc.VerifyEmail(ctx, second); err != nil {
		t.Fatal(err)
	}
}

func TestExpiredVerificationToken(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	sender := &fakeSender{}
	svc.mail = sender

	if _, err := svc.SignUp(ctx, SignUpInput{Email: "ken@example.com", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	token := tokenFromMessage(t, sender.last(t))
	if _, err := db.Exec(`UPDATE verifications SET expires_at = ?`, time.Now().Add(-time.Minute).UTC()); err != nil {
		t.Fatal(err)
	}
	if err := svc.VerifyEmail(ctx, token); !errors.Is(err, ErrTokenExpired) {
		t.Fatalf("got %v, want ErrTokenExpired", err)
	}
}

func TestResetPasswordRevokesSessions(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	sender := &fakeSender{}
	svc.mail = sender

	result, err := svc.SignUp(ctx, SignUpInput{Email: "mallory@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if err := svc.ForgotPassword(ctx, "MALLORY@example.com"); err != nil {
		t.Fatal(err)
	}
	token := tokenFromMessage(t, sender.last(t))

	const newPassword = "a brand new passphrase"
	if err := svc.ResetPassword(ctx, token, newPassword); err != nil {
		t.Fatal(err)
	}

	if _, err := svc.AuthenticateSession(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("session survived password reset: %v", err)
	}
	if _, err := svc.SignIn(ctx, SignInInput{Email: "mallory@example.com", Password: testPassword}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("old password accepted: %v", err)
	}
	if _, err := svc.SignIn(ctx, SignInInput{Email: "mallory@example.com", Password: newPassword}); err != nil {
		t.Fatalf("new password rejected: %v", err)
	}
	if err := svc.ResetPassword(ctx, token, "another new passphrase"); !errors.Is(err, ErrTokenUsed) {
		t.Fatalf("reset token reuse: got %v, want ErrTokenUsed", err)
	}
	if err := svc.ResetPassword(ctx, "unknown", newPassword); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("unknown reset token: got %v, want ErrInvalidToken", err)
	}
}

func TestForgotPasswordUnknownEmailIsSilent(t *testing.T) {
	svc, _ := newTestService(t)
	sender := &fakeSender{}
	svc.mail = sender

	if err := svc.ForgotPassword(context.Background(), "ghost@example.com"); err != nil {
		t.Fatalf("unknown email returned %v", err)
	}
	sender.mu.Lock()
	defer sender.mu.Unlock()
	if len(sender.msgs) != 0 {
		t.Fatalf("sent %d emails to an unknown address", len(sender.msgs))
	}
}

func TestAccessTokenFromOtherSecretRejected(t *testing.T) {
	svc, _ := newTestService(t)
	ctx := context.Background()
	result, err := svc.SignUp(ctx, SignUpInput{Email: "olivia@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}

	other, _ := newTestService(t, func(c *Config) { c.Secret = strings.Repeat("z", 32) })
	if _, err := other.AuthenticateAccessToken(ctx, result.Tokens.AccessToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("got %v, want ErrUnauthenticated", err)
	}
	if _, err := svc.AuthenticateAccessToken(ctx, result.Tokens.AccessToken+"x"); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("tampered token: got %v, want ErrUnauthenticated", err)
	}
}

func TestPurgeExpiredSessions(t *testing.T) {
	svc, db := newTestService(t)
	ctx := context.Background()
	result, err := svc.SignUp(ctx, SignUpInput{Email: "peggy@example.com", Password: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE sessions SET expires_at = ?`, time.Now().Add(-time.Hour).UTC()); err != nil {
		t.Fatal(err)
	}
	n, err := svc.PurgeExpiredSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("purged %d, want 1", n)
	}
	if _, err := svc.AuthenticateSession(ctx, result.Tokens.RefreshToken); !errors.Is(err, ErrUnauthenticated) {
		t.Fatalf("purged session authenticated: %v", err)
	}
}

func TestNewValidatesConfig(t *testing.T) {
	svc, _ := newTestService(t)
	cfg := svc.Config()
	cfg.Secret = "short"
	if _, err := New(nil, cfg, nil); err == nil {
		t.Fatal("nil database accepted")
	}
}
