// Playing a film or an episode: pause, skip, and remember where you were.
import type {Kind} from '../api';
import {api} from '../app';
import {engine} from '../engine';
import {length} from '../logic';
import {isBack, Key, screenSaver} from '../platform';
import {fill, h, type Screen} from '../ui';

export interface Playable {
  kind: Kind; item: string; episode: string;
  name: string; subtitle?: string;
  url: string; from: number; duration: number;
}

const startMs = 30000; // a large file can take a while
const stallMs = 30000;
const barMs = 5000;
const seekRestMs = 500; // wait for the presses to stop before skipping
export const saveMs = 15000;
const keepFrom = 10; // seconds: less than this is not worth remembering

export function videoScreen(playlist: number, queue: Playable[], first: number, back: () => void): Screen {
  const player = engine();
  let index = first, turn = 0;
  let watchdog = 0, hide = 0, seeking = 0;
  let started = false, paused = false, broken = false, retried = false, closed = false, pressed = false;
  let target: number | undefined; // where a skip is heading
  let last = 0; // the last position seen, for reconnecting

  const spinner = h('div', 'spinner', 'Loading…');
  const message = h('p', 'message hidden', '');
  const heading = h('h2', '', '');
  const sub = h('p', 'title', '');
  const done = h('i');
  const times = h('p', 'times-line', '');
  const overlay = h('div', 'overlay', heading, sub, h('span', 'progress', done), times);
  const el = h('section', 'player', spinner, message, overlay);

  const item = () => queue[index];
  const total = () => player.duration() || item().duration;
  const where = () => (target !== undefined ? target : started ? player.position() : item().from);

  const draw = () => {
    const at = where(), all = total();
    heading.textContent = item().name;
    sub.textContent = item().subtitle || '';
    done.style.width = (all ? Math.round(Math.min(1, at / all) * 1000) / 10 : 0) + '%';
    times.textContent = length(at) + (all ? ' / ' + length(all) : '') + (paused ? '   Paused' : '');
  };

  const show = () => {
    draw();
    overlay.classList.remove('hidden');
    clearTimeout(hide);
    if (!paused && !broken) hide = window.setTimeout(() => overlay.classList.add('hidden'), barMs);
  };

  /** Records a position. Nothing is recorded before the picture starts. */
  const remember = (finished = false) => {
    const all = Math.round(total());
    const at = finished ? all : Math.round(where());
    if (!started || !all || (at < keepFrom && !item().from)) return;
    item().from = finished ? 0 : at;
    const v = item();
    api('/api/tv/playlists/' + playlist + '/watching', {kind: v.kind, item: v.item, episode: v.episode, position: at, duration: all}).catch(() => { /* the next save tries again */ });
  };

  const watch = (ms: number) => { clearTimeout(watchdog); watchdog = window.setTimeout(failed, ms); };

  const open = (from: number) => {
    const mine = ++turn;
    started = paused = broken = false;
    target = undefined;
    last = from;
    spinner.classList.remove('hidden');
    message.classList.add('hidden');
    watch(startMs);
    player.play(item().url, {
      playing: () => {
        if (mine !== turn) return;
        started = true;
        clearTimeout(watchdog);
        spinner.classList.add('hidden');
        draw();
      },
      waiting: () => { if (mine !== turn) return; spinner.classList.remove('hidden'); watch(stallMs); },
      failed: () => { if (mine === turn) failed(); },
      ended: () => { if (mine === turn) finished(); },
    }, from);
    show();
  };

  // A long pause can lose the connection: open it again where it was, once.
  const failed = () => {
    clearTimeout(watchdog);
    if (started && !retried) { retried = true; return open(last); }
    turn++;
    player.stop();
    broken = true;
    started = false;
    spinner.classList.add('hidden');
    fill(message, 'This is not playing right now. Press OK to try again.');
    message.classList.remove('hidden');
    show();
  };

  const finished = () => {
    clearTimeout(watchdog);
    remember(true);
    if (index + 1 >= queue.length) return leave(false);
    index++;
    retried = false;
    item().from = 0;
    open(0);
  };

  const skip = (by: number) => {
    if (!started) return;
    const all = total();
    target = Math.max(0, Math.min(all ? all - 5 : Infinity, where() + by));
    show();
    clearTimeout(seeking);
    seeking = window.setTimeout(() => {
      player.seek(target!);
      last = target!;
      target = undefined;
      draw();
    }, seekRestMs);
  };

  const pause = (on: boolean) => {
    if (!started || paused === on) return show();
    paused = on;
    player.pause(on);
    if (on) { clearTimeout(watchdog); remember(); }
    show();
  };

  const stop = () => {
    turn++;
    clearTimeout(watchdog);
    clearTimeout(hide);
    clearTimeout(seeking);
    player.stop();
    screenSaver(true);
  };

  const release = () => {
    closed = true;
    clearInterval(ticker);
    stop();
    document.body.classList.remove('playing');
    document.documentElement.classList.remove('playing');
    document.removeEventListener('visibilitychange', onVisibility);
  };

  const leave = (record = true) => {
    if (closed) return;
    if (record) remember();
    release();
    back();
  };

  // Home and source switching hide the app: release the decoder, then resume.
  const onVisibility = () => {
    if (document.hidden) { remember(); stop(); }
    else { screenSaver(false); open(item().from); }
  };
  document.addEventListener('visibilitychange', onVisibility);

  let saved = Date.now();
  const ticker = window.setInterval(() => {
    if (!started || paused) return;
    last = player.position() || last;
    if (!overlay.classList.contains('hidden')) draw();
    if (Date.now() - saved >= saveMs) { saved = Date.now(); remember(); }
  }, 1000);

  document.body.classList.add('playing');
  document.documentElement.classList.add('playing');
  screenSaver(false);
  open(item().from);

  return {
    el,
    key(code) {
      if (code === Key.Left) skip(-10);
      else if (code === Key.Right) skip(10);
      else if (code === Key.Rewind) skip(-60);
      else if (code === Key.FastForward) skip(60);
      else if (code === Key.Up || code === Key.Down) show();
      else if (code === Key.PlayPause) pause(!paused);
      else if (code === Key.Play) pause(false);
      else if (code === Key.Pause) pause(true);
      else if (code === Key.Stop) leave();
      else if (code === Key.Enter) pressed = true;
      else if (isBack(code)) {
        if (!overlay.classList.contains('hidden') && !paused && !broken) { overlay.classList.add('hidden'); clearTimeout(hide); }
        else leave();
      } else return false;
      return true;
    },
    keyUp(code) {
      if (code !== Key.Enter || !pressed) return;
      pressed = false;
      if (broken) { retried = false; open(item().from); } else pause(!paused);
    },
    close() {
      if (closed) return;
      remember();
      release();
    },
  };
}
