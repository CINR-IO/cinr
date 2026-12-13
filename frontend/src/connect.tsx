import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Notice} from './ui';

type Kind = {id: string; name: string; module: string; fields: string[]; enabled: boolean};
type Connection = {id: number; app: string; name: string; url: string; api_key?: string; username?: string; password?: string; category?: string};

// The container names and ports each app normally has.
const address: Record<string, string> = {
  sonarr: 'http://sonarr:8989', radarr: 'http://radarr:7878', prowlarr: 'http://prowlarr:9696',
  qbittorrent: 'http://qbittorrent:8080', sabnzbd: 'http://sabnzbd:8080', nzbget: 'http://nzbget:6789',
  transmission: 'http://transmission:9091', deluge: 'http://deluge:8112',
  jellyfin: 'http://jellyfin:8096', emby: 'http://emby:8096',
};
const whereKey: Record<string, string> = {
  sonarr: 'In Sonarr: Settings, General, API Key.', radarr: 'In Radarr: Settings, General, API Key.',
  prowlarr: 'In Prowlarr: Settings, General, API Key.', sabnzbd: 'In SABnzbd: Config, General, API Key.',
  jellyfin: 'In Jellyfin: Dashboard, API Keys.', emby: 'In Emby: Settings, API Keys.',
  qbittorrent: 'The username and password of its web page.',
};
const fieldName: Record<string, string> = {api_key: 'API key', username: 'Username', password: 'Password'};
const downloaders = ['qbittorrent', 'sabnzbd', 'nzbget', 'transmission', 'deluge'];

const groups: [string, string[]][] = [
  ['Series and films', ['sonarr', 'radarr']],
  ['Downloads', ['qbittorrent', 'sabnzbd', 'nzbget']],
  ['Media players', ['silo', 'jellyfin', 'emby']],
  ['Search', ['prowlarr']],
];

/** The setup step that connects the apps already running, one card each. */
export function ConnectApps({changed}: {changed: () => void}) {
  const kinds = useLoad<Kind[]>('/api/apps');
  const connections = useLoad<Connection[]>('/api/connections');
  const listed = groups.flatMap(g => g[1]);
  const others = (kinds.data ?? []).filter(k => !listed.includes(k.id));
  const card = (k: Kind) => <AppCard key={k.id} kind={k} saved={connections.data?.find(c => c.app === k.id)}
    reload={async () => { await Promise.all([connections.reload(), kinds.reload()]); changed(); }}/>;
  return <>
    <p className="lead">Add the apps you already run. Skip any you do not have.</p>
    <p className="meta">The addresses work when CINR shares a Docker network with the app. If it does not, use your NAS address and the app's port.</p>
    <Notice message={kinds.error || connections.error} failed/>
    {kinds.data && connections.data && <>
      {groups.map(([title, ids]) => <div key={title}>
        <h2>{title}</h2>
        {ids.map(id => kinds.data!.find(k => k.id === id)).filter((k): k is Kind => !!k).map(card)}
      </div>)}
      {!!others.length && <details className="more-apps"><summary>More apps</summary>{others.map(card)}</details>}
    </>}
  </>;
}

function AppCard({kind, saved, reload}: {kind: Kind; saved?: Connection; reload: () => Promise<void>}) {
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState<Connection | null>(null);
  const [version, setVersion] = useState<string | null>(null);
  const {message, failed, busy, run} = useAction();
  const show = () => {
    setForm(saved ? {...saved, api_key: '', username: '', password: ''}
      : {id: 0, app: kind.id, name: kind.name, url: address[kind.id] ?? '', category: downloaders.includes(kind.id) ? 'cinr' : ''});
    setOpen(true);
  };
  const save = () => run(async () => {
    if (!kind.enabled) await api('/api/modules/' + kind.module, {mode: 'connected'}, 'PUT');
    const {id} = await api<{id: number}>('/api/connections', form);
    setForm(f => f && {...f, id});
    setVersion(null);
    try {
      const answer = await api<{version?: string}>(`/api/connections/${id}/test`, {});
      setVersion(answer?.version ?? '');
    } finally {
      await reload();
    }
    setOpen(false);
  });
  const state = version !== null ? 'Connected' + (version ? ', version ' + version : '') : saved ? 'Saved, ' + saved.url : 'Not set up';
  return <div className="module app-card">
    <div><strong>{kind.name}</strong><p className="meta" data-ok={version !== null}>{state}</p></div>
    <button type="button" className="button" aria-expanded={open} onClick={() => open ? setOpen(false) : show()}>{open ? 'Close' : saved ? 'Change' : 'Set up'}</button>
    {open && form && <form onSubmit={e => { e.preventDefault(); save(); }}>
      <div className="form-grid">
        <label>Address<input type="url" required placeholder="http://192.168.1.10:8080" autoCapitalize="none" value={form.url} onChange={e => setForm({...form, url: e.target.value})}/></label>
        {kind.fields.map(field => {
          const key = field as 'api_key' | 'username' | 'password';
          return <label key={field}>{fieldName[field] ?? field}<input type={field === 'username' ? 'text' : 'password'} autoComplete={field === 'username' ? 'off' : 'new-password'} autoCapitalize="none" autoCorrect="off"
            placeholder={form.id ? 'Leave blank to keep' : ''} value={form[key] ?? ''} onChange={e => setForm({...form, [key]: e.target.value})}/></label>;
        })}
      </div>
      {whereKey[kind.id] && <p className="meta">{whereKey[kind.id]}</p>}
      <Notice message={message} failed={failed}/>
      <div className="actions"><button className="button primary" disabled={busy}>{busy ? 'Testing' : 'Save and test'}</button></div>
    </form>}
  </div>;
}
