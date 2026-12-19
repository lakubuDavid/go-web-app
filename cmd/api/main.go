package main

import (
	"context"
	"errors"
	"log/slog"
	"os"

	"github.com/joho/godotenv"
	_ "modernc.org/sqlite"

	"go.lakubudavid.me/go-web-app/internal/app"
	"go.lakubudavid.me/go-web-app/internal/routes"
	"go.lakubudavid.me/go-web-app/lib"
	"go.lakubudavid.me/go-web-app/lib/auth"
	"go.lakubudavid.me/go-web-app/lib/logging"
	"go.lakubudavid.me/go-web-app/lib/uploads"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if err := loadEnv(); err != nil {
		return err
	}
	cfg, err := lib.ConfigFromEnv(
		lib.WithOpenAPI(func(c *lib.OpenAPIConfig) {
			c.Enabled = true
			c.Protected = false
		}))
	if err != nil {
		return err
	}

	log, logCloser, err := logging.New(cfg.Logs)
	if err != nil {
		return err
	}
	defer func() { _ = logCloser.Close() }()

	a := app.New(cfg)
	a.SetLogger(log)
	defer func() { _ = a.Close() }()

	ctx := context.Background()
	if err := a.ConnectDatabase(ctx, cfg.Database); err != nil {
		return err
	}
	if err := a.InitAuth(cfg.Auth); err != nil {
		return err
	}
	if err := a.InitServices(); err != nil {
		return err
	}
	if err := a.SetupMiddlewares(cfg); err != nil {
		return err
	}

	auth.RegisterRoutes(a.API, auth.Deps{Service: a.Auth, Log: a.Log})
	uploads.RegisterRoutes(a.API, uploads.Deps{Service: a.Uploads, Auth: a.Auth, Log: a.Log})
	routes.RegisterCarRoutes(a)

	if err := lib.WithStaticServer(a.Router, lib.StaticServerOptions{
		Root:       "/",
		TargetPath: "./web",
		IsSPA:      true,
	}); err != nil {
		return err
	}

	jobsCtx, stopJobs := context.WithCancel(context.Background())
	jobsDone := make(chan struct{})
	if a.Jobs.Enabled() {
		go func() {
			defer close(jobsDone)
			if err := a.Jobs.Run(jobsCtx); err != nil {
				log.Error("jobs: worker stopped", "error", err)
			}
		}()
	} else {
		close(jobsDone)
	}
	defer func() {
		stopJobs()
		<-jobsDone
		_ = a.Jobs.Close()
	}()

	a.Run()
	return nil
}

// loadEnv loads .env.local before .env so local overrides win while real
// process environment variables still take precedence over both files.
func loadEnv() error {
	for _, path := range []string{".env.local", ".env"} {
		if err := godotenv.Load(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
