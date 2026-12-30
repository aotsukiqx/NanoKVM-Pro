package mjpeg

import (
	"fmt"
	"github.com/gin-gonic/gin"
	"net/http"
	"strconv"
	"time"
)

// writeTimeout bounds how long one frame may block on a slow client before
// the stream is dropped. 1s was too tight for WiFi/VPN viewers and aborted
// the stream (and, via the hub, the capture pipeline) after a few seconds of
// load; 10s tolerates bursts while still giving up on a dead connection.
const writeTimeout = 10 * time.Second

func writeFrame(c *gin.Context, data []byte) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = c.Request.Context().Err()
			if err == nil {
				err = fmt.Errorf("panic recovered in writeFrame: %v", r)
			}
		}
	}()

	if err = http.NewResponseController(c.Writer).SetWriteDeadline(time.Now().Add(writeTimeout)); err != nil {
		return err
	}
	header := "--frame\r\nContent-Type: image/jpeg\r\nContent-Length: " + strconv.Itoa(len(data)) + "\r\n\r\n"
	if _, err = c.Writer.WriteString(header); err != nil {
		return err
	}

	if _, err = c.Writer.Write(data); err != nil {
		return err
	}

	if _, err = c.Writer.Write([]byte("\r\n")); err != nil {
		return err
	}

	c.Writer.Flush()
	return nil
}
