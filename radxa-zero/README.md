# Radxa Zero (Amlogic S905Y2) port

NanoKVM-Pro server (`server/`) and web UI (`web/`) ported to run on a **Radxa
Zero (Amlogic S905Y2)** with an MS2109 UVC HDMI capture stick and a gadget-mode
USB HID link. Upstream SIpeed/NanoKVM-Pro (AX630C) code lives on `main`; this
port lives on the `radxa-zero` branch of this fork.

## Verified platform

- **OS / kernel**: Armbian 26.11.10, kernel `6.18.70-current-meson64`.
  `CONFIG_USB_DWC3_DUAL_ROLE=y` is built in (UDC `ff400000.usb`), so the USB
  gadget works **without rebuilding or patching the kernel**.
- **USB HID gadget** (`usb-gadget.sh`): configfs gadget `g0`, with HID keyboard
  (`/dev/hidg0`), relative mouse (`/dev/hidg1`), and absolute touchpad
  (`/dev/hidg2`). USB strings are `GLAB` / `GLAB HID` / serial
  `GLAB-radxa-zero-01`; VID/PID `1d6b:0104`.
- **Video**: the MS2109 capture card shows up as **`/dev/video1`**. The S905Y2
  has no hardware H.264/H.265 encoder (`h264_v4l2m2m` finds no device), so
  H.264 is encoded in software with libx264 and H.265 is unsupported.
  **H.264 Direct (WebCodecs) is the default over HTTPS**; H.264 WebRTC and
  MJPEG remain available.

See [`server/PORTING.md`](../server/PORTING.md) for the full list of server-side
changes relative to SIpeed upstream.

## Forked streaming and keyboard changes

Beyond the base port, this fork carries low-latency streaming fixes tuned for
slow remote links (WiFi/VPN):

- **H.264 Direct is the default over HTTPS** (`server/common/kvm_vision.go`,
  `web/src/lib/video.ts`, `pages/desktop/index.tsx`): software libx264
  (`ultrafast` + `zerolatency`, baseline level 4.0) sustains 1080p at ~27 fps
  on the 4xA53, default **2500 kbps** with a **6000 kbps cap**. The web UI
  prefers `h264-direct` (WebCodecs, needs a secure context), then
  `h264-webrtc` (when `RTCRtpReceiver` reports `video/h264`), then `mjpeg`.
  H.265 requests fall back to MJPEG server-side.
- **HTTPS is required for WebCodecs (verified setup)**: H.264 Direct only
  needs the same **443 TCP** port as the web UI, so it works through
  restrictive VPNs where WebRTC's ICE UDP/ephemeral ports fail. Generate a
  self-signed cert with a SAN for the board's IP and enable TLS in
  `/etc/nanokvm/config.json`:

  ```sh
  openssl req -x509 -newkey rsa:2048 -nodes -days 825 \
    -keyout /etc/nanokvm/server.key -out /etc/nanokvm/server.crt \
    -subj "/CN=nanokvm" -addext "subjectAltName=IP:192.168.2.51"
  ```

  Set `"proto": "https"`; `cert.crt`/`cert.key` default to
  `/etc/nanokvm/server.crt` and `/etc/nanokvm/server.key`. HTTP on `:80`
  307-redirects to `https://<host>`.
- **H.264 WebRTC (UDP-capable alternative)**
  (`server/service/stream/webrtc/h264.go`): works on plain http and
  advertises UDP4/UDP6 plus TCP4/TCP6 ICE candidates, so it still connects
  when a VPN/firewall blocks UDP.
- **MJPEG remains the fallback** when neither H.264 decoder path is available.
- **10 s per-frame write timeout** (`server/service/stream/mjpeg/streamer.go`):
  a slow client is no longer dropped after 1 s bursts; dead connections are
  still abandoned.
- **3-frame capture queue** (`server/common/kvm_vision.go`): dropping old
  frames keeps the displayed video fresh instead of building >1 s of latency.
- **128 KB TCP send buffer** (`server/main.go`): caps the kernel send queue per
  connection, removing ~1 s of buffering latency on slow viewer links.
- **30 s idle grace** (`server/service/stream/video.go`): the capture pipeline
  (ffmpeg + UVC stick) stays open for 30 s after the last viewer leaves, so
  page reloads, network blips and reconnects no longer reopen the card and
  toggle HDMI hotplug on the host (which flickered/removed the host display).
- **Web MJPEG auto-reconnect** (`web/src/pages/desktop/screen/mjpeg.tsx`): a
  plain `<img>` player retries the stream every 1.5 s on error instead of
  staying stuck on the old fallback icon.
- **Browser Backspace guard** (`web/src/pages/desktop/keyboard/index.tsx`):
  Backspace (unless editing a web input) and Alt+Left/Right no longer trigger
  browser history navigation while controlling the remote host.
- **Fullscreen Keyboard Lock** (`web/src/pages/desktop/menu/fullscreen/index.tsx`):
  fullscreen requests the Keyboard Lock API after `requestFullscreen()` resolves
  (and re-applies it on `fullscreenchange`, releasing on exit/unmount), so
  browser shortcuts such as Ctrl+W/T, Esc and F11 are forwarded to the target
  host; exit with a long-press Esc or the menu toggle. OS-level shortcuts
  (Win key, Alt+Tab) cannot be captured by the browser.
- **Left Alt as Cmd (Mac)** (`web/src/jotai/keyboard.ts`,
  `web/src/lib/localstorage.ts`,
  `web/src/pages/desktop/menu/keyboard/cmd-key.tsx`): the Keyboard menu's
  "Left Alt as Cmd (Mac)" toggle maps Left Alt to Cmd (MetaLeft, persisted as
  `nano-kvm-mac-cmd-map`), so **Ctrl+LeftAlt+Q** sends macOS **Ctrl+Cmd+Q**
  (lock screen) and LeftAlt+Tab sends Cmd+Tab. The Win key cannot be captured
  by browsers on Windows hosts (the OS reserves Win+* shortcuts even under
  Keyboard Lock), and Alt+Tab is OS-reserved.
- **Default MJPEG quality 60** (`config.example.json`, `web/src/jotai/screen.ts`,
  screen settings fallback): quality 80 saturated a ~4 Mbps remote link.
- **Persist `jwt.secretKey`**: set it in `/etc/nanokvm/config.json` (the example
  ships `""`). When empty the server generates a new key on each start, so
  every service restart invalidates existing logins.

Connection start/end, subscribe/unsubscribe, mode changes and ffmpeg
start/close are logged (`mjpeg:`, `stream:`, `kvmvision:` prefixes) so stream
problems are diagnosable from `journalctl -u nanokvm`.

## Deployment layout

| Path | Source | Notes |
|---|---|---|
| `/opt/nanokvm/nanokvm` | cross-compiled server (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build .`) | `server/scripts/install.sh` builds/installs it |
| `/opt/nanokvm/web/` | `pnpm build` output of `web/` (`web/dist/`) | static web UI |
| `/etc/nanokvm/config.json` | `server/config.example.json` | already targets `/dev/video1` (MS2109) with `video.inputFormat` `"mjpeg"` |
| `/etc/nanokvm/usb-gadget.sh` | `radxa-zero/usb-gadget.sh` | mode 755 |
| `/etc/systemd/system/nanokvm-gadget.service` | `radxa-zero/nanokvm-gadget.service` | oneshot unit running `/etc/nanokvm/usb-gadget.sh`; creates `/dev/hidg*` before the server starts |
| `/etc/systemd/system/nanokvm.service` | `radxa-zero/nanokvm.service` | runs `/opt/nanokvm/nanokvm` with `KVM_CONFIG=/etc/nanokvm/config.json`; ordered after `nanokvm-gadget.service` |

`radxa-zero/install.sh` is a **reference-only installation skeleton** for a
staged `server/` + `web/` build plus these files; it has not been tested on
hardware as written. The authoritative, verified deployment is the layout
above.

### Systemd units

The verified unit files are committed in this directory:
[`nanokvm-gadget.service`](nanokvm-gadget.service) (oneshot, creates
`/dev/hidg*` before the server starts) and [`nanokvm.service`](nanokvm.service)
(runs the server with `KVM_CONFIG=/etc/nanokvm/config.json`). Install them to
`/etc/systemd/system/` and enable/start both:

```sh
install -m 755 usb-gadget.sh /etc/nanokvm/usb-gadget.sh
install -m 644 nanokvm-gadget.service nanokvm.service /etc/systemd/system/
systemctl daemon-reload
systemctl enable nanokvm-gadget.service nanokvm.service
systemctl restart nanokvm-gadget.service nanokvm.service
```

## Do NOT use the Web UI OTA update on Radxa Zero

The web UI's *Settings → Update* is the AX630C Pro firmware OTA: it downloads
`nanokvm_pro_*.tar.gz` from `cdn.sipeed.com` and installs it with `dpkg -i` on
Pro hardware. On a Radxa Zero this will break the system. Update the port
manually instead (pull `radxa-zero`, rebuild `server/` and `web/`).

## Syncing with SIpeed upstream

`main` mirrors `sipeed/NanoKVM-Pro`; all Zero changes live on `radxa-zero`. To
bring in upstream changes:

```sh
git remote add upstream https://github.com/sipeed/NanoKVM-Pro.git   # once
git fetch upstream
git checkout main && git merge --ff-only upstream/main && git push origin main
git checkout radxa-zero && git rebase main && git push --force-with-lease origin radxa-zero
```

Alternatively, use the GitHub fork page's **Sync fork** to update `main`, then
rebase `radxa-zero` as above.
