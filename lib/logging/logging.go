package logging

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/natefinch/lumberjack.v2"
)

// Config controls the application's slog destination and rotation. Output
// defaults to ./data/logs/app.log with rotation off.
type Config struct {
	Level      string // debug, info, warn, error
	Format     string // text, json
	Output     string // file, stdout, both
	Dir        string
	File       string
	Rotation   bool
	MaxSizeMB  int
	MaxBackups int
	MaxAgeDays int
	Compress   bool
}

// DefaultConfig writes JSON logs to ./data/logs/app.log without rotation.
func DefaultConfig() Config {
	return Config{
		Level:      "info",
		Format:     "json",
		Output:     "file",
		Dir:        "./data/logs",
		File:       "app.log",
		Rotation:   false,
		MaxSizeMB:  50,
		MaxBackups: 10,
		MaxAgeDays: 30,
		Compress:   true,
	}
}

// ConfigFromEnv overlays LOG_* variables on the defaults.
func ConfigFromEnv() (Config, error) {
	cfg := DefaultConfig()
	var err error
	if v := os.Getenv("LOG_LEVEL"); v != "" {
		cfg.Level = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("LOG_FORMAT"); v != "" {
		cfg.Format = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("LOG_OUTPUT"); v != "" {
		cfg.Output = strings.ToLower(strings.TrimSpace(v))
	}
	if v := os.Getenv("LOG_DIR"); v != "" {
		cfg.Dir = strings.TrimSpace(v)
	}
	if v := os.Getenv("LOG_FILE"); v != "" {
		cfg.File = strings.TrimSpace(v)
	}
	if v := os.Getenv("LOG_ROTATION"); v != "" {
		if cfg.Rotation, err = strconv.ParseBool(v); err != nil {
			return Config{}, fmt.Errorf("LOG_ROTATION: %w", err)
		}
	}
	if v := os.Getenv("LOG_MAX_SIZE_MB"); v != "" {
		if cfg.MaxSizeMB, err = strconv.Atoi(v); err != nil {
			return Config{}, fmt.Errorf("LOG_MAX_SIZE_MB: %w", err)
		}
	}
	if v := os.Getenv("LOG_MAX_BACKUPS"); v != "" {
		if cfg.MaxBackups, err = strconv.Atoi(v); err != nil {
			return Config{}, fmt.Errorf("LOG_MAX_BACKUPS: %w", err)
		}
	}
	if v := os.Getenv("LOG_MAX_AGE_DAYS"); v != "" {
		if cfg.MaxAgeDays, err = strconv.Atoi(v); err != nil {
			return Config{}, fmt.Errorf("LOG_MAX_AGE_DAYS: %w", err)
		}
	}
	if v := os.Getenv("LOG_COMPRESS"); v != "" {
		if cfg.Compress, err = strconv.ParseBool(v); err != nil {
			return Config{}, fmt.Errorf("LOG_COMPRESS: %w", err)
		}
	}
	return cfg, nil
}

// Validate rejects unusable logging configurations.
func (c Config) Validate() error {
	switch strings.ToLower(c.Level) {
	case "debug", "info", "warn", "error":
	default:
		return fmt.Errorf("logging: invalid level %q", c.Level)
	}
	switch strings.ToLower(c.Format) {
	case "text", "json":
	default:
		return fmt.Errorf("logging: invalid format %q", c.Format)
	}
	switch strings.ToLower(c.Output) {
	case "file", "stdout", "both":
	default:
		return fmt.Errorf("logging: invalid output %q", c.Output)
	}
	if strings.EqualFold(c.Output, "file") || strings.EqualFold(c.Output, "both") {
		if strings.TrimSpace(c.Dir) == "" {
			return errors.New("logging: dir is required for file output")
		}
		if strings.TrimSpace(c.File) == "" || filepath.Base(c.File) != c.File || c.File == "." || c.File == ".." {
			return fmt.Errorf("logging: invalid file name %q", c.File)
		}
	}
	if c.Rotation {
		if c.MaxSizeMB <= 0 {
			return errors.New("logging: max size mb must be positive when rotation is enabled")
		}
		if c.MaxBackups < 0 || c.MaxAgeDays < 0 {
			return errors.New("logging: rotation backups and age cannot be negative")
		}
	}
	return nil
}

// New builds a slog logger and its closer. The caller must close the returned
// closer during shutdown.
func New(cfg Config) (*slog.Logger, io.Closer, error) {
	if err := cfg.Validate(); err != nil {
		return nil, nil, err
	}
	var level slog.Level
	switch strings.ToLower(cfg.Level) {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}
	w, closer, err := openWriter(cfg)
	if err != nil {
		return nil, nil, err
	}
	opts := &slog.HandlerOptions{Level: level}
	var handler slog.Handler
	if strings.EqualFold(cfg.Format, "text") {
		handler = slog.NewTextHandler(w, opts)
	} else {
		handler = slog.NewJSONHandler(w, opts)
	}
	return slog.New(handler), closer, nil
}

func openWriter(cfg Config) (io.Writer, io.Closer, error) {
	output := strings.ToLower(cfg.Output)
	if output == "stdout" {
		return os.Stdout, nopCloser{}, nil
	}
	if err := os.MkdirAll(cfg.Dir, 0o750); err != nil {
		return nil, nil, fmt.Errorf("logging: create dir: %w", err)
	}
	path := filepath.Join(cfg.Dir, cfg.File)

	var file io.Writer
	var closer io.Closer
	if cfg.Rotation {
		rotator := &lumberjack.Logger{
			Filename:   path,
			MaxSize:    cfg.MaxSizeMB,
			MaxBackups: cfg.MaxBackups,
			MaxAge:     cfg.MaxAgeDays,
			Compress:   cfg.Compress,
		}
		file = rotator
		closer = rotator
	} else {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return nil, nil, fmt.Errorf("logging: open file: %w", err)
		}
		file = f
		closer = f
	}
	if output == "both" {
		return io.MultiWriter(os.Stdout, file), closer, nil
	}
	return file, closer, nil
}

type nopCloser struct{}

func (nopCloser) Close() error { return nil }
