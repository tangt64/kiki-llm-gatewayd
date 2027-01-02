/* Run one bounded public streaming probe every five minutes for 24 hours. */
const fs = require("node:fs");
const path = require("node:path");
const {setTimeout: sleep} = require("node:timers/promises");
const {DatabaseSync} = require("node:sqlite");
const {chromium} = require(process.env.DUSTBOX_PLAYWRIGHT || "playwright-core");

const root = path.resolve(__dirname, "../..");
const publicPage = "https://www.dustbox.kr/project-gateway.html";
const run = path.resolve(process.argv[2]);
const every = 5 * 60_000;
const hours = 24 * 60 * 60_000;
const samples = hours / every;
const started = Date.now();
const ends = started + hours;
const journal = path.join(root, "bin/dustbox-health.sqlite3");
const prompts = [
    "Explain why the Moon has phases in about 35 words.",
    "Describe how a rainbow forms in about 35 words.",
    "Explain why we have seasons in about 35 words.",
    "Describe how tides work in about 35 words.",
];

function writeJson(name, value) {
    fs.writeFileSync(path.join(run, name), JSON.stringify(value, null, 2) + "\n");
}

async function probe(prompt) {
    let browser;
    try {
        browser = await chromium.launch({channel:"chrome", timeout:15000});
        const page = await browser.newPage();
        await page.goto(publicPage, {waitUntil:"domcontentloaded", timeout:20000});
        return await page.evaluate(async (message) => {
            const post = (op, fields = {}, timeout = 12000) => fetch("/api/gateway-demo", {
                method:"POST", headers:{"Content-Type":"application/json"}, cache:"no-store",
                signal:AbortSignal.timeout(timeout), body:JSON.stringify({op,...fields}),
            });
            const result = {ok:false, phase:"login"};
            try {
                const login = await post("login");
                result.http = login.status;
                if (!login.ok) return result;
                const {key} = await login.json();
                try {
                    const health = await post("status", {key});
                    result.statusHttp = health.status;
                    if (health.ok) {
                        const s = await health.json();
                        result.model = s.model;
                        result.ready = s.ready;
                        result.vram = s.vram;
                        result.modelVramMiB = s.placement?.dedicated_mib;
                        result.history = s.history;
                        if (s.model !== "Qwen3-8B") {
                            result.phase = "unexpected_model";
                            return result;
                        }
                    }
                } catch (error) {
                    result.statusError = error.name;
                }
                result.phase = "chat";
                const begin = performance.now();
                const response = await post("chat", {key, stream:true, messages:[message]}, 100000);
                result.http = response.status;
                if (!response.ok) {
                    const error = await response.json().catch(()=>({}));
                    result.reason = error.reason;
                    return result;
                }
                if (!response.headers.get("content-type")?.includes("application/x-ndjson")) {
                    result.phase = "unexpected_content_type";
                    return result;
                }
                const reader = response.body.pipeThrough(new TextDecoderStream()).getReader();
                let partial = "", deltas = 0, receivedDone = false;
                try {
                    for (;;) {
                        const chunk = await reader.read();
                        if (chunk.done) break;
                        const lines = (partial + chunk.value).split("\n");
                        partial = lines.pop();
                        for (const line of lines) {
                            if (!line) continue;
                            const event = JSON.parse(line);
                            if (event.type === "delta" && event.text) {
                                result.firstTokenMs ??= Math.round(performance.now()-begin);
                                deltas++;
                            }
                            if (event.type === "error") {
                                result.streamError = event.status;
                                return result;
                            }
                            if (event.type === "done") {
                                result.tokens = event.tokens;
                                result.tokensPerSecond = event.tokens_per_second;
                                result.totalMs = Math.round(performance.now()-begin);
                                receivedDone = true;
                            }
                        }
                    }
                } finally { await reader.cancel().catch(()=>{}); }
                result.deltas = deltas;
                result.ok = receivedDone && deltas > 0;
                result.phase = result.ok ? "complete" : "incomplete_stream";
                return result;
            } catch (error) {
                result.error = error.name;
                return result;
            }
        }, prompt);
    } catch (error) {
        return {ok:false,phase:"browser",error:error.name};
    } finally { if (browser) await browser.close().catch(()=>{}); }
}

function getJournal() {
    const db = new DatabaseSync(journal,{readOnly:true,timeout:1000});
    try {
        return db.prepare("SELECT component, online, at FROM events WHERE at>=? AND at<? ORDER BY id")
            .all(new Date(started).toISOString().replace("Z","+00:00"),new Date(ends).toISOString().replace("Z","+00:00"))
            .map(e=>({...e,online:Boolean(e.online)}));
    } finally { db.close(); }
}

function stats(values) {
    const ordered = values.filter(Number.isFinite).sort((a,b)=>a-b);
    if (!ordered.length) return null;
    const percentile = p => ordered[Math.ceil(ordered.length*p)-1];
    return {n:ordered.length,min:ordered[0],p50:percentile(.50),p95:percentile(.95),max:ordered.at(-1)};
}

function updateProgressReport(summary) {
    const {passed,failed,missed,failures,ttft,rate,free,modelMemory,events,journalError} = summary;
    const numbers = (s, decimals=0) => s ? [s.p50,s.p95,s.max].map(n=>n.toFixed(decimals)).join(" / ") : "—";
    const memory = s => s ? [s.min,s.p50,s.max].map(n=>n.toFixed(0)).join(" / ") : "—";
    const breakdown = Object.entries(failures).map(([k,n])=>k+" × "+n).join(", ") || "—";
    for (const en of [false,true]) {
        const name = path.join(root,en ? "PROGRESS.en.md" : "PROGRESS.md");
        const original = fs.readFileSync(name,"utf8");
        const nl = original.includes("\r\n") ? "\r\n" : "\n";
        const mark = "<!-- dustbox-soak:" + path.basename(run);
        const startMark = mark + ":start -->", endMark = mark + ":end -->";
        const rows = events.map(e=>"- `"+e.at+"` · "+e.component+" · "+(e.online?"online":"offline")).join("\n");
        const note = journalError
            ? (en ? "The local journal was unavailable. Events below come from the public status samples." : "로컬 이력 DB를 조회할 수 없어 공개 상태 응답에서 수집한 이력을 표시한다.")
            : (en ? "Incident events combine the local SQLite journal and public status responses." : "로컬 SQLite 이력과 공개 상태 응답의 이벤트를 합쳐 중복을 제거했다.");
        const header = en ? "Dustbox 24-hour public streaming test" : "Dustbox 공개 스트리밍 24시간 시험";
        const attempted = passed + failed;
        const failureRate = attempted ? (failed*100/attempted).toFixed(2)+"%" : "—";
        const period = new Date(started).toISOString()+" → "+new Date(ends).toISOString();
        const lines = en ? [
            "## "+header,
            "", period+" (UTC). One Qwen3-8B request every five minutes. First-token latency is measured from the public chat POST to the first visible text delta.",
            "", "| Metric | Result |", "|---|---|",
            "| Scheduled / attempted / successful / missed | "+samples+" / "+attempted+" / "+passed+" / "+missed+" |",
            "| Failed / failure rate among attempted | "+failed+" / "+failureRate+" |",
            "| Failure breakdown | "+breakdown+" |",
            "| First token p50 / p95 / max (ms) | "+numbers(ttft)+" |",
            "| Generation throughput p50 / p95 / max (tok/s) | "+numbers(rate,2)+" |",
            "| Free GPU VRAM min / p50 / max (MiB) | "+memory(free)+" |",
            "| Dedicated model VRAM min / p50 / max (MiB) | "+memory(modelMemory)+" |",
            "",note,"",rows || "No transitions were recorded in the test window.",
            "", "Raw samples and summary are stored locally in `bin/"+path.basename(run)+"`."
        ] : [
            "## "+header,
            "",period+" (UTC). 5분마다 Qwen3-8B에 1건 요청했다. 첫 토큰 지연은 공개 채팅 POST부터 첫 텍스트 조각까지의 시간이다.",
            "", "| 지표 | 결과 |", "|---|---|",
            "| 예정 / 시도 / 성공 / 미측정 | "+samples+" / "+attempted+" / "+passed+" / "+missed+" |",
            "| 실패 / 시도 대비 실패율 | "+failed+" / "+failureRate+" |",
            "| 실패 유형 | "+breakdown+" |",
            "| 첫 토큰 p50 / p95 / 최대 (ms) | "+numbers(ttft)+" |",
            "| 생성 처리량 p50 / p95 / 최대 (tok/s) | "+numbers(rate,2)+" |",
            "| GPU 가용 VRAM 최소 / p50 / 최대 (MiB) | "+memory(free)+" |",
            "| 모델 전용 VRAM 최소 / p50 / 최대 (MiB) | "+memory(modelMemory)+" |",
            "",note,"",rows || "측정 구간에 기록된 연결 상태 전환은 없었다.",
            "", "원시 표본과 집계는 로컬 `bin/"+path.basename(run)+"`에 보관했다."
        ];
        const section = [startMark,...lines,endMark].join(nl);
        const from = original.indexOf(startMark);
        const to = original.indexOf(endMark);
        const pos = original.indexOf("## ");
        const updated = from >= 0 && to > from
            ? original.slice(0,from)+section+original.slice(to+endMark.length)
            : original.slice(0,pos)+section+nl+nl+original.slice(pos);
        const temp = name + ".soak.tmp";
        fs.writeFileSync(temp,updated);
        fs.renameSync(temp,name);
    }
}

async function main() {
    fs.mkdirSync(run);
    writeJson("run.json",{pid:process.pid,started:new Date(started).toISOString(),ends:new Date(ends).toISOString(),samples,every});
    for (let index=0; index<samples; index++) {
        const planned = started + index*every;
        await sleep(Math.max(0,planned-Date.now()));
        const at = Date.now();
        const sample = at-planned>=every ? {missed:true,phase:"schedule_gap"} : await probe(prompts[index%prompts.length]);
        Object.assign(sample,{index:index+1,planned:new Date(planned).toISOString(),at:new Date(at).toISOString()});
        fs.appendFileSync(path.join(run,"samples.ndjson"),JSON.stringify(sample)+"\n");
        console.log(JSON.stringify({index:sample.index,ok:sample.ok,phase:sample.phase,http:sample.http,firstTokenMs:sample.firstTokenMs}));
    }
    await sleep(Math.max(0,ends-Date.now()));
    const records = fs.readFileSync(path.join(run,"samples.ndjson"),"utf8").trim().split("\n").map(line=>JSON.parse(line));
    const passed = records.filter(r=>r.ok);
    const failed = records.filter(r=>!r.ok && !r.missed);
    const events = new Map();
    let journalError;
    let diskEvents = [];
    try { diskEvents=getJournal(); } catch (e) { journalError=e.name; }
    for (const e of [...records.flatMap(r=>r.history || []),...diskEvents]) {
        if (Date.parse(e.at)>=started && Date.parse(e.at)<ends) events.set([e.component,e.online,e.at].join("|"),e);
    }
    const failures={};
    for (const r of failed) {
        const key=[r.phase,r.streamError || (r.http!==200 && r.http) || r.error || "",r.reason || ""].filter(Boolean).join(" ");
        failures[key]=(failures[key] || 0)+1;
    }
    const summary = {passed:passed.length,failed:failed.length,missed:samples-passed.length-failed.length, failures,
        ttft:stats(passed.map(r=>r.firstTokenMs)),rate:stats(passed.map(r=>r.tokensPerSecond)),
        free:stats(records.map(r=>r.vram?.find(g=>g.name.includes("RTX 3070"))?.free_mib)),
        modelMemory:stats(records.map(r=>r.modelVramMiB)),
        events:[...events.values()].sort((a,b)=>Date.parse(a.at)-Date.parse(b.at)),journalError};
    writeJson("summary.json",summary);
    updateProgressReport(summary);
    writeJson("complete.json",{at:new Date().toISOString(),report:["PROGRESS.md","PROGRESS.en.md"]});
}
main().catch(e=>{console.error(e.stack);process.exitCode=1;});
