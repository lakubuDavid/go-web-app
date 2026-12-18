package lib

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

const (
	openAPISpecPath    = "/openapi"
	openAPIDocsPath    = "/docs"
	openAPISchemasPath = "/schemas"
)

// OpenAPIConfig controls the built-in OpenAPI spec and Scalar documentation
// UI. Protected requires a signed-in user (any role) to view them.
type OpenAPIConfig struct {
	Enabled   bool
	Protected bool
}

// DefaultOpenAPIConfig keeps the spec and docs available publicly unless the
// app opts into protecting them.
func DefaultOpenAPIConfig() OpenAPIConfig {
	return OpenAPIConfig{Enabled: true}
}

// OpenAPIConfigFromEnv overlays OPENAPI_* variables on the defaults.
func OpenAPIConfigFromEnv() (OpenAPIConfig, error) {
	cfg := DefaultOpenAPIConfig()
	if v := os.Getenv("OPENAPI_ENABLED"); v != "" {
		enabled, err := strconv.ParseBool(v)
		if err != nil {
			return OpenAPIConfig{}, fmt.Errorf("OPENAPI_ENABLED: %w", err)
		}
		cfg.Enabled = enabled
	}
	if v := os.Getenv("OPENAPI_PROTECTED"); v != "" {
		protected, err := strconv.ParseBool(v)
		if err != nil {
			return OpenAPIConfig{}, fmt.Errorf("OPENAPI_PROTECTED: %w", err)
		}
		cfg.Protected = protected
	}
	return cfg, nil
}

// Validate accepts every combination; Protected is ignored when disabled.
func (c OpenAPIConfig) Validate() error {
	return nil
}

func isOpenAPIPath(p string) bool {
	switch p {
	case openAPIDocsPath,
		openAPISpecPath + ".json",
		openAPISpecPath + ".yaml",
		openAPISpecPath + "-3.0.json",
		openAPISpecPath + "-3.0.yaml":
		return true
	}
	return strings.HasPrefix(p, openAPISchemasPath+"/")
}

// protectOpenAPI gates the spec, Scalar UI and schema endpoints behind auth
// without touching application routes. It is installed before Huma registers
// its routes, and waits for App.Auth because InitAuth runs later.
func (a *App) protectOpenAPI(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isOpenAPIPath(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		if a.Auth == nil {
			if a.Log != nil {
				a.Log.Error("lib: protected openapi requested before auth initialized")
			}
			writeProblem(w, http.StatusServiceUnavailable, "authentication unavailable")
			return
		}
		auth.RequireAuth(a.Auth, a.Log)(next).ServeHTTP(w, r)
	})
}
