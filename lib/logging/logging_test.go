package logging

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func clearEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{"LOG_LEVEL", "LOG_FORMAT", "LOG_OUTPUT", "LOG_DIR", "LOG_FILE", "LOG_ROTATION", "LOG_MAX_SIZE_MB", "LOG_MAX_BACKUPS", "LOG_MAX_AGE_DAYS", "LOG_COMPRESS"} {
		t.Setenv(key, "")
	}
}

func TestConfigDefaultEnvAndValidate(t *testing.T) {
	clearEnv(t)
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Output != "file" || cfg.Dir != "./data/logs" || cfg.File != "app.log" || cfg.Rotation || cfg.Format != "json" {
		t.Fatalf("defaults = %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default config invalid: %v", err)
	}

	t.Setenv("LOG_LEVEL", "DEBUG")
	t.Setenv("LOG_FORMAT", "text")
	t.Setenv("LOG_OUTPUT", "both")
	t.Setenv("LOG_DIR", "./tmp-logs")
	t.Setenv("LOG_FILE", "app.log")
	t.Setenv("LOG_ROTATION", "true")
	t.Setenv("LOG_MAX_SIZE_MB", "5")
	t.Setenv("LOG_MAX_BACKUPS", "3")
	t.Setenv("LOG_MAX_AGE_DAYS", "7")
	t.Setenv("LOG_COMPRESS", "false")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Level != "debug" || cfg.Format != "text" || cfg.Output != "both" || !cfg.Rotation || cfg.MaxSizeMB != 5 || cfg.MaxBackups != 3 || cfg.MaxAgeDays != 7 || cfg.Compress {
		t.Fatalf("env config = %+v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("env config invalid: %v", err)
	}

	t.Setenv("LOG_ROTATION", "maybe")
	if _, err := ConfigFromEnv(); err == nil {
		t.Error("bad LOG_ROTATION accepted")
	}

	bad := DefaultConfig()
	for i, mutate := range []func(*Config){
		func(c *Config) { c.Level = "verbose" },
		func(c *Config) { c.Format = "xml" },
		func(c *Config) { c.Output = "syslog" },
		func(c *Config) { c.Dir = "" },
		func(c *Config) { c.File = "../escape.log" },
		func(c *Config) { c.Rotation = true; c.MaxSizeMB = 0 },
		func(c *Config) { c.Rotation = true; c.MaxBackups = -1 },
	} {
		c := bad
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("case %d accepted invalid config: %+v", i, c)
		}
	}
}

func TestLoggerWritesFile(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	cfg := DefaultConfig()
	cfg.Dir = dir
	cfg.File = "app.log"
	cfg.Format = "json"
	cfg.Level = "debug"
	log, closer, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	log.Debug("debug message", "key", "value")
	log.Info("hello")
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("lines = %q", data)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &entry); err != nil {
		t.Fatal(err)
	}
	if entry["msg"] != "hello" || entry["level"] != "INFO" {
		t.Errorf("entry = %v", entry)
	}
	lines0 := strings.Split(strings.TrimSpace(string(data)), "\n")
	if !strings.Contains(lines0[0], `"msg":"debug message"`) {
		t.Errorf("debug line = %q", lines0[0])
	}
}

func TestLoggerTextLevelAndRotation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	cfg := DefaultConfig()
	cfg.Dir = dir
	cfg.Output = "file"
	cfg.Format = "text"
	cfg.Level = "warn"
	cfg.Rotation = true
	cfg.MaxSizeMB = 1
	cfg.MaxBackups = 2
	log, closer, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	log.Info("filtered")
	log.Warn("kept", "n", 1)
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "filtered") || !strings.Contains(string(data), "kept") {
		t.Errorf("text log = %q", data)
	}
}

func TestLoggerOutputStdoutAndInvalid(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Output = "stdout"
	log, closer, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if log == nil || closer == nil {
		t.Fatal("nil logger or closer")
	}
	if err := closer.Close(); err != nil {
		t.Fatal(err)
	}
	cfg.Output = "bogus"
	if _, _, err := New(cfg); err == nil {
		t.Error("invalid output accepted")
	}
}
