package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Hasher hashes and verifies passwords with argon2id, PHC string format.
type Hasher struct {
	cfg Argon2Config
	min int
	max int
}

// NewHasher builds a hasher with the given cost and password length policy.
func NewHasher(cfg Argon2Config, minLen, maxLen int) *Hasher {
	return &Hasher{cfg: cfg, min: minLen, max: maxLen}
}

// Validate enforces the length policy. Length is the only rule: composition
// requirements push users toward predictable substitutions.
func (h *Hasher) Validate(password string) error {
	if len(password) < h.min {
		return ErrPasswordTooShort
	}
	if len(password) > h.max {
		return ErrPasswordTooLong
	}
	return nil
}

// Hash returns a PHC-encoded argon2id hash. The salt is random per call.
func (h *Hasher) Hash(password string) (string, error) {
	if err := h.Validate(password); err != nil {
		return "", err
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("auth: generate salt: %w", err)
	}
	key := argon2.IDKey(h.normalize(password), salt, h.cfg.Time, h.cfg.Memory, h.cfg.Threads, h.cfg.KeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version,
		h.cfg.Memory,
		h.cfg.Time,
		h.cfg.Threads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(key),
	), nil
}

// Verify reports whether password matches the encoded hash. It reads the cost
// parameters from the hash, so raising the defaults does not invalidate stored
// passwords.
func (h *Hasher) Verify(encoded, password string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, fmt.Errorf("auth: invalid password hash")
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil {
		return false, fmt.Errorf("auth: parse hash version: %w", err)
	}
	var memory, timeCost uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &timeCost, &threads); err != nil {
		return false, fmt.Errorf("auth: parse hash params: %w", err)
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, fmt.Errorf("auth: decode salt: %w", err)
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, fmt.Errorf("auth: decode hash: %w", err)
	}

	got := argon2.IDKey(h.normalize(password), salt, timeCost, memory, threads, uint32(len(want)))
	return subtle.ConstantTimeCompare(want, got) == 1, nil
}

// normalize caps the input at max bytes with SHA-256 so a huge password cannot
// turn into a CPU denial of service.
func (h *Hasher) normalize(password string) []byte {
	if len(password) <= h.max {
		return []byte(password)
	}
	sum := sha256.Sum256([]byte(password))
	return sum[:]
}
