import React, {useEffect, useState} from 'react';

type Report = {catalogue?: {path: string; size: number}[]; files: number; bytes: number; running: boolean; duplicates: {path: string; size: number}[][] | null; empty: string[] | null; errors: string[] | null};

function size(bytes: number): string {
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let i = 0;
  while (bytes >= 1024 && i < units.length - 1) { bytes /= 1024; i++; }
  return `${bytes.toFixed(i && bytes < 10 ? 1 : 0)} ${units[i]}`;
}

export function Health() {
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState('');
  useEffect(() => {
    let alive = true;
    async function refresh() {
      try {
        const r = await fetch('/api/report');
        if (!r.ok) throw Error(await r.text());
        const d = await r.json();
        if (alive) { setReport(d); setError(''); }
      } catch (e) { if (alive) setError(String(e)); }
    }
    refresh();
    const id = setInterval(refresh, 3000);
    return () => { alive = false; clearInterval(id); };
  }, []);
  async function scan() {
    const r = await fetch('/api/scan', {method: 'POST', headers: {'X-CINR-Action': 'scan'}});
    if (r.ok) setReport(v => v ? {...v, running: true} : v);
    else setError(await r.text());
  }
  return <section className="health">
    <div className="page-head"><h1>Library health</h1><div className="actions">
      <button className="button primary" disabled={report?.running} onClick={scan}>{report?.running ? 'Scanning…' : 'Scan library'}</button>
    </div></div>
    <p className="lead">Finds duplicates and empty folders. Nothing is changed or deleted.</p>
    {error && <p role="alert">{error}</p>}
    <div className="tiles numbers">
      <article className="tile"><p className="meta">Files</p><strong>{report?.files ?? '–'}</strong></article>
      <article className="tile"><p className="meta">Size</p><strong>{report ? size(report.bytes ?? 0) : '–'}</strong></article>
      <article className="tile"><p className="meta">Duplicate groups</p><strong>{report?.duplicates?.length ?? '–'}</strong></article>
    </div>
    {!!report?.duplicates?.length && <><h2>Duplicates</h2><div className="stack">{report.duplicates.map((g, i) => <article className="panel paths" key={i}>{g.map(f => <p key={f.path}>{f.path}, {size(f.size)}</p>)}</article>)}</div></>}
    {!!report?.empty?.length && <><h2>Empty folders</h2><div className="panel paths">{report.empty.map(p => <p key={p}>{p}</p>)}</div></>}
    {!!report?.catalogue?.length && <details className="group"><summary><span><strong>Indexed files</strong><small>{report.catalogue.length} files, first 200 shown</small></span></summary>
      <div className="group-body paths">{report.catalogue.slice(0, 200).map(f => <p key={f.path}>{f.path}, {size(f.size)}</p>)}</div></details>}
    {!!report?.errors?.length && <><h2>Scan errors</h2><div className="panel paths">{report.errors.map((p, i) => <p key={i}>{p}</p>)}</div></>}
  </section>;
}
