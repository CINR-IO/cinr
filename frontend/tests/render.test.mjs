import {test,after} from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {createServer} from 'vite';
const vite=await createServer({server:{middlewareMode:true},appType:'custom',optimizeDeps:{noDiscovery:true,entries:[]}});
after(()=>vite.close());
test('configuration, catalogue and migration screens render accessible controls',async()=>{
 const {Acquisition,AutomaticSearch}=await vite.ssrLoadModule('/src/acquisition.tsx');
 const {MigrationWizard,ManualImport,Calendar}=await vite.ssrLoadModule('/src/catalogue.tsx');
 const {MediaLibrary}=await vite.ssrLoadModule('/src/media.tsx');
 const {Settings}=await vite.ssrLoadModule('/src/settings.tsx');
 const {Health}=await vite.ssrLoadModule('/src/health.tsx');
 for(const [component,props,text] of [[Acquisition,{page:'Indexers'},'Add indexer'],[Acquisition,{page:'Downloads'},'Add client'],[MigrationWizard,{},'Migration source'],[ManualImport,{},'Preview files'],[AutomaticSearch,{},'Enable automatic acquisition'],[Calendar,{},'Release calendar'],[MediaLibrary,{kind:'tv'},'Add series'],[Settings,{modules:[{id:'series',name:'Series',mode:'builtin',modes:['off','builtin']}],changed(){}},'Turn parts of CINR on or off'],[Health,{},'Scan library']]){
  const html=renderToStaticMarkup(React.createElement(component,props));assert.ok(html.includes(text),`${component.name} is missing ${text}`);assert.ok(html.includes('<section'));
 }
});
