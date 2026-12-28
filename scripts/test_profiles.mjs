import {writeFile} from 'node:fs/promises';
import {setTimeout as wait} from 'node:timers/promises';
const [phase,file]=process.argv.slice(2);
if(!['before','after','mixed'].includes(phase)||!file||!process.env.KIKI_API_TOKEN||!process.env.KIKI_WORKER_TOKEN)throw Error('Set local tokens and supply before/after/mixed and output path');
const base='http://127.0.0.1:19480',model='Qwen3-8B';
async function read(){
 const r=await fetch(base+'/internal/ui/benchmark',{headers:{Authorization:'Bearer '+process.env.KIKI_WORKER_TOKEN}});
 const {profiles,traffic}=await r.json();
 if(profiles.Failure)throw Error(profiles.Failure);
 return {profile:profiles.Entries?.find(p=>p.Model===model)??null,route:traffic.find(m=>m.ID===model)?.Routing};
}
const initial=await read(),rows=[];
if(phase==='after'&&!(initial.profile?.Loaded>0))throw Error('profile not restored');
for(let i=0;i<8;i++){
 const mixed=phase==='mixed',stream=i%2===1, budget=(mixed?[4,10,6,14]:[8,48,16,32])[i%4];
 const content=mixed?'A little bird flies over the hills. '.repeat([1,6,3,12][i%4])+' Tell a story about it. /no_think':'Answer with one number only. What is '+(11+i)+' plus 12? /no_think';
 const body={model,stream,ignore_eos:mixed,temperature:0,seed:42,cache_prompt:false,max_tokens:budget,messages:[{role:'user',content}]};
 if(mixed&&stream||i%4===3)body.stream_options={include_usage:true};
 const res=await fetch(base+'/v1/chat/completions',{method:'POST',headers:{Authorization:'Bearer '+process.env.KIKI_API_TOKEN,'Content-Type':'application/json'},body:JSON.stringify(body)});
 const raw=await res.text();
 if(!res.ok||stream&&!raw.includes('[DONE]'))throw Error('response '+res.status);
 const frames=stream?raw.split('\n').filter(l=>l.startsWith('data: {')).map(l=>JSON.parse(l.slice(6))):[JSON.parse(raw)];
 const usage=frames.findLast(f=>f.usage)?.usage;
 let sample;
 for(let j=0;j<50;j++){
 sample=await read();if(sample.profile?.Count===(initial.profile?.Count||0)+i+1)break;
 await wait(100);
 }
 const p=sample.profile,x=p?.Last;
 if(p?.Count!==(initial.profile?.Count||0)+i+1)throw Error('missing usage for request '+i+' stream='+stream);
 if((!stream||body.stream_options)&&(!usage||usage.prompt_tokens!==x.Input||usage.completion_tokens!==x.Output))throw Error('usage mismatch');
 if(stream&&!body.stream_options&&usage)throw Error('unexpected usage frame');
 rows.push({stream,budget,actualInput:x.Input,actualOutput:x.Output,ms:x.Millis,estimate:x.Prediction,baseline:x.Baseline,learned:sample.route.Learned,count:p.Count});
 console.log(i,stream,x.Input,x.Output,x.Millis.toFixed(0),x.Prediction.toFixed(0),x.Baseline.toFixed(0));
 await writeFile(file,JSON.stringify({phase,initial,rows,final:sample},null,2));
}

