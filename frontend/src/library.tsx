import React, {useState} from 'react';
import {useLoad} from './api';
import {ConnectedLibrary, type Source} from './connected';
import {MediaLibrary} from './media';

/**
 * The Series and Films pages. They show CINR's own library, the one in Sonarr
 * or Radarr, or a switch between the two when there are both.
 */
export function LibraryPage({series, builtin, open, admin}: {series: boolean; builtin: boolean; open?: number; admin: boolean}) {
  const app = series ? 'sonarr' : 'radarr', title = series ? 'Series' : 'Films', appName = series ? 'Sonarr' : 'Radarr';
  // Only administrators may see connections.
  const connections = useLoad<Source[]>(admin ? '/api/connections' : null);
  const [own, setOwn] = useState(() => localStorage.getItem('library-' + app) === 'cinr');
  const kind = series ? 'tv' : 'movie';
  if (builtin && (open || !admin)) return <MediaLibrary kind={kind} open={open} admin={admin}/>;
  if (!connections.data) return <p className="empty" role="status">{connections.error || 'Loading.'}</p>;
  const sources = connections.data.filter(c => c.app === app);
  if (!sources.length) return builtin ? <MediaLibrary kind={kind} admin={admin}/> : <section className="library">
    <div className="page-head"><h1>{title}</h1></div>
    <p className="empty">Connect {appName} to see your {title.toLowerCase()} here.</p>
    <div className="actions"><a className="button primary" href="#/setup">Connect {appName}</a></div>
  </section>;
  const choose = (cinr: boolean) => { setOwn(cinr); localStorage.setItem('library-' + app, cinr ? 'cinr' : app); };
  const chips = builtin && <div className="chips source" role="group" aria-label="Library">
    <button aria-pressed={!own} onClick={() => choose(false)}>In {appName}</button>
    <button aria-pressed={own} onClick={() => choose(true)}>In CINR</button>
  </div>;
  if (builtin && own) return <MediaLibrary kind={kind} admin={admin} switcher={chips}/>;
  return <section className="library">
    <div className="page-head"><h1>{title}</h1></div>
    {chips}
    {sources.map(s => <div key={s.id}>
      {sources.length > 1 && <h2>{s.name}</h2>}
      <ConnectedLibrary source={s} series={series}/>
    </div>)}
  </section>;
}
