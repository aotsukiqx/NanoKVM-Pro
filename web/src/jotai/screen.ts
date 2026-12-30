import { atom } from 'jotai';

import { VideoMode, VideoParameters, VideoStatus } from '@/types';

export const videoModeAtom = atom<VideoMode | null>(null);

export const videoParametersAtom = atom<VideoParameters>({
  rateControlMode: 'vbr', // cbr | vbr
  bitrate: 2500, // 1000 - 20000 (2500 kbps: 1080p x264 fits a ~4 Mbps remote link)
  gop: 30, // 1 - 200
  fps: 0, // 0 - 120
  scale: 1,
  rotation: 0,
  quality: 60 // 1-100 (only for mjpeg); 80 saturates a ~4 Mbps remote link
});

export const videoStatusAtom = atom<VideoStatus>(VideoStatus.Normal);

export const videoVolumeAtom = atom(0);
