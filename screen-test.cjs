// Screen regressions with a made-up engine: no model, no GPU, no llama.cpp.
// The real server serves the real page; only /api/state, /api/load and
// /api/chat are answered inside the browser. Run with: node screen-test.cjs
const fs=require('node:fs'),os=require('node:os'),path=require('node:path'),net=require('node:net')
const {spawn,execFileSync}=require('node:child_process')
const assert=require('node:assert/strict')
let playwright
try{playwright=require('playwright-core')}catch{playwright=require('./.tools/web-test/node_modules/playwright-core')}

const freePort=()=>new Promise(ok=>{const s=net.createServer().listen(0,'127.0.0.1',()=>{const {port}=s.address();s.close(()=>ok(port))})})

// Runs in the page before its scripts.
function mockEngine(){
 localStorage.setItem('qook-close-ask','off')
 const real=window.fetch
 const mock=window.mock={chats:[],loads:[],reply:'ok',loadStatus:0,loadFails:false,
  state:'준비',models:['mock-model.gguf','other-model.gguf'],config:{Model:'mock-model.gguf',Context:4096,Temperature:0.7}}
 const chunk=(content,finish)=>'data: '+JSON.stringify({choices:[{delta:{content},finish_reason:finish||null}]})
 const replies={
  ok:[chunk('답변 ','')+'\n\n',chunk('끝','stop')+'\n\ndata: [DONE]\n\n'],
  noNewline:[chunk('마지막 줄','stop')],
  cut:[chunk('반쯤 쓴 ')+'\n\n',chunk('답변')+'\n\n'],
  broken:[chunk('반쯤 쓴 답변')+'\n\n','data: {"choi'],
  length:[chunk('한도까지 쓴 답','length')+'\n\ndata: [DONE]\n\n'],
  hang:[chunk('쓰는 중')+'\n\n']
 }
 window.fetch=async(url,options={})=>{
  const at=String(url)
  if(at.startsWith('/api/state')){
   const s=await (await real(url,options)).json()
   return Response.json({...s,state:mock.state,config:{...mock.config},models:[...mock.models],device:'mock',vision:false})
  }
  if(at==='/api/load'){
   const want=JSON.parse(options.body);mock.loads.push(want)
   if(mock.loadStatus)return new Response('',{status:mock.loadStatus})
   if(mock.loadFails)mock.state='오류';else{mock.state='준비';mock.config=want}
   return new Response('',{status:202})
  }
  if(at.startsWith('/api/chat')){
   mock.chats.push(JSON.parse(options.body))
   const kind=mock.reply,parts=mock.script?.length?[chunk(mock.script.shift(),'stop')+'\n\ndata: [DONE]\n\n']:[...replies[kind]],encoder=new TextEncoder()
   return new Response(new ReadableStream({
    start(c){options.signal?.addEventListener('abort',()=>c.error(new DOMException('','AbortError')))},
    pull(c){if(parts.length)c.enqueue(encoder.encode(parts.shift()));else if(kind!=='hang')c.close();else return new Promise(()=>{})}
   }),{headers:{'X-Dropped-Pairs':'0'}})
  }
  return real(url,options)
 }
}

const snapshot=p=>p.evaluate(()=>({thread,turns:turns.length,draft:$('q').value,images:images.length}))

async function run(origin,pairing){
 const browser=await playwright.chromium.launch({channel:'chrome',headless:true})
 const failures=[]
 let passed=0
 const errors=[]
 // Every case starts in a fresh profile.
 const test=async(name,body)=>{
  const context=await browser.newContext({viewport:{width:1100,height:800},permissions:['clipboard-read','clipboard-write']})
  const p=await context.newPage()
  p.setDefaultTimeout(5000)
  p.on('pageerror',e=>errors.push(name+': '+e.message))
  p.on('dialog',d=>d.accept())
  try{
   await context.addInitScript(mockEngine)
   await p.goto(origin)
   await p.waitForFunction(()=>data?.state==='준비'&&!$('send').disabled)
   await body(p);passed++
  }catch(e){failures.push(name+'\n    '+e.message.split('\n').slice(0,4).join('\n    '))}
  await context.close()
 }
 const ask=async(p,text,reply='ok')=>{
  await p.evaluate(r=>mock.reply=r,reply)
  await p.fill('#q',text);await p.click('#send')
  await p.waitForFunction(()=>!active)
 }
 const prepared=async p=>{
  await ask(p,'첫 질문')
  await p.evaluate(()=>{$('q').value='작성 중인 초안';images=['data:image/png;base64,AA=='];showImages()})
  return snapshot(p)
 }
 const save=(p,change)=>p.evaluate(async c=>{if(c.temp!==undefined)$('temp').value=c.temp;if(c.ctx!==undefined)$('ctx').value=c.ctx;await apply(false)},change)
 const loads=p=>p.evaluate(()=>mock.loads.length)

 // B01: saving settings must not lose the conversation or the draft.
 await test('temperature change keeps the conversation',async p=>{
  const before=await prepared(p);await save(p,{temp:'0.2'})
  assert.deepEqual(await snapshot(p),before);assert.equal(await loads(p),1)
 })
 await test('saving the same values sends nothing',async p=>{
  const before=await prepared(p);await save(p,{})
  assert.deepEqual(await snapshot(p),before);assert.equal(await loads(p),0)
 })
 await test('a refused save keeps everything',async p=>{
  const before=await prepared(p);await p.evaluate(()=>mock.loadStatus=500);await save(p,{temp:'0.2'})
  assert.deepEqual(await snapshot(p),before)
 })
 await test('cancelling a context change keeps everything',async p=>{
  const before=await prepared(p)
  await p.evaluate(()=>window.confirm=()=>false);await save(p,{ctx:'8192'})
  assert.deepEqual(await snapshot(p),before);assert.equal(await loads(p),0)
 })
 await test('a model that fails to load keeps everything',async p=>{
  const before=await prepared(p);await p.evaluate(()=>mock.loadFails=true);await save(p,{ctx:'8192'})
  assert.deepEqual(await snapshot(p),before)
 })
 await test('an applied context change starts a new conversation, keeping the draft',async p=>{
  const before=await prepared(p);await save(p,{ctx:'8192'})
  const after=await snapshot(p)
  assert.notEqual(after.thread,before.thread);assert.equal(after.turns,0)
  assert.equal(after.draft,before.draft);assert.equal(after.images,1)
 })

 // B02: "documents only" never calls the model without material.
 const strict=p=>p.evaluate(()=>{pref('docs','on');pref('strict','on');showSwitches()})
 const addDoc=p=>p.evaluate(()=>docStore('readwrite',s=>s.put({name:'cat.txt',chunks:[{text:'고양이 이름은 나비입니다.'}]})))
 const gateCase=(name,arrange,question,says)=>test(name,async p=>{
  await strict(p);await arrange(p)
  await ask(p,question)
  assert.equal(await p.evaluate(()=>mock.chats.length),0,'the model was called')
  assert.match(await p.locator('#chat .gate').innerText(),says)
  assert.equal(await p.inputValue('#q'),question);assert.equal(await p.evaluate(()=>turns.length),0)
 })
 await gateCase('documents only with no documents',async()=>{},'고양이 이름은?',/색인한 문서가 없습니다/)
 await gateCase('documents only with no match',addDoc,'자동차 가격은?',/일치하는 내용이 없습니다/)
 await gateCase('documents only when the index cannot be read',p=>p.evaluate(()=>{docStore=()=>Promise.reject(Error('broken'))}),'고양이 이름은?',/색인을 읽지 못했습니다/)
 await gateCase('documents only when the pieces do not fit',async p=>{await addDoc(p);await p.evaluate(()=>{data.config.Context=10;mock.config.Context=10})},'고양이 이름은?',/문맥이 부족/)
 await test('documents only answers from a match and names it',async p=>{
  await strict(p);await addDoc(p);await ask(p,'고양이 이름은?')
  assert.equal(await p.evaluate(()=>mock.chats.length),1)
  assert.match(await p.evaluate(()=>mock.chats[0].at(-1).content),/나비/)
  assert.deepEqual(await p.evaluate(()=>turns[0].passages.map(x=>x.at)),['cat.txt'])
 })
 await test('switching to a general answer is the only way past the gate',async p=>{
  await strict(p);await ask(p,'고양이 이름은?')
  await p.getByRole('button',{name:'일반 답변으로 전환'}).click()
  await p.waitForFunction(()=>turns.length===1&&!active)
  assert.equal(await p.evaluate(()=>mock.chats.length),1);assert.equal(await p.locator('#chat .gate').count(),0)
 })
 await test('reference mode still answers and says nothing was found',async p=>{
  await p.evaluate(()=>{pref('docs','on');showSwitches()});await ask(p,'고양이 이름은?')
  assert.equal(await p.evaluate(()=>mock.chats.length),1)
  assert.match(await p.evaluate(()=>turns[0].info),/문서 근거 없음/)
 })

 // B03: only a reply with an end signal is complete.
 await test('a normal end is recorded',async p=>{
  await ask(p,'질문');assert.equal(await p.evaluate(()=>turns[0].answer),'답변 끝')
 })
 await test('an end signal without a last newline is recorded',async p=>{
  await ask(p,'질문','noNewline');assert.equal(await p.evaluate(()=>turns[0]?.answer),'마지막 줄')
 })
 const incomplete=(name,reply,says)=>test(name,async p=>{
  await ask(p,'질문',reply)
  assert.equal(await p.evaluate(()=>turns.length),0,'recorded as a turn')
  const shown=await p.locator('#chat').innerText()
  assert.match(shown,/반쯤 쓴/);assert.match(shown,says);assert.equal(await p.inputValue('#q'),'질문')
  await p.locator('#chat .gate').getByRole('button',{name:'복사'}).click()
  assert.match(await p.evaluate(()=>navigator.clipboard.readText()),/반쯤 쓴/)
  assert.equal(await p.evaluate(()=>mock.chats.length),1,'sent again by itself')
  await p.evaluate(()=>mock.reply='ok')
  await p.locator('#chat .gate').getByRole('button',{name:'다시 시도'}).click()
  await p.waitForFunction(()=>turns.length===1&&!active)
  assert.equal(await p.evaluate(()=>mock.chats[1].length),1,'the broken reply was sent back')
  assert.equal(await p.locator('#chat .gate').count(),0)
 })
 await incomplete('a stream that just ends is incomplete','cut',/예기치 않게/)
 await incomplete('a half written line is incomplete','broken',/예기치 않게/)
 await test('stopping keeps what arrived, outside the history',async p=>{
  await p.evaluate(()=>mock.reply='hang')
  await p.fill('#q','질문');await p.click('#send')
  await p.locator('#chat').getByText('쓰는 중').waitFor()
  await p.click('#send');await p.waitForFunction(()=>!active)
  assert.equal(await p.evaluate(()=>turns.length),0)
  assert.match(await p.locator('#chat .gate').last().innerText(),/쓰는 중[\s\S]*중지/)
 })
 await test('a reply cut by the output limit stays out of the context until asked for',async p=>{
  await ask(p,'긴 글','length')
  assert.equal(await p.evaluate(()=>turns[0].partial),true)
  await ask(p,'다음 질문')
  assert.equal(await p.evaluate(()=>mock.chats[1].length),1,'the partial reply was sent')
  await p.evaluate(()=>{turns.pop();redraw()})
  await p.getByRole('button',{name:'다음 질문에 포함'}).click()
  await ask(p,'이어서')
  assert.equal(await p.evaluate(()=>mock.chats[2].length),3)
 })

 // U01: five menu entries; measuring sits with experiments, logs behind the state.
 const menu=p=>p.locator('.bar nav button:visible').allInnerTexts()
 await test('the menu groups models and experiments',async p=>{
  assert.deepEqual(await menu(p),['채팅','Code Agent','모델','실험','설정'])
  await p.getByRole('button',{name:'실험',exact:true}).click()
  assert.equal(await p.locator('#benchBox').isVisible(),true)
  await p.getByRole('button',{name:'모델',exact:true}).click()
  assert.equal(await p.locator('#benchBox').isVisible(),false);assert.equal(await p.locator('#perfBox').isVisible(),false)
  assert.equal(await p.locator('#load').isVisible(),true)
 })
 await test('the current state opens performance and logs',async p=>{
  await p.locator('#state').press('Enter')
  assert.equal(await p.locator('#logs').isVisible(),true);// The figures arrive with the next reading, so wait for them.
  await p.locator('#perfNow').waitFor({state:'visible'})
  await p.getByRole('button',{name:'채팅',exact:true}).click()
  await p.locator('#state').click()
  assert.equal(await p.locator('#logs').isVisible(),true,'a mouse click did not open it')
 })
 await test('on a narrow screen the status line leads there in two taps',async p=>{
  await p.setViewportSize({width:390,height:760})
  await p.locator('#state').click();await p.locator('#statusOpen').click()
  assert.equal(await p.locator('#logs').isVisible(),true)
 })
 await test('the context bar sits above the input, not under the history',async p=>{
  await p.evaluate(()=>chatContext({total:50,limit:4096,tools:0,parts:{question:50}}))
  const bar=await p.locator('#chatContext').boundingBox(),input=await p.locator('form').boundingBox()
  assert.ok(Math.abs(bar.x-input.x)<4&&bar.y<input.y,JSON.stringify([bar,input]))
 })
 await test('a narrow screen keeps chat and agent and folds the rest',async p=>{
  await p.setViewportSize({width:390,height:760})
  assert.deepEqual((await menu(p)).map(t=>t.replace(/\s*⌄/,'')),['채팅','Code Agent','더보기'])
 })
 await test('with no model the first screen leads to one',async p=>{
  await p.evaluate(()=>mock.models=[]);await p.locator('#findModel').waitFor({state:'visible',timeout:10000})
 })

 // F01: profiles bundle settings; applying shows the changes first.
 const saveProfile=(p,name)=>p.evaluate(n=>{tabs[3].click();document.querySelector('[data-tab="infer"]').click();document.querySelector('[data-profile="'+n+'"] [data-act="save"]').click()},name)
 const applyProfile=(p,name)=>p.locator('[data-profile="'+name+'"] [data-act="apply"]').click()
 await test('a profile restores what it saved, after showing the changes',async p=>{
  await p.evaluate(()=>{pref('rules','코드만 답해');pref('tools','off')});await saveProfile(p,'code')
  await p.evaluate(()=>{pref('rules','');pref('tools','on');showSwitches();mock.config={...mock.config,Temperature:1.2}})
  await p.waitForFunction(()=>data.config.Temperature===1.2)
  await p.evaluate(()=>{window.asked=[];window.confirm=t=>(asked.push(t),true)})
  await applyProfile(p,'code');await p.waitForFunction(()=>pref('rules')==='코드만 답해')
  assert.match(await p.evaluate(()=>asked[0]),/Temperature[\s\S]*1\.2[\s\S]*0\.7/)
  assert.doesNotMatch(await p.evaluate(()=>asked[0]),/새 대화/)
  assert.equal(await p.evaluate(()=>pref('tools')),'off');assert.equal(await p.evaluate(()=>mock.loads.at(-1).Temperature),.7)
 })
 await test('refusing a profile changes nothing; a reload is announced',async p=>{
  await saveProfile(p,'chat')
  await p.evaluate(()=>{pref('rules','그대로');mock.config={...mock.config,Context:8192}})
  await p.waitForFunction(()=>data.config.Context===8192)
  await p.evaluate(()=>{window.asked=[];window.confirm=t=>(asked.push(t),false)})
  await applyProfile(p,'chat')
  assert.match(await p.evaluate(()=>asked[0]),/다시 불러/)
  assert.equal(await p.evaluate(()=>pref('rules')),'그대로');assert.equal(await p.evaluate(()=>mock.loads.length),0)
 })
 await test('a profile never touches connection permissions',async p=>{
  const sent=[];p.on('request',r=>{if(r.method()==='POST'&&r.url().includes('/api/features'))sent.push(r.url())})
  await saveProfile(p,'docs');await p.evaluate(()=>{pref('rules','x');window.confirm=()=>true});await applyProfile(p,'docs')
  await p.waitForFunction(()=>pref('rules')==='')
  assert.equal(sent.length,0)
 })

 // U02: what the next question will carry, before it is sent.
 const draft=async(p,text)=>{await p.fill('#q',text);await p.locator('#sendPlan').waitFor({state:'visible'})}
 await test('the plan before sending names the model and the history, as an estimate',async p=>{
  await ask(p,'내 이름은 길동');await draft(p,'내 이름은?')
  await p.waitForFunction(()=>/이전 대화 1개/.test($('sendPlan').textContent))
  const shown=await p.locator('#sendPlan summary').innerText()
  assert.match(shown,/예상/);assert.match(shown,/mock-model/);assert.match(shown,/토큰/)
  assert.equal(await p.evaluate(()=>mock.chats.length),1,'the preview called the model')
 })
 await test('a turn taken out of the plan is not sent',async p=>{
  await ask(p,'비밀 질문');await draft(p,'다음')
  await p.locator('#sendPlan summary').click()
  await p.locator('#sendParts label',{hasText:'비밀 질문'}).locator('input').uncheck()
  await p.click('#send');await p.waitForFunction(()=>turns.length===2&&!active)
  assert.equal(await p.evaluate(()=>mock.chats[1].length),1)
  assert.doesNotMatch(await p.evaluate(()=>mock.chats[1][0].content),/비밀/)
 })
 await test('documents and instructions can be taken out',async p=>{
  await addDoc(p);await p.evaluate(()=>{pref('docs','on');pref('rules','반말로 답해');showSwitches()})
  await draft(p,'고양이 이름은?');await p.locator('#sendPlan summary').click()
  for(const text of ['cat.txt','반말로'])await p.locator('#sendParts label',{hasText:text}).locator('input').uncheck()
  await p.click('#send');await p.waitForFunction(()=>turns.length===1&&!active)
  assert.doesNotMatch(await p.evaluate(()=>mock.chats[0][0].content),/나비|반말/)
 })
 await test('turns that will not be sent are counted',async p=>{
  for(let i=0;i<6;i++)await ask(p,'질문 '+i)
  await draft(p,'그리고?')
  await p.waitForFunction(()=>/이전 대화 4개 · 제외 2개/.test($('sendPlan').textContent))
 })

 // Code Agent tasks are kept in the browser and survive a reload.
 await test('an agent task is listed and still there after a reload',async p=>{
  p.removeAllListeners('dialog');p.on('dialog',d=>d.accept(pairing))
  const agentTab=()=>p.getByRole('button',{name:'Code Agent',exact:true}).click()
  await agentTab();await p.locator('#pairProject').click();await p.locator('#connected').waitFor({state:'visible'})
  await p.fill('#goal','구조를 알려 줘');await p.press('#goal','Enter')
  await p.locator('#agentLog').getByText('답변 끝').waitFor()
  await p.locator('#taskItems .task').getByText('구조를 알려 줘').waitFor()
  // The result of a task: what changed, by whom, and how the check went.
  await p.click('#newTask')
  await p.evaluate(()=>mock.script=['@write a.txt\n```\nchanged by agent\n```','@run echo x > made.txt','작업 끝'])
  await p.fill('#testLine','exit 1');await p.locator('#autoTest').check()
  await p.fill('#retries','1')
  await p.fill('#goal','a.txt를 고쳐 줘');await p.press('#goal','Enter')
  const click=name=>p.locator('#agentLog button',{hasText:name}).last().click()
  await click('적용');await click('실행');await click('이 작업에서 자동 실행 허용')
  const card=p.locator('#agentLog .summary');await card.waitFor({timeout:20000})
  assert.match(await card.innerText(),/검증 실패 · exit 1/)
  assert.match(await card.innerText(),/고친 파일 1개 · a\.txt/)
  assert.match(await card.innerText(),/되돌릴 수 없음\) · made\.txt/)
  await card.getByRole('button',{name:'변경 검토'}).click()
  await p.locator('#reviewDiff .plus').first().waitFor()
  assert.match(await p.locator('#reviewFiles').innerText(),/a\.txt[\s\S]*복원 가능[\s\S]*made\.txt[\s\S]*명령이 바꿈/)
  await p.locator('#reviewSide').getByRole('button',{name:'작업 전체 복원'}).click()
  await p.locator('#reviewFiles').getByText('이전 상태').waitFor()
  await p.setViewportSize({width:390,height:760})
  assert.ok(await p.evaluate(()=>$('reviewDialog').scrollWidth<=$('reviewDialog').clientWidth+1),'the review is wider than a phone')
  await p.click('#reviewClose');await p.setViewportSize({width:1100,height:800})
  await p.reload();await p.waitForFunction(()=>data?.state==='준비');await agentTab()
  await p.locator('#taskItems .task').getByText('구조를 알려 줘').click()
  // With the folder still connected it opens in the log, otherwise in a dialog.
  await p.locator('#agentLog, #pastLog').getByText('답변 끝').first().waitFor()
 })

 // Documents: choose them per chat, see changes before indexing, score the search.
 await test('documents can be scoped, previewed and scored',async p=>{
  const add=(name,text)=>p.locator('#docFiles').setInputFiles({name,mimeType:'text/plain',buffer:Buffer.from(text)})
  await p.getByRole('button',{name:'설정',exact:true}).click();await p.locator('[data-tab="chat"]').click()
  await add('alpha.txt','우산은 현관 선반에 둔다');await p.locator('#docList').getByText('alpha.txt').waitFor()
  await add('beta.txt','열쇠는 서랍에 둔다');await p.locator('#docList').getByText('beta.txt').waitFor()
  await p.getByText('검색 평가',{exact:true}).click()
  await p.fill('#findCases','우산은 어디에? | 현관 선반\n열쇠는 어디에? | 금고');await p.click('#findRun')
  await p.locator('#findResult').getByText('1 / 2').waitFor()
  await p.getByRole('checkbox',{name:'이 대화에서 사용: alpha.txt'}).uncheck()
  await p.locator('#docList').getByText('2개 중 1개 사용').waitFor()
  await p.click('#findRun');await p.locator('#findResult').getByText('0 / 2').waitFor()
  assert.deepEqual(await p.evaluate(async()=>{pref('docs','on');const q=[{role:'user',content:'우산은 어디에'}];const found=(await prepare(q,'우산은 어디에'));pref('docs','off');return [found.missing,q[0].content.includes('현관')]}),['nomatch',false])
  await add('alpha.txt','우산은 베란다에 둔다 그리고 더 길어졌다')
  await p.locator('#docPlan').getByText('변경 1').waitFor()
  await p.locator('#docPlan').getByRole('button',{name:'취소'}).click()
  await p.locator('#docStatus').getByText('색인하지 않았습니다.').waitFor()
  assert.match(await p.evaluate(async()=>(await allDocs()).find(d=>d.name==='alpha.txt').chunks[0].text),/현관/)
 })

 // Bringing records in shows what would be added and never replaces any.
 await test('a backup is previewed, adds only new records and refuses bad files',async p=>{
  const give=body=>p.locator('#importHistory').setInputFiles({name:'b.json',mimeType:'application/json',buffer:Buffer.from(body)})
  const file=JSON.stringify({kind:'qook-backup',chats:[{id:'c1',time:1,turns:[{question:'가져온 질문',answer:'답',info:''}]}],docs:[{name:'g.txt',chunks:[{text:'x',line:1}]}],tasks:[{id:'t1',root:'/x',time:1,title:'가져온 작업',history:[],notes:[],entries:[{kind:'change',state:'saved',path:'a.txt',before:'1',after:'2',raw:'evil',version:'v'}]}]})
  await p.getByRole('button',{name:'설정',exact:true}).click();await p.locator('[data-tab="data"]').click()
  await give(file)
  const plan=p.locator('#importPlan');await plan.getByText('대화 · 파일에 1건, 새로 추가 1건, 중복 0건').waitFor()
  await plan.getByRole('checkbox').nth(2).check()
  await plan.getByRole('button',{name:'가져오기'}).click()
  await p.getByText('가져왔습니다: 대화 1, Code Agent 작업 1').waitFor()
  const kept=await p.evaluate(async()=>{const r=indexedDB.open(scoped('qook-agent'));const db=await new Promise(ok=>r.onsuccess=()=>ok(r.result));const all=db.transaction('tasks').objectStore('tasks').getAll();await new Promise(ok=>all.onsuccess=ok);return [all.result[0].entries[0].state,all.result[0].entries[0].raw,(await allDocs()).length,records.length]})
  assert.deepEqual(kept,['imported','',0,1])
  await give(file);await plan.getByText('대화 · 파일에 1건, 새로 추가 0건, 중복 1건').waitFor()
  await give('{"kind":"qook-backup","chats":[{"id":1}]}');await p.getByText('아무것도 바꾸지 않았습니다.').waitFor()
  assert.equal(await p.evaluate(()=>records.length),1)
 })

 // Records belong to the host they were made on.
 await test('earlier records are taken over only when the user says so',async p=>{
  await p.evaluate(async()=>{
   const done=r=>new Promise((ok,no)=>{r.onsuccess=()=>ok(r.result);r.onerror=()=>no(r.error)})
   const r=indexedDB.open('qook-local',1);r.onupgradeneeded=()=>r.result.createObjectStore('threads',{keyPath:'id'})
   const db=await done(r),tx=db.transaction('threads','readwrite')
   tx.objectStore('threads').put({id:'old',time:1,turns:[{question:'예전 질문',answer:'예전 답',info:''}]})
   await new Promise(ok=>tx.oncomplete=ok);db.close()
  })
  await p.reload();await p.locator('#legacy').waitFor({state:'visible'})
  assert.equal(await p.locator('#items').getByText('예전 질문').count(),0,'shown before the choice')
  await p.locator('#legacyYes').click()
  await p.locator('#items').getByText('예전 질문').waitFor()
  assert.equal(await p.locator('#legacy').isVisible(),false)
  // Another host at the same address sees none of it.
  await p.evaluate(()=>localStorage.setItem('qook-legacy-owner','0000000000000000'))
  await p.reload();await p.waitForFunction(()=>data?.state==='준비'&&db)
  assert.equal(await p.locator('#items').getByText('예전 질문').count(),0)
  assert.equal(await p.evaluate(()=>db.name===('qook-local@'+hostId)),true)
 })

 // Quality records are compared side by side and never ranked.
 await test('a question set is saved and two records are compared',async p=>{
  await p.getByRole('button',{name:'실험',exact:true}).click();await p.locator('#evalBox > summary').click()
  await p.fill('#evalName','기본');await p.fill('#evalItems','17*23 => 391\n수도는? => 서울\n느낌은? \n인사 => ~안녕')
  await p.locator('#evalSave').click()
  await p.locator('#evalSet option[value="기본"]').waitFor({state:'attached'})
  await p.selectOption('#evalSet','');await p.selectOption('#evalSet','기본')
  assert.equal(await p.locator('#evalItems').inputValue(),'17*23 => 391\n수도는? => 서울\n느낌은?\n인사 => ~안녕')
  const record=(id,context,verdict)=>({id,when:'2027-01-02 10:00',host:'aaaaaaaaaaaaaaaa',hostName:'다른 PC',model:'m-Q4_K_M.gguf',quant:'Q4_K_M',context,temperature:0,runs:1,setName:'기본',setVersion:'abc',items:[{question:'17*23',expected:'391',kind:'number'}],answers:[{item:0,run:0,text:verdict==='wrong'?'400 <b>x</b>':'391',verdict,format:true}],outputPerSecond:10})
  await p.locator('#evalImport').setInputFiles({name:'r.json',mimeType:'application/json',buffer:Buffer.from(JSON.stringify({kind:'qook-experiments',results:[record('one',4096,'correct'),record('two',8192,'wrong')]}))})
  await p.locator('.evalRecord').nth(1).waitFor()
  assert.equal(await p.locator('.evalRecord [data-act="again"]').first().isDisabled(),true,'an imported record could be run')
  await p.locator('.evalRecord input').nth(0).check();await p.locator('.evalRecord input').nth(1).check()
  const out=p.locator('#evalCompare')
  await out.getByText('다른 조건 1개').waitFor()
  await out.locator('summary').getByText('오답 원문').click()
  assert.match(await out.innerText(),/400 <b>x<\/b>/)
  assert.doesNotMatch(await out.innerText(),/순위|1위/)
 })

 // A question that finds the engine taken is told why and may wait.
 await test('a busy engine says why and offers to wait in line',async p=>{
  await p.evaluate(()=>{const real=window.fetch;window.asked=[];window.fetch=async(url,...rest)=>{
   if(String(url).startsWith('/api/chat')){asked.push(String(url))
    if(!String(url).includes('wait='))return new Response(JSON.stringify({error:{code:'busy',message:'다른 요청을 처리하고 있습니다',retryable:true}}),{status:409})}
   return real(url,...rest)}})
  await p.fill('#q','바쁠 때 질문');await p.click('#send')
  await p.getByText('다른 요청을 처리하고 있습니다').waitFor()
  assert.equal(await p.locator('#q').inputValue(),'바쁠 때 질문','the question was lost')
  await p.getByRole('button',{name:'순서 기다려 보내기'}).click()
  await p.waitForFunction(()=>turns.length===1)
  assert.match(await p.evaluate(()=>asked.at(-1)),/wait=[0-9a-f-]{10,}/)
  assert.equal(await p.locator('.gate').count(),0)
 })

 // The key stays hidden until asked, and the check runs on the host.
 await test('connections hide the key and report a check',async p=>{
  p.removeAllListeners('dialog');p.on('dialog',d=>d.accept())
  await p.getByRole('button',{name:'설정',exact:true}).click();await p.locator('[data-tab="links"]').click()
  await p.locator('#apiOn').check();await p.locator('#keyRow').waitFor({state:'visible'})
  assert.match(await p.locator('#apiInfo').innerText(),/API key: [0-9a-f]{4}••••/)
  await p.locator('#keyShow').click()
  const first=(await p.locator('#apiInfo').innerText()).match(/API key: ([0-9a-f]+)/)[1]
  await p.locator('#keyNew').click();await p.getByText('새 키를 만들었습니다.').waitFor()
  assert.notEqual((await p.locator('#apiInfo').innerText()).match(/API key: ([0-9a-f]+)/)[1],first)
  await p.locator('#linkCheck').click();await p.locator('#linkChecks li').nth(2).waitFor()
  assert.match(await p.locator('#linkChecks').innerText(),/모델 목록 · /)
  assert.match(await p.locator('#linkState').innerText(),/모델 미선택|받을 수 있음|사용 중/)
  assert.doesNotMatch(await p.locator('#linkLog').textContent(),new RegExp(first))
 })

 await browser.close()
 assert.deepEqual(errors,[])
 for(const f of failures)console.log('FAIL '+f)
 console.log(passed+' passed, '+failures.length+' failed (made-up engine, no model)')
 if(failures.length)process.exitCode=1
}

;(async()=>{
 const dir=fs.mkdtempSync(path.join(os.tmpdir(),'qook-screen-'))
 const port=await freePort(),address='127.0.0.1:'+port
 const binary=path.join(dir,'qook-screen'+(process.platform==='win32'?'.exe':''))
 execFileSync(process.env.GO||'go',['build','-ldflags','-X main.addr='+address,'-o',binary,'.'],{cwd:__dirname,stdio:'inherit'})
 // With arguments the server opens no browser of its own. The project is an
 // empty folder that only the agent test connects to.
 const project=path.join(dir,'project');fs.mkdirSync(project)
 fs.writeFileSync(path.join(project,'a.txt'),'hello\n')
 const server=spawn(binary,['--project',project],{cwd:dir,stdio:['ignore','pipe','ignore']})
 let output='';server.stdout.on('data',d=>output+=d)
 const stopped=new Promise(ok=>server.on('exit',ok))
 try{
  for(let i=0;;i++){
   try{await fetch('http://'+address);break}catch(e){if(i>100)throw e;await new Promise(ok=>setTimeout(ok,100))}
  }
  await run('http://'+address,output.match(/pairing code:\s*(\S+)/)?.[1]||'')
 }finally{
  server.kill();await stopped
  fs.rmSync(dir,{recursive:true,force:true})
 }
})().catch(e=>{console.error(e);process.exit(1)})
