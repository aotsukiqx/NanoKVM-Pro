#!/bin/bash
# USB HID gadget setup for Radxa Zero (Amlogic g12a / Armbian 6.18).
# Verified on Radxa Zero (S905Y2), Armbian 26.11.10, kernel 6.18.70
# (CONFIG_USB_DWC3_DUAL_ROLE=y, UDC ff400000.usb): hidg0=keyboard,
# hidg1=relative mouse, hidg2=absolute touchpad; host sees "GLAB" /
# "GLAB HID" / serial "GLAB-radxa-zero-01".
# configfs gadget "g0": HID keyboard (hidg0), relative mouse (hidg1),
# absolute touchpad/mouse (hidg2). Report formats match kvm-server:
#   keyboard: 8 bytes  [mods, 0, key1..key6]
#   mouse:    4 bytes  [buttons, dx, dy, wheel]
#   touchpad: 6 bytes  [buttons, X(16LE 0..32767), Y(16LE), wheel]
set -euo pipefail

modprobe libcomposite
mountpoint -q /sys/kernel/config || mount -t configfs none /sys/kernel/config

G=/sys/kernel/config/usb_gadget/g0
if [ -d "$G" ]; then
	echo "gadget g0 already exists, nothing to do"
	exit 0
fi

UDC=$(ls /sys/class/udc | head -1)
[ -n "$UDC" ] || { echo "No UDC in /sys/class/udc" >&2; exit 1; }

mkdir -p "$G"
echo 0x1d6b > "$G/idVendor"
echo 0x0104 > "$G/idProduct"
echo 0x0100 > "$G/bcdDevice"
echo 0x0200 > "$G/bcdUSB"
mkdir -p "$G/strings/0x409"
echo "GLAB" > "$G/strings/0x409/manufacturer"
echo "GLAB HID" > "$G/strings/0x409/product"
echo "GLAB-radxa-zero-01" > "$G/strings/0x409/serialnumber"
mkdir -p "$G/configs/c.1/strings/0x409"
echo "HID" > "$G/configs/c.1/strings/0x409/configuration"
echo 250 > "$G/configs/c.1/MaxPower"

# keyboard: modifiers(8b), reserved(8b const), 6 keycodes(8b each)
mkdir -p "$G/functions/hid.keyboard"
echo 1 > "$G/functions/hid.keyboard/protocol"	# keyboard
echo 1 > "$G/functions/hid.keyboard/subclass"	# boot interface
echo 8 > "$G/functions/hid.keyboard/report_length"
printf '\x05\x01\x09\x06\xa1\x01\x05\x07\x19\xe0\x29\xe7\x15\x00\x25\x01\x75\x01\x95\x08\x81\x02\x95\x01\x75\x08\x81\x01\x05\x08\x19\x01\x29\x05\x95\x05\x75\x01\x91\x02\x95\x01\x75\x03\x91\x01\x05\x07\x19\x00\x29\x65\x15\x00\x25\x65\x75\x08\x95\x06\x81\x00\xc0' > "$G/functions/hid.keyboard/report_desc"

# relative mouse: buttons(5b+3b pad), X/Y/Wheel (int8)
mkdir -p "$G/functions/hid.mouse"
echo 2 > "$G/functions/hid.mouse/protocol"	# mouse
echo 1 > "$G/functions/hid.mouse/subclass"
echo 4 > "$G/functions/hid.mouse/report_length"
printf '\x05\x01\x09\x02\xa1\x01\x09\x01\xa1\x00\x05\x09\x19\x01\x29\x05\x15\x00\x25\x01\x95\x05\x75\x01\x81\x02\x95\x01\x75\x03\x81\x01\x05\x01\x09\x30\x09\x31\x09\x38\x15\x81\x25\x7f\x75\x08\x95\x03\x81\x06\xc0\xc0' > "$G/functions/hid.mouse/report_desc"

# absolute touchpad/mouse: buttons(5b+3b pad), X/Y (16-bit 0..32767), wheel(int8)
mkdir -p "$G/functions/hid.touchpad"
echo 0 > "$G/functions/hid.touchpad/protocol"
echo 0 > "$G/functions/hid.touchpad/subclass"
echo 6 > "$G/functions/hid.touchpad/report_length"
printf '\x05\x01\x09\x02\xa1\x01\x09\x01\xa1\x00\x05\x09\x19\x01\x29\x05\x15\x00\x25\x01\x95\x05\x75\x01\x81\x02\x95\x01\x75\x03\x81\x01\x05\x01\x09\x30\x09\x31\x15\x00\x26\xff\x7f\x75\x10\x95\x02\x81\x02\x09\x38\x15\x81\x25\x7f\x75\x08\x95\x01\x81\x06\xc0\xc0' > "$G/functions/hid.touchpad/report_desc"

cd "$G"
ln -s functions/hid.keyboard configs/c.1/hid.keyboard
ln -s functions/hid.mouse configs/c.1/hid.mouse
ln -s functions/hid.touchpad configs/c.1/hid.touchpad

echo "$UDC" > UDC
echo "gadget g0 bound to $UDC"
ls -l /dev/hidg* 2>/dev/null || echo "WARN: no /dev/hidg* nodes"
