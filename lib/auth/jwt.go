package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims is the access token payload. Identity lives in Subject, the role and
// session id let a protected route answer without touching the database.
type Claims struct {
	Role      string `json:"role,omitempty"`
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

// NewClaims builds the payload for one access token.
func NewClaims(user User, sessionID SessionID, audience string, ttl time.Duration, now time.Time) Claims {
	claims := Claims{
		Role:      user.Role,
		SessionID: string(sessionID),
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   string(user.ID),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
		},
	}
	if audience != "" {
		claims.Audience = jwt.ClaimStrings{audience}
	}
	return claims
}

// Principal is the authenticated caller, resolved from either transport.
type Principal struct {
	UserID    UserID
	Role      string
	SessionID SessionID
	Audience  string
}

// HasRole reports whether the principal carries one of the given roles.
func (p Principal) HasRole(roles ...string) bool {
	for _, r := range roles {
		if p.Role == r {
			return true
		}
	}
	return false
}
