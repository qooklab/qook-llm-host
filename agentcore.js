// Pure parts of the project agent: reading a model reply, applying edits, diffs
// and fitting the conversation into the context. No DOM and no file access here.

// Small local models break JSON tool calls often, so each command is one plain line.
function parseAction(reply){
 const text=reply.replace(/<think>[\s\S]*?<\/think>/g,'').replace(/\r\n?/g,'\n')
 const m=text.match(/^[ \t`*]*@(list|search|read|run|edit|write)\b[ \t:]*(.*)$/m)
 if(!m)return {tool:'answer',text:text.trim()}
 const tool=m[1],note=text.slice(0,m.index).replace(/\x60{3}\w*\s*$/,'').trim()
 const body=text.slice(m.index+m[0].length+1)
 let arg=m[2].trim().replace(/[\x60*]+$/,'').trim()
 if(tool==='read'||tool==='edit'||tool==='write')arg=arg.replace(/^["'\x60]+|["'\x60]+$/g,'').replace(/^\.\//,'')
 const action={tool,arg,note}
 if(tool==='run'&&!arg)action.arg=(body.split('\n').find(l=>l.trim()&&!/^\s*\x60{3}/.test(l))||'').trim()
 if(tool==='edit'){
  const hunk=/^<{5,}[^\n]*\n([\s\S]*?)^={5,}[^\n]*\n([\s\S]*?)^>{5,}[^\n]*$/gm
  // The requested form is a pair of fences; conflict markers are accepted too.
  const fenced=/^\x60{3}old[^\n]*\n([\s\S]*?)^\x60{3}[ \t]*\n\s*^\x60{3}new[^\n]*\n([\s\S]*?)^\x60{3}[ \t]*$/gm
  let found=[...body.matchAll(fenced)]
  if(!found.length)found=[...body.matchAll(hunk)]
  action.hunks=found.map(x=>({search:x[1].replace(/\n$/,''),replace:x[2].replace(/\n$/,'')}))
 }
 if(tool==='write'){
  // Markdown may contain its own fences, so take everything up to the last one.
  const fence=arg.endsWith('.md')?/^\s*\x60{3}[^\n]*\n([\s\S]*)\n[ \t]*\x60{3}/:/^\s*\x60{3}[^\n]*\n([\s\S]*?)\n[ \t]*\x60{3}/
  const found=body.match(fence)
  action.content=(found?found[1]:body.replace(/\n+$/,''))+'\n'
 }
 return action
}

// An answer that carries a change but no command line: an old/new pair, or a
// code block introduced by a file name. Small models do this, and nothing is saved.
function unsentEdit(reply){
 const text=reply.replace(/<think>[\s\S]*?<\/think>/g,'').replace(/\r\n?/g,'\n')
 return /^\x60{3}old\b[\s\S]*^\x60{3}new\b/m.test(text)||/[\w-]+\.[A-Za-z]{1,5}\b[^\n]*\n(?:[^\n]*\n){0,2}\x60{3}(?!sh\b|bash\b|powershell\b|console\b)\w+\n/.test(text)
}

// Each SEARCH must point at exactly one place. Indentation drift is tolerated
// only when the trimmed lines still identify a single block.
function applyEdits(text,hunks){
 if(!hunks.length)throw Error('No old/new block found.')
 for(const {search,replace} of hunks){
  if(!search){
   if(text)throw Error('SEARCH is empty but the file is not.')
   text=replace+'\n';continue
  }
  const first=text.indexOf(search)
  if(first>=0){
   if(text.indexOf(search,first+1)>=0)throw Error('SEARCH matches several places. Include more surrounding lines.')
   text=text.slice(0,first)+replace+text.slice(first+search.length);continue
  }
  const lines=text.split('\n'),wanted=search.split('\n').map(l=>l.trim()),hits=[]
  for(let i=0;i+wanted.length<=lines.length;i++)if(wanted.every((l,j)=>lines[i+j].trim()===l))hits.push(i)
  if(hits.length!==1)throw Error(hits.length?'SEARCH matches several places. Include more surrounding lines.':'SEARCH text was not found. Read the file again and copy the lines exactly.')
  lines.splice(hits[0],wanted.length,...replace.split('\n'))
  text=lines.join('\n')
 }
 return text
}

// Line diff as [mark, line] pairs, mark being ' ', '-' or '+'.
function diffLines(before,after){
 const a=before?before.split('\n'):[],b=after?after.split('\n'):[]
 let head=0,tail=0
 while(head<a.length&&head<b.length&&a[head]===b[head])head++
 while(tail<a.length-head&&tail<b.length-head&&a[a.length-1-tail]===b[b.length-1-tail])tail++
 const x=a.slice(head,a.length-tail),y=b.slice(head,b.length-tail),mid=[]
 if(x.length*y.length>4e6)mid.push(...x.map(l=>['-',l]),...y.map(l=>['+',l]))
 else{
  const w=y.length+1,t=new Int32Array((x.length+1)*w)
  for(let i=x.length-1;i>=0;i--)for(let j=y.length-1;j>=0;j--)
   t[i*w+j]=x[i]===y[j]?t[(i+1)*w+j+1]+1:Math.max(t[(i+1)*w+j],t[i*w+j+1])
  let i=0,j=0
  while(i<x.length||j<y.length){
   if(i<x.length&&j<y.length&&x[i]===y[j]){mid.push([' ',x[i]]);i++;j++}
   else if(i<x.length&&(j===y.length||t[(i+1)*w+j]>=t[i*w+j+1]))mid.push(['-',x[i++]])
   else mid.push(['+',y[j++]])
  }
 }
 return [...a.slice(0,head).map(l=>[' ',l]),...mid,...a.slice(a.length-tail).map(l=>[' ',l])]
}

// history alternates user/assistant and ends with a user message. The newest
// pairs are kept; the instructions always travel with the first one sent.
function buildMessages(system,history,budget){
 let room=budget-tokens(system)
 const last=history.at(-1),kept=[{role:last.role,content:clip(last.content,Math.max(100,room))}]
 room-=tokens(kept[0].content)
 for(let i=history.length-3;i>=0;i-=2){
  const cost=tokens(history[i].content)+tokens(history[i+1].content)+16
  if(cost>room)break
  room-=cost
  kept.unshift(history[i],history[i+1])
 }
 kept[0]={role:'user',content:system+'\n\n'+kept[0].content}
 return kept
}

// The changed blocks of a diff, as [first,end) row ranges.
function diffHunks(rows){
 const out=[]
 for(let i=0;i<rows.length;i++){
  if(rows[i][0]===' ')continue
  const first=i
  while(i<rows.length&&rows[i][0]!==' ')i++
  out.push([first,i])
 }
 return out
}
// The text with only the chosen blocks applied.
function applyChosen(rows,chosen){
 const hunks=diffHunks(rows),lines=[]
 rows.forEach(([mark,line],i)=>{
  const h=hunks.findIndex(([a,b])=>i>=a&&i<b),take=h<0||chosen.includes(h)
  if(mark===' '||mark==='+'&&take||mark==='-'&&!take)lines.push(line)
 })
 return lines.join('\n')
}

// What a failed run is about, without the parts that differ between two runs of
// the same failure, such as durations, addresses and line numbers.
function failureSignature(output){
 const lines=output.replace(/\r/g,'').split('\n').filter(l=>l.trim())
 const telling=lines.filter(l=>/error|fail|assert|panic|exception|expected|undefined|cannot|not found/i.test(l))
 return (telling.length?telling:lines.slice(-20)).map(l=>l.trim().replace(/0x[0-9a-f]+/gi,'X').replace(/\d+(\.\d+)?/g,'N')).slice(0,40).join('\n')
}

// "path" or "path:10-40".
function parseRange(arg){
 const m=arg.match(/^(.*?):(\d+)(?:-(\d+))?$/)
 return m?{path:m[1],from:+m[2],to:m[3]?+m[3]:Infinity}:{path:arg,from:1,to:Infinity}
}

// What the user said in turns that no longer fit the recent window, current
// topic only, quoted as written. The newest stay when the budget runs out.
function earlierAsks(turns,recent,budget){
 let start=turns.length
 while(start>0&&!turns[start-1].cut)start--
 const lines=[]
 let used=0
 for(let i=turns.length-recent-1;i>=start;i--){
  const line='- '+clip(turns[i].question.replace(/\s+/g,' '),60)
  used+=tokens(line);if(used>budget)break
  lines.unshift(line)
 }
 return lines.join('\n')
}

// How a run ended. The check is "passed" or "failed" only when the command that
// checks really ran after the last change; skipping or stopping is "cancelled".
function taskOutcome(run,autoLine,testLine,aborted){
 const files=new Map(),byCommand=new Set()
 let verify='none',line='',output=''
 for(const e of run){
  if(e.kind==='change'&&e.state==='saved'){
   const first=files.get(e.path)
   files.set(e.path,{path:e.path,isNew:first?first.isNew:e.isNew,before:first?first.before:e.before,after:e.after})
   // An earlier result says nothing about this change.
   verify='none';line='';output=''
  }
  if(e.kind!=='command')continue
  for(const path of e.changed||[])byCommand.add(path)
  if(e.line!==autoLine&&e.line!==testLine)continue
  line=e.line
  if(e.state!=='done'){verify='cancelled';continue}
  verify=e.exit===0?'passed':'failed';output=String(e.output||'').slice(-3000)
 }
 if(aborted&&verify==='none'&&files.size&&autoLine){verify='cancelled';line=autoLine}
 if(!files.size&&!byCommand.size&&!line)return null
 return {verify,line,output,files:[...files.values()],byCommand:[...byCommand]}
}
