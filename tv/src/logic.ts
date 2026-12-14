// Decisions with no screen attached, so they can be tested on their own.
import type {Channel, Programme, Quality} from './api';

/** Turns what someone typed with a remote into a server address, or ''. */
export function serverAddress(typed: string): string {
  let value = typed.trim().replace(/\s+/g, '');
  if (!value) return '';
  if (!/^[a-z]+:\/\//i.test(value)) value = 'http://' + value;
  const match = /^(https?):\/\/([^/?#@]+)(\/[^?#]*)?$/i.exec(value);
  if (!match) return '';
  return (match[1].toLowerCase() + '://' + match[2] + (match[3] || '')).replace(/\/+$/, '');
}

/**
 * The order to try a channel's versions in. The server lists them best first.
 * A preferred version goes first, then the lower ones, then the higher ones.
 */
export function playOrder(qualities: Quality[], preferred: string): Quality[] {
  const usable = qualities.filter(q => q.url);
  const at = usable.map(q => q.label).indexOf(preferred);
  return at < 0 ? usable : usable.slice(at).concat(usable.slice(0, at).reverse());
}

/** What is on at a moment, and everything after it. */
export function schedule(programmes: Programme[] | undefined, now: number): {now?: Programme; later: Programme[]} {
  const left = (programmes || []).filter(p => p.stop > now).sort((a, b) => a.start - b.start);
  const current = left[0] && left[0].start <= now ? left[0] : undefined;
  return {now: current, later: current ? left.slice(1) : left};
}

export interface Group { name: string; kind: 'favourites' | 'all' | 'category'; channels: Channel[] }

/** The left-hand list: favourites, everything, then the playlist's categories. */
export function groups(channels: Channel[]): Group[] {
  const out: Group[] = [];
  const favourites = channels.filter(c => c.favourite);
  if (favourites.length) out.push({name: 'Favourites', kind: 'favourites', channels: favourites});
  out.push({name: 'All channels', kind: 'all', channels});
  const byName = new Map<string, Group>();
  for (const channel of channels) {
    const name = channel.category || 'Other';
    let group = byName.get(name);
    if (!group) {
      group = {name, kind: 'category', channels: []};
      byName.set(name, group);
      out.push(group);
    }
    group.channels.push(channel);
  }
  return out;
}

export const progress = (p: Programme, now: number) => Math.max(0, Math.min(1, (now - p.start) / Math.max(1, p.stop - p.start)));

export function clock(seconds: number): string {
  const d = new Date(seconds * 1000);
  return ('0' + d.getHours()).slice(-2) + ':' + ('0' + d.getMinutes()).slice(-2);
}

/** A running time: 4:05 or 1:32:00. */
export function length(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  const pad = (n: number) => ('0' + n).slice(-2);
  const hours = Math.floor(s / 3600), minutes = Math.floor(s / 60) % 60;
  return (hours ? hours + ':' + pad(minutes) : String(minutes)) + ':' + pad(s % 60);
}
