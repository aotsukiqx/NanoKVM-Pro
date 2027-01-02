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
   USB-C1 carries the gadget data. See "Host wiring" below.
6. `pumpH264()` aliasing fix (`server/common/kvm_vision.go`): it used to keep
   `[][]byte` NAL payloads that were sub-slices of the shared 32 KiB read
   buffer `buf`. The next `Read()` overwrote `buf` before `flush()`, so the
   IDR check `n[0]&0x1F == 5` read stale garbage and **rkmpp IDR frames were
   flagged as P frames**. The Direct streamer then sent keyflag=0 forever and
   the browser never initialized WebCodecs (black canvas, bytes flowing).
   Fixed by recording the NAL type (`[]int`) at parse time.
7. **GPIO power button** (`server/service/vm/gpio.go`,
   `config.GpioPin`): the `power`/`reset` actions pulse the configured Linux
   GPIO as a momentary switch to **GND** (open-drain emulation): export the
   pin if needed, idle = high-impedance input, press = drive LOW for the
   requested duration (web "short" = 800 ms, "long" = slider 1–30 s), release
   = back to input. The pin is never driven high, so it is safe when the host
   button line is pulled up below the 3.3 V GPIO bank (e.g. the Q8B PMIC PON
   `PHONE_ON_N` net). The upstream Pro code pulsed active-high (1 then 0) —
   that was the LT6911 board, do not reuse. `radxa-zero3/config.json` enables
   `gpio.power = 97` (header pin 11 = GPIO3_A1, see "Host wiring").

## Host wiring (Radxa Dragon Q8B, verified 2027-01-02)

The board is a **USB device** (gadget) on USB-C1; the host is a USB **host**.
A hub's upstream port is a device-side port (must go to the host) and its
downstream ports are host-side (must go to devices). Wiring the hub the other
way around leaves both ends unmatched: UDC stays `not attached`, the host never
enumerates the hub.

```
Q8B USB-A  <-  externally powered hub (upstream)
                     |- downstream: Zero 3W USB-C1 (OTG)   <- power + HID gadget
                     |- ... (after the rewrite the capture card is on
                             Zero 3W USB-C2 directly)
Zero 3W pin 9  (GND) <-> Q8B GND
Zero 3W pin 11 (GPIO97 / GPIO3_A1) <-> Q8B PWR pin   (button: short to GND)
```

- Use a Q8B **USB-A** port for the hub upstream. The Q8B Type-C ports showed
  `qcom_pmic_glink pmic-glink: Failed to create device link ... connector@0`
  and never enumerated anything in host role during bring-up.
- The hub must be self-powered in a way that feeds **downstream VBUS**; that
  VBUS powers the Zero 3W (USB-C1 power in). If the hub's external power only
  passes through to the upstream host, the board dies with the host.
- Q8B PWR pin (header J20: pin1 = EXT12V_IN **never touch**, pin2 = GND,
  pin3 = PWR_KEY_CON → R146 1K → PMIC PON `PHONE_ON_N`, 1.8 V domain with
  internal pull-up, in parallel with the K1 button to GND):
  [docs](https://docs.radxa.com/dragon/q8b/hardware-use/power) — shorting PWR to
  GND = pressing the power button (off → on; while on the action is the OS
  `Power Button Behavior`, default **suspend**, set it to **Power off** for a
  remote on/off button; long hold (~7 s+) forces a PMIC hard reset).
- GPIO97/GPIO3_A1: 3.3 V bank. It must be **high-Z while idle** (like an open
  button, PMIC pull-up holds the line high) and only driven low during the
  pulse. The RK3566 pin defaults to input **with the internal pull-down
  enabled**, and the kernel 6.1 rockchip GPIO driver cannot change bias from
  sysfs/chardev (`PIN_CONFIG_BIAS_DISABLE` is `-ENOTSUPP`). With the pull-down
  the line is loaded low; after a long press (PMIC hard reset, 2027-01-02:
  web long-press 8 s, PMIC reset ~6.7 s in) the host came back up with the
  line still low, the PMIC saw the key held and hard-reset again every
  ~15.5 s ("infinite reboot"). Fix: DT overlay `gpio97-pull-none.dts` (group
  `gpio97-pull-none` under function node `gpio97-pull` in `&pinctrl`, applied
  via `pinctrl-0` on `&gpio3`; installed to `/boot/overlay-user/` and listed
  in `user_overlays=` in `/boot/armbianEnv.txt`; `install.sh` does this).
  Verify after reboot: `pin 97 (gpio3-1): input bias disabled` in
  `/sys/kernel/debug/pinctrl/pinctrl-rockchip-pinctrl/pinconf-pins` and
  `fe760000.gpio current state: default` in `pinctrl-handles`; reading gpio97
  as input then returns 1 (line held high by the PMIC pull-up). Without the
  overlay `gpio3` still works but the idle level is wrong.
- Note: the overlay's pinctrl group **must** be nested under a function node
  (`/pinctrl/<function>/<group>`): a group placed directly under `/pinctrl`
  makes the gpio3 probe fail (`unable to find group for node ...`) and
  `gpiochip` for GPIO3 (gpio 96–127) disappears.

### Verified with the overlay (2027-01-02, Q8B wired)

- Idle 6 s: Q8B `/dev/input/event0` (pmic_pwrkey) 0 bytes, no press.
- Short press 800 ms (web short / `power` action): Q8B `HandlePowerKey=poweroff`
  → clean shutdown (SSH dropped, ping lost 10:51:58). Another 800 ms press
  powered it back on (new boot 10:52:52, GLAB gadget re-enumerated).
- Long press: PMIC hard reset once (board saw dwc3 resets 10:53:46–47 and
  10:54:00–01; new boot 10:53:57); **no reset loop**, `event0` idle afterwards.
  Still prefer short press (graceful off/on); long press is force-reset only.
- **Long-press threshold: 15 s** (owner tested the same day while Q8B was in
  the macOS/EFI experiment: 8 s and 14 s presses did nothing, 15 s reset it).
  The web "long press" slider is a 1–30 s range, so its default was raised
  from 8 s to **16 s** (`web/src/pages/desktop/menu/power/power-long.tsx`) to
  sit just above the threshold.

## Artifacts already prepared (on the Mac, 2026-12-30)

`/Volumes/LLMs/Download/bots/bot-7/radxa-zero3w-prep/`: (was ~/Downloads/)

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
- **Host wiring + HID (2027-01-02):** with the hub upstream on a Q8B USB-A
  port and Zero 3W USB-C1 on a hub downstream port, UDC =
  `configured`/`high-speed`, Q8B enumerates `1d6b:0104 GLAB HID` (3 HID
  interfaces) and registers Keyboard + Mouse (relative) + Mouse (absolute,
  js0). Injection test from the board (`/dev/hidg0/1/2` → Q8B
  `/dev/input/event5/6/7`): `EV_KEY`, `REL_X`, `ABS_X/ABS_Y` all arrive
  (hidg write latency 0.1–7 ms, all three interfaces polled). Earlier
  "keyboard reaches a host but host doesn't see the gadget" was purely the
  reversed hub wiring.
- Still to verify: cold-boot UEFI screen capture (board must stay powered
  while Q8B boots — keepCapture holds HDMI HPD), and the GPIO97 → Q8B PWR
  power-button pulse (web power menu; Q8B `Power Button Behavior` set to
  Power off / long-press reset).
