import React, {useEffect, useRef, type ReactNode} from 'react';

/** Reads JSON, returning null when the account does not allow it. */
export async function get<T>(path: string): Promise<T | null> {
  const r = await fetch(path);
  if (r.status === 401) { location.href = '/login'; return null; }
  if (!r.ok) return null;
  return r.json();
}

export function Shelf({title, href, children}: {title: string; href?: string; children: ReactNode}) {
  return <section className="shelf">
    <div className="shelf-head"><h2>{title}</h2>{href && <a href={href}>See all</a>}</div>
    <div className="shelf-row">{children}</div>
  </section>;
}

/** A panel that slides over the page: from the bottom on a phone, from the side on a desktop. */
export function Sheet({label, onClose, children}: {label: string; onClose: () => void; children: ReactNode}) {
  const ref = useRef<HTMLDialogElement>(null);
  // Focus the panel itself, so no button looks pre-selected when it opens.
  useEffect(() => { const d = ref.current; if (d && !d.open) { d.showModal(); d.focus(); } }, []);
  return <dialog ref={ref} tabIndex={-1} className="sheet" aria-label={label} onClose={onClose}
    onClick={e => { if (e.target === ref.current) ref.current?.close(); }}>
    <div className="sheet-body">
      <button className="sheet-close" aria-label="Close" onClick={() => ref.current?.close()}><Icon name="close"/></button>
      {children}
    </div>
  </dialog>;
}

/** A message about the last action; failures are marked. */
export function Notice({message, failed}: {message: string; failed?: boolean}) {
  return <p className={failed ? 'notice bad' : 'notice'} role="status">{message}</p>;
}

/** Asks before something that cannot be undone. */
export function Confirm({title, action, onConfirm, onClose, children}: {
  title: string; action: string; onConfirm: () => void; onClose: () => void; children: ReactNode;
}) {
  return <Sheet label={title} onClose={onClose}>
    <h2>{title}</h2>
    {children}
    <div className="actions">
      <button className="button danger" onClick={() => { onConfirm(); onClose(); }}>{action}</button>
      <button className="button" onClick={onClose}>Cancel</button>
    </div>
  </Sheet>;
}

const paths: Record<string, string> = {
  home: 'M4 11.5 12 5l8 6.5M6.5 10v9h11v-9',
  playlists: 'M8 7h12M8 12h12M8 17h12M4 7h.01M4 12h.01M4 17h.01',
  tvs: 'M4 8h16v11H4zM8 3.5 12 8l4-4.5',
  vpn: 'M12 3.5 19 6v5.5c0 4.2-2.8 7.3-7 9-4.2-1.7-7-4.8-7-9V6z',
  settings: 'M4 7h10m4 0h2M4 17h4m4 0h8M16 4.5v5M10 14.5v5',
  close: 'M6 6l12 12M18 6 6 18',
};

export function Icon({name}: {name: string}) {
  return <svg className="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={paths[name]}/></svg>;
}
