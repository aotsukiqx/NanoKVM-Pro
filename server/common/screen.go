package common

import (
	"sync"
	"time"

	"NanoKVM-Server/config"
)

// S905Y2 port: resolution comes from config (video.width/height), not from
// /proc/lt6911_info/{width,height}, which does not exist without the
// LT6911 HDMI receiver.

type ScreenState struct {
	Width  uint16
	Height uint16

	StreamType      int
	RateControlMode uint8
	BitRate         uint16
	FPS             uint8
	GOP             uint8
	Quality         uint16

	RealFPS int
}

type Screen struct {
	mutex sync.Mutex
	ScreenState
	lastCheck time.Time
}

var (
	screen     *Screen
	screenOnce sync.Once
)

var StreamTypeMap = map[string]int{
	"mjpeg":       STREAM_TYPE_MJPEG,
	"h264-webrtc": STREAM_TYPE_H264_WEBRTC,
	"h264-direct": STREAM_TYPE_H264_DIRECT,
	"h265-webrtc": STREAM_TYPE_H265_WEBRTC,
	"h265-direct": STREAM_TYPE_H265_DIRECT,
}

func GetScreen() *Screen {
	screenOnce.Do(func() {
		v := config.GetInstance().Video
		rate := RATE_CONTROL_VBR
		if v.RateControl == "cbr" {
			rate = RATE_CONTROL_CBR
		}
		fps := v.FPS
		if fps <= 0 || fps > 120 {
			fps = 30
		}
		gop := v.GOP
		if gop <= 0 || gop > 255 {
			gop = 30
		}
		screen = &Screen{
			ScreenState: ScreenState{
				Width:           uint16(v.Width),
				Height:          uint16(v.Height),
				// S905Y2 has no hardware H.264/H.265 encoder; MJPEG is the
				// only working stream mode on this board.
				StreamType:      STREAM_TYPE_MJPEG,
				RateControlMode: rate,
				BitRate:         uint16(v.BitrateKbps),
				FPS:             uint8(fps),
				GOP:             uint8(gop),
				Quality:         uint16(v.MjpegQuality),
				RealFPS:         0,
			},
			lastCheck: time.Now(),
		}
	})
	return screen
}

func (s *Screen) Snapshot() ScreenState {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	s.checkLocked()
	return s.ScreenState
}

func (s *Screen) Update(update func(*ScreenState)) {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	update(&s.ScreenState)
}

func (s *Screen) checkLocked() {
	if time.Since(s.lastCheck) >= 5*time.Second {
		// No hardware source for dimensions on S905Y2: keep configured values.
		s.lastCheck = time.Now()
	}
	if s.FPS > 120 {
		s.FPS = 0
	}
	if s.BitRate < 100 || s.BitRate > 20000 {
		if s.RateControlMode == RATE_CONTROL_CBR {
			s.BitRate = 5000
		} else {
			s.BitRate = 8000
		}
	}
	if s.GOP < 1 || s.GOP > 200 {
		s.GOP = 50
	}
	if s.Quality < 1 || s.Quality > 100 {
		s.Quality = 80
	}
}
