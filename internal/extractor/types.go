package extractor

import (
	"fmt"
	"savethatvid/internal/validator"
)

// MediaKind distinguishes video/audio posts from photo/carousel posts.
type MediaKind string

const (
	MediaKindVideo MediaKind = "video"
	MediaKindPhoto MediaKind = "photo"
)

// MediaInfo is the normalized metadata returned for any supported social media URL.
type MediaInfo struct {
	URL       string             `json:"url"`
	Platform  validator.Platform `json:"platform"`
	Kind      MediaKind          `json:"kind"`
	Title     string             `json:"title"`
	Uploader  string             `json:"uploader"`
	Thumbnail string             `json:"thumbnail"`
	Duration  int                `json:"duration"`
	Formats   []VideoFormat      `json:"formats,omitempty"`
	Photos    []PhotoItem        `json:"photos,omitempty"`
}

// DurationFormatted formats duration seconds as M:SS or H:MM:SS.
func (m MediaInfo) DurationFormatted() string {
	if m.Duration <= 0 {
		return ""
	}
	h := m.Duration / 3600
	min := (m.Duration % 3600) / 60
	sec := m.Duration % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, min, sec)
	}
	return fmt.Sprintf("%d:%02d", min, sec)
}

// VideoFormat represents a clean, safe downloadable video or audio preset.
type VideoFormat struct {
	ID            string `json:"id"`
	Label         string `json:"label"`
	Ext           string `json:"ext"`
	Height        int    `json:"height"`
	FilesizeBytes int64  `json:"filesize_bytes"`
	AudioOnly     bool   `json:"audio_only"`
	Selector      string `json:"-"` // yt-dlp -f selector (never trusted directly from client)
}

// SizeLabel formats FilesizeBytes as a human-readable string (e.g. "12.4 MB").
func (f VideoFormat) SizeLabel() string {
	if f.FilesizeBytes <= 0 {
		return ""
	}
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
	)
	sz := float64(f.FilesizeBytes)
	switch {
	case sz >= gb:
		return fmt.Sprintf("~%.1f GB", sz/gb)
	case sz >= mb:
		return fmt.Sprintf("~%.1f MB", sz/mb)
	default:
		return fmt.Sprintf("~%.0f KB", sz/kb)
	}
}

// PhotoItem represents a single downloadable photo from a post or carousel.
type PhotoItem struct {
	Index  int    `json:"index"`
	URL    string `json:"url"`
	Ext    string `json:"ext"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}
