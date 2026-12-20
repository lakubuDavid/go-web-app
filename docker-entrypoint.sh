#!/bin/sh
set -eu

DATA_DIR="${DATA_DIR:-./data}"
mkdir -p "$DATA_DIR/db" "$DATA_DIR/uploads" "$DATA_DIR/logs"

if [ "${RUN_MIGRATIONS:-true}" = "true" ]; then
  goose -dir lib/auth/migrations -table goose_auth_version up
  goose -dir internal/db/migrations up
fi

if [ "${SEED_ON_START:-false}" = "true" ]; then
  if [ "${DB_DRIVER:-sqlite}" = "sqlite" ] && [ -f internal/db/seed.sql ]; then
    sqlite3 "${DATABASE_URL:-$DATA_DIR/db/app.db}" < internal/db/seed.sql
  else
    echo "docker-entrypoint: seed skipped (requires sqlite and internal/db/seed.sql)" >&2
  fi
fi

exec ./api --host "${SERVICE_HOST:-0.0.0.0}" --port "${SERVICE_PORT:-8080}"
