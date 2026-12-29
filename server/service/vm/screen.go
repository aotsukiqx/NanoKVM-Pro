package vm

import "fmt"

// S905Y2 port: no /proc/lt6911_info/version. The Radxa Zero has no LT6911
// Desk/ATX LCD, so screen type is the fixed legacy screenTypeH618 identifier
// ("H618") and LCD-only handlers (screen-off schedules, display policy)
// report unsupported via their existing non-Desk branches.
// screenTypeFromVersion is retained for the existing unit test.
type screenType string

const (
	screenTypeATX  screenType = "ATX"
	screenTypeDesk screenType = "DESK"
	screenTypeH618 screenType = "H618"
)

func getScreenType() (screenType, error) {
	return screenTypeH618, nil
}

func screenTypeFromVersion(content []byte) (screenType, error) {
	version := string(content)
	switch {
	case contains(version, "ATX"):
		return screenTypeATX, nil
	case contains(version, "Desk"):
		return screenTypeDesk, nil
	default:
		return "", fmt.Errorf("unknown screen type")
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
