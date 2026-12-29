package config

// Config is the single JSON configuration file for the H618 port.
// Path: $KVM_CONFIG, else /etc/nanokvm/config.json (see config.go).
// It replaces the upstream viper/YAML /etc/kvm/server.yaml; field names for
// proto/port/cert/logger/jwt/stun/turn/authentication keep the same JSON keys
// the YAML used, so existing deployments translate mechanically.
type Config struct {
	Proto          string   `json:"proto"`
	Port           Port     `json:"port"`
	Cert           Cert     `json:"cert"`
	Logger         Logger   `json:"logger"`
	Authentication string   `json:"authentication"`
	JWT            JWT      `json:"jwt"`
	Stun           string   `json:"stun"`
	Turn           Turn     `json:"turn"`
	DeviceNumber   string   `json:"deviceNumber"` // free-form label; no /proc/lt6911_info on H618
	Video          Video    `json:"video"`
	HID            HID      `json:"hid"`
	WiFi           WiFi     `json:"wifi"`
	GPIO           GPIOConf `json:"gpio"`
}

type Logger struct {
	Level string `json:"level"`
	File  string `json:"file"`
}

type Port struct {
	Http  int `json:"http"`
	Https int `json:"https"`
}

type Cert struct {
	Crt string `json:"crt"`
	Key string `json:"key"`
}

type JWT struct {
	SecretKey            string `json:"secretKey"`
	RefreshTokenDuration uint64 `json:"refreshTokenDuration"`
	RevokeTokensOnLogout bool   `json:"revokeTokensOnLogout"`
}

type Turn struct {
	TurnAddr string `json:"turnAddr"`
	TurnUser string `json:"turnUser"`
	TurnCred string `json:"turnCred"`
}

// Video: UVC capture stick -> ffmpeg -> VideoHub (common.KvmVision).
// InputFormat is a V4L2 pixel format (mjpeg or nv12); Cedrus h264_v4l2m2m
// handles the encode. H.265 is not produced (no Cedrus HEVC encoder assumed
// on sunxi-7.3 edge); H.265 stream modes report an error instead of lying.
type Video struct {
	Device       string `json:"device"`       // e.g. /dev/video0
	InputFormat  string `json:"inputFormat"`  // mjpeg | nv12
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	FPS          int    `json:"fps"`
	BitrateKbps  int    `json:"bitrateKbps"`
	GOP          int    `json:"gop"`
	MjpegQuality int    `json:"mjpegQuality"`
	RateControl  string `json:"rateControl"` // cbr | vbr
	Ffmpeg       string `json:"ffmpeg"`      // binary path/name
}

// HID: gadget node paths; empty string disables that device gracefully.
type HID struct {
	Keyboard string `json:"keyboard"` // default /dev/hidg0
	Mouse    string `json:"mouse"`    // default /dev/hidg1
	Touchpad string `json:"touchpad"` // default /dev/hidg2
}

// WiFi: NetworkManager interface. AP-mode detection still uses hostapd pgrep;
// connecting uses nmcli (see utils/wifi.go). nmcli must be present on Armbian.
type WiFi struct {
	Interface string `json:"interface"` // default wlan0
}

// GPIOConf: Allwinner sunxi numbering, pin = bank*32 + pin-in-bank.
// -1 (or absent) means UNTESTED/disabled: SetGpio/GetGpio refuse to touch it.
// No upstream Pro pin (35/7/75/74) is carried over: those were LT6911-board
// GPIOs, not H618 ones. Do not invent numbers here; measure on hardware.
type GPIOConf struct {
	Enabled  bool         `json:"enabled"` // master switch, default false
	Power    int          `json:"power"`   // UNTESTED
	Reset    int          `json:"reset"`   // UNTESTED
	PowerLED int          `json:"powerLed"` // UNTESTED
	HDDLED   int          `json:"hddLed"`   // UNTESTED
}
