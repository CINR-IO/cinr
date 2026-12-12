import {formatProgress,categoryIDs} from './format';
import {useEffect,useState} from 'react';
type Indexer={id:number;name:string;url:string;api_key:string;protocol:string;categories:number[];enabled:boolean};
type Client={id:number;name:string;url:string;kind:string;api_key:string;username:string;password:string;category:string;remote_path:string;local_path:string};
const blankIndexer:Indexer={id:0,name:'',url:'',api_key:'',protocol:'usenet',categories:[2000,5000],enabled:true};
const blankClient:Client={id:0,name:'',url:'',kind:'sabnzbd',api_key:'',username:'',password:'',category:'cinr',remote_path:'',local_path:''};
export async function request(path:string,body?:unknown){const r=await fetch(path,{method:body===undefined?'GET':'POST',headers:{'Content-Type':'application/json','X-CINR-Action':'acquisition'},body:body===undefined?undefined:JSON.stringify(body)});if(!r.ok)throw Error(await r.text());return r.status===204?null:r.json()}
export function Acquisition({page}:{page:string}){
 const [indexers,setIndexers]=useState<Indexer[]|null>(null),[clients,setClients]=useState<Client[]|null>(null),[idx,setIdx]=useState<Indexer|null>(null),[client,setClient]=useState<Client|null>(null),[queue,setQueue]=useState<any[]>([]),[message,setMessage]=useState('');
 async function run(fn:()=>Promise<void>){try{setMessage('');await fn()}catch(e){setMessage(String(e))}}
 async function load(){if(page==='Indexers')setIndexers(await request('/api/indexers')??[]);else {setClients(await request('/api/download-clients')??[]);setQueue(await request('/api/downloads')??[])}}
 useEffect(()=>{run(load);const timer=setInterval(()=>{load().catch(e=>setMessage(String(e)))},10000);return()=>clearInterval(timer)},[page]);
 // With nothing saved yet the form is the page; after that it opens on request.
 const indexer=idx??(indexers&&!indexers.length?blankIndexer:null),edit=client??(clients&&!clients.length?blankClient:null);
 return <section className="acquisition">
  <div className="page-head"><h1>{page}</h1><div className="actions">{page==='Indexers'
   ?<button className="button primary" onClick={()=>setIdx(blankIndexer)}>Add indexer</button>
   :<><button className="button primary" onClick={()=>setClient(blankClient)}>Add client</button><button className="button" onClick={()=>run(async()=>{await request('/api/downloads/poll',{});await load();setMessage('Queue refreshed')})}>Refresh queue</button></>}</div></div>
  <p className="notice" role="status">{message}</p>
  {page==='Indexers'?<>
   <p className="lead">Newznab and Torznab endpoints, directly or through Prowlarr.</p>
   <div className="tiles">{indexers?.map(x=><article className="tile" key={x.id}><h3>{x.name}</h3><p className="meta">{x.protocol==='usenet'?'Usenet':'Torrent'}, {x.enabled?'on':'off'}</p><div className="actions"><button className="button" onClick={()=>run(async()=>{await request('/api/indexers/'+x.id+'/test',{});setMessage(x.name+': connection successful')})}>Test connection</button><button className="button" onClick={()=>setIdx(x)}>Edit</button></div></article>)}</div>
   {indexer&&<form className="panel" onSubmit={e=>{e.preventDefault();run(async()=>{await request('/api/indexers',indexer);await load();setIdx(null);setMessage('Indexer saved')})}}>
    <h2>{indexer.id?'Edit '+indexer.name:'New indexer'}</h2>
    <div className="form-grid">
     <label>Name<input value={indexer.name} onChange={e=>setIdx({...indexer,name:e.target.value})}/></label>
     <label>API endpoint<input type="url" placeholder="http://prowlarr:9696/1/api" value={indexer.url} onChange={e=>setIdx({...indexer,url:e.target.value})}/></label>
     <label>API key<input type="password" autoComplete="new-password" placeholder={indexer.id?'Leave blank to keep':''} value={indexer.api_key||''} onChange={e=>setIdx({...indexer,api_key:e.target.value})}/></label>
     <label>Type<select value={indexer.protocol} onChange={e=>setIdx({...indexer,protocol:e.target.value})}><option value="usenet">Usenet (Newznab)</option><option value="torrent">Torrent (Torznab)</option></select></label>
     <label>Category IDs<input inputMode="numeric" value={indexer.categories.join(',')} onChange={e=>setIdx({...indexer,categories:categoryIDs(e.target.value)})}/></label>
    </div>
    <label className="check"><input type="checkbox" checked={indexer.enabled} onChange={e=>setIdx({...indexer,enabled:e.target.checked})}/>Enabled</label>
    <div className="actions"><button className="button primary">Save indexer</button>{idx&&<button type="button" className="button" onClick={()=>setIdx(null)}>Cancel</button>}</div>
   </form>}
  </>:<>
   <h2>Queue and history</h2>
   {!queue.length&&<p className="empty">Nothing downloading.</p>}
   <div className="stack">{queue.map(q=><article className="job" key={q.id}><div><h3>{q.name}</h3><p className="meta">{q.state}, {formatProgress(q.progress)}</p></div>{q.state!=='imported'&&q.state!=='failed'&&<button className="button" onClick={()=>run(async()=>{await request('/api/downloads/'+q.id+'/stop',{});await load();setMessage('Tracking stopped. The external job and files are retained.')})}>Stop tracking</button>}<progress aria-label={q.name+' progress'} value={q.progress} max={1}/>{q.error&&<p role="alert">{q.error}</p>}</article>)}</div>
   <h2>Clients</h2>
   <div className="tiles">{clients?.map(x=><article className="tile" key={x.id}><h3>{x.name}</h3><p className="meta">{x.kind==='sabnzbd'?'SABnzbd':'qBittorrent'}, category {x.category}</p><div className="actions"><button className="button" onClick={()=>run(async()=>{await request('/api/download-clients/'+x.id+'/test',{});setMessage(x.name+': connection successful')})}>Test connection</button><button className="button" onClick={()=>setClient(x)}>Edit</button></div></article>)}</div>
   {edit&&<form className="panel" onSubmit={e=>{e.preventDefault();run(async()=>{await request('/api/download-clients',edit);await load();setClient(null);setMessage('Client saved')})}}>
    <h2>{edit.id?'Edit '+edit.name:'New download client'}</h2>
    <p>Use a category only CINR uses. Files stay in the client after import.</p>
    <div className="form-grid">
     <label>Name<input value={edit.name} onChange={e=>setClient({...edit,name:e.target.value})}/></label>
     <label>Client<select value={edit.kind} onChange={e=>setClient({...edit,kind:e.target.value})}><option value="sabnzbd">SABnzbd</option><option value="qbittorrent">qBittorrent</option></select></label>
     <label>URL<input type="url" value={edit.url} onChange={e=>setClient({...edit,url:e.target.value})}/></label>
     {edit.kind==='sabnzbd'?<label>API key<input type="password" autoComplete="new-password" value={edit.api_key||''} onChange={e=>setClient({...edit,api_key:e.target.value})}/></label>:<><label>Username<input autoComplete="off" value={edit.username||''} onChange={e=>setClient({...edit,username:e.target.value})}/></label><label>Password<input type="password" autoComplete="new-password" value={edit.password||''} onChange={e=>setClient({...edit,password:e.target.value})}/></label></>}
     <label>Category<input value={edit.category} onChange={e=>setClient({...edit,category:e.target.value})}/></label>
     <label>Remote download folder<input placeholder="/data/downloads" value={edit.remote_path} onChange={e=>setClient({...edit,remote_path:e.target.value})}/></label>
     <label>Same folder as CINR sees it<input placeholder="/downloads" value={edit.local_path} onChange={e=>setClient({...edit,local_path:e.target.value})}/></label>
    </div>
    <div className="actions"><button className="button primary">Save client</button>{client&&<button type="button" className="button" onClick={()=>setClient(null)}>Cancel</button>}</div>
   </form>}
  </>}
 </section>
}
export function ReleaseSearch({title}:{title:number}){const [releases,R]=useState<any[]>([]),[clients,C]=useState<Client[]>([]),[client,S]=useState(''),[message,M]=useState(''),[busy,B]=useState(false);async function run(fn:()=>Promise<void>){B(true);try{M('');await fn()}catch(e){M(String(e))}finally{B(false)}}return <section><button disabled={busy} onClick={()=>run(async()=>{R(await request('/api/media/'+title+'/search',{}));C(await request('/api/download-clients'))})}>{busy?'Searching…':'Search releases'}</button><p role="status">{message}</p>{releases.length>0&&<label>Download client<select value={client} onChange={e=>S(e.target.value)}><option value="">Choose client</option>{clients.map(c=><option key={c.id} value={c.id}>{c.name} ({c.kind})</option>)}</select></label>}{releases.map(x=><article key={x.id}><h4>{x.release.title}</h4><p>{x.decision.quality||'Unknown quality'} · {(x.release.size/1024/1024/1024).toFixed(2)} GB · Score {x.decision.score}</p>{x.decision.reasons.map((r:string)=><p key={r}>{r}</p>)}<button disabled={!x.decision.accepted||!client||busy} onClick={()=>run(async()=>{await request('/api/downloads',{candidate:x.id,client:Number(client)});M('Download submitted');R([])})}>Download</button></article>)}</section>}
export function AutomaticSearch(){const [settings,S]=useState({enabled:false,usenet_client:0,torrent_client:0}),[clients,C]=useState<Client[]>([]),[message,M]=useState('');useEffect(()=>{Promise.all([request('/api/search-automation'),request('/api/download-clients')]).then(([s,c])=>{S(s);C(c)}).catch(e=>M(String(e)))},[]);return <section><h2>Automatic missing searches</h2><p>Every 15 minutes, search monitored missing media and submit the best eligible release. Series require refreshed episode metadata.</p><label><input type="checkbox" checked={settings.enabled} onChange={e=>S({...settings,enabled:e.target.checked})}/>Enable automatic acquisition</label>{(['usenet_client','torrent_client'] as const).map(key=><label key={key}>{key==='usenet_client'?'SABnzbd':'qBittorrent'}<select value={settings[key]} onChange={e=>S({...settings,[key]:Number(e.target.value)})}><option value={0}>Disabled</option>{clients.filter(c=>c.kind===(key==='usenet_client'?'sabnzbd':'qbittorrent')).map(c=><option key={c.id} value={c.id}>{c.name}</option>)}</select></label>)}<button onClick={async()=>{try{await request('/api/search-automation',settings);M('Automatic search settings saved')}catch(e){M(String(e))}}}>Save automation</button><button onClick={async()=>{try{await request('/api/search-automation/run',{});M('Search cycle completed')}catch(e){M(String(e))}}}>Run now</button><p role="status">{message}</p></section>}
