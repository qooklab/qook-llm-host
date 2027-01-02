// The indexed documents: which of them this chat may use, what indexing again
// would change, and whether the word search finds the passage a question needs.
const allDocs=()=>docStore('readonly',s=>s.getAll()).catch(()=>[])
// docSkip (chat.js) holds the files left out of this chat, so that a new
// document is used without being chosen.
const inScope=docs=>docs.filter(d=>!docSkip.has(d.name))
const folderOf=name=>name.includes('/')?name.slice(0,name.indexOf('/')):''

function scopeBox(names,label){
 const box=node('input','');box.type='checkbox'
 const on=names.filter(n=>!docSkip.has(n)).length
 box.checked=on===names.length;box.indeterminate=on>0&&on<names.length
 box.setAttribute('aria-label',say('이 대화에서 사용: ','Use in this chat: ')+label)
 box.onchange=async()=>{
  for(const n of names)box.checked?docSkip.delete(n):docSkip.add(n)
  await persist();await listDocs()
 }
 return box
}
function docRow(d){
 const row=node('div','','row'),drop=node('button','×')
 drop.type='button';drop.setAttribute('aria-label',say('문서 삭제','Remove document'))
 drop.onclick=async()=>{await docStore('readwrite',s=>s.delete(d.name));docSkip.delete(d.name);listDocs()}
 row.append(scopeBox([d.name],d.name),node('small',d.name+' · '+d.chunks.length),drop);return row
}
async function listDocs(){
 const docs=await allDocs(),folders=new Map()
 for(const d of docs){const f=folderOf(d.name);if(f)folders.set(f,[...folders.get(f)||[],d])}
 const open=new Set([...$('docList').querySelectorAll('details[open]')].map(x=>x.dataset.folder))
 const parts=[...folders].map(([folder,list])=>{
  const row=node('div','','row'),more=node('details','')
  more.dataset.folder=folder;more.open=open.has(folder)
  more.append(node('summary',folder+'/ · '+list.length+say('개',' files')),...list.map(docRow))
  row.append(scopeBox(list.map(d=>d.name),folder+'/'),more);return row
 })
 const used=inScope(docs).length
 $('docList').replaceChildren(...docs.length?[node('small',say('이 대화에서 '+docs.length+'개 중 '+used+'개 사용','This chat uses '+used+' of '+docs.length))]:[],...parts,...docs.filter(d=>!folderOf(d.name)).map(docRow))
 $('docClear').hidden=docs.length<2
}

// Only new and changed files are read again, so adding a folder twice is cheap.
// When something indexed would change or is gone, it is listed first.
async function addDocs(files){
 const known=new Map((await allDocs()).map(d=>[d.name,d]))
 const picked=files.map(f=>({f,name:f.webkitRelativePath||f.name}))
 const fresh=picked.filter(x=>!known.has(x.name))
 const changed=picked.filter(x=>{const old=known.get(x.name);return old&&(old.size!==x.f.size||old.modified!==x.f.lastModified)})
 const here=new Set(picked.map(x=>x.name)),roots=new Set(picked.map(x=>folderOf(x.f.webkitRelativePath||'')).filter(Boolean))
 const missing=[...known.keys()].filter(n=>roots.has(folderOf(n))&&!here.has(n))
 let remove=false
 if(changed.length||missing.length){
  const answer=await askIndex(fresh.map(x=>x.name),changed.map(x=>x.name),missing)
  if(!answer)return $('docStatus').textContent=say('색인하지 않았습니다.','Nothing was indexed.')
  remove=answer.remove
 }
 const todo=[...fresh,...changed],failed=[]
 let added=0
 for(const [i,{f,name}] of todo.entries()){
  $('docStatus').textContent=say('색인 중… ','Indexing… ')+(i+1)+' / '+todo.length
  try{
   const list=await pieces(f)
   await docStore('readwrite',s=>s.put({name,size:f.size,modified:f.lastModified,chunks:list}));added++
  }catch(e){failed.push(name+(e.message?' ('+e.message+')':''))}
 }
 if(remove)for(const name of missing)await docStore('readwrite',s=>s.delete(name))
 const same=files.length-todo.length
 $('docStatus').textContent=say('색인 '+added+'개 · 그대로 '+same+'개','Indexed '+added+' · unchanged '+same)+(remove?say(' · 삭제 '+missing.length+'개',' · removed '+missing.length):'')+(failed.length?say(' · 읽지 못함: ',' · could not read: ')+failed.slice(0,5).join(', ')+(failed.length>5?' +'+(failed.length-5):''):'')
 listDocs()
}
function askIndex(added,changed,missing){
 return new Promise(done=>{
  const box=$('docPlan'),row=node('div','','row'),go=node('button',say('색인','Index'),'go'),stop=node('button',say('취소','Cancel'))
  const list=(title,names)=>names.length?[node('strong',title+' '+names.length),node('pre',names.slice(0,30).join('\n')+(names.length>30?'\n… +'+(names.length-30):''))]:[]
  const label=node('label','','check'),remove=node('input','');remove.type='checkbox'
  label.append(remove,' '+say('없어진 파일은 색인에서 삭제','Remove missing files from the index'))
  const answer=v=>{box.replaceChildren();done(v)}
  go.type=stop.type='button';go.onclick=()=>answer({remove:remove.checked});stop.onclick=()=>answer(null)
  row.append(go,stop)
  box.replaceChildren(...list(say('추가','New'),added),...list(say('변경','Changed'),changed),...list(say('누락','Missing'),missing),...missing.length?[label]:[],row)
 })
}

// One case per line: "question | words the right passage contains". The score is
// how many questions have those words in the four passages that would be sent.
const findKey=()=>scoped('qook-find-evals')
const findRecords=()=>{try{return JSON.parse(localStorage.getItem(findKey()))||[]}catch{return []}}
function showFinds(detail){
 const lines=findRecords().slice(-5).reverse().map(r=>new Date(r.time).toLocaleString(english?'en-US':'ko-KR')+'  '+r.hits+' / '+r.total+say('  문서 '+r.docs+'개','  '+r.docs+' documents'))
 $('findResult').textContent=[...detail||[],...lines].join('\n')
}
$('findRun').onclick=async()=>{
 const cases=$('findCases').value.split('\n').map(l=>l.split('|').map(x=>x.trim())).filter(c=>c[0]&&c[1]).slice(0,100)
 if(!cases.length)return $('findResult').textContent=say('한 줄에 "질문 | 정답 구절"로 적으세요.','Write "question | expected words", one per line.')
 const docs=inScope(await allDocs()),plain=t=>t.replace(/\s+/g,' ').toLowerCase()
 if(!docs.length)return $('findResult').textContent=say('이 대화에서 쓸 문서가 없습니다.','This chat has no document to search.')
 const detail=cases.map(([q,want])=>{
  const at=rank(docs,q).findIndex(h=>plain(h.text).includes(plain(want)))
  return (at<0?say('못 찾음','Missed'):say((at+1)+'번째','Rank '+(at+1)))+' · '+q
 })
 const hits=detail.filter(l=>!l.startsWith(say('못 찾음','Missed'))).length
 try{localStorage.setItem(findKey(),JSON.stringify([...findRecords(),{time:Date.now(),docs:docs.length,hits,total:cases.length,cases}].slice(-20)))}catch{}
 showFinds([...detail,''])
}
$('findCases').value=findRecords().at(-1)?.cases.map(c=>c.join(' | ')).join('\n')||''
showFinds()
listDocs()
