// Local history. Content is never inserted as HTML.
let db, thread=crypto.randomUUID(), records=[], turns=[], lastQuestion='', saving=true
function request(r){return new Promise((ok,no)=>{r.onsuccess=()=>ok(r.result);r.onerror=()=>no(r.error)})}
async function openHistory(){
 try{
  const r=indexedDB.open(scoped('qook-local'),1)
  r.onupgradeneeded=()=>r.result.createObjectStore('threads',{keyPath:'id'})
  db=await request(r)
  saving=localStorage.getItem('save')!=='off'
  $('remember').checked=saving
  await listHistory()
  const recent=localStorage.getItem(scoped('recent'))
  if(saving&&recent&&records.some(x=>x.id===recent))restore(recent)
 }catch{saving=false;$('remember').checked=false;note('브라우저 저장소를 사용할 수 없습니다. 현재 창에서만 유지됩니다.')}
}
function store(mode='readonly'){return db.transaction('threads',mode).objectStore('threads')}
function historyList(){
 $('num').textContent=records.length+'개'
 $('search').hidden=!records.length
 const list=$('items')
 list.replaceChildren()
 for(const x of records){
  const title=chatName(x)
  if(!title.toLowerCase().includes($('search').value.trim().toLowerCase()))continue
  const b=node('button','')
  b.setAttribute('aria-current',String(thread===x.id))
  b.append(node('span',title),node('small',new Date(x.time).toLocaleDateString('ko-KR')))
  b.onclick=()=>{if(!$('threads').disabled)restore(x.id)}
  const row=node('div','','chatRow'),edit=node('button','✎','rename')
  edit.title=tr('이름 변경');edit.setAttribute('aria-label',edit.title);edit.onclick=()=>renameChat(x.id)
  row.append(b,edit);list.append(row)
 }
 if(!list.childElementCount)list.append(node('p',records.length?'검색 결과가 없습니다.':'아직 저장된 대화가 없습니다. 자동 저장을 켜면 답변을 받을 때 저장됩니다.'))
}
$('search').oninput=historyList
async function listHistory(){
 if(!db)return
 records=(await request(store().getAll())).sort((a,b)=>b.time-a.time)
 $('threads').replaceChildren(new Option('대화 기록 · '+records.length,''),
  ...records.map(x=>new Option(new Date(x.time).toLocaleDateString('ko-KR')+' · '+chatName(x).slice(0,26),x.id)))
 $('threads').value=records.some(x=>x.id===thread)?thread:'';historyList()
}
async function persist(){
 if(!db||!saving||!turns.length)return
 try{
  // A rename is kept: read it in the same transaction that rewrites the record.
  const s=store('readwrite'),record={id:thread,time:Date.now(),turns,docSkip:[...docSkip]},old=s.get(thread)
  await new Promise((ok,no)=>{old.onsuccess=()=>{s.put({...record,name:old.result?.name})};s.transaction.oncomplete=ok;s.transaction.onabort=no})
  localStorage.setItem(scoped('recent'),thread);await listHistory()
 }catch{note('저장 공간 부족 또는 브라우저 제한으로 대화를 저장하지 못했습니다.')}
}
const chatName=x=>x.name||x.turns[0].question
async function renameChat(id){
 const record=records.find(x=>x.id===id)
 if(!db||!record)return note('저장된 대화만 이름을 바꿀 수 있습니다.')
 const name=prompt(tr('새 이름 (비우면 처음 이름으로 돌아갑니다)'),chatName(record))
 if(name===null)return
 const s=store('readwrite'),old=s.get(id)
 await new Promise((ok,no)=>{old.onsuccess=()=>{if(old.result)s.put({...old.result,name:name.trim().slice(0,80)})};s.transaction.oncomplete=ok;s.transaction.onabort=no})
 await listHistory()
}
$('rename').onclick=()=>renameChat(thread)
// Small models answer old questions again when given the whole conversation, so
// only a short window is sent, and nothing from before a topic break.
const recentTurns=4
// What the user took out of the next question in the preview.
const newSkip=()=>({turns:new Set(),passages:new Set(),rules:false,earlier:false,images:false})
let skip=newSkip()
// Documents this chat leaves out (docs.js).
let docSkip=new Set()
// Set for the one send the user chose to wait in line for.
let waitNext=false,waitId='',waitBubble=null
function showWaiting(d){
 const at=waitId&&waitBubble?(d.queue||[]).indexOf(waitId):-1
 if(at>=0)waitBubble.textContent=say('순서를 기다리는 중 · '+(at+1)+'번째. 중지를 누르면 취소합니다.','Waiting · number '+(at+1)+' in line. Stop cancels.')
}
function busyGate(e,previous,text){
 const card=node('div','','msg gate card'),row=node('div','','row')
 card.append(node('strong',tr(e.message)),node('small',e.retryable?say('잠시 뒤에 다시 보낼 수 있습니다.','You can try again shortly.'):say('지금은 다시 보내도 같습니다.','Trying again will not help now.')))
 if(e.retryable)row.append(actButton(say('순서 기다려 보내기','Wait in line'),()=>{waitNext=true;retry(previous,text)}),actButton(say('지금 다시 보내기','Send again'),()=>retry(previous,text)))
 card.append(row);follow($('chat'),()=>$('chat').append(card))
}
// The message list for a question: used both to send it and to preview it.
async function compose(question,left){
 const messages=buildChat(turns,question,english,left.turns),used=messages.used
 const sources=await prepare(messages,question,left)
 const earlier=pref('recall')==='on'?earlierAsks(turns,recentTurns,300):''
 if(earlier&&!left.earlier){const last=messages.at(-1);last.content=(english?'[Earlier in this chat I said the following; use it if the question needs it]':'[이 대화 앞부분에서 내가 한 말. 질문에 필요하면 이 내용으로 답하세요]')+'\n'+earlier+'\n\n'+last.content}
 messages.used=used
 return {messages,sources,earlier}
}
function buildChat(turns,text,english,left){
 const messages=[],used=[]
 // Follow-up questions need the picture again; only the latest one is sent.
 let pictured=false
 for(let i=turns.length-1;i>=0&&turns.length-i<=recentTurns&&!turns[i].cut;i--){
  // An answer cut off by the output limit is sent only when asked for.
  if(turns[i].partial&&!turns[i].keep||left?.has(turns[i]))continue
  used.unshift(turns[i])
  // The latest answer stays whole for "fix that code"; older ones are shortened.
  const answer=turns[i].answer,short=i===turns.length-1||answer.length<=1500?answer:answer.slice(0,1500)+' …'
  const images=pictured?undefined:turns[i].images;pictured||=!!images
  messages.unshift({role:'user',content:turns[i].question,...images&&{images}},{role:'assistant',content:short})
 }
 const focus=english?'(Answer only this message. Use the earlier conversation only if it follows on from it.)':'(이번 질문에만 답해 주세요. 앞 대화는 이 질문이 이어서 물을 때만 참고하고, 이전 질문에 다시 답하지 마세요.)'
 messages.push({role:'user',content:messages.length?text+'\n\n'+focus:text})
 messages.used=used
 return messages
}
function topicBreak(){$('chat').append(node('div','여기부터 새 주제 · 위 대화는 모델에 보내지 않습니다','msg cut'))}
function syncTopic(){
 $('topic').hidden=!turns.length
 $('topic').setAttribute('aria-pressed',String(!!turns.at(-1)?.cut))
}
$('topic').onclick=async()=>{
 const last=turns.at(-1);if(!last||active)return
 last.cut=!last.cut
 if(last.cut)topicBreak();else $('chat').querySelector('.cut:last-child')?.remove()
 syncTopic();scrollDown();$('q').focus();await persist()
}
// A bar of what fills the context. The total is what the engine counted; the
// split between the parts is estimated from their text.
function drawContext(box,parts,total,limit,extra){
 let at=0
 const shown=parts.filter(p=>p[1]>0)
 const stops=shown.map(([,n,color])=>{const from=at;at+=100*n/limit;return color+' '+from+'% '+at+'%'})
 box.firstElementChild.style.background='linear-gradient(90deg,'+[...stops,'var(--line) '+at+'%'].join(',')+')'
 box.lastElementChild.textContent=(english?'Context ':'문맥 ')+total.toLocaleString()+' / '+limit.toLocaleString()+' · '+shown.map(p=>p[0]+' '+p[1].toLocaleString()).join(' · ')+(extra||'')
 box.hidden=false
}
function chatContext(c){
 if(!c)return $('chatContext').hidden=true
 const names=english?{rules:'instructions',docs:'documents',history:'history',question:'question',images:'images',results:'tool results',tools:'tools'}:{rules:'지침',docs:'문서',history:'이전 대화',question:'이번 질문',images:'그림',results:'도구 결과',tools:'도구 설명'}
 const colors={rules:'#6f4bc4',docs:'#3772d6',history:'#219483',question:'#b96a12',images:'#b8437a',results:'#8a8f2a',tools:'#7a7a7a'}
 // Share what is left after the measured tool descriptions.
 const estimated=Object.entries(c.parts),sum=estimated.reduce((s,p)=>s+p[1],0)||1,room=Math.max(0,c.total-c.tools)
 const parts=estimated.map(([k,n])=>[names[k],Math.round(room*n/sum),colors[k]])
 parts.push([names.tools,c.tools,colors.tools])
 drawContext($('chatContext'),parts,c.total,c.limit,(c.dropped?(english?' · '+c.dropped+' old exchanges left out':' · 오래된 대화 '+c.dropped+'개 제외'):'')+(english?' · total as reported by the engine':' · 합계는 엔진 보고값'))
}
// The parts of one request, for the bar.
function contextParts(messages,res,sources){
 const kept=messages.slice(2*res.dropped),last=kept.at(-1),sum=list=>list.reduce((n,x)=>n+tokens(x),0)
 const rules=tokens(sources.rules||''),docs=tokens(sources.docs||''),results=sum(res.used)
 return {total:res.usage.prompt_tokens,limit:data.config.Context,tools:res.toolTokens,dropped:res.dropped,
  parts:{rules,docs,history:sum(kept.slice(0,-1).map(m=>m.content)),question:Math.max(1,tokens(last.content)-rules-docs),images:kept.reduce((n,m)=>n+(m.images?.length||0),0)*300,results}}
}
function metrics(){
 chatContext(turns.at(-1)?.context)
 const sum=turns.reduce((s,t)=>s+(t.usage?.total_tokens||0),0)
 const u=turns.at(-1)?.usage
 $('total').textContent='대화 누적 '+sum.toLocaleString()+' 토큰'+(u?' · 직전 입력 '+u.prompt_tokens+' / 출력 '+u.completion_tokens:'')
}
function blank(){
 turns=[];thread=crypto.randomUUID();skip=newSkip();docSkip=new Set();listDocs()
 $('threads').value='';historyList();$('chat').querySelectorAll('.msg').forEach(x=>x.remove())
 $('intro').hidden=false;$('q').value='';metrics();note('');syncTopic()
 try{localStorage.removeItem(scoped('recent'))}catch{}
}
function restore(id){
 const record=records.find(x=>x.id===id);if(!record||active)return
 blank();thread=id;turns=record.turns;docSkip=new Set(record.docSkip);listDocs();$('threads').value=id;historyList();$('intro').hidden=true
 redraw();syncTopic()
 if(saving)localStorage.setItem(scoped('recent'),thread)
 metrics();tabs[0].click();scrollDown()
}
$('threads').onchange=e=>{if(e.target.value)restore(e.target.value);else blank()}
$('forget').onclick=async()=>{
 if(active||!confirm(tr('현재 대화를 브라우저 기록과 화면에서 삭제할까요?')))return
 if(db)await request(store('readwrite').delete(thread))
 $('clear').click();await listHistory()
}
$('remember').onchange=async e=>{
 saving=e.target.checked
 try{localStorage.setItem('save',saving?'on':'off')}catch{}
 if(saving)await persist()
 else{try{localStorage.removeItem(scoped('recent'))}catch{};note('자동 저장을 껐습니다. 이미 저장된 대화는 별도로 삭제하세요.')}
}
function node(tag,text,cls){
 const el=document.createElement(tag);if(cls)el.className=cls;el.textContent=text;return el
}
function inline(parent,text){
 for(const s of text.split(/(\x60[^\x60\n]+\x60|\*\*[^*\n]+\*\*)/g)){
  if(s.startsWith('**')&&s.endsWith('**'))parent.append(node('strong',s.slice(2,-2)))
  else if(s.startsWith('\x60')&&s.endsWith('\x60'))parent.append(node('code',s.slice(1,-1)))
  else parent.append(document.createTextNode(s))
 }
}
function codeBlock(parent,lang,code){
 const box=node('div','','snippet'),bar=node('div','','codebar'),button=node('button','복사')
 bar.append(node('small',lang||'CODE'),button);previewButton(bar,lang,code)
 const pre=node('pre',''),body=node('code','')
 const pattern=/(\/\/[^\n]*|#[^\n]*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\b(?:class|def|function|return|throw|new|let|const|var|func|import|from|if|else|elif|for|while|public|static|int|void|private|true|false|null|None|async|await|try|catch|SELECT|FROM|WHERE|JOIN)\b|\b\d+(?:\.\d+)?\b)/g
 code.split(pattern).forEach((s,i)=>body.append(i%2?node('span',s,/^(#|\/\/)/.test(s)?'comment':/^['"\d]/.test(s)?'literal':'keyword'):document.createTextNode(s)))
 pre.append(body);box.append(bar,pre);parent.append(box)
 button.onclick=async()=>{
  try{await navigator.clipboard.writeText(code);button.textContent='복사됨';setTimeout(()=>button.textContent='복사',1400)}
  catch{const range=document.createRange();range.selectNodeContents(body);getSelection().removeAllRanges();getSelection().addRange(range);button.textContent='Ctrl+C'}
 }
}
// Markdown subset built from DOM nodes only: fences, headings, lists and tables.
function markdown(parent,text){
 text.split(/\x60{3}/).forEach((s,i)=>{
  if(i%2){const pos=s.indexOf('\n');codeBlock(parent,pos<0?'':s.slice(0,pos).trim(),s.slice(pos+1));return}
  const lines=s.split('\n'),cells=l=>l.trim().replace(/^\||\|$/g,'').split('|').map(c=>c.trim())
  let list=null
  for(let k=0;k<lines.length;k++){
   const line=lines[k]
   if(line.includes('|')&&/^\s*\|?\s*:?-{3,}[\s:|-]*$/.test(lines[k+1]||'')){
    const table=node('table','','md'),row=(l,tag)=>{const tr=node('tr','');for(const c of cells(l)){const td=node(tag,'');inline(td,c);tr.append(td)}table.append(tr)}
    row(line,'th');k+=2
    while(k<lines.length&&lines[k].includes('|'))row(lines[k++],'td')
    k--;parent.append(table);list=null;continue
   }
   const item=line.match(/^\s*(?:[-*+]|(\d+)[.)])\s+(.*)/)
   if(item){
    const tag=item[1]?'ol':'ul'
    if(list?.localName!==tag){list=node(tag,'','md');if(item[1])list.start=+item[1];parent.append(list)}
    const li=node('li','');inline(li,item[2]);list.append(li);continue
   }
   if(list&&!line.trim())continue
   list=null
   const h=line.match(/^#{1,5}\s+(.*)/),p=node(h?'h3':'div','')
   inline(p,h?h[1]:line||'\u00a0');parent.append(p)
  }
 })
}
function renderAnswer(parent,t){
 parent.replaceChildren()
 if(t.think)parent.append(fold(say('추론 과정','Reasoning'),t.think.trim()))
 if(t.passages)parent.append(fold(say('출처 ','Sources ')+t.passages.length,t.passages.map(p=>'['+p.at+']\n'+p.text.trim()).join('\n\n')))
 if(t.used)parent.append(fold(say('사용한 도구 ','Tools used ')+t.used.length,t.used.join('\n\n')))
 markdown(parent,t.answer)
 parent.append(metaLine(t.info))
 if(t.partial)parent.append(node('small',say('출력 한도에서 잘린 답변 · 다음 질문에 자동으로 보내지 않음','Cut off at the output limit · not sent with the next question'),'meta'))
 const row=node('div','','acts'),copy=node('button','복사'),read=node('button','답변 읽기 / 정지','read')
 copy.onclick=async()=>{
  try{await navigator.clipboard.writeText(t.answer);copy.textContent=say('복사됨','Copied');setTimeout(()=>copy.textContent=say('복사','Copy'),1400)}
  // A phone on plain HTTP has no clipboard, so the text is selected instead.
  catch{const range=document.createRange();range.selectNodeContents(parent);getSelection().removeAllRanges();getSelection().addRange(range);copy.textContent='Ctrl+C'}
 }
 read.onclick=()=>speak(t.answer);row.append(copy,read);parent.append(row)
 if(t.partial){
  const keep=node('button','')
  const label=()=>keep.textContent=t.keep?say('다음 질문에서 빼기','Leave out of the next question'):say('다음 질문에 포함','Send with the next question')
  keep.onclick=async()=>{t.keep=!t.keep;label();await persist()}
  label();row.append(keep)
 }
}
// Time and speed stay in sight; the model, device and token counts open on click.
function metaLine(info){
 const parts=info.split(' · '),short=parts.filter(p=>/(초|tok\/s)$|^문서 |한도/.test(p))
 if(!short.length||short.length===parts.length)return node('small',info,'meta')
 const box=node('details','','metaBox')
 box.append(node('summary',short.join(' · '),'meta'),node('small',info,'meta'));return box
}
function scrollDown(){$('chat').scrollTop=$('chat').scrollHeight}
// Streaming text follows only a reader who is already at the end.
const atEnd=el=>el.scrollHeight-el.scrollTop-el.clientHeight<24
function follow(el,change){const stay=atEnd(el);change();if(stay)el.scrollTop=el.scrollHeight}
$('attach').onclick=()=>$('file').click()
$('file').onchange=async e=>{
 const f=e.target.files[0];e.target.value='';if(!f)return
 if(f.type.startsWith('image/'))return addImage(f)
 if(f.size>2<<20)return note('2MB 이하 텍스트 파일을 선택하세요.')
 try{
  const s=await fileText(f)
  if(s.length>131072)return note(say('본문이 너무 깁니다. 설정의 내 문서에 추가하면 필요한 부분만 찾아 답합니다.','Too long to paste. Add it under My documents in Settings to search it instead.'))
  const fence='\x60'.repeat(3)
  $('q').value+='\n'+f.name+'\n'+fence+f.name.split('.').pop()+'\n'+s+'\n'+fence+'\n'
  note(tokens(s)>data.config.Context*.6?say('파일이 문맥에 비해 큽니다. 실패하면 설정의 내 문서에 추가하세요.','The file is large for the context. If sending fails, add it under My documents.'):'입력창에 파일을 넣었습니다. 비밀 값은 지우고 보내세요. 저장을 켜면 소스도 기록됩니다.');$('q').focus()
 }catch{note('UTF-8 텍스트 파일만 지원합니다.')}
}
// Sends the same question again; a failed regeneration regenerates again.
function retry(previous,text){
 if(active||$('send').disabled)return
 if(previous&&turns.at(-1)===previous){redo=turns.pop();redraw();images=[...previous.images||[]];text=previous.question}
 $('q').value=text;form.requestSubmit()
}
const actButton=(text,fn)=>{const b=node('button',text);b.type='button';b.onclick=fn;return b}
// Why "documents only" stopped before calling the model, and what can be done.
function gate(why,previous,text){
 const card=node('div','','msg gate card'),row=node('div','','row')
 card.append(node('strong',{empty:say('색인한 문서가 없습니다.','No document is indexed.'),nomatch:say('질문과 일치하는 내용이 없습니다.','Nothing in your documents matches.'),excluded:say('찾은 자료를 모두 뺐습니다.','You took out everything that was found.'),scope:say('이 대화에서 쓰도록 고른 문서가 없습니다.','No document is chosen for this chat.'),error:say('문서 색인을 읽지 못했습니다.','The document index could not be read.'),room:say('찾은 자료를 담을 문맥이 부족합니다. 설정에서 문맥 길이를 늘리세요.','The context is too small for what was found. Raise the context length in Settings.')}[why]),
  node('small',say('문서만 모드라서 모델에 보내지 않았습니다.','Documents only: nothing was sent to the model.')))
 row.append(actButton(say('다시 검색','Search again'),()=>{skip.passages.clear();retry(previous,text)}))
 if(why!=='error'&&why!=='excluded')row.append(actButton(why==='room'?say('설정 열기','Open settings'):say('문서 추가','Add documents'),()=>{
  const target=$(why==='room'?'ctx':'docList')
  tabs[[...document.querySelectorAll('section')].indexOf(target.closest('section'))].click()
  const group=target.closest('[data-group]');if(group)document.querySelector('[data-tab="'+group.dataset.group+'"]').click()
  target.scrollIntoView({block:'center'})
 }))
 row.append(actButton(say('일반 답변으로 전환','Switch to a general answer'),()=>{flip('strict',false);retry(previous,text)}))
 card.append(row);follow($('chat'),()=>$('chat').append(card))
}
// A reply without its end stays on screen to copy, outside the history.
function unfinished(mine,answer,written,why,previous,text){
 mine.classList.add('gate');answer.classList.add('gate')
 answer.replaceChildren();markdown(answer,written)
 answer.append(node('small',say('미완료 · 대화 기록에 넣지 않음 · ','Incomplete · not kept in the conversation · ')+why,'meta'))
 const row=node('div','','acts'),copy=actButton(say('복사','Copy'),async()=>{
  try{await navigator.clipboard.writeText(written);copy.textContent=say('복사됨','Copied')}
  catch{const range=document.createRange();range.selectNodeContents(answer);getSelection().removeAllRanges();getSelection().addRange(range);copy.textContent='Ctrl+C'}
 })
 row.append(copy,actButton(say('다시 시도','Try again'),()=>retry(previous,text)));answer.append(row)
 $('chat').append(mine,answer);scrollDown()
}
// A turn being regenerated, put back if the new reply fails.
let redo=null
form.onsubmit=async e=>{
 e.preventDefault()
 if(active){active.abort();return}
 const text=$('q').value.trim();if(!text||voiceBusy||$('send').disabled)return
 const source=data.config.Model+' · '+data.device,history=turns.length
 const previous=redo;redo=null
 let messages,earlier
 const attached=[...images]
 cue('send');active=new AbortController();$('send').textContent='중지'
 waitId=waitNext?crypto.randomUUID():'';waitNext=false
 for(const id of ['clear','threads','forget','load','save','exit','repeat','attach','topic','q'])$(id).disabled=true
 $('chat').querySelectorAll('.turnActions,.gate').forEach(x=>x.remove())
 $('intro').hidden=true;$('q').value='';note('')
 const mine=bubble(text,'mine'),answer=bubble('생성 중…')
 waitBubble=answer
 thumbs(mine,attached)
 const started=performance.now()
 let out=''
 try{
  let sources
  ;({messages,sources,earlier}=await compose(text,skip))
  if(documentsOnly()&&sources.missing)throw Object.assign(Error(),{name:'NoEvidence',why:sources.missing})
  images=[];showImages()
  const res=await converse(messages,active.signal,answer)
  out=res.content
  if(res.cut)throw Error(say('답변이 예기치 않게 끊겼습니다.','The reply ended unexpectedly.'))
  if(!out.trim())throw Error('답변이 비었습니다. 다시 시도하세요.')
  const used=(messages.length-1)/2-res.dropped,usage=res.usage
  const info=[source,((performance.now()-started)/1000).toFixed(2)+'초',res.speed&&res.speed.toFixed(1)+' tok/s',
   usage?'입력 '+usage.prompt_tokens+' · 출력 '+usage.completion_tokens+' · 합계 '+usage.total_tokens+' 토큰':'토큰 미보고',
   history?(used>0?'이전 대화 '+used+'개 참고':'이전 대화 참고 안 함'):'',sources.length?say('문서 ','Docs ')+sources.join(', '):'',sources.missing?say('문서 근거 없음','No matching documents'):'',earlier&&!skip.earlier?say('앞에서 한 말 함께 보냄','Sent earlier questions'):'',res.limit?'출력 한도 도달':''].filter(Boolean).join(' · ')
  const context=usage?contextParts(messages,res,sources):undefined
  const t={question:text,answer:out,info,usage,context,think:res.think||undefined,used:res.used.length?res.used:undefined,passages:sources.passages,images:attached.length?attached:undefined,partial:res.limit||undefined}
  skip=newSkip();cue("arrive");turns.push(t);follow($('chat'),()=>{renderAnswer(answer,t);turnActions()});metrics()
  if(lastQuestion!==text)$('results').replaceChildren()
  lastQuestion=text;$('compare').hidden=false
  const card=node('article','','msg');renderAnswer(card,t);$('results').prepend(card)
  if($('results').childElementCount>4)$('results').lastChild.remove()
  await persist()
 }catch(err){
  images=attached;showImages()
  const written=out||answer.partial||''
  if(previous){turns.push(previous);redraw();metrics()}
  else{$('q').value=text;if(!written||err.name==='NoEvidence'){answer.remove();mine.remove();$('intro').hidden=turns.length>0}}
  if(err.name==='NoEvidence'){answer.remove();mine.remove();$('intro').hidden=true;gate(err.why,previous,text)}
  else if(err.code&&!written){answer.remove();mine.remove();$('intro').hidden=true;busyGate(err,previous,text)}
  else{
   const why=err.name==='AbortError'?say('사용자가 중지했습니다.','You stopped it.'):err.message
   if(written)unfinished(mine,answer,written,why,previous,text)
   if(err.name!=='AbortError')cue('error')
   note(err.name==='AbortError'?'생성을 중지했습니다.':err.message)
  }
 }finally{
  waitId='';waitBubble=null
  active=null;$('send').textContent='보내기 ↑'
  syncTopic()
  for(const id of ['threads','forget','repeat','attach','topic','q'])$(id).disabled=false
  $('q').focus();await sync()
 }
}
function thumbs(parent,list=[]){
 for(const src of list){const img=node('img','','sent');img.src=src;img.alt=say('첨부 이미지','Attached image');parent.append(img)}
}
function redraw(){
 $('chat').querySelectorAll('.msg').forEach(x=>x.remove())
 for(const t of turns){thumbs(bubble(t.question,'mine'),t.images);renderAnswer(bubble(''),t);if(t.cut)topicBreak()}
 turnActions();$('intro').hidden=turns.length>0
}
// Regenerate the last answer, or edit a question. Editing an earlier one starts
// a copy of the conversation from that point, so nothing is lost.
function turnActions(){
 $('chat').querySelectorAll('.turnActions').forEach(x=>x.remove())
 const answers=[...$('chat').querySelectorAll('.msg:not(.mine):not(.cut):not(.gate)')]
 turns.forEach((t,i)=>{
  if(!answers[i])return
  const row=node('span','','turnActions'),last=i===turns.length-1
  const edit=node('button',last?say('질문 수정','Edit question'):say('여기서 새로 묻기','Branch from here'))
  edit.onclick=()=>{
   if(active)return
   if(!last){const kept=turns.slice(0,i),left=docSkip;blank();turns=kept;docSkip=left;listDocs()}else turns.pop()
   redraw();syncTopic();metrics();$('q').value=t.question;images=[...t.images||[]];showImages();$('q').focus()
  }
  if(last){
   const again=node('button',say('다시 생성','Regenerate'))
   again.onclick=()=>{
    if(active||$('send').disabled)return
    redo=turns.pop();redraw();images=[...t.images||[]];$('q').value=t.question;form.requestSubmit()
   }
   row.append(again)
  }
  row.append(edit);(answers[i].querySelector('.acts')||answers[i]).append(row)
 })
}
// Offline metadata follows the original model release, independent of quantization.
const catalog=[
 {pattern:/DeepSeek-R1-Distill-Qwen-1[.]5B/i,name:'DeepSeek R1 Distill 1.5B',by:'DeepSeek',country:'중국',date:'2025.01',level:'경량 · 추론',work:'단계별 문제 풀이, 짧은 수학 질문',link:'bartowski/DeepSeek-R1-Distill-Qwen-1.5B-GGUF'},
 {pattern:/phi-3-mini-4k/i,name:'Phi-3 Mini 3.8B',by:'Microsoft',country:'미국',date:'2024.04',level:'범용 · 4K 문맥',work:'영어 요약, 간단한 코드 설명',link:'microsoft/Phi-3-mini-4k-instruct-gguf'},
 {pattern:/Llama-3[.]2-3B/i,name:'Llama 3.2 3B',by:'Meta',country:'미국',date:'2024.09',level:'경량 · 범용',work:'영어 대화와 문서 분류',link:'bartowski/Llama-3.2-3B-Instruct-GGUF'},
 {pattern:/Mistral-7B-Instruct-v0[.]3/i,name:'Mistral 7B v0.3',by:'Mistral AI',country:'프랑스',date:'2024.05',level:'범용 · 7B',work:'영문 지시 수행과 요약',link:'bartowski/Mistral-7B-Instruct-v0.3-GGUF'},
 {pattern:/^Qwen3-0[.]6B[-.]/i,name:'Qwen3 0.6B',by:'Alibaba · Qwen Team',country:'중국',date:'2025.04',level:'경량 · 기초',work:'짧은 질문, 분류, 문장 변환'},
 {pattern:/^Qwen3-4B[-.]/i,name:'Qwen3 4B',by:'Alibaba · Qwen Team',country:'중국',date:'2025.04',level:'범용 · 중급',work:'일상 대화, 요약, 코드 설명',proof:'코딩 사례 1/8 · 71.42 tok/s'},
 {pattern:/^qwen2[.]5-coder-7b-instruct[-.]/i,name:'Qwen2.5-Coder 7B',by:'Alibaba · Qwen Team',country:'중국',date:'2024.09',level:'코딩 특화 · 심화',work:'함수 작성, 디버깅, 리팩토링',proof:'코딩 사례 8/8 · 45.45 tok/s'},
 {pattern:/exaone[-.]3[.]5-2[.]4b/i,name:'EXAONE 3.5 2.4B',by:'LG AI연구원',country:'대한민국',date:'2024.12',level:'경량 · 한국어',work:'한국어 요약, 한국어·영어 비교',link:'LGAI-EXAONE/EXAONE-3.5-2.4B-Instruct-GGUF'},
 {pattern:/gemma-3-4b-it/i,name:'Gemma 3 4B IT',by:'Google DeepMind',country:'영국 연구 거점 · Google 미국',date:'2025.03',level:'범용 · 중급',work:'다국어 대화, Qwen3 4B와 비교',link:'ggml-org/gemma-3-4b-it-GGUF'},
 {pattern:/^qwen3-8b[-.]/i,name:'Qwen3 8B',by:'Alibaba · Qwen Team',country:'중국',date:'2025.04',level:'범용 · 8B',work:'4B와 답변 품질 비교',link:'Qwen/Qwen3-8B-GGUF'},
 {pattern:/phi-4-mini-instruct/i,name:'Phi-4 Mini',by:'Microsoft',country:'미국',date:'2025.02',level:'경량 · 추론',work:'Phi-3와 수학·코드 비교',link:'bartowski/microsoft_Phi-4-mini-instruct-GGUF'},
 {pattern:/gemma-3-1b-it/i,name:'Gemma 3 1B',by:'Google DeepMind',country:'영국 연구 거점 · Google 미국',date:'2025.03',level:'경량 · CPU',work:'노트북에서 짧은 질문',link:'bartowski/google_gemma-3-1b-it-GGUF'},
 {pattern:/qwen2[.]5-coder-3b-instruct/i,name:'Qwen2.5-Coder 3B',by:'Alibaba · Qwen Team',country:'중국',date:'2024.11',level:'코딩 · 경량',work:'7B와 코드 생성 비교',link:'Qwen/Qwen2.5-Coder-3B-Instruct-GGUF'}
]
let libraryState=''
$('pick').onclick=()=>tabs[2].click()
$('conn').onclick=()=>openStatus()
function renderLibrary(d,busy){
 $('status').textContent='로컬 · '+d.state
 $('quick').textContent=(catalog.find(m=>m.pattern.test(d.config.Model))?.name||'모델 선택')+' ⌄'
 const select=$('model')
 const signature=JSON.stringify([d.models,d.config.Model,d.state,busy,select.value])
 if(signature===libraryState)return
 libraryState=signature
 $('count').textContent='설치 '+d.models.length+'개'
 $('catalog').replaceChildren();$('ideas').replaceChildren()
 function card(m,file){
  const el=node(file?'button':'article','','modelCard')
  const name=node('span',''),job=node('span',''),marker=node('span','','marker')
  name.append(node('strong',m.name),node('small',m.by+' · '+m.country+' · '+m.date))
  job.append(node('em',m.level),node('small',m.work))
  const license=m.name.includes('EXAONE')?'비상업 연구용 · 상업 이용 별도 계약':m.name==='Qwen2.5-Coder 3B'?'Qwen Research · 상업 이용 별도 허가':m.by==='Meta'?'Llama 3.2 · 별도 약관':m.by==='Google DeepMind'?'Gemma · 별도 약관':m.by==='Microsoft'||m.by==='DeepSeek'?'MIT':m.by==='Mistral AI'||m.by.startsWith('Alibaba')?'Apache 2.0':'약관 미확인'
  job.append(node('small',license))
  if(file){
   el.title=file;el.disabled=busy
   el.setAttribute('aria-pressed',String(file===select.value))
   el.onclick=()=>{select.value=file;renderLibrary(d,busy)}
   const loaded=file===d.config.Model&&['준비','생성 중','절전'].includes(d.state)
   marker.textContent=loaded?'● 사용 중':file===select.value?'선택됨':'선택'
   const format=file.match(/q[0-9](?:_[a-z0-9_]+)?(?=[.])/i)?.[0]?.toUpperCase()
   if(format)marker.append(node('small',format))
   const tested=['Qwen3-4B-Q4_K_M.gguf','qwen2.5-coder-7b-instruct-q4_k_m.gguf','Qwen3-0.6B-Q8_0.gguf'].includes(file)
   if(tested&&m.proof)job.append(node('small',say('기준 PC 과거 기록: ','Past record on the reference PC: ')+m.proof))
  }else{
   const a=node('a','배포 페이지 ↗');a.href='https://huggingface.co/'+m.link;a.target='_blank';a.rel='noopener noreferrer';marker.append(a)
  }
  el.append(name,job,marker);return el
 }
 for(const file of d.models){
  const m=catalog.find(x=>x.pattern.test(file))||{name:file,by:'개발사 미확인',country:'국가 미확인',date:'출시월 미확인',level:'미분류',work:'모델 카드에서 지원 작업을 확인하세요.'}
  $('catalog').append(card(m,file))
 }
 for(const m of catalog.filter(x=>x.link&&!d.models.some(f=>x.pattern.test(f))))$('ideas').append(card(m))
 $('more').hidden=!$('ideas').childElementCount
 select.disabled=busy
 select.onchange=()=>renderLibrary(d,busy)
}
// Capture starts only on a click. No remote recognition or automatic submission.
let recorder=null,voiceTimer,voiceBusy=false
const synth=window.speechSynthesis
function localVoices(){
 return synth?synth.getVoices().filter(v=>v.localService&&v.lang.toLowerCase().startsWith('ko')):[]
}
function speak(text){
 if(synth?.speaking){synth.cancel();return}
 const v=localVoices()[0]
 if(!v){note('브라우저에서 한국어 로컬 음성을 찾지 못했습니다. Windows 한국어 음성 팩을 확인하세요.');return}
 const u=new SpeechSynthesisUtterance(text.replace(/\x60{3}[\s\S]*?\x60{3}/g,' 코드 블록 생략 ').slice(0,3500))
 u.voice=v;u.lang=v.lang;u.onerror=e=>{if(!['canceled','interrupted'].includes(e.error))note('로컬 읽기 실패 · 음성 팩을 확인하세요.')}
 synth.speak(u)
}
function wav(samples){
 const b=new ArrayBuffer(44+2*samples.length),v=new DataView(b)
 const str=(i,s)=>{for(let j=0;j<s.length;j++)v.setUint8(i+j,s.charCodeAt(j))}
 const u32=(i,n)=>v.setUint32(i,n,true),u16=(i,n)=>v.setUint16(i,n,true)
 str(0,'RIFF');u32(4,b.byteLength-8);str(8,'WAVEfmt ');u32(16,16);u16(20,1);u16(22,1);u32(24,16000);u32(28,32000);u16(32,2);u16(34,16);str(36,'data');u32(40,b.byteLength-44)
 for(let i=0;i<samples.length;i++)v.setInt16(44+i*2,Math.max(-1,Math.min(1,samples[i]))*32767,true)
 return b
}
// A sleeping model takes questions too: the host loads it first.
function usable(d=data){return d?.state==='준비'||d?.state==='절전'}
function micIdle(){
 voiceBusy=false;recorder=null;clearTimeout(voiceTimer)
 $('mic').disabled=!data?.voice;$('mic').textContent='';$('mic').setAttribute('aria-label',tr('음성 입력'));$('mic').classList.remove('live')
 $('send').disabled=!usable()
}
async function transcribe(chunks){
 $('mic').textContent='변환 중…';$('mic').disabled=true
 try{
  const ctx=new OfflineAudioContext(1,1,16000)
  const audio=await ctx.decodeAudioData(await new Blob(chunks).arrayBuffer())
  const pcm=audio.getChannelData(0)
  if(pcm.length<4800||!pcm.some(x=>Math.abs(x)>.008))throw Error('음성이 너무 짧거나 작습니다.')
  const res=await fetch('/api/speech',{method:'POST',headers:{'X-Qook':sessionToken,'Content-Type':'audio/wav'},body:wav(pcm.slice(0,960000))})
  if(!res.ok)throw Error('음성 변환 실패 · '+res.status)
  const {text}=await res.json()
  if(!text)throw Error('음성이 인식되지 않았습니다.')
  $('q').value+=($('q').value?' ':'')+text;note('받아쓰기를 확인한 후 보내세요.');$('q').focus()
 }catch(e){note(e.message)}finally{micIdle()}
}
$('mic').onclick=async()=>{
 if(recorder?.state==='recording'){recorder.stop();return}
 if(active||voiceBusy||agentBusy)return
 voiceBusy=true;$('mic').disabled=true;$('send').disabled=true
 let stream
 try{
  synth?.cancel()
  stream=await navigator.mediaDevices.getUserMedia({audio:{channelCount:1,echoCancellation:true,noiseSuppression:true}})
  recorder=new MediaRecorder(stream)
  const chunks=[]
  recorder.ondataavailable=e=>{if(e.data.size)chunks.push(e.data)}
  recorder.onstop=()=>{clearTimeout(voiceTimer);stream.getTracks().forEach(t=>t.stop());transcribe(chunks)}
  recorder.start();$('mic').removeAttribute('aria-label');$('mic').textContent='■ 녹음 종료';$('mic').classList.add('live');$('mic').disabled=false
  note('한국어 녹음 중 · 최대 60초 · 종료하면 입력창에 표시됩니다.')
  voiceTimer=setTimeout(()=>{if(recorder?.state==='recording')recorder.stop()},60000)
 }catch{stream?.getTracks().forEach(t=>t.stop());micIdle();note('마이크 권한과 브라우저의 녹음 지원 여부를 확인하세요.')}
}
$('importHistory').onchange=async e=>{
 const f=e.target.files[0];e.target.value='';if(!f||!db)return
 try{
  const items=JSON.parse(await f.text())
  if(!Array.isArray(items)||!items.every(x=>typeof x.id==='string'&&Number.isFinite(x.time)&&['string','undefined'].includes(typeof x.name)&&Array.isArray(x.turns)&&x.turns.length&&x.turns.every(t=>typeof t.question==='string'&&typeof t.answer==='string'&&typeof t.info==='string')))throw Error()
  const tx=db.transaction('threads','readwrite')
  const result=new Promise((ok,no)=>{tx.oncomplete=ok;tx.onabort=no})
  let n=0
  for(const x of items){const r=tx.objectStore('threads').getKey(x.id);r.onsuccess=()=>{if(r.result===undefined){tx.objectStore('threads').put(x);n++}}}
  await result;await listHistory();note(n+'개 대화를 가져왔습니다. 기존 기록은 유지했습니다.')
 }catch{note('올바른 QOOK 대화 백업인지 확인하세요.')}
}

openHistory().finally(()=>{sync();timer=setInterval(sync,1500)})

// Keep the current conversation and unsent text during an inline model change.
;(()=>{
 const panel=$('modelMenu'),list=$('modelChoices')
 let anchor
 function position(){
 if(!panel.matches(':popover-open'))return
 const r=anchor.getBoundingClientRect(),gap=8
 const up=r.top>innerHeight-r.bottom
 panel.style.maxHeight=Math.max(100,(up?r.top:innerHeight-r.bottom)-20)+'px'
 panel.style.left=Math.max(8,Math.min(r.left,innerWidth-panel.offsetWidth-8))+'px'
 panel.style.top=(up?r.top-panel.offsetHeight-gap:r.bottom+gap)+'px'
 }
 panel.addEventListener('toggle',e=>{
 const opened=e.newState==='open'
 anchor?.setAttribute('aria-expanded',String(opened))
 if(opened){
 position()
 const current=list.querySelector('[aria-pressed=true]')||list.firstElementChild
 current?.focus({preventScroll:true})
 if(current)list.scrollTop=current.offsetTop-list.clientHeight/2
 }
 })
 panel.onkeydown=e=>{
 if(!['ArrowDown','ArrowUp'].includes(e.key))return
 const buttons=[...list.querySelectorAll('button')]
 if(!buttons.length)return
 e.preventDefault()
 buttons[(buttons.indexOf(document.activeElement)+(e.key==='ArrowDown'?1:-1)+buttons.length)%buttons.length].focus()
 }
 window.addEventListener('resize',position)
 $('modelDetails').onclick=()=>{panel.hidePopover();returnAgent=anchor!==$('quick');tabs[2].click()}
 let switching=false
 const busy=()=>!data||active||agentBusy||voiceBusy||switching||['로딩','생성 중','측정 중'].includes(data.state)
 for(const id of ['quick','agentPick','projectPick']){
 const trigger=$(id)
 trigger.setAttribute('aria-haspopup','dialog')
 trigger.setAttribute('aria-expanded','false')
 trigger.setAttribute('aria-controls','modelMenu')
 trigger.onclick=()=>{
 if(panel.matches(':popover-open')){panel.hidePopover();return}
 if(!data)return
 anchor=trigger
 list.replaceChildren()
 for(const file of data.models){
 const m=catalog.find(x=>x.pattern.test(file))
 const b=node('button',''),current=file===data.config.Model
 b.type='button';b.title=file;b.setAttribute('aria-pressed',String(current))
 const label=node('span','')
 label.append(node('strong',m?.name||file),node('small',m?m.by+' · '+m.level:'GGUF'))
 b.append(label,node('span',current?'✓':''))
 b.onclick=async()=>{
 if(current&&data.state==='준비'){panel.hidePopover();return}
 if(busy()){note(english?'Wait until the current task finishes.':'현재 작업이 끝난 후 전환하세요.');panel.hidePopover();return}
 panel.hidePopover()
 switching=true;$('send').disabled=true
 try{
 await api('load',{...data.config,Model:file})
 $('model').value=file
 note('')
 await sync()
 }catch(e){note(e.message)}finally{switching=false;anchor.focus({preventScroll:true})}
 }
 list.append(b)
 }
 panel.showPopover();position()
 }
 }
})()

// Short interface feedback, synthesized locally after a user gesture.
const cue=(()=>{
 const button=$('sound')
 let enabled=true,ctx
 try{enabled=localStorage.getItem('qook-sound')!=='off'}catch{}
 const shapes={
  press:[680,490,.038,.032],toggle:[500,880,.08,.038],
  navigate:[350,540,.09,.036],send:[400,960,.12,.044],
  arrive:[810,1010,.19,.043],transfer:[470,720,.14,.04],error:[310,175,.19,.05]
 }
 function paint(){
  button.setAttribute('aria-pressed',String(enabled))
  button.title=button.getAttribute('aria-label')+' · '+(enabled?'ON':'OFF')
 }
 function play(name){
  if(!enabled||!window.AudioContext||voiceBusy)return
  try{
   ctx??=new AudioContext()
   if(ctx.state==='suspended')ctx.resume().catch(()=>{})
   const [from,to,duration,level]=shapes[name]
   const osc=ctx.createOscillator(),gain=ctx.createGain(),now=ctx.currentTime
   osc.frequency.setValueAtTime(from,now)
   osc.frequency.exponentialRampToValueAtTime(to,now+duration)
   gain.gain.setValueAtTime(0,now)
   gain.gain.linearRampToValueAtTime(level,now+.006)
   gain.gain.exponentialRampToValueAtTime(.0001,now+duration)
   osc.connect(gain).connect(ctx.destination)
   osc.start(now);osc.stop(now+duration+.005)
  }catch{} // Unsupported audio must not interrupt a task.
 }
 button.onclick=()=>{
  enabled=!enabled
  try{localStorage.setItem('qook-sound',enabled?'on':'off')}catch{}
  paint();play('toggle')
 }
 $('lang').addEventListener('click',paint)
 document.addEventListener('click',e=>{
  const b=e.target.closest('button,summary,input[type=checkbox]')
  if(!b||b.disabled||['sound','send','mic'].includes(b.id))return
  play(b.closest('nav')?'navigate':b.matches('#night,#lang,input')?'toggle':b.closest('#modelChoices')?'transfer':'press')
 },true)
 paint()
 return play
})()

// Input boxes sit at the bottom of the window, where the native corner handle
// moves against the pointer. Resize them from their top edge instead.
for(const id of ['q','goal']){
 const box=$(id),grip=node('div','','grip')
 const set=h=>{box.style.height=box.style.maxHeight=Math.round(Math.max(44,Math.min(innerHeight*.5,h)))+'px'}
 grip.tabIndex=0;grip.setAttribute('role','separator');grip.setAttribute('aria-label','입력창 높이 조절')
 grip.onpointerdown=e=>{
  e.preventDefault()
  const y=e.clientY,h=box.offsetHeight
  grip.setPointerCapture(e.pointerId)
  grip.onpointermove=m=>set(h+y-m.clientY)
 }
 grip.onlostpointercapture=()=>grip.onpointermove=null
 grip.onkeydown=e=>{
  if(e.key!=='ArrowUp'&&e.key!=='ArrowDown')return
  e.preventDefault();set(box.offsetHeight+(e.key==='ArrowUp'?24:-24))
 }
 grip.ondblclick=()=>box.style.height=box.style.maxHeight=''
 box.before(grip)
}
setLang() // translates the new labels
