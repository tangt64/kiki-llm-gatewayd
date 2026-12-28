import { spawn } from "node:child_process";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { createServer } from "node:net";

const sleep = ms => new Promise(r => setTimeout(r,ms));
const port = () => new Promise(resolve => {const s=createServer();s.listen(0,"127.0.0.1",()=>{const p=s.address().port;s.close(()=>resolve(p));});});
import {readFile} from "node:fs/promises";
import {X509Certificate,createHash} from "node:crypto";
const [base,cert,auto]=process.argv.slice(2);
const spki=new X509Certificate(await readFile(cert)).publicKey.export({type:"spki",format:"der"});
const pin=createHash("sha256").update(spki).digest("base64");
const root=await mkdtemp(join(tmpdir(),"kiki-security-")),debug=await port();
let ws;
const chrome=spawn(process.env.CHROME_BIN||"C:/Program Files/Google/Chrome/Application/chrome.exe",
 ["--headless=new","--no-first-run","--disable-gpu","--ignore-certificate-errors-spki-list="+pin,"--remote-debugging-port="+debug,"--user-data-dir="+root,base+"/#/workers"],{windowsHide:true,stdio:"ignore"});
async function until(fn,timeout=15000){
 const end=Date.now()+timeout;
 while(Date.now()<end){try{const v=await fn();if(v)return v;}catch{}await sleep(100);}
 throw Error("timed out");
}
try{
 const page=await until(async()=> (await (await fetch("http://127.0.0.1:"+debug+"/json/list")).json()).find(t=>t.type==="page"));
 ws=new WebSocket(page.webSocketDebuggerUrl);await new Promise((r,j)=>{ws.onopen=r;ws.onerror=j;});
 let seq=0; const pending=new Map(); ws.onmessage=e=>{const d=JSON.parse(e.data);if(pending.has(d.id)){pending.get(d.id)(d);pending.delete(d.id);}};
 const cdp=(method,params={})=>new Promise(resolve=>{const id=++seq;pending.set(id,resolve);ws.send(JSON.stringify({id,method,params}));});


 const evaluate=async expression=>{let r=await cdp("Runtime.evaluate",{expression,returnByValue:true,awaitPromise:true});if(r.result?.exceptionDetails)throw Error(JSON.stringify(r.result.exceptionDetails));return r.result?.result?.value;};
 const check=expr=>until(()=>evaluate(expr));
 await check('document.getElementById("security-rows")?.innerText.includes("TLS 1.3")');
 await check('document.getElementById("tls-expiry").innerText.includes("만료") && document.querySelector(".wordmark img").naturalWidth>0');
 if(auto==="True") await check('document.getElementById("tls-status").innerText.includes("자동 발급") && document.getElementById("tls-renew").innerText.includes("갱신 예정")');
 await evaluate('document.getElementById("join-host").value="browser-test";document.getElementById("join-form").requestSubmit()');
 await check('document.getElementById("join-secret").value.startsWith("join_")');
 await check('document.getElementById("security-rows").innerText.includes("browser-test")');
 await evaluate('window.confirm=()=>true;[...document.querySelectorAll("#security-rows tr")].find(tr=>tr.innerText.includes("browser-test")).querySelector("button").click()');
 await check('document.getElementById("security-rows").innerText.includes("폐기됨") && !document.getElementById("join-secret").value');
 console.log("Chrome TLS status, issuance, revocation and secret clearing passed");
}finally{
 ws?.close();chrome.kill();await sleep(800);await rm(root,{recursive:true,force:true,maxRetries:5});
}
