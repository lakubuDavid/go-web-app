package lib

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"

	"go.lakubudavid.me/go-web-app/lib/auth"
	"go.lakubudavid.me/go-web-app/lib/jobs"
	"go.lakubudavid.me/go-web-app/lib/logging"
	"go.lakubudavid.me/go-web-app/lib/middlewares"
	"go.lakubudavid.me/go-web-app/lib/uploads"
)

// Config is the application configuration. Precedence is code options >
// environment > DefaultConfig.
type Config struct {
	Name    string
	Version string
	Env     string

	Database  DatabaseConfig
	Auth      auth.Config
	OpenAPI   OpenAPIConfig
	RateLimit middlewares.RateLimitConfig
	Cache     middlewares.CacheConfig
	Logging   middlewares.LoggingConfig
	Audit     middlewares.AuditConfig
	Uploads   uploads.Config
	Jobs      jobs.Config
	Logs      logging.Config
}

// DatabaseConfig selects the database driver and connection. The driver
// package must be registered by the binary, e.g. a blank import in cmd.
type DatabaseConfig struct {
	Driver          string
	DSN             string
	MaxOpenConns    int
	MaxIdleConns    int
	ConnMaxLifetime time.Duration
}

// ConfigOption overrides values after the environment has been applied.
type ConfigOption func(*Config)

func WithName(name string) ConfigOption {
	return func(c *Config) { c.Name = name }
}

func WithDatabase(fn func(*DatabaseConfig)) ConfigOption {
	return func(c *Config) { fn(&c.Database) }
}

func WithAuth(fn func(*auth.Config)) ConfigOption {
	return func(c *Config) { fn(&c.Auth) }
}

func WithOpenAPI(fn func(*OpenAPIConfig)) ConfigOption {
	return func(c *Config) { fn(&c.OpenAPI) }
}

func WithRateLimit(fn func(*middlewares.RateLimitConfig)) ConfigOption {
	return func(c *Config) { fn(&c.RateLimit) }
}

func WithCache(fn func(*middlewares.CacheConfig)) ConfigOption {
	return func(c *Config) { fn(&c.Cache) }
}

func WithLogging(fn func(*middlewares.LoggingConfig)) ConfigOption {
	return func(c *Config) { fn(&c.Logging) }
}

func WithAudit(fn func(*middlewares.AuditConfig)) ConfigOption {
	return func(c *Config) { fn(&c.Audit) }
}

func WithUploads(fn func(*uploads.Config)) ConfigOption {
	return func(c *Config) { fn(&c.Uploads) }
}

func WithJobs(fn func(*jobs.Config)) ConfigOption {
	return func(c *Config) { fn(&c.Jobs) }
}

func WithLogs(fn func(*logging.Config)) ConfigOption {
	return func(c *Config) { fn(&c.Logs) }
}

// ConfigFromEnv starts from defaults, overlays environment variables, applies
// code options, then validates the result once.
func ConfigFromEnv(opts ...ConfigOption) (Config, error) {
	authCfg, err := auth.OverlayEnv(auth.DefaultConfig())
	if err != nil {
		return Config{}, err
	}
	openAPI, err := OpenAPIConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	rateLimit, err := middlewares.RateLimitConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	cache, err := middlewares.CacheConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	requestLogging, err := middlewares.LoggingConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	audit, err := middlewares.AuditConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	uploadsCfg, err := uploads.ConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	jobsCfg, err := jobs.ConfigFromEnv()
	if err != nil {
		return Config{}, err
	}
	logsCfg, err := logging.ConfigFromEnv()
	if err != nil {
		return Config{}, err
	}

	cfg := Config{
		Name:    envOr("APP_NAME", "app"),
		Version: envOr("APP_VERSION", "0.1.0"),
		Env:     envOr("APP_ENV", "development"),
		Database: DatabaseConfig{
			Driver:          os.Getenv("DB_DRIVER"),
			DSN:             envOr("DATABASE_URL", os.Getenv("DB_DSN")),
			MaxOpenConns:    25,
			MaxIdleConns:    5,
			ConnMaxLifetime: 30 * time.Minute,
		},
		Auth:      authCfg,
		OpenAPI:   openAPI,
		RateLimit: rateLimit,
		Cache:     cache,
		Logging:   requestLogging,
		Audit:     audit,
		Uploads:   uploadsCfg,
		Jobs:      jobsCfg,
		Logs:      logsCfg,
	}

	if v := os.Getenv("DB_MAX_OPEN_CONNS"); v != "" {
		cfg.Database.MaxOpenConns, err = strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("DB_MAX_OPEN_CONNS: %w", err)
		}
	}
	if v := os.Getenv("DB_MAX_IDLE_CONNS"); v != "" {
		cfg.Database.MaxIdleConns, err = strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("DB_MAX_IDLE_CONNS: %w", err)
		}
	}
	if v := os.Getenv("DB_CONN_MAX_LIFETIME"); v != "" {
		cfg.Database.ConnMaxLifetime, err = time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("DB_CONN_MAX_LIFETIME: %w", err)
		}
	}

	for _, opt := range opts {
		opt(&cfg)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate rejects configurations that would fail at startup or runtime.
func (c Config) Validate() error {
	if err := c.Auth.Validate(); err != nil {
		return err
	}
	if err := c.OpenAPI.Validate(); err != nil {
		return err
	}
	if err := c.RateLimit.Validate(); err != nil {
		return err
	}
	if err := c.Cache.Validate(); err != nil {
		return err
	}
	if err := c.Audit.Validate(); err != nil {
		return err
	}
	if err := c.Uploads.Validate(); err != nil {
		return err
	}
	if err := c.Jobs.Validate(); err != nil {
		return err
	}
	if err := c.Logs.Validate(); err != nil {
		return err
	}
	return nil
}

// IsDev reports whether the app runs in development mode.
func (c Config) IsDev() bool { return c.Env == "development" }

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

var errNoDriver = errors.New("lib: database driver is required")
