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
- **Video**: the MS2109 capture card shows up as **`/dev/video1`** and streaming
  is **MJPEG-only**. The S905Y2 has no hardware H.264/H.265 encoder;
  `h264_v4l2m2m` fails and reopens the capture device every couple of seconds,
  which toggles HDMI hotplug on the host and flickers its display. The server
  (`server/service/stream/video.go`) forces MJPEG, and the web UI
  (`web/src/lib/video.ts`) only offers MJPEG.

See [`server/PORTING.md`](../server/PORTING.md) for the full list of server-side
changes relative to SIpeed upstream.

## Deployment layout

| Path | Source | Notes |
|---|---|---|
| `/opt/nanokvm/nanokvm` | cross-compiled server (`GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build .`) | `server/scripts/install.sh` builds/installs it |
| `/opt/nanokvm/web/` | `pnpm build` output of `web/` (`web/dist/`) | static web UI |
| `/etc/nanokvm/config.json` | `server/config.example.json` | set `video.device` to `/dev/video1`, `video.inputFormat` `"mjpeg"` |
| `/etc/nanokvm/usb-gadget.sh` | `radxa-zero/usb-gadget.sh` | mode 755 |
| `nanokvm-gadget.service` | oneshot unit running `/etc/nanokvm/usb-gadget.sh` | creates `/dev/hidg*` before the server starts |
| `nanokvm.service` | runs `/opt/nanokvm/nanokvm` with `KVM_CONFIG=/etc/nanokvm/config.json` | ordered after `nanokvm-gadget.service` |

`radxa-zero/install.sh` is an early bring-up helper kept for reference; the
authoritative, verified deployment is the layout above.

### Example systemd units

`/etc/systemd/system/nanokvm-gadget.service`:

```ini
[Unit]
Description=NanoKVM USB HID gadget (configfs g0)
After=local-fs.target
Before=nanokvm.service

[Service]
Type=oneshot
RemainAfterExit=yes
ExecStart=/etc/nanokvm/usb-gadget.sh
ExecStop=/bin/sh -c 'G=/sys/kernel/config/usb_gadget/g0; [ -d "$G" ] || exit 0; echo "" > "$G/UDC" || true; rm -f "$G"/configs/c.1/hid.*; rmdir "$G"/functions/hid.* 2>/dev/null || true; rmdir "$G"/configs/c.1/strings/0x409 "$G"/configs/c.1 "$G"/strings/0x409 "$G" 2>/dev/null || true'

[Install]
WantedBy=multi-user.target
```

`/etc/systemd/system/nanokvm.service`:

```ini
[Unit]
Description=NanoKVM Server (Radxa Zero port)
After=network.target nanokvm-gadget.service
Wants=network.target nanokvm-gadget.service

[Service]
Type=simple
ExecStart=/opt/nanokvm/nanokvm
Environment=KVM_CONFIG=/etc/nanokvm/config.json
Restart=on-failure
RestartSec=3
User=root
Group=root

[Install]
WantedBy=multi-user.target
```

Enable and start them:

```sh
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
