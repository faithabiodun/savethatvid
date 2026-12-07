# SaveThatVid

Go, HTMX, FFmpeg, and Docker web application for downloading videos and photos from **YouTube, TikTok, Instagram, X (Twitter), and Facebook**. It extracts media metadata via `yt-dlp` and `gallery-dl`, merges HD video and audio streams with `ffmpeg`, packages multi-photo carousels into `.zip` archives, and protects the server with SSRF guards, rate limiting, and concurrency controls.

## Deploy on Render (Free Tier)

This repository includes a [render.yaml](render.yaml) Docker Blueprint pre-tuned for Render's 512 MB free tier (`MAX_CONCURRENT_DOWNLOADS=2`, `MAX_FILE_SIZE_MB=100`, `healthCheckPath: /healthz`):

1. Open [dashboard.render.com](https://dashboard.render.com) → **New +** → **Blueprint** (or **Web Service**).
2. Connect the `faithabiodun/savethatvid` GitHub repository.
3. Render automatically reads `render.yaml`, builds `Dockerfile`, and exposes the service over HTTPS.

## Run with Docker Compose

Docker Compose builds the same multi-stage, non-root image bundling the compiled Go binary, `ffmpeg`, `yt-dlp`, and `gallery-dl`, with an in-memory `tmpfs` workspace for temporary downloads.

PowerShell:

```powershell
docker compose up --build
```

Bash:

```bash
docker compose up --build
```

The web UI is available at `http://localhost:8080`; health and dependency checks are exposed at `GET /healthz`.

## Run Locally (without Docker)

Requires **Go**, **FFmpeg**, **yt-dlp**, and **gallery-dl** on `PATH`:

```powershell
go run ./cmd/server
```

Run tests:

```powershell
go test -v -cover ./...
```

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/` | HTMX web interface (embedded via `//go:embed`) |
| POST | `/fetch` | Inspect pasted URL and return video quality tiers or photo gallery cards |
| GET | `/download` | Stream merged `.mp4`, `.mp3` audio, single photo, or carousel `.zip` |
| GET | `/healthz` | Server status and `yt-dlp` / `ffmpeg` / `gallery-dl` availability |

## Configuration

All runtime settings are configured via environment variables (see `.env.example`):

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port (injected automatically by Render) |
| `APP_ENV` | `development` | `development` (text logs) or `production` (JSON logs) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `MAX_CONCURRENT_DOWNLOADS` | `4` | Max simultaneous download/FFmpeg jobs (`2` on Render free tier) |
| `MAX_FILE_SIZE_MB` | `250` | Maximum allowed download size in MB (`100` on Render free tier) |
| `EXTRACT_TIMEOUT_SEC` | `30` | Timeout for metadata extraction |
| `DOWNLOAD_TIMEOUT_SEC` | `180` | Timeout for media download and merging |
| `RATE_LIMIT_PER_MIN` | `30` | Max requests per minute per client IP |
| `FRAME_ANCESTORS` | empty (`DENY`) | Optional space-separated allowed iframe origins |
| `TEMP_DIR` | OS temp dir | Temporary directory for per-request workspaces |
| `YTDLP_PATH` | `yt-dlp` | Path to `yt-dlp` binary |
| `FFMPEG_PATH` | `ffmpeg` | Path to `ffmpeg` binary |
| `GALLERYDL_PATH` | `gallery-dl` | Path to `gallery-dl` binary |

## Architecture

```text
savethatvid/
├── cmd/server/          # Application entrypoint, logging, and graceful shutdown
├── internal/
│   ├── config/          # Environment configuration loader
│   ├── middleware/      # Security headers, rate limiting, concurrency guard
│   ├── validator/       # Platform allowlist, SSRF protection, filename sanitizer
│   ├── extractor/       # Cached yt-dlp and gallery-dl metadata extraction
│   ├── downloader/      # FFmpeg merge, streaming, carousel zip, orphan sweeper
│   └── handler/         # HTTP and HTMX handlers
├── web/                 # Embedded HTML templates and static CSS/JS assets
├── .github/workflows/   # GitHub Actions CI (vet, race tests, build, docker)
├── Dockerfile           # Multi-stage non-root production image
├── docker-compose.yml   # Local/production Compose deployment
└── render.yaml          # Render Docker Blueprint
```
