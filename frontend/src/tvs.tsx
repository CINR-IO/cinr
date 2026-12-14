import React, {useEffect, useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Confirm, Notice} from './ui';

export type TV = {id: number; name: string; platform: string; seen: number};

export const when = (seconds: number) => seconds ? new Date(seconds * 1000).toLocaleString(undefined, {day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit'}) : 'never';
const platforms: Record<string, string> = {tizen: 'Samsung', webos: 'LG', androidtv: 'Android TV', firetv: 'Fire TV', tvos: 'Apple TV'};
export const platform = (id: string) => platforms[id] ?? id;

export function TVs({code}: {code?: string}) {
  const {data, reload} = useLoad<TV[]>('/api/devices', 10000);
  const [typed, setTyped] = useState(code ?? '');
  const [pairing, setPairing] = useState<{code: string; name: string; platform: string; address: string} | null>(null);
  const [name, setName] = useState('');
  const [removing, setRemoving] = useState<TV | null>(null);
  const {message, failed, busy, run} = useAction();
  const find = (value: string) => run(async () => {
    const found = await api('/api/pair/' + encodeURIComponent(value.trim()));
    setPairing({...found, code: value.trim()}); setName(found.name);
  });
  useEffect(() => { if (code) find(code); }, [code]);
  const decide = (approve: boolean) => run(async () => {
    await api('/api/pair/' + (approve ? 'approve' : 'deny'), {user_code: pairing!.code, name});
    setPairing(null); setTyped('');
    // The TV collects its login a few seconds later.
    setTimeout(reload, 6000);
    return approve ? 'Approved. Your TV will sign in within a few seconds.' : 'Refused';
  });

  return <section className="livetv">
    <div className="page-head"><h1>TVs</h1></div>
    <Notice message={message} failed={failed}/>
    {!pairing && <form className="panel pair" onSubmit={e => { e.preventDefault(); find(typed); }}>
      <h3>Link a TV</h3>
      <p>Open CINR on the TV, then type the code it shows.</p>
      <div className="search-row">
        <input className="code" aria-label="Code on the TV" placeholder="ABCD-EFGH" autoCapitalize="characters" autoCorrect="off" spellCheck={false} maxLength={9} value={typed} onChange={e => setTyped(e.target.value.toUpperCase())}/>
        <button className="button primary" disabled={busy || typed.trim().length < 8}>Continue</button>
      </div>
    </form>}
    {pairing && <div className="panel pair">
      <h3>Is this your TV?</h3>
      <p className="meta">{platform(pairing.platform)} at {pairing.address}, showing {pairing.code}</p>
      <label>Name<input value={name} onChange={e => setName(e.target.value)}/></label>
      <p>Only approve a TV in front of you. It will be able to watch your channels.</p>
      <div className="actions">
        <button className="button primary" disabled={busy} onClick={() => decide(true)}>Approve</button>
        <button className="button" disabled={busy} onClick={() => decide(false)}>This is not mine</button>
      </div>
    </div>}
    <h2>Linked TVs</h2>
    {data && !data.length && <p className="empty">No TVs linked yet.</p>}
    <div className="tiles">{data?.map(t => <article className="tile" key={t.id}>
      <h3>{t.name}</h3>
      <p className="meta">{platform(t.platform)}, last seen {when(t.seen)}</p>
      <button className="button" onClick={() => setRemoving(t)}>Unlink</button>
    </article>)}</div>
    {removing && <Confirm title={`Unlink ${removing.name}?`} action="Unlink" onClose={() => setRemoving(null)}
      onConfirm={() => run(async () => { await api('/api/devices/' + removing.id, undefined, 'DELETE'); await reload(); return 'TV unlinked'; })}>
      <p>It is signed out and needs a new code to come back.</p>
    </Confirm>}
  </section>;
}
