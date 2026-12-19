package auth

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"go.lakubudavid.me/go-web-app/lib/models"
)

// Transport names accepted by Config.Transports.
const (
	TransportCookie = "cookie"
	TransportBearer = "bearer"
)

// Argon2Config holds the argon2id cost parameters.
type Argon2Config struct {
	Memory  uint32 // KiB
	Time    uint32
	Threads uint8
	KeyLen  uint32
}

// Config holds every auth knob. DefaultConfig carries the opinionated values;
// ConfigFromEnv overlays the environment; functional options passed to New win
// over both.
type Config struct {
	BaseURL  string
	Audience string

	// JWTAlgorithm is "hs256" (shared secret) or "eddsa" (Ed25519 keys).
	JWTAlgorithm string
	// Secret signs HS256 tokens. Required when JWTAlgorithm is hs256.
	Secret string
	// JWTKeyFile is a PEM PKCS#8 Ed25519 private key. Required when JWTAlgorithm
	// is eddsa.
	JWTKeyFile string

	AccessTTL  time.Duration
	SessionTTL time.Duration

	CookieName     string
	CookieSecure   bool
	CookieSameSite http.SameSite

	// CSRFEnabled requires a matching X-CSRF-Token header on cookie-session
	// mutations. Bearer clients are unaffected.
	CSRFEnabled    bool
	CSRFCookieName string

	// Transports lists the accepted credential transports: cookie and/or bearer.
	Transports []string

	PasswordMin int
	PasswordMax int
	Argon2      Argon2Config

	// LockAfter consecutive failures lock the account for LockFor. Zero disables
	// the lockout.
	LockAfter int
	LockFor   time.Duration

	VerifyTTL time.Duration
	ResetTTL  time.Duration

	// RequireVerifiedEmail rejects sign-in until the email is verified.
	RequireVerifiedEmail bool
	// AutoLogin signs the user in at the end of SignUp.
	AutoLogin bool
	// DefaultRole is assigned to new users.
	DefaultRole string

	// Dialect is empty for auto-detection from the database driver, otherwise
	// models.DialectQuestion or models.DialectDollar.
	Dialect models.Dialect
}

// DefaultConfig returns the opinionated defaults. Every value is overridable
// through ConfigFromEnv or a functional option.
func DefaultConfig() Config {
	return Config{
		BaseURL:        "http://localhost:8080",
		Audience:       "web",
		JWTAlgorithm:   "hs256",
		AccessTTL:      15 * time.Minute,
		SessionTTL:     7 * 24 * time.Hour,
		CookieName:     "session",
		CookieSecure:   false,
		CookieSameSite: http.SameSiteLaxMode,
		CSRFEnabled:    true,
		CSRFCookieName: "csrf",
		Transports:     []string{TransportCookie, TransportBearer},
		PasswordMin:    12,
		PasswordMax:    128,
		Argon2: Argon2Config{
			Memory:  64 * 1024,
			Time:    3,
			Threads: 2,
			KeyLen:  32,
		},
		LockAfter:   5,
		LockFor:     15 * time.Minute,
		VerifyTTL:   24 * time.Hour,
		ResetTTL:    time.Hour,
		AutoLogin:   true,
		DefaultRole: "user",
	}
}

// ConfigFromEnv starts from DefaultConfig and overlays AUTH_* variables.
func ConfigFromEnv() (Config, error) {
	cfg, err := OverlayEnv(DefaultConfig())
	if err != nil {
		return Config{}, err
	}
	return cfg, cfg.Validate()
}

// OverlayEnv overlays AUTH_* variables onto cfg without validating. Callers
// that apply code options after the environment validate once at the end.
func OverlayEnv(cfg Config) (Config, error) {
	var err error

	setString(&cfg.BaseURL, "AUTH_BASE_URL")
	setString(&cfg.Audience, "AUTH_AUDIENCE")
	setString(&cfg.Secret, "AUTH_SECRET")
	setString(&cfg.JWTKeyFile, "AUTH_JWT_KEY_FILE")
	setString(&cfg.CookieName, "AUTH_COOKIE_NAME")
	setString(&cfg.CSRFCookieName, "AUTH_CSRF_COOKIE_NAME")
	setString(&cfg.DefaultRole, "AUTH_DEFAULT_ROLE")

	if v := os.Getenv("AUTH_JWT_ALG"); v != "" {
		cfg.JWTAlgorithm = v
	}
	if cfg.JWTAlgorithm, err = normalizeAlgorithm(cfg.JWTAlgorithm); err != nil {
		return Config{}, err
	}

	for _, spec := range []struct {
		dst *time.Duration
		key string
	}{
		{&cfg.AccessTTL, "AUTH_ACCESS_TTL"},
		{&cfg.SessionTTL, "AUTH_SESSION_TTL"},
		{&cfg.LockFor, "AUTH_LOCK_FOR"},
		{&cfg.VerifyTTL, "AUTH_VERIFY_TTL"},
		{&cfg.ResetTTL, "AUTH_RESET_TTL"},
	} {
		if *spec.dst, err = envDuration(spec.key, *spec.dst); err != nil {
			return Config{}, err
		}
	}

	for _, spec := range []struct {
		dst *int
		key string
	}{
		{&cfg.PasswordMin, "AUTH_PASSWORD_MIN"},
		{&cfg.PasswordMax, "AUTH_PASSWORD_MAX"},
		{&cfg.LockAfter, "AUTH_LOCK_AFTER"},
	} {
		if *spec.dst, err = envInt(spec.key, *spec.dst); err != nil {
			return Config{}, err
		}
	}

	if cfg.CookieSecure, err = envBool("AUTH_COOKIE_SECURE", cfg.CookieSecure); err != nil {
		return Config{}, err
	}
	if cfg.CSRFEnabled, err = envBool("AUTH_CSRF", cfg.CSRFEnabled); err != nil {
		return Config{}, err
	}
	if cfg.RequireVerifiedEmail, err = envBool("AUTH_REQUIRE_VERIFIED", cfg.RequireVerifiedEmail); err != nil {
		return Config{}, err
	}
	if cfg.AutoLogin, err = envBool("AUTH_AUTO_LOGIN", cfg.AutoLogin); err != nil {
		return Config{}, err
	}

	if v := os.Getenv("AUTH_COOKIE_SAMESITE"); v != "" {
		if cfg.CookieSameSite, err = parseSameSite(v); err != nil {
			return Config{}, err
		}
	}
	if v := os.Getenv("AUTH_TRANSPORTS"); v != "" {
		cfg.Transports = splitList(v)
	}
	if v := os.Getenv("AUTH_DB_DIALECT"); v != "" {
		cfg.Dialect = models.Dialect(strings.ToLower(v))
	}

	if v := os.Getenv("AUTH_ARGON2_MEMORY"); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return Config{}, fmt.Errorf("AUTH_ARGON2_MEMORY: %w", err)
		}
		cfg.Argon2.Memory = uint32(n)
	}
	if v := os.Getenv("AUTH_ARGON2_TIME"); v != "" {
		n, err := strconv.ParseUint(v, 10, 32)
		if err != nil {
			return Config{}, fmt.Errorf("AUTH_ARGON2_TIME: %w", err)
		}
		cfg.Argon2.Time = uint32(n)
	}
	if v := os.Getenv("AUTH_ARGON2_THREADS"); v != "" {
		n, err := strconv.ParseUint(v, 10, 8)
		if err != nil {
			return Config{}, fmt.Errorf("AUTH_ARGON2_THREADS: %w", err)
		}
		cfg.Argon2.Threads = uint8(n)
	}

	return cfg, nil
}

// Validate rejects configurations that would fail at runtime.
func (c Config) Validate() error {
	switch c.JWTAlgorithm {
	case "hs256":
		if len(c.Secret) < 32 {
			return errors.New("auth: AUTH_SECRET must be at least 32 bytes")
		}
	case "eddsa":
		if c.JWTKeyFile == "" {
			return errors.New("auth: AUTH_JWT_KEY_FILE is required for eddsa")
		}
	default:
		return fmt.Errorf("auth: unknown jwt algorithm %q", c.JWTAlgorithm)
	}

	if c.PasswordMin < 8 {
		return errors.New("auth: password min length must be at least 8")
	}
	if c.PasswordMax < c.PasswordMin {
		return errors.New("auth: password max length must be >= min length")
	}
	if c.AccessTTL <= 0 || c.SessionTTL <= 0 {
		return errors.New("auth: token lifetimes must be positive")
	}
	if c.LockAfter < 0 || c.LockFor < 0 {
		return errors.New("auth: lockout values cannot be negative")
	}
	if c.VerifyTTL <= 0 || c.ResetTTL <= 0 {
		return errors.New("auth: verification lifetimes must be positive")
	}
	if c.DefaultRole == "" {
		return errors.New("auth: default role cannot be empty")
	}
	if len(c.Transports) == 0 {
		return errors.New("auth: at least one transport is required")
	}
	for _, t := range c.Transports {
		if t != TransportCookie && t != TransportBearer {
			return fmt.Errorf("auth: unknown transport %q", t)
		}
	}
	if c.CookieEnabled() && c.CookieName == "" {
		return errors.New("auth: cookie transport requires a cookie name")
	}
	if c.CSRFEnabled {
		if c.CSRFCookieName == "" {
			return errors.New("auth: csrf cookie name cannot be empty")
		}
		if c.CookieEnabled() && c.CSRFCookieName == c.CookieName {
			return errors.New("auth: csrf cookie name must differ from session cookie name")
		}
	}
	return nil
}

// CookieEnabled reports whether the cookie transport is accepted.
func (c Config) CookieEnabled() bool { return c.hasTransport(TransportCookie) }

// BearerEnabled reports whether the bearer transport is accepted.
func (c Config) BearerEnabled() bool { return c.hasTransport(TransportBearer) }

func (c Config) hasTransport(name string) bool {
	for _, t := range c.Transports {
		if t == name {
			return true
		}
	}
	return false
}

func normalizeAlgorithm(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "", "hs256":
		return "hs256", nil
	case "eddsa", "ed25519":
		return "eddsa", nil
	default:
		return "", fmt.Errorf("auth: unknown jwt algorithm %q", v)
	}
}

func parseSameSite(v string) (http.SameSite, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "lax", "":
		return http.SameSiteLaxMode, nil
	case "strict":
		return http.SameSiteStrictMode, nil
	case "none":
		return http.SameSiteNoneMode, nil
	default:
		return 0, fmt.Errorf("AUTH_COOKIE_SAMESITE: unknown value %q", v)
	}
}

func setString(dst *string, key string) {
	if v := os.Getenv(key); v != "" {
		*dst = v
	}
}

func envDuration(key string, def time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return d, nil
}

func envInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", key, err)
	}
	return n, nil
}

func envBool(key string, def bool) (bool, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s: %w", key, err)
	}
	return b, nil
}

func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
