// Context budgeting of the Code Agent. Run with: node budget-test.cjs
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict')
const source=fs.readFileSync(__dirname+'/agent.js','utf8')
const context={}
vm.runInNewContext(source.slice(0,source.indexOf('// Browser-owned'))+';Object.assign(globalThis,{tokens,clip,rewriteRoom})',context)
const {tokens,clip,rewriteRoom}=context
assert.equal(tokens('abcdef'),2)
assert.equal(tokens('한글'),2)
assert.equal(clip('abcdef',1),'abc')
assert.equal(clip('한글abc',2),'한글')
const code=n=>'a'.repeat(n)
assert.ok(rewriteRoom(code(9000),code(9000),8192)>0,'3,000 token file fits')
assert.ok(rewriteRoom(code(15000),code(15000),8192)<0,'5,000 token file does not')
assert.ok(rewriteRoom('가'.repeat(5000),'가'.repeat(5000),8192)<0,'Korean costs more per character')
assert.ok(rewriteRoom('new file task','',1024)>0,'new files work at the smallest context')
console.log('Context budget checks passed.')
