// The built package opened from a file, as on the TV, with a pretend server and
// a pretend AVPlay. It checks the app's behaviour, not a real set's playback.
import {test, before, after} from 'node:test';
import assert from 'node:assert/strict';
import {mkdirSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {resolve} from 'node:path';
import {chromium} from 'playwright';

const server = 'http://cinr.test:18080';
const now = Math.floor(Date.now() / 1000);
let browser, page, requests = [], unpaired = false, polls = 0, watched = [];
const films = Array.from({length: 200}, (_, i) => ({id: 'm' + i, name: 'Film ' + i, category: i < 100 ? 'Drama' : 'Comedy', year: '2001', rating: '7.1'}));
const show = {id: 's1', name: 'The Harbour', category: 'Crime'};

const channel = (key, name, category, qualities, extra = {}) => ({
  key, name, category, favourite: false, number: Number(key), guide_id: 'g' + key,
  qualities: qualities.map(label => ({label, url: `${server}/s/${key}-${label}`})), ...extra,
});
const channels = [
  channel('1', 'Sky Sports Football', 'Sport', ['FHD', 'HD', 'SD'], {favourite: true}),
  channel('2', 'Broken Top Stream', 'Sport', ['BADFHD', 'HD']),
  channel('3', 'Nothing Works', 'News', ['BADHD', 'BADSD']),
  channel('4', 'News 24', 'News', ['HD']),
  channel('5', 'Hidden One', 'Adult', ['HD']),
  ...Array.from({length: 3000}, (_, i) => channel(String(100 + i), 'Channel ' + i, 'Everything else', ['HD'])),
];
const guide = Object.fromEntries(['1', '2', '4'].map(k => ['g' + k, [
  {start: now - 1800, stop: now + 1800, title: 'Match of the Day ' + k, description: 'Highlights from every game.'},
  {start: now + 1800, stop: now + 5400, title: 'The Late Show ' + k},
]]));

const reply = {
  '/healthz': () => 'ok',
  '/api/tv/pair/start': () => ({device_code: 'secret', user_code: 'BCDF-GHJK', verification_uri: server + '/link', verification_uri_complete: server + '/link?code=BCDF-GHJK', expires_in: 600, interval: 1}),
  '/api/tv/pair/token': () => (++polls < 2 ? [400, {error: 'authorization_pending'}] : {access_token: 'cinrtv_test'}),
  '/api/tv/config': () => ({account: 'admin', device: {id: 1, name: 'TV'}, playlists: [{id: 7, name: 'Home', channels: channels.length, has_guide: true, movies: 200, series: 1}]}),
  '/api/tv/playlists/7/channels': () => channels,
  '/api/tv/playlists/7/categories': () => [{name: 'Adult', hidden: true, channels: 1}],
  '/api/tv/playlists/7/guide': () => guide,
  '/api/tv/playlists/7/library': () => ({
    movies: {total: films.length, categories: [{name: 'Drama', count: 100}, {name: 'Comedy', count: 100}]},
    series: {total: 1, categories: [{name: 'Crime', count: 1}]},
  }),
  '/api/tv/playlists/7/watching': () => (watched.length ? watched : []),
  '/api/tv/playlists/7/movies': query => {
    const offset = Number(query.get('offset')), limit = Number(query.get('limit'));
    const found = films.filter(f => (!query.has('category') || f.category === query.get('category')) && f.name.toLowerCase().includes((query.get('q') || '').toLowerCase()));
    return {total: found.length, items: found.slice(offset, offset + limit)};
  },
  '/api/tv/playlists/7/movies/m0': () => ({...films[0], plot: 'A keeper finds a letter.', genre: 'Drama', duration: 5400, url: server + '/s/film-0'}),
  '/api/tv/playlists/7/series': () => ({total: 1, items: [show]}),
  '/api/tv/playlists/7/series/s1': () => ({...show, plot: 'Harbour police.', next: 'e2', episodes: [
    {id: 'e1', season: 1, number: 1, name: 'Arrival', duration: 1800, url: server + '/s/ep-1', watched: true},
    {id: 'e2', season: 1, number: 2, name: 'The Ferry', duration: 1800, url: server + '/s/ep-2', position: 600},
    {id: 'e3', season: 2, number: 1, name: 'Return', duration: 1800, url: server + '/s/ep-3'},
  ]}),
};
const sent = () => requests.filter(r => r.method === 'POST' && r.path === '/api/tv/playlists/7/watching').map(r => JSON.parse(r.body));

before(async () => {
  mkdirSync('test/artifacts', {recursive: true});
  browser = await chromium.launch({executablePath: process.env.CHROMIUM_PATH || undefined});
  page = await browser.newPage({viewport: {width: 1920, height: 1080}});
  page.on('pageerror', error => { throw error; });
  await page.addInitScript(() => {
    window.opened = [];
    let url, listener;
    window.player = {position: 0, paused: false, seeks: []};
    window.webapis = {avplay: {
      open(u) { url = u; window.opened.push(u.split('/s/')[1]); window.player.position = 0; window.player.paused = false; },
      setListener(l) { listener = l; window.drop = () => listener.onerror('CONNECTION'); window.complete = () => listener.onstreamcompleted(); },
      setDisplayRect() {},
      prepareAsync(ok, fail) { setTimeout(() => (url.includes('BAD') ? fail('PLAYER_ERROR') : ok()), 20); },
      play() { window.player.paused = false; }, stop() {}, close() {},
      pause() { window.player.paused = true; },
      seekTo(ms) { window.player.position = ms; window.player.seeks.push(ms / 1000); },
      getCurrentTime() { return window.player.position; },
      getDuration() { return url.includes('film') ? 5400000 : 1800000; },
    }};
  });
  await page.route(server + '/**', route => {
    const request = route.request(), {pathname: path, searchParams} = new URL(request.url());
    const headers = {'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*'};
    if (request.method() === 'OPTIONS') return route.fulfill({status: 204, headers});
    requests.push({path, query: searchParams.toString(), method: request.method(), body: request.postData(), auth: request.headers().authorization});
    if (unpaired && path.startsWith('/api/tv/') && !path.startsWith('/api/tv/pair')) return route.fulfill({status: 401, headers, body: 'Pair this TV again'});
    let body = reply[path] ? reply[path](searchParams) : {};
    let status = 200;
    if (Array.isArray(body) && typeof body[0] === 'number') [status, body] = body;
    route.fulfill({status, headers, body: typeof body === 'string' ? body : JSON.stringify(body)});
  });
  await page.goto(pathToFileURL(resolve('dist/index.html')).href);
});
after(() => browser?.close());

const press = async (...keys) => { for (const key of keys) await page.keyboard.press(key); };
const text = selector => page.locator(selector).first().textContent();
const opened = () => page.evaluate(() => window.opened.splice(0));
// The pretend player has no picture, so pictures of the app get a black one.
const shot = name => page.screenshot({path: `test/artifacts/${name}.png`, style: '#av{display:none!important}html,body{background:#000!important}'});

test('connects, pairs and shows channels', async () => {
  await page.locator('.address').fill('cinr.test:18080');
  await press('Enter');
  await page.getByText('BCDF-GHJK').waitFor();
  await page.locator('.qr svg').waitFor();
  await shot('1-pair');
  await page.locator('.channel').first().waitFor({timeout: 10000});
  await page.locator('.details .now h3').waitFor();
  assert.ok((await page.locator('.channel').count()) <= 8, 'only the rows on screen are built');
  assert.deepEqual(await page.locator('.group span').allTextContents().then(g => g.slice(0, 5)), ['Favourites', 'All channels', 'Sport', 'News', 'Everything else']);
  assert.equal(await text('.details .now h3'), 'Match of the Day 1');
  assert.equal(requests.find(r => r.path === '/api/tv/config').auth, 'Bearer cinrtv_test');
  await shot('2-channels');
});

test('plays the best version and can be left', async () => {
  await press('Enter');
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['1-FHD']);
  await shot('3-playing');
  // A picture that had been steady and drops reconnects to the same version.
  await page.evaluate(() => { const real = Date.now; Date.now = () => real() + 60000; window.drop(); Date.now = real; });
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['1-FHD']);
  await press('Escape'); // hides the bar
  await page.locator('.overlay').waitFor({state: 'hidden'});
  await press('Escape'); // back to the list
  await page.locator('.channel').first().waitFor();
  assert.equal(await page.locator('.player').count(), 0);
});

test('falls back when a version fails or stalls', async () => {
  await press('ArrowDown', 'Enter');
  await page.getByText('BADFHD is not working').waitFor();
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['2-BADFHD', '2-HD']);
  await press('ArrowDown'); // next channel: every version fails
  await page.getByText('not playing right now').waitFor();
  assert.deepEqual(await opened(), ['3-BADHD', '3-BADSD']);
  await shot('4-not-playing');
  await press('ArrowDown');
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['4-HD']);
  await press('Escape', 'Escape');
  await page.locator('.channel').first().waitFor();
});

test('holding OK changes a favourite', async () => {
  await page.keyboard.down('Enter');
  await page.waitForTimeout(800);
  await page.keyboard.up('Enter');
  await page.waitForFunction(() => document.querySelector('.channel.on strong').textContent.startsWith('★'));
  const sent = requests.filter(r => r.method === 'POST' && r.path === '/api/tv/playlists/7/channels/4');
  assert.deepEqual(sent.map(r => JSON.parse(r.body)), [{favourite: true}]);
});

const tab = async name => {
  // Back goes to the groups, then to the tabs.
  for (let i = 0; i < 4 && !(await page.locator('.tab.on').count()); i++) await press('Escape');
  const names = ['Live TV', 'Guide', 'Movies', 'Series'];
  const from = names.indexOf(await text('.tab.on')), to = names.indexOf(name);
  for (let i = 0; i < Math.abs(to - from); i++) await press(to > from ? 'ArrowRight' : 'ArrowLeft');
  await press('Enter');
};

test('the guide shows a grid and plays the chosen channel', async () => {
  await tab('Guide');
  await page.locator('.show.on').waitFor();
  assert.equal(await page.locator('.guide-row').count(), 7);
  // The group last looked at under Live TV.
  assert.equal(await text('.group-name'), 'All channels');
  assert.equal(await text('.guide-about h2'), 'Match of the Day 1');
  await press('ArrowRight');
  assert.equal(await text('.guide-about h2'), 'The Late Show 1');
  await press('ArrowLeft');
  assert.equal(await text('.guide-about h2'), 'Match of the Day 1');
  await shot('5-guide');
  await opened();
  await press('Enter');
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['1-FHD']);
  await page.waitForTimeout(100);
  assert.equal(await page.locator('.player').count(), 1, 'the OK that opened it does nothing else');
  await press('Escape', 'Escape');
  await page.locator('.show.on').waitFor();
});

test('films are paged, searched and played with skipping and resume', async () => {
  await tab('Movies');
  await page.locator('.card .name').first().waitFor();
  assert.equal(await page.locator('.card').count(), 12, 'only the posters on screen are built');
  const tops = await page.locator('.card').evaluateAll(cards => cards.map(c => c.offsetTop));
  assert.equal(new Set(tops).size, 2, 'six across, two down');
  assert.equal(await text('.card.on .name'), 'Film 0');
  await shot('6-movies');
  // Far enough down, the next page is asked for.
  for (let i = 0; i < 10; i++) await press('ArrowDown');
  await page.locator('.card .name', {hasText: /^Film 60$/}).waitFor();
  assert.ok(requests.some(r => r.query.includes('offset=60')));
  // Back to the categories: search is the first of them.
  await press('Escape', 'ArrowUp', 'Enter');
  await page.locator('.search').fill('film 19');
  await press('Enter');
  await page.waitForFunction(() => document.querySelector('.card.on .name')?.textContent === 'Film 19');
  assert.equal(await page.locator('.card').count(), 11);
  await press('Escape', 'ArrowDown', 'ArrowDown');
  await page.waitForFunction(() => document.querySelector('.card .name')?.textContent === 'Film 0');
  await press('ArrowRight', 'Enter');
  await page.getByText('A keeper finds a letter.').waitFor();
  assert.equal(await text('.detail .button.on'), 'Play');
  await shot('7-film');
  await opened();
  await press('Enter');
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['film-0']);
  // Presses in a row make one skip.
  await press('ArrowRight', 'ArrowRight', 'ArrowRight');
  await page.waitForFunction(() => window.player.seeks.length);
  assert.deepEqual(await page.evaluate(() => window.player.seeks.splice(0)), [30]);
  await press('Enter');
  assert.equal(await page.evaluate(() => window.player.paused), true);
  await page.getByText('0:30 / 1:30:00   Paused').waitFor();
  await shot('8-paused');
  await press('Enter');
  assert.equal(await page.evaluate(() => window.player.paused), false);
  await press('Escape', 'Escape');
  await page.getByText('A keeper finds a letter.').waitFor();
  assert.deepEqual(sent().pop(), {kind: 'movie', item: 'm0', episode: '', position: 30, duration: 5400});
  await press('Escape');
});

test('a series carries on where it was and moves to the next episode', async () => {
  await tab('Series');
  await page.locator('.card .name').first().waitFor();
  await press('Enter');
  await page.getByText('Harbour police.').waitFor();
  assert.deepEqual(await page.locator('.seasons .button').allTextContents(), ['Season 1', 'Season 2']);
  assert.equal(await text('.episode.on strong'), 'The Ferry');
  await shot('9-series');
  await opened();
  await press('Enter');
  await page.locator('.spinner').waitFor({state: 'hidden'});
  assert.deepEqual(await opened(), ['ep-2']);
  assert.deepEqual(await page.evaluate(() => window.player.seeks.splice(0)), [600]);
  requests = [];
  await page.evaluate(() => window.complete());
  await page.waitForFunction(() => window.opened.includes('ep-3'));
  assert.deepEqual(sent(), [{kind: 'series', item: 's1', episode: 'e2', position: 1800, duration: 1800}]);
  await press('Escape', 'Escape');
  await page.getByText('Harbour police.').waitFor();
  await press('Escape');
  await tab('Live TV');
  await page.locator('.channel').first().waitFor();
});

test('a TV the server has removed asks to pair again', async () => {
  unpaired = true;
  polls = -1000;
  await press('ArrowLeft');
  // Settings is the last group.
  for (let i = 0; i < 10; i++) await press('PageDown');
  await press('Enter');
  await page.getByText('Reload channels').click();
  await press('Enter');
  await page.getByText('BCDF-GHJK').waitFor();
});
