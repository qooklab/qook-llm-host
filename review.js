// How a Code Agent task ended: a card with the verdict of the check, and a
// window with the files, what changed in each and what can still be restored.
function taskReview({make,ui,request,restore,commit}){
const el=id=>document.getElementById(id)
const verdicts=()=>({none:ui('검증 미실행','Not checked'),passed:ui('검증 통과','Check passed'),failed:ui('검증 실패','Check failed'),cancelled:ui('검증 취소','Check cancelled')})
const commandNote=()=>ui('명령 실행이 바꾼 파일 (앱이 되돌릴 수 없음)','Changed by commands (the app cannot restore these)')
function verdict(e){
 const box=make('div','','verdict '+e.verify)
 box.append(make('strong',verdicts()[e.verify]+(e.line?' · '+e.line:'')))
 if(e.verify==='failed'&&e.output)box.append(make('pre',e.output,'console'))
 return box
}
function card(e,readonly,task){
 const card=make('div','','card summary')
 card.append(make('strong',ui('작업 결과','Task result')),verdict(e))
 if(e.files.length)card.append(make('small',ui('고친 파일 ','Edited ')+e.files.length+ui('개',' file(s)')+' · '+e.files.map(f=>f.path).join(', ')))
 if(e.byCommand.length)card.append(make('small',commandNote()+' · '+e.byCommand.join(', ')))
 if(readonly)return card
 const row=make('div','','row'),open=make('button',ui('변경 검토','Review changes')),pick=make('button',ui('커밋할 파일 선택','Choose files to commit'))
 open.onclick=()=>show(e,task)
 pick.onclick=()=>commit([...e.files.map(f=>f.path),...e.byCommand])
 row.append(open,pick);card.append(row)
 return card
}
async function show(e,task){
 const point=(await request('checkpoints')).find(c=>c.id===task)
 const state={changed:ui('복원 가능','Can be restored'),restored:ui('이전 상태','As before'),conflict:ui('이후에 수정됨 · 덮어쓰지 않음','Changed since · left alone')}
 const items=[...e.files.map(f=>({...f,kept:point?.files.find(x=>x.path===f.path)})),...e.byCommand.filter(p=>!e.files.some(f=>f.path===p)).map(path=>({path,command:true}))]
 const pick=item=>{
  for(const b of el('reviewFiles').children)b.setAttribute('aria-current',String(b.dataset.path===item.path))
  if(item.command){el('reviewDiff').replaceChildren(make('p',ui('명령이 바꾼 파일은 전 내용을 보관하지 않아 비교할 수 없습니다. Git 화면에서 확인하세요.','The earlier content of files changed by a command is not kept. Check them in Git.')));return}
  const rows=diffLines(item.before,item.after),pre=make('pre','','diff'),near=i=>rows.slice(Math.max(0,i-3),i+4).some(r=>r[0]!==' ')
  let gap=false
  rows.forEach(([mark,line],i)=>{
   if(!near(i)){if(!gap)pre.append(make('span','⋯','gap'));gap=true;return}
   gap=false;pre.append(make('span',mark+' '+line,mark==='+'?'plus':mark==='-'?'minus':''))
  })
  el('reviewDiff').replaceChildren(pre)
 }
 el('reviewFiles').replaceChildren(...items.map(item=>{
  const b=make('button');b.type='button';b.dataset.path=item.path
  b.append(make('span',item.path),make('small',item.command?ui('명령이 바꿈','By a command'):(item.isNew?ui('새 파일 · ','New · '):'')+(state[item.kept?.state]||ui('복원 지점 없음','No restore point'))))
  b.onclick=()=>pick(item);return b
 }))
 const side=[verdict(e),make('h4',ui('복원 범위','What can be restored'))]
 const open=items.filter(i=>i.kept?.state==='changed')
 side.push(make('p',ui('고친 파일 중 '+open.length+'개를 작업 전으로 되돌릴 수 있습니다. 그 뒤에 수정한 파일은 덮어쓰지 않습니다.',open.length+' edited file(s) can go back to how they were. Files changed since are left alone.')))
 if(open.length){const b=make('button',ui('작업 전체 복원','Restore the whole task'),'undo');b.type='button';b.onclick=async()=>{await restore(point,[]);await show(e,task)};side.push(b)}
 if(e.byCommand.length)side.push(make('p',commandNote()+': '+e.byCommand.join(', ')))
 side.push(make('small',ui('새로 생기거나 지워진 파일 중 제외 폴더와 큰 파일은 추적하지 않습니다.','Excluded folders and large files are not tracked.')))
 el('reviewSide').replaceChildren(...side)
 if(items.length)pick(items[0]);else el('reviewDiff').replaceChildren(make('p',ui('바뀐 파일이 없습니다.','No files changed.')))
 if(!el('reviewDialog').open)el('reviewDialog').showModal()
}
el('reviewClose').onclick=()=>el('reviewDialog').close()
return {card}
}
