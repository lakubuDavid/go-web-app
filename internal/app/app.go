package app

import (
	"errors"

	"go.lakubudavid.me/go-web-app/internal/services"
	"go.lakubudavid.me/go-web-app/lib"
	"go.lakubudavid.me/go-web-app/lib/jobs"
	"go.lakubudavid.me/go-web-app/lib/uploads"
)

// App embeds the shared plumbing and owns project-only services.
type App struct {
	*lib.App

	CarService *services.CarService
	Uploads    *uploads.Service
	Jobs       *jobs.Service

	cfg lib.Config
}

// New builds the app shell; no I/O happens here.
func New(cfg lib.Config) *App {
	return &App{App: lib.NewApp(cfg), cfg: cfg}
}

// InitServices constructs project services after the logger and database are
// ready.
func (a *App) InitServices() error {
	if a.Log == nil {
		return errors.New("app: logger not set")
	}
	if a.DB == nil {
		return errors.New("app: database not connected")
	}
	a.CarService = services.NewCarService(a.DB, a.Log)
	uploadSvc, err := uploads.New(a.cfg.Uploads, a.Log)
	if err != nil {
		return err
	}
	a.Uploads = uploadSvc
	jobsSvc, err := jobs.New(a.cfg.Jobs, a.Log)
	if err != nil {
		return err
	}
	a.Jobs = jobsSvc
	return nil
}
