'use strict';
// Machine bindings live in %LOCALAPPDATA%/GameShelf. No local paths, EXEs or
// private download sources are imported from or exported into the JS catalog.
// Paths found by scans stay in the Go process: the UI picks them by index.
function makePC({esc,link,game,games,redraw,showGame,active,toast,confirmIt,modal,createGames,normalize}){
 const native=document.documentElement.hasAttribute('data-desktop');
 const $=id=>document.getElementById(id);
 const exe='https://github.com/DeryabinKB/game-shelf/releases/download/v1.4.0/GameShelf.exe';
 const steamGuide='https://help.steampowered.com/ru/faqs/view/4BD4-4528-6B2E-8327';
 const attr=(k,v)=>v===undefined||v===''?'':' data-'+k+'="'+esc(v)+'"';
 const button=(op,id,text,cls='btn',index=-1,title='',backup='')=>'<button type="button" class="'+cls+'" data-pc="'+op+'" data-index="'+index+'" data-game-id="'+esc(id)+'"'+attr('backup',backup)+(title?' title="'+esc(title)+'" aria-label="'+esc(title)+'"':'')+'>'+esc(text)+'</button>';
 const play='<svg width="19" height="19" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true"><path d="M5 3.8q0-1.6 1.5-.8L17 9.2q1.2.8 0 1.6L6.5 17Q5 17.8 5 16.2Z"/></svg>';
 const projectLink=()=>link('Скачать для Windows x64',exe,'btn downloadPC');
 const hint='У сайта и Windows-версии разные хранилища. Для переноса списка используй «Данные и копии» → JSON.';
 const stores={steam:'Steam',gog:'GOG',epic:'Epic Games',folder:'Папка'};
 // Ops that open a Windows picker first, show progress, or leave a result on screen.
 const picks=['kitown','bind','copy','unpack','scanfolder','picksaves','moddir','addmods','addmodfolder','vaultadd'];
 const long=['kitown','kitcopy','kitinstall','kit','kitupdate','check','copy','fetch','unpack','update','backup','restore','addmods','addmodfolder','workshop','install','scan','scanfolder','findsaves','backupall'];
 const report=['kitown','kitcopy','kitinstall','kit','kitupdate','check','copy','fetch','unpack','update','backup','restore','addmods','addmodfolder','workshop','install','backupall'];
 const opens=['openreport','openkit','openreports','launch','steam','folder','openroot','opensaves','openmods','opengamemods','openvault','openbackups'];
 const global=['kitown','kitcopy','kitinfo','kit','kitupdate','kitinstall','check','openreport','openkit','openreports','scan','scanfolder','adopt','vaultadd','vaultremove','vaultmain','openvault','backupall'];
 let state={},vaults=[],found=[],controller=null,current=null,kit=null;
 const info={},spots={},openParts=new Set(['saves']);
 const slot=id=>Object.hasOwn(state,id)?state[id]:{};
 const size=n=>n>=2**30?(n/2**30).toFixed(2)+' ГиБ':n>=2**20?(n/2**20).toFixed(1)+' МиБ':Math.ceil(n/1024)+' КиБ';
 const date=t=>t?new Date(t*1000).toLocaleString('ru',{day:'numeric',month:'short',year:'numeric',hour:'2-digit',minute:'2-digit'}):'';
 const stamp=n=>{const m=n.match(/^(\d{4})-(\d\d)-(\d\d)_(\d\d)(\d\d)(\d\d)(?:_(\w+))?$/);if(!m)return n;
  return date(new Date(+m[1],m[2]-1,+m[3],+m[4],+m[5]).getTime()/1000)+({auto:' · авто',before:' · перед восстановлением'}[m[7]]||'')};
 const hours=s=>s<3600?Math.max(1,Math.round(s/60))+' мин':Math.floor(s/3600)+' ч'+(s%3600>=60?' '+Math.floor(s%3600/60)+' мин':'');
 function launch(g,compact=false){
  const b=slot(g.id),local=!!b.Root;
  const via=local&&!b.OnSSD&&b.Store==='steam'&&g.steam?'через Steam':local&&!b.OnSSD&&b.Store==='epic'&&b.Epic?'через Epic Games':local?'с '+(b.OnSSD?'SSD':'диска'):'через Steam';
  const title='Запустить '+via;
  const cls=compact?'playQuick':'btn playMain';
  const label=play+(compact?'':local?'Играть':'Играть в Steam');
  if(!local&&!g.steam)return '';
  if(!native)return '<a class="'+cls+'" href="steam://run/'+esc(g.steam)+'" title="'+title+'" aria-label="'+title+'">'+label+'</a>';
  return '<button type="button" class="'+cls+'" data-pc="'+(local?'launch':'steam')+'" data-game-id="'+esc(g.id)+'" title="'+title+'" aria-label="'+title+'">'+label+'</button>';
 }
 function transferItem(g,file,index){
  const path=file.Path,host=new URL(file.URL).hostname;
  return '<div class="fileCard"><b>'+esc(path.split(/[\\/]/).at(-1))+'</b><small>'+esc(host)+' · '+size(file.Size)+'</small>'+
   '<div class="buttons">'+button('update',g.id,'Проверить и обновить','btn',index)+
   (path.toLowerCase().endsWith('.zip')?button('unpack',g.id,'Распаковать ZIP','btn',index):'')+
   button('folder',g.id,'Папка','btn',index)+button('forget',g.id,'Убрать','danger',index)+'</div>'+
   '<details><summary>Путь и SHA-256</summary><code>'+esc(path)+'<br>'+esc(file.Hash)+'</code></details></div>';
 }
 function sources(g){
  const options=[...g.links,...g.mods].filter(x=>/^https:\/\//i.test(x.url)).map(l=>'<option value="'+esc(l.url)+'">'+esc(l.title)+'</option>').join('');
  return '<details class="downloads" data-part="downloads"'+(openParts.has('downloads')?' open':'')+'><summary>Загрузки и обновления · '+(slot(g.id).Files||[]).length+'</summary>'+
   '<p>Для архивов, модов и установщиков нужен прямой HTTPS-адрес. Ссылки на магазины, Workshop и страницы входа открывай в браузере.</p>'+
   '<label class="field">Ссылка на файл<input type="url" autocomplete="off" id="pcSource" placeholder="https://…/game.zip" maxlength="4096"></label>'+
   '<div class="buttons">'+(options?'<select id="pcLinks" aria-label="Вставить ссылку из карточки"><option value="">Из ссылок игры и модов</option>'+options+'</select>':'')+
   button('fetch',g.id,'Скачать','btn hot')+'</div>'+
   '<p class="muted">'+(vaults.length?'Файлы сохраняются в основное хранилище, в папку «Моды» этой игры. ':'')+'Для обновления проверю тот же адрес. Если источник не сообщает версию, скачаю файл для сравнения. ZIP можно распаковать и выбрать новый EXE. Установщики запускай вручную. Старые файлы останутся. Не вставляй ссылки с ключами доступа.</p>'+
   (slot(g.id).Files||[]).map((f,i)=>transferItem(g,f,i)).join('')+'</details>';
 }
 const part=(key,title,body)=>'<details class="downloads" data-part="'+key+'"'+(openParts.has(key)?' open':'')+'><summary>'+title+'</summary>'+body+'</details>';
 function savesPart(g){
  const b=slot(g.id),i=info[g.id],found=spots[g.id];
  if(!b.Saves){
   return part('saves','Сохранения · не указаны','<p>Найду папку сохранений по названию игры в Документах, AppData, Saved Games и Steam Cloud. Если поиск ошибся, укажи папку вручную.</p>'+
    '<div class="buttons">'+button('findsaves',g.id,'Найти автоматически','btn hot')+button('picksaves',g.id,'Указать вручную')+'</div>'+
    (found?found.length?found.map((s,k)=>'<div class="fileCard"><b>'+esc(s.Path)+'</b><small>'+(s.Known?'Известное место для этой игры · ':'')+'Файлов '+s.Files+' · '+size(s.Size)+' · изменено '+date(s.Mod)+'</small>'+button('usesave',g.id,'Это они',k?'btn':'btn hot',k)+'</div>').join(''):'<p class="muted">Ничего не нашлось. Укажи папку вручную.</p>':''));
  }
  const pcSaves=i?.Saves;
  const copies=(i?.Vaults||[]).flatMap((v,k)=>(v.Backups||[]).map(x=>({...x,vault:k})));
  const last=copies.sort((a,c)=>c.Name.localeCompare(a.Name))[0];
  let summary='';
  if(last&&pcSaves)summary=last.Mod>=pcSaves.Mod?'<p class="ok">Последняя копия совпадает с ПК · '+esc(stamp(last.Name))+'</p>':'<p class="note">На ПК есть изменения новее последней копии ('+esc(stamp(last.Name))+').</p>';
  else if(pcSaves&&i)summary='<p class="note">Копий ещё нет.</p>';
  const targets=vaults.map((v,k)=>button('backup',g.id,v,'btn',k,'Скопировать в '+v)).join('')+button('backup',g.id,vaults.length?'Другая папка…':'Выбрать папку…','btn',-1);
  const lists=(i?.Vaults||[]).map((v,k)=>{
   const rows=(v.Backups||[]);
   return '<div class="vault"><div class="spread"><b>'+esc(v.Path)+'</b>'+(v.Err?'<small class="muted">'+esc(v.Err)+'</small>':button('openbackups',g.id,'Открыть','see',k))+'</div>'+
    (v.Err?'':rows.length?rows.slice(0,6).map(x=>'<div class="copyRow"><span>'+esc(stamp(x.Name))+'<small>Файлов '+x.Files+' · '+size(x.Size)+(pcSaves&&x.Mod>=pcSaves.Mod?' · совпадает с ПК':'')+'</small></span>'+button('restore',g.id,'Восстановить','see',k,'Восстановить копию '+stamp(x.Name),x.Name)+'</div>').join('')+(rows.length>6?'<small class="muted">Ещё копий — '+(rows.length-6)+'. Все лежат в папке «Сохранения».</small>':''):'<small class="muted">Копий здесь нет.</small>')+'</div>';
  }).join('');
  return part('saves','Сохранения'+(last?' · копия '+esc(stamp(last.Name).split(',')[0]):''),
   '<p><b>На этом ПК</b><code>'+esc(b.Saves)+'</code>'+(pcSaves?'Файлов '+pcSaves.Files+' · '+size(pcSaves.Size)+' · изменено '+date(pcSaves.Mod):i?'Папка сейчас недоступна.':'Читаю…')+'</p>'+summary+
   '<div class="buttons">'+button('opensaves',g.id,'Открыть')+button('picksaves',g.id,'Сменить папку','see')+button('forgetsaves',g.id,'Не отслеживать','danger')+'</div>'+
   '<p><b>Сделать копию</b></p><div class="buttons">'+targets+'</div>'+
   '<label class="toggle"><input type="checkbox" data-toggle="autobackup" data-game-id="'+esc(g.id)+'"'+(b.AutoBackup?' checked':'')+'> Копировать после выхода из игры во все подключённые хранилища</label>'+
   '<small>Работает при запуске кнопкой «Играть» из полки, если игра шла дольше 2 минут. Хранится 10 последних автокопий.</small>'+
   (lists?'<h4>Копии</h4>'+lists:'<p class="muted">Добавь хранилище, например папку на внешнем диске, чтобы копии были в одном месте.</p>'));
 }
 function modsPart(g){
  const b=slot(g.id),i=info[g.id];
  const zipOrDir=m=>m.Dir||/\.zip$/i.test(m.Name);
  const stored=!vaults.length?'<p>Добавь хранилище, и архивы модов будут лежать в одном месте: <code>хранилище\\'+esc(g.name)+'\\Моды</code></p><div class="buttons">'+button('vaultadd','','Добавить хранилище','btn hot')+'</div>':
   '<p><b>В хранилище</b>'+(i?.ModsDir?'<code>'+esc(i.ModsDir)+'</code>':'')+'</p><div class="buttons">'+button('addmods',g.id,'Добавить файлы','btn hot')+button('addmodfolder',g.id,'Добавить папку')+button('openmods',g.id,'Открыть')+
   (i?.Workshop?button('workshop',g.id,'Копия модов Workshop · '+i.Workshop,'btn',-1,'Скопировать моды Steam Workshop этой игры в хранилище'):'')+'</div>'+
   (i?(i.Mods||[]).length?i.Mods.map(m=>'<div class="copyRow"><span>'+esc(m.Name)+'<small>'+(m.Dir?'Папка · ':'')+size(m.Size)+' · '+date(m.Mod)+'</small></span>'+(b.ModDir&&zipOrDir(m)?button('install',g.id,'В игру','see',-1,'Установить в папку модов игры',m.Name):'')+'</div>').join(''):'<small class="muted">Пока пусто. Скачанные по ссылке файлы тоже попадут сюда.</small>':'');
  const installed=b.ModDir?'<p><b>Папка модов игры</b><code>'+esc(b.ModDir)+'</code>'+(i?.GameMods?'Внутри — '+i.GameMods.length:'')+'</p><div class="buttons">'+button('opengamemods',g.id,'Открыть')+button('moddir',g.id,'Сменить','see')+'</div>'+
   (i?.GameMods?.length?'<details><summary>Что установлено</summary><ul class="plain">'+i.GameMods.map(m=>'<li>'+esc(m.Name)+(m.Dir?'':'<small> · '+size(m.Size)+'</small>')+'</li>').join('')+'</ul></details>':''):
   '<p>Укажи папку, из которой игра загружает моды, например <code>Mods</code>. Тогда ZIP и папки из хранилища ставятся одной кнопкой.</p><div class="buttons">'+button('moddir',g.id,'Указать папку модов игры')+'</div>';
  return part('mods','Моды на диске'+(i?.Mods?.length?' · '+i.Mods.length:''),stored+'<hr>'+installed);
 }
 function status(g){
  const b=slot(g.id),bits=[];
  if(b.Store)bits.push('Найдено: '+stores[b.Store]);
  if(b.Played)bits.push('В игре '+hours(b.Played));
  if(b.LastPlayed)bits.push('Запуск '+date(b.LastPlayed));
  return bits.length?'<small>'+esc(bits.join(' · '))+'</small>':'';
 }
 function panel(g){
  const b=slot(g.id);
  const steam=g.steam?'<small>Клиент Steam запускает свою установку. Для переноса библиотеки используй '+link('хранилище Steam',steamGuide)+'.</small>':'';
  if(!native)return '<section class="pcPanel"><div class="buttons">'+launch(g)+projectLink()+'</div><p>В Windows можно найти установленные игры, привязать EXE, скопировать папку на SSD, хранить моды и делать копии сохранений.</p>'+steam+'</section>';
  const loc=b.OnSSD?b.SSD:b.Root;
  return '<section class="pcPanel"><div class="buttons">'+launch(g)+
    (b.Root?button('openroot',g.id,'Папка игры')+button('copy',g.id,b.SSD?'Создать ещё копию':'Копировать на SSD','btn'):'')+
    button('bind',g.id,b.Root?'Сменить EXE':'Выбрать папку и EXE','btn')+'</div>'+status(g)+
    (b.Root?'<p><b>'+(b.OnSSD?'Копия на SSD':'Исходная игра')+'</b><code>'+esc(loc+(b.EXE?'\\'+b.EXE:''))+'</code>'+(b.EXE?'':'EXE не найден. Нажми «Сменить EXE», если игра не запускается.')+'</p><div class="buttons">'+
      (b.SSD?button(b.OnSSD?'original':'ssd',g.id,b.OnSSD?'Запускать оригинал':'Запускать копию','see'):'')+
      (g.steam?button('steam',g.id,'Через Steam','see'):'')+button('unbind',g.id,'Отвязать','danger')+'</div>':
      '<p>Выбери папку одной игры и её EXE или нажми «Найти игры» сверху. После этого можно скопировать игру на SSD.</p>')+
    steam+'<div id="pcInfo">'+savesPart(g)+modsPart(g)+'</div>'+sources(g)+'</section>';
 }
 function loaded(g){
  if(!native)return;
  setTimeout(()=>loadInfo(g.id,8),0);
 }
 async function loadInfo(id,tries){
  if(active()!==id||!$('pcInfo'))return;
  if(controller){if(tries>0)setTimeout(()=>loadInfo(id,tries-1),400);return}
  const ev=await run('info',id,{quiet:true});
  if(!ev?.info||JSON.stringify(ev.info)===JSON.stringify(info[id]))return;
  info[id]=ev.info;
  const g=game(id);
  if(g&&active()===id&&$('pcInfo'))$('pcInfo').innerHTML=savesPart(g)+modsPart(g);
 }
 function vaultDialog(){
  modal('editor','Хранилища','<p>Хранилище — папка, где полка держит моды и копии сохранений: <code>хранилище\\Игра\\Моды</code> и <code>хранилище\\Игра\\Сохранения</code>. Удобно завести одно на ПК и одно на внешнем диске.</p>'+
   '<div id="vaultList">'+vaultRows()+'</div>'+
   '<div class="buttons">'+button('vaultadd','','+ Добавить хранилище','btn hot')+'</div>'+
   '<h3>Копия всех сохранений</h3><p class="muted">Скопирую сохранения всех игр, у которых указана папка сохранений.</p><div class="buttons">'+
   vaults.map((v,k)=>button('backupall','',v,'btn',k,'Скопировать все сохранения в '+v)).join('')+button('backupall','',vaults.length?'Другая папка…':'Выбрать папку…','btn',-1)+'</div>');
 }
 function vaultRows(){
  return vaults.length?vaults.map((v,k)=>'<div class="copyRow"><span>'+esc(v)+'<small>'+(k?'Для копий сохранений':'Основное: моды, загрузки и копии')+'</small></span><span class="buttons">'+
   button('openvault','','Открыть','see',k)+(k?button('vaultmain','','Сделать основным','see',k):'')+button('vaultremove','','Убрать','danger',k)+'</span></div>').join(''):'<p class="muted">Хранилищ пока нет.</p>';
 }
 function scanDialog(){
  modal('editor','Найти игры','<p>Найду установленные игры Steam, GOG Galaxy и Epic Games. Портативные и пиратские сборки, а также игры из GOG-установщиков найду в выбранной папке: каждая вложенная папка — отдельная игра.</p>'+
   '<div class="buttons">'+button('scan','','Steam, GOG, Epic','btn hot')+button('scanfolder','','Папка с играми…')+'</div>'+
   '<p class="muted">Ничего не меняю на диске. Ты отметишь, что добавить. Игры, которых нет в каталоге, получат новые карточки.</p><div id="scanResults" aria-live="polite"></div>');
 }
 function showFound(){
  const box=$('scanResults');if(!box)return;
  if(!found.length){box.innerHTML='<p class="note">Игры не найдены. Попробуй выбрать другую папку.</p>';return}
  const all=games();
  const rows=found.map((f,i)=>{
   const match=all.find(g=>f.Steam&&g.steam===f.Steam)||all.find(g=>normalize(g.name)===normalize(f.Name));
   const same=match&&slot(match.id).Root?.toLowerCase()===f.Root.toLowerCase();
   return {f,i,match,same};
  });
  const fresh=rows.filter(r=>!r.same).length;
  box.innerHTML='<h3>Найдено · '+found.length+'</h3><p>Новых привязок — '+fresh+'. Уже на полке — '+(found.length-fresh)+'.</p>'+
   '<label><input id="allFound" type="checkbox"'+(fresh?' checked':'')+'> Выбрать всё</label><div class="members checks">'+
   rows.map(r=>'<label><input type="checkbox" name="foundItem" value="'+r.i+'"'+(r.same?'':' checked')+'><span>'+esc(r.f.Name)+' <em class="tag">'+esc(stores[r.f.Store]||'')+'</em>'+
    '<small>'+(r.same?'Уже привязана':r.match?'В карточку «'+esc(r.match.name)+'»':'Новая карточка')+' · '+esc(r.f.Root)+(r.f.EXE?'\\'+esc(r.f.EXE):' · EXE не найден')+'</small></span></label>').join('')+'</div>'+
   '<div class="formFoot"><button type="button" class="btn" data-act="close">Отмена</button><button type="button" class="btn hot" id="adoptFound">Добавить выбранные</button></div>';
  const inputs=[...box.querySelectorAll('[name=foundItem]')];
  $('allFound').onchange=e=>{for(const x of inputs)x.checked=e.target.checked};
  $('adoptFound').onclick=async()=>{
   const picked=inputs.filter(x=>x.checked).map(x=>rows[+x.value]);
   if(!picked.length){toast('Отметь хотя бы одну игру.');return}
   const missing=picked.filter(r=>!r.match);
   const ids=createGames(missing.map(r=>({name:r.f.Name,steam:r.f.Steam})));
   if(!ids)return;
   missing.forEach((r,k)=>r.id=ids[k]);
   const pairs=picked.map(r=>({id:r.match?.id||r.id,index:r.i}));
   const ev=await run('adopt','',{pairs});
   if(ev){$('editor').close();redraw();toast(ev.message+(missing.length?' Новых карточек — '+missing.length+'.':''))}
  };
  box.scrollIntoView({block:'nearest'});
 }
 function kitHTML(){
  if(!native)return '<section class="group help"><h2>Набор для ПК</h2><p>В Windows-версии полка собирает в хранилище библиотеки для игр (Visual C++, DirectX, .NET, XNA, OpenAL) с установкой одной кнопкой, программы диагностики (HWiNFO, CrystalDiskInfo, OCCT и другие) и делает отчёт о состоянии ПК: температуры, диски, память, видеокарта, ошибки за месяц.</p><div class="buttons">'+projectLink()+'</div></section>'+
   PC_LINKS.map(k=>'<section class="group"><h2>'+esc(k)+'</h2>'+KIT.filter(x=>x[0]===k).map(([,n,u,t])=>'<p>'+link(n,u)+'<br>'+esc(t)+'</p>').join('')+'</section>').join('');
  if(!kit)return '<section class="group"><p>Читаю набор…</p></section>';
  const st=Object.fromEntries((kit.State||[]).map(s=>[s.ID,s]));
  const day=t=>t?new Date(t*1000).toLocaleDateString('ru'):'';
  const row=it=>{
   const s=st[it.ID]||{},can=it.Group!=='Ссылки'&&it.ID!=='netfx3';
   return '<div class="copyRow"><span><b>'+esc(it.Title)+'</b>'+(it.Note?'<small>'+esc(it.Note)+'</small>':'')+
    (can?'<small class="'+(s.Have?'okText':'')+'">'+(s.Have?'✓ '+esc(s.Name||'скачано')+(s.Size?' · '+size(s.Size):'')+(s.Date?' · '+day(s.Date):''):'Не скачано')+'</small>':it.ID==='netfx3'?'<small>Включается из «Установить всё».</small>':'')+'</span><span class="buttons">'+
    (it.Page?link('Сайт',it.Page,'see'):'')+(can&&kit.Dir?button('kit','',s.Have?'Обновить':'Скачать','see',-1,'',it.ID):'')+(s.Have&&it.Group!=='Библиотеки'?button('openkit','','Открыть','see',-1,'',it.ID):'')+'</span></div>';
  };
  const group=g=>(kit.Items||[]).filter(it=>it.Group===g).map(row).join('');
  const have=(kit.State||[]).filter(s=>s.Have).length,total=(kit.Items||[]).filter(it=>it.Group!=='Ссылки'&&it.ID!=='netfx3').length;
  const reports=(kit.Reports||[]).slice(0,12).map(r=>'<div class="copyRow"><span>'+esc(r.Name.replace(/\.html$/i,''))+'<small>'+date(r.Mod)+(r.Dir?' · на этом ПК':' · в хранилище')+'</small></span>'+button('openreport','','Открыть','see',r.Dir,'',r.Name)+'</div>').join('');
  return '<section class="group"><h2>Проверка ПК</h2><p>Соберу в один отчёт систему, процессор, память (включён ли XMP/EXPO), видеокарты, SMART и температуру дисков, датчики температур и вентиляторов, батарею ноутбука, синие экраны и аппаратные ошибки за 30 дней, устройства без драйверов и автозагрузку. Ничего не меняю в системе.</p>'+
   '<div class="buttons">'+button('check','','Проверить этот ПК','btn hot',0)+button('check','','Без прав администратора','btn',1)+button('openreports','','Папка отчётов','see')+'</div>'+
   '<p class="muted">С правами администратора видны SMART дисков и температура CPU. Для температуры CPU и вентиляторов платы один раз установи PawnIO из списка ниже. На ноутбуке запусти с внешнего диска <code>_Набор для ПК\\Проверка ПК.cmd</code> — отчёт ляжет в ту же папку «Отчёты», и оба будут видны здесь.</p>'+
   (reports?'<h3>Отчёты</h3>'+reports:'')+'</section>'+
   '<section class="group"><div class="spread"><h2>Набор программ</h2><small class="muted">'+have+' из '+total+'</small></div>'+
   (kit.Dir?'<p>Папка: <code>'+esc(kit.Dir)+'</code></p><div class="buttons">'+button('kit','','Скачать всё','btn hot')+button('kitupdate','','Проверить обновления','btn')+button('openkit','','Открыть папку','see')+'</div>'+
    (vaults.length>1?'<p class="muted">Перенести набор на другой диск: скопирую всю папку, потом сделай то хранилище основным.</p><div class="buttons">'+vaults.slice(1).map((v,k)=>button('kitcopy','','Скопировать набор в '+v,'btn',k+1)).join('')+'</div>':'<p class="muted">Чтобы перенести набор на внешний диск, добавь его в «Хранилища» — здесь появится кнопка копирования.</p>'):
    '<p class="note">'+esc(kit.DirErr||'')+' Набор складывается в основное хранилище, удобнее всего на внешнем диске.</p><div class="buttons">'+button('vaultadd','','Добавить хранилище','btn hot')+'</div>')+
   '<p class="muted">Только официальные источники: Microsoft, авторы программ, GitHub и SourceForge. Обновление скачивает файл, только если у источника вышла новая версия.</p>'+
   '<div class="spread"><h3>Библиотеки для игр</h3>'+(kit.Dir?'<span class="buttons">'+button('kit','','Скачать всё','btn',-1,'Скачать все библиотеки','@lib')+button('kitinstall','','Установить всё','btn hot')+'</span>':'')+'</div>'+
   '<p class="muted">«Установить всё» докачает недостающее и по очереди поставит библиотеки в тихом режиме, с одним запросом прав администратора. Уже установленные версии установщики пропускают. Журнал — <code>установка.log</code>.</p>'+group('Библиотеки')+
   '<div class="spread"><h3>Программы для игр и модов</h3>'+(kit.Dir?button('kit','','Скачать всё','btn',-1,'Скачать все программы','@prog'):'')+'</div>'+
   '<p class="muted">Установщики последних версий: поставишь на любом ПК без интернета.</p>'+group('Программы')+
   '<div class="spread"><h3>Диагностика</h3>'+(kit.Dir?button('kit','','Скачать всё','btn',-1,'Скачать все программы диагностики','@tool'):'')+'</div>'+group('Диагностика')+'<div class="spread"><h3>Свои программы</h3>'+(kit.Dir?'<span class="buttons">'+button('kitown','','Добавить папку…','btn')+button('openkit','','Открыть','see',-1,'','@own')+'</span>':'')+'</div>'+
   '<p class="muted">Твои установщики и переносные программы. Лежат в наборе и переезжают вместе с ним на внешний диск. «Добавить папку…» копирует её с проверкой, оригинал остаётся.</p>'+
   ((kit.Own||[]).map(o=>'<div class="copyRow"><span><b>'+esc(o.Name)+'</b><small>'+(o.Dir?'папка · ':'')+size(o.Size)+'</small></span></div>').join('')||(kit.Dir?'<p class="muted">Пока пусто.</p>':''))+
   '<h3>Скачать с сайта</h3><p class="muted">Эти сайты отдают файл только в браузере. Скачай и положи в папку «Диагностика», чтобы были под рукой без интернета.</p>'+group('Ссылки')+'</section>';
 }
 function drawKit(){
  $('content').innerHTML=kitHTML();
  if(native)setTimeout(()=>loadKit(8),0);
 }
 async function loadKit(tries){
  if(!$('content')||$('section').textContent!=='БИБЛИОТЕКИ И ДИАГНОСТИКА')return;
  if(controller){if(tries>0)setTimeout(()=>loadKit(tries-1),400);return}
  const ev=await run('kitinfo','',{quiet:true});
  if(ev?.kit&&JSON.stringify(ev.kit)!==JSON.stringify(kit)&&$('section').textContent==='БИБЛИОТЕКИ И ДИАГНОСТИКА'){kit=ev.kit;$('content').innerHTML=kitHTML()}
 }
 function setup(){
  $('pcBadge').innerHTML=native?'<span>Windows · 1.4</span><button type="button" id="vaultOpen">Хранилища</button>':projectLink();
  $('pcBadge').title=hint;
  if(!native)return;
  $('scanOpen').hidden=false;$('scanOpen').onclick=scanDialog;
  $('vaultOpen').onclick=vaultDialog;
  $('order').insertAdjacentHTML('beforeend','<option value="recent">Недавно запущенные</option>');
  $('pcTask').addEventListener('keydown',e=>{if(e.key==='Escape')e.stopPropagation()});
  $('storage').title=hint;
  // Redraw only on real changes: replacing the page between mousedown and
  // mouseup would swallow the click that focused the window.
  window.addEventListener('focus',()=>{if(controller)return;const before=JSON.stringify([state,vaults]);run('list','',{quiet:true}).then(ev=>{if(ev&&JSON.stringify([state,vaults])!==before){redraw();if($('view').open&&game(active()))loadInfo(active(),0)}})});
  run('list','',{quiet:true}).then(ev=>{if(ev)redraw()});
 }
 async function requestPC(body,signal){
  let res;
  try{res=await fetch('/pc',{method:'POST',signal,headers:{'X-Game-Shelf':'1','Content-Type':'application/json'},body:JSON.stringify(body)})}
  catch(e){if(signal.aborted)throw e;throw Error('Нет связи с приложением. Перезапусти GameShelf.exe.')}
  if(!res.ok)throw Error(await res.text());
  const reader=res.body.getReader(),decoder=new TextDecoder();
  let buf='';
  for(;;){
   const {done,value}=await reader.read();
   buf+=decoder.decode(value,{stream:!done});
   const lines=buf.split('\n');buf=lines.pop();
   for(const line of lines){
    if(!line)continue;
    const event=JSON.parse(line);
    if(event.error)throw Error(event.error);
    if(event.end){state=event.state||{};vaults=event.vaults||[];return event}
    $('pcStep').textContent=event.step;
    if(event.total>0){
     $('pcBar').max=event.total;$('pcBar').value=event.n;
     $('pcDetail').textContent=Math.floor(100*event.n/event.total)+'% · '+size(event.n)+' из '+size(event.total);
    }else{$('pcBar').removeAttribute('value');$('pcDetail').textContent=event.n?size(event.n):''}
   }
   if(done)throw Error('Операция прервана. Проверь файлы на диске.');
  }
 }
 async function run(op,id,{index=-1,url='',backup='',pairs=[],quiet=false}={}){
  if(!native)return null;
  // A click waits for a background refresh; it is never dropped.
  while(controller){if(quiet||!controller.quiet)return null;await current}
  const dlg=$('pcTask'),source=$('pcSource')?.value||'';
  const ac=controller=new AbortController();ac.quiet=quiet;
  let done;current=new Promise(r=>done=r);
  if(!quiet){
   $('pcTitle').textContent=game(id)?.name||'Игровая полка';
   $('pcStep').textContent=picks.includes(op)||(['backup','backupall','kitcopy'].includes(op)&&index<0)||(op==='fetch'&&!vaults.length)?'Выбери папку в окне Windows…':'Выполняю…';
   $('pcDetail').textContent='';$('pcBar').removeAttribute('value');$('pcBar').hidden=false;
   $('pcStop').textContent='Отменить';$('pcStop').hidden=!long.includes(op);
   $('pcStop').onclick=()=>ac.abort();
   dlg.oncancel=e=>{e.preventDefault();if(!$('pcStop').hidden)ac.abort()};
   dlg.showModal();
  }
  let msg='',failed=false,ev=null;
  try{
   ev=await requestPC({op,id,steam:game(id)?.steam||'',name:game(id)?.name||'',index,url,backup,pairs},ac.signal);
   msg=ev.message;
   if(op==='findsaves')spots[id]=ev.spots||[];
   if(op==='usesave'||op==='picksaves')delete spots[id];
   if(op==='scan'||op==='scanfolder'){found=ev.found||[];setTimeout(showFound,0)}
   if(!quiet&&!opens.includes(op)&&op!=='scan'&&op!=='scanfolder'){
    redraw();
    if($('vaultList'))vaultDialog();
    if($('view').open&&game(active())){
     const open=document.querySelector('#view [data-part=downloads]')?.open;
     showGame(active());
     if(open||['fetch','update','unpack','forget'].includes(op)){
      const d=document.querySelector('#view [data-part=downloads]');
      if(d){d.open=true;if(op!=='fetch')$('pcSource').value=source}
     }
    }
   }
  }catch(e){failed=true;msg=ac.signal.aborted?'Остановка запрошена. Дождись завершения очистки временных файлов.':e.message;ev=null}
  finally{
   controller=null;done();
   if(quiet){if(failed&&op==='list')toast(msg)}
   else if(failed||report.includes(op)){
    $('pcStep').textContent=msg;$('pcDetail').textContent='';$('pcBar').hidden=true;
    $('pcStop').textContent='Закрыть';$('pcStop').hidden=false;
    $('pcStop').onclick=()=>dlg.close();dlg.oncancel=null;
   }else{dlg.close();if(!$('view').open&&!$('editor').open&&msg)toast(msg)}
  }
  return ev;
 }
 document.addEventListener('toggle',e=>{const p=e.target.dataset?.part;if(p){if(e.target.open)openParts.add(p);else openParts.delete(p)}},true);
 document.addEventListener('change',e=>{
  if(e.target.id==='pcLinks'&&e.target.value){$('pcSource').value=e.target.value;e.target.value=''}
  if(e.target.dataset.toggle==='autobackup'&&native){e.target.checked=!e.target.checked;run('autobackup',e.target.dataset.gameId)}
 });
 document.addEventListener('click',e=>{
  const b=e.target.closest('button[data-pc]');if(!native||!b)return;
  const {pc:op,gameId:id,backup=''}=b.dataset,index=Number(b.dataset.index??-1);
  if(!global.includes(op)&&!game(id))return;
  if(op==='unbind'||op==='forget'||op==='forgetsaves'){
   confirmIt({forget:'Убрать загрузку?',unbind:'Отвязать игру?',forgetsaves:'Не отслеживать сохранения?'}[op],'Запись будет убрана с этого ПК. Файлы на диске останутся.','Продолжить',()=>run(op,id,{index}));return;
  }
  if(op==='vaultremove'){
   confirmIt('Убрать хранилище из списка?',vaults[index]+'. Папка и все копии останутся на диске. Её можно добавить снова.','Убрать',()=>run(op,'',{index}));return;
  }
  if(op==='fetch'){
   const src=$('pcSource').value.trim();
   let u;try{u=new URL(src)}catch{}
   if(!u||u.protocol!=='https:'||u.username||u.password){$('pcSource').setCustomValidity('Вставь прямую HTTPS-ссылку на файл.');$('pcSource').reportValidity();$('pcSource').setCustomValidity('');return}
   confirmIt('Скачать с '+u.hostname+'?','Ссылка сохранится на этом ПК. Загружай файлы только у доверенных авторов. Программа не запустит их автоматически.',vaults.length?'Скачать':'Выбрать папку',()=>run(op,id,{index,url:src}));return;
  }
  run(op,id,{index,backup});
 });
 return {setup,panel,launch,loaded,drawKit,native,hint,installed:id=>!!slot(id).Root,last:id=>slot(id).LastPlayed||0};
}
