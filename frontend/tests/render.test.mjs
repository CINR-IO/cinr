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
 for(const [component,props,text] of [[Acquisition,{page:'Indexers'},'API endpoint'],[Acquisition,{page:'Downloads'},'Category'],[MigrationWizard,{},'Migration source'],[ManualImport,{},'Preview files'],[AutomaticSearch,{},'Enable automatic acquisition'],[Calendar,{},'Release calendar'],[MediaLibrary,{kind:'tv'},'Choose root']]){
  const html=renderToStaticMarkup(React.createElement(component,props));assert.ok(html.includes(text),`${component.name} is missing ${text}`);assert.ok(html.includes('<section'));
 }
});
