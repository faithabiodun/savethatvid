# Stage 1: Build static Go binary with embedded web assets
FROM golang:1.27-bookworm AS builder

WORKDIR /src

COPY go.mod ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/savethatvid ./cmd/server

# Stage 2: Minimal runtime with FFmpeg, yt-dlp, and gallery-dl (HF Spaces UID 1000 compatible)
FROM python:3.12-slim-bookworm

RUN apt-get update && \
    apt-get install -y --no-install-recommends ffmpeg ca-certificates curl && \
    pip install --no-cache-dir -U yt-dlp gallery-dl && \
    rm -rf /var/lib/apt/lists/*

RUN useradd --create-home --uid 1000 --shell /usr/sbin/nologin appuser && \
    mkdir -p /app /tmp/savethatvid && \
    chown -R appuser:appuser /app /tmp/savethatvid

WORKDIR /app
COPY --from=builder --chown=appuser:appuser /out/savethatvid /app/savethatvid

USER appuser

ENV PORT=8080 \
    APP_ENV=production \
    TEMP_DIR=/tmp/savethatvid

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=5s --start-period=5s --retries=3 \
    CMD sh -c 'curl -fsS "http://localhost:${PORT:-8080}/healthz" || exit 1'

ENTRYPOINT ["/app/savethatvid"]
