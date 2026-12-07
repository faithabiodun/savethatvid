package downloader

import (
	"archive/zip"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"savethatvid/internal/middleware"
)

func TestBuildZipAndCleanup(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "img1.jpg")
	f2 := filepath.Join(dir, "img2.png")
	_ = os.WriteFile(f1, []byte("fake-jpg-bytes"), 0o600)
	_ = os.WriteFile(f2, []byte("fake-png-bytes"), 0o600)

	zipPath := filepath.Join(dir, "photos.zip")
	size, err := buildZip(zipPath, []string{f1, f2}, "lagos-sunset", 1024*1024)
	if err != nil {
		t.Fatalf("buildZip failed: %v", err)
	}
	if size == 0 {
		t.Fatal("expected non-zero zip size")
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		t.Fatalf("open zip failed: %v", err)
	}
	if len(zr.File) != 2 {
		t.Fatalf("got %d zip entries, want 2", len(zr.File))
	}
	_ = zr.Close()
}

func TestArtifactStreamToAndClose(t *testing.T) {
	jobDir, err := os.MkdirTemp("", "job-test-*")
	if err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(jobDir, "clip.mp4")
	payload := []byte("0123456789video")
	if err := os.WriteFile(filePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	released := false
	art := &Artifact{
		FilePath:    filePath,
		Filename:    "clip.mp4",
		ContentType: "video/mp4",
		Size:        int64(len(payload)),
		jobDir:      jobDir,
		release:     func() { released = true },
	}

	rec := httptest.NewRecorder()
	if err := art.StreamTo(rec); err != nil {
		t.Fatalf("StreamTo failed: %v", err)
	}
	art.Close()

	if rec.Code != http.StatusOK {
		t.Fatalf("got status %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), `filename="clip.mp4"`) {
		t.Fatalf("unexpected Content-Disposition: %q", rec.Header().Get("Content-Disposition"))
	}
	if rec.Body.String() != string(payload) {
		t.Fatalf("unexpected body: %q", rec.Body.String())
	}
	if !released {
		t.Fatal("expected concurrency slot to be released on Close")
	}
	if _, err := os.Stat(jobDir); !os.IsNotExist(err) {
		t.Fatal("expected jobDir to be removed on Close")
	}
}

func TestDownloadValidationAndBusyGuard(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	limiter := middleware.NewConcurrencyLimiter(1)
	svc := NewService("yt-dlp", "ffmpeg", "gallery-dl", t.TempDir(), 1024*1024, 10*time.Second, limiter, logger)

	// Invalid preset rejected before acquiring slot.
	if _, err := svc.DownloadVideo(context.Background(), "https://youtu.be/abc", "bad_preset;rm", "test"); !errors.Is(err, ErrInvalidPreset) {
		t.Fatalf("got err=%v, want ErrInvalidPreset", err)
	}

	// Exhaust concurrency limiter.
	if !limiter.TryAcquire() {
		t.Fatal("expected acquire to succeed")
	}
	defer limiter.Release()

	if _, err := svc.DownloadVideo(context.Background(), "https://youtu.be/abc", "720p", "test"); !errors.Is(err, ErrServerBusy) {
		t.Fatalf("got err=%v, want ErrServerBusy", err)
	}
}

func TestOrphanSweeper(t *testing.T) {
	base := t.TempDir()
	oldDir := filepath.Join(base, "job-old")
	freshDir := filepath.Join(base, "job-fresh")
	_ = os.MkdirAll(oldDir, 0o750)
	_ = os.MkdirAll(freshDir, 0o750)

	past := time.Now().Add(-2 * time.Hour)
	_ = os.Chtimes(oldDir, past, past)

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService("yt-dlp", "ffmpeg", "gallery-dl", base, 1024, time.Second, middleware.NewConcurrencyLimiter(1), logger)
	svc.sweepOrphans(time.Now(), 30*time.Minute)

	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatal("expected old orphan dir to be removed")
	}
	if _, err := os.Stat(freshDir); err != nil {
		t.Fatal("expected fresh dir to remain")
	}
}
