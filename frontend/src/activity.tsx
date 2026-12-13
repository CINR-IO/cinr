import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {formatProgress} from './format';
import {Queues} from './queues';
import {Notice} from './ui';

type Job = {id: number; title_id: number; name: string; title: string; state: string; progress: number; error: string; created: number};
type Blocked = {key: string; reason: string; created: number};

const stateName: Record<string, string> = {
  dispatching: 'Sending', downloading: 'Downloading', importing: 'Importing', imported: 'Imported',
  failed: 'Failed', import_failed: 'Import failed', uncertain: 'Check the client',
};
const when = (seconds: number) => new Date(seconds * 1000).toLocaleString(undefined, {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit'});
const views = [['queue', 'Queue'], ['history', 'History'], ['blocked', 'Blocked']] as const;

/** CINR's own queue when it does the downloading, then what the connected apps are doing. */
export function DownloadsPage({own}: {own: boolean}) {
  return own
    ? <><Downloads/><section className="downloads"><h2>In your apps</h2><Queues/></section></>
    : <section className="downloads"><div className="page-head"><h1>Downloads</h1></div><Queues/></section>;
}

export function Downloads() {
  const jobs = useLoad<Job[]>('/api/downloads', 10000);
  const blocked = useLoad<Blocked[]>('/api/blocklist', 30000);
  const [view, setView] = useState<string>('queue');
  const {message, failed, busy, run} = useAction();
  const done = (j: Job) => j.state === 'imported' || j.state === 'failed';
  const shown = (jobs.data ?? []).filter(j => done(j) === (view === 'history'));
  const act = (action: () => Promise<string | void>) => run(async () => { const said = await action(); await Promise.all([jobs.reload(), blocked.reload()]); return said; });

  return <section className="downloads">
    <div className="page-head">
      <h1>Downloads</h1>
      <div className="actions"><button className="button" disabled={busy} onClick={() => act(async () => { await api('/api/downloads/poll', {}); return 'Queue refreshed'; })}>Refresh queue</button></div>
    </div>
    <div className="chips tabs" role="group" aria-label="Downloads view">
      {views.map(([value, label]) => <button key={value} aria-pressed={view === value} onClick={() => setView(value)}>{label}</button>)}
    </div>
    <Notice message={message || jobs.error} failed={failed || !!jobs.error}/>

    {view !== 'blocked' && <>
      {jobs.data && !shown.length && <p className="empty">{view === 'queue' ? 'Nothing downloading.' : 'Nothing has finished yet.'}</p>}
      <div className="stack">{shown.map(j => <article className="job" key={j.id}>
        <div>
          <h3>{j.title || j.name}</h3>
          <p className="path">{j.name}</p>
          <p className={j.state === 'failed' || j.state === 'import_failed' ? 'meta bad' : 'meta'}>
            {stateName[j.state] ?? j.state}{!done(j) && j.state === 'downloading' ? ', ' + formatProgress(j.progress) : ''}, {when(j.created)}
          </p>
          {j.error && <p className="reason">{j.error}</p>}
          {j.state === 'downloading' && <progress value={j.progress} max={1} aria-label={'Progress of ' + j.name}/>}
        </div>
        <div className="actions">
          {j.state === 'import_failed' && <button className="button primary" disabled={busy} onClick={() => act(async () => { await api(`/api/downloads/${j.id}/retry`, {}); return 'Import tried again'; })}>Retry import</button>}
          {!done(j) && <button className="button" onClick={() => act(async () => { await api(`/api/downloads/${j.id}/stop`, {}); return 'No longer tracked. The job is still in your client.'; })}>Stop tracking</button>}
          {done(j) && <button className="button" onClick={() => act(async () => { await api('/api/downloads/' + j.id, undefined, 'DELETE'); })}>Remove</button>}
        </div>
      </article>)}</div>
    </>}

    {view === 'blocked' && <>
      <p className="lead">Releases CINR will not take again.</p>
      {blocked.data && !blocked.data.length && <p className="empty">Nothing is blocked.</p>}
      <div className="stack">{blocked.data?.map(b => <article className="job" key={b.key}>
        <div><h3>{b.reason || 'Blocked'}</h3><p className="meta">{when(b.created)}</p></div>
        <button className="button" onClick={() => act(async () => { await api('/api/blocklist/' + b.key, undefined, 'DELETE'); return 'Unblocked'; })}>Unblock</button>
      </article>)}</div>
    </>}
  </section>;
}
