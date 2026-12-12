import React, {useCallback, useEffect, useState} from 'react';
import {createRoot} from 'react-dom/client';
import '@fontsource-variable/bricolage-grotesque';
import './style.css';
import {Calendar} from './catalogue';
import {Acquisition} from './acquisition';
import {SetupWizard} from './setup';
import {Providers} from './providers';
import {Collections} from './collections';
import {MediaLibrary} from './media';
import {Home} from './home';
import {Health} from './health';
import {Settings, type Module} from './settings';
import {Icon, Sheet, get} from './ui';

type Me = {name: string; role: string};

function route() {
  const [page = 'home', id] = location.hash.replace(/^#\/?/, '').split('/');
  return {page: page || 'home', id: Number(id) || undefined};
}

function App() {
  const [me, setMe] = useState<Me | null>(null);
  const [modules, setModules] = useState<Module[]>([]);
  const [setup, setSetup] = useState<{library: string; root: string} | null>(null);
  const [{page, id}, setRoute] = useState(route);
  const [more, setMore] = useState(false);
  const [mode, setMode] = useState(() => localStorage.getItem('appearance') || 'system');

  const loadModules = useCallback(() => { get<Module[]>('/api/modules').then(v => setModules(v ?? [])); }, []);

  useEffect(() => {
    get<Me>('/api/me').then(user => {
      setMe(user);
      if (user?.role === 'customer') return;
      loadModules();
      if (user?.role === 'admin') get<{library: string; root: string}>('/api/setup').then(setSetup);
    });
    const change = () => { setRoute(route()); setMore(false); };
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

  if (!me) return <div className="splash" role="status">cinr.</div>;

  const on = (moduleID: string) => modules.find(m => m.id === moduleID)?.mode ?? 'off';
  const builtin = {tv: on('series') === 'builtin', movie: on('movies') === 'builtin'};
  const admin = me.role === 'admin', staff = admin || me.role === 'viewer';
  const own = builtin.tv || builtin.movie, downloads = on('downloads') !== 'off';
  const pages = ([
    ['home', 'Home', true],
    ['series', 'Series', staff && builtin.tv],
    ['movies', 'Films', staff && builtin.movie],
    ['downloads', 'Downloads', admin && downloads && own],
    ['calendar', 'Calendar', staff && builtin.tv],
    ['indexers', 'Indexers', admin && downloads],
    ['discover', 'Discover', staff],
    ['collections', 'Collections', admin && own],
    ['health', 'Health', admin],
    ['settings', 'Settings', admin],
  ] as const).filter(p => p[2]);
  const current = pages.some(p => p[0] === page) ? page : 'home';
  const tabs = 4; // the rest sit behind More on a small screen

  return <>
    <header className="topbar">
      <a className="wordmark" href="#/home" aria-label="CINR home">cinr<i>.</i></a>
      <nav aria-label="Main" data-more={more}>
        {pages.map(([key, label], i) => <a key={key} href={'#/' + key} className={i < tabs ? 'tab' : 'tab extra'} aria-current={current === key ? 'page' : undefined}>
          <Icon name={key}/><span>{label}</span>
        </a>)}
        {pages.length > tabs && <button className="tab more" aria-expanded={more} aria-current={pages.findIndex(p => p[0] === current) >= tabs ? 'page' : undefined} onClick={() => setMore(v => !v)}>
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
      {(current === 'series' || current === 'movies') && <MediaLibrary key={current} kind={current === 'series' ? 'tv' : 'movie'} open={id} admin={admin}/>}
      {current === 'downloads' && <Acquisition key="downloads" page="Downloads"/>}
      {current === 'indexers' && <Acquisition key="indexers" page="Indexers"/>}
      {current === 'calendar' && <Calendar/>}
      {current === 'discover' && <Providers/>}
      {current === 'collections' && <Collections/>}
      {current === 'health' && <Health/>}
      {current === 'settings' && <Settings modules={modules} changed={loadModules}/>}
    </main>
    {setup && !setup.library && <Sheet label="Set up CINR" onClose={() => setSetup({...setup, library: 'My media'})}>
      <SetupWizard root={setup.root} done={library => setSetup({...setup, library})}/>
    </Sheet>}
  </>;
}

createRoot(document.getElementById('root')!).render(<App/>);
if ('serviceWorker' in navigator && window.isSecureContext) navigator.serviceWorker.register('/sw.js').catch(() => {});
