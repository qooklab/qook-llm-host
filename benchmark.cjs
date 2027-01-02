const fs=require('node:fs')
;(async()=>{
const base=process.env.QOOK_URL||'http://127.0.0.1:17831',key=(await(await fetch(base)).text()).match(/sessionToken='([^']+)'/)[1]
async function api(n,b){
 const r=await fetch(base+'/api/'+n,{headers:{'X-Qook':key,'Content-Type':'application/json'},method:b?'POST':'GET',body:JSON.stringify(b)})
 if(!r.ok)throw Error(n+r.status)
 return r
}
const state=async()=>await(await api('state')).json()
const s=await state()
if(s.state!=='준비')throw Error(s.state)
async function load(c){
 await api('load',c)
 for(let i=0;i<180;i++){
 await new Promise(r=>setTimeout(r,500))
 const t=await state()
 if(t.state==='오류')throw Error(c.Model)
 if(t.state==='준비'&&t.config.Model===c.Model)return t.device
 }
 throw Error('timeout')
}
const prompt='다음 8개 문제의 답을 순서대로 JSON 배열 하나로만 출력하세요. 설명 없이 문자열과 정수만 사용하세요. 1. 한국의 수도는? 2. "회의는 화요일에서 금요일로 변경"에서 최종 요일은? 3. 17 곱하기 23은? 4. 12000원에서 15% 할인한 가격은 몇 원? 5. 파이썬 len(set([1,2,1,3]))의 값은? 6. 파이썬 "abcdef"[1:5:2]의 값은? 7. 민수는 지수보다 크고 지수는 영수보다 크다. 가장 작은 사람의 이름은? 8. 2, 6, 12, 20, 30 다음 수는?'
const expected=['서울','금요일',391,10200,3,'bd','영수',42],rows=[]
try{
for(const Model of s.models){
 const device=await load({Model,Context:4096,Temperature:0})
 const r=await api('chat',[{role:'user',content:prompt}])
 let answer='',speed,complete=false
 for(const l of (await r.text()).split('\n'))if(l.startsWith('data:')&&!l.includes('[DONE]')){
 const x=JSON.parse(l.slice(5));answer+=x.choices?.[0]?.delta?.content||''
 if(x.choices?.[0]?.finish_reason==='stop')complete=true
 if(x.timings)speed=x.timings.predicted_per_second
 }
 let a=[]
 try{a=JSON.parse(answer.slice(answer.indexOf('['),answer.lastIndexOf(']')+1))}catch{}
 // A reply that did not finish is not scored.
 const points=complete?expected.filter((v,i)=>v===a[i]).length:null
 console.log(Model,points,speed,answer.slice(-110))
 rows.push({Model,device,points,complete,speed,answer})
 fs.writeFileSync('benchmark-local.json',JSON.stringify({prompt,expected,rows},null,2))
}
}finally{await load(s.config)}
})()