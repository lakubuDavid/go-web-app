---
title: Application logging
weight: 7
---

`lib/logging` builds the shared `*slog.Logger` used by `cmd`, request
logging, audit and services. It owns the destination, level, format and
optional file rotation. Request-log middleware configuration (`LOGGING_*`)
is separate — see [middlewares](middlewares.md).

## Usage

```go
log, closer, err := logging.New(cfg.Logs)
if err != nil {
    return err
}
defer func() { _ = closer.Close() }()
a := app.New(cfg)
a.SetLogger(log)
```

`cmd/api/main.go` does exactly this. `New` validates the config, creates the
log directory when file output is used, and returns a closer the caller must
close on shutdown (rotation flush, file handle).

## Configuration

See [configuration]({{< relref "/docs/concepts/configuration.md#application-logs-liblogging" >}}) for every
`LOG_*` variable and default. Summary:

- **Default**: JSON to `./data/logs/app.log` (`0750` dir, `0600` file), level
  `info`, no rotation.
- `LOG_OUTPUT=stdout` logs to stdout; `both` tees file + stdout. Use `both`
  locally so `mise run dev` shows logs in the terminal.
- `LOG_FORMAT=text` for human-readable local logs; `json` for aggregation.
- Rotation is opt-in (`LOG_ROTATION=true`) via
  [lumberjack](https://github.com/natefinch/lumberjack): size-based rotation
  with `LOG_MAX_SIZE_MB`, `LOG_MAX_BACKUPS`, `LOG_MAX_AGE_DAYS` and
  `LOG_COMPRESS`. Without rotation the file is a plain append target.

## API

| Symbol | Purpose |
|---|---|
| `Config` | Level, format, output, dir/file, rotation settings |
| `DefaultConfig()` | JSON file output, no rotation |
| `ConfigFromEnv()` | Overlays `LOG_*` variables on defaults (no validation) |
| `(Config).Validate()` | Rejects invalid level/format/output, missing dir/file for file output, and non-positive rotation settings |
| `New(cfg)` | `(logger, closer, error)` |

Code options: `lib.WithLogs(func(c *logging.Config) { ... })` on
`lib.Config` (`Logs` field). Invalid values fail startup through
`Config.Validate()`, never on first log line.

> [!NOTE]
> `APP_ENV` no longer selects the log format; it only drives
> `Config.IsDev()`. Use `LOG_FORMAT`/`LOG_OUTPUT`/`LOG_LEVEL` instead.
