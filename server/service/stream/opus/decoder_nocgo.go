//go:build !cgo

package opus

// Pure-Go (CGO_ENABLED=0) stub for the libopus decoder. Audio input is
// already a no-op on the S905Y2/UVC producer (common.KvmVision.ReadAudio
// returns -1), so decoding fails cleanly instead of breaking the static
// arm64 build. Build with CGO_ENABLED=1 + libopus to restore real decoding.

const (
	SampleRate   = 48000
	Channels     = 2
	MaxFrameSize = 5760
)

type Decoder struct{ inited bool }

func NewDecoder() *Decoder { return &Decoder{} }

func (d *Decoder) Init() error {
	d.inited = true
	return &OpusError{Code: -1, Message: "opus decoding unavailable in CGO_ENABLED=0 build"}
}

func (d *Decoder) Decode([]byte) ([]byte, error) { return nil, nil }
func (d *Decoder) Cleanup()                      { d.inited = false }
func (d *Decoder) IsInited() bool                 { return d.inited }

type OpusError struct {
	Code    int
	Message string
}

func (e *OpusError) Error() string { return e.Message }
