'use strict';
// This scope can share an origin with another site. Only handle our bundled files.
const root=new URL('./',self.location.href);
const namespace='game-shelf:'+root.pathname+':';
const cacheKey=namespace+'v1.1.0';
const files=['./','index.html','app.js','pc.js','style.css','catalog.js','art.js','workshop.js','icon.svg','manifest.webmanifest'].map(path=>new URL(path,root).href);
self.addEventListener('install',e=>e.waitUntil((async()=>{
 const c=await caches.open(cacheKey);
 await c.addAll(files.map(u=>new Request(u,{cache:'reload'})));
 await self.skipWaiting();
})()));
self.addEventListener('activate',e=>e.waitUntil((async()=>{
 for(const key of await caches.keys())if(key.startsWith(namespace)&&key!==cacheKey)await caches.delete(key);
 await self.clients.claim();
})()));
self.addEventListener('fetch',e=>{
 const u=new URL(e.request.url);u.search='';u.hash='';
 if(e.request.method!=='GET'||!files.includes(u.href))return;
 e.respondWith(caches.open(cacheKey).then(async c=>(await c.match(u.href))||fetch(e.request)));
});
