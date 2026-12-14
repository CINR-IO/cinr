// The TV guide: channels down the side, time across the top.
import type {Channel, Programme} from '../api';
import {library as openLibrary, loadGuide, place, type Library} from '../data';
import {clock, groups, type Group} from '../logic';
import {isBack, Key} from '../platform';
import {header} from '../tabs';
import {fill, h, type Screen} from '../ui';
import {logo, nowSeconds, programmes} from './live';
import {playerScreen} from './player';

const rows = 7;
const span = 3 * 3600; // on screen
const reach = 12 * 3600; // as far ahead as the guide is fetched
const half = 1800;
export const timelineWidth = 1432;

const halfHour = (t: number) => Math.floor(t / half) * half;

/** The programme showing at a time. */
export const at = (list: Programme[] | undefined, time: number) => (list || []).filter(p => p.start <= time && p.stop > time)[0];

/** The time to move to for the programme after or before the one at a time. */
export function step(list: Programme[] | undefined, time: number, by: 1 | -1, now: number): number {
  const here = at(list, time);
  if (by > 0) {
    let next = here ? here.stop : time + half;
    if (!here) {
      const later = (list || []).filter(p => p.start > time).sort((a, b) => a.start - b.start)[0];
      if (later) next = later.start;
    }
    return Math.min(next, now + reach - 60);
  }
  const before = (here ? here.start : time) - 1;
  const earlier = at(list, before);
  return Math.max(now, earlier ? earlier.start : before - half + 1);
}

export function guideScreen(): Screen {
  const top = header('guide', () => draw());
  const status = h('p', 'status', 'Loading the guide…');
  const about = h('div', 'guide-about');
  const times = h('div', 'times');
  const grid = h('div', 'grid');
  const page = h('div', 'page', about, times, grid);
  let library: Library | undefined;
  let group: Group | undefined;
  let row = 0, first = 0, cursor = nowSeconds(), from = halfHour(cursor);
  let closed = false, pressed = false;
  let child: Screen | undefined;

  const x = (t: number) => Math.round((Math.max(from, Math.min(from + span, t)) - from) / span * timelineWidth);

  const describe = (c: Channel) => {
    const p = at(programmes(library!, c), cursor);
    const day = p && new Date(p.start * 1000).getDate() !== new Date().getDate() ? 'Tomorrow  ' : '';
    fill(about,
      h('h2', '', p ? p.title : c.name),
      h('p', 'when', p ? day + clock(p.start) + ' – ' + clock(p.stop) + '   ' + c.name : 'No guide for this time'),
      p && p.description ? h('p', 'about', p.description) : null);
  };

  const draw = () => {
    if (!library || !group) return;
    const now = nowSeconds();
    fill(times,
      h('span', 'group-name', group.name),
      ...[0, 1, 2, 3, 4, 5].map(i => {
        const label = h('span', 'time', clock(from + i * half));
        label.style.left = 360 + x(from + i * half) + 'px';
        return label;
      }));
    fill(grid, ...group.channels.slice(first, first + rows).map((c, i) => {
      const index = first + i, selected = index === row && !top.focused;
      const list = programmes(library!, c);
      const line = h('div', 'line');
      const shown = (list || []).filter(p => p.stop > from && p.start < from + span);
      for (const p of shown) {
        const cell = h('div', 'show' + (selected && p === at(list, cursor) ? ' on' : ''), h('span', '', p.title));
        cell.style.left = x(p.start) + 'px';
        cell.style.width = Math.max(4, x(p.stop) - x(p.start) - 4) + 'px';
        line.appendChild(cell);
      }
      if (!shown.length) line.appendChild(h('div', 'show none', h('span', '', 'No guide')));
      if (selected && !at(list, cursor)) {
        const gap = h('div', 'show on', h('span', '', 'No guide'));
        gap.style.left = x(cursor) + 'px';
        gap.style.width = Math.min(timelineWidth - x(cursor), x(cursor + half) - x(cursor)) + 'px';
        line.appendChild(gap);
      }
      if (now > from && now < from + span) {
        const marker = h('i', 'now-line');
        marker.style.left = x(now) + 'px';
        line.appendChild(marker);
      }
      const name = h('div', 'who' + (index === row ? ' here' : ''), logo(c), h('strong', '', c.name));
      return h('div', 'guide-row', name, line);
    }));
    const c = group.channels[row];
    if (c) describe(c);
  };

  /** Keeps the chosen time on screen. */
  const scroll = () => {
    if (cursor < from) from = halfHour(cursor);
    while (cursor >= from + span - half / 2) from += half;
  };

  const select = (to: number) => {
    if (!group) return;
    row = Math.max(0, Math.min(group.channels.length - 1, to));
    if (row < first) first = row;
    if (row >= first + rows) first = row - rows + 1;
    draw();
  };

  const load = () => {
    status.textContent = 'Loading the guide…';
    openLibrary().then(found => {
      if (closed) return;
      if (!found || !found.channels.length) {
        status.textContent = 'There are no channels to show a guide for.';
        return;
      }
      library = found;
      top.title(found.playlist.name);
      const all = groups(found.channels);
      group = all.filter(g => g.name === place.group && g.kind === place.kind)[0] || all.filter(g => g.kind === 'all')[0];
      status.textContent = found.playlist.has_guide ? '' : 'This playlist has no TV guide. Add a guide address for it in CINR under Live TV.';
      draw();
      return loadGuide(found).then(() => { if (!closed) draw(); });
    }).catch(error => {
      if (!closed && error.status !== 401) status.textContent = error.message + '. Press OK to try again.';
    });
  };

  const play = () => {
    if (!library || !group) return;
    child = playerScreen(library, row, group, index => {
      el.removeChild(child!.el);
      child = undefined;
      el.classList.remove('playing');
      select(index);
    });
    el.classList.add('playing');
    el.appendChild(child.el);
  };

  const el = h('section', 'guide', top.el, status, page);
  const ticker = window.setInterval(() => {
    top.tick();
    if (child || !library) return;
    const now = nowSeconds();
    if (cursor < now) { cursor = now; scroll(); }
    if (halfHour(now) > from) from = halfHour(now);
    loadGuide(library).then(() => { if (!closed && !child) draw(); });
    draw();
  }, 30000);
  load();

  return {
    el,
    key(code, event) {
      if (child) return child.key(code, event);
      if (top.focused) return top.key(code);
      if (!library || !group) {
        if (code === Key.Enter) load();
        else if (code === Key.Up || isBack(code)) { top.focus(); draw(); }
        return true;
      }
      const c = group.channels[row];
      if (code === Key.Up && row === 0) { top.focus(); draw(); }
      else if (code === Key.Up) select(row - 1);
      else if (code === Key.Down) select(row + 1);
      else if (code === Key.ChannelUp || code === Key.PageUp) select(row - rows);
      else if (code === Key.ChannelDown || code === Key.PageDown) select(row + rows);
      else if (code === Key.Left || code === Key.Right) {
        cursor = step(programmes(library, c), cursor, code === Key.Left ? -1 : 1, nowSeconds());
        scroll();
        draw();
      } else if (code === Key.Enter) pressed = true;
      else if (isBack(code)) { top.focus(); draw(); }
      else return false;
      return true;
    },
    keyUp(code) {
      if (child) return child.keyUp?.(code);
      if (code === Key.Enter && pressed) { pressed = false; play(); }
    },
    close() {
      closed = true;
      clearInterval(ticker);
      child?.close?.();
    },
  };
}
