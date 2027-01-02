// Settings backup and the version check. A backup holds only the listed choices:
// no keys, and nothing that opens this computer to others or runs a program.
;(()=>{
if(isRemote)return $('appBackup').remove()
const prefs=['qook-think','qook-tools','qook-docs','qook-strict','qook-recall','qook-preset','qook-rules','qook-profiles','qook-lang','qook-color','qook-sound','qook-fx','qook-close-ask','qook-auto-exit','save']
const backupSay=s=>$('settingsNote').textContent=s
async function features(change){
 const r=await fetch('/api/features',{method:change?'POST':'GET',headers:{'X-Qook':sessionToken,'Content-Type':'application/json'},body:change&&JSON.stringify(change)})
 if(!r.ok)throw Error((await r.text()).trim()||'HTTP '+r.status)
 return r.json()
}
$('settingsSave').onclick=async()=>{
 try{
  const kept={}
  for(const k of prefs){const v=localStorage.getItem(k);if(v!==null)kept[k]=v}
  const {Model,Context,Temperature}=data.config
  download('qook-settings-'+today()+'.json',JSON.stringify({kind:'qook-settings',version:data.version,prefs:kept,engine:{Model,Context,Temperature},idle:(await features()).idle},null,1),'application/json')
 }catch(e){backupSay(e.message)}
}
$('settingsFile').onchange=async e=>{
 const f=e.target.files[0];e.target.value='';if(!f)return
 try{
  if(f.size>1<<20)throw Error()
  const b=JSON.parse(await f.text())
  if(b?.kind!=='qook-settings'||typeof b.prefs!=='object'||!b.prefs)throw Error()
  if(!confirm(say('이 파일의 설정으로 바꾸고 화면을 새로 고칠까요? 대화와 문서는 바뀌지 않습니다.','Use the settings in this file and reload the page? Chats and documents are not changed.')))return
  for(const k of prefs){const v=b.prefs[k];if(typeof v==='string'&&v.length<=8000)localStorage.setItem(k,v)}
  if(Number.isInteger(b.idle))await features({Idle:b.idle})
  const engine=b.engine,now=data.config
  // A model that is not on this PC is left alone.
  if(engine&&data.models.includes(engine.Model)&&(engine.Model!==now.Model||engine.Context!==now.Context||engine.Temperature!==now.Temperature))
   await api('load',{Model:engine.Model,Context:engine.Context,Temperature:engine.Temperature})
  location.reload()
 }catch{backupSay(say('설정 백업 파일을 읽지 못했습니다.','Could not read that settings backup.'))}
}
$('updateCheck').onclick=async()=>{
 backupSay(say('확인 중…','Checking…'))
 try{
  const r=await fetch('/api/update',{method:'POST',headers:{'X-Qook':sessionToken}})
  if(!r.ok)throw Error((await r.text()).trim()||'HTTP '+r.status)
  const u=await r.json()
  backupSay(!u.latest?say('공개된 배포 버전이 아직 없습니다.','No released version yet.'):u.newer?say('새 버전 '+u.latest+'이 있습니다. ','Version '+u.latest+' is available. '):say('최신 버전입니다.','You have the latest version.'))
  if(u.newer){const a=node('a',say('배포 페이지 ↗','Releases ↗'));a.href=u.url;a.target='_blank';a.rel='noopener noreferrer';$('settingsNote').append(a)}
 }catch(e){backupSay(e.message)}
}
$('hostName').onchange=async e=>{try{await features({HostName:e.target.value});await sync()}catch(x){backupSay(x.message)}}
setTimeout(function named(){if(data)$('hostName').value=data.hostName||'';else setTimeout(named,500)},500)
setTimeout(function shown(){if(data?.version)$('appVersion').textContent=data.version;else setTimeout(shown,500)},500)
})()
