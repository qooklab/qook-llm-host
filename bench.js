// Benchmark Center: the host loads each chosen model and times it. The page only
// shows what was measured and saves it to a file when asked.
;(()=>{
if(isRemote)return $('bench').remove()
const benchSay=s=>$('benchNote').textContent=s
const number=(v,digits=1)=>v?v.toFixed(digits):say('측정 불가','n/a')
const columns=['model','when','device','context','loadSeconds','firstTokenMs','promptTokens','promptPerSecond','outputTokens','outputPerSecond','vramMiB','runs','error']
let results=[],timer=null,running=false,stopping=false,watched=false
async function benchCall(Action,Models){
 const r=await fetch('/api/bench',{method:'POST',headers:{'Content-Type':'application/json','X-Qook':sessionToken},body:JSON.stringify({Action,Models})})
 if(!r.ok)throw Error((await r.text()).trim()||'HTTP '+r.status)
 return r.json()
}
function choices(){
 const box=$('benchModels'),list=data?.models||[]
 if(box.dataset.list===list.join('\n'))return
 const checked=new Set([...box.querySelectorAll('input:checked')].map(i=>i.value))
 if(!box.dataset.list&&data?.config?.Model)checked.add(data.config.Model)
 box.dataset.list=list.join('\n')
 box.replaceChildren(...list.map(name=>{
  const label=node('label','','check'),input=node('input')
  input.type='checkbox';input.value=name;input.checked=checked.has(name)
  label.append(input,node('span',name))
  return label
 }))
}
// The newest result of each model, or every kept one when asked.
function table(){
 const latest=$('benchAll').checked?[...results].reverse():[...new Map(results.map(r=>[r.model,r])).values()].sort((a,b)=>(b.outputPerSecond||0)-(a.outputPerSecond||0))
 $('benchExport').hidden=!results.length
 if(!latest.length)return $('benchTable').replaceChildren()
 const head=[say('모델','Model'),say('생성 tok/s','Output tok/s'),say('입력 tok/s','Prompt tok/s'),say('첫 토큰 ms','First token ms'),say('불러오기 초','Load s'),say('장치 VRAM MiB','Device VRAM MiB'),say('조건','Conditions')]
 const t=node('table'),top=node('tr')
 top.append(...head.map(h=>node('th',h)));t.append(top)
 for(const r of latest){
  const row=node('tr')
  const where=r.device.startsWith('GPU')?'GPU':r.device||'-'
  row.append(...[r.model,...r.error?[r.error,'-','-','-','-']:[number(r.outputPerSecond),number(r.promptPerSecond),number(r.firstTokenMs,0),number(r.loadSeconds),r.vramMiB?String(r.vramMiB):say('측정 불가','n/a')],where+' · ctx '+r.context+' · '+r.when].map(v=>node('td',v)))
  t.append(row)
 }
 $('benchTable').replaceChildren(t)
}
function show(s){
 results=s.results;running=s.running
 $('benchRun').textContent=running?say('측정 중단','Stop'):say('측정 시작','Measure')
 if(running)benchSay(stopping?say('중단하는 중… 불러오던 모델이 끝나면 멈춥니다.','Stopping… after the model that is loading.'):say('측정 중… ','Measuring… ')+(s.done+1)+' / '+s.total+' · '+s.step)
 else if(watched)benchSay(stopping?say('측정을 중단했습니다.','Stopped.'):say('측정을 마쳤습니다.','Done.'))
 watched=running
 if(!running)stopping=false
 choices();table()
 clearTimeout(timer)
 if(running)timer=setTimeout(()=>refresh().catch(e=>benchSay(e.message)),1000)
}
const refresh=async()=>show(await benchCall('status'))
$('benchRun').onclick=async()=>{
 try{
  if(running){stopping=true;show(await benchCall('cancel'));return}
  const chosen=[...$('benchModels').querySelectorAll('input:checked')].map(i=>i.value)
  if(!chosen.length)return benchSay(say('측정할 모델을 고르세요.','Choose a model to measure.'))
  if(!confirm(say('측정하는 동안에는 채팅을 쓸 수 없습니다. 모델마다 불러와서 3번 잽니다. 시작할까요?','Chat is unavailable while measuring. Each model is loaded and timed 3 times. Start?')+'\n\n'+chosen.join('\n')))return
  benchSay('');show(await benchCall('start',chosen));await sync()
 }catch(e){benchSay(e.message)}
}
function save(name,type,text){
 const a=node('a');a.href=URL.createObjectURL(new Blob([text],{type}));a.download=name;a.click()
 setTimeout(()=>URL.revokeObjectURL(a.href),1000)
}
const cell=v=>'"'+String(v??'').replaceAll('"','""')+'"'
$('benchCSV').onclick=()=>save('qook-benchmarks.csv','text/csv',[columns.join(','),...results.map(r=>columns.map(c=>cell(r[c])).join(','))].join('\r\n'))
$('benchJSON').onclick=()=>save('qook-benchmarks.json','application/json',JSON.stringify(results,null,1))
$('benchAll').onchange=table
$('benchBox').ontoggle=()=>{if($('benchBox').open)refresh().catch(e=>benchSay(e.message))}
$('lang').addEventListener('click',()=>{if($('benchBox').open)refresh().catch(()=>{})})
})()
