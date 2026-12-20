const {chromium}=require('playwright'),assert=require('node:assert/strict'),fs=require('node:fs');
const example='"AppWorkshop" { "appid" "294100" "WorkshopItemsInstalled" { "2009463077" { "manifest" "987" "size" "5234" } "98765432123456789" { "size" "123456" } } "WorkshopItemDetails" { "123" { "title" "deleted" } } }';
(async()=>{
 const b=await chromium.launch();
 const errors=[];
 try{
 const c=await b.newContext({viewport:{width:1180,height:840}}),p=await c.newPage();p.setDefaultTimeout(5000);
 p.on('pageerror',e=>{errors.push(e.message);console.error(e.message)});
 p.on('console',m=>{if(m.type()==='error')console.log(m.text().slice(0,125))});
 const url=process.argv[2]||'http://127.0.0.1:17818/';
 await p.goto(url,{timeout:25000});await p.waitForSelector('.card');
 const desktop=await p.evaluate(()=>document.documentElement.hasAttribute('data-desktop'));
 if(!desktop){
  assert.match(await p.getAttribute('#pcBadge a','href'),/^https:\/\/github\.com\/DeryabinKB\/game-shelf\/releases\/download\/.*\/GameShelf\.exe$/);
  assert.match(await p.locator('.playQuick').first().getAttribute('href'),/^steam:\/\/run\/\d+$/);
 }
 const click=s=>p.click(s),fill=(name,val)=>p.fill('#editor [name='+name+']',val),save=()=>click('#editor [type=submit]');
 const read=()=>p.evaluate(()=>JSON.parse(localStorage.getItem('game-shelf:data:v1')));
 const acf=async()=>{await click('#steamOpen');await p.setInputFiles('#acf',{name:'appworkshop_294100.acf',mimeType:'text/plain',buffer:Buffer.from(example)})};
 assert.equal(await p.locator('.card').count(),27);
 await click('#lists [data-id=all]');assert.equal(await p.locator('.card').count(),110);
 await click('#tabs [data-id=mods]');assert.equal(await p.locator('#content .mrow').count(),208);
 await click('#tabs [data-id=games]');await p.fill('#q','римыч');assert.equal(await p.locator('.card').count(),1);
 await click('.star');await p.reload();await click('#lists [data-id=fav]');assert.equal(await p.locator('.card').count(),1);
 console.log('PASS initial catalogue and persistence');
 await click('#newList');await fill('name','Кооператив');await save();await click('#editor .members label');await save();assert.equal(await p.locator('.card').count(),1);
 await click('#add');await fill('name','Новая игра');await fill('url','https://store.steampowered.com/app/123456789/');await fill('note','private note');await save();
 await click('#view [data-act=editGame]');await fill('name','Игра <test>');await save();await click('#view [data-act=addMod]');
 await fill('title','Тестовый мод');await fill('url','https://example.com/mod');await save();
 await click('#view .editMod');await p.selectOption('#editor [name=status]','Работает');await save();
 assert.equal((await read()).games[0].mods[0].status,'Работает');
 await click('#view [data-act=close]');
 await click('#share');
 const [share]=await Promise.all([p.waitForEvent('download'),save()]);
 const contents=fs.readFileSync(await share.path(),'utf8');
 assert.ok(contents.includes('Игра &lt;test&gt;')&&contents.includes('Тестовый мод')&&!contents.includes('private note'));
 await click('#openData');
 const [file]=await Promise.all([p.waitForEvent('download'),click('[data-act=backup]')]);const data=fs.readFileSync(await file.path());
 await click('#editor [data-act=close]');
 await click('.cardOpen');await click('#view [data-act=editGame]');await click('[data-act=deleteGame]');await click('#ask [type=submit]');
 assert.equal((await read()).games.length,110);
 await click('#openData');await p.setInputFiles('#restore',{name:'copy.json',mimeType:'application/json',buffer:data});await click('#ask [type=submit]');
 assert.equal((await read()).games.length,111);
 console.log('PASS list, CRUD, privacy of share, JSON roundtrip');
 await acf();await click('[data-act=applySteam]');
 assert.equal(await p.locator('#content .mrow').count(),2);assert.equal((await read()).games.find(g=>g.steam==='294100').mods.length,14);
 await acf();await p.waitForFunction(()=>document.querySelector('#preview').textContent.includes('Уже учтено — 2'));
 await click('#editor [data-act=close]');
 await p.evaluate(()=>{
  function folder(name,list){
   const item={kind:'directory',name,values:async function*(){yield* list}};
   item.getDirectoryHandle=item.getFileHandle=async key=>{const h=list.find(x=>x.name===key);if(!h)throw new DOMException('missing','NotFoundError');return h};
   return item;
  }
  function file(name,value){return {name,kind:'file',getFile:async()=>new File([value],name)}}
  const tree=folder('steamapps',[folder('workshop',[folder('content',[
   folder('294100',[folder('98765432123456789',[folder('About',[file('About.xml','<ModMetaData><name>Test RimWorld</name></ModMetaData>')])])]),
   folder('108600',[folder('401122333',[folder('mods',[folder('MyMod',[file('mod.info','name=Test Zomboid')])])])]),
   folder('1281930',[folder('5123454321',[])]),
   folder('999111',[folder('44445555',[])])])]),file('appmanifest_999111.acf','"AppState" { "name" "Unlisted" }')]);
  window.showDirectoryPicker=async()=>tree;
 });
 await click('#steamOpen');await click('[data-act=pickDir]');await click('[data-act=applySteam]');
 const games=(await read()).games;
 assert.ok(games.find(g=>g.steam==='294100').mods.some(m=>m.title==='Test RimWorld'));
 assert.ok(games.find(g=>g.steam==='108600').mods.some(m=>m.title==='Test Zomboid'));
 assert.ok(games.find(g=>g.steam==='105600').mods.some(m=>m.app==='1281930'));
 assert.equal(games.find(g=>g.steam==='999111').name,'Unlisted');
 console.log('PASS read-only folder scan, 64-bit ACF, no duplicates, tModLoader and unknown game');
 await p.reload();await p.setViewportSize({width:360,height:800});
 for(const t of ['games','mods','kit']){
  await click('#mobileTabs [data-id='+t+']');
  assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth),360);
 }
 await click('#menu');await click('#lists [data-id=all]');
 if(url.startsWith('http')&&!desktop){
  await p.waitForFunction(()=>!!navigator.serviceWorker.controller);
  await c.setOffline(true);await p.reload();await p.waitForSelector('.card');assert.ok(await read());
 }
 console.log('PASS mobile, restart and offline');
 assert.deepEqual(errors,[]);
 }finally{await b.close()}
})().catch(err=>{console.error(err);process.exit(1)});
