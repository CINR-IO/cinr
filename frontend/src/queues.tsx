import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {formatProgress} from './format';
import {Confirm, Notice} from './ui';

type App = {id: string; capabilities: string[]};
type Connection = {id: number; app: string; name: string};
type Job = {id: string; name: string; state: string; progress: number; size: number; speed: number; error?: string};

const stateName: Record<string, string> = {queued: 'Queued', downloading: 'Downloading', processing: 'Processing', paused: 'Paused', completed: 'Completed', failed: 'Failed'};
const bytes = (n: number) => n >= 1e9 ? (n / 1e9).toFixed(1) + ' GB' : Math.round(n / 1e6) + ' MB';

/** What each connected download client, Sonarr and Radarr are working on. */
export function Queues() {
  const apps = useLoad<App[]>('/api/apps');
  const connections = useLoad<Connection[]>('/api/connections');
  const [all, setAll] = useState(false);
  const can = (c: Connection, what: string) => !!apps.data?.find(a => a.id === c.app)?.capabilities.includes(what);
  const sources = (connections.data ?? []).filter(c => can(c, 'queue'))
    // Clients first: they are where the downloading happens.
    .sort((a, b) => Number(can(b, 'control')) - Number(can(a, 'control')));
  return <>
    <Notice message={apps.error || connections.error} failed/>
    <div className="chips tabs" role="group" aria-label="Which downloads">
      <button aria-pressed={!all} onClick={() => setAll(false)}>Active</button>
      <button aria-pressed={all} onClick={() => setAll(true)}>All</button>
    </div>
    {apps.data && connections.data && !sources.length && <p className="empty">Connect a download client, Sonarr or Radarr to see downloads here. <a href="#/setup">Run setup</a></p>}
    {sources.map(c => <Queue key={c.id} source={c} control={can(c, 'control')} all={all}/>)}
  </>;
}

function Queue({source, control, all}: {source: Connection; control: boolean; all: boolean}) {
  const base = `/api/connections/${source.id}/queue`;
  const jobs = useLoad<Job[]>(base, 5000);
  const [removing, setRemoving] = useState<Job | null>(null);
  const {message, failed, busy, run} = useAction();
  const act = (action: () => Promise<unknown>, said: string) => run(async () => { await action(); await jobs.reload(); return said; });
  const shown = (jobs.data ?? []).filter(j => all || j.state !== 'completed');
  const speed = shown.reduce((sum, j) => sum + (j.state === 'downloading' ? j.speed : 0), 0);
  return <section className="queue">
    <h2>{source.name}{speed > 0 && <small> {bytes(speed)}/s</small>}</h2>
    <Notice message={message || jobs.error} failed={failed || !!jobs.error}/>
    {jobs.data && !shown.length && <p className="empty">Nothing {all ? 'here' : 'downloading'}.</p>}
    <div className="stack">{shown.slice(0, 100).map(j => <article className="job" key={j.id}>
      <div>
        <h3>{j.name}</h3>
        <p className={j.state === 'failed' ? 'meta bad' : 'meta'}>
          {stateName[j.state] ?? j.state}{j.state !== 'completed' && j.progress > 0 ? ', ' + formatProgress(j.progress) : ''}{j.size > 0 ? ' of ' + bytes(j.size) : ''}
        </p>
        {j.error && <p className="reason">{j.error}</p>}
        {j.state !== 'completed' && <progress value={j.progress} max={1} aria-label={'Progress of ' + j.name}/>}
      </div>
      {control && <div className="actions">
        {j.state === 'paused'
          ? <button className="button" disabled={busy} onClick={() => act(() => api(`${base}/${encodeURIComponent(j.id)}/resume`, {}), 'Resumed')}>Resume</button>
          : j.state !== 'completed' && j.state !== 'failed' && <button className="button" disabled={busy} onClick={() => act(() => api(`${base}/${encodeURIComponent(j.id)}/pause`, {}), 'Paused')}>Pause</button>}
        <button className="button" onClick={() => setRemoving(j)}>Remove</button>
      </div>}
    </article>)}</div>
    {shown.length > 100 && <p className="meta">Showing 100 of {shown.length}.</p>}
    {removing && <Confirm title="Remove this download?" action="Remove" onClose={() => setRemoving(null)}
      onConfirm={() => act(() => api(`${base}/${encodeURIComponent(removing.id)}`, undefined, 'DELETE'), 'Removed. Its files are kept.')}>
      <p>{removing.name} leaves {source.name}. Downloaded files are not deleted.</p>
    </Confirm>}
  </section>;
}
