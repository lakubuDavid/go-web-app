package auth

import (
	"crypto/ed25519"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"

	"github.com/golang-jwt/jwt/v5"
)

// Signer issues and verifies access tokens. Two implementations ship: HS256
// with a shared secret and EdDSA with an Ed25519 key pair. Switching is a
// config change, not a code change.
type Signer interface {
	Sign(claims Claims) (string, error)
	Verify(token string) (Claims, error)
	Algorithm() string
}

// NewSigner builds the signer selected by cfg.JWTAlgorithm.
func NewSigner(cfg Config) (Signer, error) {
	switch cfg.JWTAlgorithm {
	case "hs256":
		return NewHS256Signer(cfg.Secret, cfg.Audience)
	case "eddsa":
		return NewEdDSASignerFromFile(cfg.JWTKeyFile, cfg.Audience)
	default:
		return nil, fmt.Errorf("auth: unknown jwt algorithm %q", cfg.JWTAlgorithm)
	}
}

// HS256Signer signs with a shared secret. Suitable for a single binary that
// both issues and verifies tokens.
type HS256Signer struct {
	secret   []byte
	audience string
}

// NewHS256Signer returns an HS256 signer. The secret must be at least 32 bytes.
func NewHS256Signer(secret, audience string) (*HS256Signer, error) {
	if len(secret) < 32 {
		return nil, errors.New("auth: HS256 secret must be at least 32 bytes")
	}
	return &HS256Signer{secret: []byte(secret), audience: audience}, nil
}

// Sign implements Signer.
func (s *HS256Signer) Sign(claims Claims) (string, error) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return "", fmt.Errorf("auth: sign token: %w", err)
	}
	return token, nil
}

// Verify implements Signer.
func (s *HS256Signer) Verify(token string) (Claims, error) {
	return parseClaims(token, s.audience, jwt.SigningMethodHS256.Alg(), func(*jwt.Token) (any, error) {
		return s.secret, nil
	})
}

// Algorithm implements Signer.
func (s *HS256Signer) Algorithm() string { return jwt.SigningMethodHS256.Alg() }

// EdDSASigner signs with an Ed25519 private key. Use it when another service
// has to verify tokens with only the public half.
type EdDSASigner struct {
	private  ed25519.PrivateKey
	public   ed25519.PublicKey
	audience string
}

// NewEdDSASignerFromFile loads a PEM PKCS#8 Ed25519 private key.
func NewEdDSASignerFromFile(path, audience string) (*EdDSASigner, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("auth: read jwt key: %w", err)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("auth: jwt key file is not PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("auth: parse jwt key: %w", err)
	}
	private, ok := key.(ed25519.PrivateKey)
	if !ok {
		return nil, errors.New("auth: jwt key is not an Ed25519 private key")
	}
	return &EdDSASigner{
		private:  private,
		public:   private.Public().(ed25519.PublicKey),
		audience: audience,
	}, nil
}

// Sign implements Signer.
func (s *EdDSASigner) Sign(claims Claims) (string, error) {
	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims).SignedString(s.private)
	if err != nil {
		return "", fmt.Errorf("auth: sign token: %w", err)
	}
	return token, nil
}

// Verify implements Signer.
func (s *EdDSASigner) Verify(token string) (Claims, error) {
	return parseClaims(token, s.audience, jwt.SigningMethodEdDSA.Alg(), func(*jwt.Token) (any, error) {
		return s.public, nil
	})
}

// Algorithm implements Signer.
func (s *EdDSASigner) Algorithm() string { return jwt.SigningMethodEdDSA.Alg() }

func parseClaims(token, audience, method string, key func(*jwt.Token) (any, error)) (Claims, error) {
	var claims Claims
	opts := []jwt.ParserOption{jwt.WithValidMethods([]string{method})}
	if audience != "" {
		opts = append(opts, jwt.WithAudience(audience))
	}
	if _, err := jwt.ParseWithClaims(token, &claims, key, opts...); err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return Claims{}, ErrTokenExpired
		}
		return Claims{}, fmt.Errorf("%w: %v", ErrInvalidToken, err)
	}
	return claims, nil
}
