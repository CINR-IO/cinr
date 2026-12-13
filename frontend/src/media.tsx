import React, {useState, type ReactNode} from 'react';
import {api, useAction, useLoad} from './api';
import {QualitySheet} from './quality';
import {TitlePage} from './title';
import {Art, Notice, Sheet, Title, availability} from './ui';

type Hit = {id: number; name?: string; title?: string; overview?: string; poster_path?: string; first_air_date?: string; release_date?: string};
type Profile = {id: number; name: string};
type Root = {path: string; kind: string};

const filters = [['all', 'All'], ['missing', 'Missing'], ['available', 'Available'], ['monitored', 'Monitored']] as const;

export function MediaLibrary({kind, open, admin = true, switcher}: {kind: 'tv' | 'movie'; open?: number; admin?: boolean; switcher?: ReactNode}) {
  if (open) return <TitlePage key={open} id={open} kind={kind} admin={admin}/>;
  return <Library kind={kind} admin={admin} switcher={switcher}/>;
}

function Library({kind, admin, switcher}: {kind: 'tv' | 'movie'; admin: boolean; switcher?: ReactNode}) {
  const noun = kind === 'tv' ? 'series' : 'film';
  const nouns = kind === 'tv' ? 'series' : 'films';
  const {data: titles, error, reload} = useLoad<Title[]>('/api/media?kind=' + kind, 30000);
  const [filter, setFilter] = useState('');
  const [sort, setSort] = useState('name');
  const [status, setStatus] = useState<string>('all');
  const [panel, setPanel] = useState<'' | 'add' | 'quality'>('');

  const shown = (titles ?? [])
    .filter(t => t.name.toLowerCase().includes(filter.toLowerCase()) && (status === 'all'
      || status === 'missing' && t.missing > 0 || status === 'available' && t.file_count > 0 || status === 'monitored' && t.monitored))
    .sort((a, b) => sort === 'year' ? b.year.localeCompare(a.year) : sort === 'size' ? (b.size ?? 0) - (a.size ?? 0) : a.name.localeCompare(b.name));

  return <section className="library">
    <div className="page-head">
      <h1>{kind === 'tv' ? 'Series' : 'Films'}</h1>
      {admin && <div className="actions">
        <button className="button primary" onClick={() => setPanel('add')}>Add {noun}</button>
        <button className="button" onClick={() => setPanel('quality')}>Quality profiles</button>
      </div>}
    </div>
    {switcher}
    <p className="notice bad" role="status">{error}</p>
    <div className="toolbar">
      <input className="search" type="search" aria-label="Filter library" placeholder={`Find in your ${nouns}`} value={filter} onChange={e => setFilter(e.target.value)}/>
      <div className="chips" role="group" aria-label="Show">
        {filters.map(([value, label]) => <button key={value} aria-pressed={status === value} onClick={() => setStatus(value)}>{label}</button>)}
      </div>
      <select aria-label="Sort" value={sort} onChange={e => setSort(e.target.value)}>
        <option value="name">By title</option><option value="year">Newest first</option><option value="size">Largest first</option>
      </select>
    </div>
    <div className="poster-grid">
      {shown.map(t => <a className="card" key={t.id} href={`#/${kind === 'tv' ? 'series' : 'movies'}/${t.id}`}>
        <Art name={t.name} poster={t.poster}/>
        <h3>{t.name}</h3>
        <small>{t.year && `${t.year}, `}{availability(t)}</small>
      </a>)}
    </div>
    {titles && !shown.length && <p className="empty">{titles.length ? 'Nothing matches that filter.' : `No ${nouns} yet.`}</p>}

    {panel === 'add' && <AddSheet kind={kind} onClose={() => { setPanel(''); reload(); }} added={reload}/>}
    {panel === 'quality' && <QualitySheet kind={kind} onClose={() => setPanel('')}/>}
  </section>;
}

export const standardProfile = (kind: string) => ({
  id: 0, kind, name: '1080p', qualities: ['HDTV 1080p', 'WEBRip 1080p', 'WEB-DL 1080p', 'Bluray 1080p'],
  upgrade: true, cutoff: 'WEB-DL 1080p', min_mb: 0, max_mb: kind === 'tv' ? 8000 : 30000,
});

function AddSheet({kind, onClose, added}: {kind: 'tv' | 'movie'; onClose: () => void; added: () => void}) {
  const noun = kind === 'tv' ? 'series' : 'film';
  const profiles = useLoad<Profile[]>('/api/profiles?kind=' + kind);
  const libraries = useLoad<Root[]>('/api/libraries');
  const roots = (libraries.data ?? []).filter(r => r.kind === 'mixed' || r.kind === (kind === 'tv' ? 'television' : 'movies'));
  const [chosenPath, setPath] = useState('');
  const [chosenProfile, setProfile] = useState('');
  // The first of each is picked for you, so adding is one tap.
  const path = chosenPath || roots[0]?.path || '';
  const profile = chosenProfile || String(profiles.data?.[0]?.id ?? '');
  const [monitor, setMonitor] = useState('all');
  const [search, setSearch] = useState(true);
  const [query, setQuery] = useState('');
  const [hits, setHits] = useState<Hit[] | null>(null);
  const {message, failed, busy, run} = useAction();
  const ready = !!path && !!profile && !busy;

  return <Sheet label={`Add ${noun}`} onClose={onClose}>
    <h2>Add {noun}</h2>
    <Notice message={message} failed={failed}/>
    <form className="search-row" onSubmit={e => { e.preventDefault(); run(async () => {
      setHits((await api('/api/media/search?' + new URLSearchParams({kind, q: query}))).results ?? []);
    }); }}>
      <input type="search" aria-label="Search title" placeholder="Search by title" value={query} onChange={e => setQuery(e.target.value)}/>
      <button className="button primary" disabled={!query.trim()}>Search</button>
    </form>
    <div className="form-grid">
      <label>Folder<select value={path} onChange={e => setPath(e.target.value)}>
        {!roots.length && <option value="">Add a folder in Settings</option>}
        {roots.map(r => <option key={r.path}>{r.path}</option>)}
      </select></label>
      <label>Quality<select value={profile} onChange={e => setProfile(e.target.value)}>
        {!profiles.data?.length && <option value="">No profiles yet</option>}
        {profiles.data?.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
      </select></label>
      {kind === 'tv' && <label>Monitor<select value={monitor} onChange={e => setMonitor(e.target.value)}>
        <option value="all">All episodes</option><option value="future">Only new episodes</option><option value="none">Nothing yet</option>
      </select></label>}
    </div>
    {profiles.data && !profiles.data.length && <button className="button" onClick={() => run(async () => {
      await api('/api/profiles', standardProfile(kind));
      await profiles.reload();
      return 'Profile created';
    })}>Create a 1080p profile</button>}
    <label className="check"><input type="checkbox" checked={search} onChange={e => setSearch(e.target.checked)}/>Search for it as soon as it is added</label>
    {hits?.length === 0 && <p className="empty">Nothing found for that title.</p>}
    {hits?.map(h => <article className="row" key={h.id}>
      <Art name={h.name || h.title || ''} poster={h.poster_path} size="w154"/>
      <div><strong>{h.name || h.title}</strong><small>{(h.first_air_date || h.release_date || '').slice(0, 4)}</small><p className="clamp">{h.overview}</p></div>
      <button className="button" disabled={!ready} onClick={() => run(async () => {
        await api('/api/media', {kind, tmdb: h.id, path, profile: Number(profile), monitored: true, monitor: kind === 'tv' ? monitor : '', search});
        added();
        return `${h.name || h.title} added`;
      })}>Add</button>
    </article>)}
    <h3>Files you already have</h3>
    <p>CINR reads the folder above and adds what it can match exactly. Files stay where they are.</p>
    <button className="button" disabled={!ready} onClick={() => run(async () => {
      const results: {status: string}[] = await api('/api/library/identify', {path, kind, profile: Number(profile)});
      added();
      const matched = results.filter(x => x.status === 'identified').length;
      return `${matched} files identified, ${results.length - matched} to match by hand under Files`;
    })}>Identify files</button>
    <p className="credit">Metadata and artwork from TMDB.</p>
  </Sheet>;
}
