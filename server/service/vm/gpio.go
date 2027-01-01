package vm

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"

	"NanoKVM-Server/config"
	"NanoKVM-Server/proto"
)

const gpioSysfsRoot = "/sys/class/gpio"

// gpioPulseMu serializes button presses: two overlapping pulses on the same
// pin would otherwise release the line while the other press is still active.
var gpioPulseMu sync.Mutex

func (s *Service) SetGpio(c *gin.Context) {
	var req proto.SetGpioReq
	var rsp proto.Response

	if err := proto.ParseFormRequest(c, &req); err != nil {
		rsp.ErrRsp(c, -1, fmt.Sprintf("invalid arguments: %s", err))
		return
	}

	var pin int
	var ok bool
	switch req.Type {
	case "power":
		pin, ok = config.GpioPin("power")
	case "reset":
		pin, ok = config.GpioPin("reset")
	default:
		rsp.ErrRsp(c, -2, fmt.Sprintf("invalid power event: %s", req.Type))
		return
	}
	if !ok {
		// UNTESTED/disabled: never guess a pin.
		rsp.ErrRsp(c, -3, fmt.Sprintf("gpio %s not configured (UNTESTED)", req.Type))
		return
	}

	var duration time.Duration
	if req.Duration > 0 {
		duration = time.Duration(req.Duration) * time.Millisecond
	} else {
		duration = 800 * time.Millisecond
	}

	gpioPulseMu.Lock()
	err := pressButton(pin, duration)
	gpioPulseMu.Unlock()

	if err != nil {
		rsp.ErrRsp(c, -3, fmt.Sprintf("operation failed: %s", err))
		return
	}

	log.Debugf("gpio %d pressed successfully", pin)
	rsp.OkRsp(c)
}

func (s *Service) GetGpio(c *gin.Context) {
	var rsp proto.Response

	pwr := false
	if device, ok := config.GpioConfigured("powerLed"); ok {
		v, err := readGpio(device)
		if err != nil {
			log.Warnf("powerLed read failed: %s", err)
		} else {
			pwr = v
		}
	} // unconfigured LED: report false instead of erroring

	data := &proto.GetGpioRsp{
		PWR: pwr,
		HDD: false,
	}
	rsp.OkRspWithData(c, data)
}

// pressButton emulates a momentary push button wired to a host power-button
// line (Radxa Zero 3W GPIO -> Q8B PWR pin, common GND = button pressed):
//
//	idle    : pin is a high-impedance input; the host's pull-up keeps the
//	          line high (not pressed)
//	press   : pin is driven LOW for duration (shorts the line to GND)
//	release : pin returns to a high-impedance input
//
// The pin is never driven high, so it is safe even if the host button line is
// pulled up below the 3.3V GPIO bank voltage (e.g. 1.8V PMIC PON input).
// Note: the upstream Pro firmware pulsed a "power" GPIO active-high (1 then 0);
// that was a different board's circuit and must not be reused here.
func pressButton(pin int, duration time.Duration) error {
	dir := filepath.Join(gpioSysfsRoot, fmt.Sprintf("gpio%d", pin))
	if err := exportGpio(pin); err != nil {
		return err
	}
	direction := filepath.Join(dir, "direction")

	// Make sure the line starts released (a previous press may have been
	// interrupted while the pin was still driven low).
	if err := os.WriteFile(direction, []byte("in"), 0o666); err != nil {
		log.Errorf("gpio %d: release failed: %s", pin, err)
		return err
	}

	// Drive low. Writing "out" loads output value 0 before switching the pad
	// to output, so the line is pulled to GND without a high glitch.
	if err := os.WriteFile(direction, []byte("out"), 0o666); err != nil {
		log.Errorf("gpio %d: press failed: %s", pin, err)
		return err
	}
	log.Infof("gpio %d: power button pressed for %s", pin, duration)

	time.Sleep(duration)

	if err := os.WriteFile(direction, []byte("in"), 0o666); err != nil {
		log.Errorf("gpio %d: release failed: %s", pin, err)
		return err
	}
	log.Infof("gpio %d: power button released", pin)
	return nil
}

// exportGpio ensures /sys/class/gpio/gpioN exists (the pin may not have been
// exported yet after a reboot).
func exportGpio(pin int) error {
	dir := filepath.Join(gpioSysfsRoot, fmt.Sprintf("gpio%d", pin))
	if _, err := os.Stat(dir); err == nil {
		return nil
	}
	if err := os.WriteFile(filepath.Join(gpioSysfsRoot, "export"), []byte(strconv.Itoa(pin)), 0o666); err != nil {
		log.Errorf("export gpio %d failed: %s", pin, err)
		return err
	}
	deadline := time.Now().Add(500 * time.Millisecond)
	for {
		if _, err := os.Stat(dir); err == nil {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("gpio%d did not appear after export", pin)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func readGpio(device string) (bool, error) {
	if _, err := os.Stat(device); err != nil {
		return false, err
	}

	content, err := os.ReadFile(device)
	if err != nil {
		log.Errorf("read gpio %s failed: %s", device, err)
		return false, err
	}

	contentStr := string(content)
	if len(contentStr) > 1 {
		contentStr = contentStr[:len(contentStr)-1]
	}

	value, err := strconv.Atoi(contentStr)
	if err != nil {
		log.Errorf("invalid gpio content: %s", content)
		return false, nil
	}

	return value == 0, nil
}
