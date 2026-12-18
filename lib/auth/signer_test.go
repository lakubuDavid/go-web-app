package auth

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

func TestHS256SignerRoundTrip(t *testing.T) {
	s, err := NewHS256Signer(strings.Repeat("k", 32), "web")
	if err != nil {
		t.Fatal(err)
	}
	signed, err := s.Sign(Claims{
		Role:             "admin",
		SessionID:        "session-1",
		RegisteredClaims: testClaims(time.Now().Add(time.Hour), "user-1", "web"),
	})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.Verify(signed)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-1" || claims.Role != "admin" || claims.SessionID != "session-1" {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestHS256SignerRejectsExpiredWrongSecretWrongAudienceAndAlgorithm(t *testing.T) {
	secret := strings.Repeat("k", 32)
	s, err := NewHS256Signer(secret, "web")
	if err != nil {
		t.Fatal(err)
	}

	expired, err := s.Sign(Claims{RegisteredClaims: testClaims(time.Now().Add(-time.Minute), "user-1", "web")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(expired); !errors.Is(err, ErrTokenExpired) {
		t.Errorf("expired token: got %v, want ErrTokenExpired", err)
	}

	other, err := NewHS256Signer(strings.Repeat("o", 32), "web")
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := other.Sign(Claims{RegisteredClaims: testClaims(time.Now().Add(time.Hour), "user-1", "web")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(foreign); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("foreign token: got %v, want ErrInvalidToken", err)
	}

	otherAudience, err := s.Sign(Claims{RegisteredClaims: testClaims(time.Now().Add(time.Hour), "user-1", "dashboard")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(otherAudience); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("wrong audience: got %v, want ErrInvalidToken", err)
	}

	if _, err := s.Verify("not-a-jwt"); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("garbage: got %v, want ErrInvalidToken", err)
	}
}

func TestNewHS256SignerRequiresLongSecret(t *testing.T) {
	if _, err := NewHS256Signer("short", "web"); err == nil {
		t.Fatal("short secret accepted")
	}
}

func TestEdDSASignerRoundTrip(t *testing.T) {
	path := writeEd25519Key(t)
	s, err := NewEdDSASignerFromFile(path, "web")
	if err != nil {
		t.Fatal(err)
	}
	signed, err := s.Sign(Claims{RegisteredClaims: testClaims(time.Now().Add(time.Hour), "user-2", "web")})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := s.Verify(signed)
	if err != nil {
		t.Fatal(err)
	}
	if claims.Subject != "user-2" {
		t.Fatalf("subject = %q, want user-2", claims.Subject)
	}

	hs, err := NewHS256Signer(strings.Repeat("k", 32), "web")
	if err != nil {
		t.Fatal(err)
	}
	hsToken, err := hs.Sign(Claims{RegisteredClaims: testClaims(time.Now().Add(time.Hour), "user-2", "web")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Verify(hsToken); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("HS256 token accepted by EdDSA verifier: %v", err)
	}
}

func TestNewSignerSelectsFromConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Secret = strings.Repeat("k", 32)
	signer, err := NewSigner(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if signer.Algorithm() != "HS256" {
		t.Errorf("algorithm = %q, want HS256", signer.Algorithm())
	}

	cfg.JWTAlgorithm = "eddsa"
	cfg.JWTKeyFile = writeEd25519Key(t)
	if signer, err = NewSigner(cfg); err != nil {
		t.Fatal(err)
	}
	if signer.Algorithm() != "EdDSA" {
		t.Errorf("algorithm = %q, want EdDSA", signer.Algorithm())
	}
}

func testClaims(exp time.Time, subject, audience string) jwt.RegisteredClaims {
	return jwt.RegisteredClaims{
		Subject:   subject,
		Audience:  jwt.ClaimStrings{audience},
		ExpiresAt: jwt.NewNumericDate(exp),
		IssuedAt:  jwt.NewNumericDate(time.Now()),
	}
}

func writeEd25519Key(t *testing.T) string {
	t.Helper()
	_, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "jwt.pem")
	data := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
