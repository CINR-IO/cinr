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
let browser, page, requests = [], unpaired = false, polls = 0;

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
  '/api/tv/config': () => ({account: 'admin', device: {id: 1, name: 'TV'}, playlists: [{id: 7, name: 'Home', channels: channels.length, has_guide: true}]}),
  '/api/tv/playlists/7/channels': () => channels,
  '/api/tv/playlists/7/categories': () => [{name: 'Adult', hidden: true, channels: 1}],
  '/api/tv/playlists/7/guide': () => guide,
};

before(async () => {
  mkdirSync('test/artifacts', {recursive: true});
  browser = await chromium.launch({executablePath: process.env.CHROMIUM_PATH || undefined});
  page = await browser.newPage({viewport: {width: 1920, height: 1080}});
  page.on('pageerror', error => { throw error; });
  await page.addInitScript(() => {
    window.opened = [];
    let url, listener;
    window.webapis = {avplay: {
      open(u) { url = u; window.opened.push(u.split('/s/')[1]); },
      setListener(l) { listener = l; window.drop = () => listener.onerror('CONNECTION'); },
      setDisplayRect() {},
      prepareAsync(ok, fail) { setTimeout(() => (url.includes('BAD') ? fail('PLAYER_ERROR') : ok()), 20); },
      play() {}, stop() {}, close() {},
    }};
  });
  await page.route(server + '/**', route => {
    const request = route.request(), path = new URL(request.url()).pathname;
    const headers = {'Access-Control-Allow-Origin': '*', 'Access-Control-Allow-Headers': '*', 'Access-Control-Allow-Methods': '*'};
    if (request.method() === 'OPTIONS') return route.fulfill({status: 204, headers});
    requests.push({path, method: request.method(), body: request.postData(), auth: request.headers().authorization});
    if (unpaired && path.startsWith('/api/tv/') && !path.startsWith('/api/tv/pair')) return route.fulfill({status: 401, headers, body: 'Pair this TV again'});
    let body = reply[path] ? reply[path]() : {};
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

test('a TV the server has removed asks to pair again', async () => {
  unpaired = true;
  polls = -1000;
  await press('ArrowLeft');
  // Settings is the last group.
  for (let i = 0; i < 10; i++) await press('PageDown');
  await press('Enter');
  await page.getByText('Reload channels').click();
  await press('ArrowUp', 'ArrowUp', 'Enter');
  await page.getByText('BCDF-GHJK').waitFor();
});
