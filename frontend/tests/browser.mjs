import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {mkdir} from 'node:fs/promises';
const docker=(...args)=>execFileSync('docker',args,{encoding:'utf8'}).trim();
let browser;
try{
 docker('run','-d','--name','cinr-browser','-p','127.0.0.1:18080:8080','-e','CINR_PASSWORD=browser-fixture-password','cinr:test');
 for(let i=0;i<30;i++){try{if((await fetch('http://127.0.0.1:18080/healthz')).ok)break}catch{};await new Promise(r=>setTimeout(r,1000))}
 browser=await chromium.launch({headless:true,args:['--no-sandbox']});
 const page=await browser.newPage({viewport:{width:1440,height:1000}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
 await page.goto('http://127.0.0.1:18080');await page.getByLabel('Username').fill('admin');await page.getByLabel('Password').fill('browser-fixture-password');await page.getByRole('button',{name:'Sign in',exact:true}).click();
 await page.getByRole('heading',{name:'Welcome to CINR'}).waitFor();await page.getByRole('button',{name:'Continue',exact:true}).click();await page.getByLabel('Library name',{exact:true}).fill('Browser media');await page.getByRole('button',{name:'Continue',exact:true}).click();await page.getByRole('button',{name:'Finish setup',exact:true}).click();
 await page.getByRole('heading',{name:'Review and finish'}).waitFor({state:'hidden'});
 const go=name=>page.getByRole('navigation',{name:'Main'}).getByRole('link',{name,exact:true}).click();
 await go('Series');await page.getByRole('button',{name:'Quality profiles',exact:true}).click();await page.getByLabel('Name',{exact:true}).fill('Browser HD');await page.getByRole('button',{name:'Save profile',exact:true}).click();await page.getByRole('status').filter({hasText:'Profile saved'}).waitFor();await page.getByRole('button',{name:'Close',exact:true}).click();
 await go('Indexers');await page.getByLabel('Name',{exact:true}).fill('Fixture indexer');await page.getByLabel('API endpoint').fill('http://127.0.0.1:19999/api');await page.getByLabel('API key',{exact:true}).fill('fixture-key');await page.getByRole('button',{name:'Save indexer',exact:true}).click();await page.getByRole('heading',{name:'Fixture indexer'}).waitFor();
 await page.route('**/api/media?kind=tv',r=>r.fulfill({json:[{id:1,name:'Example Show',overview:'Fixture series',poster:'',year:'2025',monitored:true,missing:1,file_count:1}]}));
 await page.route('**/api/media/1/episodes',r=>r.fulfill({json:[{season:1,number:1,name:'Pilot',monitored:true,missing:true,air_date:'2025-01-01',path:''}]}));
 await go('Series');await page.getByRole('heading',{name:'Example Show'}).click();await page.getByRole('button',{name:'Seasons and episodes'}).click();await page.getByLabel('Monitor season 1',{exact:true}).waitFor();
 await mkdir('browser-artifacts',{recursive:true});await page.screenshot({path:'browser-artifacts/desktop.png',fullPage:true});
 for(const width of [390,768]){await page.setViewportSize({width,height:900});await page.screenshot({path:`browser-artifacts/viewport-${width}.png`,fullPage:true});assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1),`horizontal overflow at ${width}px`)}
 await page.getByRole('combobox',{name:'Appearance'}).selectOption('dark');assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
 assert.deepEqual(errors,[]);console.log('Browser setup, profile save, indexer configuration, episode controls and responsive layouts passed');
} finally {if(browser)await browser.close();try{docker('rm','-f','cinr-browser')}catch{}}
