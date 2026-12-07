# SaveThatVid

Go, HTMX, FFmpeg, and Docker web application for downloading videos and photos from **YouTube, TikTok, Instagram, X (Twitter), and Facebook**. It extracts media metadata via `yt-dlp` and `gallery-dl`, merges HD video and audio streams with `ffmpeg`, and serves clean browser downloads with rate limiting and SSRF protection.

## Run Locally

PowerShell:

```powershell
go run ./cmd/server
```

Bash:

```bash
go run ./cmd/server
```

The server starts at `http://localhost:8080`; health and dependency status are exposed at `GET /healthz`.

## Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| GET | `/healthz` | Check server status and `yt-dlp` / `ffmpeg` / `gallery-dl` availability |
| GET | `/` | Web UI (Phase 5) |
| POST | `/fetch` | Extract available video/audio formats or photo items via HTMX (Phase 3) |
| GET | `/download` | Stream merged video, MP3 audio, photo, or carousel zip (Phase 4) |

## Configuration

All runtime settings are configured via environment variables (see `.env.example`):

| Variable | Default | Description |
| --- | --- | --- |
| `PORT` | `8080` | HTTP listen port |
| `APP_ENV` | `development` | `development` (text logs) or `production` (JSON logs) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `MAX_CONCURRENT_DOWNLOADS` | `4` | Max simultaneous download/FFmpeg jobs |
| `MAX_FILE_SIZE_MB` | `250` | Maximum allowed download size in MB |
| `EXTRACT_TIMEOUT_SEC` | `30` | Timeout for metadata extraction |
| `DOWNLOAD_TIMEOUT_SEC` | `180` | Timeout for media download and merging |
| `RATE_LIMIT_PER_MIN` | `30` | Max requests per minute per client IP |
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
│   ├── validator/       # Platform allowlist and SSRF protection
│   ├── extractor/       # yt-dlp and gallery-dl metadata extraction
│   ├── downloader/      # FFmpeg merge, streaming, and carousel zip pipeline
│   └── handler/         # HTTP and HTMX handlers
└── web/                 # Embedded HTML templates and static assets
```
