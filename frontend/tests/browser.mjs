import {chromium} from 'playwright';
import assert from 'node:assert/strict';
import {execFileSync} from 'node:child_process';
import {mkdir} from 'node:fs/promises';
const docker=(...args)=>execFileSync('docker',args,{encoding:'utf8'}).trim();
// CI runs the built image. CINR_URL points the test at a server that is already running instead.
const running=process.env.CINR_URL;
const base=running||'http://127.0.0.1:18080';
let browser;
try{
 if(!running)docker('run','-d','--name','cinr-browser','-p','127.0.0.1:18080:8080','cinr:test');
 for(let i=0;i<30;i++){try{if((await fetch(base+'/healthz')).ok)break}catch{};await new Promise(r=>setTimeout(r,1000))}
 browser=await chromium.launch({headless:true,args:['--no-sandbox'],executablePath:process.env.CHROMIUM_PATH||undefined});
 const page=await browser.newPage({viewport:{width:1440,height:1000}});const errors=[];page.on('pageerror',e=>errors.push(e.message));
 // With no CINR_PASSWORD the first visitor creates the account.
 await page.goto(base);await page.locator('input[name=password]').fill('browser-fixture-password');await page.locator('input[name=confirm]').fill('browser-fixture-password');await page.getByRole('button',{name:'Create account',exact:true}).click();
 const heading=name=>page.getByRole('heading',{name,exact:true,level:1}).waitFor();
 const go=name=>page.getByRole('navigation',{name:'Main'}).getByRole('link',{name,exact:true}).click();
 // A new install says what to do first.
 await page.getByText('Add your playlist').first().waitFor();await page.getByText('Link your TV').first().waitFor();
 await mkdir('browser-artifacts',{recursive:true});
 const fits=async name=>{await page.screenshot({path:`browser-artifacts/${name}.png`,fullPage:true});assert.ok(await page.evaluate(()=>document.documentElement.scrollWidth<=window.innerWidth+1),`horizontal overflow: ${name}`)};
 for(const width of [1440,1100,768,390]){
  await page.setViewportSize({width,height:900});
  for(const [link,title] of [['Home',null],['Playlists','Playlists'],['TVs','TVs'],['VPN','VPN'],['Settings','Settings']]){
   await go(link);if(title)await heading(title);await fits(`${link.toLowerCase()}-${width}`);
  }
 }
 // The address in a TV's QR code opens pairing with the code filled in.
 await page.goto(base+'/link?code=ABCD-EFGH');await page.getByRole('heading',{name:'Link a TV'}).waitFor();assert.equal(await page.getByLabel('Code on the TV').inputValue(),'ABCD-EFGH');await fits('link');
 await page.setViewportSize({width:1440,height:900});
 await page.getByRole('combobox',{name:'Appearance'}).selectOption('dark');assert.equal(await page.locator('html').getAttribute('data-theme'),'dark');
 assert.deepEqual(errors,[]);console.log('Browser first run, live TV pages, pairing link and responsive layouts passed');
} finally {if(browser)await browser.close();if(!running)try{docker('rm','-f','cinr-browser')}catch{}}
