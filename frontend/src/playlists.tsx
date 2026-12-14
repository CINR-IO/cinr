import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Channels} from './channels';
import {Confirm, Notice} from './ui';
import {Connection, type Location} from './vpn';
import {when} from './tvs';

export type Playlist = {id: number; name: string; kind: string; host: string; username?: string; channels: number; streams: number; movies: number; series: number; max_connections?: number; has_guide: boolean; refreshed: number; error?: string; vpn: number};

export function Playlists({admin}: {admin: boolean}) {
  const {data, reload} = useLoad<Playlist[]>('/api/playlists');
  const locations = useLoad<Location[]>(admin ? '/api/vpn' : null).data ?? [];
  const [form, setForm] = useState<any>(null);
  const [open, setOpen] = useState<Playlist | null>(null);
  const [removing, setRemoving] = useState<Playlist | null>(null);
  const {message, failed, busy, run} = useAction();
  const blank = {id: 0, name: '', kind: 'xtream', url: '', username: '', password: '', guide_url: '', vpn: 0};
  const edit = form ?? (data && !data.length ? blank : null);
  return <section className="livetv">
    <div className="page-head"><h1>Playlists</h1></div>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(p => <article className="tile" key={p.id}>
      <h3>{p.name}</h3>
      <p className="meta">{p.channels} channels from {p.streams} streams. {p.host}</p>
      {p.movies + p.series > 0 && <p className="meta">{p.movies} films and {p.series} series</p>}
      <p className="meta">Updated {when(p.refreshed)}{p.has_guide ? ', with TV guide' : ''}</p>
      {p.error && <p className="reason">{p.error}</p>}
      {locations.length > 0
        ? <Connection locations={locations} value={p.vpn} disabled={busy} onChange={location => run(async () => {
          const saved = await api<Playlist>(`/api/playlists/${p.id}/vpn`, {location});
          await reload();
          if (saved.error) throw Error(saved.error);
          return location ? `${p.name} now goes through ${locations.find(l => l.id === location)?.name}. Reload channels on your TVs.` : `${p.name} now connects directly. Reload channels on your TVs.`;
        })}/>
        : p.vpn > 0 && <p className="meta">Set to use a VPN</p>}
      <div className="actions">
        <button className="button primary" onClick={() => setOpen(p)}>Channels</button>
        <button className="button" disabled={busy} onClick={() => run(async () => { await api(`/api/playlists/${p.id}/refresh`, {}); await reload(); return p.name + ' updated'; })}>Refresh</button>
        <button className="button" onClick={() => setForm({...blank, id: p.id, name: p.name, kind: p.kind})}>Edit</button>
        <button className="button" onClick={() => setRemoving(p)}>Remove</button>
      </div>
    </article>)}</div>
    {!edit && <button className="button" onClick={() => setForm(blank)}>Add playlist</button>}
    {edit && <form className="panel" onSubmit={e => { e.preventDefault(); run(async () => {
      const {id, ...input} = edit;
      await api('/api/playlists' + (id ? '/' + id : ''), input);
      setForm(null); await reload();
      return 'Playlist saved';
    }); }}>
      <h3>{edit.id ? 'Edit ' + edit.name : 'New playlist'}</h3>
      <div className="chips" role="group" aria-label="Playlist type">
        {[['xtream', 'Xtream login'], ['m3u', 'M3U link']].map(([v, n]) => <button type="button" key={v} disabled={!!edit.id} aria-pressed={edit.kind === v} onClick={() => setForm({...edit, kind: v})}>{n}</button>)}
      </div>
      <div className="form-grid">
        <label>Name<input value={edit.name} onChange={e => setForm({...edit, name: e.target.value})}/></label>
        <label>{edit.kind === 'xtream' ? 'Server address' : 'Playlist link'}<input inputMode="url" autoCapitalize="none" placeholder={edit.id ? 'Leave blank to keep' : 'http://'} value={edit.url} onChange={e => setForm({...edit, url: e.target.value})}/></label>
        {edit.kind === 'xtream' && <>
          <label>Username<input autoComplete="off" autoCapitalize="none" placeholder={edit.id ? 'Leave blank to keep' : ''} value={edit.username} onChange={e => setForm({...edit, username: e.target.value})}/></label>
          <label>Password<input type="password" autoComplete="new-password" placeholder={edit.id ? 'Leave blank to keep' : ''} value={edit.password} onChange={e => setForm({...edit, password: e.target.value})}/></label>
        </>}
        <label>TV guide link (optional)<input inputMode="url" autoCapitalize="none" value={edit.guide_url} onChange={e => setForm({...edit, guide_url: e.target.value})}/></label>
        {!edit.id && locations.length > 0 && <Connection locations={locations} value={edit.vpn} onChange={location => setForm({...edit, vpn: location})}/>}
      </div>
      <div className="actions"><button className="button primary" disabled={busy}>{busy ? 'Loading channels…' : 'Save playlist'}</button>{form && <button type="button" className="button" onClick={() => setForm(null)}>Cancel</button>}</div>
    </form>}
    {open && <Channels playlist={open} onClose={() => { setOpen(null); reload(); }}/>}
    {removing && <Confirm title={`Remove ${removing.name}?`} action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/playlists/' + removing.id, undefined, 'DELETE'); await reload(); return 'Playlist removed'; })}>
      <p>Your TVs stop showing its channels.</p>
    </Confirm>}
  </section>;
}
