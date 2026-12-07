package validator

import (
	"errors"
	"net"
	"net/url"
	"strings"
	"unicode"
)

// Platform identifies a supported social media platform.
type Platform string

const (
	PlatformYouTube   Platform = "youtube"
	PlatformTikTok    Platform = "tiktok"
	PlatformX         Platform = "x"
	PlatformInstagram Platform = "instagram"
	PlatformFacebook  Platform = "facebook"
)

const maxURLLength = 2048

var (
	ErrEmptyURL          = errors.New("please paste a video or photo URL")
	ErrURLTooLong        = errors.New("URL is too long")
	ErrInvalidURL        = errors.New("invalid URL format")
	ErrInvalidScheme     = errors.New("only http and https URLs are allowed")
	ErrUnsupportedHost   = errors.New("unsupported platform; supported platforms are YouTube, TikTok, Instagram, X, and Facebook")
	ErrForbiddenAddress  = errors.New("private or local network addresses are not allowed")
)

var platformDomains = map[Platform][]string{
	PlatformYouTube:   {"youtube.com", "youtu.be"},
	PlatformTikTok:    {"tiktok.com"},
	PlatformX:         {"x.com", "twitter.com", "t.co"},
	PlatformInstagram: {"instagram.com", "instagr.am"},
	PlatformFacebook:  {"facebook.com", "fb.watch", "fb.com"},
}

// ValidateURL validates, normalizes, and classifies an incoming media URL.
// It enforces scheme checks, SSRF/IP blocking, CLI-flag injection guards, and platform allowlisting.
func ValidateURL(raw string) (string, Platform, error) {
	cleaned := strings.TrimSpace(raw)
	if cleaned == "" {
		return "", "", ErrEmptyURL
	}
	if len(cleaned) > maxURLLength {
		return "", "", ErrURLTooLong
	}
	if strings.HasPrefix(cleaned, "-") {
		return "", "", ErrInvalidURL
	}
	for _, r := range cleaned {
		if unicode.IsControl(r) {
			return "", "", ErrInvalidURL
		}
	}

	u, err := url.Parse(cleaned)
	if err != nil || u.Host == "" {
		return "", "", ErrInvalidURL
	}

	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", "", ErrInvalidScheme
	}
	if u.User != nil {
		return "", "", ErrInvalidURL
	}

	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if host == "" {
		return "", "", ErrInvalidURL
	}

	// Block direct IP literals (including loopback/private/link-local/IPv6).
	if ip := net.ParseIP(host); ip != nil {
		return "", "", ErrForbiddenAddress
	}
	if host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", "", ErrForbiddenAddress
	}

	platform, ok := matchPlatform(host)
	if !ok {
		return "", "", ErrUnsupportedHost
	}

	// Normalize URL: drop fragment and force lowercase scheme/host.
	u.Scheme = scheme
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""

	return u.String(), platform, nil
}

func matchPlatform(host string) (Platform, bool) {
	for platform, domains := range platformDomains {
		for _, domain := range domains {
			if host == domain || strings.HasSuffix(host, "."+domain) {
				return platform, true
			}
		}
	}
	return "", false
}

// SanitizeFilename produces a safe cross-platform filename without path traversal or illegal characters.
func SanitizeFilename(name string) string {
	const maxLen = 100
	var b strings.Builder
	b.Grow(len(name))

	lastSpace := false
	for _, r := range strings.TrimSpace(name) {
		switch {
		case unicode.IsControl(r):
			continue
		case strings.ContainsRune(`<>:"/\|?*`, r):
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		case unicode.IsSpace(r):
			if !lastSpace {
				b.WriteByte(' ')
				lastSpace = true
			}
		default:
			b.WriteRune(r)
			lastSpace = false
		}
		if b.Len() >= maxLen {
			break
		}
	}

	out := strings.Trim(b.String(), " .-_")
	if out == "" {
		return "savethatvid-media"
	}
	return out
}
