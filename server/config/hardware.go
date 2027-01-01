package config

import (
	"fmt"
	"path/filepath"
)

// S905Y2 port: there is no /proc/lt6911_info and no AX630C board. Hardware
// identity is a free-form config label; GPIO pins come only from config
// (Linux GPIO numbering: pin = bank*32 + pin-in-bank). A pin of -1 or an
// absent entry is UNTESTED and must never be written. This deliberately drops
// the upstream Pro hard-coded GPIOs 35 (reset), 7 (power), 75 (power LED),
// 74 (HDD LED) — they belong to the LT6911 board, not to the Radxa Zero
// (Amlogic S905Y2). HWVersionH618 is a legacy identifier from the original
// Zero 2W (H618) scoping; the verified target is S905Y2.

type HWVersion int

const (
	HWVersionUnknown = iota
	HWVersionH618
)

func (h HWVersion) String() string {
	if h == HWVersionH618 {
		return "H618"
	}
	return "Unknown"
}

// GetHwVersion returns the legacy HWVersionH618 identifier (String() "H618")
// when a config file was loaded; it never probes /proc. DeviceNumber is the
// config label or "unknown".
func GetHwVersion() HWVersion { return HWVersionH618 }

func DeviceNumber() string {
	if GetInstance().DeviceNumber != "" {
		return GetInstance().DeviceNumber
	}
	return "unknown"
}

// GpioPath maps a GPIO pin number to its sysfs value path, or "" if disabled.
func GpioPath(pin int) string {
	if pin < 0 {
		return ""
	}
	return filepath.Join("/sys/class/gpio", fmt.Sprintf("gpio%d", pin), "value")
}

// GpioPin returns the configured Linux GPIO number for a named control
// (power/reset/powerLed/hddLed), or false when disabled or unassigned.
func GpioPin(name string) (int, bool) {
	g := GetInstance().GPIO
	if !g.Enabled {
		return -1, false
	}
	var pin int
	switch name {
	case "power":
		pin = g.Power
	case "reset":
		pin = g.Reset
	case "powerLed":
		pin = g.PowerLED
	case "hddLed":
		pin = g.HDDLED
	default:
		return -1, false
	}
	if pin < 0 {
		return -1, false
	}
	return pin, true
}

// GpioConfigured reports whether a named control (power/reset/powerLed/hddLed)
// is enabled in config and has a pin assigned, returning its sysfs value path.
func GpioConfigured(name string) (string, bool) {
	pin, ok := GpioPin(name)
	if !ok {
		return "", false
	}
	if p := GpioPath(pin); p != "" {
		return p, true
	}
	return "", false
}

// Legacy Hardware accessor retained for vm/info.go; Version only.
func getHardware() Hardware { return Hardware{Version: HWVersionH618} }

// Hardware is kept as a small legacy shim; GPIO access goes through
// GpioConfigured/GpioPath above, not through these fields.
type Hardware struct {
	Version HWVersion
}
