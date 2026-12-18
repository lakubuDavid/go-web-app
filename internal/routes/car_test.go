package routes_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"go.lakubudavid.me/go-web-app/internal/app"
	"go.lakubudavid.me/go-web-app/internal/routes"
	"go.lakubudavid.me/go-web-app/lib"
	"go.lakubudavid.me/go-web-app/lib/auth"
	"go.lakubudavid.me/go-web-app/lib/middlewares"
)

func applyMigration(t *testing.T, db *sql.DB, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	up, _, _ := strings.Cut(string(data), "-- +goose Down")
	up = strings.TrimPrefix(up, "-- +goose Up")
	for _, stmt := range strings.Split(up, ";") {
		if strings.TrimSpace(stmt) == "" {
			continue
		}
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("migrate %s: %v\n%s", path, err, stmt)
		}
	}
}

func TestCarRoutesCRUDWithAuth(t *testing.T) {
	dir := t.TempDir()
	dsn := filepath.Join(dir, "app.db")

	db, err := sql.Open("sqlite", "file:"+dsn)
	if err != nil {
		t.Fatal(err)
	}
	applyMigration(t, db, filepath.Join("..", "..", "lib", "auth", "migrations", "00001_auth.sql"))
	applyMigration(t, db, filepath.Join("..", "db", "migrations", "00001_cars.sql"))
	applyMigration(t, db, filepath.Join("..", "db", "migrations", "00002_car_images.sql"))
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	cfg := lib.Config{
		Name:      "test",
		Version:   "0.0.0",
		RateLimit: middlewares.DefaultRateLimitConfig(),
		Cache:     middlewares.DefaultCacheConfig(),
		Logging:   middlewares.DefaultLoggingConfig(),
		Audit:     middlewares.DefaultAuditConfig(),
	}
	a := app.New(cfg)
	a.SetLogger(slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer func() { _ = a.Close() }()

	ctx := context.Background()
	if err := a.ConnectDatabase(ctx, lib.DatabaseConfig{Driver: "sqlite", DSN: dsn}); err != nil {
		t.Fatal(err)
	}
	authCfg := auth.DefaultConfig()
	authCfg.Secret = strings.Repeat("s", 32)
	authCfg.Argon2 = auth.Argon2Config{Memory: 8 * 1024, Time: 1, Threads: 1, KeyLen: 32}
	if err := a.InitAuth(authCfg); err != nil {
		t.Fatal(err)
	}
	if err := a.InitServices(); err != nil {
		t.Fatal(err)
	}
	if err := a.SetupMiddlewares(cfg); err != nil {
		t.Fatal(err)
	}
	auth.RegisterRoutes(a.API, auth.Deps{Service: a.Auth, Log: a.Log})
	routes.RegisterCarRoutes(a)

	request := func(method, path, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		a.Router.ServeHTTP(rec, req)
		return rec
	}

	list := request(http.MethodGet, "/api/cars", "", nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"cars":[]`) {
		t.Fatalf("empty list: status=%d body=%s", list.Code, list.Body)
	}

	unauth := request(http.MethodPost, "/api/cars", `{"make":"Toyota","model":"Corolla","year":2020,"price":18000,"mileage":1000}`, nil)
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated create: status=%d body=%s", unauth.Code, unauth.Body)
	}

	signUp := request(http.MethodPost, "/auth/sign-up", `{"email":"seller@example.com","name":"Seller","password":"correct horse battery staple"}`, nil)
	if signUp.Code != http.StatusCreated {
		t.Fatalf("sign-up: status=%d body=%s", signUp.Code, signUp.Body)
	}
	var cookie *http.Cookie
	for _, c := range signUp.Result().Cookies() {
		if c.Name == "session" {
			cookie = c
		}
	}
	if cookie == nil {
		t.Fatal("sign-up did not set session cookie")
	}

	created := request(http.MethodPost, "/api/cars", `{"make":"Toyota","model":"Corolla","year":2020,"price":18000,"mileage":1000,"description":"Clean","imageUrl":"https://example.com/a.jpg"}`, cookie)
	if created.Code != http.StatusCreated {
		t.Fatalf("create: status=%d body=%s", created.Code, created.Body)
	}
	var createdBody struct {
		Car struct {
			ID       string `json:"id"`
			Price    int    `json:"price"`
			ImageURL string `json:"imageUrl"`
		} `json:"car"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &createdBody); err != nil {
		t.Fatal(err)
	}
	if createdBody.Car.ID == "" || createdBody.Car.ImageURL != "https://example.com/a.jpg" {
		t.Fatalf("missing car fields: %s", created.Body)
	}

	list = request(http.MethodGet, "/api/cars", "", nil)
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), createdBody.Car.ID) {
		t.Fatalf("list after create: status=%d body=%s", list.Code, list.Body)
	}

	updated := request(http.MethodPut, "/api/cars/"+createdBody.Car.ID, `{"make":"Toyota","model":"Corolla","year":2021,"price":17500,"mileage":1000,"imageUrl":"https://example.com/b.jpg"}`, cookie)
	if updated.Code != http.StatusOK || !strings.Contains(updated.Body.String(), `"price":17500`) || !strings.Contains(updated.Body.String(), `"imageUrl":"https://example.com/b.jpg"`) {
		t.Fatalf("update: status=%d body=%s", updated.Code, updated.Body)
	}

	deleted := request(http.MethodDelete, "/api/cars/"+createdBody.Car.ID, "", cookie)
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("delete: status=%d body=%s", deleted.Code, deleted.Body)
	}
	missing := request(http.MethodGet, "/api/cars/"+createdBody.Car.ID, "", nil)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("get deleted: status=%d body=%s", missing.Code, missing.Body)
	}
}
