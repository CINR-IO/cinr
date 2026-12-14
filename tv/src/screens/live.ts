// Channels: categories on the left, channels in the middle, the guide on the right.
import type {Channel, Programme} from '../api';
import {api, go, save} from '../app';
import {forget, library as openLibrary, loadGuide, place, type Library} from '../data';
import {clock, groups, progress, schedule, type Group} from '../logic';
import {exitApp, isBack, Key} from '../platform';
import {header} from '../tabs';
import {fill, h, List, type Screen} from '../ui';
import {playerScreen} from './player';

export type {Library};

const holdMs = 650;

export const nowSeconds = () => Math.floor(Date.now() / 1000);
export const programmes = (library: Library, c: Channel) => library.guide[c.guide_id || ''];

export function logo(c: Channel): HTMLElement {
  const box = h('span', 'logo', c.name.charAt(0).toUpperCase());
  if (c.logo) {
    const img = h('img');
    img.alt = '';
    img.onload = () => { fill(box, img); };
    img.src = c.logo;
  }
  return box;
}

export function bar(p: Programme): HTMLElement {
  const done = h('i');
  done.style.width = Math.round(progress(p, nowSeconds()) * 100) + '%';
  return h('span', 'progress', done);
}

export function toggleFavourite(library: Library, c: Channel): Promise<void> {
  const favourite = !c.favourite;
  return api('/api/tv/playlists/' + library.playlist.id + '/channels/' + encodeURIComponent(c.key), {favourite}).then(() => { c.favourite = favourite; });
}

export function liveScreen(): Screen {
  const top = header('live', () => showColumn());
  const status = h('p', 'status', 'Loading channels…');
  const details = h('aside', 'details');
  let library: Library | undefined;
  let column: 'groups' | 'channels' = 'channels';
  let closed = false, pressed = 0;
  let menu: List<{label: string; run(): void}> | undefined;
  let child: Screen | undefined;

  const groupList = new List<Group | 'settings'>(11, g => g === 'settings'
    ? h('div', 'group', h('span', '', 'Settings'))
    : h('div', 'group', h('span', '', g.name), h('small', '', String(g.channels.length))));

  const channelList = new List<Channel>(8, c => {
    const s = library && schedule(programmes(library, c), nowSeconds());
    return h('div', 'channel',
      h('span', 'number', c.number ? String(c.number) : ''),
      logo(c),
      h('span', 'names', h('strong', '', (c.favourite ? '★ ' : '') + c.name), h('small', '', s && s.now ? s.now.title : '')),
      s && s.now ? bar(s.now) : null);
  }, 'No channels here');

  const showDetails = () => {
    const c = channelList.item;
    if (!library || !c) return fill(details);
    const s = schedule(programmes(library, c), nowSeconds());
    fill(details,
      h('h2', '', c.name),
      h('p', 'versions', c.qualities.map(q => q.label).join('  ')),
      s.now ? h('div', 'now', h('p', 'when', clock(s.now.start) + ' – ' + clock(s.now.stop)), h('h3', '', s.now.title), bar(s.now), h('p', 'about', s.now.description || '')) : h('p', 'about', 'No guide for this channel'),
      ...s.later.slice(0, 6).map(p => h('p', 'later', h('span', '', clock(p.start)), p.title)),
      h('p', 'hint', 'Hold OK to add or remove a favourite'));
  };

  const showColumn = () => {
    groupList.focus(!top.focused && column === 'groups');
    channelList.focus(!top.focused && column === 'channels');
  };

  const toTabs = () => { top.focus(); showColumn(); };

  const openGroup = () => {
    const g = groupList.item;
    if (g && g !== 'settings') {
      channelList.set(g.channels);
      place.group = g.name;
      place.kind = g.kind;
    }
    showDetails();
  };

  /** Rebuilds the lists, staying on the same group and channel. */
  const refresh = () => {
    if (!library) return;
    const group = groupList.item || (place.group ? {name: place.group, kind: place.kind, channels: []} as Group : undefined), key = channelList.item?.key;
    const all: (Group | 'settings')[] = [...groups(library.channels), 'settings'];
    let at = all.findIndex(g => g !== 'settings' && group !== 'settings' && group !== undefined && g.name === group.name && g.kind === group.kind);
    if (at < 0) at = all.findIndex(g => g !== 'settings' && g.kind === 'all');
    groupList.set(all, at);
    const chosen = all[at] as Group;
    place.group = chosen.name;
    place.kind = chosen.kind;
    channelList.set(chosen.channels, Math.max(0, chosen.channels.map(c => c.key).indexOf(key || '')));
    showColumn();
    showDetails();
  };

  const guide = () => {
    const open = library;
    if (!open) return;
    loadGuide(open).then(changed => {
      if (closed || !changed || library !== open) return;
      channelList.draw();
      showDetails();
    });
  };

  const load = () => {
    status.textContent = 'Loading channels…';
    openLibrary().then(found => {
      if (closed) return;
      if (!found) {
        status.textContent = 'No playlists yet. Add one in CINR under Live TV, then press OK.';
        return;
      }
      library = found;
      top.title(found.playlist.name);
      status.textContent = found.channels.length ? '' : found.playlist.movies || found.playlist.series ? 'This playlist has no live channels. Its films and series are under Movies and Series.' : 'This playlist has no channels to show.';
      refresh();
      guide();
    }).catch(error => {
      if (!closed && error.status !== 401) status.textContent = error.message + '. Press OK to try again.';
    });
  };

  const closeMenu = () => {
    menu?.el.parentElement?.removeChild(menu.el);
    menu = undefined;
  };

  const openMenu = () => {
    closeMenu();
    const items = (library?.playlists || []).map(p => ({
      label: (library && p.id === library.playlist.id ? '● ' : '') + p.name,
      run: () => { save({playlist: p.id}); forget(); place.group = ''; go.live(); },
    }));
    items.push(
      {label: 'Reload channels', run: () => { forget(); go.live(); }},
      {label: 'Change server', run: () => go.server()},
      {label: 'Unlink this TV', run: () => { api('/api/tv/session', undefined, 'DELETE').catch(() => {}).then(() => { forget(); save({token: '', playlist: 0}); go.pair(); }); }},
    );
    menu = new List<{label: string; run(): void}>(9, item => h('div', 'option', item.label));
    menu.el.classList.add('menu');
    menu.focus(true);
    menu.set(items);
    el.appendChild(menu.el);
  };

  const play = () => {
    const c = channelList.item;
    if (!library || !c) return;
    child = playerScreen(library, channelList.index, groupList.item as Group, at => {
      el.removeChild(child!.el);
      child = undefined;
      el.classList.remove('playing');
      refresh();
      channelList.select(at);
      showDetails();
    });
    el.classList.add('playing');
    el.appendChild(child.el);
  };

  const favourite = () => {
    const c = channelList.item;
    if (!library || !c) return;
    toggleFavourite(library, c).then(() => { if (!closed) refresh(); }).catch(error => { status.textContent = error.message; });
  };

  const el = h('section', 'live',
    top.el,
    status,
    h('div', 'columns', groupList.el, channelList.el, details));

  const ticker = window.setInterval(() => {
    top.tick();
    if (child || !library) return;
    guide();
    channelList.draw();
    showDetails();
  }, 30000);

  groupList.el.addEventListener('click', () => { column = 'groups'; showColumn(); if (groupList.item === 'settings') openMenu(); else openGroup(); });
  channelList.el.addEventListener('click', () => { column = 'channels'; showColumn(); showDetails(); });
  channelList.el.addEventListener('dblclick', play);
  load();

  return {
    el,
    key(code, event) {
      if (child) return child.key(code, event);
      if (menu) {
        if (code === Key.Up) menu.move(-1);
        else if (code === Key.Down) menu.move(1);
        else if (code === Key.Enter) { const item = menu.item; closeMenu(); item?.run(); }
        else if (isBack(code) || code === Key.Left) closeMenu();
        return true;
      }
      if (top.focused) return top.key(code);
      if (!library) {
        if (code === Key.Enter) load();
        else if (code === Key.Up) toTabs();
        else if (isBack(code)) exitApp();
        return true;
      }
      const list = column === 'groups' ? groupList : channelList;
      const step = code === Key.Up ? -1 : code === Key.Down ? 1 : code === Key.ChannelUp || code === Key.PageUp ? -8 : code === Key.ChannelDown || code === Key.PageDown ? 8 : 0;
      if (code === Key.Up && list.index <= 0) toTabs();
      else if (step) {
        list.move(step);
        if (column === 'groups') openGroup(); else showDetails();
      } else if (code === Key.Left) {
        column = 'groups';
        showColumn();
      } else if (code === Key.Right) {
        if (channelList.item) column = 'channels';
        showColumn();
      } else if (code === Key.Enter) {
        // Act on release, so that holding OK can mean something else.
        if (!pressed) pressed = Date.now();
      } else if (isBack(code)) {
        if (column === 'channels') { column = 'groups'; showColumn(); } else toTabs();
      } else return false;
      return true;
    },
    keyUp(code) {
      if (child) return child.keyUp?.(code);
      if (code !== Key.Enter || !pressed) return;
      const held = Date.now() - pressed >= holdMs;
      pressed = 0;
      if (column === 'groups') {
        if (groupList.item === 'settings') openMenu();
        else if (channelList.item) { column = 'channels'; showColumn(); }
      } else if (held) favourite();
      else play();
    },
    close() {
      closed = true;
      clearInterval(ticker);
      child?.close?.();
    },
  };
}
