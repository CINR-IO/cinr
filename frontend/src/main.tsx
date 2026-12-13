import React, {useCallback, useEffect, useState} from 'react';
import {createRoot} from 'react-dom/client';
import '@fontsource-variable/bricolage-grotesque';
import './style.css';
import {Logo, LogoFan} from './logo';
import {Calendar} from './calendar';
import {DownloadsPage} from './activity';
import {Files} from './files';
import {LiveTV} from './livetv';
import {Wanted} from './wanted';
import {SetupWizard} from './setup';
import {Providers} from './providers';
import {Collections} from './collections';
import {LibraryPage} from './library';
import {Home} from './home';
import {Health} from './health';
import {Settings, type Module} from './settings';
import {Icon, get} from './ui';

type Me = {name: string; role: string};

function route() {
  // A TV's QR code opens /link?code=…
  if (location.pathname === '/link' && !location.hash) return {page: 'link', id: undefined};
  const [page = 'home', id] = location.hash.replace(/^#\/?/, '').split('/');
  return {page: page || 'home', id: Number(id) || undefined};
}
const pairCode = new URLSearchParams(location.search).get('code') ?? undefined;

function App() {
  const [me, setMe] = useState<Me | null>(null);
  const [modules, setModules] = useState<Module[]>([]);
  const [, setSetup] = useState<{library: string} | null>(null);
  const [{page, id}, setRoute] = useState(route);
  const [more, setMore] = useState(false);
  const [mode, setMode] = useState(() => localStorage.getItem('appearance') || 'system');

  const loadModules = useCallback(() => { get<Module[]>('/api/modules').then(v => setModules(v ?? [])); }, []);

  useEffect(() => {
    get<Me>('/api/me').then(user => {
      setMe(user);
      if (user?.role === 'customer') return;
      loadModules();
      // A new install opens on setup.
      if (user?.role === 'admin') get<{library: string}>('/api/setup').then(v => {
        setSetup(v);
        if (v && !v.library && route().page === 'home') location.hash = '#/setup';
      });
    });
    const change = () => {
      if (location.pathname === '/link') history.replaceState(null, '', '/' + location.hash);
      setRoute(route()); setMore(false);
    };
    addEventListener('hashchange', change);
    return () => removeEventListener('hashchange', change);
  }, []);

  useEffect(() => { scrollTo(0, 0); }, [page]);

  useEffect(() => {
    const q = matchMedia('(prefers-color-scheme: dark)');
    const apply = () => {
      const theme = mode === 'system' ? (q.matches ? 'dark' : 'light') : mode;
      document.documentElement.dataset.theme = theme;
      document.querySelector('meta[name=theme-color]')?.setAttribute('content', theme === 'dark' ? '#000000' : '#f5f6f8');
    };
    apply();
    localStorage.setItem('appearance', mode);
    q.addEventListener('change', apply);
    return () => q.removeEventListener('change', apply);
  }, [mode]);

  async function logout() {
    await fetch('/api/logout', {method: 'POST', headers: {'X-CINR-Action': 'logout'}});
    location.href = '/login';
  }

  if (!me) return <div className="splash" role="status"><LogoFan/></div>;

  const on = (moduleID: string) => modules.find(m => m.id === moduleID)?.mode ?? 'off';
  const builtin = {tv: on('series') === 'builtin', movie: on('movies') === 'builtin'};
  const admin = me.role === 'admin', staff = admin || me.role === 'viewer';
  const own = builtin.tv || builtin.movie, downloads = on('downloads') !== 'off';
  // Sonarr or Radarr, used from CINR.
  const theirs = on('series') === 'connected' || on('movies') === 'connected';
  const liveTV = me.role === 'customer' || on('livetv') !== 'off';
  const pages = ([
    ['home', 'Home', me.role !== 'customer'],
    ['series', 'Series', staff && builtin.tv || admin && on('series') === 'connected'],
    ['movies', 'Films', staff && builtin.movie || admin && on('movies') === 'connected'],
    ['wanted', 'Wanted', staff && own],
    ['downloads', 'Downloads', admin && (downloads || theirs)],
    ['files', 'Files', staff && own],
    ['calendar', 'Calendar', staff && builtin.tv || admin && (own || theirs)],
    ['livetv', liveTV ? 'Live TV' : 'TVs', true],
    ['discover', 'Discover', staff],
    ['settings', 'Settings', admin],
  ] as const).filter(p => p[2]);
  // Pages reached from Settings or a link, without a tab of their own.
  const extra: Record<string, boolean> = {setup: admin, collections: admin && own, health: admin, link: true};
  const current = pages.some(p => p[0] === page) || extra[page] ? page : pages[0][0];
  const tab = current === 'link' ? 'livetv' : ['setup', 'collections', 'health'].includes(current) ? 'settings' : current;
  const tabs = 4; // the rest sit behind More on a small screen

  return <>
    <header className="topbar">
      <a className="wordmark" href="#/home" aria-label="CINR home"><Logo/></a>
      <nav aria-label="Main" data-more={more}>
        {pages.map(([key, label], i) => <a key={key} href={'#/' + key} className={i < tabs ? 'tab' : 'tab extra'} aria-current={tab === key ? 'page' : undefined}>
          <Icon name={key}/><span>{label}</span>
        </a>)}
        {pages.length > tabs && <button className="tab more" aria-expanded={more} aria-current={pages.findIndex(p => p[0] === tab) >= tabs ? 'page' : undefined} onClick={() => setMore(v => !v)}>
          <Icon name="more"/><span>More</span>
        </button>}
      </nav>
      <div className="account">
        <select aria-label="Appearance" value={mode} onChange={e => setMode(e.target.value)}>
          <option value="system">Auto</option><option value="light">Day</option><option value="dark">Night</option>
        </select>
        <button className="button" onClick={logout}>Sign out</button>
      </div>
    </header>
    <main>
      {current === 'home' && (me.role === 'customer' || modules.length > 0) && <Home role={me.role} builtin={builtin} liveTV={me.role === 'customer' || on('livetv') !== 'off'}/>}
      {(current === 'series' || current === 'movies') && modules.length > 0 && <LibraryPage key={current} series={current === 'series'} builtin={current === 'series' ? builtin.tv : builtin.movie} open={id} admin={admin}/>}
      {current === 'wanted' && <Wanted admin={admin}/>}
      {current === 'downloads' && <DownloadsPage own={own && downloads}/>}
      {current === 'files' && <Files admin={admin}/>}
      {current === 'calendar' && <Calendar own={builtin.tv} admin={admin}/>}
      {(current === 'livetv' || current === 'link') && <LiveTV key={current} liveTV={liveTV} vpn={admin && on('vpn') !== 'off'} code={current === 'link' ? pairCode : undefined}/>}
      {current === 'discover' && <Providers/>}
      {current === 'collections' && <Collections/>}
      {current === 'health' && <Health/>}
      {current === 'settings' && <Settings modules={modules} changed={loadModules}/>}
      {current === 'setup' && modules.length > 0 && <SetupWizard modules={modules} changed={loadModules} done={() => setSetup(s => s && {...s, library: 'CINR'})}/>}
    </main>
  </>;
}

createRoot(document.getElementById('root')!).render(<App/>);
if ('serviceWorker' in navigator && window.isSecureContext) navigator.serviceWorker.register('/sw.js').catch(() => {});
