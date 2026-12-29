package network

import (
	"bytes"
	"NanoKVM-Server/config"
	"NanoKVM-Server/proto"
	"NanoKVM-Server/utils"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"time"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

var (
	singleHexEscapeRegex = regexp.MustCompile(`"ssid":"([^"]*\\x[0-9a-fA-F]{2}[^"]*)"`)
)

func (s *Service) ScanWifi(c *gin.Context) {
	var rsp proto.Response

	if isAPMode() {
		rsp.ErrRsp(c, -1, "AP mode is enabled")
		return
	}

	iface := config.GetInstance().WiFi.Interface
	if iface == "" {
		iface = "wlan0"
	}
	_ = exec.Command("nmcli", "device", "wifi", "rescan", "ifname", iface).Run()
	time.Sleep(2 * time.Second)
	out, err := exec.Command("nmcli", "-t", "-f", "SSID,BSSID,SIGNAL,FREQ,SECURITY", "device", "wifi", "list", "ifname", iface).CombinedOutput()
	if err != nil {
		rsp.ErrRsp(c, -2, "scan wifi failed")
		log.Errorf("nmcli scan failed, %s: %s", err, strings.TrimSpace(string(out)))
		return
	}
	var wifiList []*proto.WiFi
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line == "" {
			continue
		}
		f := strings.Split(line, ":")
		if len(f) < 2 || f[0] == "" {
			continue
		}
		w := &proto.WiFi{SSID: f[0], BSSID: bssidOrEmpty(f[1])}
		if len(f) > 2 {
			w.Signal, _ = strconv.Atoi(f[2])
		}
		if len(f) > 3 {
			w.Frequency, _ = strconv.Atoi(f[3])
		}
		if len(f) > 4 {
			w.Security = f[4]
		}
		wifiList = append(wifiList, w)
	}
	wifiList = removeConnected(wifiList)
	rsp.OkRspWithData(c, &proto.ScanWifiRsp{WifiList: wifiList})
	log.Debugf("scan wifi successfully, total: %d", len(wifiList))
}

func bssidOrEmpty(s string) string {
	if s == "--" {
		return ""
	}
	return s
}

func removeConnected(wifiList []*proto.WiFi) []*proto.WiFi {
	wifiList = removeInvalidWifi(wifiList)
	if len(wifiList) == 0 {
		return wifiList
	}

	details, err := utils.GetWifiDetails()
	if err != nil || details.WPAState != "COMPLETED" || details.IPAddress == "" {
		return wifiList
	}

	for i, wifi := range wifiList {
		if wifi.BSSID == details.BSSID {
			return append(wifiList[:i], wifiList[i+1:]...)
		}
	}

	return wifiList
}

func removeInvalidWifi(wifiList []*proto.WiFi) []*proto.WiFi {
	if len(wifiList) == 0 {
		return wifiList
	}

	filtered := wifiList[:0]
	for _, wifi := range wifiList {
		if wifi != nil {
			filtered = append(filtered, wifi)
		}
	}

	return filtered
}

func fixInvalidJSONEscapes(data []byte) []byte {
	return singleHexEscapeRegex.ReplaceAllFunc(data, func(match []byte) []byte {
		parts := bytes.SplitN(match, []byte(`":"`), 2)
		if len(parts) != 2 {
			log.Warnf("failed to parse ssid field from: %s", string(match))
			return match
		}

		fieldName := string(bytes.Trim(parts[0], `"`))
		value := bytes.TrimSuffix(parts[1], []byte(`"`))

		var result []byte
		for i := 0; i < len(value); {
			if value[i] == '\\' && i+1 < len(value) {
				switch value[i+1] {
				case 'x':
					if i+3 < len(value) {
						if b, err := strconv.ParseUint(string(value[i+2:i+4]), 16, 8); err == nil {
							result = append(result, byte(b))
							i += 4
							continue
						}
					}
				case '\\':
					result = append(result, '\\')
					i += 2
					continue
				case '"':
					result = append(result, '"')
					i += 2
					continue
				}
			}
			result = append(result, value[i])
			i++
		}

		cleanedStr := sanitizeString(result)

		return []byte(fmt.Sprintf(`"%s":"%s"`, fieldName, cleanedStr))
	})
}

func sanitizeString(data []byte) string {
	if utf8.Valid(data) {
		str := string(data)
		str = removeControlCharacters(str)
		str = escapeJSONString(str)
		return str
	}

	str := strings.ToValidUTF8(string(data), "�")
	str = removeControlCharacters(str)
	str = escapeJSONString(str)

	log.Debugf("converted invalid UTF-8 sequence to: %s", str)
	return str
}

func removeControlCharacters(s string) string {
	var builder strings.Builder
	builder.Grow(len(s))

	for _, r := range s {
		if r >= 32 && r != 127 || r == '\t' || r == '\n' || r == '\r' {
			builder.WriteRune(r)
		}
	}

	return builder.String()
}

func escapeJSONString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}
