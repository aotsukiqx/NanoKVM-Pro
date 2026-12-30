package config

var defaultConfig = &Config{
	Proto: "http", // S905Y2 default: no TLS cert shipped; set proto=https + certs to enable
	Port: Port{
		Http:  80,
		Https: 443,
	},
	Cert: Cert{
		Crt: "/etc/nanokvm/server.crt",
		Key: "/etc/nanokvm/server.key",
	},
	Logger: Logger{
		Level: "info",
		File:  "stdout",
	},
	JWT: JWT{
		RefreshTokenDuration: 2678400,
		RevokeTokensOnLogout: true,
	},
	Stun:           "stun.l.google.com:19302",
	Authentication: "enable",
	Video: Video{
		Device:       "/dev/video0",
		InputFormat:  "mjpeg",
		Width:        1920,
		Height:       1080,
		FPS:          30,
		BitrateKbps:  8000,
		GOP:          30,
		MjpegQuality: 80,
		RateControl:  "vbr",
		Encoder:      "libx264",
		Ffmpeg:       "ffmpeg",
	},
	HID: HID{
		Keyboard: "/dev/hidg0",
		Mouse:    "/dev/hidg1",
		Touchpad: "/dev/hidg2",
	},
	WiFi: WiFi{Interface: "wlan0"},
	GPIO: GPIOConf{Enabled: false, Power: -1, Reset: -1, PowerLED: -1, HDDLED: -1},
}

func checkDefaultValue() {
	if instance.JWT.SecretKey == "" {
		instance.JWT.SecretKey = generateRandomSecretKey()
		instance.JWT.RevokeTokensOnLogout = true
	}
	if instance.JWT.RefreshTokenDuration == 0 {
		instance.JWT.RefreshTokenDuration = 2678400
	}
	if instance.Stun == "" {
		instance.Stun = "stun.l.google.com:19302"
	}
	if instance.Authentication == "" {
		instance.Authentication = "enable"
	}
	if instance.Video.Device == "" {
		instance.Video.Device = defaultConfig.Video.Device
	}
	if instance.Video.Width <= 0 || instance.Video.Height <= 0 {
		instance.Video.Width, instance.Video.Height = 1920, 1080
	}
	if instance.Video.FPS <= 0 {
		instance.Video.FPS = 30
	}
	if instance.Video.BitrateKbps <= 0 {
		instance.Video.BitrateKbps = 8000
	}
	if instance.Video.InputFormat == "" {
		instance.Video.InputFormat = "mjpeg"
	}
	if instance.Video.Encoder == "" {
		instance.Video.Encoder = defaultConfig.Video.Encoder
	}
	if instance.Video.Ffmpeg == "" {
		instance.Video.Ffmpeg = "ffmpeg"
	}
	if instance.HID.Keyboard == "" && instance.HID.Mouse == "" && instance.HID.Touchpad == "" {
		instance.HID = defaultConfig.HID
	}
	if instance.WiFi.Interface == "" {
		instance.WiFi.Interface = "wlan0"
	}
}
