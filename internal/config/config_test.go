package config

import (
	"testing"
	"time"
)

func TestLoadDefaultsAndOverrides(t *testing.T) {
	t.Setenv("PORT", "9090")
	t.Setenv("APP_ENV", "PRODUCTION")
	t.Setenv("MAX_CONCURRENT_DOWNLOADS", "8")
	t.Setenv("MAX_FILE_SIZE_MB", "0")
	t.Setenv("EXTRACT_TIMEOUT_SEC", "45")
	t.Setenv("RATE_LIMIT_PER_MIN", "-5") // invalid -> should fall back to default 30
	t.Setenv("YTDLP_COOKIES_FILE", "/etc/secrets/cookies.txt")

	cfg := Load()

	if cfg.Port != "9090" {
		t.Errorf("Port = %q, want 9090", cfg.Port)
	}
	if cfg.AppEnv != "production" {
		t.Errorf("AppEnv = %q, want production", cfg.AppEnv)
	}
	if cfg.MaxConcurrentDownloads != 8 {
		t.Errorf("MaxConcurrentDownloads = %d, want 8", cfg.MaxConcurrentDownloads)
	}
	if cfg.MaxFileSizeBytes != 0 {
		t.Errorf("MaxFileSizeBytes = %d, want 0 (unlimited)", cfg.MaxFileSizeBytes)
	}
	if cfg.ExtractTimeout != 45*time.Second {
		t.Errorf("ExtractTimeout = %v, want 45s", cfg.ExtractTimeout)
	}
	if cfg.RateLimitPerMin != 30 {
		t.Errorf("RateLimitPerMin = %d, want fallback 30", cfg.RateLimitPerMin)
	}
	if cfg.YtDlpCookiesFile != "/etc/secrets/cookies.txt" {
		t.Errorf("YtDlpCookiesFile = %q, want /etc/secrets/cookies.txt", cfg.YtDlpCookiesFile)
	}
}
