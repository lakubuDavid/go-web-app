package services

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"

	"go.lakubudavid.me/go-web-app/internal/models"
)

// CarService handles car listing operations.
type CarService struct {
	db  *sql.DB
	log *slog.Logger
}

// NewCarService builds the service.
func NewCarService(db *sql.DB, log *slog.Logger) *CarService {
	if log == nil {
		log = slog.Default()
	}
	return &CarService{db: db, log: log}
}

// GetCar returns one listing.
func (s *CarService) GetCar(ctx context.Context, id models.CarID) (models.Car, error) {
	car, err := models.GetCar(ctx, s.db, id)
	if err != nil {
		return models.Car{}, fmt.Errorf("services: get car %s: %w", id, err)
	}
	return car, nil
}

// ListCars returns a page of listings.
func (s *CarService) ListCars(ctx context.Context, limit, offset int) ([]models.Car, error) {
	cars, err := models.ListCars(ctx, s.db, limit, offset)
	if err != nil {
		return nil, fmt.Errorf("services: list cars: %w", err)
	}
	return cars, nil
}

// CreateCar creates a listing.
func (s *CarService) CreateCar(ctx context.Context, in models.CreateCarParams) (models.Car, error) {
	car, err := models.CreateCar(ctx, s.db, in)
	if err != nil {
		return models.Car{}, fmt.Errorf("services: create car: %w", err)
	}
	s.log.Info("car created", "car_id", car.ID)
	return car, nil
}

// UpdateCar updates a listing owned by actorID. Admins may edit any listing.
func (s *CarService) UpdateCar(ctx context.Context, car models.Car, actorID string, admin bool) (models.Car, error) {
	existing, err := models.GetCar(ctx, s.db, car.ID)
	if err != nil {
		return models.Car{}, fmt.Errorf("services: update car %s: %w", car.ID, err)
	}
	if !admin && existing.SellerID != actorID {
		return models.Car{}, models.ErrCarForbidden
	}
	car.SellerID = existing.SellerID
	updated, err := models.UpdateCar(ctx, s.db, car)
	if err != nil {
		return models.Car{}, fmt.Errorf("services: update car %s: %w", car.ID, err)
	}
	return updated, nil
}

// DeleteCar deletes a listing owned by actorID. Admins may delete any listing.
func (s *CarService) DeleteCar(ctx context.Context, id models.CarID, actorID string, admin bool) error {
	existing, err := models.GetCar(ctx, s.db, id)
	if err != nil {
		return fmt.Errorf("services: delete car %s: %w", id, err)
	}
	if !admin && existing.SellerID != actorID {
		return models.ErrCarForbidden
	}
	if err := models.DeleteCar(ctx, s.db, id); err != nil {
		return fmt.Errorf("services: delete car %s: %w", id, err)
	}
	return nil
}
