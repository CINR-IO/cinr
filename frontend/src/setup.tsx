import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {ConnectApps} from './connect';
import {AutomaticSearch, DownloadClients, Indexers} from './acquisition';
import {FolderField, Library} from './folders';
import {ArtworkKey} from './keys';
import {standardProfile} from './media';
import type {Module} from './settings';
import {Notice} from './ui';

type Step = 'welcome' | 'apps' | 'folders' | 'artwork' | 'downloads' | 'quality' | 'done';

/** First run: choose what CINR does, then give it folders, a key and somewhere to download. */
export function SetupWizard({modules, changed, done}: {modules: Module[]; changed: () => void; done: () => void}) {
  const [step, setStep] = useState<Step>('welcome');
  const mode = (id: string) => modules.find(m => m.id === id)?.mode ?? 'off';
  const tv = mode('series') === 'builtin', movie = mode('movies') === 'builtin';
  const steps: Step[] = tv || movie ? ['welcome', 'apps', 'folders', 'artwork', 'downloads', 'quality', 'done'] : ['welcome', 'apps', 'done'];
  const at = Math.max(0, steps.indexOf(step));
  const next = () => { setStep(steps[at + 1]); scrollTo(0, 0); };
  const {message, failed, busy, run} = useAction();
  const finish = (to: string) => run(async () => {
    await api('/api/setup', {library: 'CINR'});
    done();
    location.hash = to;
  });
  const titles: Record<Step, string> = {welcome: 'Welcome to CINR', apps: 'Connect your apps', folders: 'Where is your media?', artwork: 'Artwork and episode lists', downloads: 'Downloading', quality: 'Quality', done: 'Ready'};

  return <section className="setup">
    <div className="steps" role="img" aria-label={`Step ${at + 1} of ${steps.length}`}>{steps.map((s, i) => <i key={s} data-done={i <= at}/>)}</div>
    <h1>{titles[step]}</h1>
    <Notice message={message} failed={failed}/>

    {step === 'welcome' && <>
      <p className="lead">Choose what CINR looks after. You can change this later in Settings.</p>
      {([['series', 'Series', 'Sonarr'], ['movies', 'Films', 'Radarr'], ['livetv', 'Live TV', '']] as const).map(([id, name, app]) => <div className="module" key={id}>
        <div><strong>{name}</strong><p className="meta">{id === 'livetv' ? 'Playlists and TV pairing.' : `CINR can do this itself, or manage your ${app}.`}</p></div>
        <div className="chips" role="group" aria-label={name}>
          {modules.find(m => m.id === id)?.modes.map(m => <button key={m} aria-pressed={mode(id) === m} onClick={() => run(async () => { await api('/api/modules/' + id, {mode: m}, 'PUT'); changed(); })}>
            {m === 'off' ? 'Off' : m === 'connected' ? 'Use ' + app : id === 'livetv' ? 'On' : 'Run in CINR'}
          </button>)}
        </div>
      </div>)}
      <div className="actions"><button className="button primary" onClick={next}>Continue</button><button className="button" disabled={busy} onClick={() => finish('#/home')}>Skip setup</button></div>
    </>}

    {step === 'apps' && <>
      <ConnectApps changed={changed}/>
      <div className="actions"><button className="button primary" onClick={next}>Continue</button></div>
    </>}

    {step === 'folders' && <Folders tv={tv} movie={movie} next={next}/>}

    {step === 'artwork' && <>
      <ArtworkKey/>
      <div className="actions"><button className="button primary" onClick={next}>Continue</button></div>
    </>}

    {step === 'downloads' && <>
      <h2>Download client</h2><DownloadClients/>
      <h2>Indexer</h2><Indexers/>
      <p className="meta">Save each one before continuing.</p>
      <div className="actions"><button className="button primary" onClick={next}>Continue</button></div>
    </>}

    {step === 'quality' && <>
      {tv && <QualityChoice kind="tv" label="Series"/>}
      {movie && <QualityChoice kind="movie" label="Films"/>}
      <h2>Search by itself</h2><AutomaticSearch/>
      <div className="actions"><button className="button primary" onClick={next}>Continue</button></div>
    </>}

    {step === 'done' && <>
      <p className="lead">Add something to get started.</p>
      <div className="actions">
        {tv && <button className="button primary" disabled={busy} onClick={() => finish('#/series')}>Add a series</button>}
        {movie && <button className="button" disabled={busy} onClick={() => finish('#/movies')}>Add a film</button>}
        {mode('series') === 'connected' && <button className="button primary" disabled={busy} onClick={() => finish('#/series')}>See your series</button>}
        {mode('movies') === 'connected' && <button className="button" disabled={busy} onClick={() => finish('#/movies')}>See your films</button>}
        {mode('livetv') !== 'off' && <button className="button" disabled={busy} onClick={() => finish('#/livetv')}>Add a playlist or TV</button>}
        <button className="button" disabled={busy} onClick={() => finish('#/home')}>Go to home</button>
      </div>
    </>}
  </section>;
}

function Folders({tv, movie, next}: {tv: boolean; movie: boolean; next: () => void}) {
  const saved = useLoad<Library[]>('/api/libraries');
  const [chosen, setChosen] = useState<Record<string, string>>({});
  const {message, failed, busy, run} = useAction();
  const existing = (kind: string) => saved.data?.find(l => l.kind === kind || l.kind === 'mixed')?.path ?? '';
  const series = chosen.tv ?? existing('television'), films = chosen.movie ?? existing('movies');
  const save = () => run(async () => {
    const libraries: Library[] = [];
    if (tv && movie && series === films) libraries.push({name: 'Media', path: series, kind: 'mixed'});
    else {
      if (tv) libraries.push({name: 'Series', path: series, kind: 'television'});
      if (movie) libraries.push({name: 'Films', path: films, kind: 'movies'});
    }
    await api('/api/libraries', [...libraries, ...(saved.data ?? []).filter(l => l.kind === 'music')]);
    next();
  });
  return <>
    <p className="lead">Pick a folder for each. Files you already have stay where they are.</p>
    <Notice message={message} failed={failed}/>
    {tv && <FolderField label="Series folder" value={series} onChange={p => setChosen({...chosen, tv: p})}/>}
    {movie && <FolderField label="Films folder" value={films} onChange={p => setChosen({...chosen, movie: p})}/>}
    <div className="actions"><button className="button primary" disabled={busy || (tv && !series) || (movie && !films)} onClick={save}>Save and continue</button></div>
  </>;
}

const presets = [
  ['1080p', 'Good quality, sensible sizes'],
  ['4K', 'Best picture, large files'],
  ['720p', 'Small files'],
] as const;

function QualityChoice({kind, label}: {kind: string; label: string}) {
  const {data, reload} = useLoad<{id: number; name: string}[]>('/api/profiles?kind=' + kind);
  const {message, failed, busy, run} = useAction();
  const create = (name: string) => run(async () => {
    const resolution = name === '4K' ? '2160p' : name;
    const qualities = ['HDTV', 'WEBRip', 'WEB-DL', 'Bluray'].map(source => `${source} ${resolution}`);
    await api('/api/profiles', {...standardProfile(kind), name, qualities, cutoff: 'WEB-DL ' + resolution,
      max_mb: name === '4K' ? (kind === 'tv' ? 25000 : 90000) : standardProfile(kind).max_mb});
    await reload();
    return name + ' profile added';
  });
  return <div className="module">
    <div><strong>{label}</strong><p className="meta">{data?.length ? 'Profiles: ' + data.map(p => p.name).join(', ') : 'Choose at least one.'}</p><Notice message={message} failed={failed}/></div>
    <div className="chips" role="group" aria-label={label + ' quality'}>
      {presets.map(([name, hint]) => <button key={name} title={hint} disabled={busy} aria-pressed={!!data?.some(p => p.name === name)} onClick={() => { if (!data?.some(p => p.name === name)) create(name); }}>{name}</button>)}
    </div>
  </div>;
}
