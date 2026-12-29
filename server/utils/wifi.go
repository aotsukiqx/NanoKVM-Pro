package utils

// WiFi status via NetworkManager's nmcli (Armbian default). This replaces
// the upstream wpa_cli -i wlan0 status parsing: there is no fixed wlan0
// assumption (interface comes from config.wifi.interface) and no
// /kvmcomm/scripts/wifi.sh. If nmcli is absent, GetWifiDetails returns an
// error and callers degrade to "not connected" instead of crashing.
// Fallback not implemented: wpa_supplicant file editing was rejected because
// NetworkManager owns /etc/wpa_supplicant on Armbian; nmcli is the supported
// path. UNTESTED on hardware (see PORTING.md).

import (
	"fmt"
	"os/exec"
	"strings"

	"NanoKVM-Server/config"
)

type WiFiDetails struct {
	BSSID      string `json:"bssid"`
	SSID       string `json:"ssid"`
	KeyMgmt    string `json:"key_mgmt"` // security, e.g. "WPA2" / ""
	Connected  bool   `json:"connected"`
	IPAddress  string `json:"ip_address"`
	Freq       string `json:"freq"`
	WPAState   string `json:"wpa_state"` // retained for call-site compatibility; "COMPLETED" iff nmcli says connected
}

func wifiIface() string {
	if v := config.GetInstance().WiFi.Interface; v != "" {
		return v
	}
	return "wlan0"
}

func runNmcli(args ...string) (string, error) {
	out, err := exec.Command("nmcli", args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("nmcli %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// GetWifiDetails uses `nmcli -t -f ACTIVE,SSID,BSSID,SECURITY,IP4.ADDRESS
// connection show <iface>` style queries; connected iff the device has an
// ACTIVE=yes connection.
func GetWifiDetails() (*WiFiDetails, error) {
	iface := wifiIface()
	out, err := runNmcli("-t", "-f", "TYPE,STATE,CONNECTION", "device", "status")
	if err != nil {
		return nil, err
	}
	connected := false
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(line, ":")
		if len(f) == 3 && f[0] == "wifi" && f[1] == "connected" {
			connected = true
		}
	}
	d := &WiFiDetails{Connected: connected}
	if !connected {
		d.WPAState = "DISCONNECTED"
		return d, nil
	}
	if connOut, err := runNmcli("-t", "-f", "NAME,UUID", "connection", "show", iface); err == nil {
		if lines := strings.Split(strings.TrimSpace(connOut), "\n"); len(lines) > 0 {
			d.SSID = strings.SplitN(lines[0], ":", 2)[0]
		}
	}
	if devOut, err := runNmcli("-t", "-f", "GENERAL.STATE,IP4.ADDRESS", "device", "show", iface); err == nil {
		for _, line := range strings.Split(devOut, "\n") {
			if strings.HasPrefix(line, "IP4.ADDRESS:") {
				if parts := strings.Split(line[len("IP4.ADDRESS:"):], "/"); len(parts) > 0 {
					d.IPAddress = parts[0]
				}
			}
		}
	}
	d.WPAState = "COMPLETED" // nmcli-connected equivalent of wpa_state=COMPLETED
	return d, nil
}

func GetConfiguredNetworks() ([]string, error) {
	out, err := runNmcli("-t", "-f", "NAME,TYPE", "connection", "show", "--active")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, line := range strings.Split(out, "\n") {
		if f := strings.Split(line, ":"); len(f) >= 2 && f[1] == "wifi" {
			names = append(names, f[0])
		}
	}
	return names, nil
}
