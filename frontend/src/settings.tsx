import React, {useState, type ReactNode} from 'react';
import {Accounts, Activity, Backup} from './admin';

// A group renders its contents once opened, so closed ones make no requests.
function Group({title, hint, open: initial = false, children}: {title: string; hint: string; open?: boolean; children: ReactNode}) {
  const [open, setOpen] = useState(initial);
  return <details className="group" open={open} onToggle={e => setOpen(e.currentTarget.open)}>
    <summary><span><strong>{title}</strong><small>{hint}</small></span></summary>
    {open && <div className="group-body">{children}</div>}
  </details>;
}

export function Settings() {
  return <section className="settings">
    <div className="page-head"><h1>Settings</h1></div>
    <Group title="Accounts" hint="Who can sign in" open><Accounts/></Group>
    <Group title="Backup" hint="Database snapshot"><Backup/></Group>
    <Group title="Activity" hint="What changed, and when"><Activity/></Group>
  </section>;
}
