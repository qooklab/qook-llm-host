// Parsing, editing and context budgeting of the project agent.
// Run with: node agent-core-test.cjs
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict')
const agent=fs.readFileSync(__dirname+'/agent.js','utf8')
const context={}
vm.runInNewContext(agent.slice(0,agent.indexOf('// Browser-owned'))+fs.readFileSync(__dirname+'/agentcore.js','utf8')
 +';Object.assign(globalThis,{tokens,clip,parseAction,applyEdits,diffLines,buildMessages,parseRange,failureSignature,diffHunks,applyChosen,earlierAsks,unsentEdit})',context)
const {tokens,clip,parseAction,applyEdits,diffLines,buildMessages,parseRange,failureSignature,diffHunks,applyChosen}=context
const turn=(n,more)=>({question:'q'+n,answer:'a'+n,...more})
const six=[0,1,2,3,4,5].map(n=>turn(n))
assert.equal(context.earlierAsks(six.slice(0,4),4,300),'')
assert.equal(context.earlierAsks(six,4,300),'- q0\n- q1')
assert.equal(context.earlierAsks(six,4,2),'- q1')
assert.equal(context.earlierAsks([turn(0,{cut:true}),...six.slice(1)],4,300),'- q1')
const plain=x=>JSON.parse(JSON.stringify(x))
assert.equal(tokens('abcdef'),2)
assert.equal(clip('한글abc',2),'한글')

assert.equal(parseAction('The tests live in one file.').tool,'answer')
assert.equal(parseAction('<think>@run rm</think>Done.').text,'Done.')
assert.deepEqual(plain(parseAction('Let me look.\n\x60\x60\x60\n@read \x60./src/a.py\x60\n\x60\x60\x60')),{tool:'read',arg:'src/a.py',note:'Let me look.'})
assert.equal(parseAction('@run\n\x60\x60\x60sh\ngo test ./...\n\x60\x60\x60').arg,'go test ./...')
const edit=parseAction('@edit a.py\n<<<<<<< SEARCH\nx=1\n=======\nx=2\n>>>>>>> REPLACE\n')
assert.deepEqual(plain(edit.hunks),[{search:'x=1',replace:'x=2'}])
const fences=parseAction('@edit a.py\n\x60\x60\x60old\nx=1\n\x60\x60\x60\n\x60\x60\x60new\nx=2\n\x60\x60\x60')
assert.deepEqual(plain(fences.hunks),[{search:'x=1',replace:'x=2'}])
assert.equal(parseAction('@write a.py\n\x60\x60\x60python\nprint(1)\n\x60\x60\x60\nThat is all.').content,'print(1)\n')
assert.deepEqual(plain(parseRange('a.go:10-20')),{path:'a.go',from:10,to:20})

assert.equal(applyEdits('a\n  x=1\nb',[{search:'x=1',replace:'x=$&'}]),'a\n  x=$&\nb')
assert.equal(applyEdits('def f():\n    return 1\n',[{search:'def f():\n  return 1',replace:'def f():\n    return 2'}]),'def f():\n    return 2\n')
assert.equal(applyEdits('',[{search:'',replace:'new'}]),'new\n')
assert.throws(()=>applyEdits('x\nx',[{search:'x',replace:'y'}]),/several/)
assert.throws(()=>applyEdits('x',[{search:'z',replace:'y'}]),/not found/)
assert.throws(()=>applyEdits('x',[{search:'',replace:'y'}]),/not empty|is not/)
assert.throws(()=>applyEdits('x',[]),/No old/)

assert.deepEqual(plain(diffLines('a\nb\nc','a\nB\nc')),[[' ','a'],['-','b'],['+','B'],[' ','c']])

assert.equal(failureSignature('--- FAIL: TestA (0.01s)\n    a_test.go:12: expected 3, got 4\nFAIL 0.3s'),failureSignature('--- FAIL: TestA (0.07s)\n    a_test.go:14: expected 3, got 4\nFAIL 1.9s'))
assert.notEqual(failureSignature('error: x is undefined'),failureSignature('error: y is undefined'))

const two=diffLines('a\nb\nc\nd\n','A\nb\nc\nD\n')
assert.equal(diffHunks(two).length,2)
assert.equal(applyChosen(two,[0,1]),'A\nb\nc\nD\n')
assert.equal(applyChosen(two,[1]),'a\nb\nc\nD\n')
assert.equal(applyChosen(two,[]),'a\nb\nc\nd\n')

const history=[]
for(let i=0;i<10;i++)history.push({role:'user',content:'u'+i+' '+'a'.repeat(300)},{role:'assistant',content:'r'+i})
history.push({role:'user',content:'last'})
const sent=buildMessages('SYSTEM',history,450)
assert.ok(sent.length<history.length&&sent.length%2===1)
assert.ok(sent[0].content.startsWith('SYSTEM\n\n'))
assert.ok(sent.at(-1).content.endsWith('last'))
assert.deepEqual(plain(sent.map(m=>m.role)),plain(sent.map((_,i)=>i%2?'assistant':'user')))
assert.ok(sent.reduce((n,m)=>n+tokens(m.content),0)<=470)
console.log('Agent core checks passed.')
