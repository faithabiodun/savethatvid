# SaveThatVid

Fast, clean, self-hosted video & photo downloader for **YouTube, TikTok, Instagram, X (Twitter), and Facebook**, built with **Go, HTMX, FFmpeg, yt-dlp, gallery-dl, and Docker**.

## Architecture

```text
savethatvid/
├── cmd/server/          # Application entrypoint & graceful shutdown
├── internal/
│   ├── config/          # Environment configuration loader
│   ├── middleware/      # Security headers, rate limiting, logging (Phase 2)
│   ├── validator/       # URL allowlist & SSRF protection (Phase 2)
│   ├── extractor/       # yt-dlp & gallery-dl metadata extraction (Phase 3)
│   ├── downloader/      # FFmpeg merge, streaming & zip pipeline (Phase 4)
│   └── handler/         # HTTP & HTMX route handlers (Phase 5)
├── web/                 # Embedded HTML templates & static assets (Phase 5)
├── .env.example
└── Dockerfile           # Multi-stage production container (Phase 7)
```

## Quick Start (Local)

```bash
go run ./cmd/server
```

Then check health:
```bash
curl http://localhost:8080/healthz
```
