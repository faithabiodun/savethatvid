package handler

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"savethatvid/internal/downloader"
	"savethatvid/internal/extractor"
	"savethatvid/internal/validator"
	"savethatvid/web"
)

type stubExtractor struct {
	info *extractor.MediaInfo
	err  error
	hits int
}

func (s *stubExtractor) Extract(ctx context.Context, normalizedURL string, platform validator.Platform) (*extractor.MediaInfo, error) {
	s.hits++
	return s.info, s.err
}

type stubDownloader struct {
	artifact *downloader.Artifact
	err      error
}

func (s *stubDownloader) DownloadVideo(ctx context.Context, mediaURL, presetID, title string) (*downloader.Artifact, error) {
	return s.artifact, s.err
}

func (s *stubDownloader) DownloadPhotos(ctx context.Context, mediaURL, title string, photoIndex int) (*downloader.Artifact, error) {
	return s.artifact, s.err
}

func newTestHandler(t *testing.T, ext Extractor, dl Downloader) *Handler {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	h, err := New(ext, dl, web.FS, logger)
	if err != nil {
		t.Fatalf("handler.New failed: %v", err)
	}
	return h
}

func TestHome(t *testing.T) {
	h := newTestHandler(t, &stubExtractor{}, &stubDownloader{})
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()

	h.Home(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, `hx-post="/fetch"`) || !strings.Contains(body, "SaveThatVid") {
		t.Fatalf("unexpected homepage HTML")
	}
}

func TestFetchRejectsInvalidURLWithoutCallingExtractor(t *testing.T) {
	ext := &stubExtractor{}
	h := newTestHandler(t, ext, &stubDownloader{})

	form := url.Values{"url": {"http://127.0.0.1/secret"}}
	req := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.Fetch(rec, req)

	if ext.hits != 0 {
		t.Fatalf("extractor should not be called for invalid URL, got %d hits", ext.hits)
	}
	if !strings.Contains(rec.Body.String(), "alert-error") {
		t.Fatalf("expected error alert HTML, got: %s", rec.Body.String())
	}
}

func TestFetchVideoSuccess(t *testing.T) {
	ext := &stubExtractor{
		info: &extractor.MediaInfo{
			URL:      "https://www.youtube.com/watch?v=abc123",
			Platform: validator.PlatformYouTube,
			Kind:     extractor.MediaKindVideo,
			Title:    "Go HTMX Demo",
			Uploader: "Faith",
			Duration: 95,
			Formats: []extractor.VideoFormat{
				{ID: "1080p", Label: "Full HD (1080p)", Ext: "mp4", FilesizeBytes: 15 * 1024 * 1024},
				{ID: "audio_mp3", Label: "Audio Only (MP3)", Ext: "mp3", AudioOnly: true},
			},
		},
	}
	h := newTestHandler(t, ext, &stubDownloader{})

	form := url.Values{"url": {"https://www.youtube.com/watch?v=abc123"}}
	req := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.Fetch(rec, req)

	body := rec.Body.String()
	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	for _, want := range []string{"Go HTMX Demo", "Full HD (1080p)", "Audio Only (MP3)", "/download?kind=video"} {
		if !strings.Contains(body, want) {
			t.Errorf("expected response HTML to contain %q", want)
		}
	}
	if strings.Contains(body, "%253A") {
		t.Errorf("download URL was double-encoded in rendered HTML: %s", body)
	}
}

func TestFetchPhotoCarouselSuccess(t *testing.T) {
	ext := &stubExtractor{
		info: &extractor.MediaInfo{
			URL:      "https://www.instagram.com/p/XYZ123/",
			Platform: validator.PlatformInstagram,
			Kind:     extractor.MediaKindPhoto,
			Title:    "Street Shots",
			Photos: []extractor.PhotoItem{
				{Index: 1, URL: "https://cdn.example.com/1.jpg", Ext: "jpg"},
				{Index: 2, URL: "https://cdn.example.com/2.jpg", Ext: "jpg"},
			},
		},
	}
	h := newTestHandler(t, ext, &stubDownloader{})

	form := url.Values{"url": {"https://www.instagram.com/p/XYZ123/"}}
	req := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.Fetch(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "Download All (.zip)") || !strings.Contains(body, "Street Shots") {
		t.Fatalf("expected carousel HTML with zip download button, got: %s", body)
	}
}

func TestFetchExtractorFailureHidesInternalError(t *testing.T) {
	ext := &stubExtractor{err: errors.New("yt-dlp stderr: internal stack trace")}
	h := newTestHandler(t, ext, &stubDownloader{})

	form := url.Values{"url": {"https://x.com/user/status/123"}}
	req := httptest.NewRequest(http.MethodPost, "/fetch", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()

	h.Fetch(rec, req)

	body := rec.Body.String()
	if !strings.Contains(body, "alert-error") {
		t.Fatalf("expected alert-error HTML")
	}
	if strings.Contains(body, "internal stack trace") {
		t.Fatalf("internal stderr leaked to user HTML")
	}
}

func TestDownloadSuccessAndErrors(t *testing.T) {
	t.Run("streams valid video artifact", func(t *testing.T) {
		tmpFile := filepath.Join(t.TempDir(), "sample.mp4")
		payload := []byte("fake-mp4-stream")
		if err := os.WriteFile(tmpFile, payload, 0o600); err != nil {
			t.Fatal(err)
		}

		dl := &stubDownloader{
			artifact: &downloader.Artifact{
				FilePath:    tmpFile,
				Filename:    "sample.mp4",
				ContentType: "video/mp4",
				Size:        int64(len(payload)),
			},
		}
		h := newTestHandler(t, &stubExtractor{}, dl)

		req := httptest.NewRequest(http.MethodGet, "/download?kind=video&url=https://youtu.be/abc&preset=720p&title=sample", nil)
		rec := httptest.NewRecorder()
		h.Download(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("got status %d, want 200", rec.Code)
		}
		if rec.Body.String() != string(payload) {
			t.Fatalf("got body %q, want %q", rec.Body.String(), string(payload))
		}
	})

	errorCases := []struct {
		name     string
		err      error
		wantCode int
	}{
		{"busy", downloader.ErrServerBusy, http.StatusServiceUnavailable},
		{"bad preset", downloader.ErrInvalidPreset, http.StatusBadRequest},
		{"too large", downloader.ErrFileTooLarge, http.StatusRequestEntityTooLarge},
	}

	for _, tc := range errorCases {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t, &stubExtractor{}, &stubDownloader{err: tc.err})
			req := httptest.NewRequest(http.MethodGet, "/download?kind=video&url=https://youtu.be/abc&preset=720p", nil)
			rec := httptest.NewRecorder()
			h.Download(rec, req)

			if rec.Code != tc.wantCode {
				t.Fatalf("got status %d, want %d", rec.Code, tc.wantCode)
			}
		})
	}
}
