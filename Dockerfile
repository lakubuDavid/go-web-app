# syntax=docker/dockerfile:1

ARG GO_VERSION=1.27
ARG GOOSE_VERSION=v3.30.2

FROM golang:${GO_VERSION}-alpine AS build
WORKDIR /src
RUN apk add --no-cache ca-certificates
RUN GOBIN=/out/bin go install github.com/pressly/goose/v3/cmd/goose@${GOOSE_VERSION}

COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY lib ./lib
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/api ./cmd/api

FROM alpine:3.22
RUN apk add --no-cache ca-certificates tzdata sqlite \
    && addgroup -S app \
    && adduser -S -G app -H -h /app app

WORKDIR /app
COPY --from=build /out/api /app/api
COPY --from=build /out/bin/goose /usr/local/bin/goose
COPY web ./web
COPY --from=build /src/lib/auth/migrations ./lib/auth/migrations
COPY --from=build /src/internal/db/migrations ./internal/db/migrations
COPY --from=build /src/internal/db/seed.sql ./internal/db/seed.sql
COPY docker-entrypoint.sh /usr/local/bin/docker-entrypoint.sh
RUN chmod +x /usr/local/bin/docker-entrypoint.sh \
    && mkdir -p /app/data/db /app/data/uploads /app/data/logs \
    && chown -R app:app /app

USER app
ENV APP_ENV=production \
    SERVICE_HOST=0.0.0.0 \
    SERVICE_PORT=8080 \
    DB_DRIVER=sqlite \
    DATABASE_URL=./data/db/app.db \
    GOOSE_DRIVER=sqlite3 \
    GOOSE_DBSTRING=./data/db/app.db \
    LOG_OUTPUT=both

EXPOSE 8080
VOLUME ["/app/data"]

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/api/cars >/dev/null || exit 1

ENTRYPOINT ["docker-entrypoint.sh"]
