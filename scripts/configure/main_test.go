package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fixtureProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/demo\n\ngo 1.27.1\n")
	writeFile(t, filepath.Join(root, "lib", "models", "querier.go"), "package models\n")
	return root
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestNewEntityNames(t *testing.T) {
	cases := []struct {
		raw         string
		goName      string
		pluralGo    string
		snake       string
		table       string
		kebab       string
		pluralKebab string
	}{
		{"car", "Car", "Cars", "car", "cars", "car", "cars"},
		{"blogPost", "BlogPost", "BlogPosts", "blog_post", "blog_posts", "blog-post", "blog-posts"},
		{"blog_post", "BlogPost", "BlogPosts", "blog_post", "blog_posts", "blog-post", "blog-posts"},
		{"category", "Category", "Categories", "category", "categories", "category", "categories"},
		{"box", "Box", "Boxes", "box", "boxes", "box", "boxes"},
		{"bus", "Bus", "Buses", "bus", "buses", "bus", "buses"},
		{"person", "Person", "Persons", "person", "persons", "person", "persons"},
	}
	for _, tc := range cases {
		t.Run(tc.raw, func(t *testing.T) {
			e, err := newEntity(tc.raw, "")
			if err != nil {
				t.Fatal(err)
			}
			if e.goName != tc.goName || e.pluralGo != tc.pluralGo {
				t.Errorf("go names = %q/%q, want %q/%q", e.goName, e.pluralGo, tc.goName, tc.pluralGo)
			}
			if e.snake != tc.snake || e.table != tc.table {
				t.Errorf("snake/table = %q/%q, want %q/%q", e.snake, e.table, tc.snake, tc.table)
			}
			if e.kebab != tc.kebab || e.pluralKebab != tc.pluralKebab {
				t.Errorf("kebab = %q/%q, want %q/%q", e.kebab, e.pluralKebab, tc.kebab, tc.pluralKebab)
			}
			if len(e.fields) != 1 || e.fields[0].goName != "Name" || e.fields[0].goType != "string" || e.fields[0].doc != "Name" {
				t.Errorf("default fields = %+v", e.fields)
			}
		})
	}
}

func TestConfigureCreatesCRUDForExistingProject(t *testing.T) {
	root := fixtureProject(t)
	var out bytes.Buffer
	err := run([]string{
		"car",
		"--fields", "name:string,price:int,available:bool,listedAt:time",
		"--dir", root,
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"created internal/models/car.go",
		"created internal/services/car.go",
		"created internal/routes/car.go",
		"NewCarService",
		"RegisterCarRoutes",
		"mise run db:create create_cars",
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output missing %q:\n%s", want, out.String())
		}
	}

	model := readFile(t, filepath.Join(root, "internal", "models", "car.go"))
	for _, want := range []string{
		"package models",
		"type CarID string",
		"type Car struct",
		"CreatedAt time.Time `json:\"createdAt\"`",
		"UpdatedAt time.Time `json:\"updatedAt\"`",
		"json:\"listedAt\" doc:\"Listed At\"",
		`carColumns = "id, name, price, available, listed_at, created_at, updated_at"`,
		"updated_at = ?",
		"func GetCar(ctx context.Context, q libmodels.Querier, id CarID) (Car, error)",
		"func ListCars(ctx context.Context, q libmodels.Querier, limit, offset int) ([]Car, error)",
		"func CreateCar(ctx context.Context, q libmodels.Querier, in CreateCarParams) (Car, error)",
		"func UpdateCar(ctx context.Context, q libmodels.Querier, car Car) (Car, error)",
		"func DeleteCar(ctx context.Context, q libmodels.Querier, id CarID) error",
		"FROM cars WHERE id = ?",
		"libmodels \"example.com/demo/lib/models\"",
	} {
		if !strings.Contains(model, want) {
			t.Errorf("car.go missing %q", want)
		}
	}

	service := readFile(t, filepath.Join(root, "internal", "services", "car.go"))
	for _, want := range []string{
		"package services",
		"type CarService struct",
		"func NewCarService(db *sql.DB, log *slog.Logger) *CarService",
		"func (s *CarService) GetCar(ctx context.Context, id models.CarID) (models.Car, error)",
		"func (s *CarService) ListCars(ctx context.Context, limit, offset int) ([]models.Car, error)",
		"func (s *CarService) CreateCar(ctx context.Context, in models.CreateCarParams) (models.Car, error)",
		"func (s *CarService) UpdateCar(ctx context.Context, car models.Car) (models.Car, error)",
		"func (s *CarService) DeleteCar(ctx context.Context, id models.CarID) error",
		`"example.com/demo/internal/models"`,
	} {
		if !strings.Contains(service, want) {
			t.Errorf("car service missing %q", want)
		}
	}

	routes := readFile(t, filepath.Join(root, "internal", "routes", "car.go"))
	for _, want := range []string{
		"package routes",
		`"time"`,
		"func RegisterCarRoutes(api huma.API, svc *services.CarService, log *slog.Logger)",
		`"list-cars"`,
		`"get-car"`,
		`"create-car"`,
		`"update-car"`,
		`"delete-car"`,
		`Path:        "/cars"`,
		`Path:        "/cars/{id}"`,
		`Tags:        []string{"cars"}`,
		"huma.Error404NotFound",
	} {
		if !strings.Contains(routes, want) {
			t.Errorf("car routes missing %q", want)
		}
	}

	for name, content := range map[string]string{"model": model, "service": service, "routes": routes} {
		if strings.Contains(content, "{{") {
			t.Errorf("%s has unresolved placeholder", name)
		}
	}
}

func TestConfigureMultiWordRouteUsesKebabPaths(t *testing.T) {
	root := fixtureProject(t)
	var out bytes.Buffer
	if err := run([]string{"blogPost", "--fields", "title:string", "--dir", root}, &out); err != nil {
		t.Fatal(err)
	}
	routes := readFile(t, filepath.Join(root, "internal", "routes", "blog_post.go"))
	for _, want := range []string{
		`"list-blog-posts"`,
		`"get-blog-post"`,
		`"create-blog-post"`,
		`"update-blog-post"`,
		`"delete-blog-post"`,
		`Path:        "/blog-posts"`,
		`Path:        "/blog-posts/{id}"`,
		`Tags:        []string{"blog-posts"}`,
	} {
		if !strings.Contains(routes, want) {
			t.Errorf("blog_post routes missing %q", want)
		}
	}
	if strings.Contains(routes, `"time"`) {
		t.Error("routes import time without a timestamp field")
	}
	model := readFile(t, filepath.Join(root, "internal", "models", "blog_post.go"))
	if !strings.Contains(model, "FROM blog_posts") {
		t.Error("blog_post model does not use blog_posts table")
	}
	if strings.Contains(model, "{{") || strings.Contains(routes, "{{") {
		t.Error("unresolved placeholder")
	}
}

func TestConfigureRefusesExistingUnlessForce(t *testing.T) {
	root := fixtureProject(t)
	modelPath := filepath.Join(root, "internal", "models", "car.go")
	writeFile(t, modelPath, "package models\n// keep me\n")

	if err := run([]string{"car", "--dir", root}, &bytes.Buffer{}); err == nil {
		t.Fatal("existing model overwritten without --force")
	} else if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("error = %v", err)
	}
	if got := readFile(t, modelPath); !strings.Contains(got, "keep me") {
		t.Error("existing model was modified before refusing")
	}

	if err := run([]string{"car", "--force", "--dir", root}, &bytes.Buffer{}); err != nil {
		t.Fatalf("--force: %v", err)
	}
	if got := readFile(t, modelPath); strings.Contains(got, "keep me") || !strings.Contains(got, "type Car struct") {
		t.Error("--force did not overwrite the model")
	}
	if _, err := os.Stat(filepath.Join(root, "internal", "routes", "car.go")); err != nil {
		t.Errorf("routes not created with --force: %v", err)
	}
}

func TestConfigureValidation(t *testing.T) {
	root := fixtureProject(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"usage", nil, "usage"},
		{"missing flag value", []string{"car", "--fields"}, "needs a value"},
		{"unknown flag", []string{"car", "--bogus"}, "unknown flag"},
		{"extra argument", []string{"car", "extra"}, "unexpected argument"},
		{"reserved field", []string{"car", "--fields", "id:string", "--dir", root}, "reserved"},
		{"reserved created field", []string{"car", "--fields", "createdAt:time", "--dir", root}, "reserved"},
		{"duplicate field", []string{"car", "--fields", "name:string,name:int", "--dir", root}, "duplicate"},
		{"unsupported type", []string{"car", "--fields", "data:blob", "--dir", root}, "unsupported type"},
		{"invalid entity", []string{"bad name!", "--dir", root}, "invalid character"},
		{"digit entity", []string{"2fast", "--dir", root}, "cannot start with a digit"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := run(tc.args, &bytes.Buffer{})
			if err == nil {
				t.Fatalf("run(%v) accepted invalid input", tc.args)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error = %q, want substring %q", err, tc.want)
			}
		})
	}
}

func TestConfigureRequiresExistingProject(t *testing.T) {
	noMod := t.TempDir()
	if err := run([]string{"car", "--dir", noMod}, &bytes.Buffer{}); err == nil {
		t.Error("directory without go.mod accepted")
	} else if !strings.Contains(err.Error(), "go.mod") {
		t.Errorf("error = %v", err)
	}

	noLib := t.TempDir()
	writeFile(t, filepath.Join(noLib, "go.mod"), "module example.com/nope\n")
	if err := run([]string{"car", "--dir", noLib}, &bytes.Buffer{}); err == nil {
		t.Error("directory without lib/models/querier.go accepted")
	} else if !strings.Contains(err.Error(), "not a go-web-app project") {
		t.Errorf("error = %v", err)
	}
}

func TestConfigureGeneratedProjectBuilds(t *testing.T) {
	srcRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, rel := range []string{"go.mod", "go.sum", filepath.Join("lib", "models", "querier.go")} {
		writeFile(t, filepath.Join(root, rel), readFile(t, filepath.Join(srcRoot, rel)))
	}

	if err := run([]string{"car", "--fields", "name:string,price:int,available:bool,listedAt:time", "--dir", root}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"blogPost", "--fields", "title:string", "--dir", root}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", "build", "./...")
	cmd.Dir = root
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated project does not build: %v\n%s", err, output)
	}
}
