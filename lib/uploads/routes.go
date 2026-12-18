package uploads

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"go.lakubudavid.me/go-web-app/lib/auth"
)

// Deps is what route registration needs.
type Deps struct {
	Service *Service
	Auth    auth.Authenticator
	Log     *slog.Logger
}

type uploadForm struct {
	File huma.FormFile `form:"file" required:"true" doc:"Image file (JPEG, PNG, WebP or GIF)"`
}

type uploadInput struct {
	RawBody huma.MultipartFormFiles[uploadForm]
}

type uploadedFileBody struct {
	File File `json:"file"`
}

type uploadResponse struct {
	Body uploadedFileBody
}

type fileParams struct {
	Name string `path:"name" doc:"Stored file name"`
}

// RegisterRoutes mounts the upload API and file-serving route. It does
// nothing when uploads are disabled, so the feature stays opt-in.
func RegisterRoutes(api huma.API, deps Deps) {
	if api == nil || deps.Service == nil || !deps.Service.Enabled() || deps.Auth == nil {
		return
	}
	cfg := deps.Service.Config()
	log := deps.Log
	if log == nil {
		log = slog.Default()
	}
	protected := huma.Middlewares{auth.HumaMiddleware(api, deps.Auth, log)}

	huma.Register(api, huma.Operation{
		OperationID:   "upload-file",
		Method:        http.MethodPost,
		Path:          "/api/uploads",
		Summary:       "Upload an image",
		Tags:          []string{"uploads"},
		DefaultStatus: http.StatusCreated,
		MaxBodyBytes:  cfg.MaxBytes + (1 << 20),
		Errors:        []int{http.StatusUnauthorized, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType, http.StatusUnprocessableEntity},
		Middlewares:   protected,
	}, func(ctx context.Context, in *uploadInput) (*uploadResponse, error) {
		file := in.RawBody.Data().File
		if !file.IsSet || file.File == nil {
			return nil, huma.Error422UnprocessableEntity("file is required")
		}
		defer func() { _ = file.Close() }()

		out, err := deps.Service.Save(ctx, SaveInput{
			Name:   file.Filename,
			Reader: file,
			Size:   file.Size,
		})
		if err != nil {
			return nil, uploadProblem(log, err)
		}
		return &uploadResponse{Body: uploadedFileBody{File: out}}, nil
	})

	serveOp := huma.Operation{
		OperationID: "get-uploaded-file",
		Method:      http.MethodGet,
		Path:        cfg.URLPrefix + "/{name}",
		Summary:     "Get an uploaded file",
		Tags:        []string{"uploads"},
		Errors:      []int{http.StatusNotFound},
	}
	if !cfg.PublicRead {
		serveOp.Errors = append(serveOp.Errors, http.StatusUnauthorized)
		serveOp.Middlewares = protected
	}
	huma.Register(api, serveOp, func(ctx context.Context, in *fileParams) (*huma.StreamResponse, error) {
		opened, err := deps.Service.Open(ctx, in.Name)
		if err != nil {
			return nil, uploadProblem(log, err)
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			defer func() { _ = opened.Body.Close() }()
			hctx.SetHeader("Content-Type", opened.ContentType)
			hctx.SetHeader("Content-Length", strconv.FormatInt(opened.Size, 10))
			hctx.SetHeader("Content-Disposition", fmt.Sprintf("inline; filename=%q", in.Name))
			hctx.SetHeader("X-Content-Type-Options", "nosniff")
			if cfg.PublicRead {
				hctx.SetHeader("Cache-Control", "public, max-age=3600")
			}
			if _, err := io.Copy(hctx.BodyWriter(), opened.Body); err != nil {
				log.Error("uploads: stream file", "name", in.Name, "error", err)
			}
		}}, nil
	})
}

func uploadProblem(log *slog.Logger, err error) error {
	switch {
	case errors.Is(err, ErrDisabled):
		return huma.Error404NotFound("uploads disabled")
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrInvalidName):
		return huma.Error404NotFound("file not found")
	case errors.Is(err, ErrTooLarge):
		return huma.Error413RequestEntityTooLarge("file too large")
	case errors.Is(err, ErrUnsupportedType):
		return huma.Error415UnsupportedMediaType("unsupported file type")
	case errors.Is(err, ErrEmptyFile):
		return huma.Error422UnprocessableEntity("file is empty")
	default:
		log.Error("uploads: request failed", "error", err)
		return huma.Error500InternalServerError("internal error")
	}
}
