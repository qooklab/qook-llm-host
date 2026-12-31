// Ways to stop QOOK: the exit button, the close warning and optional auto exit.
;(()=>{
const ui=(ko,en)=>english?en:ko
const stored=(key,fallback)=>{try{return localStorage.getItem(key)??fallback}catch{return fallback}}
const keep=(key,value)=>{try{localStorage.setItem(key,value)}catch{}}
const dialog=$('quitDialog'),ask=$('closeAsk'),auto=$('autoExit')
ask.checked=stored('qook-close-ask','on')!=='off'
auto.checked=stored('qook-auto-exit','off')==='on'
let link,online=true
async function watch(){
 link?.abort();const current=link=new AbortController()
 while(!closed&&current===link){
  try{
   const r=await fetch('/api/presence'+(auto.checked?'?exit=1':''),{headers:{'X-Qook':sessionToken},signal:current.signal})
   if(r.ok){online=true;await r.body.getReader().read()}
  }catch{}
  if(current!==link)return
  online=false
  await new Promise(ok=>setTimeout(ok,2000))
 }
}
function open(leaving){
 if(closed||dialog.open)return
 $('quitText').textContent=(leaving?ui('창을 닫으려던 중이었나요? ','Were you closing this window? '):'')+
  (auto.checked?ui('서버와 모델을 지금 종료합니다. 창만 닫아도 약 10초 뒤 종료됩니다.','Stops the server and model now. Closing every window also stops them after about 10 seconds.')
   :ui('서버와 모델을 함께 종료합니다. 창만 닫으면 서버는 계속 실행됩니다.','Stops the server and model. Closing the window alone leaves them running.'))
 dialog.showModal()
}
$('exit').onclick=()=>open(false)
$('quitNo').onclick=()=>dialog.close()
$('quitYes').onclick=async()=>{
 dialog.close()
 try{await api('shutdown',{})}catch(e){note(e.message);return}
 closed=true;clearInterval(timer);link?.abort()
 const done=node('div','','stopped')
 done.append(node('h1',ui('QOOK이 종료되었습니다','QOOK has stopped')),node('p',ui('이 창은 닫아도 됩니다. 다시 쓰려면 실행 파일을 여세요.','You can close this window. Run the app again to continue.')))
 document.body.replaceChildren(done)
}
ask.onchange=()=>keep('qook-close-ask',ask.checked?'on':'off')
auto.onchange=()=>{keep('qook-auto-exit',auto.checked?'on':'off');watch()}
// Browsers show their own wording here. If the page survives, offer to stop.
window.addEventListener('beforeunload',e=>{
 if(closed||!online||!ask.checked)return
 e.preventDefault();e.returnValue=''
 setTimeout(()=>open(true),300)
})
watch()
})()
