#!/bin/bash
# First-boot / chroot overlay installer. UNTESTED on hardware. Run as root on the target.
set -euo pipefail
apt-get update && apt-get install -y --no-install-recommends ffmpeg v4l-utils || echo "WARN: apt install failed"
if ffmpeg -hide_banner -encoders 2>/dev/null | grep -iq 'h264_v4l2m2m'; then
  echo "OK: h264_v4l2m2m encoder present"; ffmpeg -hide_banner -encoders | grep -i v4l2 || true
else
  echo "FAIL/UNTESTED: h264_v4l2m2m not found in ffmpeg -encoders -- rebuild ffmpeg with --enable-vaapi/--enable-v4l2-m2m or check Cedrus driver (see cedrus-dkms.sh)"; exit 1
fi
bash "$(dirname "$0")/usb-gadget.sh" || echo "WARN: usb-gadget setup failed (check UDC)"
# WiFi: NetworkManager/wpa_supplicant first-run config is interactive; see go-server-notes.md / docs.
