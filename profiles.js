// Run profiles: model, context, temperature, instructions and tool use saved per
// purpose. A profile never changes what can reach this computer or the network.
;(()=>{
if(isRemote)return $('profiles').remove()
const kinds=()=>[['chat',say('일반 대화','General chat')],['code',say('코딩','Coding')],['docs',say('문서 질의','Documents')]]
const stored=()=>{try{return JSON.parse(localStorage.getItem('qook-profiles'))||{}}catch{return {}}}
const current=()=>({model:data.config.Model,context:data.config.Context,temperature:data.config.Temperature,
 rules:pref('rules'),preset:pref('preset'),tools:pref('tools')==='on',docs:pref('docs')==='on',strict:pref('strict')==='on'})
const fields=()=>[['model',say('모델','Model')],['context',say('문맥 길이','Context')],['temperature','Temperature'],['rules',say('내 지침','Instructions')],
 ['preset',say('역할','Role')],['tools',say('도구 사용','Tools')],['docs',say('내 문서','Documents')],['strict',say('문서 근거만','Documents only')]]
const shown=v=>v===true?say('켬','on'):v===false?say('끔','off'):v===''?say('없음','none'):String(v).length>60?String(v).slice(0,60)+'…':String(v)
const tell=text=>$('profileNote').textContent=text
function draw(){
 const all=stored()
 $('profileList').replaceChildren(...kinds().map(([id,name])=>{
  const p=all[id],row=node('div','','row'),save=node('button',say('지금 설정 저장','Save current')),apply=node('button',say('적용','Apply'))
  row.dataset.profile=id;save.type=apply.type='button';save.dataset.act='save';apply.dataset.act='apply';apply.disabled=!p
  save.onclick=()=>{
   if(!data?.config.Model)return tell(say('먼저 모델을 불러오세요.','Load a model first.'))
   localStorage.setItem('qook-profiles',JSON.stringify({...stored(),[id]:current()}));draw();tell(name+' · '+say('저장했습니다.','Saved.'))
  }
  apply.onclick=()=>use(id,name)
  row.append(node('strong',name),node('small',p?[p.model,p.context,'T '+p.temperature,p.tools&&say('도구','tools'),p.docs&&(p.strict?say('문서만','documents only'):say('문서','documents'))].filter(Boolean).join(' · '):say('저장한 설정 없음','Nothing saved')),save,apply)
  return row
 }))
}
async function use(id,name){
 const p=stored()[id];if(!p)return
 if(active||agentBusy||!data||['로딩','생성 중','측정 중'].includes(data.state))return tell(say('현재 작업이 끝난 뒤 적용하세요.','Wait until the current task finishes.'))
 if(!data.models.includes(p.model))return tell(say('저장한 모델이 없습니다: ','The saved model is not installed: ')+p.model)
 const now=current(),changes=fields().filter(([k])=>now[k]!==p[k]).map(([k,label])=>label+': '+shown(now[k])+' → '+shown(p[k]))
 if(!changes.length)return tell(say('바뀌는 설정이 없습니다.','Nothing would change.'))
 const reload=p.model!==now.model||p.context!==now.context
 if(!confirm(name+' '+say('프로필을 적용할까요?','profile: apply?')+'\n\n'+changes.join('\n')+'\n\n'+(reload
  ?say('모델을 다시 불러오고 새 대화를 시작합니다.','The model is reloaded and a new conversation starts.')
  :say('대화는 유지됩니다.','The conversation is kept.'))+'\n'+say('외부 연결 설정은 바꾸지 않습니다.','Connection settings are not changed.')))return
 if((reload||p.temperature!==now.temperature)&&!await applyConfig({Model:p.model,Context:p.context,Temperature:p.temperature}))
  return tell(say('모델 설정을 적용하지 못해 아무것도 바꾸지 않았습니다.','The model settings failed, so nothing was changed.'))
 for(const k of ['rules','preset'])pref(k,p[k])
 for(const k of ['tools','docs','strict'])pref(k,p[k]?'on':'off')
 $('rules').value=p.rules;$('preset').value=p.preset;showSwitches()
 tell(name+' · '+say('적용했습니다.','Applied.'))
}
draw()
$('lang').addEventListener('click',draw)
})()
