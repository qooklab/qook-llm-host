// Performance Monitor: shows what the host measured, while its box is open.
;(()=>{
if(isRemote)return $('perf').remove()
const none=()=>say('측정 불가','n/a')
const value=(v,unit,digits=0)=>v===null||v===undefined?none():v.toFixed(digits)+unit
const metrics=[
 ['CPU','cpuPercent','%',100],[['CPU 온도','CPU temp'],'cpuTempC',' °C',100],[['메모리','Memory'],'ramUsedMiB',' MiB','ramTotalMiB'],
 ['GPU','gpuPercent','%',100],['VRAM','vramUsedMiB',' MiB','vramTotalMiB'],[['GPU 온도','GPU temp'],'gpuTempC',' °C',100],[['GPU 전력','GPU power'],'gpuPowerW',' W',0]]
let last={samples:[],answers:[]},timer=null
const svg=(tag,attrs)=>{const e=document.createElementNS('http://www.w3.org/2000/svg',tag);for(const k in attrs)e.setAttribute(k,attrs[k]);return e}
// Gaps stay gaps: a missing reading is not drawn as zero.
function line(values,top){
 const box=svg('svg',{viewBox:'0 0 100 24',preserveAspectRatio:'none','aria-hidden':'true'}),step=100/Math.max(values.length-1,1)
 let d='',pen=false
 values.forEach((v,i)=>{
  if(v===null||v===undefined){pen=false;return}
  d+=(pen?'L':'M')+(i*step).toFixed(1)+' '+(23-22*Math.min(v/(top||1),1)).toFixed(1);pen=true
 })
 box.append(svg('path',{d,fill:'none',stroke:'currentColor','stroke-width':'1','vector-effect':'non-scaling-stroke'}))
 return box
}
function show(){
 const now=last.samples.at(-1)||{}
 $('perfNow').replaceChildren(...metrics.map(([name,key,unit,max])=>{
  const values=last.samples.map(s=>s[key]),known=values.filter(v=>v!==null&&v!==undefined)
  const top=typeof max==='string'?now[max]:max||Math.max(1,...known)
  const card=node('div','','card'),total=typeof max==='string'&&now[max]?' / '+now[max]:''
  card.append(node('small',Array.isArray(name)?say(...name):name),node('strong',value(now[key],'')+(now[key]===null||now[key]===undefined?'':total+unit)),
   node('small',known.length?say('최고 ','peak ')+value(Math.max(...known),unit):none()),line(values,top))
  return card
 }))
 const answers=last.answers.slice(-10).reverse()
 if(!answers.length)$('perfAnswers').replaceChildren(node('small',say('채팅에서 답변을 받으면 여기에 속도가 남습니다.','Speeds appear here after an answer in chat.')))
 else{
  const t=node('table'),head=node('tr')
  head.append(...[say('시각','Time'),say('모델','Model'),say('첫 토큰 ms','First token ms'),say('생성 tok/s','Output tok/s'),say('새 입력 → 생성 토큰','New input → output tokens')].map(h=>node('th',h)));t.append(head)
  for(const a of answers){
   const row=node('tr')
   row.append(...[a.when.slice(11),a.model,a.firstTokenMs?a.firstTokenMs.toFixed(0):none(),a.outputPerSecond?a.outputPerSecond.toFixed(1):none(),a.promptTokens+' → '+a.outputTokens].map(v=>node('td',v)))
   t.append(row)
  }
  $('perfAnswers').replaceChildren(t)
 }
}
async function refresh(){
 clearTimeout(timer)
 if(!$('perfBox').open)return
 // Nothing is asked for while the box cannot be seen.
 if($('perfBox').offsetParent&&!document.hidden){
  try{
   const r=await fetch('/api/perf',{headers:{'X-Qook':sessionToken}})
   if(!r.ok)throw Error('HTTP '+r.status)
   last=await r.json();$('perfNote').textContent='';show()
  }catch(e){$('perfNote').textContent=e.message}
 }
 clearTimeout(timer);timer=setTimeout(refresh,2000)
}
function save(name,type,text){
 const a=node('a');a.href=URL.createObjectURL(new Blob([text],{type}));a.download=name;a.click()
 setTimeout(()=>URL.revokeObjectURL(a.href),1000)
}
const csv=rows=>{
 if(!rows.length)return ''
 const columns=Object.keys(rows[0]),cell=v=>v===null||v===undefined?'':'"'+String(v).replaceAll('"','""')+'"'
 return [columns.join(','),...rows.map(r=>columns.map(c=>cell(r[c])).join(','))].join('\r\n')
}
$('perfCSV').onclick=()=>save('qook-performance.csv','text/csv',csv(last.samples))
$('perfAnswersCSV').onclick=()=>save('qook-answers.csv','text/csv',csv(last.answers))
$('perfJSON').onclick=()=>save('qook-performance.json','application/json',JSON.stringify(last,null,1))
$('perfBox').ontoggle=refresh
$('lang').addEventListener('click',()=>{if($('perfBox').open)show()})
})()
