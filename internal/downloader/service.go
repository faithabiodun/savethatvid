package downloader

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"savethatvid/internal/extractor"
	"savethatvid/internal/middleware"
	"savethatvid/internal/validator"
)

var (
	ErrServerBusy    = errors.New("server is busy processing other downloads; please try again in a few seconds")
	ErrInvalidPreset = errors.New("invalid quality format requested")
	ErrFileTooLarge  = errors.New("file exceeds the maximum allowed download size")
	ErrNoOutputFile  = errors.New("download completed but no media file was produced")
)

// Artifact represents a ready-to-stream downloaded file inside an isolated temp directory.
// Callers must always call Close() to remove temporary files and release the concurrency slot.
type Artifact struct {
	FilePath    string
	Filename    string
	ContentType string
	Size        int64
	jobDir      string
	release     func()
	closeOnce   sync.Once
}

// Close removes the isolated job workspace and releases the concurrency slot.
func (a *Artifact) Close() {
	a.closeOnce.Do(func() {
		if a.jobDir != "" {
			_ = os.RemoveAll(a.jobDir)
		}
		if a.release != nil {
			a.release()
		}
	})
}

// StreamTo writes download headers and streams the file contents to the HTTP response.
func (a *Artifact) StreamTo(w http.ResponseWriter) error {
	f, err := os.Open(a.FilePath)
	if err != nil {
		return err
	}
	defer f.Close()

	w.Header().Set("Content-Type", a.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, a.Filename))
	if a.Size > 0 {
		w.Header().Set("Content-Length", strconv.FormatInt(a.Size, 10))
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)

	_, err = io.Copy(w, f)
	return err
}

// Service manages concurrent yt-dlp/FFmpeg video downloads and gallery-dl photo/carousel downloads.
type Service struct {
	ytdlpPath        string
	ffmpegPath       string
	gallerydlPath    string
	ytdlpCookies     string
	gallerydlCookies string
	tempDir          string
	maxFileSizeBytes int64 // 0 means unlimited
	timeout          time.Duration
	limiter          *middleware.ConcurrencyLimiter
	logger           *slog.Logger
}

// NewService creates a new media download service.
func NewService(
	ytdlpPath, ffmpegPath, gallerydlPath, ytdlpCookies, gallerydlCookies, tempDir string,
	maxFileSizeBytes int64,
	timeout time.Duration,
	limiter *middleware.ConcurrencyLimiter,
	logger *slog.Logger,
) *Service {
	return &Service{
		ytdlpPath:        ytdlpPath,
		ffmpegPath:       ffmpegPath,
		gallerydlPath:    gallerydlPath,
		ytdlpCookies:     ytdlpCookies,
		gallerydlCookies: gallerydlCookies,
		tempDir:          tempDir,
		maxFileSizeBytes: maxFileSizeBytes,
		timeout:          timeout,
		limiter:          limiter,
		logger:           logger,
	}
}

// StartOrphanSweeper periodically deletes stale job-* temp directories left behind by crashes.
func (s *Service) StartOrphanSweeper(ctx context.Context, interval, maxAge time.Duration) {
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.sweepOrphans(now, maxAge)
			}
		}
	}()
}

func (s *Service) sweepOrphans(now time.Time, maxAge time.Duration) {
	entries, err := os.ReadDir(s.tempDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "job-") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if now.Sub(info.ModTime()) > maxAge {
			path := filepath.Join(s.tempDir, entry.Name())
			if err := os.RemoveAll(path); err == nil {
				s.logger.Info("removed orphaned temp job dir", "path", path)
			}
		}
	}
}

// DownloadVideo downloads and merges video+audio (or extracts MP3) using yt-dlp and FFmpeg.
func (s *Service) DownloadVideo(ctx context.Context, mediaURL, presetID, title string) (*Artifact, error) {
	selector, audioOnly, ok := extractor.PresetSelector(presetID)
	if !ok {
		return nil, ErrInvalidPreset
	}

	if !s.limiter.TryAcquire() {
		return nil, ErrServerBusy
	}

	jobDir, err := os.MkdirTemp(s.tempDir, "job-")
	if err != nil {
		s.limiter.Release()
		return nil, fmt.Errorf("failed to create temp workspace: %w", err)
	}

	cleanupOnErr := func() {
		_ = os.RemoveAll(jobDir)
		s.limiter.Release()
	}

	dlCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	outTemplate := filepath.Join(jobDir, "media.%(ext)s")
	args := []string{
		"--no-playlist",
		"--no-warnings",
		"--restrict-filenames",
		"-f", selector,
		"-o", outTemplate,
	}
	if s.maxFileSizeBytes > 0 {
		args = append(args, "--max-filesize", fmt.Sprintf("%d", s.maxFileSizeBytes))
	}
	if _, err := exec.LookPath("node"); err == nil {
		args = append(args, "--js-runtimes", "node")
	}
	if s.ytdlpCookies != "" {
		if _, err := os.Stat(s.ytdlpCookies); err == nil {
			args = append(args, "--cookies", s.ytdlpCookies)
		}
	}

	if ffmpegLoc := resolveBinaryDir(s.ffmpegPath); ffmpegLoc != "" {
		args = append(args, "--ffmpeg-location", ffmpegLoc)
	}

	if audioOnly {
		args = append(args, "-x", "--audio-format", "mp3", "--audio-quality", "192K")
	} else {
		args = append(args, "--merge-output-format", "mp4")
	}

	args = append(args, "--", mediaURL)

	cmd := exec.CommandContext(dlCtx, s.ytdlpPath, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		cleanupOnErr()
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("download failed: %s", msg)
	}

	filePath, size, err := findLargestFile(jobDir)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}
	if s.maxFileSizeBytes > 0 && size > s.maxFileSizeBytes {
		cleanupOnErr()
		return nil, ErrFileTooLarge
	}

	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(filePath)), ".")
	if ext == "" {
		if audioOnly {
			ext = "mp3"
		} else {
			ext = "mp4"
		}
	}

	contentType := "video/mp4"
	if audioOnly || ext == "mp3" {
		contentType = "audio/mpeg"
	} else if mt := mime.TypeByExtension("." + ext); mt != "" {
		contentType = mt
	}

	safeName := validator.SanitizeFilename(title) + "." + ext

	return &Artifact{
		FilePath:    filePath,
		Filename:    safeName,
		ContentType: contentType,
		Size:        size,
		jobDir:      jobDir,
		release:     s.limiter.Release,
	}, nil
}

// DownloadPhotos downloads a photo post or carousel via gallery-dl.
// If photoIndex > 0, returns that specific 1-based photo. If photoIndex == 0 and multiple photos exist, returns a zip.
func (s *Service) DownloadPhotos(ctx context.Context, mediaURL, title string, photoIndex int) (*Artifact, error) {
	if !s.limiter.TryAcquire() {
		return nil, ErrServerBusy
	}

	jobDir, err := os.MkdirTemp(s.tempDir, "job-")
	if err != nil {
		s.limiter.Release()
		return nil, fmt.Errorf("failed to create temp workspace: %w", err)
	}

	cleanupOnErr := func() {
		_ = os.RemoveAll(jobDir)
		s.limiter.Release()
	}

	dlCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	gArgs := []string{"-D", jobDir}
	if s.gallerydlCookies != "" {
		if _, err := os.Stat(s.gallerydlCookies); err == nil {
			gArgs = append(gArgs, "--cookies", s.gallerydlCookies)
		}
	}
	gArgs = append(gArgs, "--", mediaURL)

	cmd := exec.CommandContext(dlCtx, s.gallerydlPath, gArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		cleanupOnErr()
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("photo download failed: %s", msg)
	}

	files, err := listDownloadedFiles(jobDir)
	if err != nil || len(files) == 0 {
		cleanupOnErr()
		return nil, ErrNoOutputFile
	}

	baseName := validator.SanitizeFilename(title)

	// Single photo requested or only 1 photo exists.
	if len(files) == 1 || (photoIndex > 0 && photoIndex <= len(files)) {
		idx := 0
		if photoIndex > 0 && photoIndex <= len(files) {
			idx = photoIndex - 1
		}
		target := files[idx]
		info, err := os.Stat(target)
		if err != nil {
			cleanupOnErr()
			return nil, err
		}
		if s.maxFileSizeBytes > 0 && info.Size() > s.maxFileSizeBytes {
			cleanupOnErr()
			return nil, ErrFileTooLarge
		}

		ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(target)), ".")
		if ext == "" {
			ext = "jpg"
		}
		ct := mime.TypeByExtension("." + ext)
		if ct == "" {
			ct = "application/octet-stream"
		}

		filename := fmt.Sprintf("%s.%s", baseName, ext)
		if len(files) > 1 {
			filename = fmt.Sprintf("%s-%d.%s", baseName, idx+1, ext)
		}

		return &Artifact{
			FilePath:    target,
			Filename:    filename,
			ContentType: ct,
			Size:        info.Size(),
			jobDir:      jobDir,
			release:     s.limiter.Release,
		}, nil
	}

	// Multiple photos: package into a zip archive.
	zipPath := filepath.Join(jobDir, "photos.zip")
	zipSize, err := buildZip(zipPath, files, baseName, s.maxFileSizeBytes)
	if err != nil {
		cleanupOnErr()
		return nil, err
	}

	return &Artifact{
		FilePath:    zipPath,
		Filename:    baseName + "-photos.zip",
		ContentType: "application/zip",
		Size:        zipSize,
		jobDir:      jobDir,
		release:     s.limiter.Release,
	}, nil
}

func buildZip(destPath string, files []string, baseName string, maxBytes int64) (int64, error) {
	out, err := os.Create(destPath)
	if err != nil {
		return 0, err
	}

	zw := zip.NewWriter(out)
	var totalBytes int64

	for i, srcPath := range files {
		info, err := os.Stat(srcPath)
		if err != nil {
			_ = zw.Close()
			_ = out.Close()
			return 0, err
		}
		totalBytes += info.Size()
		if maxBytes > 0 && totalBytes > maxBytes {
			_ = zw.Close()
			_ = out.Close()
			return 0, ErrFileTooLarge
		}

		ext := filepath.Ext(srcPath)
		entryName := fmt.Sprintf("%s-%02d%s", baseName, i+1, ext)
		w, err := zw.Create(entryName)
		if err != nil {
			_ = zw.Close()
			_ = out.Close()
			return 0, err
		}

		f, err := os.Open(srcPath)
		if err != nil {
			_ = zw.Close()
			_ = out.Close()
			return 0, err
		}
		_, copyErr := io.Copy(w, f)
		_ = f.Close()
		if copyErr != nil {
			_ = zw.Close()
			_ = out.Close()
			return 0, copyErr
		}
	}

	if err := zw.Close(); err != nil {
		_ = out.Close()
		return 0, err
	}
	if err := out.Close(); err != nil {
		return 0, err
	}

	fi, err := os.Stat(destPath)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

func listDownloadedFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, e := range entries {
		if e.IsDir() || strings.HasSuffix(e.Name(), ".part") {
			continue
		}
		files = append(files, filepath.Join(dir, e.Name()))
	}
	sort.Strings(files)
	return files, nil
}

func findLargestFile(dir string) (string, int64, error) {
	files, err := listDownloadedFiles(dir)
	if err != nil || len(files) == 0 {
		return "", 0, ErrNoOutputFile
	}
	var bestPath string
	var bestSize int64
	for _, p := range files {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if info.Size() >= bestSize {
			bestSize = info.Size()
			bestPath = p
		}
	}
	if bestPath == "" {
		return "", 0, ErrNoOutputFile
	}
	return bestPath, bestSize, nil
}

func resolveBinaryDir(bin string) string {
	path, err := exec.LookPath(bin)
	if err != nil {
		return ""
	}
	return filepath.Dir(path)
}
