export function isWebrtcSupported() {
  return 'RTCPeerConnection' in window;
}

export function isDecoderSupported() {
  return 'VideoDecoder' in window;
}

export function isH265Supported() {
  if ('getCapabilities' in RTCRtpReceiver) {
    const capabilities = RTCRtpReceiver.getCapabilities('video');
    if (capabilities && capabilities.codecs) {
      const h265Codec = capabilities.codecs.find((codec) => codec.mimeType === 'video/H265');
      return !!h265Codec;
    }
  }

  return false;
}

export function getSupportedVideoModes() {
  // The KVM board (Amlogic S905Y2) has no hardware H.264/H.265 encoder, so
  // only MJPEG is available. Requesting an H.264 mode makes the server's
  // ffmpeg fail and reopen the capture device every couple of seconds, which
  // toggles HDMI hotplug on the host and flickers its display.
  return ['mjpeg'];
}
