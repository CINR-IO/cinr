import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {Notice} from './ui';

/** The TMDB key, which titles, artwork and episode lists come from. */
export function ArtworkKey() {
  const {data, reload} = useLoad<{configured: boolean; source: string}>('/api/metadata/key');
  const [key, setKey] = useState('');
  const {message, failed, busy, run} = useAction();
  return <section>
    <p>Titles, artwork and episode lists come from TMDB. It is free: create an account at themoviedb.org, then copy the API key from Settings, API.</p>
    <Notice message={message} failed={failed}/>
    {data?.configured && <p className="meta">{data.source === 'environment' ? 'Set by TMDB_API_KEY on the server.' : 'A key is saved.'}</p>}
    {data && data.source !== 'environment' && <form className="search-row" onSubmit={e => { e.preventDefault(); run(async () => {
      await api('/api/metadata/key', {key});
      setKey(''); await reload();
      return 'Key saved';
    }); }}>
      <input type="password" autoComplete="off" aria-label="TMDB API key" placeholder={data.configured ? 'Replace the key' : 'TMDB API key'} value={key} onChange={e => setKey(e.target.value)}/>
      <button className="button primary" disabled={busy || !key.trim()}>Save key</button>
    </form>}
  </section>;
}
