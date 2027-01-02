// A PC and a tunnelled server answer at the same address, so this browser keeps
// their records under separate names. Records made before that keep their old
// names and belong to the host the user says they belong to. Nothing is moved
// away or deleted.
const legacyDBs={'qook-local':['threads','id'],'qook-docs':['docs','name'],'qook-agent':['tasks','id']}
const legacyOwner=()=>{try{return localStorage.getItem('qook-legacy-owner')}catch{return null}}
// A phone on the network already has its own address for each host.
const ownsLegacy=isRemote||legacyOwner()===hostId
const scoped=name=>ownsLegacy?name:name+'@'+hostId

;(async()=>{
if(isRemote||legacyOwner())return
try{if(localStorage.getItem('qook-legacy-no:'+hostId))return}catch{return}
const done=r=>new Promise((ok,no)=>{r.onsuccess=()=>ok(r.result);r.onerror=()=>no(r.error)})
const open=name=>{
 const [store,key]=legacyDBs[name.split('@')[0]],r=indexedDB.open(name,1)
 r.onupgradeneeded=()=>r.result.createObjectStore(store,{keyPath:key})
 return done(r).then(db=>({db,store,key}))
}
const there=(await indexedDB.databases()).map(d=>d.name),counts={}
for(const name of Object.keys(legacyDBs)){
 if(!there.includes(name))continue
 const {db,store}=await open(name);counts[name]=await done(db.transaction(store).objectStore(store).count());db.close()
}
if(!Object.values(counts).some(n=>n)&&!localStorage.getItem('qook-folders'))return
const box=$('legacy')
$('legacyText').textContent=say('이 브라우저에 전에 저장한 기록이 있습니다 (대화 ','This browser has earlier records (chats ')+(counts['qook-local']||0)
 +say(', 문서 ',', documents ')+(counts['qook-docs']||0)+say(', 작업 ',', tasks ')+(counts['qook-agent']||0)
 +say('). 지금 접속한 호스트의 기록인가요?','). Do they belong to the host you are on now?')
box.hidden=false
$('legacyNo').onclick=()=>{localStorage.setItem('qook-legacy-no:'+hostId,'1');box.hidden=true}
$('legacyYes').onclick=async()=>{
 try{
  // Bring along anything recorded here before the choice was made.
  for(const name of Object.keys(legacyDBs)){
   if(!there.includes(name+'@'+hostId)&&!(await indexedDB.databases()).some(d=>d.name===name+'@'+hostId))continue
   const from=await open(name+'@'+hostId),all=await done(from.db.transaction(from.store).objectStore(from.store).getAll());from.db.close()
   const to=await open(name),tx=to.db.transaction(to.store,'readwrite'),store=tx.objectStore(to.store)
   const finished=new Promise((ok,no)=>{tx.oncomplete=ok;tx.onabort=no})
   for(const item of all){const r=store.getKey(item[to.key]);r.onsuccess=()=>{if(r.result===undefined)store.put(item)}}
   await finished;to.db.close()
  }
  for(const k of ['recent','qook-folders']){const v=localStorage.getItem(k+'@'+hostId);if(v!==null&&localStorage.getItem(k)===null)localStorage.setItem(k,v)}
  localStorage.setItem('qook-legacy-owner',hostId)
  location.reload()
 }catch{$('legacyText').textContent=say('기록을 가져오지 못했습니다. 기존 기록은 그대로 있습니다.','Could not take over the records. They are unchanged.')}
}
})()
