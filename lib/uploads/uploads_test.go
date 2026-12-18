package uploads

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

var testPNG = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestConfigFromEnvAndValidate(t *testing.T) {
	for _, key := range []string{"UPLOADS_ENABLED", "UPLOADS_DIR", "UPLOADS_MAX_BYTES", "UPLOADS_ALLOWED_TYPES", "UPLOADS_PUBLIC_READ", "UPLOADS_DRIVER", "UPLOADS_URL_PREFIX"} {
		t.Setenv(key, "")
	}
	cfg, err := ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Enabled {
		t.Fatal("uploads should be opt-in by default")
	}
	if cfg.Dir != "./data/uploads" || !cfg.PublicRead || cfg.MaxBytes != 10<<20 {
		t.Errorf("defaults = %+v", cfg)
	}

	t.Setenv("UPLOADS_ENABLED", "true")
	t.Setenv("UPLOADS_DIR", "./data/test-uploads")
	t.Setenv("UPLOADS_MAX_BYTES", "2048")
	t.Setenv("UPLOADS_ALLOWED_TYPES", "image/png, image/jpeg")
	t.Setenv("UPLOADS_PUBLIC_READ", "false")
	cfg, err = ConfigFromEnv()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Enabled || cfg.Dir != "./data/test-uploads" || cfg.MaxBytes != 2048 || len(cfg.AllowedTypes) != 2 || cfg.PublicRead {
		t.Errorf("env config = %+v", cfg)
	}
	cfg.normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	t.Setenv("UPLOADS_ENABLED", "maybe")
	if _, err := ConfigFromEnv(); err == nil {
		t.Error("bad UPLOADS_ENABLED accepted")
	}
}

func TestValidateRejectsBadConfig(t *testing.T) {
	valid := DefaultConfig()
	valid.Enabled = true
	cases := []func(*Config){
		func(c *Config) { c.Driver = "s3" },
		func(c *Config) { c.Dir = "" },
		func(c *Config) { c.MaxBytes = 0 },
		func(c *Config) { c.AllowedTypes = nil },
		func(c *Config) { c.AllowedTypes = []string{"not-a-mime"} },
		func(c *Config) { c.URLPrefix = "uploads" },
	}
	for i, mutate := range cases {
		c := valid
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("case %d accepted invalid config: %+v", i, c)
		}
	}
	if err := (Config{}).Validate(); err != nil {
		t.Errorf("disabled zero config rejected: %v", err)
	}
}

func TestServiceSaveOpenDelete(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "uploads")
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Dir = dir
	svc, err := New(cfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	file, err := svc.Save(ctx, SaveInput{Name: "car.png", Reader: bytes.NewReader(testPNG), Size: int64(len(testPNG))})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(file.ID, ".png") || file.ContentType != "image/png" || file.Size != int64(len(testPNG)) || file.Name != "car.png" {
		t.Errorf("file = %+v", file)
	}
	if file.URL != "/uploads/"+file.ID {
		t.Errorf("url = %q", file.URL)
	}
	if _, err := os.Stat(filepath.Join(dir, file.ID)); err != nil {
		t.Fatalf("stored file missing: %v", err)
	}

	opened, err := svc.Open(ctx, file.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = opened.Body.Close() }()
	data, err := io.ReadAll(opened.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, testPNG) || opened.ContentType != "image/png" || opened.Size != int64(len(testPNG)) {
		t.Errorf("opened = type %q size %d body %q", opened.ContentType, opened.Size, data)
	}

	if err := svc.Delete(ctx, file.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Open(ctx, file.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted file open: %v", err)
	}
	if _, err := svc.Open(ctx, "../etc/passwd"); !errors.Is(err, ErrInvalidName) {
		t.Fatalf("traversal key: %v", err)
	}
}

func TestServiceRejectsInvalidUploads(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Dir = t.TempDir()
	cfg.MaxBytes = 64
	svc, err := New(cfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := svc.Save(ctx, SaveInput{Name: "empty.png", Reader: bytes.NewReader(nil)}); !errors.Is(err, ErrEmptyFile) {
		t.Errorf("empty: %v", err)
	}
	if _, err := svc.Save(ctx, SaveInput{Name: "text.png", Reader: strings.NewReader("not an image")}); !errors.Is(err, ErrUnsupportedType) {
		t.Errorf("spoofed text: %v", err)
	}
	big := append(append([]byte(nil), testPNG...), bytes.Repeat([]byte("x"), 100)...)
	if _, err := svc.Save(ctx, SaveInput{Name: "big.png", Reader: bytes.NewReader(big), Size: int64(len(big))}); !errors.Is(err, ErrTooLarge) {
		t.Errorf("oversized: %v", err)
	}

	disabledCfg := DefaultConfig()
	disabledSvc, err := New(disabledCfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := disabledSvc.Save(ctx, SaveInput{Name: "car.png", Reader: bytes.NewReader(testPNG)}); !errors.Is(err, ErrDisabled) {
		t.Errorf("disabled save: %v", err)
	}
}

type fakeAuth struct{}

func (fakeAuth) AuthenticateAccessToken(_ context.Context, token string) (auth.Principal, error) {
	if token == "tok" {
		return auth.Principal{UserID: "u1", Role: "user"}, nil
	}
	return auth.Principal{}, auth.ErrUnauthenticated
}

func (fakeAuth) AuthenticateSession(context.Context, string) (auth.Principal, error) {
	return auth.Principal{}, auth.ErrUnauthenticated
}

func (fakeAuth) Config() auth.Config { return auth.DefaultConfig() }

func newUploadTestRouter(t *testing.T, svc *Service) chi.Router {
	t.Helper()
	router := chi.NewRouter()
	api := humachi.New(router, huma.DefaultConfig("test", "0.0.0"))
	RegisterRoutes(api, Deps{Service: svc, Auth: fakeAuth{}, Log: discardLog()})
	return router
}

func multipartRequest(t *testing.T, method, path string, body []byte, withAuth bool) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", "car.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if withAuth {
		req.Header.Set("Authorization", "Bearer tok")
	}
	return req
}

func TestUploadRoutes(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Dir = t.TempDir()
	svc, err := New(cfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	router := newUploadTestRouter(t, svc)

	unauth := httptest.NewRecorder()
	router.ServeHTTP(unauth, multipartRequest(t, http.MethodPost, "/api/uploads", testPNG, false))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated upload: %d", unauth.Code)
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, multipartRequest(t, http.MethodPost, "/api/uploads", testPNG, true))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: status=%d body=%s", rec.Code, rec.Body)
	}
	var body struct {
		File File `json:"file"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.File.URL == "" || body.File.ContentType != "image/png" {
		t.Fatalf("upload body = %+v", body)
	}

	get := httptest.NewRecorder()
	router.ServeHTTP(get, httptest.NewRequest(http.MethodGet, body.File.URL, nil))
	if get.Code != http.StatusOK {
		t.Fatalf("get public file: status=%d body=%s", get.Code, get.Body)
	}
	if get.Header().Get("Content-Type") != "image/png" || !bytes.Equal(get.Body.Bytes(), testPNG) {
		t.Errorf("served file: content-type=%q body=%q", get.Header().Get("Content-Type"), get.Body)
	}
}

func TestUploadRoutesPrivateAndDisabled(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Enabled = true
	cfg.Dir = t.TempDir()
	cfg.PublicRead = false
	svc, err := New(cfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	router := newUploadTestRouter(t, svc)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, multipartRequest(t, http.MethodPost, "/api/uploads", testPNG, true))
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload: status=%d body=%s", rec.Code, rec.Body)
	}
	var body struct {
		File File `json:"file"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	anon := httptest.NewRecorder()
	router.ServeHTTP(anon, httptest.NewRequest(http.MethodGet, body.File.URL, nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("private anon get: status=%d", anon.Code)
	}
	authedReq := httptest.NewRequest(http.MethodGet, body.File.URL, nil)
	authedReq.Header.Set("Authorization", "Bearer tok")
	authed := httptest.NewRecorder()
	router.ServeHTTP(authed, authedReq)
	if authed.Code != http.StatusOK {
		t.Fatalf("private authed get: status=%d body=%s", authed.Code, authed.Body)
	}

	disabledCfg := DefaultConfig()
	disabledCfg.Enabled = false
	disabledSvc, err := New(disabledCfg, discardLog())
	if err != nil {
		t.Fatal(err)
	}
	disabledRouter := newUploadTestRouter(t, disabledSvc)
	rec = httptest.NewRecorder()
	disabledRouter.ServeHTTP(rec, multipartRequest(t, http.MethodPost, "/api/uploads", testPNG, true))
	if rec.Code != http.StatusNotFound {
		t.Errorf("disabled upload route status = %d, want 404", rec.Code)
	}
}
