import {test,after} from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {createServer} from 'vite';
const vite=await createServer({server:{middlewareMode:true},appType:'custom',optimizeDeps:{noDiscovery:true,entries:[]}});
after(()=>vite.close());
test('every screen renders its controls before any data arrives',async()=>{
 const load=path=>vite.ssrLoadModule(path);
 const {Indexers,DownloadClients,AutomaticSearch}=await load('/src/acquisition.tsx');
 const {MigrationWizard,ManualImport}=await load('/src/catalogue.tsx');
 const {Calendar}=await load('/src/calendar.tsx');
 const {MediaLibrary}=await load('/src/media.tsx');
 const {Settings}=await load('/src/settings.tsx');
 const {Health}=await load('/src/health.tsx');
 const {Wanted}=await load('/src/wanted.tsx');
 const {Files}=await load('/src/files.tsx');
 const {Downloads}=await load('/src/activity.tsx');
 const {LiveTV}=await load('/src/livetv.tsx');
 const {SetupWizard}=await load('/src/setup.tsx');
 const modules=[{id:'series',name:'Series',mode:'builtin',modes:['off','connected','builtin']}];
 for(const [component,props,text] of [
  [Indexers,{},'Add indexer'],
  [DownloadClients,{},'Add download client'],
  [MigrationWizard,{},'Migration source'],
  [ManualImport,{},'Preview files'],
  [AutomaticSearch,{},'Enable automatic acquisition'],
  [Calendar,{own:true,admin:true},'Calendar'],
  [MediaLibrary,{kind:'tv'},'Add series'],
  [MediaLibrary,{kind:'movie',open:1},'Loading'],
  [Settings,{modules,changed(){}},'Turn parts of CINR on or off'],
  [Health,{},'Scan library'],
  [Wanted,{admin:true},'Upgrades'],
  [Files,{admin:true},'Unmatched'],
  [Downloads,{},'History'],
  [LiveTV,{liveTV:true},'Playlists'],
  [LiveTV,{liveTV:false},'Link a TV'],
  [SetupWizard,{modules,changed(){},done(){}},'Welcome to CINR'],
 ]){
  const html=renderToStaticMarkup(React.createElement(component,props));
  assert.ok(html.includes(text),`${component.name} is missing ${text}`);
  assert.ok(html.includes('<section'),component.name);
 }
});
