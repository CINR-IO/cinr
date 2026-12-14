import React, {useEffect, useState} from 'react';
import {Shelf, get} from './ui';
import {platform, when, type TV} from './tvs';
import type {Playlist} from './playlists';

type Channel = {key: string; name: string; favourite: boolean; hidden: boolean; qualities: {label: string}[]; now?: {title: string}};
type Data = {playlists: Playlist[]; channels: Channel[]; tvs: TV[]};

async function load(): Promise<Data> {
  const [playlists, tvs] = await Promise.all([get<Playlist[]>('/api/playlists'), get<TV[]>('/api/devices')]);
  const channels = playlists?.length ? await get<Channel[]>(`/api/playlists/${playlists[0].id}/channels`) : null;
  // Favourites first: they are what gets watched.
  const shown = (channels ?? []).filter(c => !c.hidden).sort((a, b) => Number(b.favourite) - Number(a.favourite));
  return {playlists: playlists ?? [], channels: shown.slice(0, 24), tvs: tvs ?? []};
}

/** What is still to do before a TV shows channels. */
function Start({data, admin}: {data: Data; admin: boolean}) {
  const steps = [
    {done: data.playlists.length > 0, title: 'Add your playlist', text: 'An Xtream login or an M3U link from your provider.', href: '#/playlists', action: 'Add playlist'},
    {done: data.tvs.length > 0, title: 'Link your TV', text: 'Open CINR on the TV, then scan the code it shows or type it here.', href: '#/tvs', action: 'Link a TV'},
  ];
  const next = steps.findIndex(s => !s.done);
  return <section className="start">
    <h1>{data.playlists.length ? 'Now your TV' : 'Get your channels on your TV'}</h1>
    <ol>
      {steps.map((s, i) => <li key={s.title} data-done={s.done}>
        <div><h2>{s.title}</h2><p className="meta">{s.done ? 'Done' : s.text}</p></div>
        {!s.done && <a className={i === next ? 'button primary' : 'button'} href={s.href}>{s.action}</a>}
      </li>)}
    </ol>
    {admin && <p className="meta">Want the provider to see another country, or not your home connection? <a href="#/vpn">Add your own VPN</a>.</p>}
  </section>;
}

export function Home({admin}: {admin: boolean}) {
  const [data, setData] = useState<Data | null>(null);
  useEffect(() => {
    let alive = true;
    const refresh = () => load().then(d => { if (alive) setData(d); }).catch(() => {});
    refresh();
    const id = setInterval(refresh, 30000);
    return () => { alive = false; clearInterval(id); };
  }, []);
  if (!data) return <section className="start" role="status"><p className="meta">Loading…</p></section>;
  const ready = data.playlists.length > 0 && data.tvs.length > 0;
  return <>
    {ready ? <div className="page-head"><h1>Live TV</h1></div> : <Start data={data} admin={admin}/>}
    {data.channels.length > 0 && <Shelf title={data.playlists[0].name} href="#/playlists">
      {data.channels.map(c => <article className="card channel" key={c.key}>
        <span className="channel-face" data-versions={Math.min(c.qualities.length, 3)}><span>{c.name}</span></span>
        <small>{c.now?.title ?? c.qualities.map(q => q.label).join(', ')}</small>
      </article>)}
    </Shelf>}
    {data.tvs.length > 0 && <Shelf title="Your TVs" href="#/tvs">
      {data.tvs.map(tv => <article className="card wide" key={tv.id}>
        <strong>{tv.name}</strong>
        <small>{platform(tv.platform)}, last seen {when(tv.seen)}</small>
      </article>)}
    </Shelf>}
  </>;
}
