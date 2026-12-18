package uploads

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrDisabled        = errors.New("uploads: disabled")
	ErrEmptyFile       = errors.New("uploads: empty file")
	ErrTooLarge        = errors.New("uploads: file too large")
	ErrUnsupportedType = errors.New("uploads: unsupported file type")
	ErrNotFound        = errors.New("uploads: file not found")
	ErrInvalidName     = errors.New("uploads: invalid file name")
)

// File is the metadata returned for an uploaded file.
type File struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	URL         string `json:"url"`
	ContentType string `json:"contentType"`
	Size        int64  `json:"size"`
}

// SaveInput carries an upload from any transport.
type SaveInput struct {
	Name   string
	Reader io.Reader
	Size   int64
}

// Opened is a stored file ready to be streamed.
type Opened struct {
	Body        io.ReadSeekCloser
	Size        int64
	ModTime     time.Time
	ContentType string
}

// Service validates and stores uploads. It has no router or framework types,
// so routes can adapt Huma or net/http requests to Save/Open.
type Service struct {
	cfg     Config
	log     *slog.Logger
	store   Store
	allowed map[string]struct{}
}

// New validates cfg and prepares the selected storage backend. Disabled
// uploads return a service that reports Enabled() == false without touching
// the filesystem.
func New(cfg Config, log *slog.Logger) (*Service, error) {
	cfg.normalize()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	svc := &Service{cfg: cfg, log: log, allowed: map[string]struct{}{}}
	if !cfg.Enabled {
		return svc, nil
	}
	for _, t := range cfg.AllowedTypes {
		svc.allowed[t] = struct{}{}
	}
	switch cfg.Driver {
	case "local":
		store, err := NewLocalStore(cfg.Dir)
		if err != nil {
			return nil, err
		}
		svc.store = store
	default:
		return nil, fmt.Errorf("uploads: unknown driver %q", cfg.Driver)
	}
	return svc, nil
}

// Config returns the effective configuration.
func (s *Service) Config() Config {
	if s == nil {
		return Config{}
	}
	return s.cfg
}

// Enabled reports whether uploads are turned on.
func (s *Service) Enabled() bool { return s != nil && s.cfg.Enabled }

// Save validates size and content, then stores the file under a new UUIDv7
// name with an extension derived from the detected content type.
func (s *Service) Save(ctx context.Context, in SaveInput) (File, error) {
	if s == nil || !s.cfg.Enabled || s.store == nil {
		return File{}, ErrDisabled
	}
	if in.Reader == nil {
		return File{}, ErrEmptyFile
	}
	if in.Size > s.cfg.MaxBytes {
		return File{}, ErrTooLarge
	}

	head := make([]byte, 512)
	n, err := io.ReadFull(in.Reader, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return File{}, fmt.Errorf("uploads: read file: %w", err)
	}
	if n == 0 {
		return File{}, ErrEmptyFile
	}
	contentType, _, err := mime.ParseMediaType(strings.ToLower(strings.TrimSpace(http.DetectContentType(head[:n]))))
	if err != nil || contentType == "" {
		return File{}, ErrUnsupportedType
	}
	if _, ok := s.allowed[contentType]; !ok {
		return File{}, fmt.Errorf("%w: %s", ErrUnsupportedType, contentType)
	}

	id, err := uuid.NewV7()
	if err != nil {
		return File{}, fmt.Errorf("uploads: generate id: %w", err)
	}
	key := id.String() + extensionFor(contentType, in.Name)
	reader := io.MultiReader(bytes.NewReader(head[:n]), in.Reader)
	size, err := s.store.Put(ctx, key, reader, s.cfg.MaxBytes)
	if err != nil {
		return File{}, err
	}
	return File{
		ID:          key,
		Name:        cleanFilename(in.Name),
		URL:         s.publicURL(key),
		ContentType: contentType,
		Size:        size,
	}, nil
}

// Open returns a stored file for streaming.
func (s *Service) Open(ctx context.Context, key string) (Opened, error) {
	if s == nil || !s.cfg.Enabled || s.store == nil {
		return Opened{}, ErrDisabled
	}
	body, size, modTime, err := s.store.Open(ctx, key)
	if err != nil {
		return Opened{}, err
	}
	contentType := mime.TypeByExtension(filepath.Ext(key))
	if parsed, _, err := mime.ParseMediaType(contentType); err == nil && parsed != "" {
		contentType = parsed
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return Opened{Body: body, Size: size, ModTime: modTime, ContentType: contentType}, nil
}

// Delete removes a stored file by key.
func (s *Service) Delete(ctx context.Context, key string) error {
	if s == nil || !s.cfg.Enabled || s.store == nil {
		return ErrDisabled
	}
	return s.store.Delete(ctx, key)
}

func (s *Service) publicURL(key string) string {
	return s.cfg.URLPrefix + "/" + url.PathEscape(key)
}

func extensionFor(contentType, originalName string) string {
	preferred := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
		"image/gif":  ".gif",
	}
	if ext, ok := preferred[contentType]; ok {
		return ext
	}
	exts, _ := mime.ExtensionsByType(contentType)
	for _, ext := range exts {
		if safeExt(ext) {
			return strings.ToLower(ext)
		}
	}
	if ext := strings.ToLower(filepath.Ext(originalName)); safeExt(ext) {
		return ext
	}
	return ".bin"
}

func safeExt(ext string) bool {
	if len(ext) < 2 || len(ext) > 12 || ext[0] != '.' {
		return false
	}
	for _, r := range ext[1:] {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}

func cleanFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = path.Base(strings.TrimSpace(name))
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == "/" {
		return "upload"
	}
	if len(name) > 200 {
		name = name[:200]
	}
	return name
}
