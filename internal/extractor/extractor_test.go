package extractor

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"savethatvid/internal/validator"
)

func TestParseYtDlpJSON(t *testing.T) {
	raw := []byte(`{
		"title": "Sample HD Clip",
		"uploader": "CreatorOne",
		"thumbnail": "https://i.ytimg.com/vi/abc/hqdefault.jpg",
		"duration": 125.4,
		"formats": [
			{"format_id": "140", "ext": "m4a", "vcodec": "none", "acodec": "mp4a", "filesize": 2000000},
			{"format_id": "135", "ext": "mp4", "height": 480, "vcodec": "avc1", "acodec": "none", "filesize": 5000000},
			{"format_id": "136", "ext": "mp4", "height": 720, "vcodec": "avc1", "acodec": "none", "filesize": 10000000},
			{"format_id": "137", "ext": "mp4", "height": 1080, "vcodec": "avc1", "acodec": "none", "filesize": 20000000}
		]
	}`)

	info, err := ParseYtDlpJSON(raw, "https://youtube.com/watch?v=abc", validator.PlatformYouTube)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Kind != MediaKindVideo {
		t.Fatalf("got kind %q, want video", info.Kind)
	}
	if info.DurationFormatted() != "2:05" {
		t.Fatalf("got duration %q, want 2:05", info.DurationFormatted())
	}
	// Should include 1080p, 720p, 480p, 360p, and audio_mp3
	if len(info.Formats) != 5 {
		t.Fatalf("got %d formats, want 5: %+v", len(info.Formats), info.Formats)
	}
	if info.Formats[0].ID != "1080p" {
		t.Fatalf("first format = %q, want 1080p", info.Formats[0].ID)
	}
	if !info.Formats[len(info.Formats)-1].AudioOnly {
		t.Fatalf("last format should be audio_mp3")
	}
}

func TestParseGalleryDlJSON(t *testing.T) {
	raw := []byte(`[
		[2, {"username": "photog", "description": "Sunset in Lagos"}],
		[3, "https://pbs.twimg.com/media/img1.jpg", {"extension": "jpg", "width": 1200, "height": 800}],
		[3, "https://pbs.twimg.com/media/img2.png", {"extension": "png", "width": 1080, "height": 1080}]
	]`)

	info, err := ParseGalleryDlJSON(raw, "https://x.com/photog/status/123", validator.PlatformX)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if info.Kind != MediaKindPhoto {
		t.Fatalf("got kind %q, want photo", info.Kind)
	}
	if len(info.Photos) != 2 {
		t.Fatalf("got %d photos, want 2", len(info.Photos))
	}
	if info.Title != "Sunset in Lagos" || info.Uploader != "photog" {
		t.Fatalf("unexpected metadata: title=%q uploader=%q", info.Title, info.Uploader)
	}
	if info.Photos[0].URL != "https://pbs.twimg.com/media/img1.jpg" {
		t.Fatalf("unexpected first photo URL: %q", info.Photos[0].URL)
	}
}

func TestCacheExpiry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c := NewCache(ctx, 40*time.Millisecond)
	c.Set("k1", &MediaInfo{Title: "Cached"})

	if got, ok := c.Get("k1"); !ok || got.Title != "Cached" {
		t.Fatalf("expected cache hit")
	}

	time.Sleep(60 * time.Millisecond)
	if _, ok := c.Get("k1"); ok {
		t.Fatalf("expected cache entry to expire")
	}
}

func TestFriendlyError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"timeout", context.DeadlineExceeded, "timed out"},
		{"youtube bot", errors.New("Sign in to confirm you're not a bot"), "bot check"},
		{"private", errors.New("ERROR: login required to view this private post"), "requires login"},
		{"deleted", errors.New("Video unavailable"), "unavailable"},
		{"generic", errors.New("some internal stderr stack"), "Make sure the post is public"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := FriendlyError(tc.err)
			if !strings.Contains(strings.ToLower(got), strings.ToLower(tc.want)) {
				t.Errorf("FriendlyError(%v) = %q, want substring %q", tc.err, got, tc.want)
			}
		})
	}
}
