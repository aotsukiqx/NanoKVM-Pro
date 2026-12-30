import { useEffect, useState } from 'react';
import { Tooltip } from 'antd';
import { MaximizeIcon, MinimizeIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

interface KeyboardLock {
  lock?: (keys?: string[]) => Promise<void>;
  unlock?: () => void;
}

function getKeyboard(): KeyboardLock | undefined {
  return (navigator as Navigator & { keyboard?: KeyboardLock }).keyboard;
}

export const Fullscreen = () => {
  const { t } = useTranslation();

  const [isFullscreen, setIsFullscreen] = useState(false);

  useEffect(() => {
    const onFullscreenChange = () => {
      const active = !!document.fullscreenElement;
      setIsFullscreen(active);

      // Keyboard Lock only works while the document is actually fullscreen:
      // calling lock() right after requestFullscreen() (before the transition
      // finishes) is rejected, so (re)apply it here as well as in the click
      // handler. With it active, browser shortcuts (Ctrl+W, Ctrl+T, Esc, F11…)
      // are delivered to the page and forwarded to the remote host instead.
      const keyboard = getKeyboard();
      if (!keyboard) return;

      if (active) {
        keyboard
          .lock?.()
          .then(() => console.info('[kvm] keyboard lock active'))
          .catch((err) => console.warn('[kvm] keyboard lock failed:', err?.message || err));
      } else {
        keyboard.unlock?.();
      }
    };

    onFullscreenChange();
    document.addEventListener('fullscreenchange', onFullscreenChange);

    return () => {
      document.removeEventListener('fullscreenchange', onFullscreenChange);
      getKeyboard()?.unlock?.();
    };
  }, []);

  async function handleFullscreen() {
    const keyboard = getKeyboard();
    const element = document.documentElement;

    if (!document.fullscreenElement) {
      try {
        await element.requestFullscreen();
      } catch (err) {
        console.warn('[kvm] requestFullscreen failed:', (err as Error)?.message || err);
        return;
      }

      // Request the lock while the click's user activation is still valid.
      // Unsupported browsers (Safari/Firefox) throw/undefined and fall back to
      // the page-level keydown handlers.
      try {
        await keyboard?.lock?.();
        console.info('[kvm] keyboard lock active');
      } catch (err) {
        console.warn('[kvm] keyboard lock failed:', (err as Error)?.message || err);
      }
    } else {
      keyboard?.unlock?.();
      try {
        await document.exitFullscreen();
      } catch {
        // ignore
      }
    }
  }

  return (
    <Tooltip title={t('fullscreen.toggle')} placement="bottom" mouseEnterDelay={0.6}>
      <div
        className="hidden h-[30px] w-[30px] cursor-pointer items-center justify-center rounded text-neutral-300 hover:bg-neutral-700/80 hover:text-white sm:flex"
        onClick={handleFullscreen}
      >
        {isFullscreen ? <MinimizeIcon size={18} /> : <MaximizeIcon size={18} />}
      </div>
    </Tooltip>
  );
};
