# SaveThatVid

Go, HTMX, FFmpeg, and Docker web application for downloading videos and photos from **YouTube, TikTok, Instagram, X (Twitter), and Facebook**. It extracts media metadata via `yt-dlp` and `gallery-dl`, merges HD video and audio streams with `ffmpeg`, packages multi-photo carousels into `.zip` archives, and protects the server with SSRF guards, rate limiting, and concurrency controls.

## Deploy to ClawCloud Run

Every push to `main` automatically builds and publishes a Linux AMD64 Docker image to GitHub Container Registry:

```text
ghcr.io/faithabiodun/savethatvid:latest
```

In [ClawCloud Run](https://run.claw.cloud):

1. Open **App Launchpad** → **Create App**.
2. Set **Image Name** to `ghcr.io/faithabiodun/savethatvid:latest` (Public).
3. Recommended free resources: **0.5 CPU / 1 GB RAM** (fits comfortably within the \$5/mo free credit).
4. Under **Network**, expose container port **8080** and enable **Public Access**.
5. Optional environment variables: `APP_ENV=production`, `MAX_CONCURRENT_DOWNLOADS=4`, `MAX_FILE_SIZE_MB=250`.
6. Click **Deploy Application**.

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
| `PORT` | `8080` | HTTP listen port |
| `APP_ENV` | `development` | `development` (text logs) or `production` (JSON logs) |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `MAX_CONCURRENT_DOWNLOADS` | `4` | Max simultaneous download/FFmpeg jobs |
| `MAX_FILE_SIZE_MB` | `250` | Maximum allowed download size in MB |
| `EXTRACT_TIMEOUT_SEC` | `30` | Timeout for metadata extraction |
| `DOWNLOAD_TIMEOUT_SEC` | `180` | Timeout for media download and merging |
| `RATE_LIMIT_PER_MIN` | `30` | Max requests per minute per client IP |
| `FRAME_ANCESTORS` | *(empty)* | Space-separated allowed iframe origins (empty = `DENY`) |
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
├── .github/workflows/   # GitHub Actions CI (vet, race tests, build, GHCR image push)
├── Dockerfile           # Multi-stage non-root production image
└── docker-compose.yml   # Local/production Compose deployment
```
