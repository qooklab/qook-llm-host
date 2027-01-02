// Connections: what another program needs, whether it works, and what has asked
// lately. The check runs on the host; this page may not call the API itself.
;(()=>{
if(isRemote)return
let key='',shown=false,timer=null
const tell=s=>$('linkNote').textContent=s
const post=async(path,body)=>{
 const r=await fetch('/api/'+path,{method:'POST',headers:{'Content-Type':'application/json','X-Qook':sessionToken},body:JSON.stringify(body)})
 if(!r.ok)throw Error((await r.text()).trim()||'HTTP '+r.status)
 return r.json()
}
const reasons=code=>({ok:say('정상','OK'),failed:say('실패','Failed'),api_off:say('API 꺼짐','API is off'),auth:say('인증 오류','Wrong key'),no_model:say('모델 미선택','No model'),
 busy:say('사용 중','Busy'),loading:say('불러오는 중','Loading'),measuring:say('측정 중','Measuring'),queue_full:say('대기열 가득','Queue full'),expired:say('대기 만료','Wait expired'),
 model_changed:say('모델 바뀜','Model changed'),cancelled:say('취소','Cancelled'),unreachable:say('연결 안 됨','Unreachable'),unexpected:say('예상과 다른 응답','Unexpected reply')})[code]||code
// Only the start of the key is on screen until asked.
window.showKey=value=>{
 key=value||''
 $('apiInfo').textContent=key?'Base URL: http://'+location.host+'/v1\nAPI key: '+(shown?key:key.slice(0,4)+'••••••••'):''
 $('keyRow').hidden=!key
 $('keyShow').textContent=shown?say('키 가리기','Hide key'):say('키 보기','Show key')
}
$('keyShow').onclick=()=>{shown=!shown;showKey(key)}
$('keyCopy').onclick=async()=>{try{await navigator.clipboard.writeText(key);tell(say('키를 복사했습니다.','Key copied.'))}catch{tell(say('복사하지 못했습니다.','Could not copy.'))}}
$('keyNew').onclick=async()=>{
 if(!confirm(say('새 키를 만들면 지금 키를 쓰는 프로그램은 접속할 수 없게 됩니다. 만들까요?','Programs using the current key will stop working. Make a new one?')))return
 try{showFeatures(await post('features',{Renew:true}));tell(say('새 키를 만들었습니다.','New key made.'))}catch(e){tell(e.message)}
}
function show(s){
 const auth=s.requests.filter(r=>r.result==='auth').length
 $('linkState').textContent=[!s.api?reasons('api_off'):!s.model||s.state==='대기'||s.state==='오류'?reasons('no_model'):s.state==='생성 중'?reasons('busy'):say('받을 수 있음','Ready'),
  s.model&&say('모델 ','Model ')+s.model,s.waiting&&say('대기 ','Waiting ')+s.waiting,auth&&say('최근 인증 오류 '+auth+'건',auth+' recent wrong-key attempts')].filter(Boolean).join(' · ')
 if(s.checks)$('linkChecks').replaceChildren(...s.checks.map(c=>node('li',({api:'API',models:say('모델 목록','Model list'),reply:say('일반 응답','Reply'),stream:say('스트리밍','Streaming')})[c.name]+' · '+(c.ok?say('정상','OK'):reasons(c.detail)))))
 const from={app:say('이 화면','This screen'),phone:say('휴대폰','Phone'),api:'API',check:say('연결 확인','Check')}
 $('linkLog').textContent=s.requests.map(r=>r.when+'  '+from[r.from]+'  '+r.kind+'  '+reasons(r.result)+'  '+(r.ms/1000).toFixed(1)+say('초','s')).join('\n')||say('아직 요청이 없습니다.','No requests yet.')
}
const visible=()=>$('linkBox').offsetParent&&!document.hidden
async function refresh(){
 clearTimeout(timer)
 if(!visible())return
 show(await post('link',{action:'status'}))
 timer=setTimeout(()=>refresh().catch(()=>{}),3000)
}
$('linkCheck').onclick=async()=>{
 tell(say('확인 중… 모델이 짧게 답합니다.','Checking… the model answers briefly.'))
 try{show(await post('link',{action:'check'}));tell('')}catch(e){tell(e.message)}
}
document.querySelector('[data-tab="links"]').addEventListener('click',()=>setTimeout(()=>refresh().catch(e=>tell(e.message))))
$('lang').addEventListener('click',()=>{showKey(key);refresh().catch(()=>{})})
})()
