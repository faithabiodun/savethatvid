package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"

	"savethatvid/internal/config"
	"savethatvid/internal/downloader"
	"savethatvid/internal/extractor"
	"savethatvid/internal/handler"
	"savethatvid/internal/middleware"
	"savethatvid/web"
)

func main() {
	cfg := config.Load()
	logger := newLogger(cfg)

	if err := os.MkdirAll(cfg.TempDir, 0o750); err != nil {
		logger.Error("failed to initialize temp directory", "dir", cfg.TempDir, "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	rateLimiter := middleware.NewRateLimiter(ctx, cfg.RateLimitPerMin, time.Minute)
	concurrencyLimiter := middleware.NewConcurrencyLimiter(cfg.MaxConcurrentDownloads)

	extSvc := extractor.NewService(
		ctx,
		cfg.YtDlpPath,
		cfg.GalleryDlPath,
		cfg.YtDlpCookiesFile,
		cfg.GalleryDlCookiesFile,
		cfg.ExtractTimeout,
		logger,
	)
	dlSvc := downloader.NewService(
		cfg.YtDlpPath,
		cfg.FFmpegPath,
		cfg.GalleryDlPath,
		cfg.YtDlpCookiesFile,
		cfg.GalleryDlCookiesFile,
		cfg.TempDir,
		cfg.MaxFileSizeBytes,
		cfg.DownloadTimeout,
		concurrencyLimiter,
		logger,
	)
	dlSvc.StartOrphanSweeper(ctx, 10*time.Minute, 30*time.Minute)

	appHandler, err := handler.New(extSvc, dlSvc, web.FS, logger)
	if err != nil {
		logger.Error("failed to initialize templates", "error", err)
		os.Exit(1)
	}

	staticFS, err := fs.Sub(web.FS, "static")
	if err != nil {
		logger.Error("failed to mount static assets", "error", err)
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthHandler(cfg))
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	mux.HandleFunc("GET /{$}", appHandler.Home)
	mux.HandleFunc("POST /fetch", appHandler.Fetch)
	mux.HandleFunc("GET /download", appHandler.Download)

	var root http.Handler = mux
	root = rateLimiter.Middleware(root)
	root = middleware.SecurityHeadersWithFrameAncestors(cfg.FrameAncestors)(root)
	root = middleware.RequestLogger(logger)(root)
	root = middleware.Recover(logger)(root)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           root,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		logger.Info("server starting",
			"addr", "http://localhost:"+cfg.Port,
			"env", cfg.AppEnv,
			"temp_dir", cfg.TempDir,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutdown signal received, draining active requests")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("server stopped cleanly")
}

func newLogger(cfg config.Config) *slog.Logger {
	var level slog.Level
	switch cfg.LogLevel {
	case "debug":
		level = slog.LevelDebug
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	default:
		level = slog.LevelInfo
	}

	opts := &slog.HandlerOptions{Level: level}
	if cfg.AppEnv == "production" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

type healthResponse struct {
	Status       string          `json:"status"`
	Dependencies map[string]bool `json:"dependencies"`
}

func healthHandler(cfg config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		deps := map[string]bool{
			"yt-dlp":     binaryAvailable(cfg.YtDlpPath),
			"ffmpeg":     binaryAvailable(cfg.FFmpegPath),
			"gallery-dl": binaryAvailable(cfg.GalleryDlPath),
		}

		status := "ok"
		code := http.StatusOK
		if !deps["yt-dlp"] || !deps["ffmpeg"] {
			status = "degraded"
			code = http.StatusServiceUnavailable
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(healthResponse{
			Status:       status,
			Dependencies: deps,
		})
	}
}

func binaryAvailable(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}
