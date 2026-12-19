package lib

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"go.lakubudavid.me/go-web-app/lib/auth"
	"go.lakubudavid.me/go-web-app/lib/middlewares"
	"go.lakubudavid.me/go-web-app/lib/models"
)

// App owns the shared plumbing: logger, database, router, huma API and auth.
// Project apps embed it and add their own services.
type App struct {
	Log     *slog.Logger
	DB      *sql.DB
	Router  chi.Router
	API     huma.API
	Auth    *auth.Service
	Auditor *middlewares.Auditor

	driver      string
	middlewares atomic.Pointer[middlewareChain]
}

// middlewareChain is swapped atomically so SetupMiddlewares can run after
// NewApp. Huma registers its OpenAPI and docs routes inside NewApp, and chi
// panics on Use after any route exists; one dispatcher installed at NewApp
// time lets the rest of the chain be configured later.
type middlewareChain struct {
	handler func(http.Handler) http.Handler
}

// NewApp allocates the app shell: router and huma API. No I/O happens here.
func NewApp(cfg Config) *App {
	router := chi.NewRouter()
	app := &App{}
	router.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			chain := app.middlewares.Load()
			if chain == nil {
				next.ServeHTTP(w, r)
				return
			}
			chain.handler(next).ServeHTTP(w, r)
		})
	})
	if cfg.OpenAPI.Enabled && cfg.OpenAPI.Protected {
		router.Use(app.protectOpenAPI)
	}
	apiCfg := huma.DefaultConfig(cfg.Name, cfg.Version)
	if cfg.OpenAPI.Enabled {
		apiCfg.OpenAPIPath = openAPISpecPath
		apiCfg.DocsPath = openAPIDocsPath
		apiCfg.SchemasPath = openAPISchemasPath
		apiCfg.DocsRenderer = huma.DocsRendererScalar
	} else {
		apiCfg.OpenAPIPath = ""
		apiCfg.DocsPath = ""
		apiCfg.SchemasPath = ""
	}
	api := humachi.New(router, apiCfg)
	app.Router = router
	app.API = api
	return app
}

// SetLogger sets the structured logger used by lib components.
func (a *App) SetLogger(log *slog.Logger) {
	if log == nil {
		log = slog.Default()
	}
	a.Log = log
}

// ConnectDatabase opens and pings the database. The driver must already be
// registered by the binary.
func (a *App) ConnectDatabase(ctx context.Context, cfg DatabaseConfig) error {
	if cfg.Driver == "" {
		return errNoDriver
	}
	db, err := sql.Open(cfg.Driver, cfg.DSN)
	if err != nil {
		return fmt.Errorf("lib: open database: %w", err)
	}
	if cfg.MaxOpenConns > 0 {
		db.SetMaxOpenConns(cfg.MaxOpenConns)
	}
	if cfg.MaxIdleConns > 0 {
		db.SetMaxIdleConns(cfg.MaxIdleConns)
	}
	if cfg.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(cfg.ConnMaxLifetime)
	}

	pingCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		_ = db.Close()
		return fmt.Errorf("lib: ping database: %w", err)
	}

	a.DB = db
	a.driver = cfg.Driver
	return nil
}

// InitAuth builds the auth service. When cfg.Dialect is empty it is derived
// from the connected driver, so postgres gets $n placeholders without config.
func (a *App) InitAuth(cfg auth.Config) error {
	if a.Log == nil {
		return errors.New("lib: logger not set")
	}
	if a.DB == nil {
		return errors.New("lib: database not connected")
	}
	if cfg.Dialect == "" {
		cfg.Dialect = models.DialectForDriver(a.driver)
	}
	svc, err := auth.New(a.DB, cfg, a.Log)
	if err != nil {
		return err
	}
	a.Auth = svc
	return nil
}

// SetupMiddlewares installs the builtin chain on the router: request IDs,
// panic recovery, request logging, rate limiting, audit and response caching.
// Each piece checks its Enabled flag, so passing a default Config turns on
// logging, audit and rate limiting while cache stays opt-in. Call it after
// NewApp and before registering routes so chi gives every route the chain.
func (a *App) SetupMiddlewares(cfg Config) error {
	if a.Log == nil {
		return errors.New("lib: logger not set")
	}
	if err := cfg.RateLimit.Validate(); err != nil {
		return err
	}
	if err := cfg.Cache.Validate(); err != nil {
		return err
	}
	if err := cfg.Audit.Validate(); err != nil {
		return err
	}
	auditor, err := middlewares.NewAuditor(cfg.Audit, a.Log)
	if err != nil {
		return err
	}
	limiter, err := middlewares.NewMemoryLimiter(cfg.RateLimit)
	if err != nil {
		_ = auditor.Close()
		return err
	}
	cache := middlewares.NewMemoryCache(cfg.Cache.MaxEntries)

	if a.Auditor != nil {
		_ = a.Auditor.Close()
	}
	a.Auditor = auditor
	a.middlewares.Store(&middlewareChain{handler: middlewares.Chain(
		middlewares.RequestID(),
		middlewares.RequestLog(cfg.Logging, a.Log),
		middlewares.RateLimit(limiter, cfg.RateLimit, a.Log),
		middlewares.Audit(auditor),
		auth.CSRF(cfg.Auth),
		middlewares.Recover(a.Log),
		middlewares.Cache(cache, cfg.Cache, a.Log),
	)})
	return nil
}

// Close releases the database connection pool and audit sink.
func (a *App) Close() error {
	var errs []error
	if a.Auditor != nil {
		if err := a.Auditor.Close(); err != nil {
			errs = append(errs, err)
		}
		a.Auditor = nil
	}
	if a.DB != nil {
		if err := a.DB.Close(); err != nil {
			errs = append(errs, err)
		}
		a.DB = nil
	}
	return errors.Join(errs...)
}
