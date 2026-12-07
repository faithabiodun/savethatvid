package extractor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"
	"time"

	"savethatvid/internal/validator"
)

// Service orchestrates cached metadata extraction across yt-dlp (video) and gallery-dl (photos).
type Service struct {
	ytdlpPath        string
	gallerydlPath    string
	ytdlpCookies     string
	gallerydlCookies string
	timeout          time.Duration
	cache            *Cache
	logger           *slog.Logger
}

// NewService creates a new unified media extraction service.
func NewService(
	ctx context.Context,
	ytdlpPath, gallerydlPath, ytdlpCookies, gallerydlCookies string,
	timeout time.Duration,
	logger *slog.Logger,
) *Service {
	return &Service{
		ytdlpPath:        ytdlpPath,
		gallerydlPath:    gallerydlPath,
		ytdlpCookies:     ytdlpCookies,
		gallerydlCookies: gallerydlCookies,
		timeout:          timeout,
		cache:            NewCache(ctx, 5*time.Minute),
		logger:           logger,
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
	info, ytdlpErr := ExtractWithYtDlp(reqCtx, s.ytdlpPath, s.ytdlpCookies, normalizedURL, platform)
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
	photoInfo, galleryErr := ExtractWithGalleryDl(reqCtx, s.gallerydlPath, s.gallerydlCookies, normalizedURL, platform)
	if galleryErr != nil {
		return nil, fmt.Errorf("yt-dlp: %w; gallery-dl: %v", ytdlpErr, galleryErr)
	}

	s.cache.Set(normalizedURL, photoInfo)
	return photoInfo, nil
}

// FriendlyError converts raw extractor/downloader errors into clear, safe user messages.
func FriendlyError(err error) string {
	if err == nil {
		return ""
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return "The request timed out while contacting the platform. Please try again."
	}

	lower := strings.ToLower(err.Error())
	switch {
	case strings.Contains(lower, "timed out") || strings.Contains(lower, "deadline exceeded"):
		return "The request timed out while contacting the platform. Please try again."
	case strings.Contains(lower, "confirm you’re not a bot") || strings.Contains(lower, "confirm you're not a bot"):
		return "YouTube temporarily blocked this cloud server IP with a bot check. Configure YTDLP_COOKIES_FILE on the server or try another platform."
	case strings.Contains(lower, "private") || strings.Contains(lower, "login required") || strings.Contains(lower, "sign in") || strings.Contains(lower, "cookies"):
		return "This post requires login or is private. Only public posts can be downloaded without server cookies."
	case strings.Contains(lower, "unavailable") || strings.Contains(lower, "removed") || strings.Contains(lower, "not found") || strings.Contains(lower, "404"):
		return "This media is unavailable or has been deleted."
	case strings.Contains(lower, "age") && strings.Contains(lower, "restrict"):
		return "This video is age-restricted and requires authenticated cookies to download."
	default:
		return "Could not fetch media from this link. Make sure the post is public and try again."
	}
}
