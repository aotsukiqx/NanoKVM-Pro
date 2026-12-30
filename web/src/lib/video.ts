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
  // MJPEG. Preference order:
  //  1. h264-direct (WebSocket + WebCodecs) — works through HTTP(S) only, no
  //     extra UDP/ICE ports needed; needs a secure context (https).
  //  2. h264-webrtc — works on plain http but needs UDP/TCP ICE connectivity
  //     on ephemeral ports, which some VPN/firewall paths block.
  //  3. mjpeg — universal fallback.
  const modes: string[] = [];
  if (isDecoderSupported()) {
    modes.push('h264-direct');
  }
  if (isH264WebrtcSupported()) {
    modes.push('h264-webrtc');
  }
  modes.push('mjpeg');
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
