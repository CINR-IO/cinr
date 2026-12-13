import React, {useState, type ReactNode} from 'react';
import {api, useAction} from './api';
import {AutomaticSearch, DownloadClients, Indexers} from './acquisition';
import {Accounts, Backup} from './admin';
import {Apps} from './apps';
import {Activity, ManualImport, MigrationWizard, NamingSettings} from './catalogue';
import {Libraries} from './folders';
import {ArtworkKey} from './keys';
import {Notice} from './ui';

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
  vpn: 'Send a playlist and its streams through your own WireGuard VPN. Set it up under Live TV.',
};

function Modules({modules, changed}: {modules: Module[]; changed: () => void}) {
  const {message, failed, run} = useAction();
  const set = (id: string, mode: string) => run(async () => { await api('/api/modules/' + id, {mode}, 'PUT'); changed(); return 'Saved'; });
  return <>
    <Notice message={message} failed={failed}/>
    <div className="stack">{modules.map(m => <div className="module" key={m.id}>
      <div><strong>{m.id === 'movies' ? 'Films' : m.name}</strong><p className="meta">{about[m.id]}</p></div>
      <div className="chips" role="group" aria-label={m.id === 'movies' ? 'Films' : m.name}>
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
  const downloads = modules.some(m => m.id === 'downloads' && m.mode !== 'off');
  return <section className="settings">
    <div className="page-head">
      <h1>Settings</h1>
      <div className="actions">
        <a className="button" href="#/setup">Run setup</a>
        {builtin && <a className="button" href="#/collections">Collections</a>}
        <a className="button" href="#/health">Library health</a>
      </div>
    </div>
    <Group title="Modules" hint="Turn parts of CINR on or off" open><Modules modules={modules} changed={changed}/></Group>
    <Group title="Library folders" hint="Where series and films live"><Libraries/></Group>
    {downloads && <>
      <Group title="Download clients" hint="SABnzbd, NZBGet, qBittorrent, Transmission, Deluge"><DownloadClients/></Group>
      <Group title="Indexers" hint="Where releases are found"><Indexers/></Group>
    </>}
    <Group title="Connected apps" hint="Sonarr, Radarr, players and tools"><Apps/></Group>
    {builtin && <>
      <Group title="Artwork and episode lists" hint="Your TMDB key"><ArtworkKey/></Group>
      <Group title="Automatic searches" hint="Find missing episodes and films"><AutomaticSearch/></Group>
      <Group title="File naming" hint="How imports are named and moved"><NamingSettings/></Group>
      <Group title="Manual import" hint="Bring in a download yourself"><ManualImport/></Group>
      <Group title="Move from Sonarr or Radarr" hint="Preview first, then import"><MigrationWizard/></Group>
    </>}
    <Group title="Accounts" hint="Who can sign in"><Accounts/></Group>
    <Group title="Backup" hint="Database snapshot"><Backup/></Group>
    <Group title="Activity" hint="What changed, and when"><Activity/></Group>
  </section>;
}
