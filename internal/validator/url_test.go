package validator

import "testing"

func TestValidateURL(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		wantPlat Platform
		wantErr  bool
	}{
		{"youtube watch", "https://www.youtube.com/watch?v=dQw4w9WgXcQ", PlatformYouTube, false},
		{"youtube short", "https://youtu.be/dQw4w9WgXcQ", PlatformYouTube, false},
		{"tiktok", "https://www.tiktok.com/@user/video/1234567890", PlatformTikTok, false},
		{"tiktok short", "https://vm.tiktok.com/ZM8abc/", PlatformTikTok, false},
		{"x post", "https://x.com/user/status/123456789", PlatformX, false},
		{"twitter post", "https://twitter.com/user/status/123456789", PlatformX, false},
		{"instagram reel", "https://www.instagram.com/reel/ABC123/", PlatformInstagram, false},
		{"facebook watch", "https://fb.watch/abc123/", PlatformFacebook, false},
		{"empty", "   ", "", true},
		{"cli flag injection", "--exec=whoami", "", true},
		{"file scheme", "file:///etc/passwd", "", true},
		{"localhost ssrf", "http://localhost:8080/healthz", "", true},
		{"private ip ssrf", "http://127.0.0.1/admin", "", true},
		{"metadata ip ssrf", "http://169.254.169.254/latest/meta-data/", "", true},
		{"userinfo spoofing", "https://youtube.com@evil.com/video", "", true},
		{"unsupported domain", "https://example.com/video.mp4", "", true},
		{"lookalike domain", "https://notyoutube.com/watch?v=123", "", true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			normalized, plat, err := ValidateURL(tc.input)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q, got normalized=%q platform=%q", tc.input, normalized, plat)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error for %q: %v", tc.input, err)
			}
			if plat != tc.wantPlat {
				t.Fatalf("got platform %q, want %q", plat, tc.wantPlat)
			}
		})
	}
}

func TestSanitizeFilename(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"My Cool Video! (1080p)", "My Cool Video! (1080p)"},
		{"../../etc/passwd", "etc passwd"},
		{`bad:file*name?"<>|`, "bad file name"},
		{"   ...   ", "savethatvid-media"},
	}
	for _, tc := range tests {
		if got := SanitizeFilename(tc.in); got != tc.want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
