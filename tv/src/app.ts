// What screens share: where the server is, the TV's token and how to move on.
import {request, ApiError} from './api';
import type {Screen} from './ui';

export interface Saved { server: string; token: string; playlist: number; quality: string }

const storageKey = 'cinr-tv';

function load(): Saved {
  const blank: Saved = {server: '', token: '', playlist: 0, quality: ''};
  try { return Object.assign(blank, JSON.parse(localStorage.getItem(storageKey) || '{}')); } catch (_) { return blank; }
}

export const saved = load();

export function save(change: Partial<Saved>) {
  Object.assign(saved, change);
  try { localStorage.setItem(storageKey, JSON.stringify(saved)); } catch (_) { /* kept until the app closes */ }
}

export type Tab = 'live' | 'guide' | 'movies' | 'series';

let current: Screen | undefined;
let routes: {server(message?: string): Screen; pair(): Screen; tab(name: Tab): Screen};

export const go = {
  to(screen: Screen) {
    current?.close?.();
    current = screen;
    const root = document.getElementById('screen')!;
    root.textContent = '';
    root.appendChild(screen.el);
  },
  server(message?: string) { go.to(routes.server(message)); },
  pair() { go.to(routes.pair()); },
  tab(name: Tab) { go.to(routes.tab(name)); },
  live() { go.tab('live'); },
  /** Where to start: whatever is still missing comes first. */
  start() {
    if (!saved.server) go.server();
    else if (!saved.token) go.pair();
    else go.live();
  },
};

export function setRoutes(r: typeof routes) { routes = r; }
export const screen = () => current;

/** A request as this paired TV. A token the server no longer knows goes back to pairing. */
export function api<T>(path: string, body?: unknown, method?: string): Promise<T> {
  return request<T>(saved.server, path, {token: saved.token, body, method}).catch((error: ApiError) => {
    if (error.status === 401) {
      save({token: ''});
      go.pair();
    }
    throw error;
  });
}
