#!/bin/bash
# Installation script for Radxa Zero 3W (RK3566) + Armbian vendor 6.1.172.
# Run as root ON the target board after flashing the image
# (Armbian_26.11.3_Radxa-zero3_resolute_vendor_6.1.172_minimal.img.xz) and
# after copying the build stage to the board.
#
# Prepares a staged build of this repo's server/ and web/ together with the
# radxa-zero3 config, the shared gadget script and the systemd units.
# Expected layout of $STAGE:
#   $STAGE/nanokvm            cross-compiled server
#                             (cd server && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o nanokvm .)
#   $STAGE/web/               web UI build output
#                             (cd web && pnpm install && pnpm build; copy web/dist)
#   $STAGE/jellyfin-ffmpeg8_*_arm64.deb   optional; installed when present
# $STAGE defaults to /tmp/nk-stage.
#
# Idempotent: re-running updates the binary/web and keeps an existing
# /etc/nanokvm/config.json and the TLS certs.
set -euo pipefail

STAGE="${STAGE:-/tmp/nk-stage}"
HERE="$(cd "$(dirname "$0")" && pwd)"
REPO="$(cd "$HERE/.." && pwd)"
FFMPEG_BIN="/usr/lib/jellyfin-ffmpeg/ffmpeg"

# Locate a helper file: first in the stage directory (flat copy, e.g.
# /tmp/nk-stage/config.json), then in the repo layout (radxa-zero3/, radxa-zero/).
pick() {
  for p in "$HERE/$1" "$HERE/../radxa-zero3/$1" "$HERE/../radxa-zero/$1" "$HERE/../$1"; do
    [ -f "$p" ] && { echo "$p"; return 0; }
  done
  return 1
}
CONFIG_JSON=$(pick config.json) || { echo "missing config.json" >&2; exit 1; }
GADGET_SCRIPT=$(pick usb-gadget.sh) || { echo "missing usb-gadget.sh" >&2; exit 1; }
GADGET_UNIT=$(pick nanokvm-gadget.service) || { echo "missing nanokvm-gadget.service" >&2; exit 1; }
KVM_UNIT=$(pick nanokvm.service) || { echo "missing nanokvm.service" >&2; exit 1; }

[ "$(id -u)" = 0 ] || { echo "run as root (sudo $0)" >&2; exit 1; }
[ -x "$STAGE/nanokvm" ] || { echo "missing $STAGE/nanokvm (see header)" >&2; exit 1; }
[ -d "$STAGE/web" ] || { echo "missing $STAGE/web/ (see header)" >&2; exit 1; }

# --- kernel hygiene: stay on the vendor 6.1 kernel (mainline has no rkmpp) ---
apt-mark hold $(dpkg -l 'linux-image-*' 'linux-dtb-*' 'linux-headers-*' 2>/dev/null | awk '/^ii/{print $2}') >/dev/null 2>&1 || true
echo "held kernel packages:"; apt-mark showhold || true

# --- USB-C1 OTG peripheral mode overlay (UDC 23000000.usb) -----------------
if ! grep -q 'rk3568-dwc3-peripheral' /boot/armbianEnv.txt 2>/dev/null; then
  if grep -q '^overlays=' /boot/armbianEnv.txt 2>/dev/null; then
    sed -i 's/^overlays=/overlays=rk3568-dwc3-peripheral /' /boot/armbianEnv.txt
  else
    echo 'overlays=rk3568-dwc3-peripheral' >> /boot/armbianEnv.txt
  fi
  echo "added rk3568-dwc3-peripheral to /boot/armbianEnv.txt (takes effect after reboot)"
fi

# --- GPIO97 (pin 11) pull-down: disable bias so the button line is high-Z ----
# The power-button pin must idle high-impedance (open button; the host PMIC's
# pull-up holds the line high).  RK3566 defaults to input + internal pull-down
# and the 6.1 gpio driver cannot change bias, so install a DT overlay that sets
# the gpio3 pin-97 pinctrl default state to bias-disable.
OVERLAY_SRC=$(pick gpio97-pull-none.dts || true)
if [ -n "${OVERLAY_SRC:-}" ] && [ -d /boot/dtb ] && command -v dtc >/dev/null 2>&1; then
  if ! grep -q 'gpio97-pull-none' /boot/armbianEnv.txt 2>/dev/null; then
    install -d -m 755 /boot/overlay-user
    dtc -@ -q -I dts -O dtb -o /tmp/gpio97-pull-none.dtbo "$OVERLAY_SRC"
    install -m 644 /tmp/gpio97-pull-none.dtbo /boot/overlay-user/gpio97-pull-none.dtbo
    install -m 644 "$OVERLAY_SRC" /boot/overlay-user/gpio97-pull-none.dts
    if grep -q '^user_overlays=' /boot/armbianEnv.txt; then
      sed -i 's/^user_overlays=/user_overlays=gpio97-pull-none /' /boot/armbianEnv.txt
    else
      echo 'user_overlays=gpio97-pull-none' >> /boot/armbianEnv.txt
    fi
    echo "installed gpio97-pull-none DT overlay (takes effect after reboot)"
  fi
else
  echo "WARN: gpio97-pull-none overlay not installed (need gpio97-pull-none.dts, /boot/dtb and dtc)" >&2
fi

# --- runtime deps + jellyfin-ffmpeg (h264_rkmpp) ---------------------------
apt-get update
apt-get install -y --no-install-recommends v4l-utils openssl
deb=$(ls "$STAGE"/jellyfin-ffmpeg8_*_arm64.deb 2>/dev/null | head -1 || true)
if [ -n "$deb" ]; then
  apt-get install -y "$deb"
elif [ ! -x "$FFMPEG_BIN" ]; then
  echo "WARN: no jellyfin-ffmpeg deb in $STAGE and $FFMPEG_BIN missing; h264_rkmpp will not work" >&2
fi
if [ -x "$FFMPEG_BIN" ]; then
  # capture the list first: `ffmpeg ... | grep -q` under `set -o pipefail`
  # makes ffmpeg die of SIGPIPE(141) once grep exits, faking a negative.
  encs=$("$FFMPEG_BIN" -hide_banner -encoders 2>/dev/null || true)
  case "$encs" in
    *h264_rkmpp*) echo "jellyfin-ffmpeg: h264_rkmpp encoder present" ;;
    *) echo "WARN: $FFMPEG_BIN has no h264_rkmpp; check the deb" >&2 ;;
  esac
fi
[ -e /dev/mpp_service ] && echo "MPP: /dev/mpp_service present" || echo "WARN: /dev/mpp_service missing (vendor kernel not booted?)"

# --- server + web -----------------------------------------------------------
install -d -m 755 /opt/nanokvm /opt/nanokvm/web /etc/nanokvm
install -m 755 "$STAGE/nanokvm" /opt/nanokvm/nanokvm
rm -rf /opt/nanokvm/web/*
cp -R "$STAGE/web/." /opt/nanokvm/web/

# --- config (keep an existing one; seed from radxa-zero3/config.json) ------
if [ ! -f /etc/nanokvm/config.json ]; then
  install -m 644 "$CONFIG_JSON" /etc/nanokvm/config.json
  # persist a JWT secret so logins survive restarts
  secret=$(openssl rand -base64 48 | tr '+/' '-_' | tr -d '=\n')
  sed -i "s|\"secretKey\": \"\"|\"secretKey\": \"$secret\"|" /etc/nanokvm/config.json
  echo "seeded /etc/nanokvm/config.json (encoder=rkmpp, device by-id, https)"
fi

# --- self-signed TLS cert (WebCodecs needs https) --------------------------
if [ ! -f /etc/nanokvm/server.crt ] || [ ! -f /etc/nanokvm/server.key ]; then
  ip=$(hostname -I | awk '{print $1}')
  hn=$(hostname)
  openssl req -x509 -newkey rsa:2048 -nodes -days 825 \
    -keyout /etc/nanokvm/server.key -out /etc/nanokvm/server.crt \
    -subj "/CN=nanokvm" \
    -addext "subjectAltName=IP:${ip},DNS:${hn},DNS:${hn}.local"
  chmod 600 /etc/nanokvm/server.key
  chmod 644 /etc/nanokvm/server.crt
  echo "generated /etc/nanokvm/server.{crt,key} for IP ${ip}, host ${hn}"
fi

# --- gadget script + systemd units (shared with the Radxa Zero port) -------
install -m 755 "$GADGET_SCRIPT" /etc/nanokvm/usb-gadget.sh
install -m 644 "$GADGET_UNIT" /etc/systemd/system/nanokvm-gadget.service
install -m 644 "$KVM_UNIT" /etc/systemd/system/nanokvm.service
systemctl daemon-reload
systemctl enable nanokvm-gadget.service nanokvm.service

if [ -n "$(ls /sys/class/udc 2>/dev/null || true)" ]; then
  systemctl restart nanokvm-gadget.service nanokvm.service
  echo "services restarted; UDC: $(ls /sys/class/udc)"
else
  echo "no UDC yet (overlay not active): reboot, then 'sudo systemctl restart nanokvm-gadget nanokvm'"
fi

echo "installed /opt/nanokvm/nanokvm, /opt/nanokvm/web, /etc/nanokvm/config.json"
echo "see radxa-zero3/README.md; do NOT use the Web UI OTA update; do NOT apt upgrade the kernel"
