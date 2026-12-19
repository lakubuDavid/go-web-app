package jobs

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// Config controls the Redis-backed job queue and workflow engine. Disabled by
// default so local setups do not require Redis unless jobs are opted in.
type Config struct {
	Enabled           bool
	RedisURL          string
	Queue             string
	Concurrency       int
	MaxRetries        int
	Backoff           time.Duration
	MaxBackoff        time.Duration
	VisibilityTimeout time.Duration
	PollInterval      time.Duration
	WorkflowTTL       time.Duration
}

// DefaultConfig returns disabled jobs with conservative Redis defaults.
func DefaultConfig() Config {
	return Config{
		Enabled:           false,
		RedisURL:          "redis://127.0.0.1:6379/0",
		Queue:             "default",
		Concurrency:       4,
		MaxRetries:        3,
		Backoff:           time.Second,
		MaxBackoff:        time.Minute,
		VisibilityTimeout: time.Minute,
		PollInterval:      250 * time.Millisecond,
		WorkflowTTL:       24 * time.Hour,
	}
}

// ConfigFromEnv overlays JOBS_* variables (and REDIS_URL as a fallback for
// JOBS_REDIS_URL) on the defaults.
func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()
	var err error

	if v := os.Getenv("JOBS_ENABLED"); v != "" {
		if cfg.Enabled, err = strconv.ParseBool(v); err != nil {
			return Config{}, fmt.Errorf("JOBS_ENABLED: %w", err)
		}
	}
	if v := os.Getenv("JOBS_REDIS_URL"); v != "" {
		cfg.RedisURL = strings.TrimSpace(v)
	} else if v := os.Getenv("REDIS_URL"); v != "" {
		cfg.RedisURL = strings.TrimSpace(v)
	}
	if v := os.Getenv("JOBS_QUEUE"); v != "" {
		cfg.Queue = strings.TrimSpace(v)
	}
	if v := os.Getenv("JOBS_CONCURRENCY"); v != "" {
		if cfg.Concurrency, err = strconv.Atoi(v); err != nil {
			return Config{}, fmt.Errorf("JOBS_CONCURRENCY: %w", err)
		}
	}
	if v := os.Getenv("JOBS_MAX_RETRIES"); v != "" {
		if cfg.MaxRetries, err = strconv.Atoi(v); err != nil {
			return Config{}, fmt.Errorf("JOBS_MAX_RETRIES: %w", err)
		}
	}
	for _, spec := range []struct {
		dst *time.Duration
		key string
	}{
		{&cfg.Backoff, "JOBS_BACKOFF"},
		{&cfg.MaxBackoff, "JOBS_MAX_BACKOFF"},
		{&cfg.VisibilityTimeout, "JOBS_VISIBILITY_TIMEOUT"},
		{&cfg.PollInterval, "JOBS_POLL_INTERVAL"},
		{&cfg.WorkflowTTL, "JOBS_WORKFLOW_TTL"},
	} {
		if v := os.Getenv(spec.key); v != "" {
			if *spec.dst, err = time.ParseDuration(v); err != nil {
				return Config{}, fmt.Errorf("%s: %w", spec.key, err)
			}
		}
	}
	return cfg, nil
}

// Validate rejects jobs configs that cannot run. Disabled configs are valid
// even when the remaining fields are zero.
func (c Config) Validate() error {
	cfg := c
	cfg.normalize()
	if !cfg.Enabled {
		return nil
	}
	if _, err := redis.ParseURL(cfg.RedisURL); err != nil {
		return fmt.Errorf("jobs: invalid redis url: %w", err)
	}
	if cfg.Queue == "" || strings.ContainsAny(cfg.Queue, " \t\n:*?&") {
		return fmt.Errorf("jobs: invalid queue name %q", c.Queue)
	}
	if cfg.Concurrency <= 0 {
		return errors.New("jobs: concurrency must be positive")
	}
	if cfg.MaxRetries < 0 {
		return errors.New("jobs: max retries cannot be negative")
	}
	if cfg.Backoff <= 0 || cfg.MaxBackoff < cfg.Backoff {
		return errors.New("jobs: backoff must be positive and <= max backoff")
	}
	if cfg.VisibilityTimeout <= 0 {
		return errors.New("jobs: visibility timeout must be positive")
	}
	if cfg.PollInterval <= 0 {
		return errors.New("jobs: poll interval must be positive")
	}
	if cfg.WorkflowTTL <= 0 {
		return errors.New("jobs: workflow ttl must be positive")
	}
	return nil
}

func (c *Config) normalize() {
	c.RedisURL = strings.TrimSpace(c.RedisURL)
	c.Queue = strings.TrimSpace(c.Queue)
}
