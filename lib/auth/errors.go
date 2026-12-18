package auth

import "errors"

var (
	// ErrInvalidCredentials covers an unknown email and a wrong password alike,
	// so callers cannot use it to probe for registered accounts.
	ErrInvalidCredentials = errors.New("auth: invalid credentials")
	ErrAccountLocked      = errors.New("auth: account temporarily locked")
	ErrEmailTaken         = errors.New("auth: email already registered")
	ErrEmailNotVerified   = errors.New("auth: email not verified")
	ErrUnauthenticated    = errors.New("auth: unauthenticated")
	ErrForbidden          = errors.New("auth: forbidden")
	ErrInvalidToken       = errors.New("auth: invalid token")

	ErrUserNotFound    = errors.New("auth: user not found")
	ErrSessionNotFound = errors.New("auth: session not found")
	ErrSessionExpired  = errors.New("auth: session expired")
	ErrSessionRevoked  = errors.New("auth: session revoked")

	ErrTokenNotFound = errors.New("auth: token not found")
	ErrTokenExpired  = errors.New("auth: token expired")
	ErrTokenUsed     = errors.New("auth: token already used")

	ErrPasswordTooShort = errors.New("auth: password too short")
	ErrPasswordTooLong  = errors.New("auth: password too long")
	ErrInvalidEmail     = errors.New("auth: invalid email address")
)
