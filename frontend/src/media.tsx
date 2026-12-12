import React, {useEffect, useState} from 'react';
import {MediaControls, QualityDefinitions} from './catalogue';
import {ReleaseSearch} from './acquisition';
import {Art, Sheet, Title, availability} from './ui';

type Hit = {id: number; name?: string; title?: string; overview?: string; poster_path?: string};
type Profile = {
  id: number; kind: string; name: string; qualities: string[]; upgrade: boolean; cutoff: string;
  min_mb: number; max_mb: number; groups?: string[][]; formats?: {name: string; pattern: string; score: number}[];
  minimum_score?: number; review_required?: boolean;
};

const allQualities = ['HDTV 720p', 'WEB-DL 720p', 'HDTV 1080p', 'WEBRip 1080p', 'WEB-DL 1080p', 'Bluray 1080p', 'WEB-DL 2160p', 'Bluray 2160p', 'Remux 1080p', 'Remux 2160p'];
const filters = [['all', 'All'], ['missing', 'Missing'], ['available', 'Available'], ['monitored', 'Monitored']] as const;

export function MediaLibrary({kind, open, admin = true}: {kind: string; open?: number; admin?: boolean}) {
  const noun = kind === 'tv' ? 'series' : 'film';
  const blank: Profile = {id: 0, kind, name: '1080p', qualities: ['WEB-DL 1080p'], upgrade: true, cutoff: 'WEB-DL 1080p', min_mb: 0, max_mb: 20000};
  const [titles, setTitles] = useState<Title[] | null>(null);
  const [profiles, setProfiles] = useState<Profile[]>([]);
  const [roots, setRoots] = useState<{path: string; kind: string}[]>([]);
  const [query, setQuery] = useState('');
  const [hits, setHits] = useState<Hit[]>([]);
  const [path, setPath] = useState('');
  const [profile, setProfile] = useState('');
  const [message, setMessage] = useState('');
  const [edit, setEdit] = useState<Profile>(blank);
  const [detail, setDetail] = useState<any>(null);
  const [filter, setFilter] = useState('');
  const [sort, setSort] = useState('name');
  const [status, setStatus] = useState<string>('all');
  const [panel, setPanel] = useState<'' | 'add' | 'quality'>('');

  async function api(url: string, body?: unknown) {
    const r = await fetch(url, {method: body === undefined ? 'GET' : 'POST', headers: {'Content-Type': 'application/json', 'X-CINR-Action': 'media'}, body: body === undefined ? undefined : JSON.stringify(body)});
    if (!r.ok) throw Error(await r.text());
    return r;
  }
  async function load() {
    setTitles(await (await api('/api/media?kind=' + kind)).json() ?? []);
    if (!admin) return;
    setProfiles(await (await api('/api/profiles?kind=' + kind)).json() ?? []);
    setRoots(await (await api('/api/libraries')).json() ?? []);
  }
  async function run(f: () => Promise<void>) {
    try { setMessage(''); await f(); } catch (e) { setMessage(String(e)); }
  }
  useEffect(() => { run(load); }, []);

  const shown = (titles ?? [])
    .filter(t => t.name.toLowerCase().includes(filter.toLowerCase()) && (status === 'all'
      || status === 'missing' && t.missing > 0 || status === 'available' && t.file_count > 0 || status === 'monitored' && t.monitored))
    .sort((a, b) => sort === 'year' ? b.year.localeCompare(a.year) : a.name.localeCompare(b.name));
  const selected = titles?.find(t => t.id === open);
  const close = () => { setDetail(null); location.hash = kind === 'tv' ? '#/series' : '#/movies'; run(load); };
  const notice = <p className="notice" role="status">{message}</p>;
  const sources = <>
    <label>Folder<select value={path} onChange={e => setPath(e.target.value)}>
      <option value="">Choose root</option>
      {roots.filter(r => r.kind === 'mixed' || r.kind === (kind === 'tv' ? 'television' : 'movies')).map(r => <option key={r.path}>{r.path}</option>)}
    </select></label>
    <label>Quality<select value={profile} onChange={e => setProfile(e.target.value)}>
      <option value="">Choose profile</option>
      {profiles.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
    </select></label>
  </>;

  return <section className="library">
    <div className="page-head">
      <h1>{kind === 'tv' ? 'Series' : 'Films'}</h1>
      {admin && <div className="actions">
        <button className="button primary" onClick={() => setPanel('add')}>Add {noun}</button>
        <button className="button" onClick={() => setPanel('quality')}>Quality profiles</button>
      </div>}
    </div>
    {!panel && !selected && notice}
    <div className="toolbar">
      <input className="search" type="search" aria-label="Filter library" placeholder={`Find in your ${kind === 'tv' ? 'series' : 'films'}`} value={filter} onChange={e => setFilter(e.target.value)}/>
      <div className="chips" role="group" aria-label="Show">
        {filters.map(([value, label]) => <button key={value} aria-pressed={status === value} onClick={() => setStatus(value)}>{label}</button>)}
      </div>
      <select aria-label="Sort" value={sort} onChange={e => setSort(e.target.value)}><option value="name">By title</option><option value="year">Newest first</option></select>
    </div>
    <div className="poster-grid">
      {shown.map(t => <a className="card" key={t.id} href={`#/${kind === 'tv' ? 'series' : 'movies'}/${t.id}`}>
        <Art name={t.name} poster={t.poster}/>
        <h3>{t.name}</h3>
        <small>{t.year && `${t.year}, `}{availability(t)}</small>
      </a>)}
    </div>
    {titles && !shown.length && <p className="empty">{titles.length ? 'Nothing matches that filter.' : `No ${kind === 'tv' ? 'series' : 'films'} yet.`}</p>}

    {selected && <Sheet key={selected.id} label={selected.name} onClose={close}>
      <div className="title-head">
        <Art name={selected.name} poster={selected.poster}/>
        <div>
          <h2>{selected.name}</h2>
          <p className="meta">{selected.year && `${selected.year}. `}{availability(selected)}. {selected.file_count} {selected.file_count === 1 ? 'file' : 'files'}.</p>
        </div>
      </div>
      {selected.overview && <p className="overview">{selected.overview}</p>}
      {notice}
      {admin && <>
        <ReleaseSearch title={selected.id}/>
        <MediaControls id={selected.id} monitored={selected.monitored} profile={selected.profile} profiles={profiles}/>
      </>}
      <button className="button" onClick={() => run(async () => setDetail(await (await api(`/api/media/${selected.id}/details`)).json()))}>Cast and seasons</button>
      {detail && <div className="panel">
        {detail.seasons?.map((s: any) => <p key={s.id}>{s.name}, {s.episode_count} episodes</p>)}
        <p>{detail.credits?.cast?.slice(0, 8).map((c: any) => c.name).join(', ')}</p>
      </div>}
    </Sheet>}

    {panel === 'add' && <Sheet label={`Add ${noun}`} onClose={() => setPanel('')}>
      <h2>Add {noun}</h2>
      {notice}
      <div className="form-grid">{sources}</div>
      <form className="search-row" onSubmit={e => { e.preventDefault(); run(async () => setHits((await (await api('/api/media/search?' + new URLSearchParams({kind, q: query}))).json()).results || [])); }}>
        <input type="search" aria-label="Search title" placeholder="Search by title" value={query} onChange={e => setQuery(e.target.value)}/>
        <button className="button primary">Search</button>
      </form>
      {hits.map(h => <article className="row" key={h.id}>
        <Art name={h.name || h.title || ''} poster={h.poster_path} size="w154"/>
        <div><strong>{h.name || h.title}</strong><p className="clamp">{h.overview}</p></div>
        <button className="button" disabled={!path || !profile} onClick={() => run(async () => { await api('/api/media', {kind, tmdb: h.id, path, profile: Number(profile), monitored: true}); await load(); setMessage('Title added'); })}>Add</button>
      </article>)}
      <h3>Files you already have</h3>
      <p>Choose a folder and quality above. Only exact matches are accepted, and files stay where they are.</p>
      <button className="button" disabled={!path || !profile} onClick={() => run(async () => {
        const results = await (await api('/api/library/identify', {path, kind, profile: Number(profile)})).json();
        await load();
        setMessage(results.filter((x: any) => x.status === 'identified').length + ' files identified; ' + results.filter((x: any) => x.status !== 'identified').length + ' need review');
      })}>Identify files</button>
      <p className="credit">Metadata and artwork from TMDB.</p>
    </Sheet>}

    {panel === 'quality' && <Sheet label="Quality profiles" onClose={() => setPanel('')}>
      <h2>Quality profiles</h2>
      {notice}
      <label>Profile<select value={edit.id} onChange={e => setEdit(profiles.find(p => p.id === Number(e.target.value)) || {...blank, name: 'New profile'})}>
        <option value="0">New profile</option>
        {profiles.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
      </select></label>
      <label>Name<input value={edit.name} onChange={e => setEdit({...edit, name: e.target.value})}/></label>
      <fieldset><legend>Accepted qualities</legend><div className="checks">
        {allQualities.map(q => <label key={q}><input type="checkbox" checked={edit.qualities.includes(q)} onChange={e => setEdit({...edit, qualities: e.target.checked ? [...edit.qualities, q] : edit.qualities.filter(x => x !== q)})}/>{q}</label>)}
      </div></fieldset>
      <label className="check"><input type="checkbox" checked={edit.upgrade} onChange={e => setEdit({...edit, upgrade: e.target.checked})}/>Allow upgrades</label>
      <div className="form-grid">
        <label>Stop upgrading at<select value={edit.cutoff} onChange={e => setEdit({...edit, cutoff: e.target.value})}>{edit.qualities.map(q => <option key={q}>{q}</option>)}</select></label>
        <label>Minimum MB<input type="number" inputMode="numeric" value={edit.min_mb} onChange={e => setEdit({...edit, min_mb: Number(e.target.value)})}/></label>
        <label>Maximum MB<input type="number" inputMode="numeric" value={edit.max_mb} onChange={e => setEdit({...edit, max_mb: Number(e.target.value)})}/></label>
      </div>
      <h3>Preference, lowest first</h3>
      {edit.qualities.map((q, i) => <div className="order" key={q}><span>{q}</span>
        <button className="button" aria-label={`Move ${q} down`} disabled={i === 0} onClick={() => { const order = [...edit.qualities]; [order[i - 1], order[i]] = [order[i], order[i - 1]]; setEdit({...edit, qualities: order, groups: []}); }}>Lower</button>
        <button className="button" aria-label={`Move ${q} up`} disabled={i === edit.qualities.length - 1} onClick={() => { const order = [...edit.qualities]; [order[i + 1], order[i]] = [order[i], order[i + 1]]; setEdit({...edit, qualities: order, groups: []}); }}>Higher</button>
      </div>)}
      <details><summary>Advanced rules</summary>
        <label>Quality groups (JSON arrays, lowest first)<textarea key={'groups-' + edit.id} defaultValue={JSON.stringify(edit.groups || [], null, 2)} onBlur={e => { try { const groups = JSON.parse(e.target.value); if (!Array.isArray(groups)) throw Error('Use an array'); setEdit({...edit, groups}); } catch (err) { setMessage(String(err)); } }}/></label>
        <label>Custom formats (JSON: name, pattern, score)<textarea key={'formats-' + edit.id} defaultValue={JSON.stringify(edit.formats || [], null, 2)} onBlur={e => { try { const formats = JSON.parse(e.target.value); if (!Array.isArray(formats)) throw Error('Use an array'); setEdit({...edit, formats}); } catch (err) { setMessage(String(err)); } }}/></label>
        <label>Minimum custom score<input type="number" value={edit.minimum_score || 0} onChange={e => setEdit({...edit, minimum_score: Number(e.target.value)})}/></label>
      </details>
      {edit.review_required && <label className="check"><input type="checkbox" checked={edit.review_required} onChange={e => setEdit({...edit, review_required: e.target.checked})}/>Migrated profile needs review (clear after adapting its rules)</label>}
      <button className="button primary" onClick={() => run(async () => { await api('/api/profiles', edit); await load(); setMessage('Profile saved'); })}>Save profile</button>
      <QualityDefinitions kind={kind}/>
    </Sheet>}
  </section>;
}
