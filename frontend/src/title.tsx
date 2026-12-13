import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {episodeCode, fileName, folderName, formatDay, formatSize} from './format';
import {ReleaseSheet, Target, targetQuery} from './releases';
import {Art, Confirm, Icon, Notice, Sheet, Title} from './ui';

type File = {path: string; season: number; episode: number; quality: string; size: number; exists: boolean};
type Detail = Title & {profile_name: string; files: File[]};
type Episode = {season: number; number: number; name: string; overview: string; air_date: string; monitored: boolean; path: string; missing: boolean};
type Profile = {id: number; name: string};
type Root = {name: string; path: string; kind: string};

const today = () => new Date().toISOString().slice(0, 10);

export function TitlePage({id, kind, admin}: {id: number; kind: 'tv' | 'movie'; admin: boolean}) {
  const detail = useLoad<Detail>('/api/media/' + id, 15000);
  const episodes = useLoad<Episode[]>(kind === 'tv' ? `/api/media/${id}/episodes` : null, 15000);
  const {message, failed, busy, run} = useAction();
  const [releases, setReleases] = useState<Target | null>(null);
  const [panel, setPanel] = useState<'' | 'edit' | 'cast'>('');
  const back = kind === 'tv' ? '#/series' : '#/movies';
  const reload = () => Promise.all([detail.reload(), episodes.reload()]);
  const t = detail.data;

  if (!t) return <section>
    <a className="back" href={back}><Icon name="back"/>{kind === 'tv' ? 'Series' : 'Films'}</a>
    <p className="empty" role="status">{detail.error || 'Loading…'}</p>
  </section>;

  const act = (action: () => Promise<string | void>) => run(async () => { const said = await action(); await reload(); return said; });
  const search = (target: Target) => act(async () => (await api(`/api/media/${id}/grab${targetQuery(target)}`, {})).message);
  const monitor = (monitored: boolean, season?: number, episode?: number) =>
    act(async () => { await api(`/api/media/${id}/monitoring`, {monitored, season, episode}); });
  const file = t.files.find(f => f.season === 0 && f.episode === 0);
  const seasons = [...new Set((episodes.data ?? []).map(e => e.season))].sort((a, b) => b - a);
  const aired = (episodes.data ?? []).filter(e => e.season > 0 && e.air_date && e.air_date <= today());

  return <section className="title-page">
    <a className="back" href={back}><Icon name="back"/>{kind === 'tv' ? 'Series' : 'Films'}</a>
    <div className="title-head">
      <Art name={t.name} poster={t.poster}/>
      <div>
        <h1>{t.name}</h1>
        <p className="meta">{[t.year, t.profile_name, formatSize(t.size ?? 0)].filter(Boolean).join(', ')}</p>
        <p className="meta">{kind === 'tv'
          ? `${aired.filter(e => e.path).length} of ${aired.length} aired episodes on disk`
          : file?.exists ? 'On disk' : 'Not on disk yet'}</p>
        <p className="meta path">{t.path}</p>
      </div>
    </div>
    {t.overview && <p className="overview">{t.overview}</p>}
    <div className="actions">
      {admin && <>
        <button className="button primary" disabled={busy} onClick={() => search({title: id, name: t.name})}>{busy ? 'Working…' : kind === 'tv' ? 'Search missing' : 'Search'}</button>
        {kind === 'movie' && <button className="button" onClick={() => setReleases({title: id, name: t.name})}>Browse releases</button>}
        <button className="button" aria-pressed={t.monitored} onClick={() => monitor(!t.monitored)}>{t.monitored ? 'Monitored' : 'Not monitored'}</button>
        <button className="button" onClick={() => setPanel('edit')}>Manage</button>
      </>}
      <button className="button" onClick={() => setPanel('cast')}>Cast</button>
    </div>
    <Notice message={message} failed={failed}/>

    {kind === 'movie' && <>
      <h2>File</h2>
      {file ? <FileCard file={file} admin={admin} act={act}/> : <p className="empty">No file yet.</p>}
    </>}

    {kind === 'tv' && <>
      <h2>Seasons and episodes</h2>
      {episodes.data && !seasons.length && <p className="empty">No episodes yet. Use Manage, then Refresh metadata.</p>}
      {seasons.map((season, index) => {
        const list = episodes.data!.filter(e => e.season === season);
        const have = list.filter(e => e.path).length;
        const name = season === 0 ? 'Specials' : `Season ${season}`;
        return <details className="group season" key={season} open={index === 0}>
          <summary><span><strong>{name}</strong><small>{have} of {list.length} on disk</small></span></summary>
          <div className="group-body">
            {admin && <div className="actions">
              <button className="button" disabled={busy} onClick={() => search({title: id, name: `${t.name}, ${name}`, season})}>Search season</button>
              <button className="button" onClick={() => setReleases({title: id, name: `${t.name}, ${name}`, season})}>Browse season packs</button>
              <label className="check"><input type="checkbox" checked={list.every(e => e.monitored)} onChange={e => monitor(e.target.checked, season)}/>Monitor season</label>
            </div>}
            {list.map(ep => {
              const onDisk = t.files.find(f => f.season === ep.season && f.episode === ep.number);
              const state = onDisk?.exists ? 'have' : ep.missing ? 'missing' : ep.air_date > today() || !ep.air_date ? 'later' : 'skipped';
              const code = episodeCode(ep.season, ep.number);
              return <div className="episode" key={ep.number} data-state={state}>
                {admin && <input type="checkbox" aria-label={'Monitor ' + code} checked={ep.monitored} onChange={e => monitor(e.target.checked, ep.season, ep.number)}/>}
                <div className="episode-text">
                  <strong><span className="number">{ep.number}</span>{ep.name}</strong>
                  <small>{formatDay(ep.air_date)}</small>
                  {onDisk && <details className="on-disk">
                    <summary><span className="pill good">{[onDisk.quality || 'Unknown quality', formatSize(onDisk.size)].filter(Boolean).join(', ')}</span></summary>
                    <FileCard file={onDisk} admin={admin} act={act}/>
                  </details>}
                  {!onDisk && <span className={state === 'missing' ? 'pill bad' : 'pill'}>{state === 'missing' ? 'Missing' : state === 'later' ? 'Not aired' : 'Not monitored'}</span>}
                </div>
                {admin && state !== 'later' && <div className="episode-actions">
                  <button className="icon-button" aria-label={'Search for ' + code} disabled={busy} onClick={() => search({title: id, name: `${t.name} ${code}`, season: ep.season, episode: ep.number})}><Icon name="search"/></button>
                  <button className="icon-button" aria-label={'Browse releases for ' + code} onClick={() => setReleases({title: id, name: `${t.name} ${code}`, season: ep.season, episode: ep.number})}><Icon name="list"/></button>
                </div>}
              </div>;
            })}
          </div>
        </details>;
      })}
    </>}

    {releases && <ReleaseSheet target={releases} onClose={() => { setReleases(null); reload(); }}/>}
    {panel === 'edit' && <Manage title={t} kind={kind} onClose={() => { setPanel(''); reload(); }} back={back}/>}
    {panel === 'cast' && <Cast id={id} onClose={() => setPanel('')}/>}
  </section>;
}

function FileCard({file, admin, act}: {file: File; admin: boolean; act: (a: () => Promise<string | void>) => void}) {
  const [deleting, setDeleting] = useState(false);
  return <div className="file-card">
    <strong>{fileName(file.path)}</strong>
    <small>{folderName(file.path)}</small>
    <small>{file.exists ? [file.quality || 'Unknown quality', formatSize(file.size)].filter(Boolean).join(', ') : 'No longer on disk'}</small>
    {admin && <div className="actions">
      <button className="button" onClick={() => act(async () => { await api('/api/files/unmatch', {path: file.path}); return 'Unmatched. The file is still on disk.'; })}>Unmatch</button>
      {file.exists && <button className="button danger" onClick={() => setDeleting(true)}>Delete file</button>}
    </div>}
    {deleting && <Confirm title="Delete this file?" action="Delete file" onClose={() => setDeleting(false)}
      onConfirm={() => act(async () => { await api('/api/files/delete', {path: file.path}); return 'File deleted'; })}>
      <p className="path">{file.path}</p><p>It is removed from disk and cannot be recovered.</p>
    </Confirm>}
  </div>;
}

/** The less common things: profile, folder, naming and removal. */
function Manage({title, kind, back, onClose}: {title: Detail; kind: string; back: string; onClose: () => void}) {
  const profiles = useLoad<Profile[]>('/api/profiles?kind=' + kind);
  const roots = useLoad<Root[]>('/api/libraries');
  const {message, failed, busy, run} = useAction();
  const [renames, setRenames] = useState<{from: string; to: string}[] | null>(null);
  const [profile, setProfile] = useState(title.profile);
  const [path, setPath] = useState(title.path ?? '');
  const [withFiles, setWithFiles] = useState(false);
  const [removing, setRemoving] = useState(false);
  const base = '/api/media/' + title.id;
  return <Sheet label={'Manage ' + title.name} onClose={onClose}>
    <h2>Manage {title.name}</h2>
    <Notice message={message} failed={failed}/>
    <label>Quality profile<select value={profile} onChange={e => {
      const value = Number(e.target.value);
      run(async () => { await api(base + '/monitoring', {profile: value}); setProfile(value); return 'Profile saved'; });
    }}>{profiles.data?.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}</select></label>
    <label>Folder for new files<select value={path} onChange={e => {
      const value = e.target.value;
      run(async () => { await api(base + '/folder', {path: value}); setPath(value); return 'Folder saved. Use Preview rename to move existing files.'; });
    }}>{roots.data?.filter(r => r.kind === 'mixed' || r.kind === (kind === 'tv' ? 'television' : 'movies')).map(r => <option key={r.path}>{r.path}</option>)}</select></label>
    <div className="actions">
      <button className="button" disabled={busy} onClick={() => run(async () => { await api(base + '/refresh', {}); return 'Metadata refreshed'; })}>Refresh metadata</button>
      <button className="button" disabled={busy} onClick={() => run(async () => { setRenames(await api(base + '/rename') ?? []); })}>Preview rename</button>
    </div>
    {renames && !renames.length && <p className="meta">Every file already follows your naming settings.</p>}
    {!!renames?.length && <div className="panel">
      {renames.map(r => <p className="path" key={r.from}>{fileName(r.from)}<br/><strong>{r.to}</strong></p>)}
      <button className="button primary" disabled={busy} onClick={() => run(async () => {
        const done = await api(base + '/rename', {});
        setRenames(null);
        return `${done.renamed} renamed`;
      })}>Rename {renames.length}</button>
    </div>}
    <h3>Remove</h3>
    <label className="check"><input type="checkbox" checked={withFiles} onChange={e => setWithFiles(e.target.checked)}/>Also delete its files from disk</label>
    <button className="button danger" onClick={() => setRemoving(true)}>Remove {kind === 'tv' ? 'series' : 'film'}</button>
    {removing && <Confirm title={`Remove ${title.name}?`} action="Remove" onClose={() => setRemoving(false)} onConfirm={() => run(async () => {
      await api(base + '?files=' + withFiles, undefined, 'DELETE');
      location.hash = back;
    })}>
      <p>{withFiles ? 'The title and its files are deleted. Files cannot be recovered.' : 'The title is removed from CINR. Its files stay on disk.'}</p>
    </Confirm>}
  </Sheet>;
}

function Cast({id, onClose}: {id: number; onClose: () => void}) {
  const {data, error} = useLoad<any>(`/api/media/${id}/details`);
  return <Sheet label="Cast" onClose={onClose}>
    <h2>Cast</h2>
    <p role="status">{error}</p>
    {data?.seasons?.map((s: any) => <p key={s.id}>{s.name}, {s.episode_count} episodes</p>)}
    <p>{data?.credits?.cast?.slice(0, 12).map((c: any) => c.name).join(', ')}</p>
  </Sheet>;
}
