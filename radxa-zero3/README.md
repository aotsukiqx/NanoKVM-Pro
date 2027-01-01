# Radxa Zero 3W (RK3566) port — hardware H.264 via Rockchip MPP

Status: **prepared before the board arrived** (2026-12-30). Items marked ⏳ are
to be verified on hardware; everything else is from the research report
`reports/2026-12-30-radxa-zero-3w-硬件编码-2493/` and upstream docs.

This branch (`radxa-zero3`) is forked from `radxa-zero`. The server/web
changes are board-generic; `video.encoder` defaults to `libx264`, so the
existing Radxa Zero (S905Y2) deployment is unaffected.

## What is different from the Radxa Zero (S905Y2)

| | Radxa Zero (S905Y2) | Radxa Zero 3W (RK3566) |
|---|---|---|
| H.264 encoder | software libx264 (1080p ~27 fps, ~3 of 4 cores) | **hardware RKVENC via MPP** `h264_rkmpp` (1080p60 spec, ~50 fps measured by others; CPU idle) |
| Kernel | Armbian mainline 6.18 current | **Armbian vendor 6.1.172** (mainline has no encoder node) — must be held |
| Encoder path | V4L2/`libx264` | `/dev/mpp_service` (Rockchip MPP, not V4L2) |
| ffmpeg | system `ffmpeg` (libx264) | `/usr/lib/jellyfin-ffmpeg/ffmpeg` (jellyfin-ffmpeg8 8.1.3-1 **resolute** arm64; `--enable-rkmpp --enable-rkrga`) |
| USB | USB-C OTG (UDC `ff400000.usb`), USB-A host | **USB-C1** = USB 2.0 OTG **+ power**; **USB-C2** = USB 3.0 host (capture card). Base DTB `usb@fcc00000` is `dr_mode=otg` → UDC `fcc00000.usb` exists already on 26.11.13; overlay `rk3568-dwc3-peripheral` forces `peripheral` (recommended) |
| WiFi | brcmfmac | WiFi 6 AIC8800 (`aic8800_fdrv`, in Armbian image via PR #8049) |
| Capture card node | `/dev/video1` was unstable | use `/dev/v4l/by-id/usb-MACROSILICON_USB_Video-video-index0` |

## Server/web changes on this branch

1. `video.encoder` config field (`libx264` default | `rkmpp`):
   `server/config/types.go`, `server/config/default.go`,
   `server/common/kvm_vision.go` `argsLocked()`.
   `rkmpp` runs:
   ```
   ffmpeg -f v4l2 -input_format mjpeg -video_size WxH -framerate N -i <device> \
     -c:v h264_rkmpp -rc_mode CBR|VBR -b:v <kbps>k -g <gop> -profile:v main \
     -pix_fmt nv12 -bsf:v dump_extra=freq=keyframe -f h264 -
   ```
   `-rc_mode` follows `video.rateControl` (CBR when `cbr`).
   `dump_extra=freq=keyframe` repeats SPS/PPS on every IDR so a viewer that
   joins mid-stream (or reconnects inside the 30 s idle grace) gets
   self-contained keyframes for `pumpH264`/WebCodecs. ⏳ verify on hardware
   whether rkmpp already repeats SPS/PPS (duplicate parameter sets in one AU
   are normally harmless, but check the AU contents).
2. WebCodecs codec string is now derived from the first SPS of the keyframe
   (`web/src/pages/desktop/screen/direct.worker.ts`): previously hardcoded
   `avc1.42C028` (x264 baseline); rkmpp emits **main** profile (e.g.
   `avc1.4D40xx`), so `avc1.PPCCLL` is built from SPS bytes.
3. `radxa-zero3/config.json`: Zero 3W config (rkmpp, jellyfin-ffmpeg path,
   by-id MS2109, 1080p30, 1500 kbps, cbr, https).
4. `radxa-zero3/install.sh`: seeds config/cert, installs jellyfin-ffmpeg deb,
   adds the OTG overlay, holds the kernel, installs server/web/gadget/units.
5. `video.keepCapture` (enabled in `radxa-zero3/config.json`): the MS2109
   only asserts HDMI hotplug (HPD) to the controlled host **while a UVC stream
   is open**; with nobody watching, the server used to close ffmpeg and the
   host saw "no display", so BIOS/boot output never went out over HDMI (the
   picture only appeared once the OS display driver initialised). With
   `keepCapture` the server holds a passthrough `-c:v copy -f null -` ffmpeg
   on the capture device (`common/kvm_vision.go` `keepAlive*`) at boot and
   after the 30 s idle grace, so HPD stays asserted continuously; on the first
   viewer the keepalive is killed (waits for the process to exit so V4L2 is
   released) and the real pipeline starts (~10% of one core for the keepalive,
   measured 0.16s user + 0.42s sys per 5 s).
   NOTE: this only helps if the board itself is powered while the host boots.
   The board is bus-powered from USB-C1, so a cold host power-on (no USB
   standby 5 V) reboots the board (~20 s to start nanokvm), by which time POST
   is over — for full BIOS/boot capture the board needs standby power or an
   independent 5 V supply (Y-cable / powered hub / GPIO 5V pins) while
   USB-C1 carries the gadget data.
6. `pumpH264()` aliasing fix (`server/common/kvm_vision.go`): it used to keep
   `[][]byte` NAL payloads that were sub-slices of the shared 32 KiB read
   buffer `buf`. The next `Read()` overwrote `buf` before `flush()`, so the
   IDR check `n[0]&0x1F == 5` read stale garbage and **rkmpp IDR frames were
   flagged as P frames**. The Direct streamer then sent keyflag=0 forever and
   the browser never initialized WebCodecs (black canvas, bytes flowing).
   Fixed by recording the NAL type (`[]int`) at parse time.

## Artifacts already prepared (on the Mac, 2026-12-30)

`~/Downloads/radxa-zero3w-prep/`:

- `Armbian_26.11.3_Radxa-zero3_resolute_vendor_6.1.172_minimal.img.xz`
  (410 MiB, sha256 `40667aa986c04707b5961a6166978bf1daab71040410c948cbad5888e47e85ca`,
  matches the official `.sha`; from TUNA mirror of `dl.armbian.com/radxa-zero3/archive/`)
- `jellyfin-ffmpeg8_8.1.3-1-resolute_arm64.deb`
  (31 MiB; from `repo.jellyfin.org/files/ffmpeg/ubuntu/8.x/8.1.3-1/arm64/`)
- `stage/`: `nanokvm` (arm64, `GOOS=linux GOARCH=arm64 CGO_ENABLED=0`),
  `web/` (pnpm build), the deb, `config.json`, `usb-gadget.sh`, units,
  `install.sh` — everything to `scp` to the board in one go.

Rebuild:

```sh
cd server && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o ../stage/nanokvm .
cd web && pnpm install && pnpm build && cp -R dist/. ../../stage/web/
```

## Day-0 (when the board arrives)

### 1. Flash the SD card (from the Mac)

```sh
cd ~/Downloads/radxa-zero3w-prep
diskutil list                                   # find the SD card, e.g. /dev/disk6
xz -dc Armbian_*.img.xz | sudo dd of=/dev/rdiskN bs=4m status=progress
```

(needs a microSD ≥ 8 GB; 16 GB recommended — 1G/2G no-eMMC model boots from SD.)
First boot: login `root` / `1234` (forces a password change).

### 2. WiFi

```sh
nmcli device wifi connect "<ssid>" password "<pw>"
ip a show wlan0 && iw dev wlan0 link            # AIC8800 driver loaded? rate?
```
Check whether the AP offers 5 GHz (the Radxa Zero setup was stuck on 2.4 GHz,
5.5 Mbit/s — that was the other latency source). `iw phy0 info | grep -A8 "Band"`.

### 3. Hold the vendor kernel (铁律: vendor 6.1 only)

```sh
sudo apt-mark hold $(dpkg -l 'linux-image-*' 'linux-dtb-*' | awk '/^ii/{print $2}')
apt-mark showhold
```
Do **not** `apt upgrade` the kernel to current/mainline — it has no
`/dev/mpp_service`, hardware encode dies. (install.sh does this too.)

### 4. USB-C1 OTG overlay

```sh
ls /boot/dtb/rockchip/overlay | grep dwc3       # expect rk3568-dwc3-peripheral.dtbo
# /boot/armbianEnv.txt: add (or prepend to)  overlays=rk3568-dwc3-peripheral
sudo reboot
ls /sys/class/udc                              # expect fcc00000.usb
```
The gadget script picks the first UDC, so `/etc/nanokvm/usb-gadget.sh` is
unchanged. USB-C1 is also the power input — ⏳ test power + gadget on the same
port (use a solid 5V/2A+ supply).

### 5. Install + deploy

```sh
scp -r ~/Downloads/radxa-zero3w-prep/stage colin@<ip>:/tmp/nk-stage
ssh colin@<ip>
cd /tmp/nk-stage && sudo ./install.sh           # uses /tmp/nk-stage
```

`install.sh` installs the jellyfin-ffmpeg deb (`apt-get install ./deb` pulls
resolute libs), seeds `/etc/nanokvm/config.json`, generates the self-signed
cert with the board IP, adds the overlay, holds the kernel, and installs
`/opt/nanokvm`, the gadget script and the two systemd units. Reboot once more
if it says "no UDC yet".

### 6. Verify (must-pass checklist)

- [ ] `/sys/class/udc` = `fcc00000.usb`; `cat /sys/class/udc/*/state` =
      `configured` after plugging into the host; host lists `GLAB` / `GLAB HID`
      and keyboard + relative mouse work (macOS: finish Keyboard Setup
      Assistant; mouse mode = relative).
- [ ] `/usr/lib/jellyfin-ffmpeg/ffmpeg -hide_banner -encoders | grep rkmpp`
      shows `h264_rkmpp`; `ls -l /dev/mpp_service` (0600 root:root — nanokvm
      runs as root, fine).
- [ ] Open web UI over https; journal shows
      `kvmvision: ffmpeg started (mode=h264_direct, restarts=1)` and ffmpeg is
      **not** restart-looping; `pgrep -a ffmpeg` shows `-c:v h264_rkmpp`.
- [ ] CPU during a 1080p30 stream: expect **~2 cores** of the 4xA55 (see
      "Verified on hardware" below — the MJPEG 4:2:2 software decode +
      4:2:2->nv12 swscale dominate, the hardware encoder itself is ~6%).
- [ ] WebCodecs decodes from the first keyframe and after page reload inside
      the 30 s grace (SPS/PPS repeated per IDR via `dump_extra`); check the
      browser console for decoder errors and that the codec string derived is
      `avc1.4D40xx` (main).
- [ ] `pumpH264` AU splitting works: each keyframe AU = SPS+PPS(+SEI)+IDR
      slices, P AUs split on `first_mb_in_slice == 0`; no stalled frames.
- [ ] Latency/bitrate: `ss -tin '( sport = :443 )'` — no big send backlog;
      tune `bitrateKbps` / fps in the UI (base config: 1080p30, 1500 kbps CBR).
- [ ] Capture card on **USB-C2** (USB 3.0) via
      `/dev/v4l/by-id/usb-MACROSILICON_USB_Video-video-index0`; survives reboot.
- [ ] WiFi link: `iw dev wlan0 link` bitrate/band; long-run stability of the
      AIC8800 driver.
- [ ] Optional: rkvenc devfreq governor pinned to `performance`
      (`ls /sys/class/devfreq/`; ffmpeg-rockchip issue #249: rkvenc stays at
      297 MHz under FFmpeg load).
- [ ] Reboot twice: gadget, capture by-id, overlay and config all persist.

### Fallbacks / risks

- If `h264_rkmpp` fails to start or segfaults with this jellyfin-ffmpeg
  (Armbian vendor 6.1.172 compatibility is unverified on hardware): set
  `"encoder": "libx264"` (and keep system ffmpeg or the jellyfin ffmpeg, which
  still has libx264) to fall back to software encode.
- If `dump_extra` shows duplicated SPS/PPS in the same AU and the decoder
  complains, drop `-bsf:v dump_extra=freq=keyframe` from `argsLocked()` if the
  encoder already repeats parameter sets on IDR.
- MPP permissions: if the service is ever moved off root, add a udev rule for
  `/dev/mpp_service` (MODE="0666").
- The Web UI "update" tab is Sipeed OTA — do not use it on this port.

### 7. Verified on hardware (2027-01-01, Armbian 26.11.13, kernel 6.1.172-vendor)

- Install + reboot persistence: `rk3568-dwc3-peripheral` overlay → UDC
  `fcc00000.usb` (base DTB is already `dr_mode=otg`, so the UDC exists even
  before the overlay; the overlay just forces peripheral);
  `nanokvm`/`nanokvm-gadget` active; capture card by-id stable; hidg0/1/2;
  HTTPS cert + JWT secret persisted; kernel `image`/`dtb`/`headers` all held.
- Encoder: `-c:v h264_rkmpp` works; ~5% CPU in `enc0:0:h264_rkmpp` + ~1% in
  `mpp_h264e`, no restart loop. Bitstream: SPS `profile_idc=0x4D`,
  `level_idc=0x28` → WebCodecs string `avc1.4D4028`; each IDR AU carries
  exactly 1 SPS + 1 PPS (`dump_extra=freq=keyframe`, no duplicates); 60
  frames → 60 AUs, P AUs split on `first_mb_in_slice == 0` (`pumpH264` OK).
- **CPU truth:** the MS2109 emits **4:2:2 MJPEG** (`SOF0` sampling
  0x21/0x11; the card only offers MJPG and YUYV — YUYV is 5 fps at 1080p, so
  MJPG is the only path). `mjpeg_rkmpp` fails on that 4:2:2 stream
  (`errinfo` frame → 0 bytes; it does work on 4:2:0 MJPEG) and `scale_rkrga`
  only accepts hardware frames (software frames fail with `-38`), so the
  decode + 4:2:2→nv12 conversion run on the CPU. Per-thread at 1080p30:
  MJPEG software decode ~1 core (single thread, ~55 fps ceiling),
  swscale ~1–2 cores, rkmpp encode ~0.06 core. Measured 1080p30 end-to-end:
  ~3.2 cores without flags, **~2.0–2.5 cores with `-sws_flags neighbor`**
  (now hardcoded in `argsLocked()` for the rkmpp branch; saves ~25%).
- **60 fps is not reachable end-to-end:** RK3566 VEPU spec is 1080p60 and the
  encoder alone sustains ~55 fps from raw nv12, but (a) the single-threaded
  4:2:2 MJPEG decode ceiling is ~55 fps before any conversion, and (b) the
  card's 1080p60 mode delivers ~60 frames/s of which **every other packet is
  invalid** to the decoder (180 `Error submitting packet` in 6 s, net
  ~30 fps output). So 1080p30 is the stable maximum; config stays
  1920x1080/fps 30/GOP 30.
- HID on a real host (USB-C1 OTG+power → GLAB / GLAB HID enumeration +
  keyboard/mouse injection) and the WebCodecs picture in a browser still
  need the owner's hands-on check (UDC was `not attached` during bring-up).
