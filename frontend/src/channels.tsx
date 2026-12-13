import React, {useEffect, useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Notice, Sheet} from './ui';

type Programme = {start: number; stop: number; title: string};
type Channel = {key: string; name: string; category: string; favourite: boolean; hidden: boolean; number?: number; qualities: {label: string}[];
  guide_id?: string; guide_chosen?: boolean; no_guide?: boolean; now?: Programme; next?: Programme};
type Category = {name: string; channels: number; hidden: boolean};
type GuideChannel = {id: string; name: string};

const clock = (seconds: number) => new Date(seconds * 1000).toLocaleTimeString(undefined, {hour: '2-digit', minute: '2-digit'});

/** Search, name, number, hide, merge and split a playlist's channels, and match them to the TV guide. */
export function Channels({playlist, onClose}: {playlist: {id: number; name: string; has_guide: boolean}; onClose: () => void}) {
  const base = '/api/playlists/' + playlist.id;
  const [typed, setTyped] = useState('');
  const [query, setQuery] = useState('');
  const [category, setCategory] = useState<string | null>(null);
  const [unmatched, setUnmatched] = useState(false);
  const [limit, setLimit] = useState(60);
  const params = new URLSearchParams();
  if (query) params.set('q', query);
  if (category !== null) params.set('category', category);
  if (unmatched) params.set('guide', 'none');
  const channels = useLoad<Channel[]>(`${base}/channels?${params}`, 60000);
  const categories = useLoad<Category[]>(base + '/categories');
  const [picked, setPicked] = useState<string[]>([]);
  const [from, setFrom] = useState('1');
  const [editing, setEditing] = useState<string | null>(null);
  const {message, failed, busy, run} = useAction();
  useEffect(() => { const t = setTimeout(() => { setQuery(typed.trim()); setLimit(60); }, 300); return () => clearTimeout(t); }, [typed]);
  const act = (action: () => Promise<string | void>) => run(async () => { const said = await action(); await Promise.all([channels.reload(), categories.reload()]); return said; });
  const edit = (c: Channel, change: object) => act(async () => { await api(`${base}/channels/${encodeURIComponent(c.key)}`, change); });
  const bulk = (change: object, said: string) => act(async () => { await api(base + '/channels', {channels: picked, ...change}); setPicked([]); return said; });
  const current = categories.data?.find(c => c.name === category);
  const shown = channels.data?.slice(0, limit) ?? [];

  return <Sheet label={playlist.name + ' channels'} onClose={onClose}>
    <h2>{playlist.name}</h2>
    <Notice message={message || channels.error} failed={failed || !!channels.error}/>
    <div className="search-row"><input type="search" aria-label="Search channels" placeholder="Search channels" value={typed} onChange={e => setTyped(e.target.value)}/></div>
    <label>Group<select value={category === null ? 'all' : 'g:' + category} onChange={e => { setCategory(e.target.value === 'all' ? null : e.target.value.slice(2)); setLimit(60); }}>
      <option value="all">All groups</option>
      {categories.data?.map(c => <option key={c.name} value={'g:' + c.name}>{c.name || 'No group'} ({c.channels}){c.hidden ? ', hidden' : ''}</option>)}
    </select></label>
    <div className="actions">
      {current && <button className="button" onClick={() => act(async () => { await api(base + '/categories', {name: current.name, hidden: !current.hidden}); })}>{current.hidden ? 'Show this group' : 'Hide this group'}</button>}
      {playlist.has_guide && <button className="button" aria-pressed={unmatched} onClick={() => { setUnmatched(v => !v); setLimit(60); }}>{unmatched ? 'Show all channels' : 'Only without a guide'}</button>}
      {!!channels.data?.length && <button className="button" onClick={() => setPicked(channels.data!.map(c => c.key).slice(0, 5000))}>Select all {channels.data.length}</button>}
    </div>
    {channels.data && <p className="meta">{channels.data.length} channels. Tick some to hide, number or merge them.</p>}
    {shown.map(c => <div className={c.hidden ? 'channel-row hidden' : 'channel-row'} key={c.key}>
      <input type="checkbox" aria-label={'Select ' + c.name} checked={picked.includes(c.key)} onChange={e => setPicked(e.target.checked ? [...picked, c.key] : picked.filter(k => k !== c.key))}/>
      <div>
        <strong>{c.number ? c.number + '. ' : ''}{c.name}</strong>
        <small>{c.qualities.map(q => q.label).join(', ')}{c.category && ' in ' + c.category}</small>
        {c.now && <small className="on-now">Now: {c.now.title}, until {clock(c.now.stop)}</small>}
        {c.next && <small>Next: {c.next.title} at {clock(c.next.start)}</small>}
        {c.no_guide && <small className="no-guide">No TV guide</small>}
        <div className="actions">
          <button className="button" aria-pressed={c.favourite} onClick={() => edit(c, {favourite: !c.favourite})}>{c.favourite ? 'Favourite' : 'Add to favourites'}</button>
          <button className="button" onClick={() => edit(c, {hidden: !c.hidden})}>{c.hidden ? 'Show' : 'Hide'}</button>
          <button className="button" aria-expanded={editing === c.key} onClick={() => setEditing(editing === c.key ? null : c.key)}>Edit</button>
          {c.qualities.length > 1 && <button className="button" onClick={() => act(async () => { await api(`${base}/channels/${encodeURIComponent(c.key)}/split`, {}); return 'Split into separate channels'; })}>Split</button>}
        </div>
        {editing === c.key && <Edit base={base} channel={c} hasGuide={playlist.has_guide} busy={busy} save={(change, said) => act(async () => {
          await api(`${base}/channels/${encodeURIComponent(c.key)}`, change);
          setEditing(null);
          return said;
        })}/>}
      </div>
    </div>)}
    {(channels.data?.length ?? 0) > limit && <button className="button" onClick={() => setLimit(limit + 60)}>Show more</button>}
    {!!picked.length && <div className="picked" role="group" aria-label="Selected channels">
      <strong>{picked.length} selected</strong>
      <div className="actions">
        <button className="button" disabled={busy} onClick={() => bulk({hidden: true}, 'Hidden')}>Hide</button>
        <button className="button" disabled={busy} onClick={() => bulk({hidden: false}, 'Shown')}>Show</button>
        {picked.length > 1 && picked.length <= 20 && <button className="button" disabled={busy} onClick={() => act(async () => { await api(base + '/merge', {channels: picked}); setPicked([]); return 'Channels merged'; })}>Merge</button>}
        <button className="button" onClick={() => setPicked([])}>Clear</button>
      </div>
      <form className="number-row" onSubmit={e => { e.preventDefault(); bulk({number_from: Number(from)}, Number(from) ? 'Numbered in the order you ticked them' : 'Numbers removed'); }}>
        <label>Number from<input type="number" inputMode="numeric" min="0" max="90000" required value={from} onChange={e => setFrom(e.target.value)}/></label>
        <button className="button primary" disabled={busy}>Number</button>
      </form>
    </div>}
  </Sheet>;
}

function Edit({base, channel, hasGuide, busy, save}: {base: string; channel: Channel; hasGuide: boolean; busy: boolean; save: (change: object, said: string) => void}) {
  const [name, setName] = useState(channel.name);
  const [number, setNumber] = useState(String(channel.number ?? ''));
  const [typed, setTyped] = useState('');
  const found = useLoad<GuideChannel[]>(typed.trim().length > 1 ? `${base}/guide-channels?q=${encodeURIComponent(typed.trim())}` : null);
  return <div className="channel-edit">
    <form onSubmit={e => { e.preventDefault(); save({...(name === channel.name ? {} : {name}), position: Number(number) || 0}, 'Channel saved'); }}>
      <label>Name<input value={name} maxLength={200} placeholder="Leave empty for the playlist's name" onChange={e => setName(e.target.value)}/></label>
      <label>Channel number<input type="number" inputMode="numeric" min="0" max="100000" value={number} onChange={e => setNumber(e.target.value)}/></label>
      <div className="actions"><button className="button primary" disabled={busy}>Save</button></div>
    </form>
    {hasGuide && <>
      <label>Find in TV guide<input type="search" placeholder="Type a channel name" value={typed} onChange={e => setTyped(e.target.value)}/></label>
      {channel.guide_chosen && <div className="actions"><button className="button" disabled={busy} onClick={() => save({guide: ''}, 'Guide matched automatically again')}>Match automatically</button></div>}
      {typed.trim().length > 1 && <ul className="found">
        {found.data?.map(g => <li key={g.id}>
          <span>{g.name}<small> {g.id}</small></span>
          <button className="button" disabled={busy} onClick={() => save({guide: g.id}, 'Guide set to ' + g.name)}>Use</button>
        </li>)}
      </ul>}
      {typed.trim().length > 1 && found.data && !found.data.length && <p className="meta">No guide channel by that name.</p>}
    </>}
  </div>;
}
