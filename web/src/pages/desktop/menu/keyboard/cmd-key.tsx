import { useAtom } from 'jotai';
import { CheckIcon, CommandIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as storage from '@/lib/localstorage.ts';
import { macCmdMapAtom } from '@/jotai/keyboard.ts';

// Windows hosts cannot deliver the Win key to a web page (the OS reserves
// Win+* shortcuts even under Keyboard Lock), so there is no way to send Cmd
// to a Mac target with the Windows key. This option maps the Left Alt key to
// Cmd (Left GUI) instead: Ctrl+LeftAlt+Q sends macOS Ctrl+Cmd+Q (lock
// screen), LeftAlt+Tab sends Cmd+Tab, etc. Left Alt is used because Right
// Alt is AltGr on Windows (the browser synthesizes ControlLeft before it).
export const CmdKeyMap = () => {
  const { t } = useTranslation();
  const [enabled, setEnabled] = useAtom(macCmdMapAtom);

  function toggle() {
    const next = !enabled;
    setEnabled(next);
    storage.setMacCmdMap(next);
  }

  return (
    <div
      className="flex cursor-pointer select-none items-center space-x-2 rounded py-1 pl-2 pr-5 hover:bg-neutral-700/70"
      onClick={toggle}
    >
      <CommandIcon size={18} />
      <span className={enabled ? 'text-blue-500' : ''}>{t('keyboard.cmdMap.title')}</span>
      <div className="flex h-[16px] w-[16px] items-end text-blue-500">
        {enabled && <CheckIcon strokeWidth={3} size={16} />}
      </div>
    </div>
  );
};
