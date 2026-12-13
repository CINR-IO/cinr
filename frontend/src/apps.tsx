import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {clientKinds} from './acquisition';
import {Confirm, Notice} from './ui';

type Kind = {id: string; name: string; module: string; fields: string[]; enabled: boolean};
type Connection = {id: number; app: string; name: string; url: string; api_key?: string; username?: string; password?: string; category?: string};

const moduleName: Record<string, string> = {
  series: 'Series', movies: 'Films', comics: 'Comics', audiobooks: 'Audiobooks',
  downloads: 'Downloads', management: 'Management', players: 'Media players',
};
const fieldName: Record<string, string> = {api_key: 'API key', username: 'Username', password: 'Password'};

/** Other people's apps that CINR manages. Download clients have their own screen. */
export function Apps() {
  const kinds = useLoad<Kind[]>('/api/apps');
  const connections = useLoad<Connection[]>('/api/connections');
  const [edit, setEdit] = useState<Connection | null>(null);
  const [removing, setRemoving] = useState<Connection | null>(null);
  const {message, failed, busy, run} = useAction();
  const available = (kinds.data ?? []).filter(k => k.enabled && !clientKinds[k.id]);
  const kind = kinds.data?.find(k => k.id === edit?.app);
  const mine = (connections.data ?? []).filter(c => !clientKinds[c.app]);
  return <section>
    <p>Connect Sonarr, Radarr, players and tools you already run. Switch their module on first.</p>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{mine.map(c => <article className="tile" key={c.id}>
      <h3>{c.name}</h3>
      <p className="meta path">{kinds.data?.find(k => k.id === c.app)?.name ?? c.app}, {c.url}</p>
      <div className="actions">
        <button className="button" disabled={busy} onClick={() => run(async () => { const r = await api(`/api/connections/${c.id}/test`, {}); return `${c.name} answered${r?.version ? ', version ' + r.version : ''}`; })}>Test</button>
        <button className="button" onClick={() => setEdit({...c, api_key: '', username: '', password: ''})}>Edit</button>
        <button className="button" onClick={() => setRemoving(c)}>Remove</button>
      </div>
    </article>)}</div>
    {!edit && kinds.data && (available.length
      ? <label>Connect an app<select value="" onChange={e => {
          const k = available.find(x => x.id === e.target.value)!;
          setEdit({id: 0, app: k.id, name: k.name, url: ''});
        }}><option value="">Choose an app</option>
          {available.map(k => <option key={k.id} value={k.id}>{k.name} ({moduleName[k.module] ?? k.module})</option>)}
        </select></label>
      : <p className="empty">Every module that uses outside apps is off.</p>)}
    {edit && <form className="panel" onSubmit={e => { e.preventDefault(); run(async () => {
      await api('/api/connections', edit);
      setEdit(null); await connections.reload();
      return `${edit.name} saved`;
    }); }}>
      <h3>{edit.id ? 'Edit ' + edit.name : 'Connect ' + (kind?.name ?? edit.app)}</h3>
      <div className="form-grid">
        <label>Name<input value={edit.name} onChange={e => setEdit({...edit, name: e.target.value})}/></label>
        <label>Address<input type="url" placeholder="http://192.168.1.10:8096" value={edit.url} onChange={e => setEdit({...edit, url: e.target.value})}/></label>
        {kind?.fields.map(field => {
          const key = field as 'api_key' | 'username' | 'password';
          return <label key={field}>{fieldName[field] ?? field}<input type={field === 'username' ? 'text' : 'password'} autoComplete="off"
            placeholder={edit.id ? 'Leave blank to keep' : ''} value={edit[key] ?? ''} onChange={e => setEdit({...edit, [key]: e.target.value})}/></label>;
        })}
      </div>
      <div className="actions"><button className="button primary" disabled={busy}>Save connection</button><button type="button" className="button" onClick={() => setEdit(null)}>Cancel</button></div>
    </form>}
    {removing && <Confirm title={`Remove ${removing.name}?`} action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/connections/' + removing.id, undefined, 'DELETE'); await connections.reload(); return 'Connection removed'; })}>
      <p>Nothing changes in the app itself.</p>
    </Confirm>}
  </section>;
}
