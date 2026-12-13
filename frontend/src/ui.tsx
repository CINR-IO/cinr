import React, {useEffect, useRef, type CSSProperties, type ReactNode} from 'react';

export type Title = {
  id: number; kind?: string; name: string; overview: string; poster: string; year: string;
  monitored: boolean; profile: number; missing: number; file_count: number;
  tmdb?: number; path?: string; size?: number;
};

/** Reads JSON, returning null when the account or a switched-off module does not allow it. */
export async function get<T>(path: string): Promise<T | null> {
  const r = await fetch(path);
  if (r.status === 401) { location.href = '/login'; return null; }
  if (!r.ok) return null;
  return r.json();
}

// A title with no artwork gets a colour of its own, so a shelf never looks broken.
export function hue(name: string): number {
  let h = 0;
  for (const c of name) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

export function Art({name, poster, size = 'w342'}: {name: string; poster?: string; size?: string}) {
  return poster
    ? <img className="art" loading="lazy" width="342" height="513" alt="" src={`https://image.tmdb.org/t/p/${size}${poster}`}/>
    : <span className="art art-blank" aria-hidden="true" style={{'--h': hue(name)} as CSSProperties}><span>{name}</span></span>;
}

export function availability(t: Title): string {
  if (t.missing > 0) return t.missing === 1 ? '1 missing' : `${t.missing} missing`;
  if (t.file_count > 0) return 'On disk';
  return t.monitored ? 'Wanted' : 'Not monitored';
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
  series: 'M4 7h16v11H4zM9 3l3 4 3-4',
  movies: 'M4 9h16v10H4zM4 9l2-4 14 1-1 3M9 5.3 11 9m3-3.4L16 9',
  calendar: 'M4 6h16v14H4zM4 10h16M8 3v5m8-5v5',
  downloads: 'M12 4v11m0 0 4.5-4.5M12 15l-4.5-4.5M5 20h14',
  indexers: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zm4.7-1.8L20 20',
  discover: 'M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zm3.5-12.5-2 5-5 2 2-5z',
  collections: 'M7 4h10M5.5 7.5h13M4 11h16v9H4z',
  health: 'M3 12h4l2.5-6 5 12 2.5-6h4',
  settings: 'M4 7h10m4 0h2M4 17h4m4 0h8M16 4.5v5M10 14.5v5',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  close: 'M6 6l12 12M18 6 6 18',
  wanted: 'M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.8-5.2 2.8 1-5.8-4.3-4.1 5.9-.9z',
  files: 'M4 6h6l2 2.5h8V19H4z',
  livetv: 'M4 8h16v11H4zM8 3.5 12 8l4-4.5',
  search: 'M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zm4.7-1.8L20 20',
  list: 'M8 7h12M8 12h12M8 17h12M4 7h.01M4 12h.01M4 17h.01',
  back: 'M14.5 5 8 12l6.5 7',
};

export function Icon({name}: {name: string}) {
  return <svg className="icon" viewBox="0 0 24 24" aria-hidden="true"><path d={paths[name] ?? paths.more}/></svg>;
}
