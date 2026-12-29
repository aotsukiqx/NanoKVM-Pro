# NanoKVM-Pro → Radxa Zero (Amlogic S905Y2) port notes

Upstream: https://github.com/aotsukiqx/NanoKVM-Pro (GPL-3.0, LICENSE retained)
Pinned commit: `3b45b354118570fbf8257e13237ae1d793c78c39` (2026-11-16, "release: nanokvm@1.2.16")
Only `server/` was copied from upstream and ported in place; the web UI stays
upstream apart from two video-mode files (see `radxa-zero/README.md`).
No push / PR to upstream. Original authors' copyright and GPL headers kept.

Verified target: **Radxa Zero** (Amlogic S905Y2 / meson-g12a), **Armbian
26.11.10**, kernel **`6.18.70-current-meson64`** (DWC3 gadget built in; no
kernel rebuild needed). History: this port was originally scoped for the Radxa
Zero 2W (Allwinner H618); it was verified on the original Radxa Zero (S905Y2).
See `radxa-zero/README.md` for deployment.

## What the upstream consumption point expects (read before changing)

- `service/stream/video.go:VideoHub` is the single consumer. It polls a
  `videoSource` at 120 Hz and requires, per mode:
  - MJPEG: `ReadMjpeg(0,0,0)` → one JPEG, result `IMG_MJPEG_TYPE` (0)
  - H.264: `ReadH264(0,0,0)` → one Annex B access unit, result
    `IMG_H264_TYPE_IF` (IDR) or `IMG_H264_TYPE_PF`
  - H.265: same, `IMG_H265_TYPE_IF/PF`
  The frontend/API (MJPEG multipart, H.264/H.265 direct + WebRTC) only sees
  `VideoFrame.Data`; feeding the same interface means **no frontend or API
  change** was needed.
- `common/kvm_vision.go` was the only cgo `-lkvm` consumer; `dl_lib/kvmimpl.cpp`
  is a stub that exits, `include/kvm_vision.h` defines the C API above.
- `config/hardware.go` read `/proc/lt6911_info/version` and hard-coded Pro
  GPIOs 35 (reset), 7 (power), 75 (power LED), 74 (HDD LED). `common/screen.go`
  read `/proc/lt6911_info/{width,height}`.
- `service/network/wifi.go` shelled out to missing `/kvmcomm/scripts/wifi.sh`;
  `utils.GetWifiDetails()` parsed `wpa_cli -i wlan0 status` and callers gated
  on `WPAState == "COMPLETED"`.
- `service/hid/hid.go` opened `/dev/hidg0` (keyboard), `hidg1` (mouse),
  `hidg2` (touchpad) and dereferenced the files unguarded.

## Per-file changes

| File | Change | Why |
|---|---|---|
| `common/kvm_vision.go` | Rewritten pure Go. Spawns `ffmpeg -f v4l2 …` pipelines (MJPEG via `mjpeg`; an H.264 `h264_v4l2m2m` pipeline exists but is unused on this board), splits stdout into JPEG SOI..EOI frames / Annex B access units, queues them for `ReadMjpeg`/`ReadH264`. `ReadH265`/`ReadAudio` return -1. Settings setters update the cached config; pipelines restart lazily (2 s backoff). `Status()` exposes running/mode/restarts/lastError. | Removes cgo `-lkvm` (closed AX630C/LT6911 lib); feeds the unchanged VideoHub. The S905Y2 has no hardware H.264/H.265 encoder, so streaming is MJPEG-only: `Screen`/`KvmVision` default to MJPEG and `VideoHub.SetMode` coerces every non-MJPEG request to MJPEG (`h264_v4l2m2m` fails and reopens the MS2109 capture card, toggling HDMI hotplug on the host). |
| `common/screen.go` | Width/height/FPS/bitrate/GOP/quality from `config.video` instead of `/proc/lt6911_info/*`; default stream type MJPEG. | No LT6911 on S905Y2; MJPEG-only. |
| `config/types.go`, `config/default.go`, `config/config.go` | Single JSON config (`$KVM_CONFIG`, default `/etc/nanokvm/config.json`), replacing viper/YAML `/etc/kvm/server.yaml`. Adds `video`, `hid`, `wifi`, `gpio`, `deviceNumber`. Creates a default file when missing. | Task §5. Existing proto/port/cert/jwt keys keep their names. |
| `config/hardware.go` | No `/proc/lt6911_info`, no hard-coded GPIOs. `GpioConfigured(name)`/`GpioPath(pin)` (pin = bank*32+pin) only from config; `-1`/disabled → refuse. `GetHwVersion()` returns the legacy `HWVersionH618` identifier (`"H618"`); `DeviceNumber()` = config label. | Task §2; Pro pins are LT6911-board pins, not Radxa Zero pins. Legacy identifiers kept to avoid behavior changes. |
| `config.example.json` | Full example (1080p30 MJPEG-in, 8000 kbps, MS2109 `/dev/video1`, `deviceNumber` `radxa-zero-01`, hidg0/1/2, wlan0, GPIO disabled). | Deploy template. |
| `utils/wifi.go` | nmcli-based `GetWifiDetails()` (connected iff `nmcli device status` shows wifi/connected; `WPAState` kept as `"COMPLETED"` iff connected for call-site compatibility), `GetConfiguredNetworks()` via nmcli. No `wpa_cli`, no fixed `wlan0`. | Task §3. wpa_supplicant-file fallback rejected: NetworkManager owns wpa_supplicant on Armbian. |
| `service/network/wifi.go` | `connect()` = `nmcli device wifi connect` (+ `connection delete` first); `DisconnectWifi` = `nmcli device disconnect`; all `wifi.sh` invocations removed. `isWifiConnected()` still gates on `WPAState=="COMPLETED"` (now nmcli-derived) plus IP. | Task §3. |
| `service/network/wifi_scan.go` | `ScanWifi` = `nmcli device wifi rescan` + `device wifi list` (terse SSID/BSSID/SIGNAL/FREQ/SECURITY) → `proto.WiFi`. | Task §3. |
| `service/hid/hid.go` | Paths from `config.hid` (defaults hidg0/1/2); `GetHid()` probes on first use; missing node → warning + nil file, writes are nil-guarded no-ops. | Task §4. |
| `service/vm/gpio.go` | Power/reset/LED via `config.GpioConfigured`; unconfigured → error, never a guessed pin; `GetGpio` reports LED false when unconfigured. | Task §2. |
| `service/vm/screen.go` | `getScreenType()` returns the fixed legacy `screenTypeH618` identifier (`"H618"`) (no `/proc` read); LCD-only handlers fall through their existing non-Desk branches. `screenTypeFromVersion` kept for its unit test. | No LT6911 LCD on Radxa Zero. |
| `service/vm/screenoff_test.go` | Removed the `readScreenVersion`/LCD screen-off tests; added a fixed screen-type assertion. | Matches above. |
| `service/stream/video.go` | `VideoHub.SetMode` coerces any non-MJPEG mode to MJPEG. | S905Y2 has no hardware H.264/H.265 encoder; avoids capture-card reopen / HDMI hotplug flicker. |
| `service/stream/opus/decoder.go` + `decoder_nocgo.go` (new) | cgo libopus decoder gated behind `//go:build cgo`; `!cgo` stub returns an error from `Init` (audio input is already a no-op). | Makes `CGO_ENABLED=0` static arm64 build possible. |
| `service/stream/service.go`, `router/stream.go` | `GET /api/stream/status` → producer `Status()` (running/mode/queued frames/restarts/last error). | Encoder failures observable, not silent black screens. |
| `dl_lib/`, `include/`, `test/videoipc/` | Deleted. | cgo library and its only test harness. |
| `scripts/install.sh`, `nanokvm.service` | Cross-compile (`go`, or `golang:1.25` Docker when no local Go) → `/opt/nanokvm/nanokvm`, config → `/etc/nanokvm/config.json` (if absent), unit install + `daemon-reload` + `enable --now`. | Task §6. |
| `web/src/lib/video.ts`, `web/src/pages/desktop/menu/settings/screen/video-mode.tsx` | Only MJPEG is advertised/selectable; H.264/H.265 options are disabled. | MJPEG-only board. |

Out of scope / deliberately untouched: `service/vm/{hdmi,edid,virtual_devices}.go`,
`service/application/*`, `service/ui/*` still reference `/kvmcomm`, `/kvmapp`,
`/proc/lt6911_info` — they degrade to errors on S905Y2 but were not part of this
task's §1–§6. Do not enable those features on Radxa Zero without a separate port.

## Verification

Build/vet/test on the authoring host (macOS, no board):

```
CGO_ENABLED=0 go vet ./...                                     # PASS (no output)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/nanokvm-arm64 .
# file: ELF 64-bit LSB executable, ARM aarch64, statically linked, ~23M
CGO_ENABLED=0 go test ./...   # all pass EXCEPT pre-existing macOS-only:
#   service/storage TestResolveImagePath — filepath.EvalSymlinks turns
#     /var/... into /private/var/..., so the allowed-root check fails on darwin.
#   service/ai TestCaptureSnapshotFromSocket* — unix socket path exceeds
#     macOS sun_path limit (104 bytes) with long test temp dir names.
#   Both reproduce on unmodified upstream main and are unrelated to this port.
```

Verified on hardware (Radxa Zero, Amlogic S905Y2, Armbian 26.11.10, kernel
`6.18.70-current-meson64`):

- USB HID gadget configfs `g0` provides `/dev/hidg0` keyboard, `/dev/hidg1`
  relative mouse, `/dev/hidg2` absolute touchpad (strings `GLAB` / `GLAB HID` /
  `GLAB-radxa-zero-01`, VID/PID `1d6b:0104`).
- MS2109 UVC capture card is `/dev/video1`; streaming is MJPEG-only
  (`h264_v4l2m2m` fails/reopens the capture card, so it is forced off).
- Web UI build (`pnpm install && pnpm build`, tsc + vite) succeeds.

## Not verified / out of scope

- All GPIO behaviour (pins intentionally `-1`, `enabled:false`).
- WiFi: nmcli scan/connect on the Radxa Zero's WiFi chip; AP-mode (`hostapd`)
  flow unchanged from upstream.
- TLS/https, STUN/TURN, auth.
- H.265 and H.264 stream modes (unsupported by design on this board).

## Verification checklist

1. `v4l2-ctl --list-devices` and `v4l2-ctl -d /dev/video1 --list-formats-ext`
   — MS2109 is `/dev/video1`; confirm 1920x1080 MJPEG at 30 fps.
2. Do not test `-c:v h264_v4l2m2m`: the S905Y2 has no hardware H.264/H.265
   encoder, and the failing pipeline reopens the capture card, toggling HDMI
   hotplug on the host. Streaming is MJPEG-only.
3. `systemctl status nanokvm-gadget nanokvm; curl -H 'Authorization: …' http://<host>/api/stream/status`
   — `running:true`, `lastError:""`, `restarts` stable; check `journalctl -u nanokvm`.
4. Open the Web UI; confirm MJPEG plays (only MJPEG is selectable), then
   disconnect/reconnect.
5. WiFi: `nmcli device wifi list ifname wlan0`; connect via UI; check `/api/network/wifi`.
6. Only after measuring a pin on the board: set `gpio.enabled` + the pin, then
   exercise Power/Reset and confirm LED state via `GetGpio`.
