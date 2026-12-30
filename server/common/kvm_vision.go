package common

// KvmVision (S905Y2 port): pure-Go replacement for the upstream cgo -lkvm
// binding. It feeds the unchanged VideoHub consumption point by spawning
// ffmpeg pipelines:
//
//	MJPEG: ffmpeg -f v4l2 -input_format <mjpeg|nv12> -video_size WxH
//	       -framerate N -i <device> -c:v mjpeg -q:v <quality> -f mjpeg -
//	H.264: same input, -c:v h264_v4l2m2m -b:v <kbps>k -g <gop> [-rc_mode]
//	       -f h264 -
//
// The verified S905Y2 target has no hardware H.264/H.265 encoder, so
// streaming is MJPEG-only: Screen/KvmVision default to MJPEG and
// VideoHub.SetMode coerces non-MJPEG requests to MJPEG (h264_v4l2m2m fails
// and reopens the capture card, toggling HDMI hotplug on the host). Stdout is
// split into JPEG SOI..EOI frames (result IMG_MJPEG_TYPE) or Annex B access
// units (H.264: IF for IDR, else PF). ReadH265 returns -1 (no HEVC produced),
// ReadAudio returns -1 (no audio on the UVC path). A failed ffmpeg is
// observable via Status() and logrus errors, and the pipeline is restarted
// lazily on the next read after a backoff.

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"NanoKVM-Server/config"

	log "github.com/sirupsen/logrus"
)

type KvmVision struct {
	mu       sync.Mutex
	cond     *sync.Cond
	frames   []frameOut
	mode     int // STREAM_TYPE_* currently produced
	running  bool
	cmd      *exec.Cmd
	lastErr  string
	restarts int
	lastTry  time.Time
	cfg      config.Video
	screen   *Screen
}

type frameOut struct {
	data   []byte
	result int
}

const (
	RATE_CONTROL_CBR uint8 = iota
	RATE_CONTROL_VBR
)

const (
	IMG_MJPEG_TYPE uint8 = iota
	IMG_H264_TYPE_SPS
	IMG_H264_TYPE_PPS
	IMG_H264_TYPE_IF
	IMG_H264_TYPE_PF
	IMG_H265_TYPE_SPS
	IMG_H265_TYPE_PPS
	IMG_H265_TYPE_IF
	IMG_H265_TYPE_PF
)

const (
	STREAM_TYPE_MJPEG = iota
	STREAM_TYPE_H264_WEBRTC
	STREAM_TYPE_H264_DIRECT
	STREAM_TYPE_H265_WEBRTC
	STREAM_TYPE_H265_DIRECT
)

var (
	kvmVision     *KvmVision
	kvmVisionOnce sync.Once
)

func GetKvmVision() *KvmVision {
	kvmVisionOnce.Do(func() {
		k := &KvmVision{mode: STREAM_TYPE_MJPEG, cfg: config.GetInstance().Video, screen: GetScreen()}
		k.cond = sync.NewCond(&k.mu)
		kvmVision = k
		s := k.screen.Snapshot()
		k.SetRateControl(s.RateControlMode)
		k.SetBitrate(s.BitRate)
		k.SetMjpegQuality(s.Quality)
		k.SetFps(s.FPS)
		k.SetGop(s.GOP)
		log.Debug("kvm vision (UVC/ffmpeg) initialized; pipeline starts lazily on first read")
	})
	return kvmVision
}

// Status is exposed at GET /api/stream/status for observability.
type VisionStatus struct {
	Running  bool   `json:"running"`
	Mode     int    `json:"mode"`
	ModeName string `json:"modeName"`
	Frames   int    `json:"queuedFrames"`
	Restarts int    `json:"restarts"`
	LastErr  string `json:"lastError"`
}

func (k *KvmVision) Status() VisionStatus {
	k.mu.Lock()
	defer k.mu.Unlock()
	return VisionStatus{Running: k.running, Mode: k.mode, ModeName: modeName(k.mode), Frames: len(k.frames), Restarts: k.restarts, LastErr: k.lastErr}
}

func modeName(m int) string {
	switch m {
	case STREAM_TYPE_MJPEG:
		return "mjpeg"
	case STREAM_TYPE_H264_WEBRTC:
		return "h264-webrtc"
	case STREAM_TYPE_H264_DIRECT:
		return "h264-direct"
	case STREAM_TYPE_H265_WEBRTC:
		return "h265-webrtc"
	case STREAM_TYPE_H265_DIRECT:
		return "h265-direct"
	}
	return "unknown"
}

func (k *KvmVision) syncCfgLocked() {
	s := k.screen.Snapshot()
	if s.Width > 0 && s.Height > 0 {
		k.cfg.Width, k.cfg.Height = int(s.Width), int(s.Height)
	}
	if s.FPS > 0 {
		k.cfg.FPS = int(s.FPS)
	}
	if s.BitRate > 0 {
		k.cfg.BitrateKbps = int(s.BitRate)
	}
	if s.GOP > 0 {
		k.cfg.GOP = int(s.GOP)
	}
	if s.Quality > 0 {
		k.cfg.MjpegQuality = int(s.Quality)
	}
	switch s.RateControlMode {
	case RATE_CONTROL_CBR:
		k.cfg.RateControl = "cbr"
	case RATE_CONTROL_VBR:
		k.cfg.RateControl = "vbr"
	}
}

func (k *KvmVision) argsLocked() []string {
	c := k.cfg
	args := []string{
		"-hide_banner", "-loglevel", "error",
		"-f", "v4l2", "-input_format", c.InputFormat,
		"-video_size", fmt.Sprintf("%dx%d", c.Width, c.Height),
		"-framerate", fmt.Sprintf("%d", c.FPS),
		"-i", c.Device,
	}
	switch k.mode {
	case STREAM_TYPE_MJPEG:
		args = append(args, "-c:v", "mjpeg", "-q:v", fmt.Sprintf("%d", qualityToQ(c.MjpegQuality)), "-f", "mjpeg", "-")
	default: // H.264 family
		args = append(args, "-c:v", "h264_v4l2m2m", "-b:v", fmt.Sprintf("%dk", c.BitrateKbps), "-g", fmt.Sprintf("%d", c.GOP))
		if c.RateControl == "cbr" {
			args = append(args, "-rc_mode", "0")
		} else {
			args = append(args, "-rc_mode", "1")
		}
		args = append(args, "-f", "h264", "-")
	}
	return args
}

func qualityToQ(q int) int { // ffmpeg mjpeg qscale 2..31; quality 1..100
	if q <= 0 {
		return 8
	}
	v := 31 - int(float64(q-1)/99.0*29.0)
	if v < 2 {
		return 2
	}
	if v > 31 {
		return 31
	}
	return v
}

func (k *KvmVision) ensureLocked() {
	if k.running && k.cmd != nil && k.cmd.Process != nil {
		return
	}
	if time.Since(k.lastTry) < 2*time.Second && k.lastErr != "" {
		return // backoff after a failure
	}
	k.lastTry = time.Now()
	k.syncCfgLocked()
	args := k.argsLocked()
	cmd := exec.Command(k.cfg.Ffmpeg, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		k.lastErr = err.Error()
		log.Errorf("ffmpeg stdout pipe: %v", err)
		return
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		k.lastErr = fmt.Sprintf("start %s %s: %v", k.cfg.Ffmpeg, strings.Join(args, " "), err)
		log.Errorf("%s", k.lastErr)
		return
	}
	k.cmd, k.running, k.lastErr = cmd, true, ""
	k.restarts++
	log.Infof("kvmvision: ffmpeg started (mode=%s, restarts=%d)", modeName(k.mode), k.restarts)
	go k.pump(stdout)
	go func() {
		_ = cmd.Wait()
		k.mu.Lock()
		if k.cmd == cmd {
			k.running = false
			k.cmd = nil
			k.lastErr = strings.TrimSpace(stderr.String())
			if k.lastErr == "" {
				k.lastErr = "ffmpeg exited"
			}
			log.Errorf("ffmpeg pipeline exited (mode=%s): %s", modeName(k.mode), k.lastErr)
		}
		k.cond.Broadcast()
		k.mu.Unlock()
	}()
	log.Debugf("ffmpeg pipeline started: %s %s", k.cfg.Ffmpeg, strings.Join(args, " "))
}

func (k *KvmVision) pump(r io.Reader) {
	if k.mode == STREAM_TYPE_MJPEG {
		k.pumpMjpeg(r)
	} else {
		k.pumpH264(r)
	}
}

func (k *KvmVision) push(data []byte, result int) {
	if len(data) == 0 {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	// Keep the handoff to the network writer fresh: a deep queue just adds
	// display latency when the viewer's link is slower than the capture
	// (e.g. a 4 Mbps VPN: 30 queued frames = >1 s behind). Dropping old frames
	// and always sending new ones keeps the KVM responsive instead.
	const maxQueued = 3
	if len(k.frames) >= maxQueued {
		k.frames = k.frames[1:] // drop oldest rather than unbounded growth
	}
	k.frames = append(k.frames, frameOut{data: append([]byte(nil), data...), result: result})
	k.cond.Broadcast()
}

func (k *KvmVision) pumpMjpeg(r io.Reader) {
	br := bufio.NewReader(r)
	var cur []byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			return
		}
		cur = append(cur, b)
		if len(cur) >= 2 && cur[len(cur)-2] == 0xFF && cur[len(cur)-1] == 0xD9 { // EOI
			k.push(cur, int(IMG_MJPEG_TYPE))
			cur = nil
		}
		if len(cur) > 16<<20 {
			cur = nil // corrupt stream guard
		}
	}
}

func (k *KvmVision) pumpH264(r io.Reader) {
	// Split Annex B on 00 00 00 01 / 00 00 01, group NALs into access units
	// (new AU at each slice header, NAL type 1/5, or SPS/PPS after an AU).
	var cur []byte
	var nals [][]byte
	flush := func() {
		if len(nals) == 0 {
			return
		}
		isIDR := false
		for _, n := range nals {
			if len(n) > 0 && n[0]&0x1F == 5 {
				isIDR = true
			}
		}
		res := int(IMG_H264_TYPE_PF)
		if isIDR {
			res = int(IMG_H264_TYPE_IF)
		}
		k.push(cur, res)
		cur, nals = nil, nil
	}
	buf := make([]byte, 32*1024)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			data := buf[:n]
			for len(data) > 0 {
				idx := findStartCode(data)
				if idx < 0 {
					cur = append(cur, data...)
					break
				}
				if idx > 0 {
					cur = append(cur, data[:idx]...)
				}
				// skip start code
				rest := data[idx:]
				skip := 3
				if len(rest) >= 4 && rest[0] == 0 && rest[1] == 0 && rest[2] == 0 && rest[3] == 1 {
					skip = 4
				}
				payload := rest[skip:]
				next := findStartCode(payload)
				var nal []byte
				if next < 0 {
					nal, payload = payload, nil
				} else {
					nal, payload = payload[:next], payload[next:]
				}
				typ := 0
				if len(nal) > 0 {
					typ = int(nal[0] & 0x1F)
				}
				if typ == 1 || typ == 5 || typ == 7 || typ == 8 {
					if len(nals) > 0 && typ != 8 {
						flush()
					}
				}
				codeLen := 4
				if next < 0 {
					// recompute actual start-code length for this NAL
					_ = codeLen
				}
				_ = skip
				startCode := []byte{0, 0, 0, 1}
				cur = append(cur, startCode...)
				cur = append(cur, nal...)
				nals = append(nals, nal)
				data = payload
				if next < 0 {
					break
				}
			}
		}
		if err != nil {
			flush()
			return
		}
	}
}

func findStartCode(b []byte) int {
	for i := 0; i+2 < len(b); i++ {
		if b[i] == 0 && b[i+1] == 0 && (b[i+2] == 1 || (i+3 < len(b) && b[i+2] == 0 && b[i+3] == 1)) {
			return i
		}
	}
	return -1
}

// pop waits briefly for a frame of the requested kind; returns (-1) when the
// pipeline is down or no frame arrived. VideoHub polls at 120 Hz, so a short
// wait keeps latency low without busy-looping on ffmpeg startup.
func (k *KvmVision) pop(wantH264 bool) ([]byte, int) {
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		k.mu.Lock()
		if len(k.frames) > 0 {
			f := k.frames[0]
			k.frames = k.frames[1:]
			k.mu.Unlock()
			return f.data, f.result
		}
		running := k.running
		k.mu.Unlock()
		if !running {
			k.mu.Lock()
			k.ensureLocked()
			k.mu.Unlock()
		}
		if time.Now().After(deadline) {
			return nil, -1
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (k *KvmVision) ReadMjpeg(width, height, quality uint16) ([]byte, int) {
	k.mu.Lock()
	if k.mode != STREAM_TYPE_MJPEG {
		k.stopLocked()
		k.mode = STREAM_TYPE_MJPEG
	}
	k.mu.Unlock()
	if quality > 0 && quality <= 100 {
		k.cfg.MjpegQuality = int(quality)
	}
	return k.pop(false)
}

func (k *KvmVision) ReadH264(width, height, bitRate uint16) ([]byte, int) {
	k.mu.Lock()
	if k.mode != STREAM_TYPE_H264_WEBRTC && k.mode != STREAM_TYPE_H264_DIRECT {
		k.stopLocked()
		k.mode = STREAM_TYPE_H264_WEBRTC
	}
	k.mu.Unlock()
	if bitRate > 0 {
		k.cfg.BitrateKbps = int(bitRate)
	}
	return k.pop(true)
}

func (k *KvmVision) ReadH265(width, height, bitRate uint16) ([]byte, int) {
	// No HEVC (or H.264) hardware encoder on the S905Y2; streaming is MJPEG-only.
	// Returning -1 makes VideoHub surface a stream error instead of decoding
	// H.264 bytes as H.265.
	log.Debug("H.265 requested but not supported by the S905Y2/UVC producer")
	return nil, -1
}

func (k *KvmVision) ReadAudio() ([]byte, int) { return nil, -1 }

func (k *KvmVision) stopLocked() {
	if k.cmd != nil && k.cmd.Process != nil {
		_ = k.cmd.Process.Kill()
	}
	k.cmd, k.running = nil, false
	k.frames = nil
	k.cond.Broadcast()
}

func (k *KvmVision) SetRateControl(mode uint8) int {
	if mode != RATE_CONTROL_CBR && mode != RATE_CONTROL_VBR {
		return -1
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.syncCfgLocked()
	k.cfg.RateControl = map[uint8]string{RATE_CONTROL_CBR: "cbr", RATE_CONTROL_VBR: "vbr"}[mode]
	return 0
}

func (k *KvmVision) SetBitrate(bitrate uint16) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	if bitrate > 0 {
		k.cfg.BitrateKbps = int(bitrate)
	}
	return 0
}

func (k *KvmVision) SetMjpegQuality(quality uint16) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	if quality > 0 && quality <= 100 {
		if k.cfg.MjpegQuality != int(quality) {
			k.cfg.MjpegQuality = int(quality)
			// ffmpeg reads -q:v at start; restart so a quality change in the
			// UI applies immediately instead of on the next viewing session.
			if k.running {
				k.stopLocked()
			}
		}
	}
	return 0
}

func (k *KvmVision) SetFps(fps uint8) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	if fps > 0 {
		if k.cfg.FPS != int(fps) {
			k.cfg.FPS = int(fps)
			if k.running {
				k.stopLocked()
			}
		}
	}
	return 0
}

func (k *KvmVision) GetFps() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.cfg.FPS
}

func (k *KvmVision) SetGop(gop uint8) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	if gop > 0 {
		k.cfg.GOP = int(gop)
	}
	return 0
}

// SetHDMI has no meaning for a UVC stick (no HDMI switch); accepted as a no-op.
func (k *KvmVision) SetHDMI(enable bool) int { return 0 }

func (k *KvmVision) RequestIDR() int {
	// ffmpeg restart is the reliable IDR source; only when no pipeline runs.
	k.mu.Lock()
	defer k.mu.Unlock()
	if !k.running {
		k.ensureLocked()
	}
	return 0
}

func (k *KvmVision) CloseVideoStream() {
	k.mu.Lock()
	defer k.mu.Unlock()
	log.Infof("kvmvision: CloseVideoStream (wasRunning=%v)", k.running)
	k.stopLocked()
}

func (k *KvmVision) Close() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.stopLocked()
	log.Debug("stop kvm vision (UVC/ffmpeg)")
}
