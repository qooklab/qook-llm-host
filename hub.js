// Model Hub: find a GGUF file, download it with pause and resume, remove files.
// The host does the network and file work; nothing is fetched before a click.
;(()=>{
if(isRemote)return $('hub').remove()
const gb=n=>n<1024**3?Math.round(n/1048576)+' MB':(n/1024**3).toFixed(2)+' GB'
const hubSay=s=>$('hubNote').textContent=s
const ability=()=>({code:say('코드','code'),reasoning:say('추론','reasoning'),tools:say('도구','tools'),vision:say('이미지','vision')})
const commercial=l=>/^(apache-2\.0|mit|bsd|cc-by-4\.0)/.test(l)?say('상업 이용 허용 라이선스','permits commercial use'):/(^|-)nc($|-)/.test(l)?say('비상업','non-commercial'):say('상업 이용 조건 확인 필요','check commercial terms')
let gpuMiB=0,timer=null,shown=''
async function hub(Action,fields={}){
 const r=await fetch('/api/hub',{method:'POST',headers:{'Content-Type':'application/json','X-Qook':sessionToken},body:JSON.stringify({Action,All:$('hubAll').checked,...fields})})
 if(!r.ok)throw Error((await r.text()).trim()||'HTTP '+r.status)
 return r.json()
}
const run=fn=>async()=>{try{hubSay('');await fn()}catch(e){hubSay(e.message)}}
const button=(text,fn,cls='')=>{const b=node('button',text,cls);b.type='button';b.onclick=run(fn);return b}
const country=c=>c&&' ('+say(c,{'미국':'USA','프랑스':'France','한국':'Korea','캐나다':'Canada'}[c])+')'
const about=m=>[m.developer+(country(m.country)||''),m.created&&say('등록 ','added ')+m.created,m.license?say('라이선스 ','license ')+m.license+' · '+commercial(m.license):say('라이선스 표기 없음','no license stated'),m.abilities.map(a=>ability()[a]).join('·')].filter(Boolean).join(' · ')

// Weights plus about 1 GB for an 8k context and buffers. An estimate, not a measurement.
function fits(size){
 const need=size/1048576+1024
 const text=say('VRAM 약 ','VRAM about ')+(need/1024).toFixed(1)+' GB'+say(' (추정)',' (estimate)')
 return gpuMiB?text+(need<gpuMiB?say(' · 이 GPU에 들어감',' · fits this GPU'):say(' · GPU보다 큼, 느려질 수 있음',' · larger than the GPU, may be slow')):text
}
async function search(){
 const q=$('hubQuery').value.trim();if(!q)return
 hubSay(say('검색 중…','Searching…'))
 const r=await hub('search',{Query:q})
 $('hubDetail').replaceChildren()
 $('hubResults').replaceChildren(...r.models.map(m=>{
  const card=node('div','','card')
  card.append(node('strong',m.repo),node('small',about(m)+' · '+say('내려받기 ','downloads ')+m.downloads.toLocaleString()),button(say('파일 보기','Show files'),()=>files(m.repo)))
  return card
 }))
 hubSay(r.models.length+say('개',' found')+(r.hidden?say(' · 중국 개발사 '+r.hidden+'개 제외',' · '+r.hidden+' from Chinese developers left out'):''))
}
async function files(repo){
 hubSay(say('불러오는 중…','Loading…'))
 const m=await hub('files',{Repo:repo})
 const link=node('a',say('배포 페이지 ↗','Model page ↗'));link.href='https://huggingface.co/'+m.repo;link.target='_blank';link.rel='noopener noreferrer'
 const facts=[m.params&&say('파라미터 ','parameters ')+(m.params/1e9).toFixed(2)+'B',m.context&&say('최대 문맥 ','max context ')+m.context.toLocaleString(),m.arch,m.languages?.length&&say('언어 ','languages ')+m.languages.slice(0,8).join(', '),say('측정 결과 없음','not measured'),m.gated&&say('배포처 동의 필요','requires agreement')].filter(Boolean).join(' · ')
 const noChat=m.noChat?say('대화 서식이 없습니다. 질문에 답하지 않는 기본 모델일 수 있으니 -it, -instruct, -chat이 붙은 모델을 권합니다.','No chat template. This may be a base model that does not answer questions; prefer one marked -it, -instruct or -chat.'):''
 $('hubDetail').replaceChildren(node('strong',m.repo),node('small',about(m)),node('small',facts),noChat&&node('strong',noChat),link,...m.files.map(f=>{
  const row=node('div','','row')
  row.append(node('span',f.name),node('small',[f.quant,gb(f.size),f.vision?say('이미지 이해용 파일','vision projector'):fits(f.size)].filter(Boolean).join(' · ')))
  row.append(f.installed?node('small',say('설치됨','Installed')):button(say('내려받기','Download'),async()=>{
   if(!confirm(say('내려받을까요?','Download this file?')+'\n\n'+f.name+'\nhuggingface.co/'+m.repo+'\n'+gb(f.size)+'\n'+say('라이선스: ','License: ')+(m.license||say('표기 없음','not stated'))+(noChat&&'\n\n'+noChat)))return
   await hub('download',{Repo:m.repo,File:f.name});await refresh()
  }))
  return row
 }))
 hubSay('')
}
async function refresh(){
 const s=await hub('status')
 gpuMiB=s.gpuMiB
 const states={downloading:say('받는 중','Downloading'),verifying:say('검증 중','Verifying'),paused:say('일시정지','Paused'),done:say('완료','Done'),error:say('실패','Failed')}
 $('hubJobs').replaceChildren(...s.downloads.map(d=>{
  const card=node('div','','card'),bar=node('progress'),row=node('div','','row')
  bar.max=d.size||1;bar.value=d.done
  card.append(node('strong',d.file),bar,node('small',states[d.state]+' · '+gb(d.done)+' / '+gb(d.size)+(d.message?' · '+d.message:'')),row)
  if(d.state==='downloading')row.append(button(say('일시정지','Pause'),async()=>{await hub('pause');await refresh()}))
  if(d.state==='paused'||d.state==='error')row.append(button(say('이어받기','Resume'),async()=>{await hub('download',{Repo:d.repo,File:d.file});await refresh()}))
  if(d.state!=='done'&&d.state!=='verifying')row.append(button(say('취소하고 지우기','Cancel and remove'),async()=>{await hub('cancel',{File:d.file});await refresh()}))
  return card
 }))
 const list=JSON.stringify(s.installed)+english
 if(list!==shown){
  shown=list
  $('hubInstalled').replaceChildren(...s.installed.map(f=>{
   const row=node('div','','row')
   row.append(node('span',f.name),node('small',gb(f.size)+(f.inUse?say(' · 사용 중',' · in use'):'')))
   if(!f.inUse)row.append(button(say('삭제','Delete'),async()=>{
    if(!confirm(say('이 모델 파일을 지울까요? 되돌릴 수 없고, 다시 쓰려면 새로 받아야 합니다.','Delete this model file? This cannot be undone; you would have to download it again.')+'\n\n'+f.name+' · '+gb(f.size)))return
    await hub('delete',{File:f.name});await refresh();await sync()
   }))
   return row
  }))
 }
 clearTimeout(timer)
 if(s.downloads.some(d=>d.state==='downloading'||d.state==='verifying'))timer=setTimeout(()=>refresh().catch(e=>hubSay(e.message)),1000)
 else if(s.downloads.some(d=>d.state==='done'))sync()
}
$('hubSearch').onclick=run(search)
$('hubQuery').onkeydown=e=>{if(e.key==='Enter'&&!e.isComposing){e.preventDefault();run(search)()}}
$('hubBox').ontoggle=()=>{if($('hubBox').open)run(refresh)()}
$('lang').addEventListener('click',()=>{if($('hubBox').open)run(refresh)()})
})()
