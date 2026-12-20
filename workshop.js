'use strict';
// Valve KeyValues stores 64-bit IDs as strings. Never convert item IDs to JS numbers.
const Workshop = (()=>{
 const digits=s=>typeof s==='string'&&/^[1-9]\d{0,19}$/.test(s);
 function keyValues(source){
  if(source.length>16*1024*1024)throw Error('Слишком большой файл Steam.');
  const iter=source.matchAll(/"(?:[^"\\]|\\.)*"|[{}]|\/\/[^\n]*/g);
  function block(depth){
   if(depth>32)throw Error('Ошибка структуры файла Steam.');
   const obj=Object.create(null);let key=null;
   for(const [t] of iter){
    if(t.startsWith('//'))continue;
    if(t==='}'&&key===null&&depth)return obj;
    if(t==='{'&&key!==null){obj[key]=block(depth+1);key=null;continue}
    if(t[0]!=='"')throw Error('Не удалось прочитать структуру Steam.');
    const val=t.slice(1,-1).replace(/\\(["\\])/g,'$1');
    if(key===null)key=val.toLowerCase();else{obj[key]=val;key=null}
   }
   if(depth||key!==null)throw Error('Файл Steam обрывается. Дождись конца загрузки.');
   return obj;
  }
  return block(0);
 }
 function parse(source,filename){
  const root=keyValues(source).appworkshop;
  const app=filename.match(/^appworkshop_(\d+)\.acf$/i)?.[1];
  if(!root||!digits(app)||(root.appid&&root.appid!==app))throw Error('Нужен appworkshop_<номер>.acf из steamapps/workshop.');
  // WorkshopItemDetails alone can refer to stale or uninstalled subscriptions.
  const entries=root.workshopitemsinstalled;
  if(!entries||typeof entries!=='object')return [];
  return Object.entries(entries).filter(([id,o])=>digits(id)&&typeof o==='object').map(([id,o])=>({
   id,app,title:String(o.title||root.workshopitemdetails?.[id]?.title||'').slice(0,200),bytes:Number(o.size)||0
  }));
 }
 function url(id){return 'https://steamcommunity.com/sharedfiles/filedetails/?id='+id}
 function itemId(s){
  try{const u=new URL(s);if(/^(www\.)?steamcommunity\.com$/i.test(u.hostname)){
   const id=u.pathname.match(/^\/(?:sharedfiles|workshop)\/filedetails(?:\/(\d+))?\/?$/i);
   if(id){const value=id[1]||u.searchParams.get('id');if(digits(value))return value}
  }}catch{}return '';
 }
 function matchGame(games,app){
  return games.find(g=>g.steam===app)|| (app==='1281930'&&games.find(g=>g.steam==='105600'));
 }
 async function fileText(file,limit=1638400){
  if(file.size>limit)throw Error('Слишком большой файл метаданных.');
  return file.text();
 }
 async function sub(dir,name){
  try{return await dir.getDirectoryHandle(name)}catch(e){if(e.name!=='NotFoundError')throw e;return null}
 }
 async function read(dir,name){
  if(!dir)return '';
  try{return await fileText(await (await dir.getFileHandle(name)).getFile())}catch{return ''}
 }
 function titleOf(text){
  const m=text.match(/<name>\s*([^<>]{1,200})\s*<\/name>/i)||text.match(/^\s*name\s*=\s*(.+)$/im)||text.match(/"name"\s*:\s*"([^"]+)"/i);
  return m?m[1].trim().replaceAll('&amp;','&').slice(0,200):'';
 }
 async function title(dir){
  try{
   const a=await sub(dir,'About');
   let n=titleOf(await read(a,'About.xml'))||titleOf(await read(dir,'metadata.xml'))||titleOf(await read(dir,'mod.info'));
   if(n)return n;
   const mods=await sub(dir,'mods');
   if(mods){
    const labels=[];
    for await(const d of mods.values())if(d.kind==='directory'){
     n=titleOf(await read(d,'mod.info'))||titleOf(await read(await sub(d,'common'),'mod.info'));
     if(n)labels.push(n);if(labels.length===3)break;
    }
    return labels.join(' · ').slice(0,200);
   }
   return titleOf(await read(dir,'manifest.json'))||titleOf(await read(dir,'addon.json'));
  }catch{return ''}
 }
 function merge(rows){
  const seen=new Map();
  for(const row of rows){
   const key=row.app+'-'+row.id,old=seen.get(key);
   if(!old)seen.set(key,row);
   else{if(row.title)old.title=row.title;if(row.installed)old.installed=true;if(row.bytes)old.bytes=row.bytes}
  }
  return [...seen.values()];
 }
 async function files(files){
  const rows=[];
  for(const f of files)rows.push(...parse(await fileText(f,16*1024*1024),f.name));
  return merge(rows);
 }
 async function scan(dir,progress,signal){
  let apps=dir.name.toLowerCase()==='steamapps'?dir:await sub(dir,'steamapps');
  const ws=apps?await sub(apps,'workshop'):dir;
  if(!ws)throw Error('Здесь нет workshop. Выбери папку steamapps или workshop.');
  const content=ws.name.toLowerCase()==='content'?ws:await sub(ws,'content');
  const rows=[],warnings=[];
  for await(const f of ws.values()){
   signal.throwIfAborted();
   if(f.kind==='file'&&/^appworkshop_\d+\.acf$/i.test(f.name)){
    try{rows.push(...await files([await f.getFile()]))}catch{warnings.push(f.name)}
   }
  }
  let done=0;
  if(content)for await(const app of content.values()){
   if(app.kind!=='directory'||!digits(app.name))continue;
   for await(const item of app.values()){
    signal.throwIfAborted();
    if(item.kind!=='directory'||!digits(item.name))continue;
    rows.push({app:app.name,id:item.name,title:await title(item),installed:true});
    progress(++done);
   }
  }
  const combined=merge(rows);
  if(apps)for(const id of new Set(combined.map(r=>r.app))){
   const data=await read(apps,'appmanifest_'+id+'.acf');
   if(data)try{
    const label=keyValues(data).appstate?.name;
    if(typeof label==='string')for(const row of combined)if(row.app===id)row.gameName=label.slice(0,200);
   }catch{}
  }
  return {rows:combined,warnings};
 }
 return {parse,url,matchGame,itemId,scan,files,merge,titleOf,digits};
})();
