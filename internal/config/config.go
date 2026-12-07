package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings loaded from environment variables.
type Config struct {
	Port                   string
	AppEnv                 string
	LogLevel               string
	MaxConcurrentDownloads int
	MaxFileSizeBytes       int64 // 0 means unlimited
	ExtractTimeout         time.Duration
	DownloadTimeout        time.Duration
	RateLimitPerMin        int
	TempDir                string
	YtDlpPath              string
	FFmpegPath             string
	GalleryDlPath          string
	YtDlpCookiesFile       string
	GalleryDlCookiesFile   string
	FrameAncestors         string
}

// Load reads configuration from environment variables with production-safe defaults.
func Load() Config {
	tempDir := getEnv("TEMP_DIR", "")
	if tempDir == "" {
		tempDir = filepath.Join(os.TempDir(), "savethatvid")
	}

	frameAncestors := getEnv("FRAME_ANCESTORS", "")
	if frameAncestors == "" && strings.TrimSpace(os.Getenv("SPACE_ID")) != "" {
		frameAncestors = "https://huggingface.co"
	}

	maxMB := getEnvNonNegativeInt("MAX_FILE_SIZE_MB", 0)

	return Config{
		Port:                   getEnv("PORT", "8080"),
		AppEnv:                 strings.ToLower(getEnv("APP_ENV", "development")),
		LogLevel:               strings.ToLower(getEnv("LOG_LEVEL", "info")),
		MaxConcurrentDownloads: getEnvInt("MAX_CONCURRENT_DOWNLOADS", 4),
		MaxFileSizeBytes:       int64(maxMB) * 1024 * 1024,
		ExtractTimeout:         time.Duration(getEnvInt("EXTRACT_TIMEOUT_SEC", 45)) * time.Second,
		DownloadTimeout:        time.Duration(getEnvInt("DOWNLOAD_TIMEOUT_SEC", 600)) * time.Second,
		RateLimitPerMin:        getEnvInt("RATE_LIMIT_PER_MIN", 30),
		TempDir:                tempDir,
		YtDlpPath:              getEnv("YTDLP_PATH", "yt-dlp"),
		FFmpegPath:             getEnv("FFMPEG_PATH", "ffmpeg"),
		GalleryDlPath:          getEnv("GALLERYDL_PATH", "gallery-dl"),
		YtDlpCookiesFile:       getEnv("YTDLP_COOKIES_FILE", ""),
		GalleryDlCookiesFile:   getEnv("GALLERYDL_COOKIES_FILE", ""),
		FrameAncestors:         frameAncestors,
	}
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return fallback
	}
	return n
}

func getEnvNonNegativeInt(key string, fallback int) int {
	v := strings.TrimSpace(os.Getenv(key))
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}
