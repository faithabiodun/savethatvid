package extractor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"savethatvid/internal/validator"
)

type ytdlpPayload struct {
	Title     string        `json:"title"`
	Uploader  string        `json:"uploader"`
	Channel   string        `json:"channel"`
	Thumbnail string        `json:"thumbnail"`
	Duration  float64       `json:"duration"`
	Formats   []ytdlpFormat `json:"formats"`
}

type ytdlpFormat struct {
	FormatID       string  `json:"format_id"`
	Ext            string  `json:"ext"`
	Height         int     `json:"height"`
	VCodec         string  `json:"vcodec"`
	ACodec         string  `json:"acodec"`
	Filesize       int64   `json:"filesize"`
	FilesizeApprox float64 `json:"filesize_approx"`
}

func (f ytdlpFormat) approxSize() int64 {
	if f.Filesize > 0 {
		return f.Filesize
	}
	if f.FilesizeApprox > 0 {
		return int64(f.FilesizeApprox)
	}
	return 0
}

type qualityTier struct {
	id       string
	label    string
	height   int
	selector string
}

var standardTiers = []qualityTier{
	{id: "2160p", label: "4K Ultra HD (2160p)", height: 2160, selector: "bestvideo[height<=2160]+bestaudio/best[height<=2160]/best"},
	{id: "1440p", label: "2K QHD (1440p)", height: 1440, selector: "bestvideo[height<=1440]+bestaudio/best[height<=1440]/best"},
	{id: "1080p", label: "Full HD (1080p)", height: 1080, selector: "bestvideo[height<=1080]+bestaudio/best[height<=1080]/best"},
	{id: "720p", label: "HD (720p)", height: 720, selector: "bestvideo[height<=720]+bestaudio/best[height<=720]/best"},
	{id: "480p", label: "SD (480p)", height: 480, selector: "bestvideo[height<=480]+bestaudio/best[height<=480]/best"},
	{id: "360p", label: "Data Saver (360p)", height: 360, selector: "bestvideo[height<=360]+bestaudio/best[height<=360]/best"},
}

// PresetSelector maps a safe preset ID back to its yt-dlp format selector.
func PresetSelector(presetID string) (selector string, audioOnly bool, ok bool) {
	if presetID == "audio_mp3" {
		return "bestaudio/best", true, true
	}
	if presetID == "best" {
		return "bestvideo+bestaudio/best", false, true
	}
	for _, tier := range standardTiers {
		if tier.id == presetID {
			return tier.selector, false, true
		}
	}
	return "", false, false
}

// ExtractWithYtDlp invokes yt-dlp to extract video/audio metadata.
func ExtractWithYtDlp(ctx context.Context, binary, cookiesFile, mediaURL string, platform validator.Platform) (*MediaInfo, error) {
	args := []string{
		"--dump-single-json",
		"--no-playlist",
		"--no-warnings",
		"--skip-download",
	}
	if _, err := exec.LookPath("node"); err == nil {
		args = append(args, "--js-runtimes", "node")
	}
	if cookiesFile != "" {
		if _, err := os.Stat(cookiesFile); err == nil {
			args = append(args, "--cookies", cookiesFile)
		}
	}
	args = append(args, "--", mediaURL)

	cmd := exec.CommandContext(ctx, binary, args...)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, fmt.Errorf("extraction timed out: %w", ctx.Err())
		}
		errMsg := strings.TrimSpace(stderr.String())
		if errMsg == "" {
			errMsg = err.Error()
		}
		return nil, fmt.Errorf("yt-dlp failed: %s", errMsg)
	}

	return ParseYtDlpJSON(stdout.Bytes(), mediaURL, platform)
}

// ParseYtDlpJSON parses raw yt-dlp JSON output into a normalized MediaInfo.
func ParseYtDlpJSON(data []byte, mediaURL string, platform validator.Platform) (*MediaInfo, error) {
	var payload ytdlpPayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("failed to parse yt-dlp metadata: %w", err)
	}

	if len(payload.Formats) == 0 && payload.Title == "" {
		return nil, errors.New("no playable video formats found")
	}

	uploader := strings.TrimSpace(payload.Uploader)
	if uploader == "" {
		uploader = strings.TrimSpace(payload.Channel)
	}

	title := strings.TrimSpace(payload.Title)
	if title == "" {
		title = "Untitled Video"
	}

	formats := buildVideoFormats(payload.Formats)

	return &MediaInfo{
		URL:       mediaURL,
		Platform:  platform,
		Kind:      MediaKindVideo,
		Title:     title,
		Uploader:  uploader,
		Thumbnail: strings.TrimSpace(payload.Thumbnail),
		Duration:  int(payload.Duration),
		Formats:   formats,
	}, nil
}

func buildVideoFormats(raw []ytdlpFormat) []VideoFormat {
	var bestAudioSize int64
	tierSizes := make(map[int]int64)
	maxHeight := 0

	for _, f := range raw {
		hasVideo := f.VCodec != "" && f.VCodec != "none"
		hasAudio := f.ACodec != "" && f.ACodec != "none"
		sz := f.approxSize()

		if hasAudio && !hasVideo && sz > bestAudioSize {
			bestAudioSize = sz
		}
		if hasVideo && f.Height > 0 {
			if f.Height > maxHeight {
				maxHeight = f.Height
			}
			for _, tier := range standardTiers {
				if f.Height <= tier.height && f.Height >= tier.height-120 {
					total := sz
					if !hasAudio && total > 0 {
						total += bestAudioSize
					}
					if total > tierSizes[tier.height] {
						tierSizes[tier.height] = total
					}
				}
			}
		}
	}

	var out []VideoFormat
	for _, tier := range standardTiers {
		if maxHeight >= tier.height {
			out = append(out, VideoFormat{
				ID:            tier.id,
				Label:         tier.label,
				Ext:           "mp4",
				Height:        tier.height,
				FilesizeBytes: tierSizes[tier.height],
				Selector:      tier.selector,
			})
		}
	}

	// Some platforms (e.g. short clips on X/TikTok/Instagram) don't expose standard heights.
	if len(out) == 0 {
		out = append(out, VideoFormat{
			ID:       "best",
			Label:    "Best Quality Video (MP4)",
			Ext:      "mp4",
			Selector: "bestvideo+bestaudio/best",
		})
	}

	// Always offer an MP3 audio extraction option.
	out = append(out, VideoFormat{
		ID:            "audio_mp3",
		Label:         "Audio Only (MP3)",
		Ext:           "mp3",
		FilesizeBytes: bestAudioSize,
		AudioOnly:     true,
		Selector:      "bestaudio/best",
	})

	return out
}
