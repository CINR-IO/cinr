// Full-screen playback, with a bar that shows what is on. When a version of a
// channel fails or stalls, the next one is tried.
import type {Channel, Quality} from '../api';
import {save, saved} from '../app';
import {engine} from '../engine';
import {clock, playOrder, schedule, type Group} from '../logic';
import {isBack, Key, screenSaver} from '../platform';
import {fill, h, type Screen} from '../ui';
import {bar, logo, nowSeconds, programmes, toggleFavourite, type Library} from './live';

export const startMs = 15000; // to show a first picture
export const stallMs = 12000; // to recover from buffering
const barMs = 6000;
const steadyMs = 30000;

export function playerScreen(library: Library, start: number, group: Group, back: (index: number) => void): Screen {
  const player = engine();
  // A copy: removing a favourite must not reorder what is being zapped through.
  const list = group.channels.slice();
  let index = start;
  let order: Quality[] = [], attempt = 0, turn = 0;
  let watchdog = 0, hide = 0, button = 0, closed = false;
  let since = 0; // when the current picture started

  const spinner = h('div', 'spinner', 'Loading…');
  const message = h('p', 'message', '');
  const info = h('div', 'info');
  const actions = h('div', 'actions');
  const overlay = h('div', 'overlay', info, actions);
  const el = h('section', 'player', spinner, message, overlay);

  const channel = () => list[index];
  const visible = () => !overlay.classList.contains('hidden');

  const watch = (ms: number) => { clearTimeout(watchdog); watchdog = window.setTimeout(next, ms); };

  const tryNow = () => {
    const quality = order[attempt];
    const mine = ++turn;
    spinner.classList.remove('hidden');
    if (!quality) return fail();
    since = 0;
    watch(startMs);
    player.play(quality.url!, {
      playing: () => { if (mine !== turn) return; since = since || Date.now(); clearTimeout(watchdog); spinner.classList.add('hidden'); draw(); },
      waiting: () => { if (mine !== turn) return; spinner.classList.remove('hidden'); watch(since ? stallMs : startMs); },
      failed: () => { if (mine === turn) next(); },
    });
    draw();
  };

  const next = () => {
    clearTimeout(watchdog);
    // A version that had been playing well dropped: connect to it again first.
    if (since && Date.now() - since > steadyMs) return tryNow();
    attempt++;
    if (attempt < order.length) {
      fill(message, order[attempt - 1].label + ' is not working. Trying ' + order[attempt].label + '.');
      message.classList.remove('hidden');
      clearTimeout(hide);
      show();
      tryNow();
    } else fail();
  };

  const fail = () => {
    turn++;
    clearTimeout(watchdog);
    clearTimeout(hide);
    player.stop();
    spinner.classList.add('hidden');
    fill(message, 'This channel is not playing right now. Press OK to try again.');
    message.classList.remove('hidden');
    overlay.classList.remove('hidden');
    attempt = order.length;
    draw();
  };

  const tune = () => {
    order = playOrder(channel().qualities, saved.quality);
    attempt = 0;
    message.classList.add('hidden');
    show();
    tryNow();
  };

  const draw = () => {
    const c: Channel = channel();
    const s = schedule(programmes(library, c), nowSeconds());
    const playing = order[attempt];
    fill(info,
      logo(c),
      h('div', 'what',
        h('h2', '', (c.number ? c.number + '  ' : '') + c.name),
        s.now ? h('p', 'title', clock(s.now.start) + ' – ' + clock(s.now.stop) + '  ' + s.now.title) : null,
        s.now ? bar(s.now) : null,
        s.later[0] ? h('p', 'next', 'Next ' + clock(s.later[0].start) + '  ' + s.later[0].title) : null));
    fill(actions,
      ...['Quality: ' + (saved.quality || 'Best') + (playing && playing.label !== saved.quality ? ' (' + playing.label + ')' : ''), c.favourite ? 'Remove favourite' : 'Add favourite']
        .map((label, i) => {
          const b = h('div', 'button' + (i === button ? ' on' : ''), label);
          b.addEventListener('click', () => { button = i; press(); });
          return b;
        }));
  };

  const show = () => {
    overlay.classList.remove('hidden');
    clearTimeout(hide);
    if (attempt < order.length) hide = window.setTimeout(() => { overlay.classList.add('hidden'); message.classList.add('hidden'); }, barMs);
  };

  const press = () => {
    const c = channel();
    if (button === 0) {
      // Best, then each version the channel has.
      const labels = [''].concat(c.qualities.map(q => q.label));
      save({quality: labels[(labels.indexOf(saved.quality) + 1) % labels.length]});
      tune();
    } else {
      toggleFavourite(library, c).then(() => { if (!closed) draw(); }).catch(error => { fill(message, error.message); message.classList.remove('hidden'); });
    }
  };

  const zap = (by: number) => {
    index = (index + by + list.length) % list.length;
    button = 0;
    tune();
  };

  const stop = () => {
    turn++;
    clearTimeout(watchdog);
    clearTimeout(hide);
    player.stop();
    screenSaver(true);
  };

  const unmark = () => {
    document.body.classList.remove('playing');
    document.documentElement.classList.remove('playing');
  };

  const leave = () => {
    stop();
    unmark();
    document.removeEventListener('visibilitychange', onVisibility);
    closed = true;
    back(index);
  };

  // Home and source switching hide the app: release the decoder, then resume.
  const onVisibility = () => {
    if (document.hidden) stop();
    else { screenSaver(false); tune(); }
  };
  document.addEventListener('visibilitychange', onVisibility);

  document.body.classList.add('playing');
  document.documentElement.classList.add('playing');
  screenSaver(false);
  tune();

  return {
    el,
    key(code) {
      if (code === Key.Up || code === Key.ChannelUp || code === Key.PageUp) zap(-1);
      else if (code === Key.Down || code === Key.ChannelDown || code === Key.PageDown) zap(1);
      else if (code === Key.Enter) { /* on release */ }
      else if (code === Key.Left || code === Key.Right) {
        if (visible()) { button = code === Key.Left ? 0 : 1; draw(); }
        show();
      } else if (isBack(code)) {
        if (visible() && attempt < order.length) { overlay.classList.add('hidden'); message.classList.add('hidden'); clearTimeout(hide); }
        else leave();
      } else return false;
      return true;
    },
    keyUp(code) {
      if (code !== Key.Enter) return;
      if (attempt >= order.length) tune();
      else if (!visible()) { draw(); show(); }
      else { press(); show(); }
    },
    close() {
      closed = true;
      stop();
      unmark();
      document.removeEventListener('visibilitychange', onVisibility);
    },
  };
}
