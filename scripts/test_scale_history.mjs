import assert from "node:assert/strict";
import {writeFile} from "node:fs/promises";
const [mode,out,port="19980"]=process.argv.slice(2);
assert(["learn","restart","retest","release"].includes(mode));
assert(/^\d{1,5}$/.test(port));
const url="http://127.0.0.1:"+port;
const admin=process.env.KIKI_WORKER_TOKEN,token=process.env.KIKI_API_TOKEN;
assert(admin&&(mode==="retest"||token));
const headers=t=>({Authorization:"Bearer "+t,"Content-Type":"application/json"});
async function status(){
 const res=await fetch(url+"/internal/ui/benchmark",{headers:headers(admin)});
 assert(res.ok);
 const data=await res.json();
 const traffic=data.traffic.find(x=>x.ID==="elastic");
 assert(traffic && traffic.Min===1 && traffic.Max===2);
 return {traffic,history:data.scale_history};
}
async function request(){
 const res=await fetch(url+"/v1/chat/completions",{method:"POST",headers:headers(token),
  body:JSON.stringify({model:"elastic",messages:[{role:"user",content:"Once upon a time"}],max_tokens:512,ignore_eos:true,temperature:0})});
 assert.equal(res.status,200);
 assert((await res.json()).usage.completion_tokens>0);
}
const before=await status();
assert(before.history.Persistent&&!before.history.Error);
if(mode==="restart")assert(before.history.Records?.[0]?.Until);
if(mode==="retest"){
 const record=before.history.Records.find(r=>r.Model==="elastic"&&r.Active&&!r.Pending);
 assert(record,"a held elastic model is required");
 const res=await fetch(url+"/internal/ui/benchmark",{method:"PATCH",headers:headers(admin),
   body:JSON.stringify({At:record.At,Action:"retest"})});
 assert.equal(res.status,204);
 let after;
 for(let i=0;i<310;i++){
   await new Promise(resolve=>setTimeout(resolve,1000));
   after=await status();
   const source=after.history.Records.find(r=>r.At===record.At);
   if(!source?.Pending)break;
 }
 const r=after.history.Records[0];
 assert(r.Synthetic&&r.At!==record.At,"missing automatic comparison");
 assert(r.Result.Before.N>=8&&r.Result.Before.N===r.Result.After.N);
 assert.equal(after.traffic.Completed,before.traffic.Completed);
 assert.equal(after.traffic.Replicas,1);
 assert(!after.history.Error);
 const groups=await (await fetch(url+"/internal/groups",{headers:headers(admin)})).json();
 assert.equal(groups.length,1);
 if(out)await writeFile(out,JSON.stringify(r,null,2)+"\n");
 console.log(r.Result,r.Until);
 process.exitCode=0;
}else{
if(mode==="release")assert(before.history.Records[0].Released);
for(let i=0;i<4;i++) await request();
await Promise.all(Array.from({length:16},request));
let result=await status();
for(let n=0;n<110&&result.traffic.Replicas!==1;n++){
 await new Promise(resolve=>setTimeout(resolve,250));result=await status();
}
const {traffic:t,history:h}=result;
console.log("completed",t.Completed,"peak",t.Peak,t.Events,h.Records?.[0]?.Result);
assert.equal(t.Completed-before.traffic.Completed,20);
assert(t.Peak>0);
assert.equal(t.Replicas,1);
assert(!h.Error);
if(mode!=="restart"){
 assert.equal(h.Records?.length,(before.history.Records?.length||0)+1);
 assert(t.Events.some(e=>e.detail.includes("2개 가동")));
}else{
 assert.deepEqual(before.history,h);
 assert(t.Events.some(e=>e.detail.includes("재증설 보류")));
 assert(!t.Events.some(e=>e.detail.includes("2개 가동")));
}
const groups=await (await fetch(url+"/internal/groups",{headers:headers(admin)})).json();
assert.equal(groups.length,1);
if(out)await writeFile(out,JSON.stringify({mode,at:new Date(),completed:t.Completed-before.traffic.Completed,peak:t.Peak,events:t.Events,groups:groups.length,history:h},null,2)+"\n");
}
