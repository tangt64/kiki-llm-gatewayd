const $=s=>document.querySelector(s), en=location.pathname.startsWith('/en/'), t=(ko,eng)=>en?eng:ko
if(en){document.documentElement.lang='en';document.querySelectorAll('[data-en]').forEach(e=>e.textContent=e.dataset.en);$('a').href='/en/'}
const storageKey='dustbox.gateway.chat.qwen3.v2'
const legacyKey='dustbox.gateway.chat.qwen3.v1'
const maxTurns=40
let key,login,ready=false,busy=false,historyTurns=[]
let persistent=true,savedRecord=null

function decodeConversation(raw){
 try{
  const value=JSON.parse(raw)||{}
  const valid=Array.isArray(value.turns)&&value.turns.length%2===0&&value.turns.every(text=>typeof text==='string')
  return {turns:valid?value.turns.slice(-maxTurns):[],draft:typeof value.draft==='string'?value.draft.slice(0,500):''}
 }catch{
  return {turns:[],draft:''}
 }
}
function tabStorageNotice(){
 persistent=false
 $('#chat-storage').textContent=t('브라우저 저장이 제한되어 대화는 이 탭에서만 저장됩니다.','Browser storage is restricted. This conversation can only be saved in this tab.')
}
function readConversation(){
 try{
  savedRecord=localStorage.getItem(storageKey)
  if(savedRecord!==null) return decodeConversation(savedRecord)
  const legacy=sessionStorage.getItem(legacyKey)
  const conversation=decodeConversation(legacy)
  if(legacy!==null){
   savedRecord=JSON.stringify(conversation)
   localStorage.setItem(storageKey,savedRecord)
   sessionStorage.removeItem(legacyKey)
  }
  return conversation
 }catch{
  tabStorageNotice()
  try{return decodeConversation(sessionStorage.getItem(legacyKey))}
  catch{return decodeConversation(null)}
 }
}
function saveConversation(draft){
 const value=JSON.stringify({turns:historyTurns,draft})
 if(persistent){
  try{
   // An empty record prevents a migrated conversation from returning from another old tab.
   localStorage.setItem(storageKey,value)
   savedRecord=value
   return
  }catch{tabStorageNotice()}
 }
 try{sessionStorage.setItem(legacyKey,value)}
 catch{$('#chat-storage').textContent=t('이 브라우저에서 대화를 저장할 수 없습니다.','This browser cannot save the conversation.')}
}
function readExternalChange(){
 if(!persistent)return false
 try{
  const latest=localStorage.getItem(storageKey)
  if(latest===savedRecord)return false
  savedRecord=latest
  renderConversation(decodeConversation(latest))
  return true
 }catch{
  tabStorageNotice()
  return false
 }
}
async function post(op,messages){
 const res=await fetch('/api/gateway-demo',{method:'POST',headers:{'Content-Type':'application/json'},credentials:'omit',body:JSON.stringify({op,key,messages,stream:op==='chat'})})
 if(!res.ok)throw new Error(String(res.status))
 if (op !== "chat" || res.headers.get("Content-Type")?.includes("application/json")) return res.json()
 return res.body
}
async function api(op,messages){
 for(let i=0;i<2;i++){
  if(!key){
   login??=post('login').finally(()=>login=null)
   const session=await login
   key=session.key;$('#user').textContent=session.role
  }
  try{return await post(op,messages)}catch(e){if(e.message!=='401')throw e;key=null}
 }
 throw Error('401')
}
function update(){
 $('form button').disabled=!ready||busy||cloudBusy
 $('#clear').disabled=busy||cloudBusy
 $('#cloud-create').hidden=Boolean(cloud)
 $('#cloud-show').hidden=!cloud
 $('#cloud-unlink').hidden=!cloud
 for(const button of document.querySelectorAll('#cloud-chat button'))button.disabled=busy||cloudBusy
}
function showHistory(events) {
 if (!Array.isArray(events) || !events.length) return
 const list=$('#history')
 list.replaceChildren()
 for(const event of events){
  const item=document.createElement('li'), date=document.createElement('time')
  const component=event.component==='model'?t('공유 llama.cpp','Shared llama.cpp'):t('SSH 릴레이','SSH relay')
  const state=event.online?t('연결됨','Connected'):t('연결 끊김','Disconnected')
  date.dateTime=event.at
  date.textContent=new Date(event.at).toLocaleString()
  item.append(component+' · '+state+' · ',date)
  list.append(item)
 }
}
async function refresh(){
 try{
  const s=await api('status'),p=s.placement,gpus=Array.isArray(s.vram)?s.vram:[],u=t('미확인','Unknown')
  ready=s.ready
  $('#relay-status').textContent=t('SSH 릴레이 연결됨','SSH relay connected')
  showHistory(s.history)
  $('#stats').replaceChildren()
  const hasLayerCounts=Number.isInteger(p.layers)&&p.layers>0&&Number.isInteger(p.gpu_layers)&&
    p.gpu_layers>=0&&p.gpu_layers<=p.layers
  const output=typeof p.output==='string' && /^(CPU|GPU|Vulkan\d+|CUDA\d+)$/.test(p.output) ? p.output : u
  const fields=[
   [t('공유 llama.cpp','Shared llama.cpp'),(s.model_ready??ready)?t('연결됨','Connected'):t('대기','Waiting')],
   [t('등록 워커','Registered workers'),s.workers??u],
   [t('모델','Model'),s.model],
   ['GPU',p.device||u],
   [t('백엔드','Backend'),p.backend||u],
   [t('모델 전용 VRAM','Model dedicated VRAM'),p.dedicated_mib!=null?p.dedicated_mib+' MiB':u],
   [t('GPU 가용 / 전체 VRAM','GPU free / total VRAM'),gpus.length?gpus.map(v=>v.name+' · '+v.free_mib+' / '+v.total_mib+' MiB').join(' · '):u],
   [t('채팅 대기 요청','Queued requests'),s.queued??u],
   [t('전체 반복층','Total transformer blocks'),p.layers||u],
   [t('CPU 반복층','CPU transformer blocks'),hasLayerCounts?p.layers-p.gpu_layers:u],
   [t('GPU 반복층','GPU transformer blocks'),hasLayerCounts?p.gpu_layers:u],
   [t('출력층 장치','Output layer device'),output],
  ]
  for(const [label,value] of fields){
   const dt=document.createElement('dt'),dd=document.createElement('dd');dt.textContent=label;dd.textContent=value;$('#stats').append(dt,dd)
  }
  $('aside > time').textContent=p.at?t('배치 측정 ','Placement measured ')+new Date(p.at).toLocaleTimeString():''
 }catch(error){
  if(error.message!=='429'){
   ready=false
   $('#stats').replaceChildren()
   $('aside > time').textContent=''
   $('#relay-status').textContent=t('릴레이 응답 없음 · 다시 연결하는 중','Relay unavailable · Reconnecting')
  }
 }
 $('#state').textContent=ready?'Online':'Offline';$('#state').classList.toggle('ok',ready);update();setTimeout(refresh,5000)
}
function add(s,me=false){
 const p=document.createElement('p');p.className=me?'msg me':'msg';p.textContent=s;$('#log').append(p);$('#log').scrollTop=$('#log').scrollHeight;return p
}
async function stream(body, apply) {
 const reader=body.pipeThrough(new TextDecoderStream()).getReader()
 let rest='', done=false
 try {
  for (;;) {
   const chunk=await reader.read()
   if (chunk.done) break
   const lines=(rest+chunk.value).split('\n')
   rest=lines.pop()
   for(const line of lines){
    if(!line)continue
    const event=JSON.parse(line)
    if(event.type==='error')throw Error(String(event.status))
    apply(event)
    if(event.type==='done')done=true
   }
  }
  if(!done)throw Error('incomplete')
 }finally{await reader.cancel()}
}
const input=$('textarea')
function renderConversation(conversation){
 historyTurns=conversation.turns
 input.value=conversation.draft
 $('#log').replaceChildren()
 $('#rate').textContent=''
 historyTurns.forEach((text,index)=>add(text,index%2===0))
}
renderConversation(readConversation())
input.addEventListener('input',()=>saveConversation(input.value))
window.addEventListener('storage',event=>{
 if(!busy&&(event.key===storageKey||event.key===null))readExternalChange()
})
input.placeholder=t('메시지를 입력하세요','Message Qwen3-8B')
input.onkeydown=e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.isComposing){e.preventDefault();$('form').requestSubmit()}}
const cloudKey='dustbox.gateway.sync.qwen3.v1'
const cloudCode=$('#cloud-code')
let cloud=null,cloudBusy=false
try{
 const stored=JSON.parse(localStorage.getItem(cloudKey))
 if(stored && /^[A-Za-z0-9_-]{43}$/.test(stored.code)&&Number.isSafeInteger(stored.revision))cloud=stored
}catch{}
function cloudNotice(message){$('#cloud-status').textContent=message}
function setCloud(next){
 cloud=next
 try{
  if(next)localStorage.setItem(cloudKey,JSON.stringify(next))
  else localStorage.removeItem(cloudKey)
 }catch{}
 update()
}
async function cloudRequest(op,data={}){
 const response=await fetch('/api/gateway-conversation',{
  method:'POST',headers:{'Content-Type':'application/json'},credentials:'omit',
  body:JSON.stringify({op,...data}),signal:AbortSignal.timeout(8000)
 })
 if(!response.ok)throw Error(String(response.status))
 return response.json()
}
function cloudError(error){
 if(error.message==='409')return t('다른 기기에서 대화가 변경되었습니다. 복원 코드로 최신 대화를 불러올 수 있습니다.','Another device changed the conversation. Use your code to restore the latest version.')
 if(error.message==='404')return t('복원 코드가 잘못되었거나 대화가 만료되었습니다.','The recovery code is invalid or the conversation has expired.')
 return t('서버 저장소에 연결할 수 없습니다. 기기에 저장된 대화는 유지됩니다.','The server store is unavailable. Local chat is preserved.')
}
async function cloudAction(action){
 cloudBusy=true
 update()
 try{await action()}catch(error){cloudNotice(cloudError(error))}
 finally{cloudBusy=false;update()}
}
$('#cloud-create').onclick=()=>cloudAction(async()=>{
 const result=await cloudRequest('create',{turns:historyTurns})
 setCloud({code:result.code,revision:result.revision})
 cloudCode.value=result.code
 cloudCode.type='text'
 cloudCode.select()
 cloudNotice(t('서버에 저장했습니다. 복원 코드를 안전하게 보관하세요.','Saved to the server. Keep your recovery code private.'))
})
$('#cloud-restore').onclick=()=>{
 const code=cloudCode.value.trim()
 if(!/^[A-Za-z0-9_-]{43}$/.test(code)){
  cloudNotice(t('복원 코드를 입력해 주세요.','Enter a recovery code.'))
  return
 }
 cloudAction(async()=>{
  const result=await cloudRequest('get',{code})
  if(historyTurns.length && JSON.stringify(historyTurns)!==JSON.stringify(result.turns)&&
      !confirm(t('서버 대화로 이 기기의 현재 대화를 바꾸시겠어요?','Replace this device’s current chat with the server conversation?')))return
  renderConversation({turns:result.turns,draft:''})
  saveConversation('')
  setCloud({code,revision:result.revision})
  cloudCode.value=''
  cloudCode.type='password'
  cloudNotice(t('서버 대화를 불러왔습니다.','Conversation restored from the server.'))
 })
}
$('#cloud-show').onclick=()=>{
 if(!cloud)return
 cloudCode.value=cloud.code
 cloudCode.type='text'
 cloudCode.select()
}
$('#cloud-unlink').onclick=()=>{
 setCloud(null)
 renderConversation({turns:[],draft:''})
 saveConversation('')
 cloudCode.value=''
 cloudCode.type='password'
 cloudNotice(t('이 기기의 연결을 해제했습니다. 서버 대화는 복원 코드로 다시 열 수 있습니다.','This device is unlinked. Your recovery code still opens the server conversation.'))
}
async function saveCloudTurns(){
 if(!cloud)return
 try{
  const result=await cloudRequest('save',{...cloud,turns:historyTurns})
  setCloud({...cloud,revision:result.revision})
  cloudNotice(t('서버에 저장했습니다.','Saved to the server.'))
 }catch(error){cloudNotice(cloudError(error))}
}
$('#clear').onclick=()=>cloudAction(async()=>{
 if(cloud){
  await cloudRequest('delete',{code:cloud.code}).catch(error=>{if(error.message!=='404')throw error})
  setCloud(null)
  cloudCode.value=''
  cloudCode.type='password'
 }
 renderConversation({turns:[],draft:''})
 saveConversation('')
 $('#note').textContent=''
 cloudNotice('')
})
update()
$('form').onsubmit=async e=>{
 e.preventDefault()
 const q=input.value.trim();if(!q||busy||!ready)return
 saveConversation(q)
 busy=true;update();input.readOnly=true;input.value=''
 const prompt=add(q,true)
 let answer='', bubble
 $('#note').textContent=t('답변 생성 중…','Generating…')
 const messages=[...historyTurns.slice(-6),q]
 while(messages.join('').length>2350&&messages.length>1)messages.splice(0,2)
 try{
  const stats=$('#rate')
  stats.textContent=''
  const response=await api('chat',messages)
  if(typeof response?.answer==='string'){
   answer=response.answer
   bubble=add(answer)
  }else await stream(response, event=>{
   if(event.type==='queued')$('#note').textContent=t('대기 순서 ','Queue position ')+event.position
   if(event.type==='started')$('#note').textContent=t('답변 생성 중…','Generating…')
   if(event.type==='delta'){
    answer+=event.text
    if(!bubble)bubble=add('')
    bubble.textContent=answer
    $('#log').scrollTop=$('#log').scrollHeight
   }
   if(Number.isFinite(event.tokens_per_second)){
    stats.textContent=event.tokens_per_second.toFixed(1)+' tok/s'
    if(Number.isFinite(event.tokens))stats.textContent+=' · '+event.tokens+' '+t('토큰','tokens')
   }
  })
  if(readExternalChange()){
   $('#note').textContent=t('다른 탭에서 변경한 대화를 불러왔습니다.','Loaded the conversation updated in another tab.')
   return
  }
  historyTurns=[...historyTurns,q,answer].slice(-maxTurns)
  saveConversation('')
  $('#note').textContent=''
  await saveCloudTurns()
 }catch(err){
  if(readExternalChange()){
   $('#note').textContent=t('다른 탭에서 변경한 대화를 불러왔습니다.','Loaded the conversation updated in another tab.')
   return
  }
  prompt.remove()
  bubble?.remove()
  input.value=q
  saveConversation(q)
  $('#note').textContent=err.message==='429'?t('대기열이 가득 찼거나 세션 한도(분당 3회)에 도달했습니다. 잠시 뒤 다시 보내세요.','Queue full or session limit reached (3/min). Try again shortly.'):t('응답을 받지 못했습니다. 다시 시도하세요.','No response. Try again.')}
 finally{busy=false;input.readOnly=false;update();input.focus()}
}
refresh()
