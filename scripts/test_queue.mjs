import {writeFile} from "node:fs/promises";
import {setTimeout as sleep} from "node:timers/promises";
const [port="19280",model="Qwen3-8B",count="16",out="queue-test.json"]=process.argv.slice(2);
if (!/^\d+$/.test(port)||!Number.isInteger(+count)||+count<1||+count>100||!process.env.KIKI_API_TOKEN||!process.env.KIKI_WORKER_TOKEN) throw Error("Check port, concurrency (1..100) and local KIKI tokens");
const url="http://127.0.0.1:"+port;
const headers=token=>({Authorization:"Bearer "+token,"Content-Type":"application/json"});
const traffic=async()=>{
  const res=await fetch(url+"/internal/ui/benchmark",{headers:headers(process.env.KIKI_WORKER_TOKEN)});
  const v=(await res.json()).traffic.find(t=>t.ID===model);
  if(!v)throw Error("model missing");
  return v;
};
const initial=await traffic(), samples=[],started=new Date(),start=performance.now();
const elapsed=()=>Math.round(performance.now()-start);
const one=async i=>{
 const stream=i%4===0;
 try{
 const res=await fetch(url+"/v1/chat/completions",{method:"POST",headers:headers(process.env.KIKI_API_TOKEN),body:JSON.stringify({model,stream,temperature:0,max_tokens:10,ignore_eos:true,cache_prompt:false,messages:[{role:"user",content:"List five prime numbers after "+(100+i)+". /no_think"}]})});
 const body=await res.text();
 const valid=res.ok&&(stream?body.includes("data: [DONE]")&&!body.includes('"error"'):!!JSON.parse(body).choices[0]?.message?.content);
 return {i,stream,status:res.status,valid,ms:elapsed()};
 }catch(e){return {i,stream,valid:false,error:e.message,ms:elapsed()}}
};
let finished=false;
const work=Promise.all(Array.from({length:+count},(_,i)=>one(i))).then(result=>{finished=true;return result});
let last="";
while(!finished){
 const t=await traffic();
 const sample={ms:elapsed(),replicas:t.Replicas,busy:t.Busy,queued:t.Queued,completed:t.Completed,phase:t.Phase};
 samples.push(sample);
 const key=[t.Replicas,t.Phase,t.Queued].join("/");
 if(key!==last){console.log(sample.ms,key);last=key}
 await sleep(500);
}
const results=await work,ms=Math.max(...results.map(r=>r.ms)),success=results.filter(r=>r.valid).length;
const sorted=results.map(r=>r.ms).sort((a,b)=>a-b);
const report={started,model,ms,success,rps:1000*success/ms,p95:sorted[Math.ceil(sorted.length*.95)-1],initial,samples,results,after:await traffic()};
console.log({success,ms,rps:report.rps,p95:report.p95});
await writeFile(out,JSON.stringify(report,null,2));
for(let i=0;i<90;i++){
 const t=await traffic();
 if(t.Replicas===t.Min&&!t.Phase&&!t.Busy&&!t.Queued){report.idle=t;break}
 await sleep(1000);
}
await writeFile(out,JSON.stringify(report,null,2));
if(success!==+count||!report.idle)process.exitCode=1;
