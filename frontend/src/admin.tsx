import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Confirm, Notice} from './ui';

type Account = {name: string; role: string};

export function Accounts() {
  const {data, reload} = useLoad<Account[]>('/api/users');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState('customer');
  const [removing, setRemoving] = useState('');
  const {message, failed, busy, run} = useAction();
  return <section>
    <Notice message={message} failed={failed}/>
    {data?.map(u => <article className="account-row" key={u.name}>
      <span>{u.name}, {u.role === 'admin' ? 'administrator' : 'user'}</span>
      {u.name !== 'admin' && <button className="button" onClick={() => setRemoving(u.name)}>Remove</button>}
    </article>)}
    <form onSubmit={e => { e.preventDefault(); run(async () => {
      await api('/api/users', {name, password, role});
      setPassword(''); await reload();
      return 'Account saved';
    }); }}>
      <div className="form-grid">
        <label>Username<input autoCapitalize="none" autoComplete="off" value={name} onChange={e => setName(e.target.value)}/></label>
        <label>Password<input type="password" autoComplete="new-password" value={password} onChange={e => setPassword(e.target.value)}/></label>
        <label>Can<select aria-label="Role" value={role} onChange={e => setRole(e.target.value)}><option value="customer">Use their own playlists and TVs</option><option value="admin">Change everything</option></select></label>
      </div>
      <button className="button primary" disabled={busy || !name || !password}>Save account</button>
    </form>
    {removing && <Confirm title={`Remove ${removing}?`} action="Remove account" onClose={() => setRemoving('')}
      onConfirm={() => run(async () => { await api('/api/users/' + encodeURIComponent(removing), undefined, 'DELETE'); await reload(); return 'Account removed'; })}>
      <p>They are signed out.</p>
    </Confirm>}
  </section>;
}

export function Backup() {
  const {message, failed, busy, run} = useAction();
  return <section>
    <p>A copy of the database. It does not include the secret key that unlocks your saved logins and VPN files.</p>
    <Notice message={message} failed={failed}/>
    <button className="button" disabled={busy} onClick={() => run(async () => {
      const r = await fetch('/api/backup', {method: 'POST', headers: {'X-CINR-Action': 'admin'}});
      if (!r.ok) throw Error(await r.text());
      const url = URL.createObjectURL(await r.blob());
      const a = document.createElement('a');
      a.href = url; a.download = 'cinr-backup.db'; a.click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    })}>Download database snapshot</button>
  </section>;
}

type Entry = {action: string; created: number};

export function Activity() {
  const {data, error} = useLoad<Entry[]>('/api/audit');
  return <section>
    <Notice message={error} failed/>
    {data?.map((e, i) => <p key={i}><time className="meta">{new Date(e.created * 1000).toLocaleString()}</time> {e.action}</p>)}
  </section>;
}
