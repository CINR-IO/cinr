import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Confirm, Notice} from './ui';

export type Location = {id: number; name: string; server: string; playlists: string[]};

/** Chooses how a playlist is reached. Only administrators are given this. */
export function Connection({locations, value, disabled, onChange}: {locations: Location[]; value: number; disabled?: boolean; onChange: (location: number) => void}) {
  return <label>Connection
    <select value={value} disabled={disabled} onChange={e => onChange(Number(e.target.value))}>
      <option value={0}>Direct</option>
      {locations.map(l => <option key={l.id} value={l.id}>VPN: {l.name}</option>)}
    </select>
  </label>;
}

// "nl-free-01.conf" becomes "nl-free-01".
const nameOf = (file: File) => file.name.replace(/\.conf$/i, '').slice(0, 60);

export function VPN() {
  const {data, reload} = useLoad<Location[]>('/api/vpn');
  const [files, setFiles] = useState<File[]>([]);
  const [name, setName] = useState('');
  const [results, setResults] = useState<Record<number, {text: string; bad?: boolean}>>({});
  const [testing, setTesting] = useState(0);
  const [renaming, setRenaming] = useState<Location | null>(null);
  const [removing, setRemoving] = useState<Location | null>(null);
  const [picker, setPicker] = useState(0);
  const {message, failed, busy, run} = useAction();

  const add = () => run(async () => {
    const added: string[] = [], refused: string[] = [];
    for (const file of files) {
      const label = files.length === 1 && name.trim() ? name.trim() : nameOf(file);
      try {
        if (file.size > 16 << 10) throw Error('That file is too large to be a WireGuard configuration');
        await api('/api/vpn', {name: label, config: await file.text()});
        added.push(label);
      } catch (e) {
        refused.push(`${file.name}: ${e instanceof Error ? e.message : e}`);
      }
    }
    await reload();
    setFiles([]); setName(''); setPicker(n => n + 1);
    if (refused.length) throw Error(refused.join('. '));
    return added.length === 1 ? `${added[0]} added. Test it, then choose it on a playlist.` : `${added.length} locations added`;
  });

  const test = async (l: Location) => {
    setTesting(l.id);
    setResults(r => ({...r, [l.id]: {text: 'Connecting…'}}));
    try {
      const found = await api<{ip: string; country?: string; millis: number}>(`/api/vpn/${l.id}/test`, {});
      setResults(r => ({...r, [l.id]: {text: `Connected. Providers see ${found.ip}${found.country ? ' in ' + country(found.country) : ''}.`}}));
    } catch (e) {
      setResults(r => ({...r, [l.id]: {text: e instanceof Error ? e.message : String(e), bad: true}}));
    }
    setTesting(0);
  };

  return <section className="livetv">
    <div className="page-head"><h1>VPN</h1></div>
    <p className="lead">Upload a WireGuard file from your VPN provider for each location. A playlist set to a location loads and plays through it, with your TVs' video passing through this server.</p>
    <Notice message={message} failed={failed}/>
    <div className="tiles">{data?.map(l => <article className="tile" key={l.id}>
      {renaming?.id === l.id
        ? <form onSubmit={e => { e.preventDefault(); run(async () => { await api('/api/vpn/' + l.id, {name: renaming.name}); setRenaming(null); await reload(); return 'Renamed'; }); }}>
          <label>Name<input value={renaming.name} maxLength={60} onChange={e => setRenaming({...renaming, name: e.target.value})}/></label>
          <div className="actions"><button className="button primary" disabled={busy}>Save</button><button type="button" className="button" onClick={() => setRenaming(null)}>Cancel</button></div>
        </form>
        : <>
          <h3>{l.name}</h3>
          <p className="meta">{l.server}</p>
          <p className="meta">{l.playlists.length ? 'Used by ' + l.playlists.join(', ') : 'No playlist uses it'}</p>
          {results[l.id] && <p className={results[l.id].bad ? 'reason' : 'meta'} role="status">{results[l.id].text}</p>}
          <div className="actions">
            <button className="button primary" disabled={testing === l.id} onClick={() => test(l)}>Test</button>
            <button className="button" onClick={() => setRenaming(l)}>Rename</button>
            <button className="button" onClick={() => setRemoving(l)}>Remove</button>
          </div>
        </>}
    </article>)}</div>
    <form className="panel" onSubmit={e => { e.preventDefault(); add(); }}>
      <h3>Add locations</h3>
      <div className="form-grid">
        <label>WireGuard files (.conf)<input key={picker} type="file" multiple accept=".conf" onChange={e => {
          const chosen = Array.from(e.target.files ?? []);
          setFiles(chosen); setName(chosen.length === 1 ? nameOf(chosen[0]) : '');
        }}/></label>
        {files.length === 1 && <label>Name, such as Netherlands<input value={name} maxLength={60} onChange={e => setName(e.target.value)}/></label>}
      </div>
      {files.length > 1 && <p className="meta">Each takes its file's name. You can rename them afterwards.</p>}
      <div className="actions"><button className="button primary" disabled={busy || !files.length}>Upload</button></div>
    </form>
    {removing && <Confirm title={`Remove ${removing.name}?`} action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/vpn/' + removing.id, undefined, 'DELETE'); await reload(); return 'Location removed'; })}>
      <p>Its file and keys are deleted from CINR.</p>
    </Confirm>}
  </section>;
}

function country(code: string) {
  try { return new Intl.DisplayNames(undefined, {type: 'region'}).of(code) ?? code; }
  catch { return code; }
}
