import React, {useEffect, useState} from 'react';
import {createRoot} from 'react-dom/client';
import '@fontsource-variable/bricolage-grotesque';
import './style.css';
import {Logo, LogoFan} from './logo';
import {Home} from './home';
import {Playlists} from './playlists';
import {Settings} from './settings';
import {TVs} from './tvs';
import {VPN} from './vpn';
import {Icon, get} from './ui';

type Me = {name: string; role: string};

function route() {
  // A TV's QR code opens /link?code=…
  if (location.pathname === '/link' && !location.hash) return 'link';
  return location.hash.replace(/^#\/?/, '') || 'home';
}
const pairCode = new URLSearchParams(location.search).get('code') ?? undefined;

function App() {
  const [me, setMe] = useState<Me | null>(null);
  const [page, setPage] = useState(route);
  const [mode, setMode] = useState(() => localStorage.getItem('appearance') || 'system');

  useEffect(() => {
    get<Me>('/api/me').then(setMe);
    const change = () => {
      if (location.pathname === '/link') history.replaceState(null, '', '/' + location.hash);
      setPage(route());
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

  const admin = me.role === 'admin';
  const pages = ([
    ['home', 'Home', true],
    ['playlists', 'Playlists', true],
    ['tvs', 'TVs', true],
    ['vpn', 'VPN', admin],
    ['settings', 'Settings', admin],
  ] as const).filter(p => p[2]);
  const current = page === 'link' ? 'tvs' : pages.some(p => p[0] === page) ? page : 'home';

  return <>
    <header className="topbar">
      <a className="wordmark" href="#/home" aria-label="CINR home"><Logo/></a>
      <nav aria-label="Main">
        {pages.map(([key, label]) => <a key={key} href={'#/' + key} className="tab" aria-current={current === key ? 'page' : undefined}>
          <Icon name={key}/><span>{label}</span>
        </a>)}
      </nav>
      <div className="account">
        <select aria-label="Appearance" value={mode} onChange={e => setMode(e.target.value)}>
          <option value="system">Auto</option><option value="light">Day</option><option value="dark">Night</option>
        </select>
        <button className="button" onClick={logout}>Sign out</button>
      </div>
    </header>
    <main>
      {current === 'home' && <Home admin={admin}/>}
      {current === 'playlists' && <Playlists admin={admin}/>}
      {current === 'tvs' && <TVs code={page === 'link' ? pairCode : undefined}/>}
      {current === 'vpn' && <VPN/>}
      {current === 'settings' && <Settings/>}
    </main>
  </>;
}

createRoot(document.getElementById('root')!).render(<App/>);
if ('serviceWorker' in navigator && window.isSecureContext) navigator.serviceWorker.register('/sw.js').catch(() => {});
