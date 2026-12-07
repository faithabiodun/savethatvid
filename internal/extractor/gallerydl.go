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

var imageExtensions = map[string]bool{
	"jpg":  true,
	"jpeg": true,
	"png":  true,
	"webp": true,
	"gif":  true,
	"avif": true,
}

// ExtractWithGalleryDl invokes gallery-dl --dump-json to extract photo posts and carousels.
func ExtractWithGalleryDl(ctx context.Context, binary, cookiesFile, mediaURL string, platform validator.Platform) (*MediaInfo, error) {
	args := []string{"--dump-json"}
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
		return nil, fmt.Errorf("gallery-dl failed: %s", errMsg)
	}

	return ParseGalleryDlJSON(stdout.Bytes(), mediaURL, platform)
}

// ParseGalleryDlJSON parses gallery-dl --dump-json output into a photo MediaInfo.
// gallery-dl emits a JSON array of tuples:
//   [2, {post_metadata}]
//   [3, "https://image-url", {item_metadata}]
func ParseGalleryDlJSON(data []byte, mediaURL string, platform validator.Platform) (*MediaInfo, error) {
	var rawEntries []json.RawMessage
	if err := json.Unmarshal(data, &rawEntries); err != nil {
		return nil, fmt.Errorf("failed to parse gallery-dl metadata: %w", err)
	}

	info := &MediaInfo{
		URL:      mediaURL,
		Platform: platform,
		Kind:     MediaKindPhoto,
	}

	for _, entry := range rawEntries {
		var tuple []json.RawMessage
		if err := json.Unmarshal(entry, &tuple); err != nil || len(tuple) < 2 {
			continue
		}

		var entryType int
		if err := json.Unmarshal(tuple[0], &entryType); err != nil {
			continue
		}

		switch entryType {
		case 2:
			var meta map[string]any
			if err := json.Unmarshal(tuple[1], &meta); err == nil {
				applyGalleryMeta(info, meta)
			}
		case 3:
			if len(tuple) < 3 {
				continue
			}
			var imgURL string
			if err := json.Unmarshal(tuple[1], &imgURL); err != nil || imgURL == "" {
				continue
			}
			var meta map[string]any
			_ = json.Unmarshal(tuple[2], &meta)
			applyGalleryMeta(info, meta)

			ext := strings.ToLower(stringField(meta, "extension"))
			if ext == "" {
				ext = inferImageExt(imgURL)
			}
			if !imageExtensions[ext] {
				continue
			}

			info.Photos = append(info.Photos, PhotoItem{
				Index:  len(info.Photos) + 1,
				URL:    imgURL,
				Ext:    ext,
				Width:  intField(meta, "width"),
				Height: intField(meta, "height"),
			})
		}
	}

	if len(info.Photos) == 0 {
		return nil, errors.New("no downloadable photos found at this URL")
	}

	if info.Thumbnail == "" {
		info.Thumbnail = info.Photos[0].URL
	}
	if info.Title == "" {
		info.Title = fmt.Sprintf("%s Photo (%d)", strings.ToUpper(string(platform)), len(info.Photos))
	}

	return info, nil
}

func applyGalleryMeta(info *MediaInfo, meta map[string]any) {
	if meta == nil {
		return
	}
	if info.Title == "" {
		for _, k := range []string{"description", "content", "title", "caption"} {
			if v := strings.TrimSpace(stringField(meta, k)); v != "" {
				if len(v) > 90 {
					v = v[:90] + "..."
				}
				info.Title = v
				break
			}
		}
	}
	if info.Uploader == "" {
		for _, k := range []string{"username", "author", "uploader", "fullname"} {
			if v := strings.TrimSpace(stringField(meta, k)); v != "" {
				info.Uploader = v
				break
			}
		}
	}
}

func stringField(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func intField(m map[string]any, key string) int {
	v, ok := m[key]
	if !ok || v == nil {
		return 0
	}
	if f, ok := v.(float64); ok {
		return int(f)
	}
	return 0
}

func inferImageExt(rawURL string) string {
	clean := strings.Split(rawURL, "?")[0]
	idx := strings.LastIndex(clean, ".")
	if idx == -1 || idx == len(clean)-1 {
		return "jpg"
	}
	return strings.ToLower(clean[idx+1:])
}
