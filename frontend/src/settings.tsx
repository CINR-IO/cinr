import React, {useState, type ReactNode} from 'react';
import {AdminPanel} from './admin';
import {Activity, ManualImport, MigrationWizard, NamingSettings} from './catalogue';
import {AutomaticSearch} from './acquisition';

export type Module = {id: string; name: string; mode: string; modes: string[]};

const modeName: Record<string, string> = {off: 'Off', connected: 'Use my own app', builtin: 'Run in CINR'};
const about: Record<string, string> = {
  series: 'TV series, in CINR or in Sonarr.',
  movies: 'Films, in CINR or in Radarr.',
  comics: 'Kapowarr or Mylar.',
  audiobooks: 'Audiobookshelf.',
  downloads: 'SABnzbd, NZBGet, qBittorrent, Prowlarr and others.',
  management: 'Tdarr, Cleanuparr and Reclaimerr.',
  players: 'Jellyfin, Emby and Silo.',
  livetv: 'Playlists, TV guide and TV pairing.',
};

function Modules({modules, changed}: {modules: Module[]; changed: () => void}) {
  const [message, setMessage] = useState('');
  async function set(id: string, mode: string) {
    const r = await fetch('/api/modules/' + id, {method: 'PUT', headers: {'Content-Type': 'application/json', 'X-CINR-Action': 'modules'}, body: JSON.stringify({mode})});
    setMessage(r.ok ? 'Saved' : await r.text());
    changed();
  }
  return <>
    <p className="notice" role="status">{message}</p>
    <div className="stack">{modules.map(m => <div className="module" key={m.id}>
      <div><strong>{m.name}</strong><p className="meta">{about[m.id]}</p></div>
      <div className="chips" role="group" aria-label={m.name}>
        {m.modes.map(mode => <button key={mode} aria-pressed={m.mode === mode} onClick={() => set(m.id, mode)}>{modeName[mode] ?? mode}</button>)}
      </div>
    </div>)}</div>
  </>;
}

// A group renders its contents once opened, so closed ones make no requests.
function Group({title, hint, open: initial = false, children}: {title: string; hint: string; open?: boolean; children: ReactNode}) {
  const [open, setOpen] = useState(initial);
  return <details className="group" open={open} onToggle={e => setOpen(e.currentTarget.open)}>
    <summary><span><strong>{title}</strong><small>{hint}</small></span></summary>
    {open && <div className="group-body">{children}</div>}
  </details>;
}

export function Settings({modules, changed}: {modules: Module[]; changed: () => void}) {
  const builtin = modules.some(m => (m.id === 'series' || m.id === 'movies') && m.mode === 'builtin');
  return <section className="settings">
    <div className="page-head"><h1>Settings</h1></div>
    <Group title="Modules" hint="Turn parts of CINR on or off" open><Modules modules={modules} changed={changed}/></Group>
    <Group title="Libraries, accounts and backup" hint="Folders, who can sign in, database snapshot"><AdminPanel/></Group>
    {builtin && <>
      <Group title="Automatic searches" hint="Find missing episodes and films"><AutomaticSearch/></Group>
      <Group title="File naming" hint="How imports are named and moved"><NamingSettings/></Group>
      <Group title="Manual import" hint="Bring in a download yourself"><ManualImport/></Group>
      <Group title="Move from Sonarr or Radarr" hint="Preview first, then import"><MigrationWizard/></Group>
    </>}
    <Group title="Activity" hint="What changed, and when"><Activity/></Group>
  </section>;
}
