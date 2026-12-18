package uploads

import (
	"errors"
	"fmt"
	"mime"
	"os"
	"strconv"
	"strings"
)

// Config controls file uploads. Enabled is off by default so uploads are opt-in.
type Config struct {
	Enabled      bool
	Driver       string // "local"
	Dir          string // local storage directory
	MaxBytes     int64  // per-file limit
	AllowedTypes []string
	URLPrefix    string // public path prefix, e.g. /uploads
	PublicRead   bool   // GET /uploads/{name} is public when true
}

// DefaultConfig returns uploads disabled with safe image defaults.
func DefaultConfig() Config {
	return Config{
		Enabled:      false,
		Driver:       "local",
		Dir:          "./data/uploads",
		MaxBytes:     10 << 20,
		AllowedTypes: []string{"image/jpeg", "image/png", "image/webp", "image/gif"},
		URLPrefix:    "/uploads",
		PublicRead:   true,
	}
}

// ConfigFromEnv overlays UPLOADS_* variables on the defaults.
func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()
	var err error

	if v := os.Getenv("UPLOADS_ENABLED"); v != "" {
		if cfg.Enabled, err = strconv.ParseBool(v); err != nil {
			return Config{}, fmt.Errorf("UPLOADS_ENABLED: %w", err)
		}
	}
	if v := os.Getenv("UPLOADS_DRIVER"); v != "" {
		cfg.Driver = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("UPLOADS_DIR"); v != "" {
		cfg.Dir = strings.TrimSpace(v)
	}
	if v := os.Getenv("UPLOADS_MAX_BYTES"); v != "" {
		if cfg.MaxBytes, err = strconv.ParseInt(v, 10, 64); err != nil {
			return Config{}, fmt.Errorf("UPLOADS_MAX_BYTES: %w", err)
		}
	}
	if v := os.Getenv("UPLOADS_ALLOWED_TYPES"); v != "" {
		cfg.AllowedTypes = nil
		for _, t := range splitCSV(v) {
			cfg.AllowedTypes = append(cfg.AllowedTypes, strings.ToLower(t))
		}
	}
	if v := os.Getenv("UPLOADS_URL_PREFIX"); v != "" {
		cfg.URLPrefix = strings.TrimSpace(v)
	}
	if v := os.Getenv("UPLOADS_PUBLIC_READ"); v != "" {
		if cfg.PublicRead, err = strconv.ParseBool(v); err != nil {
			return Config{}, fmt.Errorf("UPLOADS_PUBLIC_READ: %w", err)
		}
	}
	return cfg, nil
}

// Validate rejects unusable configurations. Disabled uploads are valid even
// with zero fields so callers can keep the feature completely off.
func (c Config) Validate() error {
	if !c.Enabled {
		return nil
	}
	switch strings.ToLower(strings.TrimSpace(c.Driver)) {
	case "local":
	default:
		return fmt.Errorf("uploads: unknown driver %q", c.Driver)
	}
	if strings.TrimSpace(c.Dir) == "" {
		return errors.New("uploads: dir is required for local driver")
	}
	if c.MaxBytes <= 0 {
		return errors.New("uploads: max bytes must be positive")
	}
	if len(c.AllowedTypes) == 0 {
		return errors.New("uploads: at least one allowed type is required")
	}
	for _, raw := range c.AllowedTypes {
		t := strings.ToLower(strings.TrimSpace(raw))
		if t == "" || !strings.Contains(t, "/") {
			return fmt.Errorf("uploads: invalid allowed type %q", raw)
		}
		mt, _, err := mime.ParseMediaType(t)
		if err != nil || mt == "" || mt != t {
			return fmt.Errorf("uploads: allowed type %q must be a bare media type", raw)
		}
	}
	prefix := strings.TrimSpace(c.URLPrefix)
	if prefix == "" || prefix == "/" || !strings.HasPrefix(prefix, "/") || strings.ContainsAny(prefix, " \t\n?&#") {
		return fmt.Errorf("uploads: invalid url prefix %q", c.URLPrefix)
	}
	return nil
}

func (c *Config) normalize() {
	c.Driver = strings.ToLower(strings.TrimSpace(c.Driver))
	c.Dir = strings.TrimSpace(c.Dir)
	c.URLPrefix = strings.TrimRight(strings.TrimSpace(c.URLPrefix), "/")
	for i, t := range c.AllowedTypes {
		c.AllowedTypes[i] = strings.ToLower(strings.TrimSpace(t))
	}
}

func splitCSV(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
