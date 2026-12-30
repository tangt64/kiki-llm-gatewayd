"use strict";
const $ = id => document.getElementById(id);
let token = "", config = null, session = 0, polling = false, modelBusy = false, downloadBusy = false;
const knownWorkers = new Map();
const pending = new Set();
const list = value => Array.isArray(value) ? value : [];
const mib = n => Number(n || 0).toLocaleString("ko-KR") + " MiB";
function bytes(n) {
  let value = Number(n || 0), i = 0;
  const units = ["B", "KiB", "MiB", "GiB", "TiB"];
  while (value >= 1024 && i < units.length - 1) { value /= 1024; i++; }
  return value.toLocaleString("ko-KR", {maximumFractionDigits: 1}) + " " + units[i];
}
function node(tag, text, className) {
  const el = document.createElement(tag);
  if (text != null) el.textContent = text;
  if (className) el.className = className;
  return el;
}
function badge(text, tone = "") { return node("span", text, "badge " + tone); }
function action(text, handler, disabled = false, danger = false) {
  const button = node("button", text, danger ? "danger" : "secondary");
  button.type = "button"; button.disabled = disabled; button.addEventListener("click", handler);
  return button;
}
function row(body, values) {
  const tr = node("tr");
  for (const value of values) {
    const td = node("td");
    td.append(value instanceof Node ? value : document.createTextNode(String(value ?? "—")));
    tr.append(td);
  }
  body.append(tr);
}
function empty(body, count, message) {
  const tr = node("tr"), td = node("td", message, "empty");
  td.colSpan = count; tr.append(td); body.append(tr);
}
function meter(label, value, maximum) {
  const el = node("div", label), progress = node("progress");
  progress.max = Math.max(1, maximum || 0); progress.value = Math.max(0, Math.min(value || 0, progress.max));
  progress.setAttribute("aria-label", label); el.append(progress); return el;
}
function notify(message, error = false) {
  $("notice").hidden = false; $("notice").textContent = message;
  $("notice").classList.toggle("error", error);
}
let localUI = document.body.hasAttribute("data-local");
function requestHeaders(secret) {
  const auth = localUI ? {"X-Kiki-UI":"local"} : {Authorization:"Bearer " + secret};
  return {...auth, "Content-Type":"application/json"};
}
async function api(path, method = "GET", data) {
  const response = await fetch(path, {
    method, cache: "no-store", headers: requestHeaders(token),
    ...(data === undefined ? {} : {body: JSON.stringify(data)})
  });
  if (!response.ok) {
    const raw = await response.text();
    let detail = raw.trim();
    try { detail = JSON.parse(raw).error || detail; } catch {}
    const error = new Error(response.status + " · " + detail); error.status = response.status; throw error;
  }
  return response.status === 204 ? null : response.json();
}
function disconnect(message = "") {
  $("shared-panel").hidden=true;
 clearJoin(); $("security-rows").replaceChildren();
  $("prefetch-result").textContent = "";
  $("prefetch-form").reset();
  resetHome();
  localUI = false;
  chatToken.closest("label").hidden = false;
  $("logout").hidden = false;
  token = ""; config = null; session++; polling = false; modelBusy = false; downloadBusy = false;
  pending.clear(); knownWorkers.clear(); layerKey=null; $("gpu-memory").replaceChildren(); $("layer-map").replaceChildren(); diskTasks.clear(); $("worker-disks").replaceChildren(); samples.clear(); resetTopology(); $("plots").replaceChildren(); resetChat();
  $("dashboard").hidden = true; $("login").hidden = false;
  $("connection").className = "badge"; $("connection").textContent = "연결 대기";
  $("login-error").textContent = message; $("token").value = ""; $("notice").hidden = true;
  for (const id of ["download-form", "model-form", "prune-form"]) $(id).reset();
}
$("login-form").addEventListener("submit", async event => {
  event.preventDefault();
  await connect();
});
async function connect() {
  const button = $("login-form").querySelector("button"); button.disabled = true;
  token = $("token").value; $("login-error").textContent = "";
  try {
    config = await api("/internal/ui/config"); session++;
    $("token").value = ""; $("login").hidden = true; $("dashboard").hidden = false; await initChatSessions();
    await refresh();
  } catch (error) { disconnect(error.message); }
  finally { button.disabled = false; }
}
$("logout").addEventListener("click", () => { if ((chatRun || pendingTurn || chatSaving) && !confirm("아직 저장되지 않은 대화가 있습니다. 연결을 해제할까요?")) return; disconnect(); });
$("refresh").addEventListener("click", () => refresh());
async function refresh() {
  if (!config || polling) return;
  const current = session; polling = true;
  try {
    const [workers, groups, models, cache, journal, files, bench, inventory, registry, security, shared] = await Promise.all([
      api("/internal/workers"), api("/internal/groups"),
      config.models ? api("/internal/models") : [],
      config.cache ? api("/internal/cache") : null, api("/internal/ui/events"), api("/internal/ui/files"), api("/internal/ui/benchmark"),
      api("/internal/nodes"),api("/internal/runtimes"),api("/internal/enrollment"), config.shared ? api("/internal/ui/shared") : null
    ]);
    if (current !== session) return;
    renderSecurity(security,list(inventory));renderRegistry(registry,list(inventory));renderInventory(list(inventory), list(workers));
    renderWorkers(list(workers), list(groups));
    renderTopology(list(workers), list(models), list(groups));
    renderLayers(list(workers),list(models),shared);
    renderController(list(models),journal);
    deploymentOptions(files,cache,list(workers),list(groups));
    renderModels(list(models), list(groups)); updateChatModel(shared ? renderShared(shared) : list(models));
    renderCache(cache);
    renderDisks([...list(workers),...list(inventory).filter(n=>n.disk).map(n=>({id:"node:"+n.host_id.toLowerCase(),instance:n.instance,host_id:n.host_id,disk:n.disk,shared:true}))]);
    renderBench(bench,list(models),list(workers));
    renderTraffic(bench.traffic||[],bench.hardware||{});
    renderScaleHistory(bench.scale_history);
    renderProfiles(bench.profiles);
    renderNetwork(list(workers),list(models));
    renderHome(list(workers),list(models),bench.traffic||[],journal,shared);
    $("connection").className = "badge good"; $("connection").textContent = "연결됨";
    $("updated").textContent = "마지막 갱신 " + new Date().toLocaleTimeString("ko-KR");
  } catch (error) {
    if (current !== session) return;
    if (error.status === 401) disconnect("관리 토큰을 다시 확인하세요.");
    else {
      $("connection").className = "badge bad"; $("connection").textContent = "연결 오류";
      $("updated").textContent = "갱신 실패 · " + error.message;
    }
  } finally { if (current === session) polling = false; }
}
async function controlWorker(host, worker, command) {
  try {
    await api("/internal/nodes/control","POST",{host_id:host,worker,action:command});
    notify((["update","rollback"].includes(command)?host:worker)+" · 변경 요청을 전달했습니다.");
    await refresh();
  } catch (e) {
    notify(e.status===409 ? "예약 중인 워커입니다. 모델 종료 또는 예약 해제 후 다시 시도하세요." : e.message,true);
  }
}
function editWorker(n,s){
  const modal=$("worker-settings");
  $("settings-title").textContent=s.id+" · 실행 설정";
  $("settings-limit").value=s.limit_mib||0;
  $("settings-thread-label").hidden=s.device!=="CPU";
  $("settings-threads").max=n.logical_cpus;
  $("settings-threads").value=s.threads||0;
  $("settings-cancel").onclick=()=>modal.close();
  $("worker-settings-form").onsubmit=async e=>{
    e.preventDefault();
    try{
      await api("/internal/nodes/control","POST",{host_id:n.host_id,worker:s.id,action:"configure",limit_mib:Number($("settings-limit").value),threads:Number($("settings-threads").value)});
      modal.close();notify(s.id+" · 실행 설정 저장 완료");await refresh();
    }catch(err){modal.close();notify(err.message,true)}
  };
  modal.showModal();
}
function renderRegistry(r,nodes){
  $("runtime-registry").hidden=!r.enabled;
  if(!r.enabled)return;
  const compatible=nodes.filter(n=>n.runtime?.compatible).length;
  const locked=r.busy||r.reserved>0;
  $("runtime-health").textContent="호환 "+compatible+" / "+nodes.length+" 노드";
  $("runtime-health").className="badge "+(compatible===nodes.length&&nodes.length?"good":"warn");
  $("runtime-summary").textContent="게이트웨이 · "+r.current+" · "+r.backend+"   /   이전 버전 · "+(r.previous||"없음");
  $("runtime-detail").textContent=r.reserved?"모델 종료 및 예약 해제 후 버전을 변경할 수 있습니다.":r.message||"버전을 변경하면 연결된 유휴 워커가 자동으로 재시작됩니다.";
  const change=async(action,version)=>{
    try{
      await api("/internal/runtimes","POST",{action,version,current:r.current});
      notify("중앙 런타임 변경 요청을 전달했습니다.");await refresh();
    }catch(e){notify(e.message,true)}
  };
  const buttons=r.versions.filter(v=>v!==r.current).flatMap(v=>[
    action(v+" 검사",()=>change("check",v),locked),
    action(v+" 적용",()=>change("activate",v),locked)
  ]);
  const labels={applied:"적용 완료",blocked:"차단",compatible:"호환 확인",auto_rollback:"자동 롤백",manual_rollback:"수동 롤백",rollback_incomplete:"복구 미완료"};
  if(r.message&&!r.busy&&!r.reserved){
    const [key,...detail]=r.message.split(" · ");
    if(labels[key])$("runtime-detail").textContent=[labels[key],...detail].join(" · ");
  }
  const history=$("runtime-history");
  history.replaceChildren();
  $("runtime-detail").append(node("small",r.canary?" · 전환 후 1토큰 시험 추론 사용":" · 전환 후 RPC 장치 확인"));
  for(const item of list(r.history)){
    const checks=node("div");
    for(const c of list(item.checks)){
      const line=node("div");
      line.append(badge(c.ok?"통과":"실패",c.ok?"good":"warn"),node("small"," "+c.client+" → "+c.server+" · "+c.detail));
      checks.append(line);
    }
    const ok=["applied","compatible","manual_rollback"].includes(item.outcome);
    row(history,[new Date(item.at).toLocaleString("ko-KR"),item.from+" → "+item.to,checks,badge(labels[item.outcome]||item.outcome,ok?"good":"warn"),item.reason]);
  }
  if(!history.childElementCount)empty(history,5,"아직 검사 이력이 없습니다.");
  buttons.push(action("이전 버전 롤백",()=>change("rollback",""),locked||!r.previous),
    action("동기화 재시도",()=>change("retry",""),locked||compatible===nodes.length));
  $("runtime-actions").replaceChildren(...buttons);
}
let secretTimer;
function clearJoin() {
  clearTimeout(secretTimer);
  $("join-secret").value = "";
  $("join-result").hidden = true;
}
$("join-clear").onclick = clearJoin;
$("join-copy").onclick = async () => {
  try { await navigator.clipboard.writeText($("join-secret").value); notify("가입 토큰을 복사했습니다."); }
  catch { $("join-secret").select(); notify("선택한 토큰을 직접 복사하세요."); }
};
$("join-form").onsubmit = async event => {
  event.preventDefault();
  const current = session, button = event.target.querySelector("button");clearJoin();
  button.disabled = true;
  try {
    const result = await api("/internal/enrollment","POST",{host:$("join-host").value,minutes:Number($("join-minutes").value)});
    if (session !== current) return;
    clearJoin();
    $("join-secret").value = result.token;
    $("join-result").hidden = false;
    secretTimer = setTimeout(clearJoin,60000);
    await refresh();
  } catch (e) { notify(e.message,true); }
  finally { button.disabled = false; }
};
function renderSecurity(data,nodes) {
  const body = $("security-rows");
  body.replaceChildren();
  const cert=data.certificate;
  $("security-transport").textContent = data.tls ? "HTTPS · TLS 1.3" : cert ? "로컬 데모 · RPC TLS 1.3" : "HTTP · 가입 불가";
  $("tls-details").hidden=!cert;
  if(cert){
    const date=value=>new Date(value).toLocaleString("ko-KR");
    const label={valid:"정상",expiring:"만료 임박",failed:"갱신 실패",expired:"만료",invalid:"유효 기간 확인"};
    $("tls-status").textContent=(cert.auto?"자동 발급 · ":"수동 설정 · ")+label[cert.state];
    $("tls-status").className="badge "+(cert.state==="valid"?"good":"warn");
    $("tls-expiry").textContent="만료 "+date(cert.expires);
    $("tls-renew").textContent=cert.auto?"갱신 예정 "+date(cert.renew):"관리자가 직접 교체";
    $("tls-issuer").textContent=cert.auto?cert.origin+" · 자체 CA 만료 "+date(cert.ca_expires):"외부 인증서";
    $("tls-fingerprint").textContent="SHA-256 "+cert.fingerprint+(cert.auto?" · CA SHA-256 "+cert.ca_fingerprint:"");
  }
  $("security-info").textContent = cert && !data.tls ? "게이트웨이와 워커 간 TLS 연결입니다. 노드 가입은 HTTPS 콘솔에서 관리하세요." : cert?.auto ? "토큰에 접속 주소와 신뢰할 CA가 포함됩니다. 안전한 경로로 전달하세요." : data.tls ? "일회용 토큰은 지정한 호스트에서만 사용할 수 있습니다. 가입 후 폐기하면 RPC 연결도 종료됩니다." : "보안 가입은 게이트웨이에 -tls-auto 옵션을 설정하세요.";
  $("join-form").hidden = !data.tls;
  const bound = new Set();
  for (const g of data.items.sort((a,b)=>b.Expires.localeCompare(a.Expires))) {
    const expired = !g.Joined && Date.parse(g.Expires)<=Date.now();
    const label = g.Revoked?"폐기됨":g.Joined?"가입 완료":expired?"만료":"가입 대기";
    if (g.Joined && !g.Revoked) bound.add(g.Host);
    const revoke = action("폐기",async()=>{
      if (!confirm(g.Host+" 자격 증명을 폐기할까요? 실행 중인 RPC 연결도 종료됩니다.")) return;
      try { await api("/internal/enrollment","DELETE",{id:g.ID});clearJoin();await refresh(); }
      catch(e){notify(e.message,true);}
    },g.Revoked||expired,true);
    row(body,[g.Host,label,g.Joined?"사용 완료":new Date(g.Expires).toLocaleString("ko-KR"),g.Ready?badge("TLS 1.3 · "+g.Ready+" 워커","good"):g.Joined&&!g.Revoked?"연결 대기":"—",g.Active,Date.parse(g.Last)>0?new Date(g.Last).toLocaleString("ko-KR"):"—",revoke]);
  }
  for(const n of nodes) if(!bound.has(n.host_id.toLowerCase()))
    row(body,[n.host_id,"기존 등록","—",badge("암호화 미확인","warn"),"—","—","—"]);
  if(!body.children.length) empty(body,7,"가입 요청이나 연결된 노드가 없습니다.");
}
function renderInventory(nodes, workers) {
  const hosts = $("prefetch-host"), previous = hosts.value;
  const ids = nodes.map(n => n.host_id);
  if (JSON.stringify(ids) !== hosts.dataset.ids) {
    hosts.dataset.ids = JSON.stringify(ids);
    hosts.replaceChildren(new Option("노드 선택", ""), ...ids.map(id => new Option(id, id)));
    if (ids.includes(previous)) hosts.value = previous;
  }
  $("prefetch-submit").disabled = !config.models || !ids.length || pending.has("prefetch");
  const body = $("node-rows");
  const managed = $("managed-rows");
  managed.replaceChildren();
  body.replaceChildren();
  $("node-count").textContent = nodes.length + "대 연결";
  if (!nodes.length) empty(body, 5, "등록된 노드가 없습니다. 기존 워커는 에이전트 없이도 동작합니다.");
  for (const n of nodes) {
    const identity = node("div", n.host_id);
    identity.append(node("small", " · " + n.os + " / " + n.arch));
    const cpu = node("div", n.cpu);
    cpu.append(node("small", " · 논리 CPU " + n.logical_cpus));
    const gpu = node("div");
    for (const d of list(n.gpus)) {
      gpu.append(node("div", d.name), meter(mib(d.free_mib) + " / " + mib(d.total_mib), d.free_mib, d.total_mib));
      const reading = gpuReading(d);
      if (reading) gpu.append(reading);
    }
    if (!gpu.childElementCount) gpu.append(badge(n.gpu_probe === "unavailable" ? "측정 불가" : "감지된 GPU 없음", "warn"));
    const ids = workers.filter(w => w.host_id?.toLowerCase() === n.host_id.toLowerCase()).map(w => w.id);
    const state = node("div", ids.join(", ") || "워커 없음");
    if(n.runtime){
      const rt=n.runtime,locked=rt.busy||list(n.managed).some(s=>s.running||s.reserved_mib||!(s.stopped||s.excluded||s.locked));
      identity.append(node("div","llama.cpp · "+rt.current),node("small",rt.message));
      if(rt.central){
        identity.append(badge(rt.compatible?"호환 확인":rt.busy?"동기화 중":"배치 보류",rt.compatible?"good":"warn"),node("small","목표 "+(rt.target||"미지정")+" · SHA-256 "+(rt.digest||"").slice(0,12)));
      }else{
      state.append(action("런타임 업데이트",()=>controlWorker(n.host_id,n.instance,"update"),locked),
        action("롤백"+(rt.previous?" · "+rt.previous:""),()=>controlWorker(n.host_id,n.instance,"rollback"),locked||!rt.previous));
      if(locked&&!rt.busy)state.append(node("small","런타임 변경 전 모든 워커를 중지하세요."));
      }
    }
    if(n.disk){
      identity.append(node("div","디스크 여유 "+bytes(n.disk.free)+" / "+bytes(n.disk.total)),node("small","공유 캐시 "+bytes(n.disk.used)+" · "+n.disk.count+"개"));
      state.append(action("캐시 관리",()=>{location.hash="#/cache"}),action("모델 배포",()=>{
        $("deploy-host").value=n.host_id;
        $("deploy-host").dispatchEvent(new Event("change"));
        $("deployment").open=true;location.hash="#/topology";
      },!ids.length));
    }
    cpu.append(node("div","RAM 예약 "+mib(n.ram_reserved_mib)+(n.ram_limit_mib?" · 한도 "+mib(n.ram_limit_mib):"")));
    gpu.append(node("div","VRAM 예약 "+mib(n.vram_reserved_mib)+(n.vram_limit_mib?" · 장치당 한도 "+mib(n.vram_limit_mib):"")));
    for (const s of list(n.managed)) {
      const blocked = s.locked || s.excluded;
      const online = ids.includes(s.id) && s.running;
      const status = blocked || s.stopped ? (s.running?"중지 중":blocked?"제외됨":"중지됨") : online?"온라인":"기동 대기";
      const buttons = node("div",null,"tools");
      const trigger = cmd => () => controlWorker(n.host_id,s.id,cmd);
      const settings=action("설정",()=>editWorker(n,s),!s.stopped||s.running||s.locked);
      settings.title="워커를 중지한 뒤 실행 설정을 변경할 수 있습니다.";
      buttons.append(settings);
      buttons.append(action(s.stopped?"시작":"중지",trigger(s.stopped?"start":"stop"),blocked||s.reserved_mib>0));
      if (s.device!=="CPU") buttons.append(action(s.locked?"설정으로 제외":s.excluded?"GPU 허용":"GPU 제외",trigger(s.excluded?"allow":"exclude"),s.locked||s.reserved_mib>0));
      const name=node("div",s.id);
      name.append(node("small"," · "+(s.limit_mib?mib(s.limit_mib):"노드 한도")+(s.threads?" · "+s.threads+" 스레드":"")));
      row(managed,[name,s.device,badge(status,status==="온라인"?"good":"warn"),mib(s.reserved_mib),s.restarts,buttons]);
    }
    state.append(node("small", " · " + new Date(n.seen).toLocaleTimeString("ko-KR")));
    row(body, [identity, cpu, meter(mib(n.ram_available_mib) + " / " + mib(n.ram_total_mib), n.ram_available_mib, n.ram_total_mib), gpu, state]);
  }
  $("managed-table").hidden = !managed.childElementCount;
}
function gpuReading(device) {
  const v = device.vram;
  if (!v) return null;
  if (v.source === "unavailable") return node("small", "호스트 측정 실패 · 신규 예약 보류", "warn");
  if (v.source === "llama.cpp") return node("small", "llama.cpp 단독 측정");
  const detail = ["호스트 " + mib(v.host_mib)];
  if (v.backend_mib >= 0) detail.push("런타임 " + mib(v.backend_mib));
  return node("small", detail.join(" · "));
}
function renderWorkers(workers, groups) {
  const body = $("worker-rows"); body.replaceChildren();
  $("plots").replaceChildren();
  const live = new Set();
  for (const worker of workers) knownWorkers.set(worker.id, worker);
  const online = new Set(workers.map(w => w.id));
  let cpu = 0, gpu = 0;
  for (const worker of knownWorkers.values()) {
    const active = online.has(worker.id);
    for (const device of list(worker.devices)) {
      const isCPU = device.name.toUpperCase() === "CPU";
      if (active) isCPU ? cpu++ : gpu++;
      const allocation = groups.flatMap(g => list(g.allocations)).filter(a => a.worker_id === worker.id && a.instance === worker.instance && a.device === device.name);
      const reserved = allocation.reduce((sum, a) => sum + a.reserved_mib, 0);
      if (active && device.total_mib > 0) live.add(plotMemory(worker, device));
      const age = Date.now() - Date.parse(worker.measured);
      const identity = node("div", worker.id); identity.append(node("small", " · " + (worker.host_id || worker.rpc) + (worker.direct_only ? " · 전체 모델 전용" : "")));
      const description = node("div", isCPU ? "CPU" : "GPU · " + device.name); description.append(node("small", device.description ? " · " + device.description : ""));
      const reading = active && !isCPU && gpuReading(device);
      if (reading) description.append(node("br"), reading);
      row(body, [identity, description, active ? meter(mib(device.free_mib) + " / " + mib(device.total_mib), device.free_mib, device.total_mib) : "—",
        active ? mib(reserved) : "—", !active ? badge("연결 끊김", "bad") : age > 30000 ? badge("측정 지연", "warn") : badge("온라인", "good")]);
    }
  }
  for (const key of samples.keys()) if (!live.has(key)) samples.delete(key);
  if (!live.size) $("plots").textContent = "워커가 메모리 정보를 보내면 그래프가 표시됩니다.";
  if (!body.children.length) empty(body, 5, "연결된 워커가 없습니다.");
  $("gpu-count").textContent = gpu; $("cpu-count").textContent = cpu;
}
const states = {starting:"시작 중", ready:"실행 중", recovering:"복구 중", waiting:"자원 대기", active:"예약됨", reserved:"예약됨", lost:"장애"};
function stateBadge(state) { return badge(states[state] || state || "—", state === "ready" || state === "active" || state === "reserved" ? "good" : "warn"); }
function renderModels(models, groups) {
  const box = $("model-status"); box.replaceChildren();
  $("model-count").textContent = config.models ? models.length : "—";
  $("model-summary").textContent = models.length ? "준비 " + models.filter(m=>m.state==="ready").length + " · 대기/복구 " + models.filter(m=>m.state!=="ready").length + "개" : config.models ? "실행 대기" : "관리 기능 비활성";
  const groupLabels = new Map();
  for (const model of models) {
    const req = model.group.request, card = node("div", null, "model-card"), detail = node("div");
    detail.append(node("strong", req.model + " · " + req.id), node("p", "문맥 " + model.context + " · 복구 성공 " + model.recoveries + "회 · 복구 시도 " + model.recovery_attempts + "회"));
    if (model.group.coordinator_host) detail.append(node("p", "Coordinator · " + model.group.coordinator_host));
    if (model.state === "ready") for (const v of list(model.group.vram)) {
      detail.append(node("p", v.worker_id + " · 배치 시 VRAM 한도 " + mib(v.budget_mib) + " · 예약 " + mib(v.reserved_mib)));
    }
    if (model.restored) detail.append(node("p", "게이트웨이 재시작 자동 복원"));
    if (model.last_error) detail.append(node("p", model.last_error));
    card.append(detail, stateBadge(model.state), action("종료", () => {
      if (confirm("모델을 종료할까요?")) perform("model:" + req.id, () => api("/internal/models/" + encodeURIComponent(req.id), "DELETE"), "모델이 종료되었습니다.");
    }, pending.has("model:" + req.id), true), action("채팅", () => selectChatModel(req.id), !!chatRun || chatSaving || !!pendingTurn)); box.append(card);
    const replicas = list(model.replicas);
    const ready = replicas.filter(r => r.state === "ready").length;
    detail.append(node("p", "복제본 " + ready + " / " + replicas.length + " 준비 · 처리 시간 기반 분산", ready === replicas.length ? "good" : "warn"));
    const grid = node("div", null, "replica-grid");
    for (const r of replicas) {
      groupLabels.set(r.group_id, req.id + " #" + r.number);
      const tile = node("article", null, "replica");
      const heading = node("header");
      heading.append(node("strong", "복제본 " + r.number), r.busy ? badge("추론 중", "good") : stateBadge(r.state));
      tile.append(heading);
      for (const a of list(r.allocations)) tile.append(node("p", a.worker_id + " · " + a.device + " · " + mib(a.reserved_mib)));
      tile.append(node("small", "배정 " + r.requests + "건 · 복구 " + r.recoveries + "회 · 시도 " + r.attempts + "회"));
      if (r.last_error) tile.append(node("p", r.last_error, "warn"));
      grid.append(tile);
    }
    card.append(grid);
  }
  if (!models.length) box.append(node("p", config.models ? modelBusy ? "모델 요청 처리 중…" : "실행 중인 모델이 없습니다." : "게이트웨이의 -model-dir 옵션으로 활성화하세요.", "empty"));
  setForm("model-form", !config.models || modelBusy);
  const body = $("allocation-rows"); body.replaceChildren();
  for (const group of groups) for (const a of list(group.allocations)) row(body, [groupLabels.get(group.request.id) || group.request.id, a.worker_id + " / " + a.device, a.layers + (a.output ? " + 출력" : ""), mib(a.reserved_mib), stateBadge(group.state)]);
  if (!body.children.length) empty(body, 5, "예약된 레이어가 없습니다.");
}
function setForm(id, disabled) { for (const input of $(id).elements) input.disabled = disabled; }
function renderCache(cache) {
  const body = $("cache-rows"), partials = $("partial-rows"), choices = $("cached-files");
  body.replaceChildren(); partials.replaceChildren(); choices.replaceChildren();
  setForm("download-form", !cache || downloadBusy); setForm("prune-form", !cache || pending.has("prune"));
  if (!cache) {
    $("cache-count").textContent = "—"; $("cache-summary").textContent = "캐시 비활성";
    $("cache-detail").textContent = "-cache-dir 옵션으로 활성화하세요.";
    empty(body, 4, "캐시가 비활성화되어 있습니다."); empty(partials, 4, "캐시가 비활성화되어 있습니다."); return;
  }
  $("cache-count").textContent = bytes(cache.used_bytes); $("cache-summary").textContent = "한도 " + bytes(cache.limit_bytes);
  $("cache-detail").textContent = "사용 " + bytes(cache.used_bytes) + " · 다운로드 예약 " + bytes(cache.pending_bytes) + " · 한도 " + bytes(cache.limit_bytes);
  for (const entry of list(cache.entries)) {
    const path = "/internal/cache/" + encodeURIComponent(entry.file), controls = node("div", null, "actions");
    controls.append(action("검증", () => perform(entry.file, () => api(path + "/verify", "POST"), "SHA-256 검증 완료"), pending.has(entry.file)),
      action("삭제", () => remove(entry.file), entry.pinned || pending.has(entry.file), true));
    const name = node("div", entry.file); name.title = entry.sha256;
    if (entry.resumed_from_bytes) name.append(node("small", " · 재개 " + bytes(entry.resumed_from_bytes)));
    row(body, [name, bytes(entry.size_bytes), badge(entry.pinned ? "실행 보호" : "저장됨", "good"), controls]);
    const option = node("option"); option.value = entry.file; choices.append(option);
  }
  for (const entry of list(cache.partials)) {
    const controls = node("div", null, "actions");
    controls.append(action("재개 설정", () => {
      const form = $("download-form"); form.elements.file.value = entry.file; form.elements.sha256.value = entry.sha256;
      form.elements.size.value = entry.size_bytes; form.elements.url.value = ""; form.elements.url.focus();
    }, entry.active || downloadBusy), action("삭제", () => remove(entry.file), entry.active || pending.has(entry.file), true));
    row(partials, [entry.file, meter(bytes(entry.received_bytes) + " / " + bytes(entry.size_bytes), entry.received_bytes, entry.size_bytes),
      badge(entry.active ? "다운로드 중" : "재개 대기", "warn"), controls]);
  }
  if (!body.children.length) empty(body, 4, "저장된 모델이 없습니다.");
  if (!partials.children.length) empty(partials, 4, "진행 중이거나 중단된 다운로드가 없습니다.");
}
function remove(file) {
  if (confirm(file + " 파일을 캐시에서 삭제할까요?")) perform(file, () => api("/internal/cache/" + encodeURIComponent(file), "DELETE"), "캐시 파일을 삭제했습니다.");
}
async function perform(key, request, success) {
  if (!config || pending.has(key)) return;
  const current = session; pending.add(key);
  if (key === "model") { modelBusy = true; setForm("model-form", true); }
  if (key === "download") { downloadBusy = true; setForm("download-form", true); }
  if (key === "prune") setForm("prune-form", true);
  notify("요청 처리 중…");
  try { await request(); if (current === session) notify(success); }
  catch (error) { if (current === session) { if (error.status === 401) disconnect("관리 토큰을 다시 확인하세요."); else notify(error.message, true); } }
  finally {
    if (current === session) {
      pending.delete(key); if (key === "model") modelBusy = false; if (key === "download") downloadBusy = false;
      await refresh();
    }
  }
}
$("prefetch-form").addEventListener("submit", event => {
  event.preventDefault();
  const f = event.currentTarget.elements, current = session, result = $("prefetch-result");
  const data = {host:f.host.value, file:f.file.value};
  perform("prefetch", async () => {
    $("prefetch-submit").disabled = true;
    result.textContent = data.host + " · " + data.file + " 검증 및 복제 중…";
    try {
      const r = await api("/internal/models/prefetch", "POST", data);
      if (current === session) result.textContent = [r.host, r.file, bytes(r.size_bytes), r.cached ? "기존 파일 검증 완료" : "복제 및 검증 완료", (r.elapsed_ms / 1000).toFixed(2) + "초", "SHA-256 " + r.sha256.slice(0,12) + "…"].join(" · ");
    } catch (error) {
      if (current === session) result.textContent = "사전 복제 실패 · " + error.message;
      throw error;
    }
  }, "대기 노드의 모델 파일을 확인했습니다.");
});
$("model-form").addEventListener("submit", event => {
  event.preventDefault(); const f = event.currentTarget.elements;
  const data = {id:f.id.value, file:f.file.value, context:Number(f.context.value), overhead_mib:Number(f.overhead.value), allow_cpu:f.cpu.checked, gpu_layers:Number(f.gpuLayers.value), replicas:Number(f.replicas.value),max_replicas:Number(f.maxReplicas.value)};
  perform("model", () => api("/internal/models", "POST", data), "모델이 준비되었습니다.");
});
$("download-form").addEventListener("submit", event => {
  event.preventDefault(); const f = event.currentTarget.elements;
  const data = {file:f.file.value, url:f.url.value, sha256:f.sha256.value, size_bytes:Number(f.size.value), evict:f.evict.checked};
  perform("download", () => api("/internal/cache", "POST", data), "다운로드 및 해시 검증 완료.");
});
$("prune-form").addEventListener("submit", event => {
  event.preventDefault(); const target = Number(event.currentTarget.elements.target.value) * 1048576;
  if (confirm("미사용 캐시를 목표 용량까지 정리할까요?")) perform("prune", () => api("/internal/cache/prune", "POST", {target_bytes:target}), "캐시 정리 완료.");
});
setInterval(refresh, 2000);

// Chat uses the separate inference credential and the existing streaming endpoint.
let chatModel = "", chatFile = "", chatReady = false, chatRun = null, chatHistory = [], availableModels = [];
let currentChat = null, chatSaving = false, pendingTurn = null, chatSessions = [];
const chatToken = $("chat-token");
function chatControls() {
  const busy = !!chatRun || chatSaving || !!pendingTurn;
  const mismatch = currentChat && (currentChat.model !== chatModel || currentChat.file !== chatFile);
  $("chat-send").disabled = !chatReady || (!localUI && !chatToken.value.trim()) || busy || !!mismatch;
  $("chat-stop").disabled = !chatRun;
  $("chat-clear").disabled = busy;
  $("chat-session").disabled = busy; $("chat-model").disabled = busy;
  $("chat-title").disabled = busy;
  $("chat-rename").disabled = busy || !currentChat;
  $("chat-delete").disabled = busy || !currentChat;
  $("chat-reload").disabled = busy;
  $("chat-save").hidden = !pendingTurn;
  $("chat-save").disabled = chatSaving;
  $("chat-discard").hidden = !pendingTurn;
  $("chat-discard").disabled = chatSaving;
}
function updateChatModel(models) {
  availableModels = models;
  const previous = chatModel;
  const desired = currentChat?.model || chatModel;
  const model = models.find(m=>m.group.request.id===desired) || (!currentChat && !chatRun ? models.find(m=>m.state==="ready") || models[0] : null);
  chatModel = model?.group.request.id || (currentChat || chatRun ? desired : "") || "";
  chatFile = model?.group.request.model || "";
  chatReady = model?.state === "ready";
  if (chatRun && chatModel !== chatRun.model) {
    chatRun.reason = "모델 변경"; chatRun.controller.abort();
  }
  if (!currentChat && previous && previous !== chatModel) chatHistory = [];
  const select=$("chat-model");
  select.replaceChildren();
  const empty = node("option","모델 선택"); empty.value=""; select.append(empty);
  for (const entry of models) {
    const req=entry.group.request;
    const option=node("option",req.id + " · " + (states[entry.state] || entry.state));
    option.value=req.id;select.append(option);
  }
  if (chatModel && !models.some(m=>m.group.request.id===chatModel)) {
    const option=node("option",chatModel + " · 오프라인");option.value=chatModel;select.append(option);
  }
  select.value=chatModel;
  const mismatch = currentChat && (currentChat.model !== chatModel || currentChat.file !== chatFile);
  $("chat-availability").textContent = mismatch ? "이 대화의 모델을 다시 실행하세요 · " + currentChat.model + " / " + currentChat.file : chatReady ? "채팅 가능" : model ? "모델 복구 대기 · " + (states[model.state] || model.state) : "관리 모델을 실행한 후 채팅할 수 있습니다.";
  chatControls();
}
function selectChatModel(id) {
  if (chatRun || chatSaving || pendingTurn) return;
  if (currentChat && currentChat.model !== id) displaySession(null);
  if (chatModel !== id) {chatHistory=[];$("chat-log").replaceChildren();setChatStatus("");}
  chatModel=id;
  updateChatModel(availableModels);
  location.hash = "/chat";
}
$("chat-model").addEventListener("change",()=>selectChatModel($("chat-model").value));
function resetChat() {
  if (chatRun) { chatRun.controller.abort(); chatRun = null; }
  chatHistory = []; chatReady = false; chatModel = ""; chatFile = ""; availableModels=[];
  currentChat = null; pendingTurn = null; chatSaving = false; chatSessions = [];
  $("chat-session").replaceChildren(); $("chat-title").value = ""; $("chat-storage").textContent = "";
  chatToken.value = ""; $("chat-model").value = ""; $("chat-input").value = "";
  $("chat-log").replaceChildren(); $("chat-status").textContent = "";
  chatControls();
}
function sessionPath(id) { return "/internal/chat/sessions/" + encodeURIComponent(id); }
function sessionOptions() {
  const select = $("chat-session");
  select.replaceChildren();
  const empty = node("option", "새 대화"); empty.value = ""; select.append(empty);
  for (const item of chatSessions) {
    const option = node("option", item.title + " · " + item.model); option.value = item.id; select.append(option);
  }
  select.value = currentChat?.id || "";
}
function displaySession(value) {
  currentChat = value; chatHistory = []; if(value)chatModel=value.model;
  $("chat-log").replaceChildren();
  $("chat-title").value = value?.title || "";
  for (const turn of list(value?.turns)) {
    chatBubble("user", turn.prompt);
    const reply = chatBubble("assistant", turn.answer);
    if (turn.state === "complete") chatHistory.push({role:"user",content:turn.prompt},{role:"assistant",content:turn.answer});
    else { reply.box.classList.add("interrupted"); reply.box.append(node("small","응답 중단")); }
  }
  sessionOptions();
  setChatStatus("");
  $("chat-storage").textContent = value ? "저장된 대화 · " + value.turns.length + "개 차례" : config?.chats ? "첫 메시지를 보내면 자동으로 저장됩니다." : "세션 저장 기능 비활성";
  updateChatModel(availableModels);
}
async function listSessions() {
  const activeSession = session;
  const result = await api("/internal/chat/sessions");
  if (session !== activeSession) return;
  chatSessions = list(result); sessionOptions();
}
async function initChatSessions() {
  $("chat-sessions").hidden = !config?.chats;
  if (!config?.chats) { $("chat-storage").textContent = "세션 저장 기능 비활성"; return; }
  await sessionOperation(async () => {
    await listSessions();
    if (chatSessions.length) await loadSession(chatSessions[0].id);
    else displaySession(null);
  });
}
async function loadSession(id) {
  const active = session;
  const value = id ? await api(sessionPath(id)) : null;
  if (session === active) displaySession(value);
}
async function sessionOperation(operation) {
  if (chatSaving || chatRun || pendingTurn) return;
  const active = session;
  chatSaving = true; chatControls();
  try { await operation(); }
  catch (error) {
    if (session === active) {
      $("chat-storage").textContent = "세션 처리 실패 · " + error.message;
      sessionOptions();
    }
  }
  finally { if (session === active) { chatSaving = false; chatControls(); } }
}
$("chat-session").addEventListener("change", () => sessionOperation(() => loadSession($("chat-session").value)));
$("chat-reload").addEventListener("click", () => sessionOperation(async () => {
  await listSessions();
  await loadSession(currentChat && chatSessions.some(item => item.id === currentChat.id) ? currentChat.id : "");
}));
$("chat-rename").addEventListener("click", () => sessionOperation(async () => {
  const title = $("chat-title").value.trim();
  if (!title || !currentChat) return;
  const active = session;
  const value = await api(sessionPath(currentChat.id), "PATCH", {revision:currentChat.revision,title});
  if (session !== active) return;
  currentChat = value;
  await listSessions(); $("chat-storage").textContent = "세션 이름 저장 완료";
}));
$("chat-delete").addEventListener("click", () => {
  if (!currentChat || !confirm("선택한 대화를 삭제할까요?")) return;
  sessionOperation(async () => {
    const active = session;
    await api(sessionPath(currentChat.id) + "?revision=" + currentChat.revision, "DELETE");
    if (session !== active) return;
    displaySession(null); await listSessions();
  });
});
function newTurnId() {
  return Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2,"0")).join("");
}
async function saveTurn() {
  if (!pendingTurn || chatSaving) return;
  const active = session, pending = pendingTurn;
  chatSaving = true; chatControls();
  try {
    const saved = await api(sessionPath(pending.id) + "/turns", "POST", {revision:pending.revision,turn:pending.turn});
    if (session !== active) return;
    currentChat = saved; pendingTurn = null;
    $("chat-storage").textContent = "대화 저장 완료";
    try { await listSessions(); } catch {}
  } catch (error) {
    if (session === active) $("chat-storage").textContent = "미저장 대화 · " + error.message + " · 저장을 재시도하거나 미저장 대화를 버리세요.";
  } finally { if (session === active) { chatSaving = false; chatControls(); } }
}
$("chat-save").addEventListener("click", saveTurn);
$("chat-discard").addEventListener("click", () => {
  if (!pendingTurn || !confirm("아직 저장되지 않은 대화 차례를 버릴까요?")) return;
  pendingTurn = null;
  sessionOperation(() => loadSession(currentChat.id));
});
function chatBubble(role, content) {
  const box = node("article", null, "chat-message " + role);
  const text = node("div", content, "chat-text");
  box.append(node("strong", role === "user" ? "나" : "모델"), text);
  $("chat-log").append(box);
  $("chat-log").scrollTop = $("chat-log").scrollHeight;
  return {box, text};
}
function setChatStatus(text) { $("chat-status").textContent = text; }
function decodeEvent(event) {
  return event.split(/\r?\n/).filter(line => line.startsWith("data:"))
    .map(line => line.slice(5).replace(/^ /, "")).join("\n");
}
async function streamChat(response, onText, onRoute) {
  if (!response.ok) {
    const raw = await response.text();
    let detail = raw.trim();
    try {const parsed = JSON.parse(raw); detail = parsed.error?.message || parsed.error || detail;} catch {}
    throw new Error(response.status + " · " + detail);
  }
  if (!response.body || !response.headers.get("content-type")?.includes("text/event-stream")) throw new Error("스트리밍 응답을 받지 못했습니다.");
  const reader = response.body.getReader(), decoder = new TextDecoder();
  let buffer = "", done = false;
  try {
    while (!done) {
      const chunk = await reader.read();
      buffer += decoder.decode(chunk.value, {stream: !chunk.done});
      let match;
      while ((match = /\r?\n\r?\n/.exec(buffer))) {
        const frame = buffer.slice(0, match.index);
        if (frame.startsWith(": kiki ")) onRoute(JSON.parse(frame.slice(7)));
        const data = decodeEvent(frame);
        buffer = buffer.slice(match.index + match[0].length);
        if (!data) continue;
        if (data === "[DONE]") { done = true; break; }
        const event = JSON.parse(data);
        if (event.error) throw new Error(event.error.message || String(event.error));
        const delta = event.choices?.[0]?.delta?.content;
        if (typeof delta === "string") onText(delta);
      }
      if (chunk.done) break;
    }
    if (!done) throw new Error("스트림이 완료되기 전에 연결이 끊겼습니다.");
  } finally { await reader.cancel().catch(() => {}); reader.releaseLock(); }
}
chatToken.addEventListener("input", chatControls);
$("chat-clear").addEventListener("click", () => {
  displaySession(null);
});
$("chat-stop").addEventListener("click", () => {
  if (chatRun) { chatRun.reason = "사용자 중지"; chatRun.controller.abort(); }
});
$("chat-form").addEventListener("submit", async event => {
  event.preventDefault();
  const prompt = $("chat-input").value.trim();
  if (!prompt || $("chat-send").disabled) return;
  const run = {controller: new AbortController(), reason: "", model: chatModel, file:chatFile};
  chatRun = run; chatControls();
  if (config?.chats && !currentChat) {
    try {
      const title = Array.from($("chat-title").value.trim() || prompt).slice(0,60).join("");
      const created = await api("/internal/chat/sessions","POST",{title,model:run.model,file:run.file});
      if (chatRun !== run) return;
      currentChat = created; $("chat-title").value = created.title;
      chatSessions.unshift(created); sessionOptions();
    } catch (error) {
      if (chatRun === run) { chatRun = null; chatControls(); setChatStatus("세션 생성 실패 · " + error.message); }
      return;
    }
  }
  $("chat-input").value = "";
  chatBubble("user", prompt);
  const reply = chatBubble("assistant", "");
  let answer = "", turnState = "interrupted";
  setChatStatus("응답 생성 중…");
  const user = {role:"user", content:prompt};
  const route = node("small", "", "chat-route");
  reply.box.append(route);
  route.hidden = true;
  try {
    const response = await fetch("/v1/chat/completions", {
      method:"POST", cache:"no-store", signal:run.controller.signal,
      headers:requestHeaders(chatToken.value.trim()),
      body:JSON.stringify({model:run.model, messages:[...chatHistory, user], max_tokens:Number($("chat-max").value), stream:true})
    });
    await streamChat(response, text => {
      if (chatRun !== run) return;
      answer += text; reply.text.textContent = answer;
      $("chat-log").scrollTop = $("chat-log").scrollHeight;
    }, event => {
      if (chatRun !== run) return;
      route.hidden = false;
      route.classList.toggle("warn", event.phase === "switch");
      const path = event.from ? "복제본 " + event.from + " → " + event.to : "복제본 " + event.to;
      route.textContent = path + " · " + ({start:"생성 중",switch:"전환 중 · 기존 답변 확인",resume:"이어쓰기 중"})[event.phase];
      setChatStatus(route.textContent);
    });
    if (chatRun !== run) return;
    route.textContent = route.textContent.split(" · ")[0] + " · 완료";
    chatHistory.push(user, {role:"assistant", content:answer}); turnState = "complete";
    setChatStatus("응답 완료");
  } catch (error) {
    if (chatRun !== run) return;
    reply.box.classList.add("interrupted");
    reply.box.append(node("small", run.reason || "응답 중단"));
    setChatStatus(run.reason ? run.reason + " · 다시 입력하여 전송할 수 있습니다." : "응답 중단 · " + error.message + " · 모델 상태를 확인한 후 다시 전송하세요.");
    await refresh();
  } finally {
    if (chatRun === run) {
      if (config?.chats && currentChat) {
        pendingTurn = {id:currentChat.id, revision:currentChat.revision, turn:{id:newTurnId(),prompt,answer,state:turnState}};
        $("chat-storage").textContent = "대화 저장 중…";
      }
      chatRun = null; chatControls();
      if (pendingTurn) await saveTurn();
    }
  }
});


const samples = new Map();
function plotMemory(worker, device) {
  const key = JSON.stringify([worker.id, worker.instance, device.name]);
  const points = samples.get(key) || [];
  if (points.at(-1)?.time !== worker.measured) {
    points.push({time: worker.measured, value: device.free_mib / device.total_mib});
    if (points.length > 60) points.shift();
  }
  samples.set(key, points);
  const tile = node("article");
  tile.append(node("strong", worker.id + " · " + device.name),
    node("span", (device.free_mib * 100 / device.total_mib).toFixed(1) + "% 가용"));
  const canvas = node("canvas");
  canvas.width = 800; canvas.height = 144;
  canvas.setAttribute("aria-hidden", "true");
  const ctx = canvas.getContext("2d");
  ctx.strokeStyle = "#deded6";
  for (const y of [6,72,138]) ctx.strokeRect(0,y,800,1);
  const width = 790 / points.length;
  ctx.fillStyle = "#007d61";
  points.forEach(({value}, i) => {
    const h = Math.round(132 * Math.min(1,Math.max(0,value)));
    ctx.fillRect(795 - (points.length-i)*width,138-h,Math.min(24,width-4),h);
  });
  tile.append(canvas, node("small", points.length + "회 측정 · 최신값 오른쪽"));
  $("plots").append(tile);
  return key;
}

const phases={hashing:"원본 해시 계산",queued:"전송 대기",copying:"복사 및 검증 중",loading:"모델 적재 중"};
let optionsKey="";
function selectedWorkers(){
  return [...$("targets").querySelectorAll("input:checked")].map(el=>el.value);
}
function updateDeploy(){
  const n=selectedWorkers().length;
  $("deploy-summary").textContent=n+"개 워커 선택 · 복제본 "+n+"개";
  $("deploy-submit").disabled=!config?.models||!n||n>100||modelBusy||!$("deploy-file").value;
}
function deploymentOptions(files,cache,workers,groups){
  const filter=$("deploy-host");
  const hosts=[...new Set(workers.filter(w=>w.serve&&w.host_id).map(w=>w.host_id))].sort();
  if(filter.dataset.hosts!==JSON.stringify(hosts)){
    const current=filter.value;
    filter.replaceChildren(new Option("전체 노드",""),...hosts.map(h=>new Option(h,h)));
    if(hosts.includes(current))filter.value=current;
    filter.dataset.hosts=JSON.stringify(hosts);
  }
  filter.onchange=()=>{optionsKey="";deploymentOptions(files,cache,workers,groups)};
  if(filter.value)workers=workers.filter(w=>w.host_id===filter.value);
  const busy=new Set(groups.flatMap(g=>list(g.allocations).map(a=>a.worker_id)));
  const names=[...new Set([...list(files),...list(cache?.entries).map(e=>e.file)])].sort();
  const targets=workers.filter(w=>w.serve).map(w=>[w.id,w.devices[0].name,busy.has(w.id),w.host_id]).sort((a,b)=>a[0].localeCompare(b[0]));
  const key=JSON.stringify([names,targets]);
  if (key!==optionsKey) {
    optionsKey=key;
    const file=$("deploy-file").value, selected=new Set(selectedWorkers());
    $("deploy-file").replaceChildren(...names.map(name=>new Option(name,name)));
    if(names.includes(file)) $("deploy-file").value=file;
    $("targets").replaceChildren();
    for(const [id,device,used,host] of targets){
      const label=node("label",null,"check"), input=node("input");
      input.type="checkbox";input.value=id;input.checked=!used&&selected.has(id);input.disabled=used;
      label.append(input,node("span",id+" · "+device+(host?" · "+host:"")+(used?" · 사용 중":"")));
      $("targets").append(label);
    }
    if(!targets.length) $("targets").textContent="배포 가능한 워커가 없습니다. 워커에 -serve 및 -deploy-dir 설정이 필요합니다.";
    if(!$("services").childElementCount && !modelBusy) $("deployment").open=true;
  }
  updateDeploy();
}
$("deploy-form").addEventListener("change",updateDeploy);
$("deploy-form").addEventListener("submit",async event=>{
  event.preventDefault();
  const workers=selectedWorkers();
  if(!workers.length||modelBusy)return;
  const data={id:$("deploy-id").value.trim(),file:$("deploy-file").value,context:Number($("deploy-context").value),workers,replicas:workers.length,allow_cpu:true,overhead_mib:512};
  $("deploy-submit").disabled=true;
  await perform("model",()=>api("/internal/models","POST",data),"첫 복제본 준비 완료. 나머지 배포 상태는 토폴로지에서 확인하세요.");
  updateDeploy();
});
let lastEvents = "";
function resetTopology() {
  lastEvents = "";
  $("deploy-form").reset();
  $("targets").replaceChildren();
  $("deploy-file").replaceChildren();
  optionsKey = "";
  for (const id of ["hosts","events","routes","services"]) $(id).replaceChildren();
}
$("endpoint").textContent = location.origin + "/v1/chat/completions";
$("scope").textContent = localUI ? "로컬 전용 · API 토큰 필요" : "API 토큰 필요";
$("copy-endpoint").addEventListener("click",async ()=>{
  try {
    await navigator.clipboard.writeText($("endpoint").textContent);
    $("copy-endpoint").textContent="복사 완료";
    setTimeout(()=>$("copy-endpoint").textContent="주소 복사",1600);
  } catch {
    window.getSelection().selectAllChildren($("endpoint"));
    notify("선택된 주소를 복사하세요.");
  }
});
function renderController(models,journal) {
  $("services").replaceChildren();
  for (const m of models) {
    const replicas=list(m.replicas), ready=replicas.filter(r=>r.state==="ready");
    const workers=new Set(ready.flatMap(r=>list(r.allocations).map(a=>a.worker_id)));
    const row=node("div",null,"service");
    row.append(node("code","model · "+m.group.request.id),
      badge("복제본 준비 "+ready.length+" / "+replicas.length,ready.length===replicas.length&&ready.length?"good":"warn"),
      node("span","배치 워커 "+workers.size+"대"),
      node("span","처리 중 "+replicas.filter(r=>r.busy).length+"건"),
      node("span","누적 배정 "+replicas.reduce((n,r)=>n+r.requests,0)+"건"));
    $("services").append(row);
  }
  if (!models.length) $("services").textContent="배포된 관리 모델이 없습니다.";
  $("event-source").textContent=journal.stored?"게이트웨이 저장 · 최근 500건":"메모리 기록 · 디스크 미저장";
  const events=list(journal.events);
  const key=JSON.stringify(events.at(-1))+"-"+events.length;
  if (key===lastEvents) return;
  lastEvents=key;
  $("events").replaceChildren();
  for(const event of events.slice().reverse()){
    const item=node("li");
    const at=new Date(event.at);
    const time=node("time",at.toTimeString().slice(0,8));
    time.title=at.toLocaleString("ko-KR");
    time.prepend(node("small",(at.getMonth()+1)+"/"+at.getDate()));
    item.append(time,node("span",event.node),node("strong",event.state,event.tone));
    $("events").append(item);
  }
}
function renderTopology(workers, models, groups) {
  const online = new Map(workers.map(w=>[w.id,w.instance]));
  const hosts = new Map();
  for (const w of knownWorkers.values()) {
    const host = w.host_id || w.rpc;
    if (!hosts.has(host)) hosts.set(host, []);
    hosts.get(host).push(w);
  }
  $("topo-count").textContent = "호스트 " + hosts.size + " · 온라인 워커 " + workers.length;
  const expanded = new Set([...$("hosts").querySelectorAll("details[open]")].map(d=>d.dataset.id));
  const focused = document.activeElement.closest("#hosts details")?.dataset.id;
  $("hosts").replaceChildren();
  for (const [host, members] of hosts) {
    $("hosts").append(node("h3",host));
    for (const w of members) {
      const active = online.has(w.id);
      const status = active ? "온라인" : "연결 끊김";
      const box = node("details"), summary = node("summary");
      box.dataset.id = w.id;
      box.open = expanded.has(w.id);
      summary.append(node("strong",w.id),node("small",list(w.devices).map(d=>d.name).join(", ")),badge(status,active?"good":"bad"));
      box.append(summary,node("p",w.rpc));
      if (w.disk) box.append(node("p","디스크 여유 "+bytes(w.disk.free)+" · 캐시 "+bytes(w.disk.used)+" / "+bytes(w.disk.limit)));
      for (const d of list(w.devices)) box.append(node("p",(active?"가용 ":"마지막 가용 ")+mib(d.free_mib)+" / "+mib(d.total_mib)));
      if (w.cpu_quota_mib) box.append(node("p","예약 한도 "+mib(w.cpu_quota_mib)));
      for (const g of groups) for (const a of list(g.allocations))
        if (a.worker_id===w.id && a.instance===w.instance) box.append(node("p",g.request.id+" · "+mib(a.reserved_mib)+" · "+(states[g.state]||g.state)));
      $("hosts").append(box);
      if (focused === w.id) summary.focus({preventScroll:true});
    }
  }
  if (!hosts.size) $("hosts").textContent="워커 연결 대기 중";
  $("routes").replaceChildren();

  for (const model of models) {
    const id = model.group.request.id, replicas = list(model.replicas);
    const tree=node("article",null,"tree"), root=node("div",null,"root-model");
    root.append(node("small",replicas[0]?.worker?"워커 직접 실행":"RPC 분할 실행"),node("strong",id),node("p","준비 "+replicas.filter(r=>r.state==="ready").length+" / "+replicas.length));
    const branches=node("div",null,"branches");
    for (const r of replicas) {
      const row=node("div",null,"branch");
      const allocations=list(r.allocations);

      const lost=allocations.some(a=>!online.has(a.worker_id)||online.get(a.worker_id)!==a.instance);
      const state=lost && r.state==="ready"?"연결 확인 중":(r.state==="starting" && phases[r.phase])||states[r.state]||r.state;
      const tone=r.state==="ready"&&!lost?"good":"warn";
      const copy=node("div",null,"copy");
      copy.append(node("strong","복제본 "+r.number), badge(r.busy?"추론 중":state,tone),
        node("small","요청 "+r.requests+" · 복구 "+r.recoveries+" · 시도 "+r.attempts));
      const chain=node("div",null,"chain");
      let start=0;
      for (const a of allocations) {
        const ok=online.has(a.worker_id)&&online.get(a.worker_id)===a.instance;
        const block=node("div",null,"slice"+(ok?"":" offline"));
        const layers=a.layers?"L"+start+"–"+(start+a.layers-1):"";
        block.append(node("strong",a.worker_id+" · "+a.device),
          node("span",layers+(a.output?(layers?" + ":"")+"출력":"")),node("small",mib(a.reserved_mib)+(ok?"":" · 연결 끊김")));
        start+=a.layers;
        chain.append(block);
      }
      if (!allocations.length) chain.append(node("p",(r.worker||"워커")+" 배치 대기"));
      row.append(copy,chain);
      if (r.last_error) row.append(node("small",r.last_error,"warn"));
      branches.append(row);
    }
    tree.append(root,branches);
    $("routes").append(tree);
  }
  if (!models.length) $("routes").append(node("p","모델 관리에서 모델을 실행하면 복제본별 배치가 표시됩니다."));
}

const links = [...document.querySelectorAll("nav a")];
const series=[];
$("gateway-host").textContent=location.host;
function menuOpen(open){
  document.querySelector("nav").classList.toggle("open",open);
  $("menu-toggle").setAttribute("aria-expanded",String(open));
}
$("menu-toggle").onclick=()=>menuOpen(!document.querySelector("nav").classList.contains("open"));
const finder=$("search-pages"),query=$("page-query");
query.oninput=()=>{
  const matches=links.filter(a=>a.textContent.includes(query.value.trim())||a.hash.includes(query.value.trim().toLowerCase()));
  $("matches").replaceChildren(...matches.map(a=>{const result=node("a",a.textContent);result.href=a.hash;result.onclick=()=>finder.close();return result}));
  if(!matches.length)$("matches").textContent="검색 결과 없음";
};
$("find-page").onclick=()=>{menuOpen(false);query.value="";query.oninput();finder.showModal();query.focus()};
document.addEventListener("keydown",e=>{
  if(e.key==="Escape")menuOpen(false);
  if((e.ctrlKey||e.metaKey)&&e.key.toLowerCase()==="k"&&!$("dashboard").hidden){e.preventDefault();$("find-page").click()}
});
document.addEventListener("click",e=>{if(!e.target.closest("#menu-toggle")&&!e.target.closest("nav button"))menuOpen(false)});
function showPage() {
  if (!$("notice").classList.contains("error")) $("notice").hidden = true;
  const current = links.find(link => link.hash === location.hash.replace(/^#(?!\/)/, "#/")) || links[0];
  for (const link of links) {
    if (link === current) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
    $(link.hash.slice(2)).hidden = link !== current;
  }
  const home=current.hash==="#/home";
  $("history").hidden = $("device-summary").hidden = current.hash!=="#/workers";
  $("node-panel").hidden = current.hash!=="#/workers";
  if(home) $("workers").hidden=$("journal").hidden=false;
  $("journal-more").hidden=!home;
  $("journal-title").textContent=home?"최근 이벤트":"연결 및 복구 기록";
  $("crumb").textContent=" / "+current.textContent;
  menuOpen(false);
  $("page-title").textContent = current.textContent;
  document.title = current.textContent + " · KIKI LLM Gateway";
  window.scrollTo(0, 0);
  if (current.hash === "#/chat") $("chat-log").scrollTop = $("chat-log").scrollHeight;
}
window.addEventListener("hashchange", showPage);
showPage();


if (localUI) {
  $("login").hidden = true;
  $("logout").hidden = true;
  chatToken.closest("label").hidden = true;
  if (!location.hash) history.replaceState(null, "", "#/home");
  showPage();
  connect();
}





const diskTasks = new Map();
async function diskCommand(worker,action,extra={}) {
  const current=session;
  if(diskTasks.has(worker.id))return;
  const prompt=action==="limit"?"한도를 변경할까요? 초과 용량만큼 미사용 파일이 삭제됩니다.":action==="prune"?"미사용 모델을 모두 삭제할까요?":"이 파일을 삭제할까요?";
  if(!confirm(worker.id+" · "+prompt))return;
  const task={instance:worker.instance,start:Date.now()};
  diskTasks.set(worker.id,task);
  try{
    const result=await api("/internal/ui/worker-cache","POST",{worker:worker.id,instance:worker.instance,action,...extra});
    if(current!==session)return;
    task.id=result.id;
    notify(worker.id+" · 워커 응답 대기 중");
    await refresh();
  }catch(e){
    if(current===session){diskTasks.delete(worker.id);notify(e.message,true);}
  }
}
function renderDisks(workers){
  const root=$("worker-disks");
  const active=workers.filter(w=>w.disk).sort((a,b)=>a.id.localeCompare(b.id));
  for(const [id,t] of diskTasks){
    const w=active.find(w=>w.id===id&&w.instance===t.instance);
    const done=t.id&&w?.disk.ack===t.id;
    if(done||!w||Date.now()-t.start>35000){
      diskTasks.delete(id);
      const message=done?w.disk.result:"작업 결과를 확인하지 못했습니다.";
      notify(id+" · "+message,!message.startsWith("완료"));
    }
  }
  if(!active.length){root.replaceChildren(node("p","캐시 정보를 보고하는 배포 워커가 없습니다."));return;}
  for(const el of [...root.children])if(!active.some(w=>w.id===el.dataset.worker))el.remove();
  for(const w of active){
    const d=w.disk;
    let card=[...root.children].find(el=>el.dataset.worker===w.id);
    if(!card||card.dataset.instance!==w.instance){
      card?.remove();
      card=node("article",null,"disk-card");
      card.dataset.worker=w.id;card.dataset.instance=w.instance;
      const title=node("header"),metrics=node("div",null,"disk-metrics");
      title.append(node("strong",w.shared?w.host_id+" · 공유 캐시":w.id),node("small",w.shared?"노드":w.host_id||w.rpc));
      const controls=node("form",null,"disk-controls"),label=node("label","한도 (MiB)"),input=node("input");
      input.type="number";input.min=1;input.max=1073741824;input.required=true;
      label.append(input);
      const save=node("button","한도 적용","secondary");
      controls.onsubmit=e=>{e.preventDefault();diskCommand(w,"limit",{limit_mib:Number(input.value)});};
      controls.append(label,save,action("미사용 정리",()=>diskCommand(w,"prune"),false,true));
      const details=node("details");
      details.append(node("summary"),node("div"));
      card.append(title,metrics,controls,details,node("p",null,"disk-result"));
      root.append(card);
    }
    const input=card.querySelector("input");
    if(input.dataset.limit!==String(d.limit)){
      input.value=d.limit/1048576;input.dataset.limit=d.limit;
    }
    const busy=!!d.pending||diskTasks.has(w.id);
    const metrics=card.querySelector(".disk-metrics");
    metrics.replaceChildren(meter("디스크 여유 "+bytes(d.free)+" / "+bytes(d.total),d.free,d.total),
      meter("캐시 "+bytes(d.used)+" / "+bytes(d.limit),d.used,d.limit),
      node("small","유지 여유 "+bytes(d.reserve)+" · 자동 정리 "+d.evicted+"개"+(d.pending?" · 전송 예약 "+bytes(d.pending):"")));
    const buttons=card.querySelectorAll("form button");
    buttons[0].disabled=busy;
    buttons[1].disabled=busy||d.count<=list(d.entries).filter(e=>e.pinned).length;
    const details=card.querySelector("details");
    details.querySelector("summary").textContent="모델 파일 "+d.count+"개"+(d.count>100?" · 오래된 100개 표시":"");
    const entries=details.querySelector("div");
    const key=JSON.stringify(d.entries)+busy;
    if(entries.dataset.key!==key){
      entries.dataset.key=key;
      entries.replaceChildren();
      for(const e of list(d.entries)){
        const row=node("div",null,"disk-entry"),code=node("code",e.hash.slice(0,12)+"…");
        code.title=e.hash;
        row.append(code,node("small",bytes(e.size)+" · "+new Date(e.last).toLocaleString("ko-KR")),
          e.pinned?badge("사용 중","good"):action("삭제",()=>diskCommand(w,"delete",{hash:e.hash}),busy,true));
        entries.append(row);
      }
    }
    const result=card.querySelector(".disk-result");
    result.textContent=d.error||(diskTasks.has(w.id)?"워커 응답 대기 중":d.result||"");
    result.classList.toggle("warn",!!d.error||d.free<d.reserve);
  }
}


let layerKey = null;
function renderLayers(workers, models, shared) {
  const native=$("native-layers");
  native.hidden=!shared;
  for (const panel of document.querySelectorAll("#layers > .panel")) panel.hidden=!!shared;
  if (shared) {renderNativePlacement(native,shared);return;}
  const memory = $("gpu-memory");
  memory.replaceChildren();
  const online = new Map(workers.map(w=>[w.id,w.instance]));
  for (const worker of workers) for (const d of list(worker.devices)) {
    if (d.name.toUpperCase()==="CPU") continue;
    const device = node("article");
    device.append(node("strong",d.description||d.name),node("small",worker.id+" · "+d.name));
    if (d.total_mib>0) {
      const used=Math.max(0,d.total_mib-d.free_mib);
      device.append(meter("사용 "+mib(used)+" / "+mib(d.total_mib),used,d.total_mib),node("small","가용 "+mib(d.free_mib)));
    } else device.append(node("small","메모리 측정 대기"));
    memory.append(device);
  }
  if (!memory.children.length) memory.append(node("p","연결된 GPU 워커가 없습니다. CPU 배치는 아래에서 확인하세요."));
  const rows=models.flatMap(m=>list(m.replicas).map(r=>({
    id:m.group.request.id, number:r.number, state:r.state, allocations:list(r.allocations),
    connected:list(r.allocations).map(a=>online.has(a.worker_id)&&online.get(a.worker_id)===a.instance)
  })));
  const key=JSON.stringify(rows);
  if (key===layerKey) return;
  layerKey=key;
  const map=$("layer-map");
  map.replaceChildren();
  if (!rows.length) map.append(node("p","실행 중인 모델이 없습니다. 모델 관리에서 모델을 실행하세요."));
  for (const row of rows) {
    const box=node("article",null,"layer-model"), title=node("header");
    title.append(node("strong",row.id+" · 복제본 "+row.number),stateBadge(row.state));
    box.append(title);
    if (!row.allocations.length) {
      box.append(node("p","배치 대기 중"));map.append(box);continue;
    }
    const grid=node("div",null,"layer-grid"), legend=node("div",null,"layer-legend");
    const detail=node("p","레이어를 선택하면 담당 워커와 장치를 확인할 수 있습니다.","layer-detail");
    detail.setAttribute("aria-live","polite");
    let offset=0, gpu=0, cpu=0, lost=0, gpuIndex=0;
    row.allocations.forEach((a,i)=>{
      const isCPU=a.device.toUpperCase()==="CPU";
      const connected=row.connected[i];
      const tone=!connected?"lost":isCPU?"cpu":"gpu"+(gpuIndex++%4);
      const owner=a.worker_id+" · "+a.device;
      const label=owner+(connected?"":" · 연결 끊김");
      if (!connected) lost+=a.layers;
      else if(isCPU) cpu+=a.layers;
      else gpu+=a.layers;
      const range=(a.layers?"L"+offset+"–"+(offset+a.layers-1):"")+(a.output?(a.layers?" + ":"")+"출력":"");
      const line=node("div",null,"layer-owner "+tone);
      line.append(node("strong",label),node("span",range),node("small","예약 "+mib(a.reserved_mib)));
      legend.append(line);
      function cell(text,layer) {
        const info=layer+" → "+label+" · 배치 구간 "+range+" · 구간 예약 "+mib(a.reserved_mib);
        const button=node("button",text,"layer-cell "+tone);
        button.type="button";button.title=info;button.setAttribute("aria-label",info);
        button.onclick=()=>{
          grid.querySelector(".chosen")?.classList.remove("chosen");
          button.classList.add("chosen");detail.textContent=info;
        };
        grid.append(button);
      }
      for(let j=0;j<a.layers;j++,offset++)cell(String(offset),"L"+offset);
      if(a.output)cell("출력","출력층");
    });
    const summary=node("p","전체 "+offset+"층   ·   GPU "+gpu+"층   ·   CPU "+cpu+"층"+(lost?"   ·   연결 끊김 "+lost+"층":""));
    box.append(summary,grid,legend,detail); map.append(box);
  }
}



const benchPhases={pending:"순서 대기",waiting:"자원 대기",loading:"모델 적재",warmup:"예열 중",running:"측정 중",failed:"실패",done:"완료"};
function renderBench({running,message,report,moves},models,workers){
  renderMoves(moves,workers);
  renderPlacement(models,report,running);
  const rows=report?.rows||[];
  const best=rows.find(r=>r.gpu===report.best&&r.status==="done");
  const base=rows.find(r=>r.gpu===0&&r.status==="done");
  const complete=rows.filter(r=>r.status==="done").length;
  const model=models.length===1?models[0]:null;
  const start=$("bench-start");
  start.hidden=running;
  start.disabled=!model||model.replicas?.length!==1||!!model.replicas[0].worker||model.replicas[0].busy;
  start.dataset.id=model?.group.request.id||"";
  $("bench-cancel").hidden=!running;
  $("bench-summary").textContent=complete>=2&&best?
    (complete===5?"실측 최고":"측정 완료 조건 중 최고")+" · CPU "+(36-best.gpu)+"층 + GPU "+best.gpu+"층 · "+best.speed.toFixed(2)+" tok/s"+(base?" · CPU 대비 "+(best.speed/base.speed).toFixed(2)+"배":""):
    (running?"측정 진행 중":"비교 가능한 결과가 2개 이상 필요합니다");
  const gpu=workers.flatMap(w=>w.devices).filter(d=>d.name.toUpperCase()!=="CPU").map(d=>d.name+" 가용 "+mib(d.free_mib)).join(" · ");
  $("bench-meta").textContent=(report?report.model+" · 문맥 "+report.context+" · "+new Date(report.start).toLocaleString("ko-KR")+" · ":"")+complete+" / 5 완료 · "+(gpu||"GPU 연결 대기");
  $("bench-bars").replaceChildren();$("bench-table").replaceChildren();
  for(const r of rows){
    const line=node("div",null,"bench-line");
    const label=r.gpu?"GPU "+r.gpu+"층":"CPU 단독";
    const bar=node("progress");bar.max=best?.speed||1;bar.value=r.speed||0;bar.setAttribute("aria-label",label);
    const measured=r.status==="done";
    const state=measured?r.speed.toFixed(2)+" tok/s":!running&&r.status!=="failed"?"미완료":benchPhases[r.status]+(r.status==="running"?" "+(r.samples?.length||0)+"/3":"");
    line.append(node("strong",label),bar,node("span",state,measured?(best===r?"good":""):"warn"));
    if(r.message&&r.status==="failed")line.append(node("small",r.message,"bad"));
    $("bench-bars").append(line);
    row($("bench-table"),[(36-r.gpu)+" / "+r.gpu,...[0,1,2].map(i=>r.samples?.[i]?.speed.toFixed(2)??"—"),measured?r.speed.toFixed(2):"—",measured?(r.ms/1000).toFixed(3)+"초":"—"]);
  }
  $("bench-message").textContent=message||(running&&rows.some(r=>r.status==="waiting")?"가용 메모리와 워커 상태를 5초마다 확인합니다.":!running&&start.disabled?"유휴 상태의 단일 RPC 모델이 필요합니다.":"");
}
$("bench-start").onclick=async()=>{
  const id=$("bench-start").dataset.id;
  if(!id||!confirm(id+" 추론을 일시 중단하고 측정하시겠습니까? 이전 측정 결과가 교체됩니다."))return;
  try{await api("/internal/ui/benchmark","POST",{id});await refresh();}catch(e){notify(e.message,true);}
};
$("bench-cancel").onclick=async()=>{
  try{await api("/internal/ui/benchmark","DELETE");await refresh();}catch(e){notify(e.message,true);}
};

function renderPlacement(models,report,running){
  const root=$("placement-results"), deploy=$("auto-deploy");
  root.replaceChildren();
  deploy.hidden=running||!report?.file||models.some(m=>m.group.request.id===report.model);
  deploy.disabled=modelBusy;
  deploy.onclick=()=>perform("model",()=>api("/internal/models","POST",{
    id:report.model,file:report.file,context:report.context,allow_cpu:true,overhead_mib:512,gpu_layers:0,replicas:1
  }),"자동 배치 완료");
  if(!models.length) root.append(node("p",running?"측정이 끝나면 기존 설정으로 복원합니다.":"측정 모델을 자동 배치하거나 모델 관리에서 GPU 레이어 수를 0으로 실행하세요."));
  for(const m of models){
    const g=m.group,d=g.decision,ready=m.state==="ready";
    const head=node("h3",g.request.id+"  ");
    head.append(badge(ready?"실행 중":m.state,ready?"good":"warn"));
    root.append(head);
    if(ready){
      root.append(node("strong","실제 배치  ·  "+(g.allocations||[]).map(a=>a.worker_id+" ("+a.device+") "+a.layers+"층"+(a.output?" + 출력":"")+" · 예약 "+mib(a.reserved_mib)).join("  →  ")));
    }else root.append(node("p",m.last_error||"워커 확인 중"));
    if(!ready)continue;
    root.append(node("p",d?.reason||"지정한 배치 설정을 사용합니다."));
    if(!d?.options?.length)continue;
    const wrap=node("div",null,"table-wrap"),table=node("table"),header=node("thead"),body=node("tbody");
    const tr=node("tr");
    for(const label of ["CPU / GPU","실측 속도","판정","워커별 필요량 / 가용량"]) tr.append(node("th",label));
    header.append(tr);
    for(const o of d.options){
      const unavailable=!o.eligible;
      row(body,[(36-o.gpu)+" / "+o.gpu,o.speed.toFixed(2)+" tok/s",badge(o.selected?"선택":unavailable?"제외":"가능",o.selected?"good":unavailable?"warn":""),o.detail]);
    }
    table.append(header,body);wrap.append(table);root.append(wrap);
  }
}



function renderMoves(moves,workers){
  const routes=$("live-routes");routes.replaceChildren();
  for(const r of moves?.routes||[]){
    const card=node("div",null,"route-card"),head=node("h3",r.id+"  ");
    head.append(badge(r.stage==="ready"?"서비스 중":r.stage,r.stage==="ready"?"good":"warn"));
    card.append(head,node("strong","신규 요청 → "+(r.active||"준비 중")+" · "+(r.busy?"처리 중":"대기")+" · 누적 "+r.requests+"건"));
    if(r.previous)card.append(node("p","이전 경로 → "+r.previous+" · 기존 응답 종료 후 예약 해제"));
    routes.append(card);
  }
  const log=$("move-log"), margin=$("gpu-margin"), list=moves?.history||[];
  if(margin.dataset.applied!==String(moves?.headroom)){
    margin.value=moves?.headroom??0;
    margin.dataset.applied=String(moves?.headroom);
  }
  const gpu=workers.flatMap(w=>w.devices.filter(d=>d.name.toUpperCase()!=="CPU").map(d=>w.id+" 가용 "+mib(d.free_mib)));
  const last=list[0];
  $("moving-now").textContent=(gpu.join(" · ")||"GPU 연결 대기")+" · 확보 목표 "+mib(moves?.headroom||0)+(last?" · 최근 "+last.id+" "+last.phase+" (GPU "+last.from+" → "+last.to+"층)":" · 재배치 이력 없음");
  if(log.dataset.stamp===(last?.at||"empty"))return;
  log.dataset.stamp=last?.at||"empty";log.replaceChildren();
  for(const e of list)row(log,[new Date(e.at).toLocaleString("ko-KR"),e.id,e.from+" → "+e.to,badge(e.phase,["완료","상태 확인","신규 요청 전환","이전 복제본 해제"].includes(e.phase)?"good":"warn"),e.detail]);
}
$("margin-form").onsubmit=async event=>{
  event.preventDefault();
  await perform("headroom",()=>api("/internal/ui/benchmark","PUT",{headroom:Number($("gpu-margin").value)}),"GPU 여유 확보 목표를 저장했습니다.");
};



let lastScaleHistory="";
async function scaleAction(r,kind){
  const retry=kind==="retest";
  if(!confirm(r.Model+" · "+r.Added+"\n"+(retry?"지금 시험용 복제본을 적재하고 예열과 증설 전후 추론을 실행합니다. 측정 결과에 따라 보류가 해제되거나 연장됩니다. 시작할까요?":"이 조건의 보류를 해제하고 일반 자동 증설을 허용할까요?")))return;
  await perform("scale:"+r.At,()=>api("/internal/ui/benchmark","PATCH",{At:r.At,Action:kind}),retry?"자동 부하 재시험 시작 · 진행 상황은 판단 이력에서 확인하세요":"보류 해제 완료");
}
function renderScaleHistory(history){
  const key=JSON.stringify(history||{});
  if(key===lastScaleHistory)return;
  lastScaleHistory=key;
  const section=$("scale-history");
  section.replaceChildren(node("h2","복제본 증설 판단 이력"));
  section.append(node("p",history?.Error||(history?.Persistent?"디스크 저장 · 최근 256건":"메모리 전용 · 재시작 시 초기화"),history?.Error?"bad":""));
  section.append(node("p","성능 저하 시 기본 30분, 처리량이 20% 이상 감소하거나 처리 P95가 50% 이상 늘면 2시간, 각각 40% 또는 100% 이상이면 6시간입니다. 7일 이내 연속 저하마다 두 배로 늘며 최대 48시간입니다."));
  section.append(node("small","재시험은 고정 문장으로 증설 전후 각 8건 이상을 즉시 실행합니다. 요청당 최대 64토큰이며 예열은 제외합니다. 일반 요청이나 오류로 중단되면 기존 보류를 유지하고 시험용 복제본을 회수합니다."));
  section.append(node("p","기한이 만료되면 게이트웨이 전체가 20초간 유휴 상태일 때 자동으로 재시험합니다. 판정 전까지 보류를 유지합니다."));
  const scheduled=(history?.Records||[]).filter(r=>r.Active);
  for(const r of scheduled){
    const panel=node("div",null,"probe-schedule");
    panel.append(node("strong",r.Model+" · "+r.Added),badge(r.Schedule||"대기",r.Pending?"good":"warn"));
    panel.append(node("span",r.Pending?(r.AutoAttempt?"만료 후 자동 실행":"수동 실행"):r.NextProbe?"가장 빠른 실행 시각 "+new Date(r.NextProbe).toLocaleString("ko-KR"):"조건 충족 후 실행"));
    if(r.Pending){const progress=node("progress");progress.setAttribute("aria-label",r.Schedule);panel.append(progress)}
    section.append(panel);
  }
  if(!history?.Records?.length){section.append(node("p","완료된 증설 비교가 없습니다."));return}
  const wrap=node("div",null,"table-wrap"), table=node("table"),head=node("thead"),tr=node("tr"),body=node("tbody");
  for(const label of ["판정 시각 / 모델","기존 → 추가 장치","복제본 / 표본","처리량 (건/초)","처리 P95 (ms)","대기 포함 P95 (ms)","판정 / 보류 기한"])tr.append(node("th",label));
  head.append(tr);
  for(const r of history.Records){
    const c=r.Result,b=c.Before,a=c.After;
    const id=node("div",r.Model+" · ctx "+r.Context);
    id.append(node("small",new Date(r.At).toLocaleString("ko-KR")+" · "+r.SHA256.slice(0,12)));
    id.title=r.SHA256;
    if(r.Synthetic)id.append(node("small",(r.Automatic?"유휴 자동 재시험":"수동 재시험")+" · 요청당 "+r.Tokens+"토큰"));
    const devices=node("div",r.Base.join(", ")+" → "+r.Added);
    devices.append(node("small","기준 작업량 "+b.Units.toFixed(1)+" · "+(c.Shared?"장치 공유":"별도 장치")));
    const verdict=node("div",c.Verdict);
    if(r.Until){
      const mins=Math.round((Date.parse(r.Until)-Date.parse(r.At))/60000);
      verdict.append(node("small",r.Failures+"회 연속 저하 · "+(mins<60?mins+"분":mins/60+"시간")));
      if(b.RPS>0&&b.Service>0)verdict.append(node("small","처리량 "+((a.RPS/b.RPS-1)*100).toFixed(1)+"% · 처리 P95 "+((a.Service/b.Service-1)*100).toFixed(1)+"%"));
      verdict.append(node("small",r.Released?"수동 해제 · "+new Date(r.Released).toLocaleString("ko-KR"):r.Active?"보류 기한 "+new Date(r.Until).toLocaleString("ko-KR"):"보류 종료",r.Active?"warn":""));
      if(r.Probe)verdict.append(node("small",r.Probe,r.Pending?"warn":""));
      if(r.Attempted)verdict.append(node("small","재시험 시작 · "+new Date(r.Attempted).toLocaleString("ko-KR")));
      if(r.Active&&!r.Pending){
        const controls=node("div",null,"actions");
        controls.append(action("보류 해제",()=>scaleAction(r,"release")),action("재시험",()=>scaleAction(r,"retest"),!!r.Pending));
        verdict.append(controls);
      }
    }
    const pair=(key,n=0)=>b[key].toFixed(n)+" → "+a[key].toFixed(n);
    row(body,[id,devices,c.From+" → "+c.To+"개 · "+b.N+"/"+a.N,pair("RPS",3),pair("Service"),pair("Latency"),verdict]);
  }
  table.append(head,body);wrap.append(table);section.append(wrap);
}
function renderTraffic(models,hardware){
  const groups=$("device-groups");groups.replaceChildren();
  for(const [device,ids] of Object.entries(hardware)){
    const line=node("div",null,"device-group");
    line.append(badge(ids.length+"개 워커"+(ids.length>1?" 공유":""),ids.length>1?"warn":"good"),node("strong",device),node("span",ids.join(" · ")));
    groups.append(line);
  }
  if(!groups.children.length)groups.append(node("p","워커 연결 대기"));
  const root=$("traffic-list"),panels=[];
  const ms=v=>v>=1000?(v/1000).toFixed(2)+"초":Math.round(v)+" ms";
  for(const v of models){
    const panel=node("section",null,"panel section load-panel"),head=node("header"),title=node("div");
    title.append(node("h2",v.ID),node("p","기본 "+v.Min+"개 · 최대 "+v.Max+"개 · "+(v.Max>v.Min?"기준 4건 확보 후 증설 시도 · 유휴 20초 후 축소":"고정 복제본")));
    head.append(title,badge(v.Phase||(v.Queued?"요청 대기":v.Busy?"추론 중":"대기열 비어 있음"),v.Phase||v.Queued?"warn":"good"));
    const grid=node("div",null,"load-grid");
    for(const [label,value,detail] of [
      ["대기 요청",v.Queued+" / 64","최고 "+v.Peak+"건 · 최장 대기 "+v.Oldest.toFixed(1)+"초"],
      ["복제본",v.Replicas+" / "+v.Max,"처리 중 "+v.Busy+"개"],
      ["초당 처리량",v.RPS.toFixed(2)+" 건","누적 성공 "+v.Completed+"건"],
      ["응답 시간 P95",v.Completed?ms(v.P95):"—","평균 대기 "+(v.Completed?ms(v.Wait):"—")]
    ]){
      const cell=node("div");cell.append(node("span",label),node("strong",value),node("small",detail));grid.append(cell);
    }
    const wrap=node("div",null,"table-wrap"),table=node("table"),body=node("tbody"),th=node("thead"),tr=node("tr");
    for(const col of ["워커 및 레이어","상태","처리 시간¹","성공","실패","성공 비중"])tr.append(node("th",col));
    th.append(tr);
    for(const w of v.Workers||[]){
      const share=node("progress");share.max=Math.max(1,v.Completed);share.value=w.completed;
      share.setAttribute("aria-label",w.route+" 성공 "+w.completed+"건");
      row(body,[w.route,badge(w.status==="ready"?"준비":w.status,w.status==="반환"?"":"good"),w.completed?ms(w.ewma_ms):"—",w.completed,w.failed,share]);
    }
    table.append(th,body);wrap.append(table);
    panel.append(head,grid);
    const c=v.Comparison,rt=v.Routing;
    const block=node("div",null,"adaptive-panel");
    const summary=node("div",null,"adaptive-title");
    const held=c.Verdict.startsWith("재증설 보류");
    summary.append(node("h3","증설 판단"),badge(held?"재증설 보류":c.Verdict||("기준 수집 "+v.Baseline+" / 4"),/저하|보류/.test(c.Verdict)?"warn":"good"));
    block.append(summary);
    if(held)block.append(node("p",c.Verdict,"warn"));
    if(c.From&&!held){
      block.append(node("p",c.From+" → "+c.To+"개 시험 · "+(c.Shared?"동일 물리 자원 공유":"공유 미확인")+" · 새 요청의 예상 작업량이 기준 평균의 ±25% 이내인 표본"));
      const box=node("div",null,"table-wrap"),comparison=node("table"),ch=node("thead"),cr=node("tr"),cb=node("tbody");
      for(const t of ["시점","표본","처리량","처리 P95","대기 포함 P95"])cr.append(node("th",t));
      ch.append(cr);
      for(const [label,data] of [["증설 전",c.Before],["증설 후",c.After]]){
        row(cb,[label,data.N+" / "+Math.max(4,c.Before.N),data.N?data.RPS.toFixed(3)+" 건/초":"—",data.N?ms(data.Service):"—",data.N?ms(data.Latency):"—"]);
      }
      if(c.After.N>=4){
        const delta=k=>{const n=100*(c.After[k]/c.Before[k]-1);return (n>0?"+":"")+n.toFixed(1)+"%"};
        row(cb,["변화","",delta("RPS"),delta("Service"),delta("Latency")]);
      }
      comparison.append(ch,cb);box.append(comparison);block.append(box);
    }
    block.append(node("p","처리량이 10% 이상 줄거나, 처리 P95가 25% 넘게 늘고 처리량 증가가 10% 미만이면 추가 복제본을 반환합니다."));
    if(rt.Route){
      block.append(node("h3","최근 요청 경로"),node("strong",rt.Route+" · "+(rt.Estimate?"배정 시점부터 약 "+ms(rt.Estimate):"첫 측정 중")));
      block.append(node("p","입력 약 "+rt.Input+"토큰 · 출력 예산 "+rt.Output+"토큰 · "+rt.Reason));
      if(rt.Learned)block.append(node("p","저장된 학습 "+rt.Learned+"건 적용 · 예상 입력 "+rt.PredictedInput.toFixed(1)+" / 출력 "+rt.PredictedOutput.toFixed(1)+"토큰"));
      if(rt.Candidates?.length>1)block.append(node("p","후보별 예상 소요 시간  "+rt.Candidates.join("  /  ")));
    }
    panel.append(block,node("h3","워커별 처리 성능"),wrap,node("p","¹ 큐 대기를 제외한 처리 시간의 지수 이동 평균 · 실패 "+v.Failed+"건 · 대기 거절 "+v.Rejected+"건 · 대기 취소 "+v.Canceled+"건"));
    panel.append(node("h3","복제본 증감 이력"));
    if(!v.Events?.length)panel.append(node("p","아직 증감 이력이 없습니다."));
    for(const e of v.Events||[]){
      const line=node("div",null,"scale-event");
      line.append(node("time",new Date(e.at).toLocaleTimeString("ko-KR")),node("span",e.detail));panel.append(line);
    }
    panels.push(panel);
  }
  if(!panels.length)panels.push(node("p","모델 관리에서 기본 복제본 수와 자동 증설 최대치를 지정해 실행하세요."));
  root.replaceChildren(...panels);
}



let profileData;
$("profile-model").onchange=()=>renderProfiles(profileData);
function renderProfiles(data){
  profileData=data;
  const entries=data?.Entries||[],filter=$("profile-model"),root=$("profile-list");
  const models=[...new Set(entries.map(p=>p.Model))].sort();
  if(filter.dataset.keys!==JSON.stringify(models)){
    const prior=filter.value;
    filter.replaceChildren(new Option("전체 모델",""),...models.map(m=>new Option(m,m)));
    if(models.includes(prior))filter.value=prior;
    filter.dataset.keys=JSON.stringify(models);
  }
  $("learn-state").textContent=(data?.Failure|| (data?.Persistent?"디스크 저장 사용":"메모리 전용"))+" · "+models.length+"개 모델 · "+entries.length+"개 배치";
  const panels=[],sec=n=>n>0?(n/1000).toFixed(3)+"초":"—";
  for(const p of entries){
    if(filter.value&&p.Model!==filter.value)continue;
    const box=node("section",null,"section panel load-panel"),header=node("header"),title=node("div"),last=p.Last;
    title.append(node("h2",p.Model+" · "+p.Route),node("p",p.File+" · 문맥 "+p.Context+" · "+p.Devices));
    title.append(node("small",p.SHA256?"SHA-256 "+p.SHA256:"이전 기록 · 해시 미확인, 자동 학습에서 제외"));
    header.append(title,badge(p.Loaded?"재시작 복원 "+p.Loaded+"건":"신규 학습","good"));
    const grid=node("div",null,"load-grid");
    for(const [label,value,hint] of [
      ["누적 학습",p.Count+"건","비교 표본 "+p.Evaluated+"건"],
      ["실제 입력 / 출력",p.Inputs+" / "+p.Outputs,"누적 토큰 수"],
      ["평균 절대 오차",p.Evaluated?(p.MAE/1000).toFixed(3)+"초":"—","기존 방식 "+sec(p.BaselineMAE)],
      ["평균 절대 백분율 오차",p.Evaluated?p.MAPE.toFixed(1)+"%":"—",p.Evaluated?"기존 방식 "+p.BaselineMAPE.toFixed(1)+"%":"다음 요청부터 비교"]
    ]){
      const cell=node("div");cell.append(node("span",label),node("strong",value),node("small",hint));grid.append(cell);
    }
    const wrap=node("div",null,"table-wrap"),table=node("table"),head=node("thead"),tr=node("tr"),body=node("tbody");
    for(const name of ["최근 요청","입력","출력","처리 시간","절대 오차"])tr.append(node("th",name));
    head.append(tr);
    row(body,["실제",last.Input,last.Output,sec(last.Millis),"—"]);
    for(const [label,n] of [["토큰 학습",last.Prediction],["기존 방식",last.Baseline]])row(body,[label,"—","—",sec(n),n?(Math.abs(n-last.Millis)/1000).toFixed(3)+"초":"—"]);
    table.append(head,body);wrap.append(table);
    box.append(header,grid,wrap,node("p","최근 학습 "+new Date(p.Updated).toLocaleString("ko-KR")+" · 최근 64건으로 예측 · 대화 내용 저장 안 함"));
    panels.push(box);
  }
  if(!panels.length)panels.push(node("p","실제 토큰 사용량이 포함된 추론을 완료하면 프로파일이 표시됩니다."));
  root.replaceChildren(...panels);
}


function renderNetwork(workers,models){
  const plans=$("net-plans"),links=$("net-links");
  plans.replaceChildren();links.replaceChildren();
  const byID=new Map(workers.map(w=>[w.id,w]));
  for(const m of models){
    const g=m.group,net=g.network,box=node("div",null,"route-card");
    box.append(node("h3",g.request.id+" · "+m.state));
    box.append(node("strong",(g.allocations||[]).map(a=>a.worker_id+"  "+a.layers+"층"+(a.output?" + 출력":"")).join("   →   ")||"예약 대기"));
    if(net)box.append(node("p",net.detail+" · 경계당 "+net.payload.toLocaleString()+" B"));
    else box.append(node("p",g.allocations?.length===1?"단일 워커 · 경계 전송 없음":"예약 대기"));
    if(m.sha256)box.append(node("small","SHA-256 "+m.sha256));
    plans.append(box);
  }
  if(!models.length)plans.append(node("p","실행된 모델이 없습니다."));
  for(const w of workers)for(const [id,l] of Object.entries(w.links||{})){
    const dst=byID.get(id),stale=Date.now()-Date.parse(l.at)>120000;
    row(links,[w.id,id,badge(!dst?"연결 해제":stale?"만료":dst.host_id===w.host_id?"동일 호스트":"호스트 간",!dst||stale?"warn":"good"),l.rtt_ms.toFixed(3)+" ms",l.mib_s.toFixed(1)+" MiB/s",new Date(l.at).toLocaleTimeString("ko-KR")]);
  }
  if(!links.children.length)empty(links,6,"측정 대기 · 워커의 link-listen과 link-peers 설정을 확인하세요.");
}

// Operational overview shares the authenticated snapshot used by detail pages.
function resetHome(){
  series.length=0;
  finder.close();
  for(const id of ["summary","home-routes","rps-chart","journal-items"]) $(id).replaceChildren();
}
function renderNativePlacement(root,shared){
  const p=shared.placement;
  const view=node("article",null,"panel section native-model");
  const title=node("header"),info=node("div");
  info.append(node("h2",shared.model),node("p",p?"Windows 공유 서버 · PID "+p.pid+" · "+new Date(p.at).toLocaleTimeString("ko-KR")+" 기준":"Windows 공유 서버"));
  title.append(info,badge(!shared.ready?"연결 대기":p?"측정 중":"정보 대기",p?"good":"warn"));
  view.append(title);
  if(!p){
    view.append(node("p",shared.ready?"서버 프로세스 정보를 기다립니다. Windows에서 -shared-inspect를 활성화했는지 확인하세요.":"공유 서버가 복구되면 배치 정보를 다시 확인합니다."));
    root.replaceChildren(view);return;
  }
  const stats=node("div",null,"native-stats");
  function stat(label,value,detail){
    const el=node("div");el.append(node("small",label),node("strong",value),node("small",detail));stats.append(el);
  }
  const amount=n=>n==null?"미확인":mib(n);
  const accelerator=p.backend||"미확인";
  stat("GPU 백엔드",accelerator,p.device||"시작 로그와 모듈 확인 필요");
  stat("CUDA",!p.cuda?"미사용":p.backend==="CUDA"&&p.gpu_layers>0?"사용 중":"사용 여부 미확인",p.cuda?"CUDA 모듈 로드됨":"CUDA 모듈 없음");
  stat("프로세스 전용 GPU 메모리",amount(p.dedicated_mib),"공유 GPU 메모리 "+amount(p.shared_mib));
  const interval=p.window_ms?(p.window_ms/1000).toFixed(1)+"초 동안":"다음 표본 대기";
  stat("GPU 엔진 시간",p.gpu_interval_ms==null?"미확인":p.gpu_interval_ms.toLocaleString()+" ms",interval+(p.cpu_interval_ms!=null?" · CPU "+p.cpu_interval_ms.toLocaleString()+" ms":""));
  view.append(stats);
  const known=Number.isInteger(p.gpu_layers) && p.layers>0;
  const label=node("div",null,"native-heading");
  label.append(node("h3","반복 레이어"+(p.layers?" · "+p.layers+"층":"")),badge(known?"로그 확인":"배치 미확인",known?"good":"warn"));
  view.append(label);
  const split=node("div",null,"native-split");
  for(const [name,value] of [["CPU",known?p.layers-p.gpu_layers+"층":"미확인"],["GPU",known?p.gpu_layers+"층":"미확인"],["출력층",p.output||"미확인"]]){
    const item=node("div");item.append(node("small",name),node("strong",value));split.append(item);
  }
  view.append(split);
  if(known && list(p.assignments).length===p.layers){
    const grid=node("div",null,"layer-grid");
    for(const [index,device] of p.assignments.entries()){
      const cell=node("span",String(index),"native-cell "+(device==="CPU"?"native-cpu":"native-gpu"));
      cell.title=index+"번 레이어 · "+device;cell.setAttribute("aria-label",cell.title);
      grid.append(cell);
    }
    view.append(grid,node("p","로그의 레이어 번호 · 회색 CPU · 초록 GPU"));
  }else if(known){
    const bar=node("div",null,"native-meter");
    bar.append(meter("GPU "+p.gpu_layers+" / "+p.layers,p.gpu_layers,p.layers));
    view.append(bar);
  }
  const hint=known?"현재 모델의 시작 로그에서 GPU로 보낸 반복 레이어 수를 확인했습니다.":!p.layers?"GGUF 메타데이터가 필요합니다. 실행 스크립트의 -GGUF 경로를 확인하세요.":!p.log_matched?"현재 프로세스와 일치하는 시작 로그가 없습니다. -ServerLog 경로를 확인하세요.":"현재 시작 로그에 확인 가능한 레이어 수가 없습니다. 다음 정기 시작 때 상세 로그를 남기면 배치를 확인할 수 있습니다.";
  view.append(node("p",hint,"native-help"));
  const sources=node("div",null,"native-sources");
  for (const [name,ok] of [["GGUF",p.layers],["시작 로그",p.log_matched],["CPU 모듈",p.cpu],["Vulkan 모듈",p.vulkan],["CUDA 모듈",p.cuda]])sources.append(badge(name+(ok?" 확인":name.endsWith("모듈")?" 없음":" 미확인"),ok?"good":""));
  view.append(sources,node("p","GPU 엔진 시간은 이 프로세스의 3D·Compute 엔진 누적 시간 차이입니다. 여러 엔진의 합은 측정 구간보다 클 수 있습니다."));
  root.replaceChildren(view);
}
function renderShared(shared){
  $("shared-panel").hidden=false;
  $("shared-model").textContent=shared.model;
  $("shared-state").textContent=shared.ready?"연결됨 · 기존 서버 사용":"공유 서버 연결 대기";
  const cards=list(shared.cuda?.devices);
  $("shared-gpu").textContent=cards.map(d=>d.name).join(" · ")||(shared.observer?"측정 대기":"연결 안 함");
  $("shared-vram").textContent=cards.length?cards.map(d=>"VRAM 여유 "+mib(d.free_mib)+" / "+mib(d.total_mib)).join(" · "):"장치 상태와 채팅 연결은 독립적입니다";
  const p=shared.placement;
  $("shared-backend").textContent=(p?.backend ? p.backend+" · " : "")+"레이어 배치 →";
  return [{state:shared.ready?"ready":"waiting",group:{request:{id:shared.model,model:"shared/"+shared.model}}}];
}
function renderHome(workers,models,traffic,journal,shared){
  const sum=key=>traffic.reduce((n,t)=>n+(t[key]||0),0);
  const devices=workers.flatMap(w=>list(w.devices));
  const cpus=devices.filter(d=>d.name.toUpperCase()==="CPU").length;
  const online=new Map(workers.map(w=>[w.id,w.instance]));
  const lostWorker=a=>!online.has(a.worker_id)||online.get(a.worker_id)!==a.instance;
  const ready=models.filter(m=>list(m.replicas).some(r=>r.state==="ready"&&!list(r.allocations).some(lostWorker)));
  const latencies=traffic.filter(t=>t.Completed>0).map(t=>t.P95);
  const summary=$("summary");
  summary.replaceChildren();
  for(const [label,value,info,route] of [
    ["연결 워커",workers.length,"GPU "+(devices.length-cpus)+" · CPU "+cpus,"workers"],
    ["준비된 모델",shared?Number(shared.ready):ready.length,shared?"공유 서버 · "+shared.model:config.models?"관리 모델 "+models.length+"개":"모델 관리 비활성",shared?"chat":"models"],
    ["처리 중 요청",sum("Busy"),"대기 "+sum("Queued")+"건","traffic"],
    ["응답 지연 P95",latencies.length?Math.round(Math.max(...latencies))+" ms":"—","모델별 P95 중 최댓값","traffic"]
  ]){
    const card=node("a",null,"panel metric");
    card.href="#/"+route;
    card.append(node("span",label),node("strong",String(value)),node("small",info));
    summary.append(card);
  }
  const routes=$("home-routes");
  routes.replaceChildren();
  for(const model of models){
    const head=node("strong",model.group.request.id);
    routes.append(head);
    for(const rep of list(model.replicas)){
      const allocations=list(rep.allocations);
      const lost=allocations.some(lostWorker);
      const status=lost?"연결 확인 중":states[rep.state]||rep.state;
      routes.append(badge("복제본 "+rep.number+" · "+status,!lost&&rep.state==="ready"?"good":"warn"));
      const nodes=node("div",null,"home-nodes"),strip=node("div",null,"strip");
      let offset=0;
      for(const a of allocations){
        const cpu=a.device.toUpperCase()==="CPU",card=node("div",null,"home-node");
        card.append(node("b",cpu?"CPU":"GPU · "+a.device,cpu?"cpu":"gpu"),node("strong",a.worker_id),
          node("small",(a.layers?"L"+offset+"–"+(offset+a.layers-1):"")+(a.output?" + 출력":"")+" · "+mib(a.reserved_mib)));
        nodes.append(card);
        offset+=a.layers;
        for(let i=0;i<a.layers&&strip.childElementCount<512;i++) strip.append(node("i",null,cpu?"cpu":"gpu"));
      }
      if(allocations.length)routes.append(nodes,strip);
    }
  }
  if(shared)routes.append(node("strong",shared.model),badge(shared.ready?"공유 서버 연결됨":"공유 서버 대기",shared.ready?"good":"warn"),node("p","기존 서버에서 모델을 관리합니다. 레이어 배치 화면에서 확인 가능한 장치 정보를 볼 수 있습니다."));
  else if(!models.length)routes.append(node("p","배포된 모델이 없습니다."));
  const chart=$("rps-chart"),rps=sum("RPS"),now=Date.now();
  if(!traffic.length)series.length=0;
  else{
    if(now-series.at(-1)?.at<1000)series.pop();
    series.push({at:now,v:rps});
    while(series[0].at<now-120000)series.shift();
  }
  chart.replaceChildren(node("strong",traffic.length?rps.toFixed(2)+" 건/초":"—"),
    node("p","최근 30초 처리율 합계 · 화면 접속 후 최대 2분"));
  if(series.length<2)chart.append(node("p",traffic.length?"다음 측정 대기":"처리량을 집계할 모델이 없습니다."));
  else{
    const canvas=node("canvas");canvas.width=800;canvas.height=320;
    canvas.setAttribute("aria-label","초당 완료 요청 수 추이");
    const c=canvas.getContext("2d"),max=Math.max(0.1,...series.map(p=>p.v));
    c.font="22px system-ui";c.fillStyle="#656355";
    for(let i=0;i<=4;i++){
      c.fillText((max*(4-i)/4).toFixed(3),0,30+i*63);
      c.fillRect(88,24+i*63,704,1);
    }
    c.beginPath();c.strokeStyle="#007d61";c.lineWidth=5;
    for(const p of series)c.lineTo(88+704*(p.at-series[0].at)/(now-series[0].at),276-252*p.v/max);
    c.stroke();c.fillText(Math.round((now-series[0].at)/1000)+"초 전",88,310);c.fillText("현재",740,310);
    chart.append(canvas);
  }
  chart.append(node("small","누적 완료 "+sum("Completed")+"건"));
  const events=$("journal-items");
  events.replaceChildren();
  for(const e of list(journal.events).slice().reverse()){
    const item=node("li");
    item.append(node("time",new Date(e.at).toLocaleString("ko-KR")),node("b",e.node),node("span",e.state));
    events.append(item);
  }
  if(!events.children.length)events.append(node("li","기록된 이벤트가 없습니다."));
}
