// The open playlist, its channels and its guide, kept while moving between tabs.
import type {Category, Channel, Config, Playlist, Programme} from './api';
import {api, saved} from './app';

export type Guide = Record<string, Programme[]>;

export interface Library {
  playlists: Playlist[];
  playlist: Playlist;
  channels: Channel[];
  guide: Guide;
  guideAt: number;
}

const keepMs = 10 * 60 * 1000;
const guideMs = 30 * 60 * 1000;
let cache: {key: string; at: number; request: Promise<Library | null>} | undefined;

/** The group last looked at under Live TV; the guide shows the same one. */
export const place = {group: '', kind: 'all'};

const key = () => [saved.server, saved.token, saved.playlist].join(' ');

export function forget() { cache = undefined; }

function load(): Promise<Library | null> {
  return api<Config>('/api/tv/config').then(config => {
    const playlist = config.playlists.filter(p => p.id === saved.playlist)[0] || config.playlists[0];
    if (!playlist) return null;
    const base = '/api/tv/playlists/' + playlist.id;
    return Promise.all([api<Channel[]>(base + '/channels'), api<Category[]>(base + '/categories')]).then(([channels, categories]) => {
      const hidden = new Set(categories.filter(c => c.hidden).map(c => c.name));
      return {playlists: config.playlists, playlist, channels: channels.filter(c => !hidden.has(c.category)), guide: {}, guideAt: 0};
    });
  });
}

/** Resolves to null when the account has no playlist yet. */
export function library(): Promise<Library | null> {
  if (cache && cache.key === key() && Date.now() - cache.at < keepMs) return cache.request;
  const mine = {key: key(), at: Date.now(), request: load()};
  cache = mine;
  // A failure or an empty account is asked again next time.
  mine.request.then(found => { if (!found && cache === mine) cache = undefined; }, () => { if (cache === mine) cache = undefined; });
  return mine.request;
}

/** Fetches the guide when it is old. Resolves to true when it changed. */
export function loadGuide(open: Library): Promise<boolean> {
  if (!open.playlist.has_guide || Date.now() - open.guideAt < guideMs) return Promise.resolve(false);
  open.guideAt = Date.now();
  return api<Guide>('/api/tv/playlists/' + open.playlist.id + '/guide?hours=12').then(guide => {
    open.guide = guide;
    return true;
  }).catch(() => {
    open.guideAt = 0;
    return false; // channels still play without it
  });
}
