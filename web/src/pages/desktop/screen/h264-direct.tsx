import { useEffect, useRef } from 'react';
import clsx from 'clsx';
import { useAtomValue } from 'jotai';

import * as api from '@/api/stream.ts';
import { getVideoTransformStyle, isQuarterTurn } from '@/lib/video-transform.ts';
import { mouseStyleAtom } from '@/jotai/mouse';
import { videoParametersAtom } from '@/jotai/screen.ts';

import DirectWorker from './direct.worker.ts?worker';

export const H264Direct = () => {
  const videoParameters = useAtomValue(videoParametersAtom);
  const mouseStyle = useAtomValue(mouseStyleAtom);

  const canvasRef = useRef<HTMLCanvasElement>(null);
  const workerRef = useRef<Worker | null>(null);

  useEffect(() => {
    if (!canvasRef.current) {
      return;
    }

    const worker = new DirectWorker();
    workerRef.current = worker;

    const offscreen = canvasRef.current.transferControlToOffscreen();
    worker.postMessage({ type: 'init_h264', canvas: offscreen }, [offscreen]);

    let ws: ReturnType<typeof api.directH264> | null = null;
    let reconnectTimer: number | null = null;
    let disposed = false;

    function connect() {
      const socket = api.directH264();
      ws = socket;
      socket.binaryType = 'arraybuffer';

      socket.onmessage = (event) => {
        try {
          worker.postMessage({ type: 'ws_message', data: event.data }, [event.data]);
        } catch (error) {
          console.error('Error processing WebSocket message:', error);
        }
      };

      socket.onerror = () => {
        worker.postMessage({ type: 'error' });
      };

      socket.onclose = () => {
        worker.postMessage({ type: 'close' });
        if (disposed) return;
        // The stream ends on network blips / server restarts; reconnect and
        // wait for the next keyframe instead of leaving a frozen canvas.
        reconnectTimer = window.setTimeout(connect, 1500);
      };
    }

    connect();

    return () => {
      disposed = true;
      if (reconnectTimer !== null) {
        window.clearTimeout(reconnectTimer);
      }
      if (ws && ws.readyState === 1) {
        ws.close();
      }
      worker.terminate();
    };
  }, []);

  return (
    <div
      className={clsx(
        'flex h-screen w-screen justify-center',
        isQuarterTurn(videoParameters.rotation) ? 'items-center' : 'items-start xl:items-center'
      )}
    >
      <canvas
        id="screen"
        ref={canvasRef}
        className={clsx(
          'block min-h-[50vh] min-w-[50vw] max-w-full select-none object-contain',
          mouseStyle
        )}
        style={getVideoTransformStyle(videoParameters.scale, videoParameters.rotation)}
      ></canvas>
    </div>
  );
};
