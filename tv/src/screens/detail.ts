// One film or series: what it is, and where to start.
import type {Episode, Film, Kind, Show} from '../api';
import {api} from '../app';
import {length} from '../logic';
import {isBack, Key} from '../platform';
import {fill, h, List, type Screen} from '../ui';
import {art} from './posters';
import {videoScreen, type Playable} from './video';

export const episodeCode = (e: Episode) => 'S' + e.season + ' E' + e.number;

export function detailScreen(playlist: number, kind: Kind, id: string, playing: (on: boolean) => void, back: () => void): Screen {
  const base = '/api/tv/playlists/' + playlist;
  const poster = h('div', 'poster');
  const title = h('h2', '', '');
  const facts = h('p', 'facts', '');
  const plot = h('p', 'about', 'Loading…');
  const buttons = h('div', 'actions');
  const seasons = h('div', 'seasons');
  const episodes = new List<Episode>(4, e => h('div', 'episode',
    h('span', 'number', String(e.number)),
    h('span', 'names',
      h('strong', '', e.name || 'Episode ' + e.number),
      h('small', '', [e.duration ? length(e.duration) : '', e.watched ? 'Watched' : e.position ? 'Carry on from ' + length(e.position) : ''].filter(Boolean).join('   ')))), 'No episodes');

  let film: Film | undefined, show: Show | undefined;
  let season = 0, button = 0, zone: 'buttons' | 'seasons' | 'episodes' = 'buttons';
  let closed = false, pressed = false;
  let child: Screen | undefined;

  const seasonList = () => (show ? show.episodes.map(e => e.season).filter((s, i, all) => all.indexOf(s) === i) : []);

  const choices = (): {label: string; from: number}[] => {
    if (!film) return [];
    return film.position ? [{label: 'Carry on from ' + length(film.position), from: film.position}, {label: 'Start over', from: 0}] : [{label: 'Play', from: 0}];
  };

  const draw = () => {
    fill(buttons, ...choices().map((c, i) => {
      const b = h('div', 'button' + (i === button ? ' on' : ''), c.label);
      b.addEventListener('click', () => { button = i; start(); });
      return b;
    }));
    fill(seasons, ...seasonList().map(s => {
      const chip = h('div', 'button' + (s === season ? (zone === 'seasons' ? ' on' : ' here') : ''), 'Season ' + s);
      chip.addEventListener('click', () => choose(s));
      return chip;
    }));
    episodes.focus(zone === 'episodes');
  };

  const choose = (s: number, episode?: string) => {
    season = s;
    const list = show!.episodes.filter(e => e.season === s);
    episodes.set(list, Math.max(0, list.map(e => e.id).indexOf(episode || '')));
    draw();
  };

  const load = () => {
    plot.textContent = 'Loading…';
    return api<Film & Show>(base + (kind === 'movie' ? '/movies/' : '/series/') + encodeURIComponent(id)).then(found => {
      if (closed) return;
      if (kind === 'movie') film = found; else show = found;
      title.textContent = found.name;
      fill(poster, art(found));
      facts.textContent = [found.year, film && film.duration ? length(film.duration) : '', found.genre, found.rating ? '★ ' + found.rating : ''].filter(Boolean).join('   ');
      plot.textContent = found.plot || '';
      if (show) {
        const next = show.episodes.filter(e => e.id === show!.next)[0] || show.episodes[0];
        zone = 'episodes';
        if (next) choose(next.season, next.id); else episodes.set([]);
      }
      button = 0;
      draw();
    }).catch(error => {
      if (!closed && error.status !== 401) plot.textContent = error.message + '. Press OK to try again.';
    });
  };

  const play = (queue: Playable[], index: number) => {
    child = videoScreen(playlist, queue, index, () => {
      el.removeChild(child!.el);
      child = undefined;
      el.classList.remove('playing');
      playing(false);
      load();
    });
    el.classList.add('playing');
    playing(true);
    el.appendChild(child.el);
  };

  const start = () => {
    if (film) {
      const choice = choices()[button];
      play([{kind, item: id, episode: '', name: film.name, url: film.url, from: choice.from, duration: film.duration || 0}], 0);
    } else if (show && episodes.item) {
      const chosen = episodes.item;
      // The whole series, so that the next episode can follow.
      play(show.episodes.map(e => ({
        kind, item: id, episode: e.id, name: show!.name, subtitle: episodeCode(e) + (e.name ? '  ' + e.name : ''),
        url: e.url, from: e.position || 0, duration: e.duration || 0,
      })), show.episodes.indexOf(chosen));
    }
  };

  const el = h('section', 'detail',
    poster,
    h('div', 'what', title, facts, plot, buttons, seasons, kind === 'series' ? episodes.el : null));
  episodes.el.addEventListener('click', () => { zone = 'episodes'; draw(); start(); });
  load();

  return {
    el,
    key(code, event) {
      if (child) return child.key(code, event);
      if (isBack(code)) { closed = true; back(); return true; }
      if (!film && !show) {
        if (code === Key.Enter) load();
        return true;
      }
      if (code === Key.Enter) pressed = true;
      else if (film) {
        if (code === Key.Left || code === Key.Right) { button = Math.max(0, Math.min(choices().length - 1, button + (code === Key.Left ? -1 : 1))); draw(); }
      } else if (zone === 'episodes') {
        if (code === Key.Up && episodes.index <= 0) zone = 'seasons';
        else if (code === Key.Up) episodes.move(-1);
        else if (code === Key.Down) episodes.move(1);
        else if (code === Key.ChannelUp || code === Key.PageUp) episodes.move(-4);
        else if (code === Key.ChannelDown || code === Key.PageDown) episodes.move(4);
        draw();
      } else {
        const all = seasonList(), i = all.indexOf(season);
        if (code === Key.Left && i > 0) choose(all[i - 1]);
        else if (code === Key.Right && i < all.length - 1) choose(all[i + 1]);
        else if (code === Key.Down) zone = 'episodes';
        draw();
      }
      return true;
    },
    keyUp(code) {
      if (child) return child.keyUp?.(code);
      if (code !== Key.Enter || !pressed) return;
      pressed = false;
      if (zone === 'seasons') { zone = 'episodes'; draw(); } else start();
    },
    close() {
      closed = true;
      child?.close?.();
    },
  };
}
