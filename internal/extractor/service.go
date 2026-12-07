package extractor

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"time"

	"savethatvid/internal/validator"
)

// Service orchestrates cached metadata extraction across yt-dlp (video) and gallery-dl (photos).
type Service struct {
	ytdlpPath     string
	gallerydlPath string
	timeout       time.Duration
	cache         *Cache
	logger        *slog.Logger
}

// NewService creates a new unified media extraction service.
func NewService(ctx context.Context, ytdlpPath, gallerydlPath string, timeout time.Duration, logger *slog.Logger) *Service {
	return &Service{
		ytdlpPath:     ytdlpPath,
		gallerydlPath: gallerydlPath,
		timeout:       timeout,
		cache:         NewCache(ctx, 5*time.Minute),
		logger:        logger,
	}
}

// Extract resolves metadata for any validated social media URL, caching results for 5 minutes.
func (s *Service) Extract(ctx context.Context, normalizedURL string, platform validator.Platform) (*MediaInfo, error) {
	if cached, ok := s.cache.Get(normalizedURL); ok {
		s.logger.Debug("extractor cache hit", "platform", platform)
		return cached, nil
	}

	reqCtx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()

	// Try yt-dlp first for video/audio platforms.
	info, ytdlpErr := ExtractWithYtDlp(reqCtx, s.ytdlpPath, normalizedURL, platform)
	if ytdlpErr == nil {
		s.cache.Set(normalizedURL, info)
		return info, nil
	}

	// YouTube is video-only; do not fall back to gallery-dl.
	if platform == validator.PlatformYouTube {
		return nil, fmt.Errorf("could not extract video from YouTube: %w", ytdlpErr)
	}

	// For Instagram, X, Facebook, and TikTok, fall back to gallery-dl for photo/carousel posts.
	if _, lookErr := exec.LookPath(s.gallerydlPath); lookErr != nil {
		return nil, fmt.Errorf("could not extract video (and gallery-dl is not installed for photo posts): %w", ytdlpErr)
	}

	s.logger.Debug("yt-dlp failed, falling back to gallery-dl", "platform", platform, "ytdlp_err", ytdlpErr)
	photoInfo, galleryErr := ExtractWithGalleryDl(reqCtx, s.gallerydlPath, normalizedURL, platform)
	if galleryErr != nil {
		return nil, fmt.Errorf("unable to extract media from this link (may be private, deleted, or unsupported)")
	}

	s.cache.Set(normalizedURL, photoInfo)
	return photoInfo, nil
}
