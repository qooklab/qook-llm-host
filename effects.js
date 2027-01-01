// Pointer effects in the manner of qook VQD: a dot that opens into a ring over
// controls, a lens while the button is held, magnetic actions and a scroll mark.
;(()=>{
const root=document.documentElement
const add=(tag,id,...children)=>{const x=document.createElement(tag);x.id=id;x.setAttribute('aria-hidden','true');x.append(...children);document.body.append(x);return x}
const dot=add('div','cursor',document.createElement('i'))
const mark=add('div','scrollMark')
const marks=[]
for(let y=64;y<2200;y+=64){const n=document.createElement('b');n.textContent=y;n.style.top=y+'px';marks.push(n)}
add('div','ruler',...marks);add('div','rail',mark);const bar=add('div','reading')

const still=matchMedia('(prefers-reduced-motion:reduce)'),fine=matchMedia('(hover:hover) and (pointer:fine)')
let wanted=true
try{wanted=localStorage.getItem('qook-fx')!=='off'}catch{}
const live=()=>wanted&&fine.matches&&!still.matches
const box=document.getElementById('fx')
box.checked=wanted
box.onchange=()=>{wanted=box.checked;try{localStorage.setItem('qook-fx',wanted?'on':'off')}catch{};if(!live())clear()}

const controls='button,a[href],select,summary,label,input[type=checkbox],.grip'
const typing='textarea,input:not([type=checkbox]),[contenteditable]'
let magnet,timer,from
function release(){if(magnet){magnet.style.translate='';magnet=null}}
function inspect(on){
 clearTimeout(timer);from=null
 dot.toggleAttribute('data-inspect',on);root.toggleAttribute('data-inspect',on)
}
function clear(){release();inspect(false);dot.removeAttribute('data-on')}
addEventListener('pointermove',e=>{
 if(e.pointerType!=='mouse'||!live())return
 const t=e.target
 dot.style.translate=e.clientX+'px '+e.clientY+'px'
 dot.toggleAttribute('data-on',!t.closest(typing))
 dot.toggleAttribute('data-over',!!t.closest(controls))
 // A drag before the lens opens is a text selection, so leave it alone.
 if(from&&!dot.hasAttribute('data-inspect')&&Math.hypot(e.clientX-from.x,e.clientY-from.y)>6)inspect(false)
 const pull=t.closest('.go:not(:disabled),#send:not(:disabled),#projectSend:not(:disabled)')
 if(pull!==magnet)release()
 if(pull){
  magnet=pull
  const r=pull.getBoundingClientRect(),near=v=>Math.max(-4,Math.min(4,v*.14))
  pull.style.translate=near(e.clientX-r.x-r.width/2)+'px '+near(e.clientY-r.y-r.height/2)+'px'
 }
})
addEventListener('pointerdown',e=>{
 if(e.button||e.pointerType!=='mouse'||!live()||e.target.closest(controls+','+typing+',dialog'))return
 from={x:e.clientX,y:e.clientY}
 timer=setTimeout(()=>{getSelection().removeAllRanges();inspect(true)},280)
})
addEventListener('pointerup',()=>inspect(false))
addEventListener('pointercancel',()=>inspect(false))
addEventListener('blur',clear)
root.addEventListener('pointerleave',clear)
// Scroll events do not bubble; capture them from whichever pane is moving.
function progress(el){
 const room=el.scrollHeight-el.clientHeight,at=room>0?el.scrollTop/room:0
 mark.style.top=at*100+'%';bar.style.scale=at+' 1'
}
document.addEventListener('scroll',e=>{
 const el=e.target===document?document.scrollingElement:e.target
 if(el.matches('section,html'))progress(el)
},true)
for(const tab of document.querySelectorAll('.bar nav button'))tab.addEventListener('click',()=>setTimeout(()=>{
 const open=document.querySelector('section:not([hidden])');if(open)progress(open)
}))
})()
