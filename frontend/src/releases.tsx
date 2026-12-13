import React, {useEffect, useState} from 'react';
import {api, useAction} from './api';
import {formatSize} from './format';
import {Notice, Sheet} from './ui';

type Candidate = {
  id: string;
  release: {title: string; size: number; seeders?: number; protocol: string; indexer?: number};
  decision: {accepted: boolean; score: number; quality: string; reasons: string[]};
};
type Client = {id: number; name: string; kind: string};

const torrentClients = ['qbittorrent', 'transmission', 'deluge'];
const takes = (client: Client, protocol: string) => torrentClients.includes(client.kind) === (protocol === 'torrent');

/** What an interactive search is for. Leave season out to search the whole title. */
export type Target = {title: number; name: string; season?: number; episode?: number};

export function targetQuery(t: Target): string {
  const q = new URLSearchParams();
  if (t.season !== undefined) q.set('season', String(t.season));
  if (t.episode) q.set('episode', String(t.episode));
  return q.size ? '?' + q : '';
}

/** Every release the indexers hold, with why each would or would not be taken. */
export function ReleaseSheet({target, onClose}: {target: Target; onClose: () => void}) {
  const [releases, setReleases] = useState<Candidate[] | null>(null);
  const [clients, setClients] = useState<Client[]>([]);
  const [all, setAll] = useState(false);
  const {message, failed, busy, run} = useAction();

  useEffect(() => {
    run(async () => {
      setClients(await api('/api/download-clients') ?? []);
      setReleases(await api(`/api/media/${target.title}/search${targetQuery(target)}`, {}) ?? []);
    });
  }, []);

  const accepted = releases?.filter(r => r.decision.accepted) ?? [];
  const shown = all || !accepted.length ? releases ?? [] : accepted;
  return <Sheet label={'Releases for ' + target.name} onClose={onClose}>
    <h2>{target.name}</h2>
    <p className="meta">{releases === null ? (failed ? '' : 'Searching your indexers…') : `${releases.length} found, ${accepted.length} match your quality profile`}</p>
    <Notice message={message} failed={failed}/>
    {releases && accepted.length > 0 && accepted.length < releases.length &&
      <label className="check"><input type="checkbox" checked={all} onChange={e => setAll(e.target.checked)}/>Show rejected releases too</label>}
    {shown.map(r => {
      const client = clients.find(c => takes(c, r.release.protocol));
      return <article className={r.decision.accepted ? 'release' : 'release rejected'} key={r.id}>
        <h3>{r.release.title}</h3>
        <p className="meta">{[r.decision.quality || 'Unknown quality', formatSize(r.release.size), r.release.seeders ? r.release.seeders + ' seeders' : ''].filter(Boolean).join(', ')}</p>
        {r.decision.reasons.map(reason => <p className="reason" key={reason}>{reason}</p>)}
        {r.decision.accepted && (client
          ? <button className="button primary" disabled={busy} onClick={() => run(async () => {
              await api('/api/downloads', {candidate: r.id, client: client.id});
              return `Sent to ${client.name}`;
            })}>Download with {client.name}</button>
          : <p className="reason">Add a {r.release.protocol} download client in Settings first.</p>)}
      </article>;
    })}
  </Sheet>;
}
