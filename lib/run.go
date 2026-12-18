package lib

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2/humacli"
)

// Run starts the app's HTTP server through Huma's CLI. The CLI parses --host
// and --port (or SERVICE_HOST / SERVICE_PORT) and handles SIGINT/SIGTERM by
// invoking the graceful shutdown hook. Run blocks until the server stops.
func (a *App) Run() {
	log := a.Log
	if log == nil {
		log = slog.Default()
	}

	type options struct {
		Host string `doc:"Host to listen on" default:"127.0.0.1"`
		Port int    `short:"p" doc:"Port to listen on" default:"8080"`
	}

	cli := humacli.New(func(hooks humacli.Hooks, opts *options) {
		addr := net.JoinHostPort(opts.Host, strconv.Itoa(opts.Port))
		srv := &http.Server{
			Addr:              addr,
			Handler:           a.Router,
			ReadHeaderTimeout: 5 * time.Second,
		}

		hooks.OnStart(func() {
			log.Info("lib: server listening", "addr", addr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Error("lib: server stopped", "error", err)
			}
		})
		hooks.OnStop(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := srv.Shutdown(ctx); err != nil {
				log.Error("lib: server shutdown", "error", err)
			}
		})
	})

	cli.Root().Use = "app"
	cli.Run()
}
