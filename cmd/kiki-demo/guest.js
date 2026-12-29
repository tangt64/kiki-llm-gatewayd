const button=document.querySelector('button'), output=document.querySelector('article')
button.onclick=async()=>{
 button.disabled=true
 output.textContent='생성 중…'
 try {
 const token=document.querySelector('input').value
 const r=await fetch('/ask',{method:'POST',headers:{'Content-Type':'application/json',...(token?{Authorization:'Bearer '+token}:{})},body:JSON.stringify({prompt:document.querySelector('textarea').value})})
 if(!r.ok)throw new Error(({400:'입력을 768바이트 이내로 작성하세요.',401:'초대 토큰을 확인하세요.',429:'요청이 많습니다. 잠시 후 다시 시도하세요.'})[r.status]||'현재 모델을 사용할 수 없습니다.')
 output.textContent=(await r.json()).answer||'빈 응답입니다.'
 }catch(e){output.textContent=e.message}finally{button.disabled=false}
}
