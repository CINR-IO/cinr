import React, {useState, type CSSProperties} from 'react';
import {api, useAction, useLoad} from './api';
import {Notice, Sheet, hue} from './ui';

export type Source = {id: number; app: string; name: string; url: string};
type Item = {id: string; external_id?: string; title: string; year?: number; poster?: string; monitored: boolean; have: number; total: number};
type Choice = {id: string; name: string};

// TMDB's originals are several megabytes each.
const small = (url: string) => url.replace('image.tmdb.org/t/p/original/', 'image.tmdb.org/t/p/w342/');

function Poster({item}: {item: Item}) {
  const [broken, setBroken] = useState(false);
  return item.poster && !broken
    ? <img className="art" loading="lazy" width="342" height="513" alt="" src={small(item.poster)} onError={() => setBroken(true)}/>
    : <span className="art art-blank" aria-hidden="true" style={{'--h': hue(item.title)} as CSSProperties}><span>{item.title}</span></span>;
}

function state(item: Item, series: boolean) {
  if (series && item.total > 0) return item.have >= item.total ? 'On disk' : `${item.have} of ${item.total}`;
  if (item.have > 0) return 'On disk';
  return item.monitored ? 'Wanted' : 'Not monitored';
}

/** The library inside Sonarr or Radarr, managed from CINR. */
export function ConnectedLibrary({source, series}: {source: Source; series: boolean}) {
  const path = `/api/connections/${source.id}/library`;
  const {data, error, reload} = useLoad<Item[]>(path, 60000);
  const [filter, setFilter] = useState('');
  const [show, setShow] = useState('all');
  const [open, setOpen] = useState<string | null>(null);
  const [adding, setAdding] = useState(false);
  const missing = (i: Item) => i.monitored && i.have < Math.max(1, i.total);
  const shown = (data ?? [])
    .filter(i => i.title.toLowerCase().includes(filter.toLowerCase()) && (show === 'all' || show === 'missing' && missing(i) || show === 'monitored' && i.monitored))
    .sort((a, b) => a.title.localeCompare(b.title));
  const chosen = data?.find(i => i.id === open);
  const noun = series ? 'series' : 'film';
  return <>
    <Notice message={error} failed/>
    <div className="toolbar">
      <input className="search" type="search" aria-label="Filter library" placeholder={`Find in ${source.name}`} value={filter} onChange={e => setFilter(e.target.value)}/>
      <div className="chips" role="group" aria-label="Show">
        {([['all', 'All'], ['missing', 'Missing'], ['monitored', 'Monitored']] as const).map(([v, label]) => <button key={v} aria-pressed={show === v} onClick={() => setShow(v)}>{label}</button>)}
      </div>
      <button className="button primary" onClick={() => setAdding(true)}>Add {noun}</button>
    </div>
    {!data && !error && <p className="empty">Reading {source.name}.</p>}
    <div className="poster-grid">
      {shown.map(i => <button type="button" className="card plain" key={i.id} onClick={() => setOpen(i.id)}>
        <Poster item={i}/>
        <h3>{i.title}</h3>
        <small>{i.year ? `${i.year}, ` : ''}{state(i, series)}</small>
      </button>)}
    </div>
    {data && !shown.length && <p className="empty">{data.length ? 'Nothing matches that filter.' : `${source.name} has nothing in it yet.`}</p>}
    {chosen && <Details source={source} item={chosen} series={series} reload={reload} onClose={() => setOpen(null)}/>}
    {adding && <Add source={source} noun={noun} added={reload} onClose={() => setAdding(false)}/>}
  </>;
}

function Details({source, item, series, reload, onClose}: {source: Source; item: Item; series: boolean; reload: () => Promise<void>; onClose: () => void}) {
  const {message, failed, busy, run} = useAction();
  const base = `/api/connections/${source.id}/items/${item.id}`;
  return <Sheet label={item.title} onClose={onClose}>
    <h2>{item.title}</h2>
    <p className="meta">{item.year ? `${item.year}, ` : ''}{state(item, series)}{series && item.have < item.total ? ' episodes' : ''}</p>
    <Notice message={message} failed={failed}/>
    <div className="actions">
      <button className="button primary" disabled={busy} onClick={() => run(async () => { await api(base + '/search', {}); return `${source.name} is searching`; })}>Search now</button>
      <button className="button" disabled={busy} aria-pressed={item.monitored} onClick={() => run(async () => { await api(base + '/monitored', {monitored: !item.monitored}); await reload(); return item.monitored ? 'No longer monitored' : 'Monitored'; })}>
        {item.monitored ? 'Stop monitoring' : 'Monitor'}
      </button>
    </div>
  </Sheet>;
}

function Add({source, noun, added, onClose}: {source: Source; noun: string; added: () => Promise<void>; onClose: () => void}) {
  const options = useLoad<{profiles: Choice[]; root_folders: Choice[]}>(`/api/connections/${source.id}/options`);
  const [term, setTerm] = useState('');
  const [found, setFound] = useState<Item[] | null>(null);
  const [profile, setProfile] = useState('');
  const [folder, setFolder] = useState('');
  const {message, failed, busy, run} = useAction();
  const chosenProfile = profile || options.data?.profiles[0]?.id || '';
  const chosenFolder = folder || options.data?.root_folders[0]?.id || '';
  return <Sheet label={`Add ${noun}`} onClose={onClose}>
    <h2>Add {noun} to {source.name}</h2>
    <form onSubmit={e => { e.preventDefault(); run(async () => {
      setFound(await api<Item[]>(`/api/connections/${source.id}/lookup?q=` + encodeURIComponent(term)));
    }); }}>
      <label>Title<input type="search" required enterKeyHint="search" value={term} onChange={e => setTerm(e.target.value)}/></label>
      <div className="actions"><button className="button primary" disabled={busy}>Search</button></div>
    </form>
    {options.data && <div className="form-grid">
      <label>Quality<select value={chosenProfile} onChange={e => setProfile(e.target.value)}>{options.data.profiles.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
      <label>Folder<select value={chosenFolder} onChange={e => setFolder(e.target.value)}>{options.data.root_folders.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
    </div>}
    <Notice message={message || options.error} failed={failed || !!options.error}/>
    <ul className="found">
      {found?.slice(0, 20).map(i => <li key={i.external_id ?? i.title}>
        <span>{i.title}{i.year ? ` (${i.year})` : ''}</span>
        {Number(i.id) > 0
          ? <small>In library</small>
          : <button type="button" className="button" disabled={busy || !chosenProfile || !chosenFolder} onClick={() => run(async () => {
              await api(`/api/connections/${source.id}/items`, {external_id: i.external_id, profile: chosenProfile, root_folder: chosenFolder, monitored: true, search: true});
              setFound(f => f && f.map(x => x === i ? {...x, id: '1'} : x));
              await added();
              return i.title + ' added';
            })}>Add</button>}
      </li>)}
    </ul>
    {found && !found.length && <p className="empty">No match.</p>}
  </Sheet>;
}
