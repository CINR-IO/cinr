import React, {useEffect, useState} from 'react';
import {api, useAction, useLoad} from './api';
import {categoryIDs} from './format';
import {Confirm, Notice} from './ui';

type Indexer = {id: number; name: string; url: string; api_key: string; protocol: string; categories: number[]; enabled: boolean};
type Client = {id: number; name: string; url: string; kind: string; api_key?: string; username?: string; password?: string; category: string; remote_path: string; local_path: string};

const blankIndexer: Indexer = {id: 0, name: '', url: '', api_key: '', protocol: 'usenet', categories: [2000, 5000], enabled: true};
const blankClient: Client = {id: 0, name: 'SABnzbd', url: '', kind: 'sabnzbd', api_key: '', username: '', password: '', category: 'cinr', remote_path: '', local_path: ''};

export const clientKinds: Record<string, {name: string; fields: string[]; hint: string}> = {
  sabnzbd: {name: 'SABnzbd', fields: ['api_key'], hint: 'http://sabnzbd:8080'},
  nzbget: {name: 'NZBGet', fields: ['username', 'password'], hint: 'http://nzbget:6789'},
  qbittorrent: {name: 'qBittorrent', fields: ['username', 'password'], hint: 'http://qbittorrent:8080'},
  transmission: {name: 'Transmission', fields: ['username', 'password'], hint: 'http://transmission:9091'},
  deluge: {name: 'Deluge', fields: ['password'], hint: 'http://deluge:8112'},
};

export function Indexers() {
  const {data, reload} = useLoad<Indexer[]>('/api/indexers');
  const [edit, setEdit] = useState<Indexer | null>(null);
  const [removing, setRemoving] = useState<Indexer | null>(null);
  const {message, failed, busy, run} = useAction();
  // With nothing saved yet the form is shown; after that it opens on request.
  const form = edit ?? (data && !data.length ? blankIndexer : null);
  return <section className="acquisition">
    <p className="lead">Newznab and Torznab addresses, directly or through Prowlarr.</p>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(x => <article className="tile" key={x.id}>
      <h3>{x.name}</h3>
      <p className="meta">{x.protocol === 'usenet' ? 'Usenet' : 'Torrent'}, {x.enabled ? 'on' : 'off'}</p>
      <div className="actions">
        <button className="button" disabled={busy} onClick={() => run(async () => { await api(`/api/indexers/${x.id}/test`, {}); return x.name + ': connection successful'; })}>Test</button>
        <button className="button" onClick={() => setEdit({...x, api_key: ''})}>Edit</button>
        <button className="button" onClick={() => setRemoving(x)}>Remove</button>
      </div>
    </article>)}</div>
    {!form && <button className="button" onClick={() => setEdit(blankIndexer)}>Add indexer</button>}
    {form && <form className="panel" onSubmit={e => { e.preventDefault(); run(async () => {
      await api('/api/indexers', form);
      setEdit(null);
      await reload();
      return 'Indexer saved';
    }); }}>
      <h3>{form.id ? 'Edit ' + form.name : 'New indexer'}</h3>
      <div className="form-grid">
        <label>Name<input value={form.name} onChange={e => setEdit({...form, name: e.target.value})}/></label>
        <label>API address<input type="url" placeholder="http://prowlarr:9696/1/api" value={form.url} onChange={e => setEdit({...form, url: e.target.value})}/></label>
        <label>API key<input type="password" autoComplete="new-password" placeholder={form.id ? 'Leave blank to keep' : ''} value={form.api_key || ''} onChange={e => setEdit({...form, api_key: e.target.value})}/></label>
        <label>Type<select value={form.protocol} onChange={e => setEdit({...form, protocol: e.target.value})}><option value="usenet">Usenet (Newznab)</option><option value="torrent">Torrent (Torznab)</option></select></label>
        <label>Category numbers<input inputMode="numeric" value={form.categories?.join(',') ?? ''} onChange={e => setEdit({...form, categories: categoryIDs(e.target.value)})}/></label>
      </div>
      <label className="check"><input type="checkbox" checked={form.enabled} onChange={e => setEdit({...form, enabled: e.target.checked})}/>Enabled</label>
      <div className="actions"><button className="button primary" disabled={busy}>Save indexer</button>{edit && <button type="button" className="button" onClick={() => setEdit(null)}>Cancel</button>}</div>
    </form>}
    {removing && <Confirm title={`Remove ${removing.name}?`} action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/indexers/' + removing.id, undefined, 'DELETE'); await reload(); return 'Indexer removed'; })}>
      <p>CINR stops searching it.</p>
    </Confirm>}
  </section>;
}

export function DownloadClients() {
  const {data, reload} = useLoad<Client[]>('/api/download-clients');
  const [edit, setEdit] = useState<Client | null>(null);
  const [removing, setRemoving] = useState<Client | null>(null);
  const {message, failed, busy, run} = useAction();
  const form = edit ?? (data && !data.length ? blankClient : null);
  const kind = clientKinds[form?.kind ?? 'sabnzbd'] ?? clientKinds.sabnzbd;
  return <section className="acquisition">
    <p className="lead">Where CINR sends what it finds.</p>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(x => <article className="tile" key={x.id}>
      <h3>{x.name}</h3>
      <p className="meta">{clientKinds[x.kind]?.name ?? x.kind}, category {x.category}</p>
      <div className="actions">
        <button className="button" disabled={busy} onClick={() => run(async () => { await api(`/api/download-clients/${x.id}/test`, {}); return x.name + ': connection successful'; })}>Test</button>
        <button className="button" onClick={() => setEdit({...x})}>Edit</button>
        <button className="button" onClick={() => setRemoving(x)}>Remove</button>
      </div>
    </article>)}</div>
    {!form && <button className="button" onClick={() => setEdit(blankClient)}>Add download client</button>}
    {form && <form className="panel" onSubmit={e => { e.preventDefault(); run(async () => {
      await api('/api/download-clients', form);
      setEdit(null);
      await reload();
      return 'Download client saved';
    }); }}>
      <h3>{form.id ? 'Edit ' + form.name : 'New download client'}</h3>
      <div className="form-grid">
        <label>Client<select value={form.kind} onChange={e => setEdit({...form, kind: e.target.value, name: form.id ? form.name : clientKinds[e.target.value].name})}>
          {Object.entries(clientKinds).map(([id, k]) => <option key={id} value={id}>{k.name}</option>)}
        </select></label>
        <label>Name<input value={form.name} onChange={e => setEdit({...form, name: e.target.value})}/></label>
        <label>Address<input type="url" placeholder={kind.hint} value={form.url} onChange={e => setEdit({...form, url: e.target.value})}/></label>
        {kind.fields.includes('api_key') && <label>API key<input type="password" autoComplete="new-password" placeholder={form.id ? 'Leave blank to keep' : ''} value={form.api_key || ''} onChange={e => setEdit({...form, api_key: e.target.value})}/></label>}
        {kind.fields.includes('username') && <label>Username<input autoComplete="off" placeholder={form.id ? 'Leave blank to keep' : ''} value={form.username || ''} onChange={e => setEdit({...form, username: e.target.value})}/></label>}
        {kind.fields.includes('password') && <label>Password<input type="password" autoComplete="new-password" placeholder={form.id ? 'Leave blank to keep' : ''} value={form.password || ''} onChange={e => setEdit({...form, password: e.target.value})}/></label>}
        <label>Category<input value={form.category} onChange={e => setEdit({...form, category: e.target.value})}/></label>
      </div>
      <details><summary>Paths differ between containers</summary>
        <div className="form-grid">
          <label>Download folder as the client sees it<input placeholder="/data/downloads" value={form.remote_path || ''} onChange={e => setEdit({...form, remote_path: e.target.value})}/></label>
          <label>The same folder as CINR sees it<input placeholder="/downloads" value={form.local_path || ''} onChange={e => setEdit({...form, local_path: e.target.value})}/></label>
        </div>
      </details>
      <div className="actions"><button className="button primary" disabled={busy}>Save client</button>{edit && <button type="button" className="button" onClick={() => setEdit(null)}>Cancel</button>}</div>
    </form>}
    {removing && <Confirm title={`Remove ${removing.name}?`} action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/connections/' + removing.id, undefined, 'DELETE'); await reload(); return 'Download client removed'; })}>
      <p>Downloads already in the client are left alone.</p>
    </Confirm>}
  </section>;
}

export function AutomaticSearch() {
  const [settings, setSettings] = useState({enabled: false, usenet_client: 0, torrent_client: 0});
  const [clients, setClients] = useState<Client[]>([]);
  const {message, failed, busy, run} = useAction();
  useEffect(() => { run(async () => {
    const [s, c] = await Promise.all([api('/api/search-automation'), api('/api/download-clients')]);
    setSettings(s); setClients(c ?? []);
  }); }, []);
  const torrent = (kind: string) => ['qbittorrent', 'transmission', 'deluge'].includes(kind);
  return <section>
    <p>Every 15 minutes CINR looks for what is wanted: missing episodes and films, and upgrades below your cutoff. One title is searched at most every six hours.</p>
    <Notice message={message} failed={failed}/>
    <label className="check"><input type="checkbox" checked={settings.enabled} onChange={e => setSettings({...settings, enabled: e.target.checked})}/>Enable automatic acquisition</label>
    <div className="form-grid">
      {(['usenet_client', 'torrent_client'] as const).map(key => <label key={key}>{key === 'usenet_client' ? 'Usenet client' : 'Torrent client'}
        <select value={settings[key]} onChange={e => setSettings({...settings, [key]: Number(e.target.value)})}>
          <option value={0}>None</option>
          {clients.filter(c => torrent(c.kind) === (key === 'torrent_client')).map(c => <option key={c.id} value={c.id}>{c.name}</option>)}
        </select>
      </label>)}
    </div>
    <div className="actions">
      <button className="button primary" disabled={busy} onClick={() => run(async () => { await api('/api/search-automation', settings); return 'Saved'; })}>Save</button>
      <button className="button" disabled={busy} onClick={() => run(async () => { await api('/api/search-automation/run', {}); return 'Search finished'; })}>Run now</button>
    </div>
  </section>;
}

/** Kept for the older screens that still use it. */
export async function request(path: string, body?: unknown) { return api(path, body); }
