# NanoKVM-Pro → Radxa Zero 2W (H618) port notes

Upstream: https://github.com/aotsukiqx/NanoKVM-Pro (GPL-3.0, LICENSE retained)
Pinned commit: `3b45b354118570fbf8257e13237ae1d793c78c39` (2026-11-16, "release: nanokvm@1.2.16")
Only `server/` was copied into this repo's `kvm-server/` and ported in place.
No push / PR to upstream. Original authors' copyright and GPL headers kept.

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
| `common/kvm_vision.go` | Rewritten pure Go. Spawns `ffmpeg -f v4l2 …` pipelines (H.264 via `h264_v4l2m2m`/Cedrus, MJPEG via `mjpeg`), splits stdout into Annex B access units (IDR→IF, else PF) / JPEG SOI..EOI frames, queues them for `ReadMjpeg`/`ReadH264`. `ReadH265`/`ReadAudio` return -1. Settings setters update the cached config; pipelines restart lazily (2 s backoff). `Status()` exposes running/mode/restarts/lastError. | Removes cgo `-lkvm` (closed AX630C/LT6911 lib); feeds the unchanged VideoHub. H.265 not produced — no HEVC encoder assumed on sunxi-7.3 edge. |
| `common/screen.go` | Width/height/FPS/bitrate/GOP/quality from `config.video` instead of `/proc/lt6911_info/*`. | No LT6911 on H618. |
| `config/types.go`, `config/default.go`, `config/config.go` | Single JSON config (`$KVM_CONFIG`, default `/etc/nanokvm/config.json`), replacing viper/YAML `/etc/kvm/server.yaml`. Adds `video`, `hid`, `wifi`, `gpio`, `deviceNumber`. Creates a default file when missing. | Task §5. Existing proto/port/cert/jwt keys keep their names. |
| `config/hardware.go` | No `/proc/lt6911_info`, no hard-coded GPIOs. `GpioConfigured(name)`/`GpioPath(pin)` (sunxi pin = bank*32+pin) only from config; `-1`/disabled → refuse. `GetHwVersion()` = H618, `DeviceNumber()` = config label. | Task §2; Pro pins are LT6911-board pins, not H618 pins. |
| `config.example.json` | Full example (1080p30 MJPEG-in, 8000 kbps, hidg0/1/2, wlan0, GPIO disabled). | Deploy template. |
| `utils/wifi.go` | nmcli-based `GetWifiDetails()` (connected iff `nmcli device status` shows wifi/connected; `WPAState` kept as `"COMPLETED"` iff connected for call-site compatibility), `GetConfiguredNetworks()` via nmcli. No `wpa_cli`, no fixed `wlan0`. | Task §3. wpa_supplicant-file fallback rejected: NetworkManager owns wpa_supplicant on Armbian. |
| `service/network/wifi.go` | `connect()` = `nmcli device wifi connect` (+ `connection delete` first); `DisconnectWifi` = `nmcli device disconnect`; all `wifi.sh` invocations removed. `isWifiConnected()` still gates on `WPAState=="COMPLETED"` (now nmcli-derived) plus IP. | Task §3. |
| `service/network/wifi_scan.go` | `ScanWifi` = `nmcli device wifi rescan` + `device wifi list` (terse SSID/BSSID/SIGNAL/FREQ/SECURITY) → `proto.WiFi`. | Task §3. |
| `service/hid/hid.go` | Paths from `config.hid` (defaults hidg0/1/2); `GetHid()` probes on first use; missing node → warning + nil file, writes are nil-guarded no-ops. | Task §4. |
| `service/vm/gpio.go` | Power/reset/LED via `config.GpioConfigured`; unconfigured → error, never a guessed pin; `GetGpio` reports LED false when unconfigured. | Task §2. |
| `service/vm/screen.go` | `getScreenType()` returns fixed `H618` (no `/proc` read); LCD-only handlers fall through their existing non-Desk branches. `screenTypeFromVersion` kept for its unit test. | No LT6911 LCD on Zero 2W. |
| `service/vm/screenoff_test.go` | Replaced the `readScreenVersion` injection test with a fixed-H618 assertion. | Matches above. |
| `service/stream/opus/decoder.go` + `decoder_nocgo.go` (new) | cgo libopus decoder gated behind `//go:build cgo`; `!cgo` stub returns an error from `Init` (audio input is already a no-op). | Makes `CGO_ENABLED=0` static arm64 build possible. |
| `service/stream/service.go`, `router/stream.go` | `GET /api/stream/status` → producer `Status()` (running/mode/queued frames/restarts/last error). | Encoder failures observable, not silent black screens. |
| `dl_lib/`, `include/`, `test/videoipc/` | Deleted. | cgo library and its only test harness. |
| `scripts/install.sh`, `nanokvm.service` | Cross-compile (`go`, or `golang:1.25` Docker when no local Go) → `/opt/nanokvm/nanokvm`, config → `/etc/nanokvm/config.json` (if absent), unit install + `daemon-reload` + `enable --now`. | Task §6. |

Out of scope / deliberately untouched: `service/vm/{hdmi,edid,virtual_devices}.go`,
`service/application/*`, `service/ui/*` still reference `/kvmcomm`, `/kvmapp`,
`/proc/lt6911_info` — they degrade to errors on H618 but were not part of this
task's §1–§6. Do not enable those features on Zero 2W without a separate port.

## Verification actually run (this host, no hardware)

```
CGO_ENABLED=0 go vet ./...                                     # PASS (no output)
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o /tmp/nanokvm-arm64 .
# file: ELF 64-bit LSB executable, ARM aarch64, statically linked, 23M
CGO_ENABLED=0 go test ./...   # all pass EXCEPT:
#   service/storage TestResolveImagePath — pre-existing macOS artifact:
#   filepath.EvalSymlinks turns /var/... into /private/var/..., so the
#   allowed-root check fails on darwin only; untouched by this port.
```

## UNTESTED (no hardware) — do not claim verified

- ffmpeg `h264_v4l2m2m` encode on Cedrus / sunxi-7.3 edge (encoder name,
  `-rc_mode` values, MJPEG vs NV12 input format per stick).
- UVC stick at 1080p30, Web UI end-to-end (MJPEG/H.264 WebRTC + direct),
  H.265 modes (expected to show stream errors by design).
- All GPIO behaviour (pins intentionally `-1`, `enabled:false`).
- WiFi: nmcli scan/connect on the Zero 2W's WiFi chip; AP-mode (`hostapd`)
  flow unchanged from upstream.
- HID gadget nodes (`/dev/hidg*`) on Armbian; keyboard/mouse/touchpad input.
- TLS/https, STUN/TURN, auth.

## Real-hardware verification steps

1. `v4l2-ctl --list-devices` and `v4l2-ctl -d /dev/video0 --list-formats-ext`
   — confirm device, 1920x1080, MJPEG (or NV12) at 30 fps; set `video` accordingly.
2. `ffmpeg -v error -f v4l2 -input_format mjpeg -video_size 1920x1080 -framerate 30 -i /dev/video0 -c:v h264_v4l2m2m -b:v 8000k -f h264 /dev/null`
   — must exit 0 with no errors (tests Cedrus name/RC).
3. `systemctl status nanokvm; curl -H 'Authorization: …' http://<host>/api/stream/status`
   — `running:true`, `lastError:""`, `restarts` stable; check `journalctl -u nanokvm`.
4. Open the Web UI; confirm H.264 WebRTC and MJPEG play, then disconnect/reconnect.
5. WiFi: `nmcli device wifi list ifname wlan0`; connect via UI; check `/api/network/wifi`.
6. Only after measuring a pin on the board: set `gpio.enabled` + the pin, then
   exercise Power/Reset and confirm LED state via `GetGpio`.
