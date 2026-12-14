import {test,after} from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {createServer} from 'vite';
const vite=await createServer({server:{middlewareMode:true},appType:'custom',optimizeDeps:{noDiscovery:true,entries:[]}});
after(()=>vite.close());
test('every screen renders its controls before any data arrives',async()=>{
 const load=path=>vite.ssrLoadModule(path);
 const {Home}=await load('/src/home.tsx');
 const {Playlists}=await load('/src/playlists.tsx');
 const {TVs}=await load('/src/tvs.tsx');
 const {VPN}=await load('/src/vpn.tsx');
 const {Settings}=await load('/src/settings.tsx');
 for(const [component,props,text] of [
  [Home,{admin:true},'Loading'],
  [Playlists,{admin:true},'Playlists'],
  [TVs,{},'Link a TV'],
  [VPN,{},'VPN'],
  [Settings,{},'Who can sign in'],
 ]){
  const html=renderToStaticMarkup(React.createElement(component,props));
  assert.ok(html.includes(text),`${component.name} is missing ${text}`);
  assert.ok(html.includes('<section'),component.name);
 }
});
