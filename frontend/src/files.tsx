import React, {useEffect, useState} from 'react';
import {api, useAction, useLoad} from './api';
import {episodeCode, fileName, folderName, formatSize} from './format';
import {Confirm, Notice, Sheet, Title} from './ui';

type DiskFile = {
  path: string; library: string; size: number; quality: string; title_id?: number; title?: string; kind?: string;
  season: number; episode: number; status: 'matched' | 'unmatched' | 'gone';
  guess: {title: string; year: string; season: number; episodes: number[]};
};
type Listing = {files: DiskFile[]; total: number; counts: Record<string, number>; problems: string[]};

const views = [['', 'All'], ['unmatched', 'Unmatched'], ['matched', 'Matched'], ['gone', 'Gone from disk']] as const;

export function Files({admin}: {admin: boolean}) {
  const [typed, setTyped] = useState('');
  const [query, setQuery] = useState('');
  const [status, setStatus] = useState('');
  const [offset, setOffset] = useState(0);
  const {data, error, reload} = useLoad<Listing>(`/api/files?${new URLSearchParams({q: query, status, offset: String(offset)})}`);
  const [matching, setMatching] = useState<DiskFile | null>(null);
  const [deleting, setDeleting] = useState<DiskFile | null>(null);
  const {message, failed, run} = useAction();

  // Search once typing pauses, because each search reads the library folders.
  useEffect(() => { const t = setTimeout(() => { setQuery(typed.trim()); setOffset(0); }, 350); return () => clearTimeout(t); }, [typed]);

  const all = data ? data.counts.matched + data.counts.unmatched + data.counts.gone : 0;
  return <section className="files">
    <div className="page-head">
      <h1>Files</h1>
      <div className="actions"><button className="button" onClick={() => reload()}>Rescan</button></div>
    </div>
    <div className="toolbar">
      <input className="search" type="search" aria-label="Search files" placeholder="Search by file, folder or title" value={typed} onChange={e => setTyped(e.target.value)}/>
      <div className="chips" role="group" aria-label="Show">
        {views.map(([value, label]) => <button key={value} aria-pressed={status === value} onClick={() => { setStatus(value); setOffset(0); }}>
          {label}{data && ` ${value ? data.counts[value] : all}`}
        </button>)}
      </div>
    </div>
    <Notice message={message || error} failed={failed || !!error}/>
    {data?.problems.map(p => <p className="notice bad" key={p}>{p}</p>)}
    {!data && !error && <p role="status">Reading your folders…</p>}
    {data && !data.files.length && <p className="empty">{query || status ? 'No files match.' : 'No video files in your library folders yet.'}</p>}
    <div className="rows">{data?.files.map(f => <article className="file-card" key={f.path}>
      <strong>{fileName(f.path)}</strong>
      <small>{folderName(f.path)}</small>
      <small>{[f.quality || 'Unknown quality', formatSize(f.size)].filter(Boolean).join(', ')}</small>
      <p>
        {f.title ? <a href={`#/${f.kind === 'tv' ? 'series' : 'movies'}/${f.title_id}`}>{f.title}{f.kind === 'tv' && ' ' + episodeCode(f.season, f.episode)}</a> : <span className="pill">Unmatched</span>}
        {f.status === 'gone' && <span className="pill bad">Gone from disk</span>}
      </p>
      {admin && <div className="actions">
        {f.status === 'unmatched' && <button className="button primary" onClick={() => setMatching(f)}>Match</button>}
        {f.status !== 'unmatched' && <button className="button" onClick={() => run(async () => { await api('/api/files/unmatch', {path: f.path}); await reload(); return 'Unmatched'; })}>{f.status === 'gone' ? 'Forget' : 'Unmatch'}</button>}
        {f.status !== 'gone' && <button className="button" onClick={() => setDeleting(f)}>Delete</button>}
      </div>}
    </article>)}</div>
    {data && data.total > 200 && <div className="actions">
      <button className="button" disabled={!offset} onClick={() => setOffset(offset - 200)}>Previous</button>
      <span className="meta">{offset + 1} to {Math.min(offset + 200, data.total)} of {data.total}</span>
      <button className="button" disabled={offset + 200 >= data.total} onClick={() => setOffset(offset + 200)}>Next</button>
    </div>}
    {matching && <Match file={matching} onClose={() => setMatching(null)} matched={() => { setMatching(null); run(async () => { await reload(); return 'Matched'; }); }}/>}
    {deleting && <Confirm title="Delete this file?" action="Delete file" onClose={() => setDeleting(null)}
      onConfirm={() => run(async () => { await api('/api/files/delete', {path: deleting.path}); await reload(); return 'File deleted'; })}>
      <p className="path">{deleting.path}</p><p>It is removed from disk and cannot be recovered.</p>
    </Confirm>}
  </section>;
}

const plain = (s: string) => s.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, '');

/** Ties a file to a film or an episode, starting from what its name suggests. */
function Match({file, onClose, matched}: {file: DiskFile; onClose: () => void; matched: () => void}) {
  const tv = useLoad<Title[]>('/api/media?kind=tv');
  const movies = useLoad<Title[]>('/api/media?kind=movie');
  const titles = [...(tv.data ?? []), ...(movies.data ?? [])];
  const [picked, setPicked] = useState('');
  const guessed = titles.find(t => plain(t.name) === plain(file.guess.title));
  const title = titles.find(t => String(t.id) === picked) ?? (picked ? undefined : guessed);
  const [season, setSeason] = useState(file.guess.season || 1);
  const [episode, setEpisode] = useState(file.guess.episodes?.[0] || 1);
  const {message, failed, busy, run} = useAction();
  return <Sheet label="Match file" onClose={onClose}>
    <h2>Match file</h2>
    <p className="path">{file.path}</p>
    <Notice message={message} failed={failed}/>
    <label>Title<select value={title ? String(title.id) : ''} onChange={e => setPicked(e.target.value)}>
      <option value="">Choose a title</option>
      {titles.map(t => <option key={t.id} value={t.id}>{t.name}{t.year && ` (${t.year})`}</option>)}
    </select></label>
    {title?.kind === 'tv' && <div className="form-grid">
      <label>Season<input type="number" inputMode="numeric" min={0} value={season} onChange={e => setSeason(Number(e.target.value))}/></label>
      <label>Episode<input type="number" inputMode="numeric" min={1} value={episode} onChange={e => setEpisode(Number(e.target.value))}/></label>
    </div>}
    <p className="meta">Not in the list? Add it under Series or Films first.</p>
    <button className="button primary" disabled={!title || busy} onClick={() => run(async () => {
      await api('/api/files/match', {path: file.path, title_id: title!.id, season, episode});
      matched();
    })}>Match</button>
  </Sheet>;
}
