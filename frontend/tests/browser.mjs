import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {mkdir} from 'node:fs/promises';
const docker=(...args)=>execFileSync('docker',args,{encoding:'utf8'}).trim();
let browser;
try{
 docker('run','-d','--name','cinr-browser','-p','127.0.0.1:18080:8080','cinr:test');
 for(let i=0;i<30;i++){try{if((await fetch('http://127.0.0.1:18080/healthz')).ok)break}catch{};await new Promise(r=>setTimeout(r,1000))}
 browser=await chromium.launch({headless:true,args:['--no-sandbox']});
 const page=await browser.newPage({viewport:{width:1440,height:1000}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
 // With no CINR_PASSWORD the first visitor creates the account.
 await page.goto('http://127.0.0.1:18080');await page.locator('input[name=password]').fill('browser-fixture-password');await page.locator('input[name=confirm]').fill('browser-fixture-password');await page.getByRole('button',{name:'Create account',exact:true}).click();
 const next=name=>page.getByRole('button',{name,exact:true}).click();
 const heading=name=>page.getByRole('heading',{name,exact:true,level:1}).waitFor();
 // A new install opens on setup.
 await heading('Welcome to CINR');await next('Continue');
 await heading('Connect your apps');await page.getByText('qBittorrent',{exact:true}).waitFor();await next('Continue');
 await heading('Where is your media?');await next('Choose series folder');await next('Use this folder');await next('Choose films folder');await next('Use this folder');await next('Save and continue');
 await heading('Artwork and episode lists');await next('Continue');
 await heading('Downloading');await next('Continue');
 await heading('Quality');await next('Continue');
 await heading('Ready');await next('Go to home');
 const go=name=>page.getByRole('navigation',{name:'Main'}).getByRole('link',{name,exact:true}).click();
 await go('Series');await next('Quality profiles');await page.getByLabel('Name',{exact:true}).fill('Browser HD');await next('Save profile');await page.getByRole('status').filter({hasText:'Profile saved'}).waitFor();await next('Close');
 await go('Settings');await page.locator('summary',{hasText:'Indexers'}).click();await page.getByLabel('Name',{exact:true}).fill('Fixture indexer');await page.getByLabel('API address').fill('http://127.0.0.1:19999/api');await page.getByLabel('API key',{exact:true}).fill('fixture-key');await next('Save indexer');await page.getByRole('heading',{name:'Fixture indexer'}).waitFor();
 const show={id:1,kind:'tv',name:'Example Show',overview:'Fixture series',poster:'',year:'2025',monitored:true,missing:1,file_count:1,path:'/data',size:0};
 await page.route('**/api/media?kind=tv',r=>r.fulfill({json:[show]}));
 await page.route('**/api/media/1',r=>r.fulfill({json:{...show,profile_name:'Browser HD',files:[]}}));
 await page.route('**/api/media/1/episodes',r=>r.fulfill({json:[{season:1,number:1,name:'Pilot',monitored:true,missing:true,air_date:'2025-01-01',path:''}]}));
 await go('Series');await page.getByRole('heading',{name:'Example Show'}).click();await page.getByLabel('Monitor season',{exact:true}).waitFor();await page.getByRole('button',{name:'Search for S01E01'}).waitFor();
 await mkdir('browser-artifacts',{recursive:true});
 const fits=async name=>{await page.screenshot({path:`browser-artifacts/${name}.png`,fullPage:true});assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1),`horizontal overflow: ${name}`)};
 for(const width of [1440,1100,768,390]){await page.setViewportSize({width,height:900});await fits(`title-${width}`)}
 for(const [address,title] of [['#/wanted','Wanted'],['#/files','Files'],['#/downloads','Downloads'],['#/livetv','Live TV'],['#/settings','Settings'],['#/setup','Welcome to CINR']]){
  await page.goto('http://127.0.0.1:18080/'+address);await heading(title);await fits(title.replaceAll(' ','-').toLowerCase());
 }
 // The address in a TV's QR code opens pairing with the code filled in.
 await page.goto('http://127.0.0.1:18080/link?code=ABCD-EFGH');await page.getByRole('heading',{name:'Link a TV'}).waitFor();assert.equal(await page.getByLabel('Code on the TV').inputValue(),'ABCD-EFGH');await fits('link');
 await page.setViewportSize({width:1440,height:900});
 await page.getByRole('combobox',{name:'Appearance'}).selectOption('dark');assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
 assert.deepEqual(errors,[]);console.log('Browser setup, profile save, indexer configuration, episode controls, pairing link and responsive layouts passed');
} finally {if(browser)await browser.close();try{docker('rm','-f','cinr-browser')}catch{}}
