import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Icon, Notice, Sheet} from './ui';

type Listing = {root: string; path: string; parent: string; folders: string[]};
export type Library = {name: string; path: string; kind: string};

/** Browses the media folder, so nobody has to type a path. */
export function FolderPicker({start, onPick, onClose}: {start: string; onPick: (path: string) => void; onClose: () => void}) {
  const [path, setPath] = useState(start);
  const {data, error, reload} = useLoad<Listing>('/api/folders?' + new URLSearchParams({path}));
  const [name, setName] = useState('');
  const {message, failed, run} = useAction();
  return <Sheet label="Choose a folder" onClose={onClose}>
    <h2>Choose a folder</h2>
    <Notice message={message || error} failed={failed || !!error}/>
    <p className="path">{data?.path}</p>
    <div className="folders">
      {data?.parent && <button className="folder" onClick={() => setPath(data.parent)}><Icon name="back"/>Up a level</button>}
      {data?.folders.map(f => <button className="folder" key={f} onClick={() => setPath(data.path + '/' + f)}><Icon name="files"/>{f}</button>)}
      {data && !data.folders.length && <p className="meta">No folders inside this one.</p>}
    </div>
    <form className="search-row" onSubmit={e => { e.preventDefault(); run(async () => {
      const made = await api<Listing>('/api/folders', {path: data?.path, name});
      setName(''); setPath(made.path); await reload();
    }); }}>
      <input aria-label="New folder name" placeholder="New folder name" value={name} onChange={e => setName(e.target.value)}/>
      <button className="button" disabled={!name.trim()}>Create</button>
    </form>
    <button className="button primary" disabled={!data} onClick={() => { onPick(data!.path); onClose(); }}>Use this folder</button>
  </Sheet>;
}

export function FolderField({label, value, onChange}: {label: string; value: string; onChange: (path: string) => void}) {
  const [picking, setPicking] = useState(false);
  return <div className="folder-field">
    <div><strong>{label}</strong><p className="path">{value || 'Not chosen'}</p></div>
    <button type="button" className="button" aria-label={'Choose ' + label.toLowerCase()} onClick={() => setPicking(true)}>Choose</button>
    {picking && <FolderPicker start={value} onPick={onChange} onClose={() => setPicking(false)}/>}
  </div>;
}

const kinds = [['television', 'Series'], ['movies', 'Films'], ['mixed', 'Series and films'], ['music', 'Music']] as const;

export function Libraries() {
  const {data, reload} = useLoad<Library[]>('/api/libraries');
  const [edited, setEdited] = useState<Library[] | null>(null);
  const {message, failed, busy, run} = useAction();
  const list = edited ?? data ?? [];
  const change = (i: number, patch: Partial<Library>) => setEdited(list.map((l, j) => j === i ? {...l, ...patch} : l));
  return <section>
    <p>Folders inside your media folder. CINR only changes files inside these.</p>
    <Notice message={message} failed={failed}/>
    {list.map((l, i) => <article key={i}>
      <div className="form-grid">
        <label>Name<input value={l.name} onChange={e => change(i, {name: e.target.value})}/></label>
        <label>Holds<select value={l.kind} onChange={e => change(i, {kind: e.target.value})}>{kinds.map(([v, n]) => <option key={v} value={v}>{n}</option>)}</select></label>
      </div>
      <FolderField label="Folder" value={l.path} onChange={path => change(i, {path})}/>
      {list.length > 1 && <button className="button" onClick={() => setEdited(list.filter((_, j) => j !== i))}>Remove from list</button>}
    </article>)}
    <div className="actions">
      <button className="button" onClick={() => setEdited([...list, {name: 'New library', path: '', kind: 'mixed'}])}>Add library</button>
      <button className="button primary" disabled={busy || !edited} onClick={() => run(async () => {
        await api('/api/libraries', list);
        setEdited(null); await reload();
        return 'Folders saved';
      })}>Save folders</button>
    </div>
  </section>;
}
