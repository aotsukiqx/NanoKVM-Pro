#!/bin/sh
# Cross-compile the Radxa Zero (S905Y2) NanoKVM server and install it on the
# target. Run as root ON the build host (or in Docker: golang:1.25). Requires
# ffmpeg + nmcli on the target (MJPEG-only; no hardware H.264/H.265 encoder).
set -eu
cd "$(dirname "$0")/.."
BIN=/tmp/nanokvm-arm64
if ! command -v go >/dev/null 2>&1; then
  echo "go not found; building in Docker (golang:1.25)..."
  docker run --rm -v "$PWD:/src" -w /src golang:1.25 \
    sh -c 'GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /src/nanokvm-arm64 .'
  BIN="$PWD/nanokvm-arm64"
fi
[ -f "$BIN" ] || GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o "$BIN" .
install -d -m 755 /opt/nanokvm /etc/nanokvm
install -m 755 "$BIN" /opt/nanokvm/nanokvm
if [ ! -f /etc/nanokvm/config.json ]; then
  install -m 644 config.example.json /etc/nanokvm/config.json
fi
install -m 644 nanokvm.service /etc/systemd/system/nanokvm.service
systemctl daemon-reload
systemctl enable --now nanokvm.service
echo "installed /opt/nanokvm/nanokvm; config /etc/nanokvm/config.json"
