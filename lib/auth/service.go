package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"strings"
	"time"

	"go.lakubudavid.me/go-web-app/lib/models"
)

// SignUpInput carries a registration request.
type SignUpInput struct {
	Email     string
	Name      string
	Password  string
	UserAgent string
	IP        string
}

// SignInInput carries a login request.
type SignInInput struct {
	Email     string
	Password  string
	UserAgent string
	IP        string
}

// TokenPair is what a bearer client stores: a short-lived access token and a
// rotating refresh token.
type TokenPair struct {
	AccessToken  string `json:"accessToken" doc:"Short-lived JWT access token"`
	RefreshToken string `json:"refreshToken" doc:"Rotating opaque refresh token"`
	ExpiresIn    int    `json:"expiresIn" doc:"Access token lifetime in seconds"`
}

// AuthResult is the outcome of a sign-up or sign-in.
type AuthResult struct {
	User    User
	Session Session
	Tokens  TokenPair
}

// Service owns every auth flow. Models handle the rows; this type applies the
// policy: hashing, tokens, lockout, verification, sessions.
type Service struct {
	db    *sql.DB
	q     models.Querier
	cfg   Config
	log   *slog.Logger
	now   func() time.Time
	hash  *Hasher
	sign  Signer
	mail  Sender
	dummy string
}

// Option overrides a value chosen by New.
type Option func(*Service)

// WithSigner replaces the signer built from Config.
func WithSigner(s Signer) Option { return func(svc *Service) { svc.sign = s } }

// WithSender replaces the default LogSender.
func WithSender(s Sender) Option { return func(svc *Service) { svc.mail = s } }

// WithClock replaces time.Now, for tests.
func WithClock(now func() time.Time) Option { return func(svc *Service) { svc.now = now } }

// New builds the auth service. Configuration is validated before anything is
// wired, so a bad secret fails at startup rather than at the first sign-in.
func New(db *sql.DB, cfg Config, log *slog.Logger, opts ...Option) (*Service, error) {
	if db == nil {
		return nil, errors.New("auth: database is required")
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	signer, err := NewSigner(cfg)
	if err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	hasher := NewHasher(cfg.Argon2, cfg.PasswordMin, cfg.PasswordMax)
	dummy, err := hasher.Hash("dummy-password-used-only-for-timing")
	if err != nil {
		return nil, err
	}

	svc := &Service{
		db:    db,
		q:     models.WithDialect(db, cfg.Dialect),
		cfg:   cfg,
		log:   log,
		now:   time.Now,
		hash:  hasher,
		sign:  signer,
		mail:  LogSender{Log: log},
		dummy: dummy,
	}
	for _, opt := range opts {
		opt(svc)
	}
	return svc, nil
}

// Config returns the effective configuration.
func (s *Service) Config() Config { return s.cfg }

// SignUp registers a user, sends a verification email and, when AutoLogin is
// on, opens a session.
func (s *Service) SignUp(ctx context.Context, in SignUpInput) (AuthResult, error) {
	email := NormalizeEmail(in.Email)
	if err := validateEmail(email); err != nil {
		return AuthResult{}, err
	}
	if err := s.hash.Validate(in.Password); err != nil {
		return AuthResult{}, err
	}

	_, err := GetUserByEmail(ctx, s.q, email)
	switch {
	case err == nil:
		return AuthResult{}, ErrEmailTaken
	case !errors.Is(err, ErrUserNotFound):
		return AuthResult{}, err
	}

	hash, err := s.hash.Hash(in.Password)
	if err != nil {
		return AuthResult{}, err
	}
	user, err := CreateUser(ctx, s.q, CreateUserParams{
		Email:        email,
		Name:         strings.TrimSpace(in.Name),
		PasswordHash: hash,
		Role:         s.cfg.DefaultRole,
	})
	if err != nil {
		if isUniqueViolation(err) {
			return AuthResult{}, ErrEmailTaken
		}
		return AuthResult{}, err
	}

	if err := s.sendVerification(ctx, user); err != nil {
		s.log.Warn("auth: send verification email", "user_id", user.ID, "error", err)
	}

	result := AuthResult{User: user}
	if !s.cfg.AutoLogin || (s.cfg.RequireVerifiedEmail && user.EmailVerifiedAt == nil) {
		return result, nil
	}
	session, tokens, err := s.startSession(ctx, user, in.UserAgent, in.IP)
	if err != nil {
		return AuthResult{}, err
	}
	result.Session = session
	result.Tokens = tokens
	return result, nil
}

// SignIn verifies credentials and opens a session.
func (s *Service) SignIn(ctx context.Context, in SignInInput) (AuthResult, error) {
	email := NormalizeEmail(in.Email)
	user, err := GetUserByEmail(ctx, s.q, email)
	if errors.Is(err, ErrUserNotFound) {
		// Spend the same time as a real verification so the response time does
		// not reveal whether the account exists.
		_, _ = s.hash.Verify(s.dummy, in.Password)
		return AuthResult{}, ErrInvalidCredentials
	}
	if err != nil {
		return AuthResult{}, err
	}

	now := s.now()
	if user.LockedUntil != nil && user.LockedUntil.After(now) {
		return AuthResult{}, ErrAccountLocked
	}

	ok, err := s.hash.Verify(user.PasswordHash, in.Password)
	if err != nil {
		s.log.Error("auth: verify password", "user_id", user.ID, "error", err)
		return AuthResult{}, ErrInvalidCredentials
	}
	if !ok {
		if err := RecordLoginFailure(ctx, s.q, user.ID, now, s.cfg.LockAfter, s.cfg.LockFor); err != nil {
			s.log.Error("auth: record login failure", "user_id", user.ID, "error", err)
		}
		return AuthResult{}, ErrInvalidCredentials
	}

	if s.cfg.RequireVerifiedEmail && user.EmailVerifiedAt == nil {
		return AuthResult{}, ErrEmailNotVerified
	}

	if err := ResetLoginFailures(ctx, s.q, user.ID); err != nil {
		s.log.Warn("auth: reset login failures", "user_id", user.ID, "error", err)
	}

	session, tokens, err := s.startSession(ctx, user, in.UserAgent, in.IP)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{User: user, Session: session, Tokens: tokens}, nil
}

// Refresh rotates a refresh token and issues a new access token.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	session, err := GetSessionByTokenHash(ctx, s.q, HashToken(refreshToken))
	if errors.Is(err, ErrSessionNotFound) {
		return TokenPair{}, ErrSessionExpired
	}
	if err != nil {
		return TokenPair{}, err
	}

	now := s.now()
	if session.RevokedAt != nil {
		return TokenPair{}, ErrSessionRevoked
	}
	if !session.ExpiresAt.After(now) {
		return TokenPair{}, ErrSessionExpired
	}

	user, err := GetUser(ctx, s.q, session.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return TokenPair{}, ErrSessionExpired
	}
	if err != nil {
		return TokenPair{}, err
	}

	token, err := NewOpaqueToken()
	if err != nil {
		return TokenPair{}, err
	}
	expires := now.Add(s.cfg.SessionTTL)
	if err := RotateSession(ctx, s.q, session.ID, HashToken(token), expires, now); err != nil {
		return TokenPair{}, err
	}

	access, err := s.sign.Sign(NewClaims(user, session.ID, s.cfg.Audience, s.cfg.AccessTTL, now))
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{
		AccessToken:  access,
		RefreshToken: token,
		ExpiresIn:    int(s.cfg.AccessTTL.Seconds()),
	}, nil
}

// SignOut revokes one session. Revoking an already dead session is a no-op.
func (s *Service) SignOut(ctx context.Context, id SessionID) error {
	if id == "" {
		return nil
	}
	return RevokeSession(ctx, s.q, id, s.now())
}

// User returns the stored user.
func (s *Service) User(ctx context.Context, id UserID) (User, error) {
	return GetUser(ctx, s.q, id)
}

// AuthenticateAccessToken verifies a JWT without touching the database.
func (s *Service) AuthenticateAccessToken(_ context.Context, token string) (Principal, error) {
	claims, err := s.sign.Verify(token)
	if err != nil || claims.Subject == "" {
		return Principal{}, ErrUnauthenticated
	}
	return Principal{
		UserID:    UserID(claims.Subject),
		Role:      claims.Role,
		SessionID: SessionID(claims.SessionID),
		Audience:  audienceOf(claims),
	}, nil
}

// AuthenticateSession resolves an opaque session token against the database.
func (s *Service) AuthenticateSession(ctx context.Context, token string) (Principal, error) {
	session, err := GetSessionByTokenHash(ctx, s.q, HashToken(token))
	if errors.Is(err, ErrSessionNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}

	now := s.now()
	if session.RevokedAt != nil || !session.ExpiresAt.After(now) {
		return Principal{}, ErrUnauthenticated
	}

	user, err := GetUser(ctx, s.q, session.UserID)
	if errors.Is(err, ErrUserNotFound) {
		return Principal{}, ErrUnauthenticated
	}
	if err != nil {
		return Principal{}, err
	}

	if err := TouchSession(ctx, s.q, session.ID, now); err != nil {
		s.log.Warn("auth: touch session", "session_id", session.ID, "error", err)
	}
	return Principal{
		UserID:    user.ID,
		Role:      user.Role,
		SessionID: session.ID,
		Audience:  session.Audience,
	}, nil
}

// VerifyEmail consumes an email verification token.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	v, err := GetVerificationByTokenHash(ctx, s.q, PurposeEmailVerify, HashToken(token))
	if errors.Is(err, ErrTokenNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}

	now := s.now()
	if v.UsedAt != nil {
		return ErrTokenUsed
	}
	if !v.ExpiresAt.After(now) {
		return ErrTokenExpired
	}
	if err := UseVerification(ctx, s.q, v.ID, now); err != nil {
		return err
	}
	return MarkEmailVerified(ctx, s.q, v.UserID, now)
}

// ResendVerification issues a fresh verification token. Already verified users
// get a no-op.
func (s *Service) ResendVerification(ctx context.Context, userID UserID) error {
	user, err := GetUser(ctx, s.q, userID)
	if err != nil {
		return err
	}
	if user.EmailVerifiedAt != nil {
		return nil
	}
	return s.sendVerification(ctx, user)
}

// ForgotPassword sends a reset link. Unknown emails are silently ignored so the
// endpoint cannot be used to enumerate accounts.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	user, err := GetUserByEmail(ctx, s.q, email)
	if errors.Is(err, ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return err
	}

	now := s.now()
	if err := InvalidateVerifications(ctx, s.q, user.ID, PurposePasswordReset, now); err != nil {
		return err
	}
	token, err := NewOpaqueToken()
	if err != nil {
		return err
	}
	if _, err := CreateVerification(ctx, s.q, Verification{
		UserID:    user.ID,
		Purpose:   PurposePasswordReset,
		TokenHash: HashToken(token),
		ExpiresAt: now.Add(s.cfg.ResetTTL),
	}); err != nil {
		return err
	}

	link := fmt.Sprintf("%s/reset-password?token=%s", s.baseURL(), url.QueryEscape(token))
	return s.mail.Send(ctx, Message{
		To:      user.Email,
		Subject: "Reset your password",
		Text:    fmt.Sprintf("Use this link to reset your password: %s", link),
	})
}

// ResetPassword consumes a reset token, stores the new hash and revokes every
// session of the user.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if err := s.hash.Validate(password); err != nil {
		return err
	}

	v, err := GetVerificationByTokenHash(ctx, s.q, PurposePasswordReset, HashToken(token))
	if errors.Is(err, ErrTokenNotFound) {
		return ErrInvalidToken
	}
	if err != nil {
		return err
	}

	now := s.now()
	if v.UsedAt != nil {
		return ErrTokenUsed
	}
	if !v.ExpiresAt.After(now) {
		return ErrTokenExpired
	}

	hash, err := s.hash.Hash(password)
	if err != nil {
		return err
	}
	if err := SetPasswordHash(ctx, s.q, v.UserID, hash); err != nil {
		return err
	}
	if err := UseVerification(ctx, s.q, v.ID, now); err != nil {
		return err
	}
	return RevokeUserSessions(ctx, s.q, v.UserID, now)
}

// PurgeExpiredSessions deletes revoked and expired sessions. Wire it to a
// periodic job.
func (s *Service) PurgeExpiredSessions(ctx context.Context) (int64, error) {
	return DeleteExpiredSessions(ctx, s.q, s.now())
}

func (s *Service) startSession(ctx context.Context, user User, userAgent, ip string) (Session, TokenPair, error) {
	token, err := NewOpaqueToken()
	if err != nil {
		return Session{}, TokenPair{}, err
	}
	id, err := NewSessionID()
	if err != nil {
		return Session{}, TokenPair{}, err
	}

	now := s.now()
	session, err := CreateSession(ctx, s.q, Session{
		ID:        id,
		UserID:    user.ID,
		TokenHash: HashToken(token),
		Audience:  s.cfg.Audience,
		UserAgent: userAgent,
		IP:        ip,
		ExpiresAt: now.Add(s.cfg.SessionTTL),
	})
	if err != nil {
		return Session{}, TokenPair{}, err
	}

	access, err := s.sign.Sign(NewClaims(user, session.ID, s.cfg.Audience, s.cfg.AccessTTL, now))
	if err != nil {
		return Session{}, TokenPair{}, err
	}
	return session, TokenPair{
		AccessToken:  access,
		RefreshToken: token,
		ExpiresIn:    int(s.cfg.AccessTTL.Seconds()),
	}, nil
}

func (s *Service) sendVerification(ctx context.Context, user User) error {
	now := s.now()
	if err := InvalidateVerifications(ctx, s.q, user.ID, PurposeEmailVerify, now); err != nil {
		return err
	}
	token, err := NewOpaqueToken()
	if err != nil {
		return err
	}
	if _, err := CreateVerification(ctx, s.q, Verification{
		UserID:    user.ID,
		Purpose:   PurposeEmailVerify,
		TokenHash: HashToken(token),
		ExpiresAt: now.Add(s.cfg.VerifyTTL),
	}); err != nil {
		return err
	}

	link := fmt.Sprintf("%s/verify-email?token=%s", s.baseURL(), url.QueryEscape(token))
	return s.mail.Send(ctx, Message{
		To:      user.Email,
		Subject: "Verify your email",
		Text:    fmt.Sprintf("Use this link to verify your email: %s", link),
	})
}

func (s *Service) baseURL() string {
	return strings.TrimRight(s.cfg.BaseURL, "/")
}

func audienceOf(claims Claims) string {
	if len(claims.Audience) == 0 {
		return ""
	}
	return claims.Audience[0]
}

func validateEmail(email string) error {
	if email == "" {
		return ErrInvalidEmail
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email {
		return ErrInvalidEmail
	}
	return nil
}

// isUniqueViolation matches the error text of the common drivers, which do not
// share a sentinel.
func isUniqueViolation(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") || strings.Contains(msg, "23505")
}
