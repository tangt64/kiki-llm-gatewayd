# KIKI LLM Gateway development log

[한국어](PROGRESS.md) · **English**

<!-- dustbox-soak:dustbox-soak-20270101-141328:start -->
## Dustbox 24-hour public streaming test

2027-01-01T05:13:28.838Z → 2027-01-02T05:13:28.838Z (UTC). One Qwen3-8B request every five minutes. First-token latency is measured from the public chat POST to the first visible text delta.

| Metric | Result |
|---|---|
| Scheduled / attempted / successful / missed | 288 / 288 / 288 / 0 |
| Failed / failure rate among attempted | 0 / 0.00% |
| Failure breakdown | — |
| First token p50 / p95 / max (ms) | 424 / 789 / 8374 |
| Generation throughput p50 / p95 / max (tok/s) | 42.77 / 56.46 / 57.33 |
| Free GPU VRAM min / p50 / max (MiB) | 23 / 383 / 682 |
| Dedicated model VRAM min / p50 / max (MiB) | 5997 / 6093 / 6157 |

Incident events combine the local SQLite journal and public status responses.

No transitions were recorded in the test window.

Raw samples and summary are stored locally in `bin/dustbox-soak-20270101-141328`.
<!-- dustbox-soak:dustbox-soak-20270101-141328:end -->

## 2027-01-01 · Podman quick start

- `deploy/podman.sh` builds five images from the existing Containerfiles. It adds shared mode for an existing llama.cpp and a managed CPU demo path for separate Linux deployments.
- The build resolves the Rocky-9 Go license location and preserves Gateway and CUDA Agent image health checks in Podman builds.
- Podman 5.8.2 built the Gateway, Coordinator, Agent, CUDA Agent and Demo images locally. A test HTTP fixture verified shared Gateway startup and the status API. The chat volume remained after container removal. Managed demo workspace creation and Compose configuration validation passed. The CUDA Agent image was checked for the absence of llama.cpp executables.
- No new managed-model or CUDA inference was started. The existing Windows llama.cpp and 24-hour Dustbox run continued. The PC and WSL were not restarted. [Podman instructions](BETA.en.md#build-and-run-with-podman)

The beta.9 Linux candidate now bundles the quick start, Compose and Quadlet files, and the Podman pull verification script. The extracted archive passed checks for the GHCR and beta.9 defaults and Compose configuration. The rebuilt candidate passed checksum and four detached signature checks. Anonymous GHCR pull verification is scheduled as part of publication after the 24-hour run.

## 2027-01-01 · Shared server layer placement check

The running Windows llama.cpp instance (PID 49148) logged the Qwen3-8B load, RTX 3070 Vulkan device enumeration, and the listener on loopback port 19326 in `model.err`. The startup window contained no `assigned to device`, `offloaded X/Y layers`, or output-layer offload messages. Gateway reported 36 transformer blocks and could not associate the startup log with verified placement for this instance (`log_matched=false`). Actual CPU and GPU block counts and the output device remain unverified.

Dustbox release `gateway-placement-01` displays total, CPU and GPU transformer blocks and the output device separately. The live Korean and English pages displayed 36 and three unknown values. A browser fixture confirmed that zero GPU blocks and a CPU output layer render correctly. The fixture values are test data.

The relay source forwards `output` on the next normal relay load. Only static UI assets were deployed during the 24-hour run. The llama.cpp process, relay, PC and WSL were not restarted.

### Additional checks without restarting

The running build `b9354-9777256c3` was checked through read-only loopback endpoints. `GET /props` returned model and generation settings, `GET /v1/models` returned model metadata, and `GET /slots` returned request slot and token-processing state. None exposed per-device block counts or the output-layer device. `GET /metrics` returned HTTP 501. The metric list for this build also contains no layer placement metrics. [Server documentation for this build](https://github.com/ggml-org/llama.cpp/blob/9777256c3130fa3201327bfab44bae187f7caea2/tools/server/README.md)

The running command line has no explicit device layer count. GPU activity and VRAM readings cannot identify per-layer placement. No read-only path was found that verifies the exact counts or output-layer device on this running instance. Dustbox continues to show 36 total transformer blocks and unknown device placement. The 24-hour collection and completion check remain active. Server settings and the public deployment were left as they were.

## 2027-01-01 · Dustbox connection monitoring and incident history

- The Windows bridge checks the existing llama.cpp server's `/health` and `/v1/models` endpoints every three seconds. Two consecutive failures mark the model offline. Requests resume when Qwen3-8B is available again. The monitor has no model process lifecycle controls.
- SSH round-trip signals run every five seconds. The bridge retries 12 seconds after a disconnect. The Korean and English UIs show model and relay status separately.
- Windows stores up to 1,000 transitions in `bin/dustbox-health.sqlite3`. The UI displays the latest 20. An open tab keeps the last fetched history during an outage and refreshes it after reconnecting.
- Release `gateway-health-01` verified the current manifest, archive, Nginx policy and existing asset hashes. Automatic restoration and manual rollback remain available, and backup hashes were checked.

One controlled stop of the dedicated remote relay container was performed with the public Dustbox UI open in Chrome. From sending the stop command, the browser showed the outage at 5.4 s and recovered status and history at 22.5 s. These readings include command execution and browser polling. The persisted interval from relay disconnect to the next confirmed round trip was 13.54 s. Reopening SQLite and reloading the browser preserved the same events. The English UI displayed the incident, and Qwen3-8B answered `43` after recovery.

Model failure and recovery detection were verified with injected probe results. The single production llama.cpp process remained on PID 49148. The PC and WSL were not restarted.

## v0.20.0-beta.9 · Dustbox demo streaming

- Chat streams as NDJSON. The UI displays the generation token count and tokens per second reported by llama.cpp.
- One request generates at a time, with four FIFO waiting slots. Each automatically issued demo session may have one outstanding request and three accepted requests per rolling minute.
- The queue timeout is 45 seconds. Disconnecting while queued frees the slot. A request already generating holds the inference slot until it finishes.
- NVIDIA host telemetry supplies free and total VRAM. Gateway process telemetry supplies the separate model VRAM reading.

With approval, the existing single Windows Qwen3-8B instance was restored. Five of six concurrent demo sessions streamed to completion through a local relay connected to the Gateway. The sixth received HTTP 429. First visible text arrived in 0.32–6.82 s. Requests completed in 1.68–8.54 s. The model reported 50.2–50.6 tok/s. Three sequential requests from one session completed and the fourth received HTTP 429. The RTX 3070 reported 563 / 8192 MiB free and total, with 5981 MiB dedicated to the model process. The PC and WSL were not restarted.

Dustbox still runs the previous relay. The UAC prompt for replacing the session 0 relay was canceled. Page deployment stopped when the active release differed from the expected baseline. Automatic approval review rejected a retry that relaxed integrity checks. The metrics above are from the local relay with the real model. Public streaming remains unverified.

[Load test script](deploy/dustbox/load_test.py).

### Public Dustbox verification · 2027-01-01

- After UAC approval, replaced the demo relay in Windows session 0. The single shared Qwen3-8B server remained on PID 49148. Neither the PC nor WSL was restarted.
- Verified the `dg-policy-01` manifest, archive, Nginx configuration and existing file hashes before publishing three demo assets as `gateway-beta9-04`. Preserved automatic recovery and manual rollback. Checked the saved manifest, Nginx configuration and both prior page hashes. No live rollback was performed.
- Sent six concurrent requests from separate Chrome demo sessions over public HTTPS. Five streamed multiple text chunks and timing updates through completion. The sixth returned HTTP 429 because the queue was full. Maximum queue position was four.
- First text arrived in 3.50–14.99 seconds and completion took 8.03–17.08 seconds. This was one run and includes queueing and network time. llama.cpp reported 33.9–34.7 generation tokens/s.
- Three requests completed in one session and the fourth returned HTTP 429 for the session quota. Verified the VRAM display in both languages. The RTX 3070 reported 354 / 8192 MiB free and total, with 6029 MiB dedicated to the model process. Verified chat and throughput updates in the Korean UI.

## 2026-12-31 · Pre-sign-in startup

After UAC approval, registered `KIKI Gateway Dustbox Boot` with a Windows boot trigger. The task uses limited S4U privileges and the built-in Windows PowerShell. The old logon task is disabled. Reinstall from an elevated PowerShell on the configured host with `./deploy/dustbox/install.ps1 -Mode Startup`. Keep only one watchdog enabled.

We manually started the scheduled task without rebooting. After stopping the existing Gateway and Python relay individually, the watchdog launched both in noninteractive session 0. The SSH client also ran in session 0. The original process probe timed out because it required a command-line match across sessions. We verified the new processes by parent PID, session and watchdog logs, then confirmed readiness via Dustbox. A fresh demo session answered 23 + 38 with 61.

The only llama.cpp process remained PID 29804 in session 1. The task never starts it. Chat after a cold boot depends on that shared server becoming available separately. Neither Windows nor WSL was restarted, so actual boot-trigger timing remains untested.

## 2026-12-31 · Dustbox recovery on Windows

[Installer](deploy/dustbox/install.ps1) and [watchdog](deploy/dustbox/watch.ps1) run under the current user. Windows denied boot-trigger registration without elevation. The installed logon task adopted both running processes. No PC reboot or WSL restart was performed.

| Forced exit | Replacement observed | Public status ready |
|---|---:|---:|
| Gateway | 3.38 s | 7.95 s |
| Python relay | 1.43 s | 8.15 s |
| SSH connection | 13.93 s | 15.18 s |

One run per fault. Timings include polling and network delay. Fresh demo sessions checked readiness after the five-second status cache expired. A subsequent public chat answered 31 + 16 with 47. The shared Windows llama.cpp PID remained 29804 throughout.

The watchdog checks exact launch arguments every four seconds with a 15-second launch cooldown. Gateway tokens rotate on restart. The relay retries after 12 seconds and sends heartbeats every ten seconds. The remote relay exits after over 60 seconds without a heartbeat. A relay restart invalidates demo sessions. The UI signs in again, but in-flight requests may need resubmission.

The untracked bin/dustbox-host.json stores host-specific launch arguments. Keep it private. Check bin/dustbox-watch.log and Get-ScheduledTask for diagnostics. Logon mode was superseded by the boot task above. The installer requires the original gateway and relay processes on first setup. It never starts llama.cpp.

## v0.20.0-beta.8 · Layer and GPU inspection on a shared Windows server (public beta)

### 2026-12-30 · Release verification

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.8/SHA256SUMS)

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882000) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882271)

Both forges tagged commit `9f9be65`. Go tests, vet, JavaScript syntax checks, archive checks and Compose validation passed. Workflows skipped the stages that would start additional inference servers. We checked health and the Qwen3-8B listing on the existing Windows server. WSL remained running.

- We signed five Linux amd64 GHCR digests with Cosign and generated an SPDX 2.3 attestation for each. CI verified the tag workflow certificate identity and OIDC issuer.
- Anonymous downloads covered manifests, configurations, signatures, attestations and 19 distinct layers (134,456,033 bytes). We matched each digest and SBOM, and verified the SHA-256 of each layer.
- The established public key verified four detached signatures covering the Windows and Linux packages, release.json and SHA256SUMS. All 17 anonymous downloads from each forge matched the originals byte for byte.

### Pre-release local trials

The Qwen3-8B Q4_K_M file has 36 repeating layers. The existing Windows llama.cpp b9354 server used Vulkan on the RTX 3070 and loaded no CUDA module. Its startup log omitted the layer split, so per-device counts and output placement remain unknown.

2026-12-30 · Existing Windows server at `127.0.0.1:19326`, context 8192, one slot. We matched the PID, start time, model path and port, then checked Vulkan0 in the startup log, the CPU and Vulkan modules and Windows GPU counters for that PID. The process accounted for 3,731 MiB of dedicated and 553 MiB of shared GPU memory. These are independent of card-wide free VRAM.

| Trial | Result |
|---|---|
| Chrome streaming | `KIKI OK`, 109.972 s through conversation save |
| Before interruption | HTTP 200, `KIKI OK`, 30.678 s |
| Only the test relay stopped | Not ready, HTTP 503 in 0.002 s |
| Relay restored at the same address | Readiness confirmed in 26 ms, next request HTTP 200, `KIKI OK`, 1.533 s |
| Idle test gateway terminated and relaunched with the final build | Status API replied in 791 ms. Chrome restored the saved conversation without new inference |

Each successful relay request used 22 input and 5 output tokens, one trial per condition. The second reused 21 input tokens. Readiness and inference were measured separately without controlling queueing on the shared server. Model process failure and uninterrupted in-flight recovery were outside the test.

A separate request used 21 input and 4 output tokens in 18811 ms. Across a 18898.0 ms interval around the request, CPU time for the same PID rose by 72250.0 ms and 3D/Compute GPU engine time rose by 1621.83 ms. Counters sum across threads and engines for the entire shared process.

Go package tests, vet and the JavaScript syntax check passed. No additional llama.cpp instance ran and WSL was not restarted.

## v0.20.0-beta.7 · Shared Windows server and CUDA agent (public beta)

### 2026-12-30 · Publication checks

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.7/SHA256SUMS)

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815588) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815342)

Both repositories point the tag at `9ed7fa4`. CI passed Go tests and vet, JavaScript syntax checks, native archive checks and validation of both Compose configurations. The beta.7 workflows skipped steps that would launch extra inference servers. During publication, `/health` and `/v1/models` confirmed that the existing Windows server was healthy and served Qwen3-8B. No new inference ran and WSL stayed up.

- Cosign signed five Linux amd64 GHCR digests and issued SPDX 2.3 attestations. CI verified both against the tag workflow certificate identity and OIDC issuer.
- We accessed manifests, configurations, signatures and attestations anonymously. SHA-256 matched for 19 distinct layers (134,451,137 bytes). All five subject digests and attested SBOMs matched the release evidence.
- We verified four detached signatures with the existing public key, covering both archives, release.json and SHA256SUMS. Anonymous downloads of all 17 attachments on each forge matched the originals byte for byte.

### Local trials before publication

2026-12-30 · Windows WinGet llama.cpp b9354, Qwen3-8B Q4_K_M, context 8192, one slot. We kept the existing `127.0.0.1:19326` server and authentication settings. WSL could not reach that loopback endpoint directly. We left WSL running and launched no additional llama-server, RPC server or model.

| Trial | Observation |
|---|---|
| Rocky-9 rootless Podman | Standalone image built, network none, CUDA Driver API and nvidia-smi matched the RTX 3070 UUID, 8,192 MiB total |
| Windows gateway → shared server | HTTP 200, `KIKI OK`, 22 input and 5 output tokens, 17.870 s |
| Chrome chat | Model and VRAM visible, one streamed response, `KIKI OK` and saved conversation |
| Observer SIGKILL | One automatic Podman restart, 12.599 s to the new instance's first report |
| Observer paused | Samples older than 12 s excluded, HTTP 200, `KIKI OK`, 22 input and 5 output tokens, 81.534 s. Reports resumed on unpause |

One run each, including shared server wait time. The second request reused 21 cached input tokens. Concurrent load was uncontrolled, so these times are unsuitable for a speed comparison. Full Go tests, vet and JS syntax checks passed.

The existing Windows server loaded CPU and Vulkan modules. We could not confirm a CUDA backend or an actual layer count. This trial does not establish CUDA split inference or model recovery.

## v0.20.0-beta.6 · Coordinator replicas and standby prefetch (public beta)

### 2026-12-30 · Published image validation and recovery

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [images.txt](docs/releases/v0.20.0-beta.6/images.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.6/SHA256SUMS)

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52718915615) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52718914969)

Tag commit `458affa` passed Go tests, vet, JS syntax checks, Linux and Podman CPU inference, TLS enrollment, certificate rotation and RPC inference. We pulled all four GHCR images with an empty auth file and matched the running container digests to signatures and attestations verified by Cosign in CI. All four attached SPDX documents matched the attested contents. We verified four detached signatures covering the Windows and Linux amd64 archives, release.json and SHA256SUMS. We published bilingual notes on GitHub and Gitea and anonymously downloaded all 15 attachments from each, matching the originals byte for byte.

We deployed two fresh rootless Podman 5.8.2 stacks on one Rocky-9 WSL host. One ran the coordinator on the agent and the other used a dedicated container. Both answered HTTPS `/ask` requests using stories15M (98,357,920 bytes) and rejected unauthenticated calls with 401. Standby prefetch took 683 ms and rechecking the same cached SHA-256 took 63 ms.

| Fault | Ready | HTTP 200 with answer |
|---|---:|---:|
| Agent llama-server SIGKILL | 1.830 s | 2.037 s |
| CPU worker SIGKILL | 9.649 s | 9.875 s |
| Sidecar llama-server SIGKILL | 3.116 s | 3.377 s |
| Primary agent stop → prefetched backup | 1.436 s | 1.787 s |

Each row measures one trial from the fault command, including polling. We required ready status and a higher recovery count or a switch to the backup before sending a new request. These trials do not measure in-flight continuity or physical LAN performance. WSL remained running. The four GHCR images for Gateway, Coordinator, Agent and Demo are Linux amd64 CPU builds. RTX 3070 tests used a separately built CUDA agent.

### 2026-12-30 · RTX 3070 VRAM and automatic reservations

In rootless Podman on Rocky-9 WSL, the old container lacked the WSL driver tool on PATH. The host reported 1,288 MiB, the absolute path inside the container reported 1,312 MiB and the old worker reported 4,378 MiB. After the fix, absolute host-to-worker differences ranged from 0 to 158 MiB across [seven samples](docs/measurements/2026-12-30-rtx3070-vram.csv). The worker samples every 5 s and the agent every 3 s. The independent readings are asynchronous.

- With 1,075 MiB on the host, 1,064 MiB from the worker driver probe and 4,627 MiB from the runtime, a 36-layer GPU request returned HTTP 503. Both RAM and VRAM reservations remained zero.
- After verifying idleness, we paused beta.5. Qwen3-8B Q4_K_M ran with a 4,600 MiB agent RAM ceiling to prevent CPU-only placement, 384 MiB GPU headroom, 512 MiB overhead per device, context 1024 and `gpu_layers=0`. Driver and runtime readings of 2,661 and 7,098 MiB yielded a 2,277 MiB GPU budget. The scheduler reserved 3,658 MiB for 26 CPU layers and 2,209 MiB for 10 CUDA0 layers plus output.
- llama.cpp b13728 loaded in 16.764 s. The first request took 2.784 s for 22 input and 5 output tokens, returning HTTP 200 and `KIKI OK`. After loading, host, worker and runtime readings were 1,007, 1,008 and 4,045 MiB. DELETE returned 204 with zero remaining reservations. One run per scenario.
- We restored beta.5 with 30 CPU and 6 GPU layers and verified the same answer. WSL stayed running. Chrome showed the worker readings and a GPU budget of 893 MiB with 194 MiB reserved for stories15M on the new build. Go package tests, vet, targeted race checks and JS syntax checks passed.

The selected agent fetches missing GGUF files from the gateway over the enrolled TLS session. Operators can also prefetch the file to a specific standby from the Models page. Co-located workers use their agent-managed loopback RPC endpoints.

### 2026-12-30 · RTX 3070 recovery comparison

Seconds from issuing SIGKILL to a new ready generation and to its first complete reply. Percentages compare complete reply times. [Measurements](docs/measurements/2026-12-30-qwen3-8b-cuda-recovery.csv)

| Failure | beta.5 ready | beta.6 ready | beta.5 reply | beta.6 reply | Reduction |
|---|---:|---:|---:|---:|---:|
| CUDA worker | 39.161 | 16.857 | 41.947 | 19.897 | 52.6% |
| llama-server | 31.640 | 8.028 | 35.010 | 10.758 | 69.3% |

The two isolated rootless Podman deployments used one Rocky-9 WSL host, Ryzen 7 5800X, RTX 3070 8 GB, llama.cpp b13728-3aac6b710 and Qwen3-8B Q4_K_M. Each run used 30 CPU layers, 6 CUDA layers plus output, context 1024 and 512 MiB overhead per device. After a successful request, we killed the idle CUDA worker and then the recovered idle llama-server in separate trials. Polling every 0.5 s required both ready status and an increased recovery count. The next non-streaming request used `Reply only KIKI OK /no_think`, temperature 0 and a 12-token cap. All four returned HTTP 200 and `KIKI OK` (22 input, 5 output tokens).

beta.5 mounted the GGUF read-only. A setup attempt without this mount failed before readiness and was excluded. beta.6 prefetched 5,027,783,488 bytes in 33.079 s before launch. Both recoveries reused the verified cache, used two loopback RPC endpoints and skipped warmup. The output layer accounts for the seventh CUDA share in `30,7`. During worker recovery the exact split briefly waited for capacity.

One run per case, beta.6 first. The host load and free VRAM varied. GPU memory reported by the worker differed from host nvidia-smi samples. The CSV uses nvidia-smi immediately before each fault. This comparison covers all version changes together. It does not isolate warmup or test in-flight continuity or physical LAN failover. The original beta.5 service was idle before each pause and restored with the same split and a successful completion. WSL stayed running.

### 2026-12-30 · Qwen3-8B prefetch and CPU recovery

A separate Podman gateway and one CPU agent on Rocky-9 WSL ran Qwen3-8B Q4_K_M (5,027,783,488 bytes) with b13728 and context 1024. No model was running on the test gateway during prefetch. The first API call took 61.462 s and the repeat took 8.770 s, including source hashing. Agent preparation took 52.491 s and 0.150 ms respectively. Independent sha256sum checks matched `d98cdcbd03e17ce47681435b5150e34c1417f50b5c0019dd560e4882c5745785` on both sides.

Loading all 36 layers on CPU took 29.177 s. The first request returned HTTP 200 and `KIKI OK` in 3.491 s. After SIGKILL of the idle llama-server, the same agent was ready at 42 s and completed the next reply at 62 s, including 19.684 s for inference. The agent reused the cached file in 4.864 ms. One trial each, 22 input and 5 output tokens, including polling during recovery. Low available RAM briefly delayed reservation. The existing GPU workload stayed online during this CPU trial. These CPU observations do not establish a CUDA speedup or physical LAN failover time.

Full Go tests, vet for cmd and internal packages, targeted race tests for prefetch, cache and protocol, JS syntax checks and HTTP 401 for unauthenticated prefetch passed.

### stories15M · CPU failover

Rocky-9 WSL, one physical host, two rootless Podman CPU agents, llama.cpp b9400, stories15M (98,357,920 bytes). Neither agent mounted the gateway model directory. Stopping pod-cpu moved the coordinator to backup and yielded a completed guest HTTPS response in 2 s. Killing llama-server on backup yielded a completed response in 3 s. Single runs with polling. Cold copy on backup took 640.7 ms. Warm cache preparation took 0.260 ms, excluding server load and generation. Independent sha256sum matched the source on both volumes. Go tests, vet and targeted race tests passed. Not a GPU performance comparison or a physical LAN test.

## v0.20.0-beta.5 · Worker-hosted coordinator (local build)

Compose places llama-server on an enrolled agent. The gateway selects the eligible allocated host with the largest combined layer count, breaking ties by host ID. The Models view shows coordinator_host. Each eligible node needs the same GGUF in /models. The agent verifies SHA-256 before launching.

Rocky-9 WSL rootless Podman, one physical Ryzen 7 5800X host. Qwen3-8B Q4_K_M, 1024 context, CUDA RPC runtime b13728 (3aac6b710). CPU 30 layers (4142 MiB reserved), RTX 3070 CUDA0 six layers plus output (1725 MiB reserved). Coordinator pod-3070. 22 input / 5 output tokens, KIKI OK, HTTP 200 in 3.228 s, 4.09 generated tokens/s. The GPU worker restarted in 3 s. After SIGKILL, time through the next completed HTTP 200 including polling was 69 s for the CUDA worker and 263 s for llama-server, one trial each. The latter request itself took 87.94 s. WSL commands intermittently timed out (0x8007274c). WSL was not restarted. Go tests, vet and JS syntax checks passed. No separate physical host or LAN throughput test.

After recreating the three beta.5 containers with their persistent volumes, the model restored and guest /ask returned HTTP 200 with KIKI OK. The UI bundle includes the coordinator host field.

## v0.20.0-beta.4 · Coordinator split

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

Public image test on Rocky-9 WSL. All four anonymous pulls matched the signed digests and attached SPDX inventories matched their attestations. Fresh deployment ran stories15M via TLS RPC on six CPU layers plus output (194 MiB). After separate SIGKILLs, the first successful HTTPS inference was observed after 4 s for Coordinator, 6 s for Agent, 7 s for Gateway and 4 s for Demo. One trial each, including polling. Both releases have 15 assets. Windows and Linux archive signatures were verified with OpenSSL. No WSL restart.

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989687) · [Linux + Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989556)

### Earlier local build

The container gateway runs without llama.cpp or a GPU. A separate coordinator owns llama-server. All model layers and output use RPC workers. Native mode still supports a local runtime.

Rocky-9 WSL rootless Podman, four containers. stories15M ran six layers plus output on a separate CPU worker, reserving 194 MiB. One POST with zero workers, then Agent startup after 4 seconds, returned 200 in 10.218 s. Guest HTTPS inference returned 200. SIGKILL to next successful inference including polling took 5 s for Coordinator, 9 s for Agent and 6 s for Gateway. Both UI roots returned 200. Go tests, relay round trip and vet passed. Quadlet dry run generated nine units. No WSL restart, separate physical host or GPU test.

## v0.20.0-beta.3 · Published containers

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3)

Public linux/amd64 images for gateway, agent and demo. Verified anonymous Podman pulls against all three signed digests and ran HTTPS inference from a clean deployment. Syft SPDX inventories contain 117, 119 and 3 entries respectively. Both releases include 14 files with binary signatures, SBOMs and verification records.

[Docker Compose / Cosign](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429490456) · [Linux / Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429052773)

Rocky-9 WSL rootless Podman 5.8.2 and podman-compose 1.5.0. Built all three images. stories15M used six CPU layers and a 194 MiB reservation via TLS RPC. Guest HTTPS returned 200 before and after SIGKILL of the agent (8 s) and gateway (5 s), measured to successful polling, including startup and polling delay. Separate clean installation on alternate host ports reproduced a transient 503 on model creation and succeeded on automatic retry. Linux Go suite passed. Quadlet dry-run generated six units. No WSL restart.

## 2026-12-29 · P0 load and guest isolation (working tree)

Windows Ryzen 7 5800X. New local ZIP passed the default 90-second smoke test (32 input, 8 output tokens). The published beta.2 binaries are unchanged. Baseline 40/40 requests at concurrency 6. Started 12 CPU busy loops for the first 45 seconds of two simultaneous runs, 16 output tokens maximum per request. Durations include the tail after synthetic load ended.

| CPU model | Concurrency | HTTP 200 | Duration | Median / p95 | Worker samples |
|---|---:|---:|---:|---:|---:|
| Qwen3-8B Q4_K_M, TLS | 2 | 6/6 | 57.90 s | 18.66 / 23.93 s | 114 |
| stories15M | 8 | 600/600 | 70.87 s | 0.44 / 3.04 s | 140 |

No 503, worker identity change or failed poll. These are gateway requests, bypassing guest quotas. Guest test separately returned two 200 and four 429 for six simultaneous requests. Management and raw inference paths returned 404. HTTPS tests returned 401 for missing and incorrect credentials and 400 for model override with valid credentials. Go suite passed. No external traffic or GPU offload tested.

## v0.20.0-beta.2 · Public prerelease and local demo

- [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.2) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.2) · [CI](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52307227176). Linux and Podman smoke tests passed. Linux TLS inference returned eight tokens both before and after automatic certificate renewal.
- Windows loopback demo on port 25882 with two TLS workers (CPU and RTX 3070 Vulkan). Qwen3-8B Q4_K_M returned `KIKI OK.` (23 input, 6 output tokens). All 36 layers ran on CPU due to limited free VRAM. This run does not measure GPU or LAN performance.
- Under contention the initial 90-second startup limit and short worker TTL caused failures. Startup now scales with model size. This demo uses two CPU threads and a 60-second TTL. Telemetry can still lag.
- All ten assets from each public release matched the local SHA-256 hashes. The first Windows ZIP inference check hit its 90-second client timeout. A longer timeout alone yielded HTTP 503. A fresh installation with a two-thread CPU policy passed within the original limit (32 input and 8 output tokens).

## beta.2 · Automatic certificate validation

Windows passed `python scripts/test_secure_rpc.py bin/beta2 bin/beta-ci.gguf --ui --auto` without passing the agent an endpoint, host ID, CA file or identity path. With a 60-second test lifetime, expiry advanced from 12:57:52 UTC to 12:58:34 UTC after 42 seconds. The leaf fingerprint changed and the CA stayed the same. Six-layer stories15M CPU RPC produced 32→8 and 33→8 tokens before and after renewal. Chrome verified issuance mode, expiry, renewal schedule, icon loading, grant creation and revocation using a verified server key in a temporary profile. Manual PEM also passed Chrome and 32→8 token inference. Go tests and vet passed. Separate physical hosts remain untested.

## v0.20.0-beta.2 · Local validation

Ran `scripts/test_secure_rpc.py bin/beta2 bin/beta-ci.gguf --ui` on one Windows PC with a temporary certificate and llama.cpp b9400. All six stories15M.gguf layers ran on beta2-cpu with one active TLS 1.3 RPC stream, 32 input and 8 output tokens. Revoking before unload removed the node and worker. Chrome verified TLS status, issuance, revocation and secret clearing. Go tests, vet and JS syntax checks passed. Tests covered expiry, replay, HTTP and cross-host rejection and persistent revocation after reopening the store. Built Windows ZIP and Linux amd64 TAR.GZ packages and verified checksums. A fresh Windows ZIP passed the legacy HTTP local smoke test with 32 input and 8 output tokens. Linux execution, separate physical hosts, GPUs and Podman were outside this run.

## 2026-12-28 · Beta P0 verification complete

[GitHub Actions #52228412789](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52228412789) (d2888a8) passed Go tests and vet, JS checks, both builds and fresh CPU inference on Ubuntu 24.04 and in an offline Podman python:3.12-trixie container. The CI Windows ZIP passed locally. All three checked UI version, anonymous admin HTTP 401, worker registration, stories15M.gguf inference (32 prompt and 8 completion tokens, b9400-c8914ad4f) and unloading. Rocky-9 WSL timed out and was left running. GPU and host reboot tests were outside this run.

## v0.20.0-beta.1 · Local beta validation

`go test -count=1 ./...`, `go vet ./...` and `node --check` for the UI passed. `scripts/smoke_beta.py` unpacked the Windows ZIP into fresh storage and verified automatic b9400 download, HTTP 401 for anonymous administration, CPU worker registration and the UI version. stories15M.gguf produced 8 tokens from 32 prompt tokens (`b9400-c8914ad4f`), then the test unloaded the model.

Verified SHA-256 for both packages and release.json. All four Linux binaries were executable x86-64 ELF files. Rocky-9 WSL timed out (`0x8007274c`), leaving Linux and Podman execution unverified. No WSL restart, remote CI run or public publication.

[Overview](README.en.md) · [Architecture](ARCHITECTURE.en.md) · [Progress](PROGRESS.en.md) · [Roadmap](TODO.en.md) · [Releases](RELEASES.en.md)

This English edition follows the experiments from early feasibility work to the full six-hour recovery test. The linked files preserve original measurements and screenshots. Dates refer to local test sessions. A loopback result describes one physical machine even when several workers appear in the console.

## How the goal evolved

The original aim was to put a gateway in front of spare GPUs at home or in the office. The capacity test became more specific. One model must run across devices when no individual card has enough VRAM. Serving independent copies addresses throughput and availability separately.

## Feasibility review

Selected GGUF and llama.cpp RPC for the first experiment. Layer placement can distribute weights and KV, subject to per-device limits, runtime compatibility and transfer costs. Reviewed the placement code and published cluster experiments. External results are background evidence only.

[github.com · v1.2.0](https://github.com/ggml-org/llama.cpp/releases/tag/v1.2.0) · [github.com · arg.cpp#L1194-L1213](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/common/arg.cpp#L1194-L1213) · [github.com · llama-model.cpp#L1920-L1979](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/src/llama-model.cpp#L1920-L1979) · [github.com · llama-kv-cache.cpp](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/src/llama-kv-cache.cpp) · [github.com · cluster-benchmarks.mdx](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx) · [github.com · netferencer](https://github.com/mpesce/netferencer) · [feasibility.ko.md](docs/feasibility.ko.md) · [ARCHITECTURE.en.md](ARCHITECTURE.en.md) · [TODO.en.md](TODO.en.md)

## 2026-12-17 · P0-1 hardware inventory

Host A ran Windows 11 Pro x64 build 26300 on a Ryzen 7 5800X (8 cores, 16 threads). The OS reported 127.91 GiB RAM with 40.32 GiB free. The RTX 3070 had 8,192 MiB, NVIDIA driver 621.40, compute capability 8.6 and Vulkan 1.4.357. The installed build exposed Vulkan0. Free disk space was 74.0 GiB on C, 100.2 on D and 24.0 on E. Wi-Fi reported a 2.4 Gbit/s link. The 2.5GbE adapter was disconnected. Host B was described as an older CPU-only Xeon. Its precise model, memory and network were unavailable.

Two 20-sample GPU observations showed 97–100% and 96–100% utilization. Free VRAM ranged from 1,294 to 1,459 MiB and from 1,411 to 1,495 MiB. Median free memory was 1,422 and 1,488 MiB respectively. These were busy readings. The loopback worker exposed system RAM over RPC v4.0.0.

[gpu-a.csv](docs/measurements/2026-12-17-gpu-a.csv) · [github.com · b9354](https://github.com/ggml-org/llama.cpp/releases/tag/b9354) · [huggingface.co · Qwen3-8B-Q4_K_M.gguf](https://huggingface.co/Qwen/Qwen3-8B-GGUF/blob/main/Qwen3-8B-Q4_K_M.gguf) · [huggingface.co · config.json](https://huggingface.co/Qwen/Qwen3-8B/raw/main/config.json) · [feasibility.ko.md](docs/feasibility.ko.md)

## P0-2 · Local baseline

Eight CPU threads processed prompts at 39.48 tokens/s and generated 5.06 tokens/s. Verified native CPU, CPU RPC and partial Vulkan use. With one GPU repeating layer and 35 on CPU, KV buffers occupied 560 MiB on CPU and 16 MiB on the RTX 3070. Later runs below cover the full sweep.

[local-cpu.ko.md](docs/local-cpu.ko.md) · [llama-bench-cpu.json](docs/measurements/2026-12-17-llama-bench-cpu.json)

## Initial gaps

At this point remote device compatibility, actual layer placement across hosts, peak memory, energy use and failure behavior remained open. The subsequent Go and console entries record later progress.

## P1 · Two-host comparison matrix

All physical two-GPU trials remain pending. First verify both devices with a small model. Then test the target independently on A and B and establish why full offload fails. Finally verify distributed repeating layers, output, KV location and complete responses on A+B.

## Experiment record format

For each run save date, host configuration, backend revision, network measurements, GGUF hash, context, KV type, device order, requested and actual placements, RAM and peak VRAM. Record load and first-token times, input/output counts, generation rate, Wh, repetitions, single-device and RAM-assisted controls, errors and log paths. Use synthetic prompts, flag any CPU fallback and remove addresses, credentials and private conversations from shared logs.

## 2026-12-18 · Go gateway and worker

Implemented the gateway, worker, separate management and client tokens, heartbeats, device status, registration expiry and proxying to a configured upstream. Checked local CPU RPC registration, model listing and streamed Qwen3-8B responses. The initial race and vet checks passed.

## Split planning and reservations

The Windows CPU worker reported 27,980 MiB available. A manual Qwen3-8B estimate reserved 6,052 MiB for 36 layers and output. The generated server arguments produced 42 for 17 + 25. A conflicting allocation could not reuse the occupied device. Tested explicit release and cleanup.

## GGUF estimates and managed servers

The 36 repeating layers used 104–117 MiB of weights each. At context 4,096 the estimate added 16 MiB FP16 KV per layer. The planner charged 133 MiB per layer, 487 MiB for output and 512 MiB overhead, totaling 5,787 MiB. Host weights were estimated separately at 334 MiB. Verified startup, SSE inference, shutdown, malformed input handling and cleanup.

## Automatic recovery after worker loss

Killed worker A and recovered Qwen3-8B on B in 60.65 seconds. After losing all workers, bringing A back restored readiness in 53.20 seconds. Both recovered runs answered 42. Requests during unavailable periods returned 503.

[model-recovery-20261218-164822.json](docs/measurements/model-recovery-20261218-164822.json) · [test_model_recovery.py](scripts/test_model_recovery.py)

## Faster failure detection and interrupted streams

Changed the heartbeat interval from five to two seconds and expiry from 30 to eight seconds. Added faster exit detection and independent telemetry. A-to-B recovery fell to 16.45 seconds and recovery after total loss to 14.09 seconds.

Killed the RPC child after three output tokens. The stream ended with EOF after 0.45 seconds without a completion marker. Recovery on B took 13.50 seconds. The next answer was 42. Returning to A took 12.03 seconds. This single-copy test predates replica continuation.

[model-fast-recovery-20261218-174340.json](docs/measurements/model-fast-recovery-20261218-174340.json) · [model-stream-recovery-20261218-174238.json](docs/measurements/model-stream-recovery-20261218-174238.json) · [test_model_recovery.py](scripts/test_model_recovery.py)

## Model downloads and disk cache

Downloaded a 19,077,344-byte stories15M GGUF in 3.03 seconds and checked the publisher hash. Tested invalid hashes, size and quota failures, cache protection during inference and cleanup after shutdown. The first sandboxed request failed. The authorized network retry succeeded and the temporary artifact was removed.

[huggingface.co · stories15M-q4_0.gguf](https://huggingface.co/ggml-org/tiny-llamas/blob/main/stories15M-q4_0.gguf) · [model-cache-recovery-20261218-200848.json](docs/measurements/model-cache-recovery-20261218-200848.json) · [test_model_cache.py](scripts/test_model_cache.py)

## Private authentication and resumable downloads

Tested bearer authentication against a mock protected repository and credential removal on redirects. A local mirror supplied the first MiB of a public GGUF, then the Hugging Face CDN served the remaining range. The public artifact measured 19,077,344 bytes with a recorded download time of 4.05 seconds. A live private-repository token was unavailable.

[huggingface.co · security-tokens](https://huggingface.co/docs/hub/security-tokens) · [model-resume-local-20261219-120940.json](docs/measurements/model-resume-local-20261219-120940.json) · [model-resume-public-20261219-121129.json](docs/measurements/model-resume-public-20261219-121129.json) · [model-resume-final-20261219-121331.json](docs/measurements/model-resume-final-20261219-121331.json) · [test_model_cache.py](scripts/test_model_cache.py)

## Embedded management console

Added authenticated worker, model, cache and recovery views with two-second polling. In Chrome, downloaded a public model, verified it, started it and confirmed the cache pin. Terminating the CPU worker tree caused a resource wait. Starting a replacement produced one recovery. Stopping the model released the pin. Deletion, pruning to zero and logout passed.

## Streaming chat and worker interruption

The tiny test model finished before fault injection. Repeated with Qwen3-8B Q4_K_M, context 4,096 and a 512-token limit. Killed the worker after visible output. Chrome retained the partial reply and showed an interruption and resource wait. Incomplete turns were excluded from later context. Normal chat, idle recovery and logout passed on rerun.

## Saved chat sessions

Tested creation, selection, rename, deletion and restoration after killing and restarting the gateway. The first run timed out during generation. An early follow-up submission also timed out. Waiting for the send control to become available fixed the test. Confirmed a real follow-up with previous context.

## Restoring models with late workers

Restarted the gateway with saved model intent and delayed worker registration by five seconds. While waiting, the API returned 503. The model recovered and Qwen3-8B recalled the saved code. The cached stories15M run took 9.94 seconds including the delay. It received prior messages but did not repeat the code reliably. The cache pin stayed in place until explicit stop. Stopped models stayed stopped on restart.

Windows tests, Chrome integration and Linux amd64 cross-build passed. A WSL timeout and missing Windows cgo compiler prevented the race run in this round.

## Independent model runtimes

Ran stories15M and Qwen3-8B together. Losing the stories15M worker put that model into waiting with 503 responses while Qwen continued. A replacement restored the small model once. Qwen recorded no recovery. Checked independent reservations, ports, routing and chat state.

## Load balancing and failover

Two local CPU RPC workers hosted stories15M copies. Four ordinary requests split evenly. Two streams completed. Stopping one worker left the other available. The single-model persistence regression recovered in 9.97 seconds including an intentional five-second delay. Midstream termination was tested separately below.

## Midstream replica switch

With two Qwen3-8B copies, temperature zero, seed 42 and 64 output tokens, captured a baseline. Terminated replica 2 after four visible characters. Replica 1 produced a final 116-character answer identical to the baseline. Chrome showed the switch and saved one turn without duplicate output.

## Separate management pages

Split the management views and verified concurrent stories15M and Qwen3-8B execution in Chrome. Checked public download integrity, Korean chat and persistence on the same PC.

## 2026-12-22 · Cluster topology

Replica 1 occupied 5,499 MiB on cpu-a. Replica 2 split layers 0–18 on cpu-c (2,887 MiB) and the remaining layers and output on cpu-b (3,124 MiB). Around ten seconds after failure, replica 1 answered while replica 2 waited. The test script restarted cpu-b after about 13.2 seconds. By 37.5 seconds both were ready after three attempts and one recovery. A 6,000 MiB shared budget rejected the plan and 9,000 MiB allowed it.

## Service endpoint and supervised recovery

The controller displayed a shared endpoint and replica assignments. After a worker failure the supervisor restored the process. Events recorded loss at 03:17:06 UTC and recovery at 03:17:19. The 13-second interval includes observation delay. Checked inference during recovery and event persistence across reconnects.

## Controller-directed deployment

Deployed full Qwen3-8B copies to three workers. Each worker owned a llama-server child and reserved 5,499 MiB. The first replica appeared after roughly 28 seconds and all three after 97 seconds. Initial startup failures on cpu-b and cpu-c cleared on retry. Their cause remains unresolved. Verified reuse, rejection of truncated, oversized or corrupt files and reservation release.

## Worker disk budgets

Each deployment used 5,027,783,488 bytes against a 20 GiB limit. All three shared C, initially reporting 5,909,880,832 free bytes. At about 516 MiB free the console showed one active model per worker and disabled cleanup. Live limit and deletion tests could not proceed after an approval timeout. Temporary-directory tests covered active pins, transfer locks, persisted limits and safe rejection under low free space.

## 2026-12-23 · Layer display

The console distinguished Qwen3-8B on CPU (layers 0–35 plus output, 5,499 MiB) from stories15M on RTX 3070 Vulkan0 (layers 0–5 plus output, 278 MiB). Checked device colors against allocations.

## CPU versus an 18/18 split

On port 18780, used Q4_K_M, context 2,048, 512 MiB headroom, 35 input and 64 generated tokens, temperature zero, seed 42 and prompt caching disabled. CPU warm-up took 13.052 seconds. Runs generated 5.587, 5.186 and 4.944 tokens/s. Median request time was 13.867 seconds.

With 18 CPU layers and 18 GPU layers plus output, warm-up took 7.616 seconds. Rates were 10.070, 9.648 and 9.927 tokens/s. Median request time was 7.172 seconds. These readings belong to a separate session from the sweep below.

## GPU layer sweep

Used one warm-up and three measured requests per setting in each of two rounds. The Ryzen 7 5800X and RTX 3070 shared one host. Context was 2,048 with FP16 KV and one active request. GPU configurations placed output on the GPU. Both rounds favored 36 GPU layers. The difference between rounds shows why the recommendation must retain measurement context.

**Repeat run shown in the console**

| CPU / GPU layers | Run 1 | Run 2 | Run 3 | Median tokens/s | Median seconds | Relative to CPU |
|---|---:|---:|---:|---:|---:|---:|
| 36 / 0 | 3.34 | 2.34 | 2.24 | 2.34 | 29.475 | 1.00× |
| 27 / 9 | 5.28 | 6.35 | 5.85 | 5.85 | 12.104 | 2.50× |
| 18 / 18 | 8.94 | 9.24 | 7.56 | 8.94 | 8.037 | 3.82× |
| 9 / 27 | 16.68 | 17.74 | 14.04 | 16.68 | 4.247 | 7.12× |
| 0 / 36 | 38.05 | 40.14 | 37.40 | 38.05 | 1.789 | 16.25× |

**First run**

| CPU / GPU layers | Run 1 | Run 2 | Run 3 | Median tokens/s | Median seconds | Relative to CPU |
|---|---:|---:|---:|---:|---:|---:|
| 36 / 0 | 6.61 | 6.84 | 6.63 | 6.63 | 10.747 | 1.00× |
| 27 / 9 | 5.96 | 6.06 | 6.11 | 6.06 | 11.788 | 0.91× |
| 18 / 18 | 8.71 | 7.08 | 3.63 | 7.08 | 9.751 | 1.07× |
| 9 / 27 | 10.16 | 4.22 | 10.33 | 10.16 | 6.895 | 1.53× |
| 0 / 36 | 63.03 | 62.05 | 63.43 | 63.03 | 1.098 | 9.51× |

[qwen3-8b-final.json](docs/measurements/2026-12-23-qwen3-8b-final.json) · [qwen3-8b-first.json](docs/measurements/2026-12-23-qwen3-8b-first.json)

## 2026-12-24 · Automatic placement

At 157 MiB free VRAM, the 9, 18, 27 and 36 GPU-layer configurations needed 2,124, 3,249, 4,374 and 5,499 MiB. The planner selected 36 CPU layers and output, reserving 5,499 MiB of 66,653 MiB available. The runtime reported 37 slots on RPC0. A 32-input, three-output request answered 42 in 1.933 seconds.

[auto-placement.json](docs/measurements/2026-12-24-auto-placement.json)

## Live CPU → GPU → CPU relocation

With 6,172 MiB free GPU memory, a candidate for 36 GPU layers was selected while a CPU stream was active. The gateway waited until the 162-token stream completed at 09:23:08 KST. GPU readiness followed at 09:23:24. A queued request returned 42 after 18.024 seconds. Raising the headroom target to 8,192 MiB triggered CPU restoration by 09:24:00.

[layer-moves.json](docs/measurements/2026-12-24-layer-moves.json)

## Rolling transition with a temporary replica

The CPU stream began at 09:38:42. GPU preparation began at 09:38:50. A waiting request returned 42 in 27.873 seconds. A new request returned 73 in 0.230 seconds while the original CPU stream continued. It finished with 322 tokens and the completion marker before its reservation was released. The reverse transition ended at 09:40:24. A CPU request returned 63 and one allocation remained. Chrome retained ten events after refresh.

[rolling-events.json](docs/measurements/2026-12-24-rolling-events.json) · [rolling-requests.json](docs/measurements/2026-12-24-rolling-requests.json)

## Concurrent inference and elastic replicas

Three CPU workers shared one PC with 8,192 MiB budgets. Sent 12 ordinary and four streamed requests. The first run completed 15/16 with one 503. The repeat completed 16/16. Both peaked at 15 waiting. Total durations were 70.646 and 83.319 seconds, throughput 0.212 and 0.192 requests/s and average latency 29.67 and 34.59 seconds. The second run distributed 10, four and two requests across workers. The longer run motivated measuring shared-device costs.

[queue.json](docs/measurements/2026-12-24-queue.json) · [queue-final.json](docs/measurements/2026-12-24-queue-final.json)

## Detecting harmful scale-out

On port 19380 all three CPU workers mapped to the same physical CPU. All 16 requests succeeded in 59.400 seconds. Overall throughput was 0.269 requests/s. Four-sample windows showed a drop from 0.299 to 0.257 requests/s and a service P95 increase from 3.64 to 7.20 seconds. Queue-inclusive P95 rose from 13.40 to 50.14 seconds. The controller rolled back the extra copy.

[adaptive.json](docs/measurements/2026-12-24-adaptive.json) · [eta.json](docs/measurements/2026-12-24-eta.json)

## Persistent performance profiles

Tested Qwen3-8B on port 19480 with four ordinary and four streamed requests per stage. Of 24 requests, 23 had predictions. Overall mean absolute error fell from 1.333 to 0.349 seconds. Before restart the two estimates had MAE 1.867 and 0.141 seconds. After restart they measured 1.150 and 0.216. With mixed lengths they measured 1.048 and 0.664. The restored profile retained eight samples, 256 input tokens and 24 output tokens.

[test_profiles.mjs](scripts/test_profiles.mjs) · [profiles-before.json](docs/measurements/2026-12-24-profiles-before.json) · [profiles-after.json](docs/measurements/2026-12-24-profiles-after.json) · [profiles-mixed.json](docs/measurements/2026-12-24-profiles-mixed.json)

## 2026-12-25 · Link measurements and splitting

Three local CPU workers had 3,300 MiB each, below the 5,499 MiB standalone requirement. Batched 24 probes to avoid Windows rounding individual RTTs to zero. Compared six directions. The selected cpu-2 → cpu-3 link measured 0.255575 ms and 357.04 MiB/s, giving an estimated 0.29934 ms per token for a 16 KiB boundary. With 18 layers each, reservations were 2,762 and 3,249 MiB. A 31-input, three-output request returned 42 in 1.915 seconds. This was loopback.

[links.json](docs/measurements/2026-12-25-links.json) · [network-run.json](docs/measurements/2026-12-25-network-run.json)

## 2026-12-26 · KIKI OS draft and LAN preflight

The local RTX 3070 reported 308 MiB free of 8,192. The proposed 18-layer GPU allocation needed 3,249 MiB, leaving a shortfall of 2,941 MiB. CPU layers required 2,762 MiB. There was no reachable Xeon endpoint. The draft illustrated a plan only.

[kikios.png](docs/measurements/2026-12-26-kikios.png)

## Live operations UI

Replaced the prototype and example cluster with live APIs. On port 19880 cpu-02 hosted layers 0–17 and cpu-01 hosted layers 18–35 plus output. The RTX 3070 provided telemetry only. Chrome returned 42 before restart and again on the restored chat. The 0.03 requests/s display represented a single request in a 30-second window.

[gateway.png](docs/measurements/2026-12-26-gateway.png) · [gateway-mobile.png](docs/measurements/2026-12-26-gateway-mobile.png)

## Chrome regression suite

Checked download, verification, deletion, a bad hash returning 422 and resource release. Qwen restart with late worker registration took 39.98 seconds. A separate supervised test observed recovery in 5.915 seconds and confirmed subsequent streaming. Fixed tests that relied on replica order, mistook an empty message for readiness or expected immediate rejection instead of queueing.

In an isolated rerun 20/20 requests completed with 15 waiting at peak. Throughput fell from 7.303 to 4.486 requests/s and service P95 rose from 0.17 to 0.46 seconds. The gateway returned to one replica due to regression. Idle scale-in was tested separately.

## 2026-12-27 · Persistent scale-out decisions

Two CPU workers ran stories15M at context 1,024 with one to two replicas. The first 20 requests succeeded. Four-sample throughput fell from 2.513 to 1.124 requests/s and service P95 rose from 774 to 1,520 ms. The controller returned to one replica and saved the comparison. After restart a second workload verified suppression on the same physical device.

[scale-learn.json](docs/measurements/2026-12-27-scale-learn.json) · [scale-restart.json](docs/measurements/2026-12-27-scale-restart.json) · [scale.png](docs/measurements/2026-12-27-scale.png)

## Adaptive holds and manual controls

Four rounds of 20 requests used port 20080. The first regression reduced throughput from 7.119 to 6.007 requests/s and triggered two hours. The next comparisons fell from 6.899 to 3.510 and from 6.883 to 4.710. Repeated severe regressions gave 12-hour and 24-hour holds. Tested the browser controls and persisted decisions.

[hold-learn.json](docs/measurements/2026-12-27-hold-learn.json) · [hold-retest.json](docs/measurements/2026-12-27-hold-retest.json) · [hold-release.json](docs/measurements/2026-12-27-hold-release.json) · [hold-restart.json](docs/measurements/2026-12-27-hold-restart.json) · [hold-retest.png](docs/measurements/2026-12-27-hold-retest.png) · [hold-release.png](docs/measurements/2026-12-27-hold-release.png) · [hold-view.png](docs/measurements/2026-12-27-hold-view.png)

## Immediate synthetic workload

The browser retest measured 5.348 → 3.565 requests/s and service P95 359 → 774 ms. The fourth regression extended the hold from 24 to 48 hours. The API rerun measured 8.589 → 5.500 and 161 → 480 ms. The fifth regression stayed at the 48-hour cap.

[probe-result.json](docs/measurements/2026-12-27-probe-result.json) · [probe-repeat.json](docs/measurements/2026-12-27-probe-repeat.json) · [probe-retest.png](docs/measurements/2026-12-27-probe-retest.png)

## Automatic retest on expiry

Copied a previous hold to an isolated test on port 20280 and shifted both timestamps to preserve the 48-hour duration and set expiry to about 45 seconds ahead. A real request interrupted the final trial’s first measurement. After another idle period of 20.158 seconds the gateway measured eight requests per configuration. Throughput fell from 4.127 to 1.376 requests/s. Service P95 rose from 451 to 2,170 ms. The hold extended to 48 hours and the trial replica was returned.

[idle.json](docs/measurements/2026-12-27-idle.json) · [idle-final.json](docs/measurements/2026-12-27-idle-final.json) · [idle-schedule.png](docs/measurements/2026-12-27-idle-schedule.png) · [idle-running.png](docs/measurements/2026-12-27-idle-running.png) · [idle-result.png](docs/measurements/2026-12-27-idle-result.png)

## CPU contention removed on a copied deadline

On port 20380 two one-thread workers shared logical CPU 4. Service P95 rose 68.5% with only 1.9% more throughput. A two-hour hold began at 10:45:58 KST. Moved worker 2 to logical CPU 12 and advanced only the expiry in a state copy. At 10:47:16 the idle probe began. After three warm-ups and eight samples per configuration, throughput improved from 2.491 to 6.147 requests/s. The hold cleared at 10:47:22.

The second ordinary workload increased throughput from 2.292 to 3.269 requests/s. Service P95 rose from 455 to 489 ms and queue-inclusive P95 from 455 to 2,569 ms. The workers served 17 and 11 requests. Both 28-request stages passed. Idle scale-in followed at 10:48:14.

[cycle-degrade.json](docs/measurements/2026-12-27-cycle-degrade.json) · [cycle-recover.json](docs/measurements/2026-12-27-cycle-recover.json) · [cycle-burst.json](docs/measurements/2026-12-27-cycle-burst.json) · [cycle-idle.json](docs/measurements/2026-12-27-cycle-idle.json) · [cycle-schedule.png](docs/measurements/2026-12-27-cycle-schedule.png) · [cycle-running.png](docs/measurements/2026-12-27-cycle-running.png) · [cycle-result.png](docs/measurements/2026-12-27-cycle-result.png) · [cycle-burst.png](docs/measurements/2026-12-27-cycle-burst.png)

## Qwen3-8B with the full six-hour hold

On port 20480 two four-thread CPU workers shared the same logical CPUs. Used context 2,048, four sequential requests followed by 16 concurrent requests and eight output tokens. Ten completed and ten hit HTTP 429. The all-success assertion failed. Throughput fell from 0.1206 to 0.0585 requests/s and service P95 rose from 8.90 to 40.02 seconds. The gateway removed the extra replica at 11:04:58 KST. Only worker 2 moved to a separate CPU set. No clock, state or deadline changes were made.

At 17:04:58 the automatic idle retest began. It loaded the trial at 17:05:45 and measured the pair at 17:05:58. Eight 14-token requests per configuration showed 0.196 → 0.293 requests/s and service P95 5.28 → 7.25 seconds. The 49.3% throughput gain met the release policy despite higher latency. The hold cleared at 17:06:30 and the trial was removed.

Four sequential and ten concurrent requests all succeeded. At 17:07:13 nine requests waited. Two replicas were ready by 17:07:28. The gateway kept both at 17:07:39 after throughput increased from 0.236 to 0.354 requests/s. Requests split 10/4. Scale-in followed at 17:08:03.

Repeating the original four plus sixteen requests gave 20/20 successes, split 13/7. Throughput rose from 0.2383 to 0.3386 requests/s. Service P95 rose from 4.23 to 5.16 seconds and queue-inclusive P95 from 4.23 to 27.06 seconds. At 17:09:49 one replica remained. Overall, 44 completed, ten were rejected and none failed during execution. All 34 after recovery succeeded. External CPU load was uncontrolled, so the change in baseline cannot be attributed solely to CPU affinity.

[qwen-long-degrade.json](docs/measurements/2026-12-27-qwen-long-degrade.json) · [qwen-long-recover.json](docs/measurements/2026-12-27-qwen-long-recover.json) · [qwen-long-burst.json](docs/measurements/2026-12-27-qwen-long-burst.json) · [qwen-long-idle.json](docs/measurements/2026-12-27-qwen-long-idle.json) · [qwen-long-repeat.json](docs/measurements/2026-12-27-qwen-long-repeat.json)

## 2026-12-27 · v0.11.0 Node Agent

Windows amd64, isolated gateway on port 20580, KST. The agent saw a refused connection at 19:10:05. The gateway started at 19:10:06 and registration succeeded automatically at 19:10:10. An unauthenticated inventory read returned HTTP 401.

- At 19:10:15 the agent reported a Ryzen 7 5800X with 16 logical CPUs, 41,969 of 130,977 MiB RAM available and one RTX 3070 with 610 of 8,192 MiB VRAM free. A subsequent nvidia-smi reading showed 611 MiB free.
- Ran the existing recovery-worker.exe as legacy-cpu and loaded stories15M. At 22 seconds after stopping only the agent, the node list was empty, the worker instance was unchanged and chat generated eight tokens. Restarting the agent restored one node at 19:11:47.
- Verified linked worker, host RAM, VRAM and a 534 MiB worker reservation in the browser. GPU testing covered discovery only. Go 1.24 tests, go vet, JavaScript syntax checks and Linux amd64 cross-build passed. Linux runtime and non-NVIDIA hardware remain unverified.

## 2026-12-27 · v0.12.0 managed worker tests

On Windows amd64 with a Ryzen 7 5800X and RTX 3070 Vulkan0, the agent launched CPU and GPU RPC workers on 20683 and 20684 for gateway 20680. Browser checks covered CPU stop/start and GPU exclusion/readmission. Managed mode rejected the manual groups API with 409, so tests used real model launches. Fixed automatic placement subtracting headroom from the configured VRAM ceiling.

[Final measurements](docs/measurements/2026-12-27-agent012.json) show HTTP 503 above the 4,096 MiB RAM and 512 MiB per-GPU budgets. Two stories15M instances reserved 534 MiB RAM and 150 MiB VRAM. Both stop requests returned 409 while reserved. After simultaneous forced worker termination, two new instances registered at 7.74 seconds and both models were ready within 11.64 seconds. Each worker restarted once and each model recovered once. Each generated eight tokens before and after failure. Both reservations returned to zero on model deletion.

Go tests, vet, JavaScript syntax checks and Linux amd64 cross-build passed. Hardware tests covered one Windows host.

## v0.13.0 · Local validation [JSON](docs/measurements/2026-12-27-agent013.json)

Two stories15M.gguf replicas on Windows (Ryzen 5800X and RTX 3070) used one transfer and one 19,077,344-byte file. Deleting it while pinned returned HTTP 409. After killing the agent child, registration took 1.574 s and both replicas were ready in 9.357 s without another transfer. Two 8-token requests succeeded before and two after failure. In-flight streaming continuity was untested.

Restarting both gateway and agent preserved CPU stop, 2 threads, 2,048 MiB and GPU exclusion. The UI restored both workers online and showed 18.2/128 MiB and node-filtered deployment. Rocky 9 Podman covered registration only. Go tests, vet and JS syntax checks passed.

## v0.14.0 · 2026-12-28 Podman validation

On Rocky 9 WSL2 with rootless Podman 5.8.2, stories15M.gguf ran on CPU and RTX 3070 CUDA0 with 32 prompt and 8 completion tokens per request. Mounting only the WSL library directory failed CUDA initialization. Mounting /usr/lib/wsl read-only resolved it. Layers used CUDA0 with Flash Attention on CPU.

- Killing each of the CPU and WSL GPU containers triggered one systemd restart per trial and inference resumed.
- After stopping both services, we started the gateway three seconds before the agent. Both models recovered from cache and generated eight tokens each. After the subsequent container kill both workers were ready with two cumulative recoveries each.
- Both services belonged to the user default.target with Linger=yes. No host reboot was performed.
- A separate Windows CPU and Vulkan0 trial recovered both replicas after agent child termination. Go tests, vet and JS syntax checks passed.

## v0.15.0 · 2026-12-28 · Live RPC split

Agents downloaded ZIP packages from local HTTP repositories. Both tests used stories15M.gguf (six layers), context 1,024 and an eight-token output limit.

| Environment | Runtime | RPC placement | Generated |
|---|---|---|---|
| Native Windows | b9354 | CPU 3 + Vulkan0 3 | 8 tokens |
| Rocky 9 WSL2 Podman | b13728, 3aac6b710 | CPU 3 + CUDA0 3 | 8 tokens |

Separate trials used the same RTX 3070. Linux added ggml-rpc-server and libggml-rpc.so built from the official image's source commit. Recreating the container with the v0.15.0 image restored the saved model and generated eight tokens. The lab gateway was started separately inside the container.

The Windows management API returned HTTP 409 during active inference service, installed b9354-r2, rejected a bad digest without changing state, rolled back to b9354 and generated again after restart. Both revisions used the same upstream build. Go tests, vet, JS and shell syntax checks passed.

## v0.16.0 · 2026-12-28 · Registry trials [JSON](docs/measurements/2026-12-28-registry016.json)

Two independent gateways each served one agent and two workers. Both ran stories15M.gguf with a 1,024-token context and 32 prompt tokens.

| Environment | Release sequence | RPC layers | Generated tokens |
|---|---|---|---|
| Native Windows | b9354 → b9354-r2 → b9354 | CPU 3 + Vulkan0 3 | 8 / 8 / 8 |
| Rocky 9 WSL2 Podman | b13728 → b13728-r2 → b13728 | CPU 3 + CUDA0 3 | 8 / 8 / 8 |

Both workers reported the target SHA-256 at each stage. Active models blocked release changes with HTTP 409 in both environments. The r2 packages used the same upstream builds. Dedicated ports resolved a startup conflict. The Podman test waited for gateway readiness. The full Go suite, vet and JS syntax checks passed.

In Chrome, Workers applied b9354-r2 and rolled back to the original release. Compatibility changed from 0/1 during verification to 1/1 with the original digest. CPU and Vulkan0 returned online. Package compatibility and worker readiness refresh separately.

## v0.17.0 · 2026-12-28 · Cross-build trials [JSON](docs/measurements/2026-12-28-rpc017.json)

Native Windows (21781) and Rocky 9 WSL2 Podman (21780) passed both directions between b9354 and b9400. b8200 passed its self-check but failed both directions with b9354 and was blocked.

| Environment | Automatic recovery b9354 | Normal update b9400 | Manual rollback b9354 |
|---|---|---|---|
| Windows CPU 3 + RTX 3070 Vulkan 3 layers | 8 tokens | 8 tokens | 8 tokens |
| Podman CPU RPC 6 layers | 8 tokens | 8 tokens | 8 tokens |

Corrupting a dedicated canary GGUF copy caused early server exit after candidate synchronization. Both environments automatically reverted and generated from the original stories15M.gguf. Healthy transitions passed a one-token canary and a separate 32-input, 8-output request. Observed fingerprints were b9354-9777256c3 and b9400-c8914ad4f.

The first Windows manual rollback failed at directory rename and automatically recovered b9400. After bounded retries were added, five records survived restart and manual rollback succeeded. Podman retained history and inference across container replacement. Go tests, vet and JS syntax checks passed.
