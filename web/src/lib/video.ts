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
  // The board (Amlogic S905Y2) has no hardware H.264 encoder, but software
  // libx264 at 1080p (~2.5 Mbps, ~27 fps) is far more link-efficient than
  // MJPEG, so H.264 WebRTC is preferred when the browser can decode H.264
  // (it works on plain http; WebCodecs/WebRTC-Direct needs a secure context).
  // MJPEG stays as the universal fallback.
  const modes: string[] = ['mjpeg'];
  if (isH264WebrtcSupported()) {
    modes.unshift('h264-webrtc');
  }
  return modes;
}

export function isH264WebrtcSupported() {
  if (!isWebrtcSupported()) return false;
  try {
    if (!('getCapabilities' in RTCRtpReceiver)) return false;
    const capabilities = RTCRtpReceiver.getCapabilities('video');
    return !!capabilities?.codecs.some((codec) => codec.mimeType.toLowerCase() === 'video/h264');
  } catch {
    return false;
  }
}
