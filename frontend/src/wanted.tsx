import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {episodeCode, formatDay} from './format';
import {ReleaseSheet, Target, targetQuery} from './releases';
import {Art, Icon, Notice} from './ui';

type Item = {title_id: number; kind: string; name: string; poster: string; season: number; episode: number; episode_name: string; date: string; reason: string; quality: string; cutoff: string};

export function Wanted({admin}: {admin: boolean}) {
  const [reason, setReason] = useState('missing');
  const [limit, setLimit] = useState(100);
  const {data, error, reload} = useLoad<Item[]>('/api/wanted?reason=' + reason, 30000);
  const [releases, setReleases] = useState<Target | null>(null);
  const {message, failed, busy, run} = useAction();
  const target = (x: Item): Target => x.kind === 'tv'
    ? {title: x.title_id, name: `${x.name} ${episodeCode(x.season, x.episode)}`, season: x.season, episode: x.episode}
    : {title: x.title_id, name: x.name};
  const grab = (t: Target) => api(`/api/media/${t.title}/grab${targetQuery(t)}`, {});

  // One title at a time, so indexers are not flooded.
  const searchAll = () => run(async () => {
    const titles = [...new Set((data ?? []).map(x => x.title_id))];
    let sent = 0, problem = '';
    for (const title of titles) {
      try { sent += (await grab({title, name: ''})).grabbed.length; }
      catch (e) { problem = e instanceof Error ? e.message : String(e); }
    }
    await reload();
    if (!sent && problem) throw Error(problem);
    return `${sent} sent to your download client`;
  });

  return <section className="wanted">
    <div className="page-head">
      <h1>Wanted</h1>
      {admin && !!data?.length && <div className="actions"><button className="button primary" disabled={busy} onClick={searchAll}>{busy ? 'Searching…' : 'Search all'}</button></div>}
    </div>
    <div className="chips tabs" role="group" aria-label="Wanted view">
      <button aria-pressed={reason === 'missing'} onClick={() => setReason('missing')}>Missing</button>
      <button aria-pressed={reason === 'upgrade'} onClick={() => setReason('upgrade')}>Upgrades</button>
    </div>
    <Notice message={message || error} failed={failed || !!error}/>
    {data && <p className="meta">{data.length} {reason === 'missing' ? 'missing' : 'below your quality cutoff'}</p>}
    {data && !data.length && <p className="empty">{reason === 'missing' ? 'Nothing monitored is missing.' : 'Everything has reached its cutoff.'}</p>}
    <div className="rows">{data?.slice(0, limit).map(x => {
      const t = target(x);
      return <div className="line" key={`${x.title_id}-${x.season}-${x.episode}`}>
        <a className="line-art" href={`#/${x.kind === 'tv' ? 'series' : 'movies'}/${x.title_id}`} aria-label={x.name}><Art name={x.name} poster={x.poster} size="w154"/></a>
        <div className="line-text">
          <strong>{x.name}</strong>
          <small>{x.kind === 'tv' ? `${episodeCode(x.season, x.episode)} ${x.episode_name}` : formatDay(x.date)}</small>
          <small>{reason === 'missing' ? (x.kind === 'tv' ? 'Aired ' + formatDay(x.date) : 'Not on disk') : `${x.quality}, cutoff ${x.cutoff}`}</small>
        </div>
        {admin && <div className="episode-actions">
          <button className="icon-button" aria-label={'Search for ' + t.name} disabled={busy} onClick={() => run(async () => { const r = await grab(t); await reload(); return r.message; })}><Icon name="search"/></button>
          <button className="icon-button" aria-label={'Browse releases for ' + t.name} onClick={() => setReleases(t)}><Icon name="list"/></button>
        </div>}
      </div>;
    })}</div>
    {data && data.length > limit && <button className="button" onClick={() => setLimit(limit + 100)}>Show more</button>}
    {releases && <ReleaseSheet target={releases} onClose={() => { setReleases(null); reload(); }}/>}
  </section>;
}
