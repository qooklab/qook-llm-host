// Quality runs and their records. The host asks and grades; this screen edits the
// question sets, starts runs and puts two records side by side. It never ranks.
;(()=>{
if(isRemote)return $('lab').remove()
const tell=s=>$('evalNote').textContent=s
let sets=[],results=[],picked=[],timer=null,running=false,watched=false
async function call(body){
 const r=await fetch('/api/eval',{method:'POST',headers:{'Content-Type':'application/json','X-Qook':sessionToken},body:JSON.stringify(body)})
 if(!r.ok)throw Error((await r.text()).trim()||'HTTP '+r.status)
 return r.json()
}
// "question => answer". A number is compared as a number, ~text must appear in
// the reply, and a line without => is judged by the user.
function parseItems(text){
 return text.split('\n').map(l=>l.trim()).filter(Boolean).map(line=>{
  const at=line.lastIndexOf('=>')
  if(at<0)return {question:line,expected:'',kind:'free'}
  const question=line.slice(0,at).trim(),answer=line.slice(at+2).trim()
  if(answer.startsWith('~'))return {question,expected:answer.slice(1).trim(),kind:'contains'}
  return {question,expected:answer,kind:/^-?\d+(,\d{3})*(\.\d+)?$/.test(answer)?'number':'exact'}
 })
}
const itemLine=i=>i.kind==='free'?i.question:i.question+' => '+(i.kind==='contains'?'~':'')+i.expected
const verdicts=()=>({correct:say('정답','correct'),wrong:say('오답','wrong'),format:say('형식 오류','format error'),failed:say('실행 실패','failed'),free:say('자유 답변','free answer')})
const count=(r,v)=>r.answers.filter(a=>a.verdict===v).length
const graded=r=>r.answers.filter(a=>a.verdict!=='free').length
const score=r=>count(r,'correct')+' / '+graded(r)
const formKept=r=>{const f=r.answers.filter(a=>a.format!=null);return f.length?f.filter(a=>a.format).length+' / '+f.length:'-'}
const number=(v,d=1)=>v?v.toFixed(d):say('측정 불가','n/a')
const owner=r=>r.imported?say('가져옴: ','Imported: ')+(r.hostName||r.host):r.hostName||say('이 호스트','this host')
function choose(select,values,keep){
 const was=keep??select.value
 select.replaceChildren(...values.map(([v,t])=>new Option(t,v)))
 if(values.some(([v])=>String(v)===String(was)))select.value=was
}
function choices(){
 const models=data?.models||[],box=$('evalModel')
 if(box.options.length!==models.length)choose(box,models.map(m=>[m,m]),box.value||data?.config.Model)
 if(!$('evalContext').options.length)choose($('evalContext'),[...$('ctx').options].map(o=>[o.value,o.text]),data?.config.Context)
}
function showSets(keep){
 choose($('evalSet'),[['',say('새 문제 세트','New set')],...sets.map(s=>[s.name,s.name])],keep)
}
$('evalSet').onchange=()=>{
 const s=sets.find(s=>s.name===$('evalSet').value)
 $('evalName').value=s?.name||'';$('evalItems').value=s?s.items.map(itemLine).join('\n'):''
}
function records(){
 picked=picked.filter(id=>results.some(r=>r.id===id))
 $('evalExport').hidden=!results.length
 $('evalList').replaceChildren(...[...results].reverse().map(r=>{
  const row=node('div','','row evalRecord'),label=node('label','','check'),box=node('input')
  box.type='checkbox';box.checked=picked.includes(r.id)
  box.onchange=()=>{picked=box.checked?[...picked,r.id].slice(-2):picked.filter(id=>id!==r.id);records();compare()}
  label.append(box,node('span',[r.when,owner(r),r.model,'ctx '+r.context,'T '+r.temperature,r.setName+' @'+r.setVersion,r.error||say('정답 ','correct ')+score(r)].join(' · ')))
  const again=node('button',say('같은 조건으로','Same conditions')),drop=node('button',say('삭제','Delete'))
  again.type=drop.type='button';again.dataset.act='again';drop.dataset.act='drop'
  // What came from elsewhere is only looked at.
  again.disabled=!!r.imported;again.onclick=()=>fill(r)
  drop.onclick=async()=>{if(!confirm(say('이 실험 기록을 삭제할까요?','Delete this record?')))return;try{show(await call({Action:'delete',ID:r.id}))}catch(e){tell(e.message)}}
  row.append(label,again,drop);return row
 }))
 if(!results.length)$('evalList').replaceChildren(node('p',say('아직 실험 기록이 없습니다.','No records yet.')))
}
function fill(r){
 if(!data.models.includes(r.model))return tell(say('이 모델이 설치돼 있지 않습니다: ','This model is not installed: ')+r.model)
 $('evalModel').value=r.model;$('evalContext').value=r.context;$('evalTemp').value=r.temperature;$('evalRuns').value=r.runs
 $('evalName').value=r.setName;$('evalItems').value=r.items.map(itemLine).join('\n')
 showSets(sets.some(s=>s.name===r.setName)?r.setName:'')
 tell(say('그때의 조건을 채웠습니다. 바꿀 항목 하나만 고치고 평가를 시작하세요.','Filled in. Change one thing only, then start.'))
}
const conditions=()=>[['model',say('모델','Model')],['modelSha256',say('모델 파일 SHA256','Model file SHA256')],['quant',say('양자화','Quantization')],['engine',say('엔진','Engine')],['device',say('장치','Device')],['context',say('문맥 길이','Context')],['temperature','Temperature'],['setVersion',say('문제 세트 버전','Set version')],['runs',say('반복','Runs')],['host',say('호스트','Host')]]
function table(rows){
 const t=node('table')
 for(const [i,cells] of rows.entries()){const tr=node('tr');tr.append(...cells.map(c=>node(i?'td':'th',c)));t.append(tr)}
 return t
}
function answers(r,onlyWrong){
 const box=node('div')
 r.answers.forEach((a,i)=>{
  if(onlyWrong?['correct','free'].includes(a.verdict):a.verdict!=='free')return
  const one=node('div','','evalAnswer')
  one.append(node('small',owner(r)+' · '+r.model+' · '+(r.runs>1?say((a.run+1)+'회차 · ','run '+(a.run+1)+' · '):'')+verdicts()[a.verdict]),node('strong',r.items[a.item].question))
  if(a.verdict!=='free')one.append(node('small',say('정답: ','Expected: ')+r.items[a.item].expected))
  one.append(node('pre',a.text||say('(빈 답)','(empty)')))
  if(a.verdict==='free'&&!r.imported)for(const [v,t] of [['good',say('마음에 듦','I prefer this')],['bad',say('별로','Not good')]]){
   const b=node('button',t);b.type='button';b.setAttribute('aria-pressed',String(a.prefer===v))
   b.onclick=async()=>{try{show(await call({Action:'prefer',ID:r.id,Answer:i,Value:a.prefer===v?'':v}))}catch(e){tell(e.message)}}
   one.append(b)
  }
  box.append(one)
 })
 return box
}
function compare(){
 const two=picked.map(id=>results.find(r=>r.id===id)),out=$('evalCompare')
 if(!two.length)return out.replaceChildren()
 const parts=[]
 if(two.length===2){
  const differ=conditions().filter(([k])=>String(two[0][k]??'')!==String(two[1][k]??''))
  const short=v=>String(v??'').length>20?String(v).slice(0,16)+'…':String(v||'-')
  parts.push(node('h4',differ.length?say('다른 조건 ','Conditions that differ: ')+differ.length+say('개',''):say('조건이 같습니다','Same conditions')))
  if(differ.length)parts.push(table([[say('조건','Condition'),'A','B'],...differ.map(([k,name])=>[name,short(two[0][k]),short(two[1][k])])]))
  // A file and its hash and quantization change together with the model.
  if(differ.filter(([k])=>!['modelSha256','quant','host','device'].includes(k)).length>1)parts.push(node('p',say('여러 조건이 달라 차이의 원인을 하나로 볼 수 없습니다.','Several conditions differ, so the difference has no single cause.'),'meta'))
 }
 const rows=[[say('항목','Measure'),...two.map((r,i)=>two.length>1?'AB'[i]:say('값','Value'))]]
 for(const [name,f] of [[say('정답 수','Correct'),score],[say('형식을 지킨 답','Answer only'),formKept],[say('형식 오류','Format errors'),r=>count(r,'format')],[say('실행 실패','Failed'),r=>count(r,'failed')],
  [say('첫 토큰 ms (중앙값)','First token ms (median)'),r=>number(r.firstTokenMs,0)],[say('생성 tok/s (중앙값)','Output tok/s (median)'),r=>number(r.outputPerSecond)],[say('불러오기 초','Load s'),r=>number(r.loadSeconds)],[say('장치 VRAM MiB','Device VRAM MiB'),r=>r.vramMiB?String(r.vramMiB):say('측정 불가','n/a')]])
  rows.push([name,...two.map(f)])
 parts.push(table(rows))
 const wrong=node('details'),free=node('details')
 wrong.append(node('summary',say('오답 원문','Wrong answers')),...two.map(r=>answers(r,true)))
 free.append(node('summary',say('자유 답변','Free answers')),...two.map(r=>answers(r,false)))
 free.open=out.querySelector('details.free')?.open??false;free.className='free'
 parts.push(wrong,free);out.replaceChildren(...parts)
}
function show(s){
 sets=s.sets;results=s.results;running=s.running
 $('evalRun').textContent=running?say('평가 중단','Stop'):say('평가 시작','Evaluate')
 if(running)tell(say('평가 중… ','Evaluating… ')+(s.done+1)+' / '+s.total+' · '+s.step)
 else if(watched){tell(say('평가를 마쳤거나 중단했습니다.','Finished or stopped.'));sync()}
 watched=running
 choices();showSets();records();compare()
 clearTimeout(timer)
 if(running)timer=setTimeout(()=>refresh().catch(e=>tell(e.message)),1000)
}
const refresh=async()=>show(await call({Action:'status'}))
$('evalRun').onclick=async()=>{
 try{
  if(running)return show(await call({Action:'cancel'}))
  const Items=parseItems($('evalItems').value),SetName=$('evalName').value.trim()||say('이름 없음','Unnamed')
  const Run={Model:$('evalModel').value,Context:+$('evalContext').value,Temperature:+$('evalTemp').value,Runs:+$('evalRuns').value,SetName,Items}
  if(!Items.length)return tell(say('문항을 적어 주세요.','Write at least one question.'))
  if(!confirm(say('평가하는 동안에는 채팅을 쓸 수 없습니다. 끝나거나 중단하면 지금 모델로 돌아옵니다. 시작할까요?','Chat is unavailable while evaluating. The current model comes back when it ends or stops. Start?')+'\n\n'+Run.Model+' · ctx '+Run.Context+' · T '+Run.Temperature+' · '+Items.length+say('문항 × ',' questions × ')+Run.Runs+say('회','')))return
  show(await call({Action:'run',Run}));await sync()
 }catch(e){tell(e.message)}
}
$('evalSave').onclick=async()=>{
 const name=$('evalName').value.trim()
 try{show(await call({Action:'saveSet',Set:{name,items:parseItems($('evalItems').value)}}));showSets(name);tell(say('문제 세트를 저장했습니다.','Set saved.'))}catch(e){tell(e.message)}
}
$('evalDrop').onclick=async()=>{
 const name=$('evalSet').value
 if(!name||!confirm(say('이 문제 세트를 삭제할까요? 실험 기록은 남습니다.','Delete this set? Records are kept.')))return
 try{show(await call({Action:'deleteSet',Set:{name}}));$('evalName').value=$('evalItems').value=''}catch(e){tell(e.message)}
}
$('evalExport').onclick=()=>download('qook-experiments-'+today()+'.json',JSON.stringify({kind:'qook-experiments',results},null,1),'application/json')
$('evalImport').onchange=async e=>{
 const f=e.target.files[0];e.target.value='';if(!f)return
 try{
  if(f.size>3<<20)throw Error(say('파일이 너무 큽니다.','The file is too large.'))
  let b;try{b=JSON.parse(await f.text())}catch{}
  if(b?.kind!=='qook-experiments'||!Array.isArray(b.results))throw Error(say('QOOK 실험 결과 파일이 아닙니다.','Not a QOOK experiment file.'))
  const s=await call({Action:'import',Experiments:b.results});show(s);tell(s.added+say('건을 가져왔습니다. 보기와 비교에만 씁니다.',' records imported, for viewing only.'))
 }catch(e){tell(e.message)}
}
$('evalBox').ontoggle=()=>{if($('evalBox').open)refresh().catch(e=>tell(e.message))}
$('lang').addEventListener('click',()=>{if($('evalBox').open)refresh().catch(()=>{})})
})()
