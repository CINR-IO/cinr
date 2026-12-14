// What the app uses from the TV. Every call is guarded, so the same build runs
// in a desktop browser for testing.

declare global {
  interface Window {
    tizen?: any;
    webapis?: any;
  }
}

export const Key = {
  Left: 37, Up: 38, Right: 39, Down: 40, Enter: 13,
  Back: 10009, Escape: 27, Backspace: 8,
  ChannelUp: 427, ChannelDown: 428, PageUp: 33, PageDown: 34,
  ImeDone: 65376, ImeCancel: 65385,
  PlayPause: 10252, Play: 415, Pause: 19, Stop: 413, Rewind: 412, FastForward: 417,
};

export const isBack = (code: number) => code === Key.Back || code === Key.Escape || code === Key.Backspace;

export function registerKeys() {
  for (const name of ['ChannelUp', 'ChannelDown', 'MediaPlayPause', 'MediaPlay', 'MediaPause', 'MediaStop', 'MediaRewind', 'MediaFastForward']) {
    try { window.tizen?.tvinputdevice.registerKey(name); } catch (_) { /* not on this set */ }
  }
}

export function exitApp() {
  try { window.tizen?.application.getCurrentApplication().exit(); } catch (_) { /* a browser */ }
}

export function screenSaver(on: boolean) {
  try {
    const common = window.webapis?.appcommon;
    common?.setScreenSaver(common.AppCommonScreenSaverState[on ? 'SCREEN_SAVER_ON' : 'SCREEN_SAVER_OFF']);
  } catch (_) { /* a browser, or an older set */ }
}
