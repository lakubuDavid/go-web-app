package auth

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"go.lakubudavid.me/go-web-app/lib/models"
)

// UserID, SessionID and VerificationID are opaque identifiers. New values are
// UUIDv7, so they sort by creation time.
type (
	UserID         string
	SessionID      string
	VerificationID string
)

// Purpose names a verification token use.
type Purpose string

const (
	PurposeEmailVerify   Purpose = "email_verify"
	PurposePasswordReset Purpose = "password_reset"
)

// User is the auth-owned user row. Project-specific fields belong in
// Metadata or in an internal profile table keyed by User.ID.
type User struct {
	ID              UserID          `json:"id" doc:"User identifier" format:"uuid"`
	Email           string          `json:"email" doc:"Email address" format:"email"`
	Name            string          `json:"name" doc:"Display name"`
	Role            string          `json:"role" doc:"Role used by RequireRole"`
	EmailVerifiedAt *time.Time      `json:"emailVerifiedAt,omitempty" doc:"When the email was verified"`
	Metadata        json.RawMessage `json:"metadata,omitempty" doc:"Project-specific user fields"`
	CreatedAt       time.Time       `json:"createdAt"`
	UpdatedAt       time.Time       `json:"updatedAt"`

	PasswordHash        string     `json:"-"`
	FailedLoginAttempts int        `json:"-"`
	LockedUntil         *time.Time `json:"-"`
}

// Session is one login. The cookie or bearer token maps to a row here.
type Session struct {
	ID         SessionID
	UserID     UserID
	TokenHash  string
	Audience   string
	UserAgent  string
	IP         string
	ExpiresAt  time.Time
	CreatedAt  time.Time
	LastUsedAt *time.Time
	RevokedAt  *time.Time
}

// Verification is a single-use email verification or password reset token.
type Verification struct {
	ID        VerificationID
	UserID    UserID
	Purpose   Purpose
	TokenHash string
	ExpiresAt time.Time
	CreatedAt time.Time
	UsedAt    *time.Time
}

// CreateUserParams carries the fields a sign-up provides.
type CreateUserParams struct {
	Email        string
	Name         string
	PasswordHash string
	Role         string
	Metadata     json.RawMessage
}

const userColumns = `id, email, name, role, password_hash, email_verified_at, metadata,
	failed_login_attempts, locked_until, created_at, updated_at`

// NewUserID returns a UUIDv7 user identifier.
func NewUserID() (UserID, error) {
	id, err := newID()
	return UserID(id), err
}

// NewSessionID returns a UUIDv7 session identifier.
func NewSessionID() (SessionID, error) {
	id, err := newID()
	return SessionID(id), err
}

// NewVerificationID returns a UUIDv7 verification identifier.
func NewVerificationID() (VerificationID, error) {
	id, err := newID()
	return VerificationID(id), err
}

func newID() (string, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("auth: generate id: %w", err)
	}
	return id.String(), nil
}

// GetUser returns a user by ID.
func GetUser(ctx context.Context, q models.Querier, id UserID) (User, error) {
	row := q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id)
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("auth: get user %s: %w", id, err)
	}
	return user, nil
}

// GetUserByEmail returns a user by email. Emails are stored lowercased.
func GetUserByEmail(ctx context.Context, q models.Querier, email string) (User, error) {
	row := q.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE email = ?`, NormalizeEmail(email))
	user, err := scanUser(row)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrUserNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("auth: get user by email: %w", err)
	}
	return user, nil
}

// CreateUser inserts a user and returns the stored row.
func CreateUser(ctx context.Context, q models.Querier, in CreateUserParams) (User, error) {
	id, err := NewUserID()
	if err != nil {
		return User{}, err
	}
	now := time.Now().UTC()
	metadata := in.Metadata
	if len(metadata) == 0 {
		metadata = json.RawMessage(`{}`)
	}
	_, err = q.ExecContext(ctx, `INSERT INTO users
		(id, email, name, role, password_hash, metadata, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, NormalizeEmail(in.Email), in.Name, in.Role, in.PasswordHash, string(metadata), now, now)
	if err != nil {
		return User{}, fmt.Errorf("auth: create user: %w", err)
	}
	return GetUser(ctx, q, id)
}

// UpdateUser writes the mutable profile fields and returns the stored row.
func UpdateUser(ctx context.Context, q models.Querier, user User) (User, error) {
	metadata := user.Metadata
	if len(metadata) == 0 {
		metadata = json.RawMessage(`{}`)
	}
	now := time.Now().UTC()
	if _, err := q.ExecContext(ctx, `UPDATE users SET name = ?, role = ?, metadata = ?, updated_at = ? WHERE id = ?`,
		user.Name, user.Role, string(metadata), now, user.ID); err != nil {
		return User{}, fmt.Errorf("auth: update user %s: %w", user.ID, err)
	}
	return GetUser(ctx, q, user.ID)
}

// DeleteUser removes a user. Sessions and verifications cascade.
func DeleteUser(ctx context.Context, q models.Querier, id UserID) error {
	if _, err := q.ExecContext(ctx, `DELETE FROM users WHERE id = ?`, id); err != nil {
		return fmt.Errorf("auth: delete user %s: %w", id, err)
	}
	return nil
}

// ListUsers returns users ordered by creation time.
func ListUsers(ctx context.Context, q models.Querier, limit, offset int) ([]User, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := q.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY created_at LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("auth: list users: %w", err)
	}
	defer rows.Close()

	var users []User
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, fmt.Errorf("auth: list users: %w", err)
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

// SetPasswordHash replaces the stored hash.
func SetPasswordHash(ctx context.Context, q models.Querier, id UserID, hash string) error {
	if _, err := q.ExecContext(ctx, `UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		hash, time.Now().UTC(), id); err != nil {
		return fmt.Errorf("auth: set password hash %s: %w", id, err)
	}
	return nil
}

// MarkEmailVerified records the verification timestamp.
func MarkEmailVerified(ctx context.Context, q models.Querier, id UserID, now time.Time) error {
	if _, err := q.ExecContext(ctx, `UPDATE users SET email_verified_at = ?, updated_at = ? WHERE id = ?`,
		now.UTC(), now.UTC(), id); err != nil {
		return fmt.Errorf("auth: mark email verified %s: %w", id, err)
	}
	return nil
}

// RecordLoginFailure increments the failure counter and locks the account once
// it reaches lockAfter. lockAfter <= 0 only increments the counter.
func RecordLoginFailure(ctx context.Context, q models.Querier, id UserID, now time.Time, lockAfter int, lockFor time.Duration) error {
	lockedUntil := now.Add(lockFor).UTC()
	if _, err := q.ExecContext(ctx, `UPDATE users SET
			failed_login_attempts = failed_login_attempts + 1,
			locked_until = CASE WHEN ? > 0 AND failed_login_attempts + 1 >= ? THEN ? ELSE locked_until END,
			updated_at = ?
		WHERE id = ?`,
		lockAfter, lockAfter, lockedUntil, now.UTC(), id); err != nil {
		return fmt.Errorf("auth: record login failure %s: %w", id, err)
	}
	return nil
}

// ResetLoginFailures clears the counter and the lock after a successful login.
func ResetLoginFailures(ctx context.Context, q models.Querier, id UserID) error {
	if _, err := q.ExecContext(ctx, `UPDATE users SET failed_login_attempts = 0, locked_until = NULL, updated_at = ? WHERE id = ?`,
		time.Now().UTC(), id); err != nil {
		return fmt.Errorf("auth: reset login failures %s: %w", id, err)
	}
	return nil
}

// NormalizeEmail lowercases and trims an email address.
func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var (
		user       User
		verifiedAt sql.NullTime
		metadata   sql.NullString
		lockedAt   sql.NullTime
	)
	if err := row.Scan(
		&user.ID,
		&user.Email,
		&user.Name,
		&user.Role,
		&user.PasswordHash,
		&verifiedAt,
		&metadata,
		&user.FailedLoginAttempts,
		&lockedAt,
		&user.CreatedAt,
		&user.UpdatedAt,
	); err != nil {
		return User{}, err
	}
	if verifiedAt.Valid {
		user.EmailVerifiedAt = &verifiedAt.Time
	}
	if lockedAt.Valid {
		user.LockedUntil = &lockedAt.Time
	}
	if metadata.Valid && metadata.String != "" {
		user.Metadata = json.RawMessage(metadata.String)
	}
	return user, nil
}

const sessionColumns = `id, user_id, token_hash, audience, user_agent, ip, expires_at, created_at, last_used_at, revoked_at`

// CreateSession inserts a session row.
func CreateSession(ctx context.Context, q models.Querier, s Session) (Session, error) {
	now := time.Now().UTC()
	if s.ID == "" {
		id, err := NewSessionID()
		if err != nil {
			return Session{}, err
		}
		s.ID = SessionID(id)
	}
	if s.CreatedAt.IsZero() {
		s.CreatedAt = now
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO sessions
		(id, user_id, token_hash, audience, user_agent, ip, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		s.ID, s.UserID, s.TokenHash, s.Audience, s.UserAgent, s.IP, s.ExpiresAt.UTC(), s.CreatedAt.UTC()); err != nil {
		return Session{}, fmt.Errorf("auth: create session: %w", err)
	}
	return s, nil
}

// GetSessionByTokenHash returns the session for a hashed token.
func GetSessionByTokenHash(ctx context.Context, q models.Querier, tokenHash string) (Session, error) {
	row := q.QueryRowContext(ctx, `SELECT `+sessionColumns+` FROM sessions WHERE token_hash = ?`, tokenHash)
	session, err := scanSession(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, ErrSessionNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("auth: get session: %w", err)
	}
	return session, nil
}

// TouchSession records the last use of a session. Best effort.
func TouchSession(ctx context.Context, q models.Querier, id SessionID, now time.Time) error {
	if _, err := q.ExecContext(ctx, `UPDATE sessions SET last_used_at = ? WHERE id = ?`, now.UTC(), id); err != nil {
		return fmt.Errorf("auth: touch session %s: %w", id, err)
	}
	return nil
}

// RevokeSession marks a single session as revoked.
func RevokeSession(ctx context.Context, q models.Querier, id SessionID, now time.Time) error {
	if _, err := q.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`,
		now.UTC(), id); err != nil {
		return fmt.Errorf("auth: revoke session %s: %w", id, err)
	}
	return nil
}

// RevokeUserSessions revokes every live session of a user.
func RevokeUserSessions(ctx context.Context, q models.Querier, userID UserID, now time.Time) error {
	if _, err := q.ExecContext(ctx, `UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`,
		now.UTC(), userID); err != nil {
		return fmt.Errorf("auth: revoke user sessions %s: %w", userID, err)
	}
	return nil
}

// RotateSession replaces the token hash and expiry of a live session.
func RotateSession(ctx context.Context, q models.Querier, id SessionID, tokenHash string, expiresAt, now time.Time) error {
	if _, err := q.ExecContext(ctx, `UPDATE sessions SET token_hash = ?, expires_at = ?, last_used_at = ?
		WHERE id = ? AND revoked_at IS NULL`,
		tokenHash, expiresAt.UTC(), now.UTC(), id); err != nil {
		return fmt.Errorf("auth: rotate session %s: %w", id, err)
	}
	return nil
}

// DeleteExpiredSessions removes revoked and expired rows. Intended for a
// periodic job.
func DeleteExpiredSessions(ctx context.Context, q models.Querier, now time.Time) (int64, error) {
	res, err := q.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ? OR revoked_at IS NOT NULL`, now.UTC())
	if err != nil {
		return 0, fmt.Errorf("auth: delete expired sessions: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return 0, nil
	}
	return n, nil
}

func scanSession(row interface{ Scan(...any) error }) (Session, error) {
	var (
		session    Session
		lastUsedAt sql.NullTime
		revokedAt  sql.NullTime
	)
	if err := row.Scan(
		&session.ID,
		&session.UserID,
		&session.TokenHash,
		&session.Audience,
		&session.UserAgent,
		&session.IP,
		&session.ExpiresAt,
		&session.CreatedAt,
		&lastUsedAt,
		&revokedAt,
	); err != nil {
		return Session{}, err
	}
	if lastUsedAt.Valid {
		session.LastUsedAt = &lastUsedAt.Time
	}
	if revokedAt.Valid {
		session.RevokedAt = &revokedAt.Time
	}
	return session, nil
}

const verificationColumns = `id, user_id, purpose, token_hash, expires_at, created_at, used_at`

// CreateVerification inserts a single-use token row.
func CreateVerification(ctx context.Context, q models.Querier, v Verification) (Verification, error) {
	if v.ID == "" {
		id, err := NewVerificationID()
		if err != nil {
			return Verification{}, err
		}
		v.ID = VerificationID(id)
	}
	if v.CreatedAt.IsZero() {
		v.CreatedAt = time.Now().UTC()
	}
	if _, err := q.ExecContext(ctx, `INSERT INTO verifications
		(id, user_id, purpose, token_hash, expires_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		v.ID, v.UserID, v.Purpose, v.TokenHash, v.ExpiresAt.UTC(), v.CreatedAt.UTC()); err != nil {
		return Verification{}, fmt.Errorf("auth: create verification: %w", err)
	}
	return v, nil
}

// GetVerificationByTokenHash returns a token row for a purpose.
func GetVerificationByTokenHash(ctx context.Context, q models.Querier, purpose Purpose, tokenHash string) (Verification, error) {
	row := q.QueryRowContext(ctx, `SELECT `+verificationColumns+` FROM verifications WHERE purpose = ? AND token_hash = ?`,
		purpose, tokenHash)
	var (
		v      Verification
		usedAt sql.NullTime
	)
	if err := row.Scan(&v.ID, &v.UserID, &v.Purpose, &v.TokenHash, &v.ExpiresAt, &v.CreatedAt, &usedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Verification{}, ErrTokenNotFound
		}
		return Verification{}, fmt.Errorf("auth: get verification: %w", err)
	}
	if usedAt.Valid {
		v.UsedAt = &usedAt.Time
	}
	return v, nil
}

// UseVerification marks a token as consumed. It reports ErrTokenUsed when the
// row was already consumed, so concurrent replays cannot both succeed.
func UseVerification(ctx context.Context, q models.Querier, id VerificationID, now time.Time) error {
	res, err := q.ExecContext(ctx, `UPDATE verifications SET used_at = ? WHERE id = ? AND used_at IS NULL`, now.UTC(), id)
	if err != nil {
		return fmt.Errorf("auth: use verification %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrTokenUsed
	}
	return nil
}

// InvalidateVerifications consumes every live token of a purpose for a user.
func InvalidateVerifications(ctx context.Context, q models.Querier, userID UserID, purpose Purpose, now time.Time) error {
	if _, err := q.ExecContext(ctx, `UPDATE verifications SET used_at = ?
		WHERE user_id = ? AND purpose = ? AND used_at IS NULL`,
		now.UTC(), userID, purpose); err != nil {
		return fmt.Errorf("auth: invalidate verifications %s: %w", userID, err)
	}
	return nil
}
