package auth

import (
	"testing"
	"time"
)

func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.JWTAlgorithm != "hs256" || cfg.AccessTTL != 15*time.Minute || cfg.SessionTTL != 7*24*time.Hour {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if cfg.PasswordMin != 12 || cfg.PasswordMax != 128 {
		t.Fatalf("password policy: %d..%d", cfg.PasswordMin, cfg.PasswordMax)
	}
	if !cfg.CookieEnabled() || !cfg.BearerEnabled() {
		t.Fatal("both transports should be enabled by default")
	}
	// Defaults alone are not runnable without a secret: Validate must say so.
	if err := cfg.Validate(); err == nil {
		t.Fatal("Validate accepted an empty secret")
	}
}

func TestConfigFromEnvOverlaysDefaults(t *testing.T) {
	t.Setenv("AUTH_SECRET", "01234567890123456789012345678901")
	t.Setenv("AUTH_ACCESS_TTL", "5m")
	t.Setenv("AUTH_PASSWORD_MIN", "16")
	t.Setenv("AUTH_TRANSPORTS", "bearer")
	t.Setenv("AUTH_COOKIE_SECURE", "true")
	t.Setenv("AUTH_LOCK_AFTER", "0")
	t.Setenv("AUTH_ARGON2_MEMORY", "4096")

	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AccessTTL != 5*time.Minute || cfg.PasswordMin != 16 || !cfg.CookieSecure || cfg.LockAfter != 0 || cfg.Argon2.Memory != 4096 {
		t.Fatalf("overlay failed: %+v", cfg)
	}
	if cfg.CookieEnabled() || !cfg.BearerEnabled() {
		t.Fatalf("transports = %v", cfg.Transports)
	}
	// Untouched values keep their default.
	if cfg.PasswordMax != 128 || cfg.Argon2.Time != 3 {
		t.Fatalf("defaults clobbered: %+v", cfg)
	}
}

func TestConfigFromEnvRejectsBadValues(t *testing.T) {
	cases := map[string]string{
		"AUTH_ACCESS_TTL":      "soon",
		"AUTH_PASSWORD_MIN":    "ten",
		"AUTH_JWT_ALG":         "rs256",
		"AUTH_COOKIE_SAMESITE": "sideways",
		"AUTH_ACCESS_TTL2":     "",
	}
	for key, val := range cases {
		if key == "AUTH_ACCESS_TTL2" {
			continue
		}
		t.Run(key, func(t *testing.T) {
			t.Setenv("AUTH_SECRET", "01234567890123456789012345678901")
			t.Setenv(key, val)
			if _, err := ConfigFromEnv(); err == nil {
				t.Fatalf("%s=%q accepted", key, val)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	base := func() Config {
		cfg := DefaultConfig()
		cfg.Secret = "01234567890123456789012345678901"
		return cfg
	}

	if err := base().Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	tests := map[string]func(*Config){
		"short secret":      func(c *Config) { c.Secret = "short" },
		"eddsa no key":      func(c *Config) { c.JWTAlgorithm = "eddsa" },
		"unknown algorithm": func(c *Config) { c.JWTAlgorithm = "hs512" },
		"short password":    func(c *Config) { c.PasswordMin = 4 },
		"max below min":     func(c *Config) { c.PasswordMax = 8 },
		"zero session ttl":  func(c *Config) { c.SessionTTL = 0 },
		"no transports":     func(c *Config) { c.Transports = nil },
		"unknown transport": func(c *Config) { c.Transports = []string{"query"} },
		"empty cookie name": func(c *Config) { c.CookieName = "" },
		"empty role":        func(c *Config) { c.DefaultRole = "" },
	}
	for name, mutate := range tests {
		t.Run(name, func(t *testing.T) {
			cfg := base()
			mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
}
