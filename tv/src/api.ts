// The CINR server's TV API. XMLHttpRequest, because Chromium 63 cannot cancel
// or time out a fetch.

export interface Playlist { id: number; name: string; channels: number; has_guide: boolean; movies: number; series: number }
export interface Title { id: string; name: string; category: string; poster?: string; year?: string; rating?: string }
export interface Titles { total: number; items: Title[] }
export interface Shelf { name: string; count: number }
export interface OnDemand { movies: {total: number; categories: Shelf[]}; series: {total: number; categories: Shelf[]} }
export type Kind = 'movie' | 'series';
export interface Resume extends Title { kind: Kind; episode?: string; position: number; duration: number }
export interface Film extends Title { plot?: string; genre?: string; duration?: number; url: string; position?: number }
export interface Episode {
  id: string; name?: string; season: number; number: number; plot?: string;
  duration?: number; url: string; position?: number; watched?: boolean;
}
export interface Show extends Title { plot?: string; genre?: string; episodes: Episode[]; next?: string }
export interface Quality { label: string; url?: string }
export interface Programme { start: number; stop: number; title: string; description?: string }
export interface Channel {
  key: string; name: string; category: string; logo?: string; guide_id?: string;
  favourite: boolean; number?: number; qualities: Quality[];
}
export interface Category { name: string; channels: number; hidden: boolean }
export interface Config { account: string; device: {id: number; name: string}; playlists: Playlist[] }
export interface Code {
  device_code: string; user_code: string; verification_uri: string;
  verification_uri_complete: string; expires_in: number; interval: number;
}

export class ApiError extends Error {
  constructor(public status: number, message: string) { super(message); }
}

export function request<T>(server: string, path: string, options: {method?: string; token?: string; body?: unknown; timeout?: number} = {}): Promise<T> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open(options.method || (options.body === undefined ? 'GET' : 'POST'), server + path);
    xhr.timeout = options.timeout || 20000;
    if (options.token) xhr.setRequestHeader('Authorization', 'Bearer ' + options.token);
    if (options.body !== undefined) xhr.setRequestHeader('Content-Type', 'application/json');
    xhr.onload = () => {
      const text = xhr.responseText;
      let data: any = text;
      try { data = text ? JSON.parse(text) : null; } catch (_) { /* plain text */ }
      if (xhr.status >= 200 && xhr.status < 300) return resolve(data as T);
      reject(new ApiError(xhr.status, (data && data.error) || String(data || 'Request failed').trim().slice(0, 200)));
    };
    xhr.onerror = xhr.ontimeout = () => reject(new ApiError(0, 'CINR did not answer'));
    xhr.send(options.body === undefined ? null : JSON.stringify(options.body));
  });
}
