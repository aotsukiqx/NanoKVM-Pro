package mjpeg

import (
	"NanoKVM-Server/common"
	"NanoKVM-Server/service/stream"
	"time"

	"github.com/gin-gonic/gin"
	log "github.com/sirupsen/logrus"
)

func Connect(c *gin.Context) {
	c.Header("Content-Type", "multipart/x-mixed-replace; boundary=frame")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("Pragma", "no-cache")
	c.Header("X-Server-Date", time.Now().Format(time.RFC1123))

	hub := stream.GetVideoHub()
	hub.SetMode(common.STREAM_TYPE_MJPEG)
	subscription := hub.Subscribe(common.STREAM_TYPE_MJPEG)
	start := time.Now()
	frames := 0
	reason := "unknown"
	defer func() {
		subscription.Close()
		log.Infof("mjpeg: conn end client=%s reason=%s dur=%s frames=%d", c.RemoteIP(), reason, time.Since(start).Round(time.Millisecond), frames)
	}()
	for {
		select {
		case <-c.Request.Context().Done():
			reason = "client-ctx-done"
			return
		case <-subscription.Done:
			reason = "unsubscribed"
			return
		case frame, ok := <-subscription.Frames:
			if !ok {
				reason = "frames-closed"
				return
			}
			if frame.Result < 0 || !hub.IsCurrent(frame) || !hub.IsMode(common.STREAM_TYPE_MJPEG) {
				continue
			}
			if err := writeFrame(c, frame.Data); err != nil {
				reason = "write-err: " + err.Error()
				return
			}
			frames++
		}
	}
}
