package app

import (
	"errors"

	"go.lakubudavid.me/go-web-app/internal/services"
	"go.lakubudavid.me/go-web-app/lib"
)

// App embeds the shared plumbing and owns project-only services.
type App struct {
	*lib.App

	CarService *services.CarService
}

// New builds the app shell; no I/O happens here.
func New(cfg lib.Config) *App {
	return &App{App: lib.NewApp(cfg)}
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
	return nil
}
