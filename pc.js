'use strict';
// Machine bindings live in %LOCALAPPDATA%/GameShelf. No local paths, EXEs or
// private download sources are imported from or exported into the JS catalog.
function makePC({esc,link,game,redraw,showGame,active,toast,confirmIt}){
 const native=document.documentElement.hasAttribute('data-desktop');
 const $=id=>document.getElementById(id);
 const exe='https://github.com/DeryabinKB/game-shelf/releases/download/v1.1.0/GameShelf.exe';
 const steamGuide='https://help.steampowered.com/ru/faqs/view/4BD4-4528-6B2E-8327';
 const button=(op,id,text,cls='btn',index=-1,title='')=>'<button type="button" class="'+cls+'" data-pc="'+op+'" data-index="'+index+'" data-game-id="'+esc(id)+'"'+(title?' title="'+esc(title)+'" aria-label="'+esc(title)+'"':'')+'>'+esc(text)+'</button>';
 const play='<svg width="19" height="19" viewBox="0 0 20 20" fill="currentColor" aria-hidden="true"><path d="M5 3.8q0-1.6 1.5-.8L17 9.2q1.2.8 0 1.6L6.5 17Q5 17.8 5 16.2Z"/></svg>';
 const projectLink=()=>link('Скачать для Windows x64',exe,'btn downloadPC');
 const hint='У сайта и Windows-версии разные хранилища. Для переноса списка используй «Данные и копии» → JSON.';
 let state={},controller=null;
 const slot=id=>Object.hasOwn(state,id)?state[id]:{};
 const size=n=>n>=2**30?(n/2**30).toFixed(2)+' ГиБ':n>=2**20?(n/2**20).toFixed(1)+' МиБ':Math.ceil(n/1024)+' КиБ';
 function launch(g,compact=false){
  const local=slot(g.id).Root;
  const title=local?'Запустить с '+(slot(g.id).OnSSD?'SSD':'диска'):'Запустить через Steam';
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
  return '<details class="downloads"><summary>Загрузки и обновления · '+(slot(g.id).Files||[]).length+'</summary>'+
   '<p>Для архивов, модов и установщиков нужен прямой HTTPS-адрес. Ссылки на магазины, Workshop и страницы входа открывай в браузере.</p>'+
   '<label class="field">Ссылка на файл<input type="url" autocomplete="off" id="pcSource" placeholder="https://…/game.zip" maxlength="4096"></label>'+
   '<div class="buttons">'+(options?'<select id="pcLinks" aria-label="Вставить ссылку из карточки"><option value="">Из ссылок игры и модов</option>'+options+'</select>':'')+
   button('fetch',g.id,'Скачать','btn hot')+'</div>'+
   '<p class="muted">Для обновления проверю тот же адрес. Если источник не сообщает версию, скачаю файл для сравнения. ZIP можно распаковать и выбрать новый EXE. Установщики запускай вручную. Старые файлы останутся. Не вставляй ссылки с ключами доступа.</p>'+
   (slot(g.id).Files||[]).map((f,i)=>transferItem(g,f,i)).join('')+'</details>';
 }
 function panel(g){
  const b=slot(g.id);
  const steam=g.steam?'<small>Клиент Steam запускает свою установку. Для переноса библиотеки используй '+link('хранилище Steam',steamGuide)+'.</small>':'';
  if(!native)return '<section class="pcPanel"><div class="buttons">'+launch(g)+projectLink()+'</div><p>В Windows можно привязать EXE, скопировать папку на SSD и обновлять загрузки.</p>'+steam+'</section>';
  const loc=b.OnSSD?b.SSD:b.Root;
  return '<section class="pcPanel"><div class="buttons">'+launch(g)+
    (b.Root?button('copy',g.id,b.SSD?'Создать ещё копию':'Копировать на SSD','btn'):'')+
    button('bind',g.id,b.Root?'Сменить EXE':'Выбрать папку и EXE','btn')+'</div>'+
    (b.Root?'<p><b>'+(b.OnSSD?'Копия на SSD':'Исходная игра')+'</b><code>'+esc(loc+'\\'+b.EXE)+'</code></p><div class="buttons">'+
      (b.SSD?button(b.OnSSD?'original':'ssd',g.id,b.OnSSD?'Запускать оригинал':'Запускать копию','see'):'')+
      (g.steam?button('steam',g.id,'Через Steam','see'):'')+button('unbind',g.id,'Отвязать','danger')+'</div>':
      '<p>Выбери папку одной игры и её EXE. После этого можно скопировать игру на SSD. Файлы вне папки, включая внешние сохранения и моды, останутся на месте.</p>')+
    steam+sources(g)+'</section>';
 }
 function setup(){
  $('pcBadge').innerHTML=native?'<span>Windows · 1.1</span>':projectLink();
  $('pcBadge').title=hint;
  if(!native)return;
  $('pcTask').addEventListener('keydown',e=>{if(e.key==='Escape')e.stopPropagation()});
  $('storage').title=hint;
  run('list','');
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
    if(event.end){state=event.state;return event.message}
    $('pcStep').textContent=event.step;
    if(event.total>0){
     $('pcBar').max=event.total;$('pcBar').value=event.n;
     $('pcDetail').textContent=Math.floor(100*event.n/event.total)+'% · '+size(event.n)+' из '+size(event.total);
    }else{$('pcBar').removeAttribute('value');$('pcDetail').textContent=event.n?size(event.n):''}
   }
   if(done)throw Error('Операция прервана. Проверь файлы на диске.');
  }
 }
 async function run(op,id,index=-1,url=''){
  if(!native||controller)return;
  const dlg=$('pcTask'),quiet=op==='list',source=$('pcSource')?.value||'';
  const ac=controller=new AbortController();
  if(!quiet){
   $('pcTitle').textContent=game(id)?.name||'Игровая полка';
   $('pcStep').textContent=['bind','copy','unpack','fetch'].includes(op)?'Выбери папку в окне Windows…':'Выполняю…';
   $('pcDetail').textContent='';$('pcBar').removeAttribute('value');$('pcBar').hidden=false;
   $('pcStop').textContent='Отменить';$('pcStop').hidden=!['copy','fetch','unpack','update'].includes(op);
   $('pcStop').onclick=()=>ac.abort();
   dlg.oncancel=e=>{e.preventDefault();if(!$('pcStop').hidden)ac.abort()};
   dlg.showModal();
  }
  let msg='',failed=false;
  try{
   msg=await requestPC({op,id,steam:game(id)?.steam||'',index,url},ac.signal);
   if(!['launch','steam','folder'].includes(op)){
    redraw();
    if($('view').open&&game(active())){
     const open=document.querySelector('#view .downloads')?.open;
     showGame(active());
     if(open||['fetch','update','unpack','forget'].includes(op)){
      const d=document.querySelector('#view .downloads');
      if(d){d.open=true;if(op!=='fetch')$('pcSource').value=source;d.scrollIntoView({block:'nearest'})}
     }
    }
   }
  }catch(e){failed=true;msg=ac.signal.aborted?'Остановка запрошена. Дождись завершения очистки временных файлов.':e.message}
  finally{
   controller=null;
   if(quiet){if(failed)toast(msg)}
   else if(failed||['copy','update','fetch','unpack'].includes(op)){
    $('pcStep').textContent=msg;$('pcDetail').textContent='';$('pcBar').hidden=true;
    $('pcStop').textContent='Закрыть';$('pcStop').hidden=false;
    $('pcStop').onclick=()=>dlg.close();dlg.oncancel=null;
   }else{dlg.close();if(!$('view').open&&msg)toast(msg)}
  }
 }
 document.addEventListener('change',e=>{if(e.target.id==='pcLinks'&&e.target.value){$('pcSource').value=e.target.value;e.target.value=''}});
 document.addEventListener('click',e=>{
  const b=e.target.closest('button[data-pc]');if(!native||!b)return;
  const {pc:op,gameId:id}=b.dataset,idx=Number(b.dataset.index??-1);
  if(!game(id))return;
  if(op==='unbind'||op==='forget'){
   confirmIt(op==='forget'?'Убрать загрузку?':'Отвязать игру?','Запись будет убрана с этого ПК. Файлы на диске останутся.','Продолжить',()=>run(op,id,idx));return;
  }
  if(op==='fetch'){
   const src=$('pcSource').value.trim();
   let u;try{u=new URL(src)}catch{}
   if(!u||u.protocol!=='https:'||u.username||u.password){$('pcSource').setCustomValidity('Вставь прямую HTTPS-ссылку на файл.');$('pcSource').reportValidity();$('pcSource').setCustomValidity('');return}
   confirmIt('Скачать с '+u.hostname+'?','Ссылка сохранится на этом ПК. Загружай файлы только у доверенных авторов. Программа не запустит их автоматически.','Выбрать папку',()=>run(op,id,idx,src));return;
  }
  run(op,id,idx);
 });
 return {setup,panel,launch,native,hint,installed:id=>!!slot(id).Root};
}
