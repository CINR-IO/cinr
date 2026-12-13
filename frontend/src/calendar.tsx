import React, {type CSSProperties} from 'react';
import {useLoad} from './api';
import {Art, Notice, hue} from './ui';

type Own = {id: number; name: string; poster: string; season: number; episode: number; episode_name: string; date: string};
type Connection = {id: number; app: string; name: string};
type Event = {title: string; subtitle?: string; date: string; have: boolean};
type Row = {key: string; day: string; time: number; title: string; detail: string; poster?: string; href?: string};

const pad = (n: number) => String(n).padStart(2, '0');
// The day a moment falls on where the viewer is.
const localDay = (d: Date) => `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
const code = (season: number, episode: number) => `S${pad(season)}E${pad(episode)}`;

/** Episodes and films from CINR, Sonarr and Radarr, a day at a time. */
export function Calendar({own, admin}: {own: boolean; admin: boolean}) {
  const now = new Date();
  const from = localDay(new Date(now.getTime() - 86_400_000)), to = localDay(new Date(now.getTime() + 28 * 86_400_000));
  const mine = useLoad<Own[]>(own ? `/api/calendar?start=${from}&end=${to}` : null);
  const connections = useLoad<Connection[]>(admin ? '/api/connections' : null);
  const sources = (connections.data ?? []).filter(c => c.app === 'sonarr' || c.app === 'radarr');
  const ids = sources.map(s => s.id).join(',');
  const theirs = useSources(ids, from, to);

  const rows: Row[] = [
    ...(mine.data ?? []).map(e => ({key: `own-${e.id}-${e.season}-${e.episode}`, day: e.date.slice(0, 10), time: 0, title: e.name, detail: `${code(e.season, e.episode)} ${e.episode_name}`, poster: e.poster, href: '#/series/' + e.id})),
    ...theirs.events.map((e, i) => {
      const when = new Date(e.date);
      // Film releases are dates, sent as midnight UTC.
      const dateOnly = e.date.slice(11, 19) === '00:00:00';
      const at = dateOnly ? '' : when.toLocaleTimeString(undefined, {hour: '2-digit', minute: '2-digit'});
      return {key: `app-${i}`, day: dateOnly ? e.date.slice(0, 10) : localDay(when), time: when.getTime(), title: e.title,
        detail: [e.subtitle, at, e.have ? 'on disk' : ''].filter(Boolean).join(', '), href: e.subtitle ? '#/series' : '#/movies'};
    }),
  ].sort((a, b) => a.day.localeCompare(b.day) || a.time - b.time);
  const days = [...new Set(rows.map(r => r.day))];
  const waiting = (own && !mine.data && !mine.error) || (admin && !connections.data && !connections.error) || theirs.loading;

  return <section>
    <div className="page-head"><h1>Calendar</h1></div>
    <Notice message={mine.error || connections.error || theirs.error} failed/>
    {waiting && <p className="empty">Loading.</p>}
    {!waiting && !rows.length && <p className="empty">Nothing due in the next four weeks.</p>}
    {days.map(day => <div className="day" key={day}>
      <h2>{day === localDay(now) ? 'Today' : new Date(day + 'T12:00:00').toLocaleDateString(undefined, {weekday: 'long', day: 'numeric', month: 'long'})}</h2>
      {rows.filter(r => r.day === day).map(r => <a className="airing" key={r.key} href={r.href}>
        {r.poster ? <Art name={r.title} poster={r.poster} size="w92"/> : <span className="art art-blank" aria-hidden="true" style={{'--h': hue(r.title)} as CSSProperties}/>}
        <span><strong>{r.title}</strong><small>{r.detail}</small></span>
      </a>)}
    </div>)}
  </section>;
}

/** Reads the calendar of each connected app. One that fails does not hide the rest. */
function useSources(ids: string, from: string, to: string) {
  const [state, setState] = React.useState<{events: Event[]; error: string; loading: boolean}>({events: [], error: '', loading: false});
  React.useEffect(() => {
    if (!ids) return;
    let current = true;
    setState(s => ({...s, loading: true}));
    Promise.allSettled(ids.split(',').map(id => fetch(`/api/connections/${id}/calendar?start=${from}&end=${to}`).then(async r => {
      if (!r.ok) throw Error((await r.text()).trim());
      return r.json() as Promise<Event[]>;
    }))).then(results => {
      if (!current) return;
      setState({
        events: results.flatMap(r => r.status === 'fulfilled' ? r.value : []),
        error: results.flatMap(r => r.status === 'rejected' ? [String(r.reason.message ?? r.reason)] : []).join('. '),
        loading: false,
      });
    });
    return () => { current = false; };
  }, [ids, from, to]);
  return state;
}
