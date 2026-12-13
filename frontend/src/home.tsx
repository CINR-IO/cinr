import React, {useEffect, useRef, useState} from 'react';
import {Art, Shelf, Title, availability, get} from './ui';
import {formatProgress} from './format';
import {MarkMono} from './logo';

type Upcoming = {id: number; name: string; poster: string; season: number; episode: number; episode_name: string; date: string};
type Job = {id: number; name: string; state: string; progress: number};
type Channel = {key: string; name: string; category: string; logo?: string; qualities: {label: string}[]};
type TV = {id: number; name: string; platform: string; seen: number};
type App = {id: number; name: string; ok: boolean; version?: string; error?: string};

type Data = {
  titles: Title[]; upcoming: Upcoming[]; jobs: Job[]; channels: Channel[]; tvs: TV[]; apps: App[];
};

const empty: Data = {titles: [], upcoming: [], jobs: [], channels: [], tvs: [], apps: []};

async function load(role: string, builtin: {tv: boolean; movie: boolean}, liveTV: boolean): Promise<Data> {
  const staff = role === 'admin' || role === 'viewer';
  const [tv, movies, upcoming, jobs, playlists, tvs, dashboard] = await Promise.all([
    staff && builtin.tv ? get<Title[]>('/api/media?kind=tv') : null,
    staff && builtin.movie ? get<Title[]>('/api/media?kind=movie') : null,
    staff && builtin.tv ? get<Upcoming[]>('/api/calendar?start=' + new Date().toISOString().slice(0, 10)) : null,
    staff && (builtin.tv || builtin.movie) ? get<Job[]>('/api/downloads') : null,
    liveTV ? get<{id: number}[]>('/api/playlists') : null,
    get<TV[]>('/api/devices'),
    role === 'admin' ? get<App[]>('/api/dashboard') : null,
  ]);
  const channels = playlists?.length ? await get<Channel[]>(`/api/playlists/${playlists[0].id}/channels`) : null;
  return {
    titles: [
      ...(tv ?? []).map(t => ({...t, kind: 'tv'})),
      ...(movies ?? []).map(t => ({...t, kind: 'movie'})),
    ].sort((a, b) => b.id - a.id),
    upcoming: upcoming ?? [],
    jobs: (jobs ?? []).filter(j => j.state !== 'imported' && j.state !== 'failed'),
    channels: (channels ?? []).slice(0, 24),
    tvs: tvs ?? [],
    apps: dashboard ?? [],
  };
}

const link = (t: Title) => `#/${t.kind === 'tv' ? 'series' : 'movies'}/${t.id}`;

/** The newest titles as a deck of cards: swipe, or pick a card behind, to bring it forward. */
function Deck({titles}: {titles: Title[]}) {
  const [front, setFront] = useState(0);
  const start = useRef<number | null>(null);
  const count = titles.length;
  const at = front % count;
  const move = (by: number) => setFront(f => (f + by + count) % count);
  const t = titles[at];
  return <section className="hero" aria-roledescription="carousel" aria-label="Recently added">
    <div className="deck"
      onPointerDown={e => { start.current = e.clientX; }}
      onPointerUp={e => {
        const moved = start.current === null ? 0 : e.clientX - start.current;
        start.current = null;
        if (Math.abs(moved) > 40) move(moved < 0 ? 1 : -1);
      }}>
      {titles.map((item, i) => {
        const depth = (i - at + count) % count;
        return <button key={item.kind + String(item.id)} className="deck-card" data-depth={Math.min(depth, 3)}
          tabIndex={depth < 3 ? 0 : -1} aria-hidden={depth > 2}
          aria-label={depth === 0 ? `Open ${item.name}` : `Show ${item.name}`}
          onClick={() => depth === 0 ? (location.hash = link(item)) : setFront(i)}>
          <Art name={item.name} poster={item.poster} size="w500"/>
        </button>;
      })}
    </div>
    <div className="hero-text" aria-live="polite">
      <h1>{t.name}</h1>
      <p className="meta">{t.kind === 'tv' ? 'Series' : 'Film'}{t.year && `, ${t.year}`}. {availability(t)}.</p>
      {t.overview && <p className="overview">{t.overview}</p>}
      <div className="actions">
        <a className="button primary" href={link(t)}>Open</a>
        {count > 1 && <button className="button" onClick={() => move(1)}>Next title</button>}
      </div>
    </div>
  </section>;
}

function Welcome({admin}: {admin: boolean}) {
  return <section className="hero">
    <div className="deck deck-still" aria-hidden="true">
      {[0, 1, 2].map(depth => <span key={depth} className="deck-card" data-depth={depth}><span className="art art-mark"><MarkMono/></span></span>)}
    </div>
    <div className="hero-text">
      <h1>{admin ? 'Add your first title' : 'Nothing here yet'}</h1>
      <p className="overview">{admin
        ? 'Search for a series or film, or identify the files you already have. They appear here once added.'
        : 'Your TVs and channels appear here once they are set up.'}</p>
      {admin && <div className="actions">
        <a className="button primary" href="#/series">Add a series</a>
        <a className="button" href="#/movies">Add a film</a>
      </div>}
    </div>
  </section>;
}

export function Home({role, builtin, liveTV}: {role: string; builtin: {tv: boolean; movie: boolean}; liveTV: boolean}) {
  const [data, setData] = useState<Data | null>(null);
  useEffect(() => {
    let alive = true;
    const refresh = () => load(role, builtin, liveTV).then(d => { if (alive) setData(d); }).catch(() => { if (alive) setData(d => d ?? empty); });
    refresh();
    const id = setInterval(refresh, 30000);
    return () => { alive = false; clearInterval(id); };
  }, [role, builtin.tv, builtin.movie, liveTV]);
  if (!data) return <div className="hero hero-loading" role="status"><span>Loading your library…</span></div>;
  const series = data.titles.filter(t => t.kind === 'tv');
  const films = data.titles.filter(t => t.kind === 'movie');
  const shelf = (items: Title[]) => items.slice(0, 20).map(t =>
    <a className="card" key={t.id} href={link(t)}>
      <Art name={t.name} poster={t.poster}/>
      <strong>{t.name}</strong><small>{availability(t)}</small>
    </a>);
  return <>
    {data.titles.length ? <Deck titles={data.titles.slice(0, 6)}/> : <Welcome admin={role === 'admin'}/>}
    {data.jobs.length > 0 && <Shelf title="Downloading now" href={role === 'admin' ? '#/downloads' : undefined}>
      {data.jobs.map(j => <article className="card wide" key={j.id}>
        <strong>{j.name}</strong><small>{j.state}, {formatProgress(j.progress)}</small>
        <progress aria-label={`${j.name} progress`} value={j.progress} max={1}/>
      </article>)}
    </Shelf>}
    {data.upcoming.length > 0 && <Shelf title="Coming up" href="#/calendar">
      {data.upcoming.slice(0, 20).map(u => <a className="card" key={`${u.id}-${u.season}-${u.episode}`} href={`#/series/${u.id}`}>
        <Art name={u.name} poster={u.poster}/>
        <strong>{u.name}</strong>
        <small>S{u.season} E{u.episode}, {new Date(u.date + 'T12:00:00').toLocaleDateString(undefined, {weekday: 'short', day: 'numeric', month: 'short'})}</small>
      </a>)}
    </Shelf>}
    {series.length > 0 && <Shelf title="Series" href="#/series">{shelf(series)}</Shelf>}
    {films.length > 0 && <Shelf title="Films" href="#/movies">{shelf(films)}</Shelf>}
    {data.channels.length > 0 && <Shelf title="Live TV">
      {data.channels.map(c => <article className="card channel" key={c.key}>
        <span className="channel-face" data-versions={Math.min(c.qualities.length, 3)}><span>{c.name}</span></span>
        <small>{c.qualities.map(q => q.label).join(', ')}</small>
      </article>)}
    </Shelf>}
    {data.tvs.length > 0 && <Shelf title="Your TVs">
      {data.tvs.map(tv => <article className="card wide" key={tv.id}>
        <strong>{tv.name}</strong>
        <small>{tv.platform}, {tv.seen ? 'last used ' + new Date(tv.seen * 1000).toLocaleDateString() : 'not used yet'}</small>
      </article>)}
    </Shelf>}
    {data.apps.length > 0 && <Shelf title="Connected apps">
      {data.apps.map(a => <article className="card wide" key={a.id}>
        <strong><span className={a.ok ? 'dot ok' : 'dot bad'} aria-hidden="true"/>{a.name}</strong>
        <small>{a.ok ? `Running${a.version ? `, version ${a.version}` : ''}` : a.error || 'Not reachable'}</small>
      </article>)}
    </Shelf>}
  </>;
}
