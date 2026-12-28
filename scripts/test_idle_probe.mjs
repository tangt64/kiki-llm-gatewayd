import assert from 'node:assert/strict';
import {writeFile} from 'node:fs/promises';
const url='http://127.0.0.1:20280';
const headers={Authorization:'Bearer '+process.env.KIKI_WORKER_TOKEN};
const read=async path=>{
 const res=await fetch(url+'/internal/'+path,{headers});
 assert(res.ok);return res.json();
};
const states=[];
let interrupted=false,finished=false,normalEnd=0,first;
for(let i=0;i<900;i++){
 const data=await read('ui/benchmark');
 const r=data.scale_history.Records[0];
 first??=r.At;
 const state=r.Schedule||r.Result.Verdict;
 if(states.at(-1)?.state!==state){
   const sample={at:new Date(),state,automatic:r.AutoAttempt||r.Automatic||false,next:r.NextProbe};
   states.push(sample);console.log(sample);
 }
 if(r.Pending){
   assert(r.AutoAttempt);
   assert(Date.parse(r.Attempted)>=Date.parse(r.Until));
   if(!interrupted){
    const res=await fetch(url+'/v1/chat/completions',{method:'POST',
     headers:{Authorization:'Bearer '+process.env.KIKI_API_TOKEN,'Content-Type':'application/json'},
     body:JSON.stringify({model:'elastic',messages:[{role:'user',content:'Once upon a time'}],max_tokens:16})});
    assert(res.ok);assert((await res.json()).usage.completion_tokens>0);
    normalEnd=Date.now();interrupted=true;
   }
 }
 if(r.At!==first){
   assert(interrupted&&r.Automatic&&r.Synthetic);
   const old=data.scale_history.Records[1];
   const idleMs=Date.parse(old.Attempted)-normalEnd;
   assert(idleMs>=19500,'idle interval too short');
   assert.equal(data.traffic[0].Completed,1);
   assert.equal((await read('groups')).length,1);
   assert.equal(r.Result.Before.N,8);assert.equal(r.Result.After.N,8);
   console.log('PASS',idleMs,r.Result);
   if(process.argv[2])await writeFile(process.argv[2],JSON.stringify({states,idleMs,completed:1,groups:1,history:data.scale_history},null,2));
   finished=true;break;
 }
 await new Promise(resolve=>setTimeout(resolve,150));
}
assert(finished,'no automatic comparison');
