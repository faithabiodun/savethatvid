#!/bin/sh
# SaveThatVid startup & cron watchdog script for Serv00 (FreeBSD)
# Usage:
#   PORT=12345 ~/savethatvid/start.sh
# Or add to DevilWEB Cron (every 5 min + @reboot):
#   PORT=12345 /usr/home/<user>/savethatvid/start.sh

set -eu

APP_DIR="${APP_DIR:-$HOME/savethatvid}"
BIN="$APP_DIR/savethatvid"
LOG_FILE="$APP_DIR/savethatvid.log"
PID_FILE="$APP_DIR/savethatvid.pid"

export PATH="$HOME/.local/bin:/usr/local/bin:/usr/bin:/bin:$PATH"
export PORT="${PORT:-8080}"
export APP_ENV="production"
export LOG_LEVEL="info"
export MAX_CONCURRENT_DOWNLOADS="${MAX_CONCURRENT_DOWNLOADS:-2}"
export MAX_FILE_SIZE_MB="${MAX_FILE_SIZE_MB:-0}"
export EXTRACT_TIMEOUT_SEC="${EXTRACT_TIMEOUT_SEC:-45}"
export DOWNLOAD_TIMEOUT_SEC="${DOWNLOAD_TIMEOUT_SEC:-600}"
export RATE_LIMIT_PER_MIN="${RATE_LIMIT_PER_MIN:-30}"
export TEMP_DIR="${TEMP_DIR:-$HOME/tmp/savethatvid}"

mkdir -p "$TEMP_DIR"

# If already running, exit cleanly (safe for cron watchdog)
if [ -f "$PID_FILE" ]; then
  OLD_PID=$(cat "$PID_FILE" 2>/dev/null || true)
  if [ -n "$OLD_PID" ] && kill -0 "$OLD_PID" 2>/dev/null; then
    exit 0
  fi
fi

chmod +x "$BIN"
nohup "$BIN" >> "$LOG_FILE" 2>&1 &
echo $! > "$PID_FILE"
echo "SaveThatVid started on port $PORT (PID $(cat "$PID_FILE"))"
