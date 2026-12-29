#!/bin/bash
# Reference-only installation skeleton for Radxa Zero (Amlogic S905Y2).
#
# NOT tested on hardware as written: read radxa-zero/README.md first and adapt
# paths/artifacts to your build. Run as root ON the Radxa Zero target.
#
# Installs a staged build of this repo's server/ and web/ together with the
# radxa-zero/ config, gadget script and systemd units. Streaming is MJPEG-only
# (the S905Y2 has no hardware H.264/H.265 encoder). Expected layout of $STAGE:
#   $STAGE/nanokvm  cross-compiled server
#                   (cd server && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o nanokvm .)
#   $STAGE/web/     web UI build output
#                   (cd web && pnpm install && pnpm build; copy web/dist)
# $STAGE defaults to /tmp/nk-stage.
set -euo pipefail

STAGE="${STAGE:-/tmp/nk-stage}"
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/.." && pwd)"

# Runtime dependencies. MJPEG-only: no h264_v4l2m2m/Cedrus encoder is needed.
apt-get update
apt-get install -y --no-install-recommends ffmpeg v4l-utils

[ -x "$STAGE/nanokvm" ] || { echo "missing $STAGE/nanokvm (see header)" >&2; exit 1; }
[ -d "$STAGE/web" ] || { echo "missing $STAGE/web/ (see header)" >&2; exit 1; }

install -d -m 755 /opt/nanokvm /opt/nanokvm/web /etc/nanokvm
install -m 755 "$STAGE/nanokvm" /opt/nanokvm/nanokvm
rm -rf /opt/nanokvm/web/*
cp -R "$STAGE/web/." /opt/nanokvm/web/

# server/config.example.json already targets the MS2109 capture card
# (/dev/video1) with inputFormat "mjpeg". Keep an existing config if present.
if [ ! -f /etc/nanokvm/config.json ]; then
  install -m 644 "$REPO/server/config.example.json" /etc/nanokvm/config.json
fi

install -m 755 "$HERE/usb-gadget.sh" /etc/nanokvm/usb-gadget.sh
install -m 644 "$HERE/nanokvm-gadget.service" /etc/systemd/system/nanokvm-gadget.service
install -m 644 "$HERE/nanokvm.service" /etc/systemd/system/nanokvm.service

systemctl daemon-reload
systemctl enable nanokvm-gadget.service nanokvm.service
systemctl restart nanokvm-gadget.service nanokvm.service

echo "installed /opt/nanokvm/nanokvm, /opt/nanokvm/web, /etc/nanokvm/config.json"
echo "see radxa-zero/README.md; do NOT use the Web UI OTA update on Radxa Zero"
