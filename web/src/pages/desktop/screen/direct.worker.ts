import Queue from 'yocto-queue';

let canvas: OffscreenCanvas | null = null;
let ctx: OffscreenCanvasRenderingContext2D | null = null;
let rendering: boolean = false;
let decoder: VideoDecoder | null = null;
let config: { codec: string; optimizeForLatency: boolean } | null = null;
let deriveH264Codec = false;

const frameQueue = new Queue<VideoFrame>();

self.onmessage = (event: MessageEvent) => {
  const { type, data, canvas: offscreenCanvas } = event.data;

  switch (type) {
    case 'init_h264':
    case 'init_h265':
      canvas = offscreenCanvas;
      ctx = canvas!.getContext('2d') as OffscreenCanvasRenderingContext2D;
      config = {
        // Fallback matches x264 -profile:v baseline -level 4.0 (SPS: 42 C0 28).
        // The actual H.264 profile depends on the board's encoder (libx264
        // baseline on S905Y2, h264_rkmpp main profile on RK3566), so for H.264
        // the codec string is re-derived from the SPS of the first keyframe.
        codec: type === 'init_h265' ? 'hev1.1.6.L93.B0' : 'avc1.42C028',
        optimizeForLatency: true
      };
      deriveH264Codec = type === 'init_h264';
      break;
    case 'ws_message':
      handleWsMessage(data);
      break;
    case 'error':
    case 'close':
      resetDecoder();
      break;
  }
};

function handleWsMessage(message: ArrayBuffer) {
  try {
    if (message.byteLength < 9) {
      return;
    }

    const view = new DataView(message);
    const isKeyFrame = view.getUint8(0) === 1;
    const timestamp = Number(view.getBigUint64(1, true));
    const data = new Uint8Array(message, 9);

    if (!decoder && isKeyFrame) {
      if (deriveH264Codec && config) {
        const spsCodec = codecFromAnnexBSps(data);
        if (spsCodec && spsCodec !== config.codec) {
          config = { ...config, codec: spsCodec };
        }
      }
      initializeDecoder();
    }

    if (decoder?.state === 'configured') {
      decode(isKeyFrame, timestamp, data);
    }
  } catch (error) {
    console.error('Error processing WebSocket message in worker:', error);
  }
}

// Builds a WebCodecs AVC codec string (avc1.PPCCLL) from the first SPS NAL in
// an Annex B access unit: SPS payload bytes are profile_idc, constraint flags
// and level_idc. Returns '' when the AU carries no SPS.
function codecFromAnnexBSps(data: Uint8Array): string {
  const hex = (b: number) => b.toString(16).padStart(2, '0').toUpperCase();
  for (let i = 0; i + 4 < data.length; i++) {
    if (data[i] !== 0 || data[i + 1] !== 0) continue;
    let nal: number;
    if (data[i + 2] === 1) {
      nal = i + 3;
    } else if (data[i + 2] === 0 && data[i + 3] === 1) {
      nal = i + 4;
    } else {
      continue;
    }
    if (nal + 3 >= data.length) break;
    if ((data[nal] & 0x1f) === 7) {
      return `avc1.${hex(data[nal + 1])}${hex(data[nal + 2])}${hex(data[nal + 3])}`;
    }
  }
  return '';
}

function initializeDecoder() {
  if (!self.VideoDecoder) {
    console.log('Error: WebCodecs API not supported in this worker.');
    return;
  }

  if (!config || (decoder && decoder.state !== 'unconfigured')) {
    return;
  }

  const init = {
    output: (frame: VideoFrame) => {
      frameQueue.enqueue(frame);
      if (frameQueue.size >= 3) {
        frameQueue.dequeue()?.close();
      }

      if (!rendering) {
        rendering = true;
        processFrameQueue();
      }
    },
    error: () => {
      resetDecoder();
    }
  };

  try {
    decoder = new VideoDecoder(init);
    decoder.configure(config);
  } catch (err) {
    console.log(err);
    decoder = null;
  }
}

function decode(isKeyFrame: boolean, timestamp: number, data: Uint8Array) {
  const chunk = new EncodedVideoChunk({
    type: isKeyFrame ? 'key' : 'delta',
    timestamp: timestamp,
    data: data
  });

  try {
    decoder?.decode(chunk);
  } catch (err: any) {
    if (err.name === 'TypeError' || err.message.includes('configured')) {
      resetDecoder();
    }
  }
}

function processFrameQueue() {
  const frame = frameQueue.dequeue();
  if (frame) {
    renderFrame(frame);
  }

  if (frameQueue.size > 0) {
    setTimeout(processFrameQueue, 0);
  } else {
    rendering = false;
  }
}

function renderFrame(frame: VideoFrame) {
  if (!canvas || !ctx) {
    frame.close();
    return;
  }

  if (canvas.width !== frame.displayWidth || canvas.height !== frame.displayHeight) {
    canvas.width = frame.displayWidth;
    canvas.height = frame.displayHeight;
  }

  ctx.drawImage(frame, 0, 0, canvas.width, canvas.height);
  frame.close();
}

function resetDecoder() {
  if (decoder && decoder.state !== 'closed') {
    try {
      decoder.close();
    } catch (err) {
      console.log(err);
    }
  }

  decoder = null;
  rendering = false;

  Array.from(frameQueue.drain()).forEach((frame) => frame.close());
}
