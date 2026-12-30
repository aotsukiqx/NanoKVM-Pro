import { useEffect, useRef } from 'react';
import { useAtomValue, useSetAtom } from 'jotai';

import { getOperatingSystem } from '@/lib/browser.ts';
import { KeyboardReport } from '@/lib/keyboard.ts';
import { isModifier } from '@/lib/keymap';
import * as storage from '@/lib/localstorage.ts';
import { client, MessageEvent } from '@/lib/websocket.ts';
import { isKeyboardEnableAtom, macCmdMapAtom } from '@/jotai/keyboard.ts';

import { Recorder } from './recorder.tsx';
import { useAltGr } from './useAltGr.ts';
import { useLeaderKey } from './useLeaderKey.ts';
import { normalizeKeyCode } from './utils.ts';

export const Keyboard = () => {
  const os = getOperatingSystem();

  const isKeyboardEnabled = useAtomValue(isKeyboardEnableAtom);
  const macCmdMap = useAtomValue(macCmdMapAtom);
  const setMacCmdMap = useSetAtom(macCmdMapAtom);

  const keyboardRef = useRef(new KeyboardReport());
  const pressedKeys = useRef(new Set<string>());
  const isComposing = useRef(false);

  // Load the persisted Right Alt -> Cmd mapping.
  useEffect(() => {
    const saved = storage.getMacCmdMap();
    if (saved !== null) {
      setMacCmdMap(saved === 'true');
    }
  }, [setMacCmdMap]);

  // Send key event helper
  const sendKeyEvent = (type: 'keydown' | 'keyup', code: string) => {
    const kb = keyboardRef.current;
    const report = type === 'keydown' ? kb.keyDown(code) : kb.keyUp(code);
    sendReport(report);
  };

  // Init leader key handler
  const leaderKey = useLeaderKey(pressedKeys, sendKeyEvent);
  const leaderKeyRef = useRef(leaderKey);
  leaderKeyRef.current = leaderKey;

  // Init AltGr key handler
  const altGr = useAltGr(os, pressedKeys, sendKeyEvent);
  const altGrRef = useRef(altGr);
  altGrRef.current = altGr;

  useEffect(() => {
    document.addEventListener('keydown', handleKeyDown);
    document.addEventListener('keyup', handleKeyUp);
    document.addEventListener('compositionstart', handleCompositionStart);
    document.addEventListener('compositionend', handleCompositionEnd);
    window.addEventListener('blur', handleBlur);
    document.addEventListener('visibilitychange', handleVisibilityChange);

    function handleKeyDown(event: KeyboardEvent) {
      if (!isKeyboardEnabled) return;
      if (isComposing.current || event.isComposing) return;

      event.preventDefault();
      event.stopPropagation();

      const code = normalizeKeyCode(os, event);
      if (!code) return;

      // Left Alt -> Cmd mapping (Mac target from a Windows host, where the
      // Win key can never reach the page). Left Alt never triggers the
      // Windows AltGr synthesis, so Ctrl+LeftAlt+Q reaches the Mac as
      // Ctrl+Cmd+Q (lock screen) without any spurious Control events.
      if (macCmdMap && code === 'AltLeft') {
        if (!pressedKeys.current.has('MetaLeft')) {
          pressedKeys.current.add('MetaLeft');
          sendKeyEvent('keydown', 'MetaLeft');
        }
        return;
      }

      if (pressedKeys.current.has(code)) return;

      // Handle leader key
      const leaderHandled = leaderKeyRef.current.handleKeyDown(code);
      if (leaderHandled) {
        return;
      }

      // Handle AltGr key
      altGrRef.current.handleKeyDown(code, event.timeStamp);

      pressedKeys.current.add(code);
      sendKeyEvent('keydown', code);
    }

    function handleKeyUp(event: KeyboardEvent) {
      if (!isKeyboardEnabled) return;
      if (isComposing.current || event.isComposing) return;

      event.preventDefault();
      event.stopPropagation();

      const code = normalizeKeyCode(os, event);
      if (!code) return;

      if (macCmdMap && code === 'AltLeft') {
        if (pressedKeys.current.has('MetaLeft')) {
          pressedKeys.current.delete('MetaLeft');
          sendKeyEvent('keyup', 'MetaLeft');
        }
        return;
      }

      // Handle leader key release
      const leaderHandled = leaderKeyRef.current.handleKeyUp(code);
      if (leaderHandled) {
        return;
      }

      // Handle AltGr key release
      const altGrHandled = altGrRef.current.handleKeyUp(code);
      if (altGrHandled) {
        return;
      }

      // Release Meta combinations (macOS compatibility)
      if (code === 'MetaLeft' || code === 'MetaRight') {
        releaseMetaCombinations();
      }

      pressedKeys.current.delete(code);
      sendKeyEvent('keyup', code);
    }

    function handleCompositionStart() {
      isComposing.current = true;
    }

    function handleCompositionEnd() {
      isComposing.current = false;
    }

    function handleBlur() {
      releaseKeys();
    }

    function handleVisibilityChange() {
      if (document.hidden) {
        releaseKeys();
      }
    }

    function releaseMetaCombinations() {
      const keysToRelease = Array.from(pressedKeys.current).filter((code) => !isModifier(code));
      for (const key of keysToRelease) {
        sendKeyEvent('keyup', key);
        pressedKeys.current.delete(key);
      }
    }

    function releaseKeys() {
      pressedKeys.current.forEach((code) => {
        sendKeyEvent('keyup', code);
      });
      pressedKeys.current.clear();

      leaderKeyRef.current.reset();
      altGrRef.current.reset();

      const report = keyboardRef.current.reset();
      sendReport(report);
    }

    return () => {
      document.removeEventListener('keydown', handleKeyDown);
      document.removeEventListener('keyup', handleKeyUp);
      document.removeEventListener('compositionstart', handleCompositionStart);
      document.removeEventListener('compositionend', handleCompositionEnd);
      window.removeEventListener('blur', handleBlur);
      document.removeEventListener('visibilitychange', handleVisibilityChange);

      releaseKeys();
    };
  }, [isKeyboardEnabled, macCmdMap]);

  // Some browsers still map Backspace to "Back" when keyboard capture is off
  // (e.g. while a settings/paste modal is open and focus is on the page
  // body) and Alt+Left/Right always means history navigation. Swallow those
  // navigation defaults unless Backspace is actually editing a web input, so
  // deleting text on the remote host never sends the browser to the previous
  // page. Capture phase so it runs before React handlers; do not stop
  // propagation so handleKeyDown can still forward the key when capture is on.
  useEffect(() => {
    function isEditableTarget(target: EventTarget | null) {
      if (!(target instanceof HTMLElement)) return false;
      if (target.isContentEditable) return true;
      const tag = target.tagName;
      if (tag === 'TEXTAREA' || tag === 'SELECT') return true;
      if (tag === 'INPUT') {
        const type = (target as HTMLInputElement).type.toLowerCase();
        return ![
          'button',
          'checkbox',
          'radio',
          'submit',
          'reset',
          'range',
          'color',
          'file',
          'image'
        ].includes(type);
      }
      return target.closest('[contenteditable="true"]') !== null;
    }

    function guardBrowserNavigation(event: KeyboardEvent) {
      if (event.defaultPrevented) return;

      const isHistoryBack = event.altKey && (event.key === 'ArrowLeft' || event.key === 'ArrowRight');
      const isBackspace =
        event.key === 'Backspace' && !event.ctrlKey && !event.metaKey && !event.altKey;

      if (!isHistoryBack && !isBackspace) return;
      if (isBackspace && isEditableTarget(event.target)) return;

      event.preventDefault();
    }

    document.addEventListener('keydown', guardBrowserNavigation, true);
    return () => document.removeEventListener('keydown', guardBrowserNavigation, true);
  }, []);

  function sendReport(report: Uint8Array) {
    const data = new Uint8Array([MessageEvent.Keyboard, ...report]);
    client.send(data);
  }

  return (
    <>
      <Recorder recordMode={leaderKey.recordMode} recordedKeys={leaderKey.recordedKeys} />
    </>
  );
};
