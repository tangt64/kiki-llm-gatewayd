// Requires the isolated elastic CPU test fleet. No synthetic telemetry or decisions.
import assert from 'node:assert/strict';
import { writeFile } from 'node:fs/promises';
const [stage,out,port='20380']=process.argv.slice(2);
const tokens=Number(process.env.CYCLE_TOKENS||64);
const concurrency=Number(process.env.CYCLE_CONCURRENCY||24);
assert(Number.isInteger(tokens)&&tokens>0&&tokens<=64);
assert(Number.isInteger(concurrency)&&concurrency>=8&&concurrency<=24);
assert(['degrade','recover','burst','repeat'].includes(stage)&&/^\d{1,5}$/.test(port));
const url='http://127.0.0.1:'+port;
const admin=process.env.KIKI_WORKER_TOKEN,token=process.env.KIKI_API_TOKEN;
assert(admin&&token);
const wait=ms=>new Promise(resolve=>setTimeout(resolve,ms));
async function get(path){
 const response=await fetch(url+'/internal/'+path,{headers:{Authorization:'Bearer '+admin}});
 assert(response.ok);return response.json();
}
const events=[];
const errors=[];
let previous='';
async function sample(){
 const v=await get('ui/benchmark'),t=v.traffic.find(t=>t.ID==='elastic'),r=v.scale_history.Records?.[0];
 assert(!v.scale_history.Error);
 const state=[r?.Schedule,t?.Phase,t?.Replicas,r?.Result.Verdict].join(' / ');
 if(previous!==state){
   events.push({at:new Date(),state,queued:t?.Queued,completed:t?.Completed,groups:(await get('groups')).length});
   console.log(state);previous=state;
 }
 return {t,r};
}
async function request(){
 const res=await fetch(url+'/v1/chat/completions',{method:'POST',headers:{Authorization:'Bearer '+token,'Content-Type':'application/json'},
 body:JSON.stringify({model:'elastic',messages:[{role:'user',content:'Explain how a CPU and a GPU cooperate during large language model inference in five detailed paragraphs. /no_think'}],max_tokens:tokens,cache_prompt:false,ignore_eos:true,temperature:0,seed:42})});
 assert.equal(res.status,200);assert.equal((await res.json()).usage.completion_tokens,tokens);
}
const start=await sample();
let before=start.t.Completed;
if(stage==='recover'){
 const expiry=Date.parse(start.r.Until);
 assert(Number.isFinite(expiry));
 const deadline=Math.max(Date.now(),expiry)+10*60_000;
 while(Date.now()<deadline){
  let {r}=await sample();
  if(r?.Automatic&&r.At!==start.r.At)break;
  await wait(Math.min(15000,Math.max(500,expiry-Date.now())));
 }
}else{
 assert.equal(start.t.Replicas,1);
 if(stage==='burst')assert(start.r.Automatic&&!start.r.Active&&!start.r.Until);
 if(stage==='repeat')assert(start.r&&!start.r.Active&&!start.r.Until&&!start.r.Synthetic);
 for(let i=0;i<4;i++)await request();
 let done=false;
 const jobs=Promise.allSettled(Array.from({length:concurrency},request)).finally(()=>done=true);
 while(!done){await sample();await wait(150)}
 for(const job of await jobs)if(job.status==='rejected')errors.push(job.reason.message);
 for(let n=0;n<50;n++){
  const {t,r}=await sample();
  if(r?.At!==start.r?.At&&!t.Phase)break;
  await wait(150);
 }
}
const {t,r}=await sample();
const workers=(await get('models'))[0].replicas.map(x=>({state:x.state,requests:x.requests,worker:x.allocations?.[0]?.worker_id}));
const result={stage,tokens,concurrency,events,errors,completed:t.Completed-before,peak:t.Peak,groups:(await get('groups')).length,workers,decision:r,routing:t.Events};
console.log(result.completed,t.Peak,result.groups,r?.Result);
if(out)await writeFile(out,JSON.stringify(result,null,2)+'\n');
assert.deepEqual(errors,[]);
assert.equal(result.completed,stage==='recover'?0:4+concurrency);
assert(r&&r.At!==start.r?.At);
if(stage==='recover'){
 assert(r.Automatic&&r.Synthetic&&!r.Active&&!r.Until);
 assert.equal(result.groups,1);
}else{
 assert(!r.Synthetic&&t.Peak>0&&events.some(e=>e.groups===2));
 if(stage==='degrade')assert(r.Active&&r.Until&&result.groups===1);
 else assert(workers.length===2&&workers.every(w=>w.requests>0)&&result.groups===2);
}
