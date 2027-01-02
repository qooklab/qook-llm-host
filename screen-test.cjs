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
  state:'준비',config:{Model:'mock-model.gguf',Context:4096,Temperature:0.7}}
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
   return Response.json({...s,state:mock.state,config:{...mock.config},models:['mock-model.gguf','other-model.gguf'],device:'mock',vision:false})
  }
  if(at==='/api/load'){
   const want=JSON.parse(options.body);mock.loads.push(want)
   if(mock.loadStatus)return new Response('',{status:mock.loadStatus})
   if(mock.loadFails)mock.state='오류';else{mock.state='준비';mock.config=want}
   return new Response('',{status:202})
  }
  if(at.startsWith('/api/chat')){
   mock.chats.push(JSON.parse(options.body))
   const kind=mock.reply,parts=[...replies[kind]],encoder=new TextEncoder()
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

 // Code Agent tasks are kept in the browser and survive a reload.
 await test('an agent task is listed and still there after a reload',async p=>{
  p.removeAllListeners('dialog');p.on('dialog',d=>d.accept(pairing))
  const agentTab=()=>p.getByRole('button',{name:'Code Agent',exact:true}).click()
  await agentTab();await p.locator('#pairProject').click();await p.locator('#connected').waitFor({state:'visible'})
  await p.fill('#goal','구조를 알려 줘');await p.press('#goal','Enter')
  await p.locator('#agentLog').getByText('답변 끝').waitFor()
  await p.locator('#taskItems .task').getByText('구조를 알려 줘').waitFor()
  await p.reload();await p.waitForFunction(()=>data?.state==='준비');await agentTab()
  await p.locator('#taskItems .task').getByText('구조를 알려 줘').click()
  // With the folder still connected it opens in the log, otherwise in a dialog.
  await p.locator('#agentLog, #pastLog').getByText('답변 끝').first().waitFor()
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
