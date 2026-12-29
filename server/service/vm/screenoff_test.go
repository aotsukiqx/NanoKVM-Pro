package vm

import (
	"testing"

)

func TestScreenTypeFromVersion(t *testing.T) {
	tests := []struct {
		version string
		want    screenType
		wantErr bool
	}{
		{version: "NanoKVM-ATX", want: screenTypeATX},
		{version: "NanoKVM-Desk", want: screenTypeDesk},
		{version: "NanoKVM-Unknown", wantErr: true},
	}

	for _, test := range tests {
		got, err := screenTypeFromVersion([]byte(test.version))
		if (err != nil) != test.wantErr || got != test.want {
			t.Errorf("screenTypeFromVersion(%q) = %q, %v; want %q, error=%t", test.version, got, err, test.want, test.wantErr)
		}
	}
}

func TestGetScreenTypeH618(t *testing.T) {
	got, err := getScreenType()
	if err != nil || got != screenTypeH618 {
		t.Fatalf("getScreenType() = %q, %v; want H618", got, err)
	}
}
