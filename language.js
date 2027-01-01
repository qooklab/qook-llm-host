let english=false
try{english=localStorage.getItem('qook-lang')==='en'}catch{}
const labels={
'새 주제':'New topic','다음 질문부터 앞 대화를 보내지 않습니다':'Leave the earlier chat out of the next question','여기부터 새 주제 · 위 대화는 모델에 보내지 않습니다':'New topic · nothing above is sent to the model','이전 대화 참고 안 함':'No earlier turns used','화면':'Display','마우스 효과':'Pointer effects','작업 기록':'Task history','＋ 새 작업':'＋ New task','닫기':'Close',
'효과음':'Sound effects','입력창 높이 조절':'Resize the input box','새 작업':'New task','하고 싶은 일을 말해 주세요. 파일은 알아서 찾아 읽고, 저장과 명령 실행은 먼저 확인받습니다.':'Describe what you want. The agent finds and reads files itself, and asks before saving or running anything.','이 프로젝트의 구조를 설명해 줘':'Explain how this project is put together','버그가 있을 만한 곳을 찾아 줘':'Look for likely bugs','테스트를 실행하고 결과를 알려 줘':'Run the tests and report the result','작업을 입력하세요':'Describe a task','Enter 전송 · ! 로 시작하면 명령을 바로 실행':'Enter to send · Start with ! to run a command','GPU 측정 중':'Measuring GPU','QOOK을 종료할까요?':'Stop QOOK?','계속 사용':'Keep running','서버 종료':'Stop server','창을 닫을 때 확인':'Ask before closing the window','창을 모두 닫으면 서버도 종료 (약 10초 뒤)':'Stop the server when every window is closed (after about 10 seconds)','오른쪽 위 종료 버튼, 실행 창에서 Ctrl+C, 또는 qook-llm-host --stop 명령으로도 종료할 수 있습니다.':'You can also use the Exit button, Ctrl+C in the app console, or qook-llm-host --stop.','채팅':'Chat','모델 비교':'Compare','모델 안내':'Models','설정':'Settings','로그':'Logs','종료':'Exit','지난 대화':'History','＋ 새 대화':'＋ New chat','자동 저장':'Autosave','삭제':'Delete','지난 대화 검색':'Search history','현재 모델':'Current model','시스템 사용량':'System usage','GPU 사용률':'GPU load','그래픽 메모리':'VRAM','시스템 RAM':'System RAM','다른 앱을 포함한 이 기기 전체 사용량입니다.':'System totals include other applications.','연결 중':'Connecting','측정 중':'Measuring','장치 전체':'Device total','측정 불가':'Unavailable','아직 저장된 대화가 없습니다. 자동 저장을 켜면 답변을 받을 때 저장됩니다.':'No conversations yet. Enable autosave to save replies.','검색 결과가 없습니다.':'No matches.',
'메시지를 입력하세요':'Message the local model','Enter 전송 · Shift + Enter 줄바꿈':'Enter to send · Shift + Enter for a new line','보내기 ↑':'Send ↑','중지':'Stop','로컬에서 실행됩니다. 중요한 답변은 다시 확인하세요.':'Runs locally. Verify important answers.','모델 선택':'Choose model','파일 첨부':'Attach file','음성 입력':'Dictate','답변 읽기 / 정지':'Read aloud / Stop','복사':'Copy','복사됨':'Copied',
'먼저 채팅에서 질문하고, 모델을 바꿔 같은 질문을 다시 보내세요.':'Ask in Chat, switch models, then send the same question again.','같은 질문으로 비교':'Compare replies','이전 질문을 입력창에 넣기':'Reuse last question','선택한 모델이 준비되면 보내기를 누르세요. 이전 답변은 새 대화나 새로고침 전까지 이 탭에 남습니다.':'Press Send when ready. Replies stay here until a new chat or reload.','성능 점수표':'Benchmark','RTX 4060 Ti 8GB · 문맥 4096 · 온도 0 · 모델당 1회':'RTX 4060 Ti 8GB · Context 4096 · Temperature 0 · One run each','모델':'Model','정답 / 8':'Correct / 8','생성 tok/s':'Output tok/s','문제와 정답 보기':'Original Korean test and answer key','불러오기':'Load','추가할 수 있는 모델':'More models','배포 페이지 ↗':'Download page ↗','선택됨':'Selected','선택':'Select','● 사용 중':'● Active',
'추론 설정':'Inference settings','GPU를 자동 감지하고 사용할 수 없으면 CPU로 실행합니다. 문맥 길이를 바꾸면 엔진이 재시작됩니다.':'GPU detection is automatic with CPU fallback. Changing context restarts the engine.','문맥 길이':'Context length','Temperature · 낮을수록 답변이 일정해집니다':'Temperature · Lower values give more consistent answers','저장 및 적용':'Save and apply','음성':'Voice','이전 주소의 대화 가져오기':'Import conversations from the previous address','QOOK 백업 파일 선택':'Choose a QOOK backup','최근 실행 기록':'Recent events','질문과 답변은 기록하지 않습니다. 최근 200건까지 메모리에 보관합니다.':'The last 200 events are kept in memory. Prompts and replies are excluded.',
'폴더 선택':'Open folder','연결 해제':'Disconnect','이 브라우저에서 선택한 폴더만 사용합니다. 요청과 열린 파일은 모델 서버로 전송됩니다. 비밀 정보는 제외하세요.':'Only the folder you choose is accessible. Generating sends your task and editor contents to the model server. Remove secrets first.','새로고침':'Refresh','＋ 새 파일':'＋ New file','파일 이름':'Filename','작업 요청':'Task','예: 입력값 검사를 추가해 줘':'Example: Add input validation','수정안 생성':'Generate draft','원본':'Original','저장할 코드':'Editable draft','검토 후 저장':'Review & save','수정안 취소':'Revert draft',
'현재 대화를 브라우저 기록과 화면에서 삭제할까요?':'Delete this conversation from the browser?','설정을 적용할까요? 모델을 불러오면 새 대화를 시작합니다. 저장한 대화는 기록에서 다시 열 수 있습니다.':'Apply settings? Loading a model starts a new chat. Saved chats remain in history.','로컬 서버와 모델을 종료할까요?':'Stop the local server and model?','저장했습니다.':'Saved.','생성을 중지했습니다.':'Generation stopped.','오프라인 한국어 받아쓰기':'Offline Korean dictation','Whisper 설치 필요':'Install Whisper first','■ 녹음 종료':'■ Stop recording','변환 중…':'Transcribing…','입력창에 파일을 넣었습니다. 비밀 값은 지우고 보내세요. 저장을 켜면 소스도 기록됩니다.':'File attached. Remove secrets before sending. Autosave includes source code.','브라우저에서 한국어 로컬 음성을 찾지 못했습니다. Windows 한국어 음성 팩을 확인하세요.':'No local Korean voice found. Check your language packs.',
'기본':'Basic','경량':'Lightweight','기초':'Basic','범용':'General','코딩 특화':'Coding','심화':'Advanced','중급':'Intermediate','한국어':'Korean','추론':'Reasoning','단계별 문제 풀이, 짧은 수학 질문':'Step-by-step math','영어 요약, 간단한 코드 설명':'English summaries and code explanations','영어 대화와 문서 분류':'English chat and classification','영문 지시 수행과 요약':'English tasks and summaries','짧은 질문, 분류, 문장 변환':'Short prompts and rewriting','일상 대화, 요약, 코드 설명':'Chat, summaries and code','함수 작성, 디버깅, 리팩토링':'Coding, debugging and refactoring','한국어 요약, 한국어·영어 비교':'Korean summaries and translation','다국어 대화, Qwen3 4B와 비교':'Multilingual chat vs Qwen3 4B','4B와 답변 품질 비교':'Compare with 4B','Phi-3와 수학·코드 비교':'Math and code vs Phi-3','노트북에서 짧은 질문':'Short prompts on laptops','7B와 코드 생성 비교':'Coding vs 7B','저사양 노트북 우선 추천':'For entry-level laptops','비상업 연구용 · 상업 이용 별도 계약':'Research only · Separate commercial license'
}
Object.assign(labels,{
'대화 기록':'History','한국어 녹음 중 · 최대 60초 · 종료하면 입력창에 표시됩니다.':'Recording Korean for up to 60 seconds. Stop to transcribe.',
'받아쓰기를 확인한 후 보내세요.':'Review the transcription before sending.','마이크 권한과 브라우저의 녹음 지원 여부를 확인하세요.':'Check browser recording support and microphone permissions.',
'음성이 너무 짧거나 작습니다.':'The recording is too short or quiet.','음성이 인식되지 않았습니다.':'No speech detected.','올바른 QOOK 대화 백업인지 확인하세요.':'Choose a valid QOOK backup.',
'자동 저장을 껐습니다. 이미 저장된 대화는 별도로 삭제하세요.':'Autosave is off. Existing conversations are retained.',
'질문이나 첨부가 너무 깁니다. 내용을 줄이거나 문맥을 늘리세요.':'Shorten the input or increase the context length.','입력이나 대화 길이를 확인하세요. 새 대화로 다시 시도하세요.':'Check the input length or start a new conversation.',
'작업이 끝난 후 다시 시도하세요.':'Wait for the current task to finish.','페이지를 새로고침하세요.':'Reload the page.',
'답변이 비었습니다. 다시 시도하세요.':'Empty response. Try again.','32 KiB 이하 텍스트 파일을 선택하세요.':'Choose a text file up to 32 KiB.','UTF-8 텍스트 파일만 지원합니다.':'Only UTF-8 text is supported.',
'브라우저 저장소를 사용할 수 없습니다. 현재 창에서만 유지됩니다.':'Browser storage unavailable. History is temporary.',
'저장 공간 부족 또는 브라우저 제한으로 대화를 저장하지 못했습니다.':'Could not save. Check browser permissions and storage.',
'종료 요청을 보냈습니다. 이 창을 닫아 주세요.':'Shutdown requested. You can close this window.',
'연결 끊김 · 앱 실행 후 새로고침':'Disconnected. Start the app and reload.',
'모델 안내에서 모델을 선택하세요.':'Choose a model in Models.',
'로컬 읽기 실패 · 음성 팩을 확인하세요.':'Speech playback failed. Check your voice pack.',
'UTF-8 텍스트 · 32 KiB 이하':'UTF-8 text · 32 KiB or less'
})
Object.assign(labels,{
'더보기 ⌄':'More ⌄','모델 안내 ↗':'Model details ↗','단일 파일 편집':'Single file','프로젝트 모드':'Project mode','프로젝트 연결':'Connect a project','앱이 실행되는 PC에서 신뢰하는 프로젝트만 선택하세요. 폴더 선택창의 ID와 화면의 ID가 같은지 확인하세요.':'Choose a trusted project on the host. Match the picker ID with the one shown here.',
'Windows 폴더 선택':'Open Windows folder','서버 코드 연결':'Pair with server','다시 분석':'Rescan','프로젝트 파일':'Project files','AI 구조 분석 · 파일 추천':'Analyze & suggest files','선택 파일 읽기':'Read selected','선택 해제':'Clear selection','생성·수정할 경로 (한 줄에 하나)':'Target paths (one per line)','여러 파일 수정안 생성':'Generate drafts','직접 편집':'Edit manually','선택한 변경 저장':'Save selected changes','저장한 파일을 대상으로 실행합니다. 명령은 현재 계정 권한으로 프로젝트 밖에도 접근할 수 있습니다.':'Commands use saved files and your account permissions. They can access paths outside the project.','실행':'Run','결과를 작업 요청에 추가':'Add output to task'
})
Object.assign(labels,{'이름 변경':'Rename','연결한 폴더':'Connected folders','새 이름 (비우면 처음 이름으로 돌아갑니다)':'New name (leave empty for the original)','저장된 대화만 이름을 바꿀 수 있습니다.':'Only saved conversations can be renamed.'})
Object.assign(labels,{'추론 과정 켜기':'Show reasoning','도구 사용 (계산·시간·검색·MCP)':'Use tools (math, time, search, MCP)','내 문서에서 찾아 답하기':'Answer from my documents','내 지침':'My instructions','예: 항상 존댓말로 짧게 답해 줘':'e.g. Answer briefly and politely','내 문서 추가 (텍스트·코드·Word)':'Add documents (text, code, Word)','연동':'Connections','다른 앱에서 쓰기 (OpenAI 호환 API, 이 PC만)':'Use from other apps (OpenAI-compatible API, this PC only)','휴대폰 등 같은 네트워크에서 채팅':'Chat from a phone on the same network','웹 검색 서버 주소 (SearXNG)':'Web search server (SearXNG)','또는 Brave Search API 키':'Or a Brave Search API key','검색을 켜면 검색어와 여는 주소가 외부로 나갑니다. 매번 확인을 받습니다.':'With search on, queries and addresses leave this computer. Each one asks first.','사용 가능한 도구 확인':'List available tools','MCP 서버는 config/mcp.json 파일에 등록합니다.':'Register MCP servers in config/mcp.json.','미리보기':'Preview','2MB 이하 텍스트 파일을 선택하세요.':'Choose a text file up to 2 MB.','텍스트 · Word · 이미지':'Text, Word or image'})
Object.assign(labels,{'계획 먼저 보기':'Plan first','Git 변경 확인':'Git changes','Git 커밋':'Git commit'})
Object.assign(labels,{'추론':'Reasoning','도구':'Tools','문서':'Documents','역할':'Role','역할 없음':'No role','번역':'Translate','교정':'Proofread','코드 리뷰':'Code review','요약':'Summarize','설정':'Settings','채팅':'Chat','화면·종료':'Display & exit','음성·백업':'Voice & backup','대화 백업':'Backup','모든 대화 백업':'Back up all chats','현재 대화 Markdown 저장':'Save this chat as Markdown','대화는 이 브라우저에만 저장됩니다. 브라우저 데이터를 지우기 전에 백업하세요. 백업 파일은 암호화되지 않습니다.':'Chats are kept only in this browser. Back them up before clearing browser data. The backup file is not encrypted.','두 모델 나란히 비교':'Compare two models','같은 질문을 두 모델에 차례로 묻고 원래 모델로 돌아옵니다.':'Asks both models in turn, then returns to your model.','첫 번째 모델':'First model','두 번째 모델':'Second model','비교할 질문':'Question to compare','두 모델에 물을 질문':'Ask both models','비교하기':'Compare','8문항 종합 점수표':'Eight-question benchmark','모델 안내의 코딩 점수(함수 하나, 8개 사례)와는 다른 시험입니다.':'A different test from the coding score in Models (one function, eight cases).','파일 보기':'Files','모델 찾기 · 설치 파일 관리':'Find models · manage files','검색하면 검색어가 huggingface.co로 전송됩니다. 내려받기를 누르기 전에는 파일을 받지 않습니다.':'Searching sends your words to huggingface.co. No file is fetched until you press Download.','예: gemma 3':'e.g. gemma 3','검색':'Search','모델 검색어':'Model search','중국 개발사 모델 포함':'Include Chinese developers','설치된 파일':'Installed files','속도 측정':'Speed test','성능 모니터':'Performance monitor','2초마다 읽어 최근 15분을 메모리에만 둡니다. 앱을 끄면 사라지며, 읽을 수 없는 값은 측정 불가로 표시합니다.':'Read every 2 seconds; the last 15 minutes are kept in memory only and vanish when the app closes. Values that cannot be read show as n/a.','최근 답변':'Recent answers','사용량 CSV':'Usage CSV','답변 CSV':'Answers CSV','전체 JSON':'All as JSON','고른 모델을 실제로 불러와 같은 요청을 3번 보내고 중앙값을 남깁니다. 답의 품질은 재지 않습니다.':'Each chosen model is loaded, sent the same request 3 times, and the median is kept. Answer quality is not measured.','측정 시작':'Measure','CSV 저장':'Save CSV','JSON 저장':'Save JSON','절전':'Sleeping','측정 중':'Measuring','유휴 시 모델 내리기':'Unload an idle model','끄기':'Off','5분':'5 minutes','10분':'10 minutes','30분':'30 minutes','60분':'60 minutes','그래픽 메모리를 비웁니다. 다음 질문을 보내면 다시 불러온 뒤 답합니다.':'Frees graphics memory. The next question loads it again before answering.','새로고침':'Refresh','변경 검토':'Review changes','다음 요청에 포함':'Add to next request','AI 메시지':'AI message','커밋 메시지':'Commit message','선택 파일 커밋':'Commit chosen files','최근 커밋':'Recent commits','복원 지점':'Restore points','작업을 시작하기 전의 파일 내용으로 되돌립니다. 명령 실행이 바꾼 파일은 포함되지 않습니다.':'Puts files back as they were before a task. Files changed by commands are not included.','프로젝트 분석':'Project analysis','자동 검증·수정':'Verify and fix','검증 명령':'Check command','검증 명령 (예: go test ./...)':'Check command (e.g. go test ./...)','재시도':'Retries','파일 이름 검색':'Search file names','프로젝트 파일':'Project files'})
const fragments={'모델 준비 완료':'Model ready','코딩 특화':'Coding','이전 모델 복구':'Restoring previous model','설정 확인 필요':'Check settings','생성 설정 적용':'Generation settings applied','설정 저장 실패':'Settings save failed','로딩 실패':'Load failed','엔진 종료':'Engine stopped','다시 불러오세요':'Reload the model','생성 중단':'Generation stopped','생성 실패':'Generation failed','생성 완료':'Generation complete','생성 시작':'Generation started','음성 변환 실패':'Transcription failed','모델 미선택':'No model','장치 전체':'Device total','개발사 미확인':'Unknown developer','국가 미확인':'Unknown country','출시월 미확인':'Unknown release date','미분류':'Unclassified','약관 미확인':'Review terms','토큰 미보고':'Tokens unavailable','출력 한도 도달':'Output limit reached','GPU 측정 불가':'GPU unavailable','영국 연구 거점':'UK research hub','대한민국':'South Korea','미국':'USA','중국':'China','프랑스':'France','LG AI연구원':'LG AI Research','별도 약관':'custom terms','코딩 사례':'Coding tests','상업 이용 별도 허가':'Commercial license required','코딩':'Coding','대화 기록':'History','대화 누적':'Total','직전 입력':'last input','토큰':'tokens','입력':'input','출력':'output','합계':'total','로컬':'Local','설치 ':'Installed ','전체':'total','준비':'Ready','생성 중':'Generating','로딩':'Loading','오류':'Error','대기':'Idle','실행 장치 자동 감지':'Detecting device','관리자 시작':'Host started','문맥':'context'}
function tr(text){
 if(!english)return text
 const t=text.trim()
 if(t.startsWith('다음 8개'))return text
 if(Object.hasOwn(labels,t))return text.replace(t,labels[t])
 if(t.startsWith('한국어·계산'))return 'Eight tasks in one Korean prompt. Scoring checks order, language and numeric types. Speeds measure generation on the reference PC.'
 if(t.startsWith('국가는'))return 'Country refers to the developer. Dates refer to original releases. Coding tests use eight cases for a single function.'
 if(t.startsWith('모델 배포'))return 'Check license terms. Place a compatible single GGUF in models. Opening download links requires internet access.'
 if(t.startsWith('마이크 버튼'))return 'Record up to 60 seconds of Korean speech. Whisper runs on the host. Playback requires a local Korean voice. Press again to stop.'
 return text.replace(/이전 대화 (\d+)개 참고/,'Earlier turns used: $1').replace('코딩 특화','Coding').replace(/(\d)개/g,'$1').replace(/(\d)초/g,'$1s').split(' · ').map(part=>{
  if(Object.hasOwn(labels,part))return labels[part]
  for(const [k,v] of Object.entries(fragments))part=part.replaceAll(k,v)
  return part
 }).join(' · ')
}
const originalUI=new WeakMap()
function translateUI(n){
 if(n.nodeType===1){
  if(n.matches('script,style,textarea,code,#projectStatus,#files,#cwd,#agentStatus,#agentLog,#rootPath,#overview,#folders button,#connectStatus,#taskItems,#taskNum,#pastTitle,#pastLog,#fileList,#fileText,#contextText,#perfNow,#perfAnswers,#perfNote,#benchModels,#benchNote,#benchTable,#hubNote,#hubJobs,#hubDetail,#hubResults,#hubInstalled,#chatContext,#gitList,#gitText,#gitLog,#gitBranch,#gitNote,#restoreList,#restoreStatus,#sideOut,#items button,#threads option:not([value=""])'))return
  for(const child of n.childNodes)translateUI(child)
 }else if(n.nodeType===3&&n.parentElement){
  const e=n.parentElement
  if(e.closest('script,style,textarea,code,#projectStatus,#files,#cwd,#agentStatus,#agentLog,#rootPath,#overview,#folders button,#connectStatus,#taskItems,#taskNum,#pastTitle,#pastLog,#fileList,#fileText,#contextText,#perfNow,#perfAnswers,#perfNote,#benchModels,#benchNote,#benchTable,#hubNote,#hubJobs,#hubDetail,#hubResults,#hubInstalled,#chatContext,#gitList,#gitText,#gitLog,#gitBranch,#gitNote,#restoreList,#restoreStatus,#sideOut,#items button,#threads option:not([value=""])')||e.closest('.msg,#results')&&!e.matches('button,.meta'))return
  const raw=originalUI.get(n)??n.data
  if(!/[가-힣]/.test(raw))return
  originalUI.set(n,raw)
  const value=tr(raw)
  if(n.data!==value)n.data=value
 }
}
function setLang(){
 document.documentElement.lang=english?'en':'ko'
 $('attach').title=tr('UTF-8 텍스트 · 32 KiB 이하')
 document.title=english?'QOOK · Local chat':'QOOK · 로컬 채팅'
 $('lang').textContent=english?'한국어':'EN'
 document.querySelectorAll('[placeholder],[aria-label]').forEach(e=>{
  for(const key of ['placeholder','aria-label'])if(e.hasAttribute(key)){
   const raw=e.getAttribute('data-original-'+key)||e.getAttribute(key)
   e.setAttribute('data-original-'+key,raw);e.setAttribute(key,tr(raw))
  }
 })
 translateUI(document.body)
}
$('lang').onclick=()=>{english=!english;try{localStorage.setItem('qook-lang',english?'en':'ko')}catch{}setLang()}
new MutationObserver(list=>{for(const rec of list)for(const n of rec.addedNodes)translateUI(n)}).observe(document.body,{childList:true,subtree:true})
setLang()
