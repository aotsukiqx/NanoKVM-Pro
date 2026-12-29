package hid

import (
	"errors"
	"os"
	"sync"
	"time"

	"NanoKVM-Server/config"

	log "github.com/sirupsen/logrus"
)

type Hid struct {
	g0         *os.File
	g1         *os.File
	g2         *os.File
	kbMutex    sync.Mutex
	mouseMutex sync.Mutex
}

// Node paths come from config.hid (defaults /dev/hidg0, /dev/hidg1,
// /dev/hidg2). A missing/empty node logs a warning and the writer becomes a
// no-op: HID absence must never crash the server.
func hidPaths() (string, string, string) {
	h := config.GetInstance().HID
	if h.Keyboard == "" {
		h.Keyboard = "/dev/hidg0"
	}
	if h.Mouse == "" {
		h.Mouse = "/dev/hidg1"
	}
	if h.Touchpad == "" {
		h.Touchpad = "/dev/hidg2"
	}
	return h.Keyboard, h.Mouse, h.Touchpad
}

var (
	hid     *Hid
	hidOnce sync.Once
)

func GetHid() *Hid {
	hidOnce.Do(func() {
		hid = &Hid{}
		hid.Open() // probe configured nodes; missing nodes warn, do not fail
	})
	return hid
}

func (h *Hid) Lock() {
	h.kbMutex.Lock()
	h.mouseMutex.Lock()
}

func (h *Hid) Unlock() {
	h.kbMutex.Unlock()
	h.mouseMutex.Unlock()
}

func openHid(path string) *os.File {
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0o666)
	if err != nil {
		log.Warnf("hid node %s unavailable (disabled): %s", path, err)
		return nil
	}
	return f
}

func (h *Hid) OpenNoLock() {
	path0, path1, path2 := hidPaths()
	h.CloseNoLock()
	h.g0, h.g1, h.g2 = openHid(path0), openHid(path1), openHid(path2)
}

func (h *Hid) CloseNoLock() {
	for _, file := range []*os.File{h.g0, h.g1, h.g2} {
		if file != nil {
			_ = file.Sync()
			_ = file.Close()
		}
	}
}

func (h *Hid) Open() {
	h.kbMutex.Lock()
	defer h.kbMutex.Unlock()
	h.mouseMutex.Lock()
	defer h.mouseMutex.Unlock()

	h.CloseNoLock()

	h.OpenNoLock()
}

func (h *Hid) Close() {
	h.kbMutex.Lock()
	defer h.kbMutex.Unlock()
	h.mouseMutex.Lock()
	defer h.mouseMutex.Unlock()

	h.CloseNoLock()
}

func (h *Hid) WriteHid0(data []byte) {
	if h.g0 == nil {
		return
	}
	path0, _, _ := hidPaths()
	_ = path0
	deadline := time.Now().Add(8 * time.Millisecond)

	h.kbMutex.Lock()
	_ = h.g0.SetWriteDeadline(deadline)
	_, err := h.g0.Write(data)
	h.kbMutex.Unlock()

	if err != nil {
		switch {
		case errors.Is(err, os.ErrClosed):
			log.Errorf("hid already closed, reopen it...")
			h.OpenNoLock()
		case errors.Is(err, os.ErrDeadlineExceeded):
			log.Debugf("write to keyboard hid timeout")
		default:
			log.Errorf("write to keyboard hid failed: %s", err)
		}
		return
	}

	log.Debugf("write to keyboard hid: %v", data)
}

func (h *Hid) WriteHid1(data []byte) {
	if h.g1 == nil {
		return
	}
	deadline := time.Now().Add(8 * time.Millisecond)

	h.mouseMutex.Lock()
	_ = h.g1.SetWriteDeadline(deadline)
	_, err := h.g1.Write(data)
	h.mouseMutex.Unlock()

	if err != nil {
		switch {
		case errors.Is(err, os.ErrClosed):
			log.Errorf("hid already closed, reopen it...")
			h.OpenNoLock()
		case errors.Is(err, os.ErrDeadlineExceeded):
			log.Debugf("write to mouse hid timeout")
		default:
			log.Errorf("write to mouse hid failed: %s", err)
		}
		return
	}

	log.Debugf("write to mouse hid: %v", data)
}

func (h *Hid) WriteHid2(data []byte) {
	if h.g2 == nil {
		return
	}
	deadline := time.Now().Add(8 * time.Millisecond)

	h.mouseMutex.Lock()
	_ = h.g2.SetWriteDeadline(deadline)
	_, err := h.g2.Write(data)
	h.mouseMutex.Unlock()

	if err != nil {
		switch {
		case errors.Is(err, os.ErrClosed):
			log.Errorf("hid already closed, reopen it...")
			h.OpenNoLock()
		case errors.Is(err, os.ErrDeadlineExceeded):
			log.Debugf("write to touchpad hid timeout")
		default:
			log.Errorf("write to touchpad hid failed: %s", err)
		}
		return
	}

	log.Debugf("write to touchpad hid: %v", data)
}
