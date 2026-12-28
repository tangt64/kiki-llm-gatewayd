import { spawn, spawnSync } from "node:child_process";
import { mkdtemp, mkdir, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join, dirname, basename } from "node:path";
import { createServer } from "node:net";
import { randomBytes } from "node:crypto";
import assert from "node:assert/strict";
const sleep = ms => new Promise(r => setTimeout(r,ms));
const port = () => new Promise(resolve => {const s=createServer();s.listen(0,"127.0.0.1",()=>{const p=s.address().port;s.close(()=>resolve(p));});});
const faultModel=process.argv.slice(2).find(arg=>!arg.startsWith("--"));
const persistenceOnly=process.argv.includes("--persistence-only");
const multi=process.argv.includes("--multi");
if(multi&&!faultModel)throw Error("--multi requires a local larger GGUF path");
const root=await mkdtemp(join(tmpdir(),"kiki-ui-"));
const [gateway,upstream,rpc,debug] = await Promise.all([port(),port(),port(),port()]);
const base = "http://127.0.0.1:"+gateway, admin=randomBytes(20).toString("hex");
const env={...process.env,KIKI_WORKER_TOKEN:admin,KIKI_API_TOKEN:randomBytes(20).toString("hex")};
const processes=[];
function start(file,args){const p=spawn(file,args,{env,windowsHide:true,stdio:"ignore"});processes.push(p);return p;}
async function until(fn,timeout=60000){const end=Date.now()+timeout;while(Date.now()<end){try{const v=await fn();if(v)return v;}catch{}await sleep(50);}throw Error("condition timed out");}
let ws;
try {
 await mkdir(join(root,"models"));
 const gatewayArgs=["-model-state-dir",join(root,"model-state"),"-chat-dir",join(root,"chats"),"-listen","127.0.0.1:"+gateway,"-upstream","http://127.0.0.1:"+upstream,"-model-dir",(faultModel ? dirname(faultModel) : join(root,"models")),"-cache-dir",join(root,"cache"),"-cache-mib","32"];
 let gatewayProcess=start("bin/kiki-gatewayd.exe",gatewayArgs);
 await until(async()=> (await fetch(base+"/health")).ok);
 const workerArgs=["-id","ui-cpu","-device","CPU","-gateway",base,"-rpc","127.0.0.1:"+rpc];
 const supervised=process.argv.includes("--supervised");
 const childPids=[];
 let worker;
 if(supervised){
   worker=spawn("bin/kiki-worker.exe",[...workerArgs,"-supervise"],{env,windowsHide:true,stdio:["ignore","ignore","pipe"]});
   processes.push(worker);
   const {createInterface}=await import("node:readline");
   createInterface({input:worker.stderr}).on("line",line=>{
     const match=line.match(/supervised worker pid=(\d+)$/);
     if(match)childPids.push(Number(match[1]));
   });
 }else worker=start("bin/kiki-worker.exe",workerArgs);
 start("C:/Program Files/Google/Chrome/Application/chrome.exe",["--headless=new","--disable-gpu","--no-first-run","--remote-debugging-port="+debug,"--user-data-dir="+join(root,"chrome"),base]);
 const page=await until(async()=> (await (await fetch("http://127.0.0.1:"+debug+"/json/list")).json()).find(t=>t.type==="page"));
 ws=new WebSocket(page.webSocketDebuggerUrl);await new Promise((r,j)=>{ws.onopen=r;ws.onerror=j;});
 let seq=0; const pending=new Map(); const chatRequests=[];ws.onmessage=e=>{const d=JSON.parse(e.data);if(d.method==="Network.requestWillBeSent" && d.params.request.url.endsWith("/v1/chat/completions") && d.params.request.postData)chatRequests.push(JSON.parse(d.params.request.postData));if(pending.has(d.id)){pending.get(d.id)(d);pending.delete(d.id);}};
 const cdp=(method,params={})=>new Promise(resolve=>{const id=++seq;pending.set(id,resolve);ws.send(JSON.stringify({id,method,params}));});
 await cdp("Page.enable"); await cdp("Network.enable");
 
 const evaluate=async expression=>{let r=await cdp("Runtime.evaluate",{expression,returnByValue:true,awaitPromise:true});if(r.result?.exceptionDetails)throw Error(JSON.stringify(r.result.exceptionDetails));return r.result?.result?.value;};
 const check=async (expression, timeout=180000)=>{try{await until(()=>evaluate(expression),timeout);}catch(error){throw Error(expression+"; chat status="+await evaluate("document.getElementById('chat-status')?.textContent"),{cause:error});}};
 async function visit(page){
   await evaluate("location.hash='/"+page+"'");
   await check("document.querySelector('nav [aria-current]').hash==='#/"+page+"' && document.getElementById('"+page+"').offsetWidth>0",5000);
 }
 async function submit(form,values){
   await visit(form==="model-form"?"models":"cache");
   await check("!document.getElementById("+JSON.stringify(form)+").querySelector('button').disabled",10000);
   return evaluate("(()=>{const f=document.getElementById("+JSON.stringify(form)+");for(const [k,v] of Object.entries("+JSON.stringify(values)+"))f.elements.namedItem(k).value=v;f.requestSubmit();return true})()");
 }
 async function click(selector,text){
   await visit(selector.startsWith("#cache")?"cache":"models");
   return evaluate("(()=>{const b=[...document.querySelectorAll("+JSON.stringify(selector)+")].find(x=>x.textContent.includes("+JSON.stringify(text)+"));if(!b||b.disabled||!b.offsetWidth)return false;b.click();return true})()");
 }
 // Override confirmation only in the isolated browser test.
 await check("Boolean(document.getElementById('login-form'))");
 await evaluate("window.confirm=()=>true");
 await evaluate("document.getElementById('token').value='wrong';document.getElementById('login-form').requestSubmit()");
 await check("document.getElementById('login-error').textContent.includes('401')");
 await evaluate("document.getElementById('token').value="+JSON.stringify(admin)+";document.getElementById('login-form').requestSubmit()");
 await check("document.getElementById('cpu-count').textContent==='1'");
 await check("document.querySelector('#summary strong').textContent==='1' && !document.querySelector('#home').hidden");
 for (const page of ["workers","topology","models","cache","layers","benchmark","profiles","traffic","network","chat","journal","home"]) {
   await visit(page);
 }
 await evaluate("document.getElementById('find-page').click()");
 await check("document.querySelector('#search-pages[open] #matches a[href=\"#/chat\"]')!==null",3000);
 await evaluate("document.getElementById('search-pages').close()");
 console.log("PASS live overview, all navigation routes and menu search");
  const simulatedGPU={id:"simulated-gpu",instance:"ui-test",host_id:"fixture",rpc:"127.0.0.1:1",devices:[{name:"CUDA0",description:"Synthetic status only",total_mib:8192,free_mib:0}]};
 async function heartbeat(path){return fetch(base+"/internal/workers/"+path,{method:"POST",headers:{"Authorization":"Bearer "+admin,"Content-Type":"application/json"},body:JSON.stringify(simulatedGPU)});}
 assert((await heartbeat("heartbeat")).ok);
 await check("document.getElementById('gpu-count').textContent==='1'");
 assert((await heartbeat("departure")).ok);
 await check("document.getElementById('gpu-count').textContent==='0' && document.getElementById('worker-rows').textContent.includes('연결 끊김')");
 console.log("PASS browser authentication, CPU worker, simulated GPU status and departure");
 if(process.argv.includes("--navigation-only")) process.exitCode=0;
 else {
 if(process.argv.includes("--integrity")){
   await submit("download-form",{file:"bad-digest.gguf",url:"https://huggingface.co/ggml-org/tiny-llamas/resolve/main/stories15M-q4_0.gguf",sha256:"0".repeat(64),size:"19077344"});
   await check("document.getElementById('notice').textContent.includes('422')");
   const cache=await (await fetch(base+"/internal/cache",{headers:{Authorization:"Bearer "+admin}})).json();
   assert.equal(cache.entries?.length||0,0);
   assert.equal(cache.pending_bytes||0,0);
   console.log("PASS bad SHA-256 rejected with HTTP 422; no cache entry or pending reservation");
 }
 await submit("download-form",{file:"stories15M.gguf",url:"https://huggingface.co/ggml-org/tiny-llamas/resolve/main/stories15M-q4_0.gguf",sha256:"6151b1929d7f5aa3385d9ddef3393e55587c0a55de661562322bc51dfda93a04",size:"19077344"});
 await check("document.getElementById('cache-rows').textContent.includes('stories15M.gguf')");
 assert(await click("#cache-rows button","검증"));await check("document.getElementById('notice').textContent.includes('SHA-256 검증 완료')");
 console.log("PASS browser public download and hash verification");
 if(supervised){
   const get=async path=>{
     const response=await fetch(base+"/internal/"+path,{headers:{Authorization:"Bearer "+admin}});
     assert.ok(response.ok);return response.json();
   };
   await submit("model-form",{id:"watch",file:"stories15M.gguf",context:"1024",overhead:"512"});
   await check("document.querySelector('#model-status .model-card > .badge')?.textContent==='실행 중'");
   const allocation=async()=> (await get("groups"))[0].allocations[0];
   const original=await allocation();
   assert.equal(childPids.length,1);
   const startTime=Date.now();
   assert.equal(spawnSync("taskkill",["/PID",String(childPids[0]),"/F"],{windowsHide:true,stdio:"ignore"}).status,0);
   await until(()=>childPids.length>=2,30000);
   assert.notEqual(childPids[0],childPids[1]);
   await check("document.getElementById('model-status').textContent.includes('복구 성공 1회')",120000);
   const fresh=await allocation();
   assert.equal(fresh.worker_id,original.worker_id);
   assert.notEqual(fresh.instance,original.instance);
   assert.equal((await get("groups")).length,1);
   console.log("PASS supervisor restarted worker, model restored with new allocation in ms",Date.now()-startTime);
   await visit("journal");
   await check("document.getElementById('journal-items').innerText.includes('복구 완료')",15000);
   await visit("chat");
   await evaluate("document.getElementById('chat-token').value="+JSON.stringify(env.KIKI_API_TOKEN)+";document.getElementById('chat-token').dispatchEvent(new Event('input'));document.getElementById('chat-input').value='Once upon a time';document.getElementById('chat-max').value=16;document.getElementById('chat-form').requestSubmit()");
   await check("document.getElementById('chat-status').textContent==='응답 완료'");
   console.log("PASS journal and streaming chat after automatic recovery");
 }else if(process.argv.includes("--autoscale")){
   const get=async path=>{
     const res=await fetch(base+"/internal/"+path,{headers:{Authorization:"Bearer "+admin}});
     assert.ok(res.ok);return res.json();
   };
   const traffic=async()=> (await get("ui/benchmark")).traffic.find(t=>t.ID==="elastic");
   start("bin/kiki-worker.exe",["-id","scale-b","-device","CPU","-gateway",base,"-rpc","127.0.0.1:"+await port()]);
   await check("document.getElementById('cpu-count').textContent==='2'");
   await evaluate("location.hash='/models'");
   await submit("model-form",{id:"elastic",file:"stories15M.gguf",context:"1024",overhead:"512",replicas:"1",maxReplicas:"2"});
   await until(async()=> (await get("models"))[0]?.replicas[0]?.state==="ready");
   assert.equal((await traffic()).Max,2);
   await evaluate("location.hash='/traffic'");
   async function infer(){
     const res=await fetch(base+"/v1/chat/completions",{method:"POST",
       headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN,"Content-Type":"application/json"},
       body:JSON.stringify({model:"elastic",messages:[{role:"user",content:"Once upon a time"}],max_tokens:512,ignore_eos:true,temperature:0})});
     assert.equal(res.status,200);
     assert.ok((await res.json()).usage.completion_tokens>0);
   }
   for(let i=0;i<4;i++)await infer();
   const burst=await Promise.allSettled(Array.from({length:16},infer));
   for(const r of burst)if(r.status==="rejected")throw r.reason;
   const result=await traffic();
   console.log("Burst",result.Completed,result.Peak,result.Events);
   assert.equal(result.Completed,20);
   assert.ok(result.Peak>0);
   await check("document.getElementById('traffic-list').innerText.includes('복제본 2개 가동')",15000);
   await check("document.getElementById('traffic-list').innerText.includes('복제본 2 → 1')",45000);
   await until(async()=> (await get("groups")).length===1);
   assert.equal((await traffic()).Replicas,1);
   console.log("PASS scale 1 -> 2 -> 1", (await traffic()).Events);
   await evaluate("location.hash='/models'");
   assert(await click("#model-status button","종료"));
   await until(async()=> (await get("groups")).length===0);
 } else if(process.argv.includes("--replicas")){
   const get = async path => (await fetch(base+"/internal/"+path,{headers:{Authorization:"Bearer "+admin}})).json();
   const replicas = async () => (await get("models"))[0]?.replicas || [];
   const bothReady = async () => (await replicas()).filter(r=>r.state==="ready").length===2;
   async function waitForPair(){
     try { await until(bothReady,120000); }
     catch(err) { console.error("Replica states", (await replicas()).map(r=>[r.number,r.state,r.attempts])); throw err; }
   }
   const second = start("bin/kiki-worker.exe",["-id","replica-b","-device","CPU","-gateway",base,"-rpc","127.0.0.1:"+await port()]);
   await check("document.getElementById('cpu-count').textContent==='2'");
   await submit("model-form",{id:"pool",file:faultModel?basename(faultModel):"stories15M.gguf",context:"1024",overhead:"512",replicas:"2"});
   await waitForPair();
   await check("document.querySelectorAll('.replica').length===2");
   const initial=await replicas();
   assert.notEqual(initial[0].allocations[0].worker_id,initial[1].allocations[0].worker_id);
   async function infer(){
     const response=await fetch(base+"/v1/chat/completions",{method:"POST",headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN,"Content-Type":"application/json"},body:JSON.stringify({model:"pool",messages:[{role:"user",content:"Once upon a time"}],max_tokens:32,stream:true})});
     assert.equal(response.status,200);
     assert((await response.text()).includes("[DONE]"));
   }
   if (!process.argv.includes("--midstream")) { for(let i=0;i<4;i++) await infer();
   const before=(await replicas()).map(r=>r.requests);
   assert.equal(before[0]+before[1],4);
   await Promise.all([infer(),infer()]);
   assert.deepEqual((await replicas()).map(r=>r.requests),before.map(n=>n+1));
   console.log("PASS adaptive routing and concurrent SSE on both replicas",before); }
   if (process.argv.includes("--midstream")) {
     const prompt="Write the numbers 1 to 1000 in order. /no_think";
     const options={temperature:0,seed:42,ignore_eos:true};
     const reference=await fetch(base+"/v1/chat/completions",{method:"POST",headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN,"Content-Type":"application/json"},body:JSON.stringify({model:"pool",messages:[{role:"user",content:prompt}],max_tokens:64,stream:true,...options})});
     const expected=(await reference.text()).split("\n").filter(l=>l.startsWith("data:")&&!l.includes("[DONE]")).map(l=>JSON.parse(l.slice(5)).choices[0]?.delta?.content||"").join("");
     assert(expected.length>10);
     await evaluate("window.originalFetch=window.fetch;window.fetch=(url,opts)=>{if(url==='/v1/chat/completions')opts.body=JSON.stringify({...JSON.parse(opts.body),temperature:0,seed:42,ignore_eos:true});return originalFetch(url,opts)}");
     await evaluate("document.getElementById('chat-token').value="+JSON.stringify(env.KIKI_API_TOKEN)+";document.getElementById('chat-token').dispatchEvent(new Event('input'));document.getElementById('chat-input').value='Write the numbers 1 to 1000 in order. /no_think';document.getElementById('chat-max').value=64;document.getElementById('chat-form').requestSubmit()");
     const length=await until(()=>evaluate("document.querySelector('.assistant .chat-text')?.textContent.length || 0"),15000);
     const active=Number((await evaluate("document.querySelector('.chat-route').textContent")).match(/복제본 ([12])/)[1]);
     console.log("observed chars",length,"expected",expected.length);const victim=initial[active-1].allocations[0].worker_id==="ui-cpu"?worker:second;
     assert.equal(spawnSync("taskkill",["/PID",String(victim.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"}).status,0);
     await check("document.getElementById('chat-status').textContent==='응답 완료' && document.getElementById('chat-storage').textContent.includes('저장 완료')",60000);
     const answer=await evaluate("document.querySelector('.assistant .chat-text').textContent");
     const route=await evaluate("document.querySelector('.chat-route').textContent");
     assert(route.includes(active+" → "+(3-active)),route);
     assert.equal(answer,expected);
     const saved=await get("chat/sessions/"+await evaluate("document.getElementById('chat-session').value"));
     assert.equal(saved.turns.length,1);
     assert.equal(saved.turns[0].answer,expected);
     console.log("PASS live stream failover",route,"before kill",length,"final",answer.length,"exact match and one saved turn");
   } else {
   const failed=initial[0].allocations[0].worker_id;
   const prior=(await replicas()).map(r=>r.requests);
   const victim=failed==="ui-cpu"?worker:second;
   assert.equal(spawnSync("taskkill",["/PID",String(victim.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"}).status,0);
   await until(async()=> (await replicas())[0]?.state==="waiting");
   await infer();
   assert.equal((await replicas())[1].requests,prior[1]+1);
   await check("document.getElementById('model-status').textContent.includes('1 / 2')");
   await evaluate("document.getElementById('chat-token').value="+JSON.stringify(env.KIKI_API_TOKEN)+";document.getElementById('chat-token').dispatchEvent(new Event('input'));document.getElementById('chat-input').value='Once upon a time';document.getElementById('chat-max').value=16;document.getElementById('chat-form').requestSubmit()");
   await check("document.getElementById('chat-status').textContent==='응답 완료' && document.getElementById('chat-storage').textContent.includes('저장 완료')",30000);
   assert.equal((await replicas())[1].requests,prior[1]+2);
   console.log("PASS worker loss, surviving replica served API and Web UI chat");
   start("bin/kiki-worker.exe",["-id",failed,"-device","CPU","-gateway",base,"-rpc","127.0.0.1:"+await port()]);
   await waitForPair();
   await Promise.all([infer(),infer()]);
   assert.deepEqual((await replicas()).map(r=>r.requests),[prior[0]+1,prior[1]+3]);
   assert.equal((await replicas())[1].recoveries,0);
   assert.equal(spawnSync("taskkill",["/PID",String(gatewayProcess.pid),"/F"],{windowsHide:true,stdio:"ignore"}).status,0);
   gatewayProcess=start("bin/kiki-gatewayd.exe",gatewayArgs);
   await waitForPair();
   await infer();
   assert.equal((await get("groups")).length,2);
   assert(await click("#model-status button","종료"));
   await until(async()=> (await get("models")).length===0);
   assert.deepEqual(await get("groups"),[]);
   assert(!(await get("cache")).entries[0].pinned);
   console.log("PASS recovered replica rejoined routing, restart restored both, UI stop released both reservations and pin");
   }
 } else if(multi){
   const apiGet=async path=>{const res=await fetch(base+path,{headers:{Authorization:"Bearer "+admin}});assert(res.ok);return res.json();};
   const status=async id=>(await apiGet("/internal/models")).find(m=>m.group.request.id===id);
   const group=async id=>(await apiGet("/internal/groups")).find(g=>g.request.id===id);
   const infer=(model,prompt,max_tokens=16)=>fetch(base+"/v1/chat/completions",{method:"POST",headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN,"Content-Type":"application/json"},body:JSON.stringify({model,messages:[{role:"user",content:prompt}],max_tokens,stream:true})});
   async function completed(response){assert.equal(response.status,200);const data=await response.text();assert(data.includes("[DONE]")&&data.includes("content"),data);return data;}
   async function ready(id){await until(async()=> (await status(id))?.state==="ready",180000);}
   async function choose(id){await evaluate("document.getElementById('chat-model').value="+JSON.stringify(id)+";document.getElementById('chat-model').dispatchEvent(new Event('change'))");await check("document.getElementById('chat-model').value==="+JSON.stringify(id));}
   async function chat(prompt,tokens=16){
     await evaluate("(()=>{const t=document.getElementById('chat-token');t.value="+JSON.stringify(env.KIKI_API_TOKEN)+";t.dispatchEvent(new Event('input'));document.getElementById('chat-max').value="+tokens+";document.getElementById('chat-input').value="+JSON.stringify(prompt)+"})()");
     await check("!document.getElementById('chat-send').disabled");
     await evaluate("document.getElementById('chat-form').requestSubmit()");
     await check("document.getElementById('chat-status').textContent==='응답 완료' && document.getElementById('chat-storage').textContent.includes('저장 완료')");
     return await evaluate("document.getElementById('chat-session').value");
   }
   await submit("model-form",{id:"tiny",file:"stories15M.gguf",context:"1024",overhead:"512"});
   await ready("tiny");
   const secondPort=await port();
   let otherWorker=start("bin/kiki-worker.exe",["-id","ui-cpu-b","-device","CPU","-gateway",base,"-rpc","127.0.0.1:"+secondPort]);
   await check("document.getElementById('cpu-count').textContent==='2'");
   await submit("model-form",{id:"large",file:basename(faultModel),context:"2048",overhead:"512"});
   await ready("large");
   await check("document.getElementById('model-count').textContent==='2'");
   const groups=await apiGet("/internal/groups");
   assert.equal(groups.length,2);
   const tinyGroup=await group("tiny"),largeGroup=await group("large");
   assert.equal(tinyGroup.allocations.length,1);assert.equal(largeGroup.allocations.length,1);
   assert.notEqual(tinyGroup.allocations[0].worker_id,largeGroup.allocations[0].worker_id);
   assert.equal(tinyGroup.allocations[0].host_id,largeGroup.allocations[0].host_id);
   const modelList=await(await fetch(base+"/v1/models",{headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN}})).json();
   assert.deepEqual(modelList.data.map(m=>m.id).sort(),["large","tiny"]);
   assert.equal((await infer("unknown","hello")).status,404);
   console.log("PASS two different GGUF models ready in Web UI, distinct CPU RPC reservations on same host");
   await choose("tiny");
   const tinySession=await chat("Once upon a time there was a little fox",16);
   await choose("large");
   const largeSession=await chat("Remember this secret code: KIWI-742. Reply only OK. /no_think",16);
   assert(tinySession&&largeSession&&tinySession!==largeSession);
   assert.equal((await apiGet("/internal/chat/sessions/"+tinySession)).model,"tiny");
   assert.equal((await apiGet("/internal/chat/sessions/"+largeSession)).model,"large");
   console.log("PASS independent Web UI chat sessions for both models");
   const largeStream=await infer("large","Write the integers from 1 to 1000 separated by spaces. /no_think",96);
   assert.equal(largeStream.status,200);
   await Promise.all([completed(largeStream),infer("large","another request",8).then(completed),
     infer("tiny","Once upon a time",16).then(completed)]);
   const load=(await apiGet("/internal/ui/benchmark")).traffic.find(t=>t.ID==="large");
   assert.ok(load.Peak>=1,"second request did not enter the queue");
   console.log("PASS concurrent model streams; queued request completed");
   const dead=tinyGroup.allocations[0].worker_id === "ui-cpu" ? worker : otherWorker;
   const failedId=tinyGroup.allocations[0].worker_id;
   spawnSync("taskkill",["/PID",String(dead.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"});
   await until(async()=> (await status("tiny"))?.state==="waiting");
   assert.equal((await status("large")).state,"ready");
   assert.deepEqual((await group("large")).allocations,largeGroup.allocations);
   assert.equal((await infer("tiny","unavailable")).status,503);
   await completed(await infer("large","Say hello. /no_think",8));
   console.log("PASS one worker failure isolated; second model retained reservation and generated while first waited");
   const freshPort=await port();
   const recoveredWorker=start("bin/kiki-worker.exe",["-id",failedId,"-device","CPU","-gateway",base,"-rpc","127.0.0.1:"+freshPort]);
   if(failedId==="ui-cpu")worker=recoveredWorker;else otherWorker=recoveredWorker;
   await ready("tiny");
   assert.equal((await status("tiny")).recoveries,1);
   assert.equal((await status("large")).recoveries,0);
   assert.notEqual((await group("tiny")).allocations[0].instance,tinyGroup.allocations[0].instance);
   assert.deepEqual((await group("large")).allocations,largeGroup.allocations);
   await evaluate("document.getElementById('chat-session').value="+JSON.stringify(tinySession)+";document.getElementById('chat-session').dispatchEvent(new Event('change'))");
   await check("document.getElementById('chat-model').value==='tiny' && document.getElementById('chat-log').textContent.includes('little fox')");
   assert.equal(await chat("Continue the fox story",16),tinySession);
   const resumed=await apiGet("/internal/chat/sessions/"+tinySession);
   assert.equal(resumed.turns.length,2);
   assert.equal(chatRequests.at(-1).messages[0].content,resumed.turns[0].prompt);
   console.log("PASS failed model recovered on fresh worker and continued original chat");
   spawnSync("taskkill",["/PID",String(gatewayProcess.pid),"/F"],{windowsHide:true,stdio:"ignore"});
   await until(async()=>{try{await fetch(base+"/health");return false}catch{return true}});
   gatewayProcess=start("bin/kiki-gatewayd.exe",gatewayArgs);
   await until(async()=> (await fetch(base+"/health")).ok);
   await Promise.all([ready("tiny"),ready("large")]);
   assert.equal((await status("tiny")).restored,true);assert.equal((await status("large")).restored,true);
   assert.equal((await apiGet("/internal/groups")).length,2);
   await cdp("Page.reload");
   await check("!document.getElementById('login').hidden");
   await evaluate("window.confirm=()=>true;document.getElementById('token').value="+JSON.stringify(admin)+";document.getElementById('login-form').requestSubmit()");
   await check("document.getElementById('model-count').textContent==='2' && document.getElementById('chat-session').options.length>=3");
   await evaluate("document.getElementById('chat-session').value="+JSON.stringify(largeSession)+";document.getElementById('chat-session').dispatchEvent(new Event('change'))");
   await check("document.getElementById('chat-model').value==='large' && document.getElementById('chat-log').textContent.includes('KIWI-742')");
   assert.equal(await chat("What was the secret code I asked you to remember? Reply only with the code. /no_think",32),largeSession);
   const savedLarge=await apiGet("/internal/chat/sessions/"+largeSession);
   assert(savedLarge.turns[1].answer.includes("KIWI-742"),savedLarge.turns[1].answer);
   console.log("PASS both models automatically restored after gateway restart with original chat context");
   async function stopModel(id) {
     assert(await evaluate("(()=>{const card=[...document.querySelectorAll('.model-card')].find(c=>c.querySelector('strong').textContent.endsWith(' · '+"+JSON.stringify(id)+"));if(!card)return false;[...card.querySelectorAll('button')].find(b=>b.textContent==='종료').click();return true})()"));
     await until(async()=> !(await status(id)));
   }
   await stopModel("tiny");
   assert.equal((await status("large")).state,"ready");
   assert.equal((await apiGet("/internal/groups")).length,1);
   assert(!(await apiGet("/internal/cache")).entries[0].pinned);
   await completed(await infer("large","Say OK. /no_think",8));
   await stopModel("large");
   assert.deepEqual(await apiGet("/internal/groups"),[]);
   console.log("PASS per-model Web UI stop, cache unpin and remaining model inference");
 } else {
 await submit("model-form",{id:"tiny",file:"stories15M.gguf",context:"1024",overhead:"512"});
 await check("document.querySelector('#model-status .model-card > .badge')?.textContent==='실행 중'");
 await check("document.getElementById('cache-rows').textContent.includes('실행 보호')");
 await check("document.querySelector('#cache-rows button.danger').disabled");
 console.log("PASS browser model launch and cache pin");
 async function chat(prompt,maxTokens,credential=env.KIKI_API_TOKEN) {
   await visit("chat");
   await evaluate("(()=>{const token=document.getElementById('chat-token');token.value="+JSON.stringify(credential)+";token.dispatchEvent(new Event('input'));document.getElementById('chat-max').value="+JSON.stringify(maxTokens)+";document.getElementById('chat-input').value="+JSON.stringify(prompt)+";return true})()");
   await check("!document.getElementById('chat-send').disabled");
   await evaluate("document.getElementById('chat-form').requestSubmit()");
 }
 await check("document.getElementById('chat-model').value==='tiny'");
 await chat("Once upon a time",16,admin);
 await check("document.getElementById('chat-status').textContent.includes('401') && !document.getElementById('chat-clear').disabled");
 await evaluate("document.getElementById('chat-clear').click()");
 await chat("Once upon a time",16);
 await check("document.getElementById('chat-status').textContent==='응답 완료' && !document.getElementById('chat-clear').disabled");
 assert(await evaluate("document.querySelector('.chat-message.assistant .chat-text').textContent.length>0"));
 console.log("PASS browser chat: separate inference authentication and completed streamed response");
 await evaluate("document.getElementById('chat-clear').click()");
 if(faultModel){
   assert(await click("#model-status button","종료"));
   await check("document.getElementById('model-count').textContent==='0'");
   await submit("model-form",{id:"fault-model",file:basename(faultModel),context:"4096",overhead:"512"});
   await check("document.getElementById('chat-model').value==='fault-model' && !document.getElementById('chat-send').disabled",120000);
 }
 if(!persistenceOnly){
 if(faultModel){
 await chat("Write the integers from 1 to 1000 separated by spaces. Output only the numbers. /no_think",512);
 // Observe a nonempty response while the actual streaming request is still active.
 const deadline=Date.now()+120000;let partial=0;
 while(Date.now()<deadline){
   partial=await evaluate("document.getElementById('chat-status').textContent.includes('생성 중') ? (document.querySelector('.chat-message.assistant .chat-text')?.textContent.length || 0) : 0");
   if(partial>0) break;
   await sleep(20);
 }
 assert(partial>0,"no live streamed text observed before fault");
 spawnSync("taskkill",["/PID",String(worker.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"});
 await check("document.getElementById('chat-status').textContent.includes('응답 중단') && document.querySelector('.chat-message.assistant.interrupted .chat-text').textContent.length>0");
 console.log("PASS browser chat: real CPU worker killed during streaming, partial output retained; observed chars="+partial);
 } else {
   spawnSync("taskkill",["/PID",String(worker.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"});
   console.log("Streaming fault test skipped: provide a local larger GGUF path; testing idle worker recovery.");
 }
 await check("document.getElementById('model-status').textContent.includes('자원 대기')");
 const rpc2=await port();worker=start("bin/kiki-worker.exe",[...workerArgs.slice(0,-1),"127.0.0.1:"+rpc2]);
 await check("document.getElementById('model-status').textContent.includes('복구 성공 1회')",120000);
 await check("!document.getElementById('chat-send').disabled");
 await chat("Once upon a time there was a small cat. /no_think",16);
 await check("document.getElementById('chat-status').textContent==='응답 완료' && !document.getElementById('chat-clear').disabled");
 assert(await evaluate("document.querySelector('.chat-message.assistant:last-child .chat-text').textContent.length>0"));
  console.log("PASS browser chat: new streamed completion after recovery");
 }
 await check("!document.getElementById('chat-clear').disabled");
 await evaluate("document.getElementById('chat-clear').click()");
 const remember="Remember this secret code: KIWI-742. Reply only OK. /no_think";
 await chat(remember,16);
 await check("document.getElementById('chat-status').textContent==='응답 완료' && document.getElementById('chat-storage').textContent.includes('저장 완료')");
 const rememberedSession=await evaluate("document.getElementById('chat-session').value");
 const answerBefore=await evaluate("document.querySelector('.chat-message.assistant .chat-text').textContent");
 assert(rememberedSession && answerBefore);
 await evaluate("document.getElementById('chat-title').value='Restart persistence';document.getElementById('chat-rename').click()");
 await check("document.getElementById('chat-storage').textContent.includes('세션 이름 저장 완료')");
 const apiGet=async path=>{const response=await fetch(base+path,{headers:{Authorization:"Bearer "+admin}});assert(response.ok);return response.json();};
 const stored=await apiGet("/internal/chat/sessions/"+rememberedSession);
 assert.equal(stored.title,"Restart persistence");
 assert.equal(stored.turns[0].prompt,remember);
 assert.equal(stored.turns[0].answer,answerBefore);
 assert.equal((await fetch(base+"/internal/chat/sessions",{headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN}})).status,401);
 // Kill only the gateway. Its owned Windows model process must exit too.
 const oldGroup=(await apiGet("/internal/groups"))[0];
 assert(oldGroup.allocations.length>0);
 spawnSync("taskkill",["/PID",String(gatewayProcess.pid),"/F"],{windowsHide:true,stdio:"ignore"});
 await until(async()=>{try{await fetch(base+"/health");return false;}catch{return true;}});
 await until(async()=>{try{await fetch("http://127.0.0.1:"+upstream+"/health");return false;}catch{return true;}},15000);
 // Keep the worker offline across startup, then connect a new incarnation.
 spawnSync("taskkill",["/PID",String(worker.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"});
 gatewayProcess=start("bin/kiki-gatewayd.exe",gatewayArgs);
 await until(async()=> (await fetch(base+"/health")).ok);
 const waiting=await until(async()=>{const models=await apiGet("/internal/models");return models[0]?.state==="waiting" && models[0];});
 assert(waiting.restored && waiting.group.request.id===(faultModel?"fault-model":"tiny"));
 assert.equal(waiting.context,faultModel?4096:1024);
 assert.equal(waiting.group.request.allow_cpu,true);
 assert.equal(waiting.group.request.overhead_mib,512);
 assert.deepEqual(await apiGet("/internal/workers"),[]);
 assert.deepEqual(await apiGet("/internal/groups"),[]);
 const attemptBefore=waiting.recovery_attempts;
 if(!faultModel) assert((await apiGet("/internal/cache")).entries[0].pinned);
 await cdp("Page.reload");
 await check("!document.getElementById('login').hidden");
 await evaluate("window.confirm=()=>true;document.getElementById('token').value="+JSON.stringify(admin)+";document.getElementById('login-form').requestSubmit()");
 await check("document.getElementById('chat-session').value==="+JSON.stringify(rememberedSession)+" && document.getElementById('chat-log').textContent.includes('KIWI-742')");
 assert.equal((await apiGet("/internal/chat/sessions/"+rememberedSession)).turns[0].answer,answerBefore);
 assert(await evaluate("document.getElementById('chat-token').value===''"));
 await evaluate("document.getElementById('chat-token').value="+JSON.stringify(env.KIKI_API_TOKEN)+";document.getElementById('chat-token').dispatchEvent(new Event('input'))");
 await check("document.getElementById('model-status').textContent.includes('자원 대기') && document.getElementById('chat-send').disabled");
 const delayedAt=Date.now();
 await sleep(5000);
 const delayed=(await apiGet("/internal/models"))[0];
 assert.equal(delayed.state,"waiting");
 assert(delayed.recovery_attempts>attemptBefore);
 assert.deepEqual(await apiGet("/internal/groups"),[]);
 assert.equal((await fetch(base+"/v1/chat/completions",{method:"POST",headers:{Authorization:"Bearer "+env.KIKI_API_TOKEN,"Content-Type":"application/json"},body:JSON.stringify({model:waiting.group.request.id,messages:[{role:"user",content:"test"}],stream:true})})).status,503);
 console.log("PASS gateway restart without worker, old child exited, preserved model intent and chat; waiting retries="+delayed.recovery_attempts);
 const reconnectPort=await port();
 worker=start("bin/kiki-worker.exe",[...workerArgs.slice(0,-1),"127.0.0.1:"+reconnectPort]);
 await check("document.querySelector('#model-status .model-card > .badge')?.textContent==='실행 중' && !document.getElementById('chat-send').disabled",120000);
 const recovered=(await apiGet("/internal/models"))[0];
 const groups=await apiGet("/internal/groups");
 assert(recovered.restored && recovered.recoveries===1);
 assert.equal(groups.length,1);
 assert.equal(groups[0].state,"ready");
 assert(groups[0].allocations.length>0 && groups[0].allocations.every(a=>a.instance!==oldGroup.allocations[0].instance && a.rpc.endsWith(":"+reconnectPort)));
 if(!faultModel) assert((await apiGet("/internal/cache")).entries[0].pinned);
 console.log("PASS late worker reconnected and model automatically restored on fresh reservation; seconds="+((Date.now()-delayedAt)/1000).toFixed(2));
 await chat("What was the secret code I asked you to remember? Reply only with the code. /no_think",32);
 await check("document.getElementById('chat-status').textContent==='응답 완료' && document.getElementById('chat-storage').textContent.includes('저장 완료')");
 const continued=await apiGet("/internal/chat/sessions/"+rememberedSession);
 assert.equal(continued.turns.length,2);
 assert.deepEqual(chatRequests.at(-1).messages.slice(0,2),[{role:"user",content:remember},{role:"assistant",content:answerBefore}]);
 if(faultModel) assert(continued.turns[1].answer.includes("KIWI-742"),continued.turns[1].answer);
 console.log("PASS browser gateway process restart, restored transcript and actual continued inference; turns="+continued.turns.length+"; recalled="+continued.turns[1].answer.includes("KIWI-742"));
 await evaluate("document.getElementById('chat-clear').click()");
 await chat("Another independent conversation. /no_think",16);
 await check("document.getElementById('chat-storage').textContent.includes('저장 완료')");
 const other=await evaluate("document.getElementById('chat-session').value");
 assert(other && other!==rememberedSession);
 await evaluate("document.getElementById('chat-session').value="+JSON.stringify(rememberedSession)+";document.getElementById('chat-session').dispatchEvent(new Event('change'))");
 await check("document.getElementById('chat-log').textContent.includes('KIWI-742')");
 await evaluate("document.getElementById('chat-session').value="+JSON.stringify(other)+";document.getElementById('chat-session').dispatchEvent(new Event('change'))");
 await check("document.getElementById('chat-log').textContent.includes('Another independent conversation')");
 await evaluate("document.getElementById('chat-delete').click()");
 await check("document.getElementById('chat-session').value===''");
 assert.equal((await fetch(base+"/internal/chat/sessions/"+other,{headers:{Authorization:"Bearer "+admin}})).status,404);
 console.log("PASS browser session creation, switching, rename, deletion and authorization");
 assert(await click("#model-status button","종료"));await check("document.getElementById('model-count').textContent==='0'");
 await check("document.getElementById('cache-rows').textContent.includes('저장됨')");
 assert(await click("#cache-rows button","삭제"));await check("document.getElementById('cache-rows').textContent.includes('저장된 모델이 없습니다')");
  console.log("PASS browser recovery, stop, unpin, deletion");
 await submit("download-form",{file:"stories15M.gguf",url:"https://huggingface.co/ggml-org/tiny-llamas/resolve/main/stories15M-q4_0.gguf",sha256:"6151b1929d7f5aa3385d9ddef3393e55587c0a55de661562322bc51dfda93a04",size:"19077344"});
 await check("document.getElementById('cache-rows').textContent.includes('stories15M.gguf')");
 await submit("prune-form",{target:"0"});
 await check("document.getElementById('notice').textContent.includes('캐시 정리 완료')");
 await check("document.getElementById('cache-rows').textContent.includes('저장된 모델이 없습니다')");
 await evaluate("document.getElementById('logout').click()");
 await check("!document.getElementById('login').hidden && document.getElementById('dashboard').hidden");
  console.log("PASS browser cache prune and logout");
 spawnSync("taskkill",["/PID",String(gatewayProcess.pid),"/F"],{windowsHide:true,stdio:"ignore"});
 await until(async()=>{try{await fetch(base+"/health");return false;}catch{return true;}});
 gatewayProcess=start("bin/kiki-gatewayd.exe",gatewayArgs);
 await until(async()=> (await fetch(base+"/health")).ok);
 await until(async()=> (await apiGet("/internal/workers")).length===1);
 await sleep(3000);
 assert.deepEqual(await apiGet("/internal/models"),[]);
 assert.deepEqual(await apiGet("/internal/groups"),[]);
 console.log("PASS explicitly stopped model remains stopped after gateway restart");
 }
 }
} finally {ws?.close();for(const p of processes.reverse()){if(p.exitCode===null){spawn("taskkill",["/PID",String(p.pid),"/T","/F"],{windowsHide:true,stdio:"ignore"});}} await sleep(1500);await rm(root,{recursive:true,force:true}).catch(()=>{});}
