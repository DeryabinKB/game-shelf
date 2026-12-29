'use strict';
(()=>{
const $=id=>document.getElementById(id);
const esc=v=>String(v??'').replace(/[&<>"']/g,c=>({'&':'&amp;','<':'&lt;','>':'&gt;','"':'&quot;',"'":'&#39;'}[c]));
const uid=()=>crypto.randomUUID();
const normalize=s=>String(s).toLowerCase().replaceAll('ё','е').replace(/[^a-zа-я0-9]+/g,' ').trim();
const arr=x=>Array.isArray(x)?x:(()=>{throw Error('Неверная структура копии.')})();
const text=x=>typeof x==='string'?x:'';
const statuses=['','Работает','Частично','Не работает'];
const kinds=['Мод','Сборки','Карты','Скины','Библиотека','Загрузчик','DLC','Каталог','Справка'];
const paths={
 games:'M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z',
 mods:'M4 3h6a3 3 0 1 0 6 0h5v7a3 3 0 1 0 0 6v5H4v-5a3 3 0 1 0 0-6Z',
 kit:'M3 8h18v12H3z M8 8V4h8v4 M3 13h18 M12 12v3',
 star:'m12 2.7 2.9 6 6.7.95-4.8 4.7 1.1 6.6-5.9-3.1-5.9 3.1 1.1-6.6-4.8-4.7 6.7-.95z',
 folder:'M2 5h8l2 3h10v12H2z',
 disk:'M3 4h15l3 3v14H3z M7 4v6h9V4 M7 21v-7h10v7',
 download:'M4 15v5h16v-5 M12 3v12 M6 9l6 6 6-6',
 edit:'M3 21l5-1L21 7l-4-4L4 16z M14 6l4 4',
 more:'M5 11h1v1H5z M12 11h1v1h-1z M19 11h1v1h-1z',
 pc:'M3 4h18v12H3z M8 20h8 M12 16v4'
};
const svg=n=>'<svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="'+paths[n]+'"/></svg>';
const btn=(act,t,id='',cls='',tip='')=>'<button type="button" class="'+cls+'" data-act="'+act+'" data-id="'+esc(id)+'"'+(tip?' title="'+esc(tip)+'" aria-label="'+esc(tip)+'"':'')+'>'+t+'</button>';
const opt=(v,t,current)=>'<option value="'+esc(v)+'"'+(v===current?' selected':'')+'>'+esc(t)+'</option>';
function validLink(url){
 try{const parsed=new URL(url);return /^https?:$/.test(parsed.protocol)&&!parsed.password&&!parsed.username}catch{return false}
}
const link=(t,u,c='')=>'<a class="'+c+'" href="'+esc(u)+'" target="_blank" rel="noopener noreferrer">'+esc(t)+' <span aria-hidden="true">↗</span></a>';
const storeLink=l=>link(l.title,l.url,'shop '+(l.title==='GOG'?'gog':''));
const KEY='game-shelf:data:v1';
function clean(data){
 if(data?.version!==1||!Array.isArray(data.games)||!Array.isArray(data.lists))throw Error('Выбери JSON-копию «Игровой полки».');
 const ids=new Set(), steam=new Set();
 function id(k){
  if(typeof k!=='string'||!/^[-_A-Za-z0-9]{1,80}$/.test(k)||ids.has(k))throw Error('Повтор или ошибка ID.');
  ids.add(k);return k;
 }
 function required(v){if(!text(v).trim())throw Error('Не хватает названия.');return v.trim()}
 function checked(v){if(!validLink(v)||typeof v!=='string')throw Error('Нужна полная ссылка http или https.');return v.trim()}
 const lists=arr(data.lists).map(l=>({id:id(l.id),name:required(l.name)}));
 if(!lists.some(l=>l.id==='fav')||lists.some(l=>l.id==='all'))throw Error('Ошибка структуры списков.');
 const games=arr(data.games).map(g=>{
  if(g.steam&&(!Workshop.digits(g.steam)||steam.has(g.steam)))throw Error('Steam AppID некорректен или уже есть в каталоге.');
  if(g.steam)steam.add(g.steam);
  return {id:id(g.id),name:required(g.name),genre:text(g.genre),steam:text(g.steam),alias:text(g.alias),note:text(g.note),
   lists:[...new Set(arr(g.lists).filter(k=>lists.some(l=>l.id===k)))],
   links:arr(g.links).map(l=>({title:required(l.title),url:checked(l.url)})),
   mods:arr(g.mods).map(m=>({id:id(m.id),title:required(m.title),kind:text(m.kind)||'Мод',note:text(m.note),
    status:statuses.includes(m.status)?m.status:'',url:m.url?checked(m.url):'',
    workshop:Workshop.digits(m.workshop)?m.workshop:'',app:Workshop.digits(m.app)?m.app:'',bytes:Math.max(Number(m.bytes)||0,0)}))};
 });
 return {version:1,lists,games};
}
let raw=null,db=clean(SEED),disk=true,damaged=false,previous=null;
try{raw=localStorage.getItem(KEY)}catch{disk=false}
if(raw)try{db=clean(JSON.parse(raw))}catch{damaged=true}
let tab='games',list=db.lists.some(l=>l.id==='core')?'core':'all',active='',toastTimer;
const game=id=>db.games.find(g=>g.id===id);
const listName=()=>db.lists.find(l=>l.id===list)?.name||'Все игры';
const current=()=>db.games.filter(g=>list==='all'||g.lists.includes(list));
function toast(msg,undo=false){
 clearTimeout(toastTimer);
 const t=$('toast');t.hidden=false;t.innerHTML=esc(msg)+(undo?btn('undo','Отменить'):'');
 toastTimer=setTimeout(()=>{t.hidden=true},undo?8000:4500);
}
function warn(msg){
 const open=['ask','editor','view'].find(id=>$(id).open);
 if(!open){toast(msg);return}
 let p=$(open).querySelector('.error');
 if(!p){p=document.createElement('p');p.className='error';$(open).append(p)}
 p.textContent=msg;p.scrollIntoView({block:'nearest'});
}
function persist(next,msg,allowDamaged=false){
 try{
  if(damaged&&!allowDamaged)throw Error('Повреждённая копия защищена. Открой «Данные и копии».');
  const data=clean(next),saved=JSON.stringify(data);
  if(disk){
   if(localStorage.getItem(KEY)!==raw)throw Error('Другая вкладка изменила полку. Обнови страницу перед редактированием.');
   localStorage.setItem(KEY,saved);raw=saved;
  }
  previous=db;db=data;damaged=false;
  if(!db.lists.some(l=>l.id===list))list='all';
  redraw();
  if(msg)toast(msg,true);
  return true;
 }catch(e){warn(e.name==='QuotaExceededError'?'Место в браузере закончилось. Скачай резервную копию. Изменения не сохранены.':e.message);return false}
}
function change(fn,msg){
 const next=structuredClone(db);fn(next);return persist(next,msg);
}
const tabs=[['games','Игры'],['mods','Моды и DLC'],['kit','Для HDD'],['pc','Для ПК']];
const page=()=>tab==='kit'||tab==='pc';
function closeRail(){document.body.classList.remove('rail');$('shade').hidden=true}
function navigate(t,l=list){
 tab=t;list=l;closeRail();resetFilters();redraw();window.scrollTo(0,0);
}
function resetFilters(){for(const q of ['q','genre','source','order'])$(q).value=''}
function options(id,values,first){
 const el=$(id),v=el.value;
 el.innerHTML=opt('',first,v)+values.map(([k,t])=>opt(k,t,v)).join('');
}
function redraw(){
 $('manageList').hidden=list==='all';
 const games=current(),count=games.reduce((s,g)=>s+g.mods.length,0);
 const menu=tabs.map(([key,label])=>btn('tab',svg(key)+label,key,tab===key?'on':'')).join('');
 $('tabs').innerHTML=$('mobileTabs').innerHTML=menu;
 const lists=[{id:'all',name:'Все игры'},...db.lists];
 $('lists').innerHTML=lists.map(l=>btn('list',svg(l.id==='fav'?'star':'folder')+'<span>'+esc(l.name)+'</span><b>'+db.games.filter(g=>l.id==='all'||g.lists.includes(l.id)).length+'</b>',l.id,list===l.id&&!page()?'on':'')).join('');
 $('mobileList').innerHTML=lists.map(l=>opt(l.id,l.name,list)).join('');
 $('section').textContent=tab==='pc'?'БИБЛИОТЕКИ И ДИАГНОСТИКА':tab==='kit'?'ОФЛАЙН-АРХИВ':tab==='mods'?'МОДЫ И ДОПОЛНЕНИЯ':'БИБЛИОТЕКА';
 $('heading').textContent=tab==='pc'?'Для ПК':tab==='kit'?'Для HDD':listName();
 $('count').textContent=tab==='pc'?'':tab==='kit'?KIT.filter(k=>!PC_LINKS.includes(k[0])).length:tab==='mods'?count:games.length;
 $('storage').textContent=damaged?'Ошибка копии · восстанови данные':disk?'●  На этом устройстве':'Временный режим · делай копии';
 $('filters').hidden=$('add').hidden=$('listBar').hidden=page();
 $('count').hidden=tab==='pc';
 $('editList').hidden=['all','fav'].includes(list);
 $('share').disabled=!games.length;
 $('add').textContent=tab==='games'?'+ Игра':'+ Мод';
 const mod=tab==='mods';
 $('order').hidden=mod;
 const cats=mod?games.flatMap(g=>g.mods.map(m=>m.kind)):games.map(g=>g.genre);
 options('genre',[...new Set(cats.filter(Boolean))].sort().map(f=>[f,f]),mod?'Все типы':'Все жанры');
 options('source',mod?[['work','Мои из Steam'],['workshop','Workshop'],['nexus','Nexus Mods'],['ok','GOG · работает'],['fail','GOG · не работает'],['partial','GOG · частично'],['unknown','GOG · без проверки']]:[['gog','Есть на GOG'],['steam','Есть в Steam'],['mods','С дополнениями'],['work','Мои из Steam'],...(pc.native?[['installed','На этом ПК']]:[])],'Все источники');
 drawResults();
}
function cover(g){
 const src=COVERS[g.steam];
 return src?'<img loading="lazy" alt="" class="cover" width="184" height="69" src="'+src+'">':'<div class="cover alt c'+g.name.length%4+'">'+esc(({gmc:'MINECRAFT',gh3:'HEROES III',gosu:'osu!',gst:'ANOMALY'})[g.id]||g.name.split(' ').map(w=>w[0]).join('').slice(0,6).toUpperCase())+'</div>';
}
const modsOf=g=>g.mods.length?'Моды · '+g.mods.length:'+ Мод';
function card(g){
 const marked=g.lists.includes('fav');
 return '<article class="card">'+btn('view',cover(g)+'<strong>'+esc(g.name)+'</strong>',g.id,'cardOpen')+
 '<div class="meta"><span>'+esc(g.genre||'Без жанра')+'</span>'+btn('lists',svg('more'),g.id,'dots','Выбрать списки')+'</div>'+
 '<div class="cardFoot">'+g.links.slice(0,2).map(storeLink).join('')+btn(g.mods.length?'viewMods':'addMod',modsOf(g),g.id,'see')+'</div>'+
 pc.launch(g,true)+btn('fav',svg('star'),g.id,'star'+(marked?' marked':''),marked?'Убрать из избранного':'В избранное')+'</article>';
}
function modRow(g,m){
 const tag=m.status||'Не проверял';
 return '<div class="mrow" data-game="'+g.id+'"><div class="mtitle">'+(m.url?link(m.title,m.url):'<b>'+esc(m.title)+'</b>')+
 '<small>'+esc(m.kind)+(m.workshop?' · Из Steam #'+m.workshop:'')+(m.bytes?' · '+Math.max(.1,m.bytes/1048576).toFixed(1)+' МБ':'')+'</small>'+
 (m.note?'<p>'+esc(m.note)+'</p>':'')+(m.app&&m.workshop?'<code>workshop/content/'+m.app+'/'+m.workshop+'/</code>':'')+'</div>'+
 btn('editMod','GOG · '+esc(tag)+' '+svg('edit'),m.id,'editMod s'+statuses.indexOf(m.status),'Изменить мод и совместимость')+'</div>';
}
function drawResults(){
 if(tab==='kit')return drawKit();
 if(tab==='pc'){$('info').hidden=true;$('content').className='groups';return pc.drawKit()}
 const input=normalize($('q').value),tokens=input.split(' ').filter(Boolean);
 const f=$('genre').value,s=$('source').value,order=$('order').value;
 const matches=t=>tokens.every(w=>t.includes(w));
 const mod=tab==='mods',sections=[];
 let total=0;
 const root=current();
 if(!mod&&order==='az')root.sort((a,b)=>a.name.localeCompare(b.name,'ru'));
 if(!mod&&order==='mods')root.sort((a,b)=>b.mods.length-a.mods.length);
 if(!mod&&order==='recent')root.sort((a,b)=>pc.last(b.id)-pc.last(a.id));
 for(const g of root){
  const key=normalize([g.name,g.steam,g.genre,g.alias].join(' '));
  const matchMod=m=>!tokens.length||matches(key+' '+normalize([m.title,m.kind,m.workshop,m.url,m.note].join(' ')));
  if(!mod){
   if(s==='installed'&&!pc.installed(g.id)||f&&g.genre!==f||s==='gog'&&!g.links.some(l=>/^(www\.)?gog\.com$/.test(new URL(l.url).hostname))||s==='steam'&&!g.steam||s==='mods'&&!g.mods.length||s==='work'&&!g.mods.some(m=>m.workshop))continue;
   if(!matches(key)&&!g.mods.some(matchMod))continue;
   sections.push(card(g));total++;
  }else{
   const ms=g.mods.filter(m=>matchMod(m)&&(!f||m.kind===f)&&(!s||
    (s==='work'?!!m.workshop:s==='workshop'?!!Workshop.itemId(m.url):s==='nexus'?/nexusmods\.com\//.test(m.url):m.status===({ok:'Работает',fail:'Не работает',unknown:'',partial:'Частично'})[s])));
   if(!ms.length)continue;
   total+=ms.length;
   sections.push('<section class="group"><div class="spread">'+btn('view',esc(g.name),g.id,'gname')+btn('addMod','+ Мод',g.id,'see')+'</div>'+ms.map(m=>modRow(g,m)).join('')+'</section>');
  }
 }
 $('count').textContent=total;
 $('reset').hidden=!input&&!s&&!f&&!order;
 $('info').hidden=true;
 $('content').className=mod?'groups':'grid';
 $('content').innerHTML=sections.join('')||'<section class="empty"><h2>'+(input||s||f?'Совпадений нет':'Здесь пока пусто')+'</h2><p>'+(list!=='all'?'Поиск работает внутри этого списка. Выбери «Все игры» или добавь игру с полки.':'Добавь игру, импортируй моды или сбрось фильтры.')+'</p>'+
 (list!=='all'?btn('list','Все игры','all','btn')+btn('members','Выбрать игры',list,'btn hot'):'')+'</section>';
 if((input||s||f)&&list!=='all'){
  $('info').hidden=false;$('info').innerHTML='В списке «'+esc(listName())+'» · '+btn('everywhere','Искать по всей полке');
 }
}
function drawKit(){
 $('info').hidden=true;$('content').className='groups';
 $('content').innerHTML='<section class="group help"><h2>Проверка без сети</h2><ol><li>Сохрани все части установщика GOG, DLC, загрузчики и нужные библиотеки. В Steam заранее запусти игру онлайн.</li><li>Скопируй архивы модов, профиль, порядок загрузки и сохранения. Храни ещё одну копию на другом носителе.</li><li>Перезапусти клиент в автономном режиме и отключи сеть. Загрузи игру с модами, сохранись, закрой её и открой сохранение ещё раз.</li></ol><p>Путь к модам Steam обычно начинается с <code>steamapps/workshop/content/</code>. Перенос в GOG зависит от игры. Отметки в карточках ставишь ты после проверки.</p></section>'+
 [...new Set(KIT.map(k=>k[0]))].filter(k=>!PC_LINKS.includes(k)).map(k=>'<section class="group"><h2>'+esc(k)+'</h2>'+KIT.filter(x=>x[0]===k).map(([,n,u,t])=>'<p>'+link(n,u)+'<br>'+esc(t)+'</p>').join('')+'</section>').join('');
}
function modal(key,title,body,onSubmit){
 const d=$(key);
 d.innerHTML='<div class="dialogHead"><h2>'+esc(title)+'</h2>'+btn('close','×','','close','Закрыть')+'</div><form><div class="body">'+body+'</div><p class="error" role="alert"></p></form>';
 d.querySelector('form').onsubmit=e=>{e.preventDefault();if(onSubmit)onSubmit(new FormData(e.target))};
 if(!d.open)d.showModal();
 d.scrollTop=0;
}
const field=(name,label,value='',placeholder='',extra='')=>'<label class="field">'+esc(label)+'<input name="'+name+'" value="'+esc(value)+'" placeholder="'+esc(placeholder)+'" '+extra+'></label>';
const memo=(v,label='Заметки')=>'<label class="field">'+label+'<textarea name="note" rows="3" maxlength="20000">'+esc(v)+'</textarea></label>';
const finish=(title='Сохранить',remove='')=>'<div class="formFoot">'+(remove?btn(remove,'Удалить','','danger'):'')+btn('close','Отмена','','btn')+'<button class="btn hot" type="submit">'+title+'</button></div>';
function confirmIt(title,explain,yes,fn){
 modal('ask',title,'<p>'+esc(explain)+'</p>'+finish(yes),()=>{$('ask').close();fn()});
}
function listChecks(selected){
 return '<fieldset><legend>Списки</legend><div class="checks">'+db.lists.map(l=>'<label><input type="checkbox" name="lists" value="'+l.id+'" '+(selected.includes(l.id)?'checked':'')+'>'+esc(l.name)+'</label>').join('')+'</div></fieldset>';
}
function showGame(id,mods=false){
 const g=game(id);if(!g)return;
 active=id;
 const hint={
  '294100':'В RimWorld папку с About/About.xml можно установить в Mods игры. Сверь версию, DLC, библиотеки и порядок загрузки.',
  '108600':'В Project Zomboid найди внутри Workshop каталог mods. Его вложенные папки модов перенеси в Zomboid/mods своего профиля. Учитывай ветку B41 или B42.',
  '105600':'Для Terraria используй tModLoader своей версии. Каталоги и миры обычной Terraria и tModLoader различаются.',
  '489830':'Для SKSE выбери сборку именно для GOG и своей версии Skyrim.',
  '427520':'Для Factorio загружай ZIP с портала модов. Проверь версии зависимостей.',
  '413150':'Для Stardew Valley поставь SMAPI и проверь зависимости модов на странице автора.'
 }[g.steam]||'Поддержка GOG зависит от мода. Ищи у автора установку без Steam, сверь версии и проверь на копии сохранения.';
 const scroll=$('view').open?$('view').scrollTop:0;
 modal('view',g.name,'<div class="spread wrap">'+btn('editGame','Изменить игру',id,'btn')+btn('lists','Списки',id,'btn')+btn('fav',g.lists.includes('fav')?'★ В избранном':'☆ В избранное',id,'btn')+'</div>'+
 '<p class="muted">'+esc([g.genre,g.steam?'Steam AppID '+g.steam:'',...db.lists.filter(l=>g.lists.includes(l.id)).map(l=>l.name)].filter(Boolean).join(' · '))+'</p>'+
 pc.panel(g)+'<div class="buttons">'+g.links.map(storeLink).join('')+'</div>'+(g.note?'<p class="note">'+esc(g.note)+'</p>':'')+
 '<details class="help"><summary>Перенос модов в GOG</summary><p>'+esc(hint)+'</p></details>'+
 '<div class="spread" id="modHeading"><h3>Моды и DLC · '+g.mods.length+'</h3>'+btn('addMod','+ Мод',id,'btn hot')+'</div>'+
 (g.mods.map(m=>modRow(g,m)).join('')||'<p class="muted">Добавь свою ссылку или импортируй моды из Steam.</p>'));
 if(mods)$('modHeading').scrollIntoView({block:'start'});else $('view').scrollTop=scroll;
 pc.loaded(g);
}
function afterEdit(id){
 $('editor').close();
 if($('view').open){
  if(game(active))showGame(active);else $('view').close();
 }
}
function editList(id){
 const old=db.lists.find(l=>l.id===id);
 if(id==='fav')return;
 modal('editor',old?'Изменить список':'Новый список',field('name','Название',old?.name,'Например, на второй диск','required maxlength="90" autofocus')+finish(old?'Сохранить':'Создать',old?'deleteList':''),form=>{
  const name=form.get('name').trim();
  if(!name||db.lists.some(l=>l.id!==id&&normalize(l.name)===normalize(name)&&normalize(name)))return warn('Выбери другое название.');
  const key=id||uid();
  if(change(d=>{if(old)d.lists.find(l=>l.id===key).name=name;else d.lists.push({id:key,name})},'Список сохранён')){
   $('editor').close();navigate('games',key);if(!old)members(key);
  }
 });
}
function members(id){
 const l=db.lists.find(l=>l.id===id);if(!l)return;
 const items=db.games.map(g=>'<label><input type="checkbox" name="games" value="'+g.id+'" '+(g.lists.includes(id)?'checked':'')+'>'+esc(g.name)+'</label>').join('');
 modal('editor',l.name,'<label class="field">Выбери игры<input type="search" id="findGame" placeholder="Поиск"></label><div class="checks members">'+items+'</div>'+finish(),form=>{
  const set=new Set(form.getAll('games'));
  if(change(d=>{for(const g of d.games){g.lists=g.lists.filter(k=>k!==id);if(set.has(g.id))g.lists.push(id)}},'Состав списка изменён'))$('editor').close();
 });
 $('findGame').oninput=e=>{for(const l of document.querySelectorAll('.members label'))l.hidden=!normalize(l.textContent).includes(normalize(e.target.value))};
}
function gameLists(id){
 const g=game(id);
 modal('editor',g.name,listChecks(g.lists)+finish(),form=>{
  if(change(d=>d.games.find(g=>g.id===id).lists=form.getAll('lists'),'Списки обновлены'))afterEdit(id);
 });
}
function linkLine(l={}){
 return '<div class="linkLine"><input name="label" aria-label="Подпись ссылки" placeholder="Steam, GOG…" value="'+esc(l.title)+'" maxlength="80"><input type="url" name="url" aria-label="Адрес ссылки" placeholder="https://…" value="'+esc(l.url)+'">'+btn('removeLink','×','','close','Убрать ссылку')+'</div>';
}
let editing='',parent='';
function editGame(id=''){
 editing=id;const g=game(id);
 modal('editor',g?'Изменить игру':'Добавить игру',
  field('name','Название',g?.name,'','required maxlength="200" autofocus')+
  '<div class="two">'+field('genre','Жанр',g?.genre,'Например, RPG','maxlength="100" list="genres"')+field('steam','Steam AppID',g?.steam,'Можно пропустить','inputmode="numeric" pattern="[1-9][0-9]{0,11}"')+'</div>'+
  '<datalist id="genres">'+[...new Set(db.games.map(g=>g.genre))].map(x=>opt(x,x)).join('')+'</datalist>'+
  '<div class="spread"><b>Ссылки на игру</b>'+btn('addLink','+ Ссылка','','see')+'</div><div id="gameLinks">'+(g?.links.length?g.links.map(linkLine).join(''):linkLine())+'</div>'+
  field('alias','Ещё названия для поиска',g?.alias,'Например, римыч','maxlength="500"')+memo(g?.note)+listChecks(g?.lists||(list!=='all'?[list]:[]))+finish(g?'Сохранить':'Добавить',g?'deleteGame':''),form=>{
   const name=form.get('name').trim(),urls=form.getAll('url'),labels=form.getAll('label'),links=[];
   if(!name)return warn('Укажи название.');
   let steam=form.get('steam').trim();
   for(const [i,value] of urls.entries()){
    const url=value.trim();if(!url)continue;
    if(!validLink(url))return warn('Укажи ссылку с http или https.');
    const u=new URL(url),host=u.hostname.replace(/^www\./,'');
    const app=host==='store.steampowered.com'&&u.pathname.match(/^\/app\/(\d+)/)?.[1];
    if(app&&!steam)steam=app;
    links.push({title:labels[i].trim()||(app?'Steam':host==='gog.com'?'GOG':host),url});
   }
   if(steam){
    if(!links.some(l=>new URL(l.url).hostname==='store.steampowered.com'&&new URL(l.url).pathname.split('/')[2]===steam))links.push({title:'Steam',url:'https://store.steampowered.com/app/'+steam+'/'});
   }
   const key=id||uid(),item={id:key,name,genre:form.get('genre').trim(),alias:form.get('alias').trim(),steam,note:form.get('note').trim(),lists:form.getAll('lists'),links,mods:g?.mods||[]};
   if(change(d=>{if(g)d.games[d.games.findIndex(x=>x.id===id)]=item;else d.games.unshift(item)},g?'Игра изменена':'Игра добавлена')){
    afterEdit(key);if(!g){navigate('games',item.lists.includes(list)?list:'all');showGame(key)}
   }
 });
}
function editMod(gid='',mid=''){
 if(!db.games.length){toast('Сначала добавь игру.');return}
 parent=gid;editing=mid;
 const m=game(gid)?.mods.find(x=>x.id===mid);
 const g=game(gid)||current()[0]||db.games[0];
 modal('editor',m?'Изменить дополнение':'Добавить мод или DLC',
  '<label class="field">Игра<select name="game">'+[...db.games].sort((a,b)=>a.name.localeCompare(b.name)).map(x=>opt(x.id,x.name,g.id)).join('')+'</select></label>'+
  field('title','Название',m?.title,'','required maxlength="300" autofocus')+field('url','Ссылка на страницу или скачивание',m?.url,'https://…','type="url"')+
  '<div class="two"><label class="field">Тип<select name="kind">'+kinds.map(t=>opt(t,t,m?.kind)).join('')+'</select></label>'+
  '<label class="field">Проверка с GOG<select name="status">'+statuses.map(t=>opt(t,t||'Не проверял',m?.status)).join('')+'</select></label></div>'+
  memo(m?.note,'Версия, зависимости, заметки')+finish(m?'Сохранить':'Добавить',m?'deleteMod':''),form=>{
   const to=form.get('game'),url=form.get('url').trim(),wid=Workshop.itemId(url);
   if(url&&!validLink(url))return warn('Некорректная ссылка.');
   if(url&&game(to).mods.some(x=>x.id!==mid&&(x.url===url||wid&&Workshop.itemId(x.url)===wid)))return warn('Такая ссылка у игры уже есть.');
   const next={...(m||{}),id:mid||uid(),title:form.get('title').trim(),url,kind:form.get('kind'),note:form.get('note').trim(),status:form.get('status')};
   if(m?.workshop&&m.workshop!==wid){next.workshop=next.app='';next.bytes=0}
   if(change(d=>{
    const dst=d.games.find(g=>g.id===to);
    if(m&&gid===to)dst.mods[dst.mods.findIndex(x=>x.id===mid)]=next;
    else{if(m){const src=d.games.find(g=>g.id===gid);src.mods=src.mods.filter(x=>x.id!==mid)}dst.mods.unshift(next)}
   },m?'Дополнение сохранено':'Дополнение добавлено')){
    afterEdit(to);
    if(!m&&$('view').open)$('modHeading').scrollIntoView({block:'start'});
    if(!$('view').open&&tab==='mods')navigate('mods',game(to).lists.includes(list)?list:'all');
   }
 });
}
function remove(what){
 const desc={deleteList:'Удалить только список? Игры и моды останутся на полке.',deleteMod:'Убрать дополнение из каталога? Файлы на диске останутся.',deleteGame:'Убрать игру и все её моды из каталога? Файлы на диске останутся.'};
 confirmIt('Подтверждение',desc[what],'Удалить',()=>{
  const selected=list;
  if(change(d=>{
   if(what==='deleteList'&&selected!=='fav'){d.lists=d.lists.filter(x=>x.id!==selected);d.games.forEach(g=>g.lists=g.lists.filter(i=>i!==selected))}
   if(what==='deleteGame')d.games=d.games.filter(g=>g.id!==editing);
   if(what==='deleteMod'){const g=d.games.find(g=>g.id===parent);g.mods=g.mods.filter(m=>m.id!==editing)}
  },'Удалено из каталога'))afterEdit();
 });
}
function download(name,data,type){
 const a=document.createElement('a');a.href=URL.createObjectURL(new Blob([data],{type}));a.download=name;a.click();setTimeout(()=>URL.revokeObjectURL(a.href),60000);
}
function backup(){
 download('Game-Shelf-'+new Date().toISOString().slice(0,10)+'.json',damaged?raw:JSON.stringify(db,null,2),'application/json');
}
function share(){
 const items=current(),name=listName();
 modal('editor','Поделиться списком','<p>В файл войдёт весь список «'+esc(name)+'», включая игры вне текущего фильтра. Игр — '+items.length+'.</p><p>Друг откроет HTML без установки. Внутри будут названия и ссылки. Заметки, папки на ПК и отметки GOG останутся у тебя.</p><label><input id="withMods" type="checkbox" checked> Включить моды и дополнения</label><p class="muted">Перед отправкой проверь, нет ли личных ссылок, например на файлы с закрытым доступом.</p>'+finish('Скачать HTML'),()=>{
  const html='<!doctype html><html lang="ru"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="referrer" content="no-referrer"><title>'+esc(name)+'</title><style>body{background:#f6f5f0;color:#19263c;font:16px/1.5 system-ui,sans-serif;max-width:760px;margin:auto;padding:20px;overflow-wrap:anywhere}article{background:white;border:1px solid #d6dae0;border-radius:13px;margin:12px 0;padding:16px}h2{font-size:19px;margin:0 0 8px}a{color:#174a96;margin-right:10px;font-weight:600;display:inline-block;padding:4px 0}li{margin:6px 0}small{color:#586473}ul{padding-left:17px}</style></head><body><small>ИГРОВАЯ ПОЛКА · ИГР '+items.length+'</small><h1>'+esc(name)+'</h1><p>Ссылки открывают магазины и сайты авторов. Для части загрузок нужны лицензия или аккаунт.</p>'+
  items.map(g=>'<article><h2>'+esc(g.name)+'</h2>'+g.links.map(storeLink).join(' ')+($('withMods').checked&&g.mods.length?'<ul>'+g.mods.map(m=>'<li>'+(m.url?link(m.title,m.url):esc(m.title))+'<small> '+esc(m.kind)+'</small></li>').join('')+'</ul>':'')+'</article>').join('')+'</body></html>';
  download('Game-Shelf-'+items.length+'.html',html,'text/html;charset=utf-8');$('editor').close();
 });
}
function dataDialog(){
 closeRail();
 modal('editor','Данные и копии','<p>'+pc.hint+' После очистки данных сайта изменения пропадут. В JSON не входят папки игр, сохранений, хранилища и адреса загрузок Windows.</p>'+
 (damaged?'<p class="note">Повреждённые данные можно скачать перед восстановлением.</p>':'')+
 '<div class="buttons">'+btn('backup','Скачать JSON','','btn hot')+'<label class="btn">Открыть JSON<input type="file" id="restore" accept=".json" hidden></label></div>'+
 '<p class="muted">JSON содержит все заметки и твои данные о модах. Для друзей нажми «Поделиться» на нужном списке.</p>'+
 (pc.native?'<p>Для работы без сети запусти GameShelf.exe. Установленные игры могут требовать входа в магазин.</p>':'<h3>Как открыть без сети</h3><p>Сохрани ссылку в закладках и проверь повторный запуск после отключения сети.</p>')+
 '<h3>О приложении</h3><p class="muted">Игровая полка 1.4 · Каталог за декабрь 2026 г. Изображения игр со страниц Steam. Наличие ссылки не гарантирует работу игры без сети.</p>'+(pc.native?'<details><summary>Лицензии компонентов</summary><pre id="licenses"></pre></details>':'')+btn('defaults','Восстановить начальный каталог','','danger'));
 if(pc.native)fetch('/NOTICE.txt').then(r=>r.text()).then(s=>{if($('licenses'))$('licenses').textContent=s}).catch(()=>{});
 $('restore').onchange=async e=>{
  const file=e.target.files[0];if(!file)return;
  try{
   if(file.size>15*1024*1024)throw Error('Копия слишком большая для браузера.');
   const imported=clean(JSON.parse(await file.text()));
   restore(imported);
  }catch(e){warn(e instanceof SyntaxError?'Указан неверный JSON.':e.message)}
  finally{$('restore').value=''}
 };
}
function restore(data){
 confirmIt('Заменить текущую полку?','В новой копии игр — '+data.games.length+', списков — '+data.lists.length+'. Текущую версию скачаю в JSON перед заменой.','Восстановить',()=>{
  backup();if(persist(data,'Копия восстановлена',true)){$('editor').close();navigate('games','all')}
 });
}
let scan=null;
function openWorkshop(){
 closeRail();
 const directory=!!window.showDirectoryPicker;
 modal('editor','Моды из Steam','<p>Выбери папку <b>steamapps</b> или <b>steamapps/workshop</b> в библиотеке Steam. Для нескольких библиотек повтори импорт.</p>'+
 '<div class="buttons">'+(directory?btn('pickDir','Выбрать папку','','btn hot'):'')+'<label class="btn">Файлы .acf<input id="acf" type="file" multiple accept=".acf" hidden></label></div>'+
 '<p class="muted">'+(directory?'Если папка недоступна, выбери':'В Chrome или Edge на ПК можно выбрать папку. В этом браузере выбери')+' файлы <code>appworkshop_*.acf</code> внутри workshop. По ним видны номера и ссылки. В папках дополнительно ищу названия модов.</p>'+
 '<details class="help"><summary>Что попадёт в список?</summary><p>Локальные записи об установленных модах и папки content. Они могут отличаться от активных подписок аккаунта. Подписки без загруженных файлов могут отсутствовать.</p><p>Содержимое читается на устройстве. Файлы модов не копируются и в GOG не устанавливаются. Если названия нет в метаданных или каталоге, останется ссылка с ID. Имя можно изменить вручную.</p></details>'+
 '<div id="preview" aria-live="polite"></div>');
 $('acf').onchange=e=>prepareImport(Array.from(e.target.files));
}
async function prepareImport(files){
 if(scan||!$('preview'))return;
 const panel=$('preview'),task=scan=new AbortController();
 const {signal}=task;
 let rows=[],warnings=[];
 try{
  panel.innerHTML='<p>Читаю записи Steam…</p>';
  if(files)rows=await Workshop.files(files);
  else{
   const dir=await window.showDirectoryPicker({mode:'read',id:'shelf-workshop'});
   ({rows,warnings}=await Workshop.scan(dir,n=>{if(n%10===0||n===1)panel.textContent='Проверено папок — '+n},signal));
  }
  signal.throwIfAborted();
  if(!rows.length)throw Error('Не нашёл установленных модов. Проверь папку workshop и файлы appworkshop_*.acf.');
  const known=new Map();
  for(const g of db.games)for(const m of g.mods){const id=m.workshop||Workshop.itemId(m.url);if(id)known.set(id,{g,m})}
  const seen=new Set(),pending=[];
  let skipped=0;
  for(const r of rows){
   const old=known.get(r.id);
   if(seen.has(r.id)||old?.m.workshop&&(!r.title||old.m.title!=='Workshop #'+r.id)){skipped++;continue}
   seen.add(r.id);
   const target=old?.g||Workshop.matchGame(db.games,r.app);
   pending.push({...r,target:target?.id,existing:old?.m.id,gameName:target?.name||r.gameName||'Steam App '+r.app,
    title:(old?.m.title&&!old.m.workshop?old.m.title:r.title)||'Workshop #'+r.id});
  }
  const add=pending.filter(r=>!r.existing).length;
  panel.innerHTML='<h3>Найдено · '+rows.length+'</h3><p>Новых — '+add+'. Совпало с каталогом — '+(pending.length-add)+'. Уже учтено — '+skipped+'.</p>'+
   (warnings.length?'<p class="note">Не прочитано файлов · '+warnings.length+'</p>':'')+
   (pending.length?'<p class="muted">Совпавшие моды получат метку «Из Steam». Для незнакомых AppID создам карточки. Снятые подписки и старые записи не удаляю.</p><label><input id="allMods" type="checkbox" checked> Выбрать всё</label>'+
   '<div class="members checks">'+pending.map((r,i)=>'<label><input type="checkbox" name="steamItem" value="'+i+'" checked><span>'+esc(r.title)+'<small>'+esc(r.gameName)+' · '+r.id+(r.existing?' · уже в каталоге':'')+'</small></span></label>').join('')+'</div>'+
   '<div class="formFoot">'+btn('close','Отмена','','btn')+btn('applySteam','Добавить выбранные','','btn hot')+'</div>':'');
  if(!pending.length)return;
  const inputs=[...panel.querySelectorAll('[name=steamItem]')];
  $('allMods').onchange=e=>{for(const inp of inputs)inp.checked=e.target.checked};
  panel.querySelector('[data-act=applySteam]').onclick=()=>importRows(inputs.filter(c=>c.checked).map(c=>pending[+c.value]));
  panel.scrollIntoView({block:'nearest'});
 }catch(e){if(!signal.aborted)panel.textContent=e.name==='AbortError'?'Выбор отменён.':e.message}
 finally{if(scan===task)scan=null;if($('acf'))$('acf').value=''}
}
function importRows(rows){
 if(!rows.length)return warn('Отметь хотя бы один мод.');
 const ok=change(d=>{
  for(const r of rows){
   let g=d.games.find(g=>g.id===r.target)||Workshop.matchGame(d.games,r.app);
   if(!g){
    g={id:uid(),name:r.gameName,steam:r.app,genre:'',alias:'',note:'',lists:[],links:[{title:'Steam',url:'https://store.steampowered.com/app/'+r.app+'/'}],mods:[]};
    d.games.push(g);
   }
   let m=g.mods.find(m=>m.id===r.existing);
   if(!m){
    m={id:uid(),kind:'Мод',title:r.title,url:Workshop.url(r.id),note:'',status:''};
    g.mods.push(m);
   }
   if(m.title==='Workshop #'+r.id)m.title=r.title;
   m.workshop=r.id;m.app=r.app;m.bytes=r.bytes||m.bytes||0;
  }
 },'Учтено модов · '+rows.length);
 if(ok){$('editor').close();navigate('mods','all');$('source').value='work';drawResults()}
}
function click(e){
 const b=e.target.closest('button[data-act]');if(!b)return;
 const id=b.dataset.id,act=b.dataset.act;
 switch(act){
 case 'close':b.closest('dialog').close();break;
 case 'tab':navigate(id);break;
 case 'list':navigate(page()?'games':tab,id);break;
 case 'everywhere':list='all';$('genre').value='';redraw();break;
 case 'view':case 'viewMods':showGame(id,act==='viewMods');break;
 case 'editGame':editGame(id);break;
 case 'editMod':editMod(b.closest('[data-game]').dataset.game,id);break;
 case 'addMod':editMod(id);break;
 case 'lists':gameLists(id);break;
 case 'members':members(id);break;
 case 'deleteList':case 'deleteGame':case 'deleteMod':remove(act);break;
 case 'addLink':$('gameLinks').insertAdjacentHTML('beforeend',linkLine());break;
 case 'removeLink':b.closest('.linkLine').remove();break;
 case 'fav':
  if(change(d=>{const g=d.games.find(g=>g.id===id);if(g.lists.includes('fav'))g.lists=g.lists.filter(k=>k!=='fav');else g.lists.push('fav')},game(id).lists.includes('fav')?'Убрано из избранного':'В избранном')&&$('view').open)showGame(id);break;
 case 'undo':if(previous&&persist(previous,'')){previous=null;$('toast').hidden=true;if($('view').open)afterEdit()}break;
 case 'backup':backup();break;
 case 'defaults':restore(SEED);break;
 case 'pickDir':prepareImport();break;
 }
}
document.addEventListener('click',click);
$('editor').addEventListener('close',()=>{if(!$('editor').open&&scan){scan.abort();scan=null}});
$('menu').onclick=()=>{document.body.classList.add('rail');$('shade').hidden=false};
$('shade').onclick=$('closeMenu').onclick=closeRail;
$('newList').onclick=()=>{closeRail();editList()};
$('editList').onclick=()=>editList(list);
$('manageList').onclick=()=>members(list);
$('mobileList').onchange=e=>navigate(tab,e.target.value);
$('steamOpen').innerHTML=svg('download')+'Из Steam';
$('openData').innerHTML=svg('disk')+'Данные и копии';
$('steamOpen').onclick=openWorkshop;
$('add').onclick=()=>tab==='games'?editGame():editMod();
$('share').onclick=share;$('openData').onclick=$('mobileData').onclick=dataDialog;
$('q').oninput=drawResults;
for(const el of ['source','genre','order'])$(el).onchange=drawResults;
$('reset').onclick=()=>{resetFilters();drawResults()};
window.addEventListener('storage',e=>{if(e.key===KEY&&e.newValue!==raw)toast('Полка изменена в другой вкладке. Обнови страницу.')});
// Cards for games found by a scan. Returns their IDs, or null if not saved.
function createGames(items){
 if(!items.length)return [];
 const ids=items.map(()=>uid());
 const ok=change(d=>items.forEach((it,i)=>{
  const same=it.steam&&d.games.find(g=>g.steam===it.steam);
  if(same){ids[i]=same.id;return}
  d.games.push({id:ids[i],name:it.name.slice(0,200),genre:'',steam:it.steam||'',alias:'',note:'',lists:[],links:it.steam?[{title:'Steam',url:'https://store.steampowered.com/app/'+it.steam+'/'}]:[],mods:[]});
 }),'');
 return ok?ids:null;
}
const pc=makePC({esc,link,game,games:()=>db.games,redraw,showGame,active:()=>active,toast,confirmIt,modal,createGames,normalize});
redraw();
pc.setup();
if(damaged||!disk)dataDialog();
if(!pc.native&&location.protocol!=='file:'&&'serviceWorker' in navigator)navigator.serviceWorker.register('./sw.js').catch(()=>toast('Для запуска без сети скачай переносимую версию.'));
})();
