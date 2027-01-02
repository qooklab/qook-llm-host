// What the next question will carry, before it is sent. It is built by the same
// function that sends, counted by estimate, and never wakes an idle engine.
;(()=>{
const box=$('sendPlan'),parts=$('sendParts')
let run=0,timer=null
const later=()=>{clearTimeout(timer);timer=setTimeout(()=>draw().catch(()=>box.hidden=true),200)}
const total=messages=>messages.reduce((s,m)=>s+tokens(m.content),0)
const clipped=s=>{const t=s.replace(/\s+/g,' ').trim();return t.length>60?t.slice(0,60)+'…':t}
function choice(text,on,toggle){
 const label=node('label','','check'),input=node('input')
 input.type='checkbox';input.checked=on;input.onchange=()=>{toggle(input.checked);later()}
 label.append(input,' '+text);return label
}
async function draw(){
 const text=$('q').value.trim(),mine=++run
 if(!text||active||!data){box.hidden=true;return}
 const all=await compose(text,newSkip()),sent=await compose(text,skip)
 if(mine!==run)return
 const model=data.config.Model
 const history=(sent.messages.length-1)/2,left=turns.length-history,places=sent.sources.passages?.length||0
 const estimate=total(sent.messages),limit=data.config.Context
 // The host drops the oldest pairs when they do not fit beside room for the reply.
 let trimmed=0
 const room=limit-32-Math.min(2048,limit/4)
 for(let m=sent.messages;total(m)>room&&m.length>2;m=m.slice(2))trimmed++
 box.firstElementChild.textContent=[say('전송 전 예상','Before sending, estimated'),isRemote?say('원격 접속','Remote'):data.hostName||say('이 PC','This PC'),
  model?catalog.find(m=>m.pattern.test(model))?.name||model:say('모델 미확인','model unknown'),
  pref('docs')==='on'&&say('문서 ','Documents ')+places+say('곳',''),
  history&&say('이전 대화 '+history+'개',history+' earlier turns'),left&&say('제외 '+left+'개',left+' left out'),
  say('약 ','about ')+estimate.toLocaleString()+say(' 토큰',' tokens')].filter(Boolean).join(' · ')
 const list=[]
 const toggle=(set,item)=>on=>on?set.delete(item):set.add(item)
 for(const t of all.messages.used)list.push(choice(say('이전 문답: ','Earlier turn: ')+clipped(t.question),!skip.turns.has(t),toggle(skip.turns,t)))
 for(const p of all.sources.passages||[])list.push(choice(say('문서: ','Document: ')+p.at+' · '+clipped(p.text),!skip.passages.has(p.text),toggle(skip.passages,p.text)))
 if(all.sources.rules)list.push(choice(say('지침: ','Instructions: ')+clipped(all.sources.rules),!skip.rules,on=>skip.rules=!on))
 if(all.earlier)list.push(choice(say('앞에서 한 질문: ','Earlier questions: ')+clipped(all.earlier),!skip.earlier,on=>skip.earlier=!on))
 if(images.length)list.push(choice(say('첨부 그림 '+images.length+'장',images.length+' attached image(s)'),!skip.images,on=>skip.images=!on))
 const notes=[
  turns.length>all.messages.used.length&&say('보낼 범위 밖의 문답 '+(turns.length-all.messages.used.length)+'개는 보내지 않습니다 (최근 '+recentTurns+'개, 새 주제 뒤, 잘린 답 제외).',
   (turns.length-all.messages.used.length)+' turns are outside what is sent (last '+recentTurns+', after a topic break, cut-off answers excluded).'),
  trimmed&&say('문맥이 작아 오래된 문답 '+trimmed+'개가 더 빠질 수 있습니다.','The context is small: '+trimmed+' more old turns may be dropped.'),
  sent.sources.missing&&(documentsOnly()?say('문서 근거가 없어 보내도 모델을 부르지 않습니다.','No document support: sending will not call the model.'):say('일치하는 문서가 없습니다.','No matching documents.')),
  pref('tools')==='on'&&!isRemote&&!documentsOnly()&&say('도구 설명 크기: 미확인','Size of tool descriptions: unknown'),
  images.length&&!skip.images&&say('그림 토큰: 미확인','Tokens of images: unknown')]
 parts.replaceChildren(...list,...notes.filter(Boolean).map(n=>node('span',n)))
 box.hidden=false
}
$('q').addEventListener('input',later)
$('q').addEventListener('focus',later)
form.addEventListener('submit',()=>{run++;box.hidden=true})
// Switches, role, topic break and model changes all alter what is sent.
document.addEventListener('change',e=>{if(!parts.contains(e.target))later()})
for(const b of [...document.querySelectorAll('[data-pref]'),$('topic')])b.addEventListener('click',later)
})()
