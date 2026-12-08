# SaveThatVid

Live deployment: **[https://savethatvid.onrender.com](https://savethatvid.onrender.com)**

Go, HTMX, FFmpeg, and Docker web application for downloading videos and photos from **YouTube, TikTok, Instagram, X (Twitter), and Facebook**. It extracts media metadata via `yt-dlp` (with Node.js JS runtime) and `gallery-dl`, merges HD video and audio streams with `ffmpeg`, packages multi-photo carousels into `.zip` archives, and protects the server with SSRF guards, rate limiting, and concurrency controls.

## Deploy on Render

This repository includes a [render.yaml](render.yaml) Docker Blueprint configured for Render's always-on **Starter** plan (`healthCheckPath: /healthz`, `MAX_FILE_SIZE_MB=0` for unlimited video size, `DOWNLOAD_TIMEOUT_SEC=600`, zero cold starts — change `plan: free` if running on the free tier):

1. Open [dashboard.render.com](https://dashboard.render.com) → **New +** → **Blueprint**.
2. Connect the `faithabiodun/savethatvid` GitHub repository.
3. Render automatically reads `render.yaml`, builds `Dockerfile`, and exposes the service over HTTPS.

### Optional: Cookies for Cloud IP YouTube / Instagram Access

Cloud datacenter IPs are occasionally asked by YouTube or Instagram to sign in. You can optionally upload a Netscape-format `cookies.txt` in Render (**Environment → Secret Files** → filename `cookies.txt`, mounted at `/etc/secrets/cookies.txt`) and set:

- `YTDLP_COOKIES_FILE=/etc/secrets/cookies.txt`
- `GALLERYDL_COOKIES_FILE=/etc/secrets/cookies.txt`

## Deploy on Serv00 (FreeBSD, Always-On Free)

Cross-compile the self-contained FreeBSD binary locally (templates and assets are embedded):

```powershell
$env:GOOS="freebsd"; $env:GOARCH="amd64"; $env:CGO_ENABLED="0"
go build -trimpath -ldflags="-s -w" -o bin/savethatvid ./cmd/server
```

On Serv00 DevilWEB panel:
1. Enable **Additional services → Run your own applications**.
2. Reserve a TCP port under **Port reservation** (e.g. `12345`).
3. Add a **WWW website** of type **Proxy** pointing to `localhost:<port>`.
4. Upload `bin/savethatvid` and [deploy/serv00/start.sh](deploy/serv00/start.sh) to `~/savethatvid/`, install `pip install --user yt-dlp gallery-dl`, and start with `PORT=<port> ~/savethatvid/start.sh` (and register the same command in **Cron jobs** to keep it alive across reboots).

## Run with Docker Compose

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
| `MAX_FILE_SIZE_MB` | `0` | Max download size in MB (`0` = unlimited) |
| `EXTRACT_TIMEOUT_SEC` | `45` | Timeout for metadata extraction |
| `DOWNLOAD_TIMEOUT_SEC` | `600` | Timeout for media download and merging |
| `RATE_LIMIT_PER_MIN` | `30` | Max requests per minute per client IP |
| `YTDLP_COOKIES_FILE` | empty | Optional Netscape cookies file path for `yt-dlp` |
| `GALLERYDL_COOKIES_FILE` | empty | Optional Netscape cookies file path for `gallery-dl` |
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
├── Dockerfile           # Multi-stage non-root production image (Go, FFmpeg, Node.js, yt-dlp, gallery-dl)
├── docker-compose.yml   # Local/production Compose deployment
└── render.yaml          # Render Docker Blueprint
```
