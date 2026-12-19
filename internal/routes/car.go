package routes

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"go.lakubudavid.me/go-web-app/internal/app"
	"go.lakubudavid.me/go-web-app/internal/models"
	"go.lakubudavid.me/go-web-app/lib/auth"
)

type listCarsInput struct {
	Limit  int `query:"limit" default:"50" minimum:"1" maximum:"100" doc:"Page size"`
	Offset int `query:"offset" default:"0" minimum:"0" doc:"Page offset"`
}

type carIDInput struct {
	ID string `path:"id" format:"uuid" doc:"Car listing identifier"`
}

type carPayload struct {
	Make        string `json:"make" required:"true" minLength:"1" maxLength:"80" doc:"Manufacturer"`
	Model       string `json:"model" required:"true" minLength:"1" maxLength:"80" doc:"Model name"`
	Year        int    `json:"year" required:"true" minimum:"1900" maximum:"2100" doc:"Model year"`
	Price       int64  `json:"price" required:"true" minimum:"0" doc:"Price in whole US dollars"`
	Mileage     int    `json:"mileage" required:"false" minimum:"0" doc:"Mileage in miles"`
	Description string `json:"description" required:"false" maxLength:"2000" doc:"Listing description"`
	ImageURL    string `json:"imageUrl" required:"false" maxLength:"2048" doc:"Listing image URL"`
}

type createCarRequest struct {
	Body carPayload
}

type updateCarRequest struct {
	ID   string `path:"id" format:"uuid" doc:"Car listing identifier"`
	Body carPayload
}

type carBody struct {
	Car models.Car `json:"car"`
}

type carsBody struct {
	Cars []models.Car `json:"cars"`
}

type carResponse struct {
	Body carBody
}

type listCarsResponse struct {
	Body carsBody
}

// RegisterCarRoutes mounts the car selling API. Reads are public; creating,
// updating and deleting listings require a signed-in user.
func RegisterCarRoutes(a *app.App) {
	api := a.API
	svc := a.CarService
	log := a.Log

	huma.Register(api, huma.Operation{
		OperationID: "list-cars",
		Method:      http.MethodGet,
		Path:        "/api/cars",
		Summary:     "List car listings",
		Tags:        []string{"cars"},
	}, func(ctx context.Context, in *listCarsInput) (*listCarsResponse, error) {
		cars, err := svc.ListCars(ctx, in.Limit, in.Offset)
		if err != nil {
			return nil, writeCarError(log, "list", err)
		}
		return &listCarsResponse{Body: carsBody{Cars: cars}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "get-car",
		Method:      http.MethodGet,
		Path:        "/api/cars/{id}",
		Summary:     "Get a car listing",
		Tags:        []string{"cars"},
		Errors:      []int{http.StatusNotFound},
	}, func(ctx context.Context, in *carIDInput) (*carResponse, error) {
		car, err := svc.GetCar(ctx, models.CarID(in.ID))
		if err != nil {
			return nil, writeCarError(log, "get", err)
		}
		return &carResponse{Body: carBody{Car: car}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "create-car",
		Method:        http.MethodPost,
		Path:          "/api/cars",
		Summary:       "Create a car listing",
		Tags:          []string{"cars"},
		DefaultStatus: http.StatusCreated,
		Errors:        []int{http.StatusUnauthorized, http.StatusUnprocessableEntity},
		Middlewares:   huma.Middlewares{auth.HumaMiddleware(api, a.Auth, log)},
	}, func(ctx context.Context, in *createCarRequest) (*carResponse, error) {
		p, err := auth.RequirePrincipal(ctx)
		if err != nil {
			return nil, huma.Error401Unauthorized("unauthorized")
		}
		car, err := svc.CreateCar(ctx, models.CreateCarParams{
			Make:        in.Body.Make,
			Model:       in.Body.Model,
			Year:        in.Body.Year,
			Price:       in.Body.Price,
			Mileage:     in.Body.Mileage,
			Description: in.Body.Description,
			ImageURL:    in.Body.ImageURL,
			SellerID:    string(p.UserID),
		})
		if err != nil {
			return nil, writeCarError(log, "create", err)
		}
		return &carResponse{Body: carBody{Car: car}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "update-car",
		Method:      http.MethodPut,
		Path:        "/api/cars/{id}",
		Summary:     "Update a car listing",
		Tags:        []string{"cars"},
		Errors:      []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusUnprocessableEntity},
		Middlewares: huma.Middlewares{auth.HumaMiddleware(api, a.Auth, log)},
	}, func(ctx context.Context, in *updateCarRequest) (*carResponse, error) {
		p, err := auth.RequirePrincipal(ctx)
		if err != nil {
			return nil, huma.Error401Unauthorized("unauthorized")
		}
		car, err := svc.UpdateCar(ctx, models.Car{
			ID:          models.CarID(in.ID),
			Make:        in.Body.Make,
			Model:       in.Body.Model,
			Year:        in.Body.Year,
			Price:       in.Body.Price,
			Mileage:     in.Body.Mileage,
			Description: in.Body.Description,
			ImageURL:    in.Body.ImageURL,
		}, string(p.UserID), p.HasRole("admin"))
		if err != nil {
			return nil, writeCarError(log, "update", err)
		}
		return &carResponse{Body: carBody{Car: car}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID:   "delete-car",
		Method:        http.MethodDelete,
		Path:          "/api/cars/{id}",
		Summary:       "Delete a car listing",
		Tags:          []string{"cars"},
		DefaultStatus: http.StatusNoContent,
		Errors:        []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound},
		Middlewares:   huma.Middlewares{auth.HumaMiddleware(api, a.Auth, log)},
	}, func(ctx context.Context, in *carIDInput) (*struct{}, error) {
		p, err := auth.RequirePrincipal(ctx)
		if err != nil {
			return nil, huma.Error401Unauthorized("unauthorized")
		}
		if err := svc.DeleteCar(ctx, models.CarID(in.ID), string(p.UserID), p.HasRole("admin")); err != nil {
			return nil, writeCarError(log, "delete", err)
		}
		return &struct{}{}, nil
	})
}

func writeCarError(log *slog.Logger, action string, err error) error {
	if errors.Is(err, models.ErrCarNotFound) {
		return huma.Error404NotFound("car not found")
	}
	if errors.Is(err, models.ErrCarForbidden) {
		return huma.Error403Forbidden("you do not own this listing")
	}
	if log != nil {
		log.Error("routes: car "+action, "error", err)
	}
	return huma.Error500InternalServerError("internal error")
}
