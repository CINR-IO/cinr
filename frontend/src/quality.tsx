import React, {useState} from 'react';
import {api, useAction, useLoad} from './api';
import {QualityDefinitions} from './catalogue';
import {standardProfile} from './media';
import {Notice, Sheet} from './ui';

type Profile = {
  id: number; kind: string; name: string; qualities: string[]; upgrade: boolean; cutoff: string;
  min_mb: number; max_mb: number; groups?: string[][]; formats?: {name: string; pattern: string; score: number}[];
  minimum_score?: number; review_required?: boolean;
};

const allQualities = ['HDTV 720p', 'WEBRip 720p', 'WEB-DL 720p', 'Bluray 720p', 'HDTV 1080p', 'WEBRip 1080p', 'WEB-DL 1080p', 'Bluray 1080p', 'Remux 1080p', 'HDTV 2160p', 'WEBRip 2160p', 'WEB-DL 2160p', 'Bluray 2160p', 'Remux 2160p'];

export function QualitySheet({kind, onClose}: {kind: string; onClose: () => void}) {
  const profiles = useLoad<Profile[]>('/api/profiles?kind=' + kind);
  const [edit, setEdit] = useState<Profile>(() => ({...standardProfile(kind), name: 'New profile'}));
  const {message, failed, run, setMessage} = useAction();
  return <Sheet label="Quality profiles" onClose={onClose}>
    <h2>Quality profiles</h2>
    <Notice message={message} failed={failed}/>
    <label>Profile<select value={edit.id} onChange={e => setEdit(profiles.data?.find(p => p.id === Number(e.target.value)) || {...standardProfile(kind), name: 'New profile'})}>
      <option value="0">New profile</option>
      {profiles.data?.map(p => <option key={p.id} value={p.id}>{p.name}</option>)}
    </select></label>
    <label>Name<input value={edit.name} onChange={e => setEdit({...edit, name: e.target.value})}/></label>
    <fieldset><legend>Accepted qualities</legend><div className="checks">
      {allQualities.map(q => <label key={q}><input type="checkbox" checked={edit.qualities.includes(q)} onChange={e => setEdit({...edit, qualities: e.target.checked ? [...edit.qualities, q] : edit.qualities.filter(x => x !== q)})}/>{q}</label>)}
    </div></fieldset>
    <label className="check"><input type="checkbox" checked={edit.upgrade} onChange={e => setEdit({...edit, upgrade: e.target.checked})}/>Allow upgrades</label>
    <div className="form-grid">
      <label>Stop upgrading at<select value={edit.cutoff} onChange={e => setEdit({...edit, cutoff: e.target.value})}>{edit.qualities.map(q => <option key={q}>{q}</option>)}</select></label>
      <label>Minimum MB<input type="number" inputMode="numeric" value={edit.min_mb} onChange={e => setEdit({...edit, min_mb: Number(e.target.value)})}/></label>
      <label>Maximum MB<input type="number" inputMode="numeric" value={edit.max_mb} onChange={e => setEdit({...edit, max_mb: Number(e.target.value)})}/></label>
    </div>
    <h3>Preference, lowest first</h3>
    {edit.qualities.map((q, i) => <div className="order" key={q}><span>{q}</span>
      <button className="button" aria-label={`Move ${q} down`} disabled={i === 0} onClick={() => { const order = [...edit.qualities]; [order[i - 1], order[i]] = [order[i], order[i - 1]]; setEdit({...edit, qualities: order, groups: []}); }}>Lower</button>
      <button className="button" aria-label={`Move ${q} up`} disabled={i === edit.qualities.length - 1} onClick={() => { const order = [...edit.qualities]; [order[i + 1], order[i]] = [order[i], order[i + 1]]; setEdit({...edit, qualities: order, groups: []}); }}>Higher</button>
    </div>)}
    <details><summary>Advanced rules</summary>
      <label>Quality groups (JSON arrays, lowest first)<textarea key={'groups-' + edit.id} defaultValue={JSON.stringify(edit.groups || [], null, 2)} onBlur={e => { try { const groups = JSON.parse(e.target.value); if (!Array.isArray(groups)) throw Error('Use an array'); setEdit({...edit, groups}); } catch (err) { setMessage(String(err)); } }}/></label>
      <label>Custom formats (JSON: name, pattern, score)<textarea key={'formats-' + edit.id} defaultValue={JSON.stringify(edit.formats || [], null, 2)} onBlur={e => { try { const formats = JSON.parse(e.target.value); if (!Array.isArray(formats)) throw Error('Use an array'); setEdit({...edit, formats}); } catch (err) { setMessage(String(err)); } }}/></label>
      <label>Minimum custom score<input type="number" value={edit.minimum_score || 0} onChange={e => setEdit({...edit, minimum_score: Number(e.target.value)})}/></label>
    </details>
    {edit.review_required && <label className="check"><input type="checkbox" checked={edit.review_required} onChange={e => setEdit({...edit, review_required: e.target.checked})}/>Migrated profile needs review (clear after adapting its rules)</label>}
    <button className="button primary" onClick={() => run(async () => { await api('/api/profiles', edit); await profiles.reload(); return 'Profile saved'; })}>Save profile</button>
    <QualityDefinitions kind={kind}/>
  </Sheet>;
}
