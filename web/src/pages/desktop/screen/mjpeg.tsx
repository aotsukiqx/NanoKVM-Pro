import clsx from 'clsx';
import { useAtomValue } from 'jotai';
import { useEffect, useRef, useState } from 'react';

import MonitorXIcon from '@/assets/images/monitor-x.svg';
import { getBaseUrl } from '@/lib/service.ts';
import { getVideoTransformStyle, isQuarterTurn } from '@/lib/video-transform.ts';
import { mouseStyleAtom } from '@/jotai/mouse.ts';
import { videoParametersAtom } from '@/jotai/screen.ts';

// The MJPEG stream ends on any network hiccup or server restart, and the
// browser then fires onError (the old antd Image stayed stuck on its fallback
// icon = black screen). Retry with a cache-busting query so the picture
// recovers on its own instead of needing a page reload.
const RECONNECT_DELAY_MS = 1500;

export const Mjpeg = () => {
  const videoParameters = useAtomValue(videoParametersAtom);
  const mouseStyle = useAtomValue(mouseStyleAtom);
  const [attempt, setAttempt] = useState(0);
  const [failed, setFailed] = useState(false);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
        timerRef.current = null;
      }
    };
  }, []);

  function handleError() {
    setFailed(true);
    if (timerRef.current !== null) {
      return;
    }
    timerRef.current = window.setTimeout(() => {
      timerRef.current = null;
      setFailed(false);
      setAttempt((current) => current + 1);
    }, RECONNECT_DELAY_MS);
  }

  const streamUrl = `${getBaseUrl('http')}/api/stream/mjpeg`;
  const src = failed ? MonitorXIcon : attempt === 0 ? streamUrl : `${streamUrl}?retry=${attempt}`;

  return (
    <div
      className={clsx(
        'flex h-screen w-screen justify-center',
        isQuarterTurn(videoParameters.rotation) ? 'items-center' : 'items-start xl:items-center'
      )}
    >
      <img
        id="screen"
        className={clsx(
          'block max-h-screen min-h-[50vh] min-w-[50vw] select-none object-contain',
          mouseStyle
        )}
        style={getVideoTransformStyle(videoParameters.scale, videoParameters.rotation)}
        src={src}
        onError={failed ? undefined : handleError}
      />
    </div>
  );
};
