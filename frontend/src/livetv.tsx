import React, {useEffect, useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Channels} from './channels';
import {Confirm, Notice, Sheet} from './ui';
import {Connection, VPN, type Location} from './vpn';

type Playlist = {id: number; name: string; kind: string; host: string; username?: string; channels: number; streams: number; max_connections?: number; has_guide: boolean; refreshed: number; error?: string; vpn: number};
type TV = {id: number; name: string; platform: string; seen: number};
type Server = {id: number; kind: string; name: string; url: string};

const when = (seconds: number) => seconds ? new Date(seconds * 1000).toLocaleString(undefined, {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit'}) : 'never';
const platforms: Record<string, string> = {tizen: 'Samsung', webos: 'LG', androidtv: 'Android TV', firetv: 'Fire TV', tvos: 'Apple TV'};
const platform = (id: string) => platforms[id] ?? id;
const views = [['playlists', 'Playlists'], ['tvs', 'TVs'], ['servers', 'Media servers'], ['vpn', 'VPN']] as const;

export function LiveTV({liveTV, vpn = false, code}: {liveTV: boolean; vpn?: boolean; code?: string}) {
  const [chosen, setView] = useState<string | null>(code ? 'tvs' : null);
  // Whether Live TV is on is not known until the modules have loaded.
  const view = chosen ?? (liveTV ? 'playlists' : 'tvs');
  return <section className="livetv">
    <div className="page-head"><h1>{liveTV ? 'Live TV' : 'Your TVs'}</h1></div>
    <div className="chips tabs" role="group" aria-label="Live TV view">
      {views.filter(v => v[0] === 'vpn' ? liveTV && vpn : liveTV || v[0] !== 'playlists').map(([value, label]) => <button key={value} aria-pressed={view === value} onClick={() => setView(value)}>{label}</button>)}
    </div>
    {view === 'playlists' && <Playlists vpn={vpn}/>}
    {view === 'tvs' && <TVs code={code}/>}
    {view === 'servers' && <Servers/>}
    {view === 'vpn' && vpn && <VPN/>}
  </section>;
}

function Playlists({vpn}: {vpn: boolean}) {
  const {data, reload} = useLoad<Playlist[]>('/api/playlists');
  const locations = useLoad<Location[]>(vpn ? '/api/vpn' : null).data ?? [];
  const [form, setForm] = useState<any>(null);
  const [open, setOpen] = useState<Playlist | null>(null);
  const [removing, setRemoving] = useState<Playlist | null>(null);
  const {message, failed, busy, run} = useAction();
  const blank = {id: 0, name: '', kind: 'xtream', url: '', username: '', password: '', guide_url: '', vpn: 0};
  const edit = form ?? (data && !data.length ? blank : null);
  return <>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(p => <article className="tile" key={p.id}>
      <h3>{p.name}</h3>
      <p className="meta">{p.channels} channels from {p.streams} streams. {p.host}</p>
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
  </>;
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
