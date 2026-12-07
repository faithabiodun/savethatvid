package handler

import (
	"context"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"

	"savethatvid/internal/downloader"
	"savethatvid/internal/extractor"
	"savethatvid/internal/validator"
)

// Extractor defines the metadata extraction contract used by HTTP handlers.
type Extractor interface {
	Extract(ctx context.Context, normalizedURL string, platform validator.Platform) (*extractor.MediaInfo, error)
}

// Downloader defines the media download contract used by HTTP handlers.
type Downloader interface {
	DownloadVideo(ctx context.Context, mediaURL, presetID, title string) (*downloader.Artifact, error)
	DownloadPhotos(ctx context.Context, mediaURL, title string, photoIndex int) (*downloader.Artifact, error)
}

// Handler serves the SaveThatVid HTML/HTMX UI and media download endpoints.
type Handler struct {
	extractor  Extractor
	downloader Downloader
	templates  *template.Template
	logger     *slog.Logger
}

// New creates a Handler with pre-parsed embedded templates.
func New(ext Extractor, dl Downloader, templateFS fs.FS, logger *slog.Logger) (*Handler, error) {
	tmpl, err := template.ParseFS(templateFS, "templates/*.html")
	if err != nil {
		return nil, err
	}
	return &Handler{
		extractor:  ext,
		downloader: dl,
		templates:  tmpl,
		logger:     logger,
	}, nil
}

// Home renders the main landing page.
func (h *Handler) Home(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.templates.ExecuteTemplate(w, "index.html", nil); err != nil {
		h.logger.Error("failed to render index.html", "error", err)
		http.Error(w, "internal server error", http.StatusInternalServerError)
	}
}

// Fetch handles HTMX POST /fetch requests to inspect a pasted URL and return format cards.
func (h *Handler) Fetch(w http.ResponseWriter, r *http.Request) {
	rawURL := r.FormValue("url")
	normalizedURL, platform, err := validator.ValidateURL(rawURL)
	if err != nil {
		h.renderError(w, http.StatusOK, err.Error())
		return
	}

	info, err := h.extractor.Extract(r.Context(), normalizedURL, platform)
	if err != nil {
		h.logger.Warn("media extraction failed", "platform", platform, "error", err)
		h.renderError(w, http.StatusOK, "Could not fetch media from this link. Make sure the post is public and try again.")
		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := h.templates.ExecuteTemplate(w, "result.html", info); err != nil {
		h.logger.Error("failed to render result.html", "error", err)
		h.renderError(w, http.StatusInternalServerError, "Failed to display media options.")
	}
}

// Download handles GET /download to stream a merged video, MP3 audio, photo, or carousel zip.
func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	normalizedURL, platform, err := validator.ValidateURL(q.Get("url"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	kind := q.Get("kind")
	title := q.Get("title")
	if title == "" {
		title = "savethatvid-" + string(platform)
	}

	var artifact *downloader.Artifact
	switch kind {
	case "photo":
		idx, _ := strconv.Atoi(q.Get("index"))
		if idx < 0 {
			idx = 0
		}
		artifact, err = h.downloader.DownloadPhotos(r.Context(), normalizedURL, title, idx)
	default:
		preset := q.Get("preset")
		if preset == "" {
			preset = "best"
		}
		artifact, err = h.downloader.DownloadVideo(r.Context(), normalizedURL, preset, title)
	}

	if err != nil {
		h.logger.Warn("media download failed", "kind", kind, "platform", platform, "error", err)
		switch {
		case errors.Is(err, downloader.ErrServerBusy):
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
		case errors.Is(err, downloader.ErrInvalidPreset):
			http.Error(w, err.Error(), http.StatusBadRequest)
		case errors.Is(err, downloader.ErrFileTooLarge):
			http.Error(w, err.Error(), http.StatusRequestEntityTooLarge)
		default:
			http.Error(w, "Download failed. The media may be private, unavailable, or too large.", http.StatusBadGateway)
		}
		return
	}
	defer artifact.Close()

	if err := artifact.StreamTo(w); err != nil {
		h.logger.Warn("stream interrupted", "filename", artifact.Filename, "error", err)
	}
}

func (h *Handler) renderError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_ = h.templates.ExecuteTemplate(w, "error.html", msg)
}
