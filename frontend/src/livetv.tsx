import React, {useEffect, useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Confirm, Notice, Sheet} from './ui';

type Playlist = {id: number; name: string; kind: string; host: string; username?: string; channels: number; streams: number; max_connections?: number; has_guide: boolean; refreshed: number; error?: string};
type Channel = {key: string; name: string; category: string; favourite: boolean; hidden: boolean; qualities: {label: string}[]};
type Category = {name: string; channels: number; hidden: boolean};
type TV = {id: number; name: string; platform: string; seen: number};
type Server = {id: number; kind: string; name: string; url: string};

const when = (seconds: number) => seconds ? new Date(seconds * 1000).toLocaleString(undefined, {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit'}) : 'never';
const platforms: Record<string, string> = {tizen: 'Samsung', webos: 'LG', androidtv: 'Android TV', firetv: 'Fire TV', tvos: 'Apple TV'};
const platform = (id: string) => platforms[id] ?? id;
const views = [['playlists', 'Playlists'], ['tvs', 'TVs'], ['servers', 'Media servers']] as const;

export function LiveTV({liveTV, code}: {liveTV: boolean; code?: string}) {
  const [view, setView] = useState<string>(code || !liveTV ? 'tvs' : 'playlists');
  return <section className="livetv">
    <div className="page-head"><h1>{liveTV ? 'Live TV' : 'Your TVs'}</h1></div>
    <div className="chips tabs" role="group" aria-label="Live TV view">
      {views.filter(v => liveTV || v[0] !== 'playlists').map(([value, label]) => <button key={value} aria-pressed={view === value} onClick={() => setView(value)}>{label}</button>)}
    </div>
    {view === 'playlists' && <Playlists/>}
    {view === 'tvs' && <TVs code={code}/>}
    {view === 'servers' && <Servers/>}
  </section>;
}

function Playlists() {
  const {data, reload} = useLoad<Playlist[]>('/api/playlists');
  const [form, setForm] = useState<any>(null);
  const [open, setOpen] = useState<Playlist | null>(null);
  const [removing, setRemoving] = useState<Playlist | null>(null);
  const {message, failed, busy, run} = useAction();
  const blank = {id: 0, name: '', kind: 'xtream', url: '', username: '', password: '', guide_url: ''};
  const edit = form ?? (data && !data.length ? blank : null);
  return <>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(p => <article className="tile" key={p.id}>
      <h3>{p.name}</h3>
      <p className="meta">{p.channels} channels from {p.streams} streams. {p.host}</p>
      <p className="meta">Updated {when(p.refreshed)}{p.has_guide ? ', with TV guide' : ''}</p>
      {p.error && <p className="reason">{p.error}</p>}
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
      </div>
      <div className="actions"><button className="button primary" disabled={busy}>{busy ? 'Loading channels…' : 'Save playlist'}</button>{form && <button type="button" className="button" onClick={() => setForm(null)}>Cancel</button>}</div>
    </form>}
    {open && <Channels playlist={open} onClose={() => { setOpen(null); reload(); }}/>}
    {removing && <Confirm title={`Remove ${removing.name}?`} action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/playlists/' + removing.id, undefined, 'DELETE'); await reload(); return 'Playlist removed'; })}>
      <p>Your TVs stop showing its channels.</p>
    </Confirm>}
  </>;
}

/** Search, favourite, hide, and merge or split the quality versions of channels. */
function Channels({playlist, onClose}: {playlist: Playlist; onClose: () => void}) {
  const base = '/api/playlists/' + playlist.id;
  const [typed, setTyped] = useState('');
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<string | null>(null);
  const [limit, setLimit] = useState(60);
  const params = new URLSearchParams();
  if (query) params.set('q', query);
  if (category !== null) params.set('category', category);
  const channels = useLoad<Channel[]>(`${base}/channels?${params}`);
  const categories = useLoad<Category[]>(base + '/categories');
  const [picked, setPicked] = useState<string[]>([]);
  const {message, failed, run} = useAction();
  useEffect(() => { const t = setTimeout(() => { setQuery(typed.trim()); setLimit(60); }, 300); return () => clearTimeout(t); }, [typed]);
  const act = (action: () => Promise<string | void>) => run(async () => { const said = await action(); await Promise.all([channels.reload(), categories.reload()]); return said; });
  const edit = (c: Channel, change: object) => act(async () => { await api(`${base}/channels/${encodeURIComponent(c.key)}`, change); });
  const current = categories.data?.find(c => c.name === category);

  return <Sheet label={playlist.name + ' channels'} onClose={onClose}>
    <h2>{playlist.name}</h2>
    <Notice message={message || channels.error} failed={failed || !!channels.error}/>
    <div className="search-row"><input type="search" aria-label="Search channels" placeholder="Search channels" value={typed} onChange={e => setTyped(e.target.value)}/></div>
    <label>Group<select value={category === null ? 'all' : 'g:' + category} onChange={e => { setCategory(e.target.value === 'all' ? null : e.target.value.slice(2)); setLimit(60); }}>
      <option value="all">All groups</option>
      {categories.data?.map(c => <option key={c.name} value={'g:' + c.name}>{c.name || 'No group'} ({c.channels}){c.hidden ? ', hidden' : ''}</option>)}
    </select></label>
    {current && <button className="button" onClick={() => act(async () => { await api(base + '/categories', {name: current.name, hidden: !current.hidden}); })}>{current.hidden ? 'Show this group' : 'Hide this group'}</button>}
    {picked.length > 1 && <button className="button primary" onClick={() => act(async () => { await api(base + '/merge', {channels: picked}); setPicked([]); return 'Channels merged'; })}>Merge {picked.length} into one channel</button>}
    {channels.data && <p className="meta">{channels.data.length} channels. Tick two or more to merge them.</p>}
    {channels.data?.slice(0, limit).map(c => <div className={c.hidden ? 'channel-row hidden' : 'channel-row'} key={c.key}>
      <input type="checkbox" aria-label={'Select ' + c.name} checked={picked.includes(c.key)} onChange={e => setPicked(e.target.checked ? [...picked, c.key] : picked.filter(k => k !== c.key))}/>
      <div>
        <strong>{c.name}</strong>
        <small>{c.qualities.map(q => q.label).join(', ')}{c.category && ' in ' + c.category}</small>
        <div className="actions">
          <button className="button" aria-pressed={c.favourite} onClick={() => edit(c, {favourite: !c.favourite})}>{c.favourite ? 'Favourite' : 'Add to favourites'}</button>
          <button className="button" onClick={() => edit(c, {hidden: !c.hidden})}>{c.hidden ? 'Show' : 'Hide'}</button>
          {c.qualities.length > 1 && <button className="button" onClick={() => act(async () => { await api(`${base}/channels/${encodeURIComponent(c.key)}/split`, {}); return 'Split into separate channels'; })}>Split</button>}
        </div>
      </div>
    </div>)}
    {(channels.data?.length ?? 0) > limit && <button className="button" onClick={() => setLimit(limit + 60)}>Show more</button>}
  </Sheet>;
}

function TVs({code}: {code?: string}) {
  const {data, reload} = useLoad<TV[]>('/api/devices', 10000);
  const [typed, setTyped] = useState(code ?? '');
  const [pairing, setPairing] = useState<{code: string; name: string; platform: string; address: string} | null>(null);
  const [name, setName] = useState('');
  const [removing, setRemoving] = useState<TV | null>(null);
  const {message, failed, busy, run} = useAction();
  const find = (value: string) => run(async () => {
    const found = await api('/api/pair/' + encodeURIComponent(value.trim()));
    setPairing({...found, code: value.trim()}); setName(found.name);
  });
  useEffect(() => { if (code) find(code); }, [code]);
  const decide = (approve: boolean) => run(async () => {
    await api('/api/pair/' + (approve ? 'approve' : 'deny'), {user_code: pairing!.code, name});
    setPairing(null); setTyped('');
    // The TV collects its login a few seconds later.
    setTimeout(reload, 6000);
    return approve ? 'Approved. Your TV will sign in within a few seconds.' : 'Refused';
  });

  return <>
    <Notice message={message} failed={failed}/>
    {!pairing && <form className="panel pair" onSubmit={e => { e.preventDefault(); find(typed); }}>
      <h3>Link a TV</h3>
      <p>Open CINR on the TV, then type the code it shows.</p>
      <div className="search-row">
        <input className="code" aria-label="Code on the TV" placeholder="ABCD-EFGH" autoCapitalize="characters" autoCorrect="off" spellCheck={false} maxLength={9} value={typed} onChange={e => setTyped(e.target.value.toUpperCase())}/>
        <button className="button primary" disabled={busy || typed.trim().length < 8}>Continue</button>
      </div>
    </form>}
    {pairing && <div className="panel pair">
      <h3>Is this your TV?</h3>
      <p className="meta">{platform(pairing.platform)} at {pairing.address}, showing {pairing.code}</p>
      <label>Name<input value={name} onChange={e => setName(e.target.value)}/></label>
      <p>Only approve a TV in front of you. It will be able to watch your channels.</p>
      <div className="actions">
        <button className="button primary" disabled={busy} onClick={() => decide(true)}>Approve</button>
        <button className="button" disabled={busy} onClick={() => decide(false)}>This is not mine</button>
      </div>
    </div>}
    <h2>Linked TVs</h2>
    {data && !data.length && <p className="empty">No TVs linked yet.</p>}
    <div className="tiles">{data?.map(t => <article className="tile" key={t.id}>
      <h3>{t.name}</h3>
      <p className="meta">{platform(t.platform)}, last seen {when(t.seen)}</p>
      <button className="button" onClick={() => setRemoving(t)}>Unlink</button>
    </article>)}</div>
    {removing && <Confirm title={`Unlink ${removing.name}?`} action="Unlink" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/devices/' + removing.id, undefined, 'DELETE'); await reload(); return 'TV unlinked'; })}>
      <p>It is signed out and needs a new code to come back.</p>
    </Confirm>}
  </>;
}

function Servers() {
  const {data, reload} = useLoad<Server[]>('/api/media-servers');
  const blank = {id: 0, kind: 'silo', name: 'Silo', url: ''};
  const [form, setForm] = useState<Server | null>(null);
  const {message, failed, busy, run} = useAction();
  const names: Record<string, string> = {silo: 'Silo', jellyfin: 'Jellyfin', emby: 'Emby'};
  const edit = form ?? (data && !data.length ? blank : null);
  return <>
    <p className="lead">Your TVs show these. Each TV signs in to the server itself, so CINR keeps no login.</p>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(s => <article className="tile" key={s.id}>
      <h3>{s.name}</h3>
      <p className="meta path">{names[s.kind]}, {s.url}</p>
      <div className="actions">
        <button className="button" onClick={() => setForm(s)}>Edit</button>
        <button className="button" onClick={() => run(async () => { await api('/api/media-servers/' + s.id, undefined, 'DELETE'); await reload(); return s.name + ' removed'; })}>Remove</button>
      </div>
    </article>)}</div>
    {!edit && <button className="button" onClick={() => setForm(blank)}>Add media server</button>}
    {edit && <form className="panel" onSubmit={e => { e.preventDefault(); run(async () => {
      await api('/api/media-servers', edit);
      setForm(null); await reload();
      return 'Server saved';
    }); }}>
      <h3>{edit.id ? 'Edit ' + edit.name : 'New media server'}</h3>
      <div className="form-grid">
        <label>Server<select value={edit.kind} onChange={e => setForm({...edit, kind: e.target.value, name: names[e.target.value]})}>{Object.entries(names).map(([v, n]) => <option key={v} value={v}>{n}</option>)}</select></label>
        <label>Name<input value={edit.name} onChange={e => setForm({...edit, name: e.target.value})}/></label>
        <label>Address your TV can reach<input type="url" placeholder="http://192.168.1.10:8096" value={edit.url} onChange={e => setForm({...edit, url: e.target.value})}/></label>
      </div>
      <div className="actions"><button className="button primary" disabled={busy}>Save server</button>{form && <button type="button" className="button" onClick={() => setForm(null)}>Cancel</button>}</div>
    </form>}
  </>;
}
