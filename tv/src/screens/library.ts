// Movies and Series: categories on the left, posters on the right.
import type {Kind, OnDemand, Resume, Titles} from '../api';
import {api} from '../app';
import {library as openLibrary} from '../data';
import {exitApp, isBack, Key} from '../platform';
import {header} from '../tabs';
import {h, List, type Screen} from '../ui';
import {detailScreen} from './detail';
import {columns, pageSize, Posters} from './posters';

interface Shelf { type: 'search' | 'watching' | 'all' | 'newest' | 'category'; label: string; count?: number; name?: string }

const restMs = 300; // before fetching the category the remote rests on

export function libraryScreen(kind: Kind): Screen {
  const what = kind === 'movie' ? 'films' : 'series';
  const top = header(kind === 'movie' ? 'movies' : 'series', () => show());
  const status = h('p', 'status', 'Loading ' + what + '…');
  const search = h('input', 'search hidden');
  search.type = 'search';
  search.placeholder = 'Search ' + what;
  search.setAttribute('aria-label', 'Search ' + what);

  let base = '';
  let column: 'shelves' | 'posters' = 'posters';
  let closed = false, pressed = false, rest = 0, query = '';
  let watching: Resume[] = [];
  let child: Screen | undefined;

  const shelves = new List<Shelf>(11, s => h('div', 'group', h('span', '', s.label), h('small', '', s.count === undefined ? '' : String(s.count))));
  const posters = new Posters(message => { status.textContent = message; }, () => { column = 'posters'; show(); open(); });

  const show = () => {
    const away = top.focused || document.activeElement === search;
    shelves.focus(!away && column === 'shelves');
    posters.focus(!away && column === 'posters');
  };

  const listing = (params: string) => (offset: number) => api<Titles>(base + (kind === 'movie' ? '/movies' : '/series') + '?offset=' + offset + '&limit=' + pageSize + params);

  const openShelf = () => {
    const s = shelves.item;
    if (!s) return;
    status.textContent = '';
    if (s.type === 'watching') posters.set(watching, 'Nothing to carry on with');
    else if (s.type === 'search') {
      if (query) posters.load(listing('&q=' + encodeURIComponent(query)), 'Nothing matches “' + query + '”');
      else posters.set([], 'Press OK to search');
    } else posters.load(listing(s.type === 'newest' ? '&sort=newest' : s.type === 'category' ? '&category=' + encodeURIComponent(s.name!) : ''));
  };

  const soon = () => { clearTimeout(rest); rest = window.setTimeout(openShelf, restMs); };

  const load = () => {
    status.textContent = 'Loading ' + what + '…';
    openLibrary().then(found => {
      if (closed) return;
      if (!found) { status.textContent = 'No playlists yet. Add one in CINR under Live TV, then press OK.'; return; }
      top.title(found.playlist.name);
      base = '/api/tv/playlists/' + found.playlist.id;
      return Promise.all([api<OnDemand>(base + '/library'), api<Resume[]>(base + '/watching')]).then(([offer, resume]) => {
        if (closed) return;
        const mine = kind === 'movie' ? offer.movies : offer.series;
        watching = resume.filter(r => r.kind === kind);
        if (!mine.total) {
          status.textContent = 'This playlist has no ' + what + '.';
          top.focus();
          show();
          return;
        }
        const list: Shelf[] = [{type: 'search', label: 'Search'}];
        if (watching.length) list.push({type: 'watching', label: 'Continue watching', count: watching.length});
        list.push({type: 'all', label: 'All', count: mine.total}, {type: 'newest', label: 'Recently added'});
        for (const c of mine.categories) list.push({type: 'category', label: c.name || 'Other', name: c.name, count: c.count});
        status.textContent = '';
        shelves.set(list, 1);
        openShelf();
        show();
      });
    }).catch(error => {
      if (!closed && error.status !== 401) status.textContent = error.message + '. Press OK to try again.';
    });
  };

  const hideSearch = () => {
    search.classList.add('hidden');
    search.blur();
    el.classList.remove('searching');
  };

  const startSearch = () => {
    search.classList.remove('hidden');
    el.classList.add('searching');
    search.value = query;
    search.focus();
    show();
  };

  const runSearch = () => {
    query = search.value.trim();
    hideSearch();
    column = query ? 'posters' : 'shelves';
    openShelf();
    show();
  };

  const open = () => {
    const card = posters.item;
    if (!card) return;
    const playlist = Number(base.split('/').pop());
    child = detailScreen(playlist, kind, card.id, playing => el.classList.toggle('playing', playing), () => {
      el.removeChild(child!.el);
      child = undefined;
      // What was watched may have changed.
      api<Resume[]>(base + '/watching').then(resume => {
        if (closed || child) return;
        watching = resume.filter(r => r.kind === kind);
        if (shelves.item?.type === 'watching') posters.set(watching, 'Nothing to carry on with');
        show();
      }).catch(() => {});
    });
    el.appendChild(child.el);
  };

  const el = h('section', 'vod', top.el, status, h('div', 'columns', shelves.el, h('div', 'right', search, posters.el)));
  shelves.el.addEventListener('click', () => { column = 'shelves'; show(); openShelf(); if (shelves.item?.type === 'search') startSearch(); });
  const ticker = window.setInterval(() => top.tick(), 30000);
  load();

  return {
    el,
    key(code, event) {
      if (child) return child.key(code, event);
      if (document.activeElement === search) {
        if (code === Key.Enter || code === Key.ImeDone) runSearch();
        else if (code === Key.ImeCancel || code === Key.Down || isBack(code)) { hideSearch(); column = 'shelves'; show(); }
        else return false;
        return true;
      }
      if (top.focused) {
        if (!shelves.item && (code === Key.Down || isBack(code))) { if (isBack(code)) exitApp(); return true; }
        return top.key(code);
      }
      if (!shelves.item) {
        if (code === Key.Enter) load();
        else if (code === Key.Up || isBack(code)) top.focus();
        return true;
      }
      if (column === 'shelves') {
        if (code === Key.Up && shelves.index === 0) top.focus();
        else if (code === Key.Up) { shelves.move(-1); soon(); }
        else if (code === Key.Down) { shelves.move(1); soon(); }
        else if (code === Key.ChannelUp || code === Key.PageUp) { shelves.move(-10); soon(); }
        else if (code === Key.ChannelDown || code === Key.PageDown) { shelves.move(10); soon(); }
        else if (code === Key.Right) { if (posters.total) column = 'posters'; }
        else if (code === Key.Enter) pressed = true;
        else if (isBack(code)) top.focus();
        else return false;
      } else {
        const at = posters.index;
        if (code === Key.Left) { if (at % columns === 0) column = 'shelves'; else posters.select(at - 1); }
        else if (code === Key.Right) { if (at % columns < columns - 1) posters.select(at + 1); }
        else if (code === Key.Up) { if (at < columns) top.focus(); else posters.select(at - columns); }
        else if (code === Key.Down) { if (Math.floor(at / columns) < Math.floor((posters.total - 1) / columns)) posters.select(at + columns); }
        else if (code === Key.ChannelUp || code === Key.PageUp) posters.select(at - columns * 2);
        else if (code === Key.ChannelDown || code === Key.PageDown) posters.select(at + columns * 2);
        else if (code === Key.Enter) pressed = true;
        else if (isBack(code)) column = 'shelves';
        else return false;
      }
      show();
      return true;
    },
    keyUp(code) {
      if (child) return child.keyUp?.(code);
      if (code !== Key.Enter || !pressed) return;
      pressed = false;
      if (column === 'posters') open();
      else if (shelves.item?.type === 'search') startSearch();
      else if (posters.total) { column = 'posters'; show(); }
    },
    close() {
      closed = true;
      clearInterval(ticker);
      clearTimeout(rest);
      child?.close?.();
    },
  };
}
