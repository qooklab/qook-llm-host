// Every Korean string in the static page must have an English form.
// Run with: node i18n-test.cjs
const fs=require('node:fs'),vm=require('node:vm'),assert=require('node:assert/strict')
const source=fs.readFileSync(__dirname+'/language.js','utf8')
const context={localStorage:{getItem:()=>'en'}}
vm.runInNewContext(source.slice(0,source.indexOf('const originalUI'))+';globalThis.tr=tr',context)
const page=fs.readFileSync(__dirname+'/index.html','utf8')
const markup=page.slice(page.indexOf('<header'),page.indexOf('<script>'))
 .replace(/<(script|style|textarea|code|pre)\b[\s\S]*?<\/\1>/g,'')
const texts=[...markup.split(/<[^>]*>/),...[...markup.matchAll(/(?:placeholder|aria-label)="([^"]*)"/g)].map(m=>m[1])]
// Messages written as literals in the chat script and page script.
for(const code of [fs.readFileSync(__dirname+'/chat.js','utf8'),page.slice(page.indexOf('<script>'))])
 for(const m of code.matchAll(/(?:note|Error)\('([^'\n]*)'\)/g))texts.push(m[1])
const korean=/[가-힣]/
// The benchmark prompt is kept as run, and the language switch names both languages.
const kept=t=>t.startsWith('다음 8개')||t==='English / 한국어'
const missing=[...new Set(texts.map(t=>t.trim()).filter(t=>korean.test(t)&&!kept(t)&&korean.test(context.tr(t))))]
assert.deepEqual(missing,[],'Add these to language.js')
console.log('All static page text has an English form.')
