// Moving records between hosts. A backup holds chats and, when asked for, the
// document index and Code Agent tasks; never keys or access settings. Before
// anything is written the file is checked and what it would add is shown.
// Only records with a new id are added, so what is here already stays as it is.
;(()=>{
const done=r=>new Promise((ok,no)=>{r.onsuccess=()=>ok(r.result);r.onerror=()=>no(r.error)})
let tasksDb
const tasks=mode=>{
 tasksDb||=(()=>{const r=indexedDB.open(scoped('qook-agent'),1);r.onupgradeneeded=()=>r.result.createObjectStore('tasks',{keyPath:'id'});return done(r)})()
 return tasksDb.then(db=>db.transaction('tasks',mode).objectStore('tasks'))
}
const kinds={
 chats:{name:()=>say('대화','Chats'),key:'id',open:async mode=>db.transaction('threads',mode).objectStore('threads'),
  valid:x=>typeof x.id==='string'&&Number.isFinite(x.time)&&['string','undefined'].includes(typeof x.name)&&Array.isArray(x.turns)&&x.turns.length>0&&x.turns.every(t=>typeof t?.question==='string'&&typeof t.answer==='string'&&typeof t.info==='string')},
 docs:{name:()=>say('문서 색인','Document index'),key:'name',open:mode=>docStore(mode,s=>s.count()).then(()=>docsDb).then(d=>d.transaction('docs',mode).objectStore('docs')),
  valid:x=>typeof x.name==='string'&&Array.isArray(x.chunks)&&x.chunks.every(c=>typeof c==='string'||typeof c?.text==='string')},
 tasks:{name:()=>say('Code Agent 작업','Code Agent tasks'),key:'id',open:tasks,
  valid:x=>typeof x.id==='string'&&typeof x.root==='string'&&Number.isFinite(x.time)&&typeof x.title==='string'&&Array.isArray(x.history)&&x.history.every(m=>typeof m?.content==='string')&&Array.isArray(x.notes)&&Array.isArray(x.entries)&&x.entries.every(entry)}
}
const text=v=>typeof v==='string',texts=v=>Array.isArray(v)&&v.every(text)
function entry(e){
 if(!e||typeof e!=='object')return false
 if(['user','say','plan'].includes(e.kind))return text(e.text)
 if(e.kind==='step')return text(e.title)&&text(e.detail)
 if(e.kind==='change')return text(e.path)&&text(e.before)&&text(e.after)
 if(e.kind==='command')return text(e.line)
 if(e.kind==='summary')return Array.isArray(e.files)&&e.files.every(f=>text(f?.path)&&text(f.before)&&text(f.after))&&texts(e.byCommand)&&text(e.verify)
 return e.kind==='batch'
}
// An approval or an undo belongs to the host that gave it, so neither comes along.
const inert=record=>({...record,entries:record.entries.map(e=>
 e.kind==='change'&&e.state==='saved'?{...e,state:'imported',raw:'',version:''}:e.state==='pending'?{...e,state:'skipped'}:e)})
const size=list=>new Blob([JSON.stringify(list)]).size
const readable=n=>n<1<<20?Math.ceil(n/1024)+' KiB':(n/(1<<20)).toFixed(1)+' MiB'

$('exportAll').onclick=async()=>{
 try{
  const chats=db?await done((await kinds.chats.open('readonly')).getAll()):[]
  const extra={}
  if($('backupDocs').checked)extra.docs=await done((await kinds.docs.open('readonly')).getAll())
  if($('backupTasks').checked)extra.tasks=await done((await kinds.tasks.open('readonly')).getAll())
  if(!chats.length&&!Object.values(extra).some(l=>l.length))return note(say('저장된 기록이 없습니다.','Nothing is saved yet.'))
  // Chats alone keep the shape older versions read.
  const body=Object.keys(extra).length?{kind:'qook-backup',host:data?.hostName||'',chats,...extra}:chats
  download('qook-backup-'+today()+'.json',JSON.stringify(body),'application/json')
 }catch{note(say('기록을 읽지 못해 백업하지 않았습니다.','Could not read the records, so no backup was made.'))}
}

$('importHistory').onchange=async e=>{
 const f=e.target.files[0];e.target.value='';if(!f||!db)return
 const box=$('importPlan');box.replaceChildren()
 let parts
 try{
  if(f.size>100<<20)throw Error(say('파일이 100 MiB를 넘습니다.','The file is larger than 100 MiB.'))
  const raw=JSON.parse(await f.text()),from=Array.isArray(raw)?{chats:raw}:raw?.kind==='qook-backup'?raw:null
  if(!from)throw Error()
  parts=[]
  for(const [key,kind] of Object.entries(kinds)){
   const list=from[key]??[]
   if(!Array.isArray(list)||!list.every(x=>x&&kind.valid(x))||new Set(list.map(x=>x[kind.key])).size!==list.length)throw Error()
   if(!list.length)continue
   const here=new Set(await done((await kind.open('readonly')).getAllKeys()))
   const fresh=list.filter(x=>!here.has(x[kind.key]))
   parts.push({key,kind,total:list.length,fresh:key==='tasks'?fresh.map(inert):fresh})
  }
  if(!parts.length)throw Error()
 }catch(err){return note(err.message&&err.name==='Error'?err.message:say('올바른 QOOK 대화 백업인지 확인하세요. 아무것도 바꾸지 않았습니다.','Check that this is a QOOK backup. Nothing was changed.'))}
 const free=await navigator.storage?.estimate?.().then(s=>s.quota-s.usage).catch(()=>null)
 const row=node('div','','row'),go=node('button',say('가져오기','Import'),'go'),stop=node('button',say('취소','Cancel'))
 const choices=parts.map(p=>{
  const label=node('label','','check'),check=node('input','');check.type='checkbox'
  // Document text and project records are taken only when chosen.
  check.checked=p.key==='chats';check.value=p.key
  label.append(check,' '+p.kind.name()+' · '+say('파일에 '+p.total+'건, 새로 추가 '+p.fresh.length+'건, 중복 '+(p.total-p.fresh.length)+'건, 약 ',p.total+' in file, '+p.fresh.length+' new, '+(p.total-p.fresh.length)+' already here, about ')+readable(size(p.fresh)))
  return label
 })
 go.type=stop.type='button';stop.onclick=()=>box.replaceChildren()
 go.onclick=async()=>{
  const chosen=parts.filter(p=>choices.some(c=>c.firstChild.checked&&c.firstChild.value===p.key))
  box.replaceChildren()
  const added=[]
  try{
   for(const p of chosen){
    const s=await p.kind.open('readwrite'),finished=new Promise((ok,no)=>{s.transaction.oncomplete=ok;s.transaction.onabort=no})
    for(const x of p.fresh)s.add(x)
    await finished;added.push(p.kind.name()+' '+p.fresh.length)
   }
   note(say('가져왔습니다: ','Imported: ')+(added.join(', ')||'0')+say('. 기존 기록은 유지했습니다.','. Existing records were kept.'))
  }catch{note(say('저장하지 못한 항목이 있습니다. 가져온 것: ','Some could not be saved. Imported: ')+(added.join(', ')||say('없음','none'))+say('. 기존 기록은 그대로입니다.','. Existing records are unchanged.'))}
  await listHistory();await listDocs();dispatchEvent(new Event('qook-imported'))
 }
 row.append(go,stop)
 box.replaceChildren(node('strong',say('가져올 곳: ','Into: ')+(data?.hostName||say('이 호스트','this host'))),...choices,
  ...free==null?[]:[node('small',say('남은 브라우저 저장 공간 약 ','About ')+readable(free)+say('',' of browser storage left'))],row)
}
})()
