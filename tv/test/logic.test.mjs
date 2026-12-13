import {test} from 'node:test';
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
import {buildSync} from 'esbuild';

const code = buildSync({entryPoints: ['src/logic.ts'], bundle: true, format: 'esm', write: false}).outputFiles[0].text;
const logic = await import('data:text/javascript,' + encodeURIComponent(code));

test('server addresses typed with a remote', () => {
  assert.equal(logic.serverAddress(' 192.168.1.10:18080/ '), 'http://192.168.1.10:18080');
  assert.equal(logic.serverAddress('HTTPS://cinr.example.com'), 'https://cinr.example.com');
  assert.equal(logic.serverAddress('nas.local:18080/cinr/'), 'http://nas.local:18080/cinr');
  for (const bad of ['', '   ', 'file://x', 'http://user:pw@host', 'http://host/?a=1']) assert.equal(logic.serverAddress(bad), '', bad);
});

test('versions are tried best first, lower before higher', () => {
  const q = ['FHD', 'HD', 'SD'].map(label => ({label, url: 'u' + label}));
  const order = preferred => logic.playOrder(q, preferred).map(x => x.label).join(' ');
  assert.equal(order(''), 'FHD HD SD');
  assert.equal(order('HD'), 'HD SD FHD');
  assert.equal(order('SD'), 'SD HD FHD');
  assert.equal(order('4K'), 'FHD HD SD');
  assert.equal(logic.playOrder([{label: 'HD', url: ''}], '').length, 0);
});

test('what is on now and next', () => {
  const list = [{start: 200, stop: 300, title: 'b'}, {start: 0, stop: 100, title: 'old'}, {start: 100, stop: 200, title: 'a'}];
  const s = logic.schedule(list, 150);
  assert.equal(s.now.title, 'a');
  assert.deepEqual(s.later.map(p => p.title), ['b']);
  assert.equal(logic.schedule(list, 400).now, undefined);
  assert.equal(logic.schedule(undefined, 0).later.length, 0);
});

test('the package avoids what Chromium 63 lacks', () => {
  const css = readFileSync('src/styles.css', 'utf8').replace(/\/\*[\s\S]*?\*\//g, '');
  for (const banned of [/(^|[;{\s])gap\s*:/, /(^|[;{\s])inset\s*:/, /aspect-ratio/, /[\s:(]min\(/, /[\s:(]max\(/, /clamp\(/, /:focus-visible/]) assert.doesNotMatch(css, banned);
  // Syntax is lowered by the build; these names would still be missing at run time.
  const js = readFileSync('dist/main.js', 'utf8');
  for (const banned of ['AbortController', 'globalThis', '.flatMap(', '.replaceChildren(', 'Object.fromEntries', 'ResizeObserver', 'queueMicrotask']) {
    assert.ok(!js.includes(banned), banned);
  }
});
