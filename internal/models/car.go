package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	libmodels "go.lakubudavid.me/go-web-app/lib/models"
)

// CarID identifies a car listing.
type CarID string

// ErrCarNotFound reports a missing listing.
var ErrCarNotFound = errors.New("models: car not found")

// ErrCarForbidden reports a listing owned by another user.
var ErrCarForbidden = errors.New("models: car forbidden")

// Car is a car listing.
type Car struct {
	ID          CarID     `json:"id" doc:"Car listing identifier" format:"uuid"`
	Make        string    `json:"make" doc:"Manufacturer" maxLength:"80"`
	Model       string    `json:"model" doc:"Model name" maxLength:"80"`
	Year        int       `json:"year" doc:"Model year" minimum:"1900" maximum:"2100"`
	Price       int64     `json:"price" doc:"Price in whole US dollars" minimum:"0"`
	Mileage     int       `json:"mileage" doc:"Mileage in miles" minimum:"0"`
	Description string    `json:"description" doc:"Listing description" maxLength:"2000"`
	ImageURL    string    `json:"imageUrl" doc:"Listing image URL" maxLength:"2048"`
	SellerID    string    `json:"sellerId" doc:"Owner user identifier"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// CreateCarParams carries the fields needed to insert a listing.
type CreateCarParams struct {
	Make        string
	Model       string
	Year        int
	Price       int64
	Mileage     int
	Description string
	ImageURL    string
	SellerID    string
}

const carColumns = "id, make, model, year, price, mileage, description, image_url, seller_id, created_at, updated_at"

// NewCarID returns a UUIDv7 car identifier.
func NewCarID() (CarID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return "", fmt.Errorf("models: generate car id: %w", err)
	}
	return CarID(id.String()), nil
}

// GetCar returns one listing by ID.
func GetCar(ctx context.Context, q libmodels.Querier, id CarID) (Car, error) {
	row := q.QueryRowContext(ctx, "SELECT "+carColumns+" FROM cars WHERE id = ?", id)
	car, err := scanCar(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Car{}, ErrCarNotFound
	}
	if err != nil {
		return Car{}, fmt.Errorf("models: get car %s: %w", id, err)
	}
	return car, nil
}

// ListCars returns a page of listings, newest first.
func ListCars(ctx context.Context, q libmodels.Querier, limit, offset int) ([]Car, error) {
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := q.QueryContext(ctx, "SELECT "+carColumns+" FROM cars ORDER BY created_at DESC LIMIT ? OFFSET ?", limit, offset)
	if err != nil {
		return nil, fmt.Errorf("models: list cars: %w", err)
	}
	defer rows.Close()

	cars := make([]Car, 0)
	for rows.Next() {
		car, err := scanCar(rows)
		if err != nil {
			return nil, fmt.Errorf("models: list cars: %w", err)
		}
		cars = append(cars, car)
	}
	return cars, rows.Err()
}

// CreateCar inserts a listing and returns the stored row.
func CreateCar(ctx context.Context, q libmodels.Querier, in CreateCarParams) (Car, error) {
	id, err := NewCarID()
	if err != nil {
		return Car{}, err
	}
	now := time.Now().UTC()
	if _, err := q.ExecContext(ctx, "INSERT INTO cars (id, make, model, year, price, mileage, description, image_url, seller_id, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		id, in.Make, in.Model, in.Year, in.Price, in.Mileage, in.Description, in.ImageURL, in.SellerID, now, now); err != nil {
		return Car{}, fmt.Errorf("models: create car: %w", err)
	}
	return GetCar(ctx, q, id)
}

// UpdateCar writes the listing fields and returns the stored row.
func UpdateCar(ctx context.Context, q libmodels.Querier, car Car) (Car, error) {
	now := time.Now().UTC()
	res, err := q.ExecContext(ctx, "UPDATE cars SET make = ?, model = ?, year = ?, price = ?, mileage = ?, description = ?, image_url = ?, updated_at = ? WHERE id = ?",
		car.Make, car.Model, car.Year, car.Price, car.Mileage, car.Description, car.ImageURL, now, car.ID)
	if err != nil {
		return Car{}, fmt.Errorf("models: update car %s: %w", car.ID, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return Car{}, fmt.Errorf("models: update car %s: %w", car.ID, err)
	}
	if n == 0 {
		return Car{}, ErrCarNotFound
	}
	return GetCar(ctx, q, car.ID)
}

// DeleteCar removes a listing by ID.
func DeleteCar(ctx context.Context, q libmodels.Querier, id CarID) error {
	res, err := q.ExecContext(ctx, "DELETE FROM cars WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("models: delete car %s: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("models: delete car %s: %w", id, err)
	}
	if n == 0 {
		return ErrCarNotFound
	}
	return nil
}

func scanCar(scanner interface{ Scan(dest ...any) error }) (Car, error) {
	var car Car
	err := scanner.Scan(&car.ID, &car.Make, &car.Model, &car.Year, &car.Price, &car.Mileage, &car.Description, &car.ImageURL, &car.SellerID, &car.CreatedAt, &car.UpdatedAt)
	return car, err
}
