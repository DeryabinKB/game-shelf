// Run against the local desktop build with an empty test profile.
// Every OS interaction after the initial list request is simulated.
const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs');
(async()=>{
 const browser=await chromium.launch();
 try{
 const p=await browser.newPage({viewport:{width:1160,height:840}}),errors=[],requests=[];
 p.on('pageerror',e=>{errors.push(e.message);console.error(e.message)});
 p.setDefaultTimeout(5000);
 const listed=p.waitForResponse(r=>r.url().endsWith('/pc'));
 await p.goto('http://127.0.0.1:17834/');
 const res=await listed;
 assert.equal(res.status(),200);
 assert.ok((await res.json()).end);
 await p.waitForSelector('.cardOpen');
 const click=s=>p.locator(s).first().click();
 const state={};
 await p.route('**/pc',async route=>{
  const cmd=route.request().postDataJSON(),{id,op,index,url}=cmd;
  if(!['info','list'].includes(op))requests.push(cmd);
  const g=state[id]||={Files:[]};
  if(op==='bind')Object.assign(g,{Root:'C:\\Games\\Test',EXE:'bin\\game.exe'});
  if(op==='copy')Object.assign(g,{SSD:'D:\\FastSSD\\Test',OnSSD:true});
  if(op==='original'||op==='ssd')g.OnSSD=op==='ssd';
  if(op==='fetch')g.Files.push({URL:url,Path:'C:\\Private\\Mod.zip',Size:1024,Hash:'e'.repeat(64)});
  if(op==='update')g.Files[index].Size=1048576;
  if(op==='forget')g.Files.splice(index,1);
  if(op==='unbind')delete state[id];
  const body=[{step:'Проверяю',total:3,n:1},{end:true,state,message:'Готово'}].map(x=>JSON.stringify(x)+'\n').join('');
  await route.fulfill({contentType:'application/x-ndjson',body});
 });
 await p.fill('#q','римыч');
 await click('.cardOpen');
 const action=async(op,ask=false)=>{
  const n=requests.length;
  await click('#view [data-pc='+op+']');
  if(ask)await click('#ask [type=submit]');
  if(['copy','fetch','unpack','update'].includes(op)){
   await click('#pcStop:text("Закрыть")');
  }
  await p.waitForSelector('#pcTask',{state:'hidden'});
  assert.equal(requests.length,n+1);
  assert.equal(requests.at(-1).op,op);
 };
 await action('steam');assert.equal(requests.at(-1).steam,'294100');
 await action('bind');await action('copy');
 assert.ok((await p.textContent('.pcPanel')).includes('D:\\FastSSD\\Test\\bin\\game.exe'));
 await action('launch');await action('original');
 assert.ok((await p.textContent('.pcPanel')).includes('C:\\Games\\Test'));
 await action('ssd');await click('[data-part=downloads] summary');
 const src='https://example.com/private-file.zip';
 await p.fill('#pcSource',src);await action('fetch',true);assert.equal(requests.at(-1).url,src);
 await action('update');assert.equal(requests.at(-1).index,0);assert.ok((await p.textContent('.fileCard')).includes('1.0 МиБ'));
 if(process.env.SCREENSHOT)await p.screenshot({path:process.env.SCREENSHOT});
 await action('unpack');await action('folder');
 await click('#view [data-act=close]');await p.selectOption('#source','installed');
 assert.equal(await p.locator('.card').count(),1);
 await click('.playQuick');await p.waitForSelector('#pcTask',{state:'hidden'});
 assert.equal(requests.at(-1).op,'launch');
 await click('#openData');
 const [file]=await Promise.all([p.waitForEvent('download'),click('[data-act=backup]')]);
 const data=fs.readFileSync(await file.path(),'utf8');
 for(const s of ['FastSSD','game.exe','private-file.zip','Mod.zip'])assert.ok(!data.includes(s),s);
 await click('#editor [data-act=close]');await click('.cardOpen');await p.evaluate(()=>{document.querySelector('#view [data-part=downloads]').open=true});
 await action('forget',true);await action('unbind',true);
 await click('#view [data-act=close]');assert.equal(await p.locator('.card').count(),0);
 assert.deepEqual(errors,[]);
 console.log('PASS desktop API, simulated OS actions, game paths, updates, installed filter, backup privacy');
 }finally{await browser.close()}
})().catch(err=>{console.error(err);process.exit(1)});
