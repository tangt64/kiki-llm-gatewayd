# <img src="cmd/kiki-gatewayd/web/kiki-llm-gateway.svg" width="44" alt=""> KIKI LLM Gateway

[한국어](README.md) · **English**

[Podman quick start](BETA.en.md#build-and-run-with-podman) covers building all five images, connecting an existing llama.cpp server and running a separate managed CPU demo.

### v0.20.0-beta.9 candidate

Dustbox provides Qwen3-8B streaming, queueing, session limits, VRAM reporting, connection history, a desktop chat window, and cross-device chat through a recovery code. Official packages and images are pending the 24-hour run and release verification.

### [Dustbox live demo](https://www.dustbox.kr/project-gateway.html)

An automatic demo session allows status checks and Qwen3-8B chat only. The Windows task `KIKI Gateway Dustbox Boot` is configured to start at boot before sign-in (S4U, limited privileges). It supervises the Gateway and SSH relay. The existing llama.cpp server must be available separately. See [recovery tests](PROGRESS.en.md).

[Automatic TLS setup](BETA.en.md) covers single-token enrollment and the certificate status, expiry and renewal schedule in Workers.

**v0.20.0-beta.2** · [Single-use enrollment and TLS 1.3 setup](https://github.com/tangt64/kiki-llm-gatewayd/blob/v0.20.0-beta.2/BETA.en.md). Issue and revoke grants and inspect encrypted connections in Workers.

Signed Windows and Linux downloads · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8)

**v0.20.0-beta.1** · [Local beta quick start](https://github.com/tangt64/kiki-llm-gatewayd/blob/v0.20.0-beta.1/BETA.en.md) — Windows and Linux x86-64 builds for evaluation. [Download the first public beta](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.1)

[Apache-2.0](LICENSE) · [GitHub Actions](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882271) · [Signing key](beta-public.pem)

SHA-256 (beta-public.pem) `056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709`

KIKI LLM Gateway lets you run a GGUF language model across the CPUs and GPUs you already own. A Go gateway coordinates workers, manages llama.cpp servers, and exposes a single OpenAI-compatible chat endpoint.

**Split a model** when it cannot fit on one device. **Run replicas** when each worker can fit a full copy and you want to serve more requests or recover from failures.

![KIKI LLM Gateway dashboard with live worker and model status](docs/measurements/2026-12-26-gateway.png)

[Quick start](#quick-start) · [Model placement](#model-placement) · [Scaling](#queues-and-autoscaling) · [Test results](#test-results) · [Mobile screenshot](docs/measurements/2026-12-26-gateway-mobile.png)

## v0.20.0-beta.8 · Layer and GPU inspection on a shared Windows server (public beta)

The Qwen3-8B Q4_K_M file has 36 repeating layers. The existing Windows llama.cpp b9354 server used Vulkan on the RTX 3070 and loaded no CUDA module. Its startup log omitted the layer split, so per-device counts and output placement remain unknown. [Setup](BETA.en.md) · [Recovery results](PROGRESS.en.md)

Five signed GHCR images and their SPDX 2.3 SBOMs are available. [Image tags and digests](docs/releases/v0.20.0-beta.8/roles.txt)

## v0.20.0-beta.7 · Shared Windows server and CUDA agent (public beta)

The local UI and API share the existing Windows `Qwen3-8B` server. Podman runs `kiki-agent-cuda` to observe GPU devices and VRAM only. This image contains no llama.cpp or weights and cannot change inference layer placement. [Setup](BETA.en.md) · [Measurements](PROGRESS.en.md)

Five signed Linux amd64 images and their SPDX SBOMs are available. [Image tags and digests](docs/releases/v0.20.0-beta.7/roles.txt)

## v0.20.0-beta.6 · Coordinator replicas and standby prefetch (public beta)

The four GHCR images for Gateway, Coordinator, Agent and Demo are Linux amd64 CPU builds. RTX 3070 tests used a separately built CUDA agent. [Installation and verification](BETA.en.md) · [Image digests](docs/releases/v0.20.0-beta.6/images.txt)

Workers show both NVIDIA driver and llama.cpp free VRAM. Models show the GPU budget and reservation at placement. [RTX 3070 and Qwen3-8B automatic placement](PROGRESS.en.md)

The selected agent fetches missing GGUF files from the gateway over the enrolled TLS session. Operators can also prefetch the file to a specific standby from the Models page. Co-located workers use their agent-managed loopback RPC endpoints.

Prefetch stages the file on disk without starting inference or reserving RAM or VRAM. [Usage](BETA.en.md) · [Qwen3-8B measurements](PROGRESS.en.md)

See the [RTX 3070 recovery comparison](PROGRESS.en.md) for readiness and complete response times on Qwen3-8B.

## v0.20.0-beta.5 · Worker-hosted coordinator (local build)

Compose places llama-server on an enrolled agent. The gateway selects the eligible allocated host with the largest combined layer count, breaking ties by host ID. The Models view shows coordinator_host. Each eligible node needs the same GGUF in /models. The agent verifies SHA-256 before launching.

## v0.20.0-beta.4 · Coordinator split

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

The container gateway runs without llama.cpp or a GPU. A separate coordinator owns llama-server. All model layers and output use RPC workers. Native mode still supports a local runtime.

## v0.20.0-beta.3 · Published containers

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3)

[Container guide](BETA.en.md) · Linux amd64 · Docker Compose / Podman Quadlet

## What works today

Local tests cover Qwen3-8B on a Ryzen 7 5800X, CPU workers sharing one host, and a CPU paired with an RTX 3070. The project still needs validation across a physical LAN, between different GPU vendors, and against a private Hugging Face repository. The console currently uses Korean labels.

> **Experimental RPC backend.** Use an isolated, trusted network and non-sensitive test data. Keep RPC ports off the public internet and shared office networks. See the [llama.cpp RPC warning](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md).

## Quick start

The following example uses Windows PowerShell, Go 1.24 or later, and compatible RPC-enabled builds of `llama-server` and `rpc-server` on your PATH. Place a GGUF file in `D:\models`. Choose a model that fits in available RAM for this first CPU run.

### 1. Build the gateway and worker

Run these commands from the repository root.

```powershell
go build -o bin/kiki-gatewayd.exe ./cmd/kiki-gatewayd
go build -o bin/kiki-worker.exe ./cmd/kiki-worker
go test ./...
```

### 2. Start a local gateway

Generate separate tokens for administration and inference. Keep this terminal open. The worker in the next step inherits the environment from this session.

```powershell
$env:KIKI_WORKER_TOKEN = [guid]::NewGuid().ToString('N')
$env:KIKI_API_TOKEN = [guid]::NewGuid().ToString('N')
New-Item -ItemType Directory -Force -Path D:\models,D:\kiki-cache | Out-Null
Start-Process .\bin\kiki-gatewayd.exe -ArgumentList '-local-ui -listen 127.0.0.1:18780 -model-dir D:\models -cache-dir D:\kiki-cache -model-state-dir D:\kiki-model-state -chat-dir D:\kiki-chat'
```

`-local-ui` allows same-origin browser access on a numeric loopback listener without typing tokens. It trusts local users and processes with administrative access and chat history. Avoid this option on shared computers or behind a proxy or port forward. Omit it and restart to require tokens. Keep the same worker token across terminals and restarts if workers are still running.

### 3. Register a CPU worker

```powershell
Start-Process .\bin\kiki-worker.exe -ArgumentList '-gateway http://127.0.0.1:18780 -id cpu-a -device CPU -rpc 127.0.0.1:50052'
```

Open [Workers](http://127.0.0.1:18780/#/workers) and wait for `cpu-a`. In [Models](http://127.0.0.1:18780/#/models), select the GGUF file, set the model ID to `demo`, allow CPU placement, and start one replica. Once ready, select `demo` in [Chat](http://127.0.0.1:18780/#/chat).

### 4. Send a request

The request uses the model ID you chose in the console. Use the inference token for API calls even when local browser access is enabled.

```powershell
$body = @{
    model = 'demo'
    messages = @(@{role='user'; content='What is 17 + 25?'})
    max_tokens = 64
    stream = $false
} | ConvertTo-Json -Depth 5
$result = Invoke-RestMethod -Method Post -Uri 'http://127.0.0.1:18780/v1/chat/completions' -Headers @{Authorization="Bearer $env:KIKI_API_TOKEN"} -ContentType 'application/json' -Body $body
$result.choices[0].message.content
```

Set `stream` to `true` in a client that supports server-sent events. The gateway routes requests by model ID. Clients keep the same endpoint when replicas change.

## Model placement

With layer splitting, each device stores its assigned weights, KV cache, and working buffers. The main host coordinates RPC calls. The arrows below show computation order for an illustrative split.

```text
Client → KIKI → llama-server
                   │
                   ├─ Worker A   layers 0–17   + local KV cache
                   │             ↓ activations
                   └─ Worker B   layers 18–35  + local KV cache + output
```

The OS still sees separate devices. For example, Qwen3-32B Q4_K_M weights take about 18.40 GiB and a 4,096-token FP16 KV cache adds roughly 1 GiB. A 12 GiB GPU paired with an 8 GiB GPU leaves little room for buffers or uneven layer sizes. Check each device separately. Splitting improves capacity and can add communication latency.

See [llama.cpp multi-GPU placement](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/multi-gpu.md), [third-party cluster experiments](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx), and the [capacity estimates in Korean](docs/feasibility.ko.md).

### Add a second worker

Use a unique worker ID and RPC port. Two CPU workers on one machine share RAM and memory bandwidth.

```powershell
Start-Process .\bin\kiki-worker.exe -ArgumentList '-gateway http://127.0.0.1:18780 -id cpu-b -device CPU -rpc 127.0.0.1:50053'
```

Use `-cpu-quota-mib` to limit each worker's reservation budget and `-rpc-threads` to set CPU RPC threads. A reservation is an accounting limit inside KIKI. Other processes can still consume memory. Use consistent `-host-id` and `-physical-id` values when multiple workers or backends expose the same hardware.

### Benchmark and move layers

- [Layers](http://127.0.0.1:18780/#/layers) shows layer ranges and output placement by device. On a 36-layer Qwen3-8B model, allowing CPU placement and selecting 18 GPU layers places layers 0–17 on the CPU and 18–35 plus output on the GPU.
- [Benchmark](http://127.0.0.1:18780/#/benchmark) compares CPU-only and 9, 18, 27, and 36 GPU layers. Each configuration gets one warm-up and three measured runs. Zero GPU layers means CPU-only in the benchmark and automatic placement in the launch form.
- Automatic placement combines matching measurements with current free memory. Review the [placement decision](docs/measurements/2026-12-24-auto-placement.json) before comparing it with the actual allocation.
- For supported 36-layer single-RPC deployments with saved state, enable CPU placement and automatic GPU layers. After three consistent checks two seconds apart, KIKI prepares a temporary replica on another RPC worker. New requests switch when it is ready. Existing requests finish before the old reservation is returned. This requires enough spare capacity for both copies. See [transition events](docs/measurements/2026-12-24-rolling-events.json).

## Operating the gateway

Use **Ctrl+K** to navigate the console. Status updates every two seconds. Local links here assume the quick-start port. The default gateway port is 8080.

| View | What you can do |
|---|---|
| [Workers](http://127.0.0.1:18780/#/workers) | Check device availability, memory reservations, and worker health. |
| [Models](http://127.0.0.1:18780/#/models) | Start and stop multiple models, inspect allocations, and track recovery attempts. |
| [Cache](http://127.0.0.1:18780/#/cache) | Download GGUF files, resume interrupted transfers, verify SHA-256, and remove unused files. |
| [Topology](http://127.0.0.1:18780/#/topology) | Trace a service through replicas to workers and review failure and recovery events. |
| [Chat](http://127.0.0.1:18780/#/chat) | Stream replies, switch models, and rename, reopen, or delete saved sessions. |
| [Traffic](http://127.0.0.1:18780/#/traffic) | Inspect queues, throughput, latency, routing decisions, and scaling history. |
| [Profiles](http://127.0.0.1:18780/#/profiles) | Compare token processing rates and prediction errors by model and device. |
| [Network](http://127.0.0.1:18780/#/network) | Inspect directional latency, throughput, and estimated transfer costs. |

For private Hugging Face downloads, set `HF_TOKEN` in the gateway environment before startup. KIKI falls back to `HUGGING_FACE_HUB_TOKEN`. Keep access tokens out of URLs and source files.

### Persistence and failover

The first chat message creates a session. The gateway saves complete and interrupted responses under `kiki-chat/` by default. Managed model settings live under `kiki-model-state/`. Override these locations with `-chat-dir` and `-model-state-dir`. An empty value disables the corresponding persistence feature.

On restart, the gateway waits for worker heartbeats, reserves resources again, and relaunches managed models. Use `-supervise` on the worker for local process recovery. A supervisor still needs a running host.

With at least two replicas, a plain-text stream can make one continuation attempt on an idle replica. The replacement regenerates and compares the prefix before forwarding new text. A mismatch or unavailable replica leaves the partial answer visible with an interruption reason. Regenerating the prefix can introduce a pause.

### Deploy a full copy to selected workers

In Topology, select a cached GGUF, a service ID, and the target workers. Each worker needs space for the complete file on disk and in memory. Configure a separate serving address and deployment directory per worker, for example `-serve 127.0.0.1:19985 -deploy-dir D:\worker-a`. Use a different serving port for every worker on the same host.

The default deployment cache limit is 20 GiB (`-deploy-cache-mib 20480`) with 1 GiB reserved free (`-deploy-reserve-mib 1024`). Inspect free space, change limits, or clean unused models in Cache.

### Measure worker links

Set a shared `KIKI_LINK_TOKEN` for participating workers. Add the following flags to their respective launch commands. These examples measure loopback only.

```text
cpu-a   -link-listen 127.0.0.1:19591 -link-peers cpu-b=127.0.0.1:19592
cpu-b   -link-listen 127.0.0.1:19592 -link-peers cpu-a=127.0.0.1:19591
```

The scheduler uses measured round-trip time and transfer speed to estimate the cost of crossing a layer boundary. [Two local CPU workers each ran 18 layers](docs/measurements/2026-12-25-network-run.json). This test does not establish LAN performance.

## Queues and autoscaling

Set the minimum and maximum replicas in Models. The equivalent request body for the administrative endpoint `POST /internal/models` uses the worker token.

```json
{"id":"Qwen3-8B","file":"Qwen3-8B-Q4_K_M.gguf","context":2048,"allow_cpu":true,"replicas":1,"max_replicas":3}
```

The queue holds up to 64 waiting requests with a 90-second wait limit. Routing considers request length, measured worker speed, and estimated completion time. Performance profiles in `profiles-v1` use actual input and output token counts. Compare [before restart](docs/measurements/2026-12-24-profiles-before.json), [after restart](docs/measurements/2026-12-24-profiles-after.json), and [mixed requests](docs/measurements/2026-12-24-profiles-mixed.json).

### When adding a replica hurts performance

Workers can compete for the same physical device. KIKI rolls back a scale-out if throughput drops by at least 10%, or if service P95 rises by more than 25% while throughput improves by less than 10%. Service P95 excludes queue time. The gateway keeps up to 256 comparison records in `scale-history-v1.json` under the model state directory.

After a regression, KIKI uses the longer hold indicated by the two metrics.

| Throughput drop | Service P95 increase | Initial hold |
|---|---|---|
| At least 40% | At least 100% | 6 hours |
| At least 20% | At least 50% | 2 hours |
| Below both thresholds | Below both thresholds | 30 minutes |

Consecutive comparable regressions within seven days double the hold each time, up to 48 hours. A successful comparison or a gap over seven days resets the streak.

In Traffic, **보류 해제** clears a hold while preserving its history. **재시험** runs a comparison on an idle model with a fixed test prompt. The probe excludes warm-ups, measures at least eight requests per configuration, generates up to 64 tokens per request, and releases the temporary replica afterward.

After expiry, automatic testing waits until all managed models have no active or queued requests and have been idle for at least 20 seconds. Recovery clears the hold. New demand triggers the next scale-out. Another regression extends the hold. Interrupted comparisons preserve it. See the [retest screen](docs/measurements/2026-12-27-probe-retest.png).

## Test results

On December 27, 2026, two local CPU workers running Qwen3-8B shared the same logical CPUs initially. After KIKI detected contention, the second worker moved to a separate CPU set. The full six-hour hold elapsed without changing the clock or saved deadline.

| Stage | Throughput with 1 → 2 replicas | Outcome |
|---|---|---|
| [Contention](docs/measurements/2026-12-27-qwen-long-degrade.json) | 0.121 → 0.059 requests/s | Rolled back. 10 of 20 requests hit the queue timeout. |
| [Idle retest](docs/measurements/2026-12-27-qwen-long-recover.json) | 0.196 → 0.293 requests/s | Hold cleared. Service P95 rose from 5.28 to 7.25 seconds. |
| [New demand](docs/measurements/2026-12-27-qwen-long-burst.json) | 0.236 → 0.354 requests/s | All 14 requests succeeded. |
| [Original load repeated](docs/measurements/2026-12-27-qwen-long-repeat.json) | 0.238 → 0.339 requests/s | All 20 succeeded. Queue-inclusive P95 reached 27.06 seconds. |

These short-output tests verify the scaling workflow on one host. An earlier [small-model trial](docs/measurements/2026-12-27-cycle-burst.png) used a shortened deadline in a copy of the saved state.

### Run regression tests

The Windows console tests use the binaries built above, Chrome, Node.js, and llama.cpp. Run load tests on an isolated instance with spare memory. The queue test expects both tokens and an existing model on the specified port.

```powershell
node scripts/test_web_ui.mjs --integrity
node scripts/test_web_ui.mjs --supervised
node scripts/test_web_ui.mjs --replicas
node scripts/test_web_ui.mjs --autoscale
node scripts/test_web_ui.mjs "D:\models\Qwen3-8B-Q4_K_M.gguf" --persistence-only
node scripts/test_web_ui.mjs "D:\models\Qwen3-8B-Q4_K_M.gguf" --replicas --midstream
node scripts/test_queue.mjs 19280 Qwen3-8B 16 queue-test.json
```

## Further reading

Each project document links to its Korean edition.

- [Architecture and API](ARCHITECTURE.en.md)
- [Local CPU setup (Korean)](docs/local-cpu.ko.md)
- [Development and measurement log](PROGRESS.en.md)
- [Release history with provisional version numbers](RELEASES.en.md)
- [Roadmap](TODO.en.md)

## v0.11.0 · Node Agent

Run one agent per Windows or Linux host with the gateway's `KIKI_WORKER_TOKEN`. Adjust the example URL to match your gateway.

```powershell
go build -o bin/kiki-agent.exe ./cmd/kiki-agent
.\bin\kiki-agent.exe join --gateway http://127.0.0.1:18780
```

The physical node table in [Workers](http://127.0.0.1:18780/#/workers) shows CPU, RAM, GPU, VRAM and linked workers. If overriding the hostname with `-host-id`, use the same value for workers on that PC. The agent reports inventory and workers perform inference. A local test detected one RTX 3070 and the existing CPU worker completed inference while the agent was offline.

## v0.12.0 · Automatic worker launch

Set the same KIKI_WORKER_TOKEN as the gateway. Put rpc-server and llama-server on PATH. Run one agent per host with a free range of consecutive ports. This example connects to the quick-start gateway on 18780.

```powershell
go build -o bin/ ./cmd/...
.\bin\kiki-agent.exe join --gateway http://127.0.0.1:18780 -rpc-base 20683 -gpu-allow Vulkan0 -ram-limit-mib 4096 -vram-limit-mib 512
```

By default the agent starts a CPU worker and workers for GPUs exposed by llama.cpp. Keep ports and IDs distinct from manually started workers. Use `-manage=false` for inventory only. The comma-separated `-gpu-allow` and `-gpu-exclude` lists accept backend device names or identifiable NVIDIA UUIDs. Exclusion takes precedence. Set `-gpu-exclude "*"` for CPU only. Use Workers to start or stop idle managed workers and allow or exclude GPUs. See the [local test log](PROGRESS.en.md).

## v0.13.0 · Node operations

Open Workers to inspect free disk space and shared storage. Choose Model deployment to select workers on that node. Cache management sets quotas and removes unused files. Stop a worker to configure its memory limit and CPU threads, then start it again. Zero selects defaults. The agent defaults to `-cache-dir kiki-node-cache`.

The default agent runs as a native Go process. Export `KIKI_WORKER_TOKEN` on Linux for this registration-only container. For inference, use `--build-arg RUNTIME_IMAGE=...` with llama-server and rpc-server, a persistent volume writable by UID 10001, `-manage=true -cache-dir /cache` and GPU devices and drivers when applicable.

```sh
mkdir -p bin/container
CGO_ENABLED=0 GOOS=linux go build -o bin/container/ ./cmd/kiki-agent ./cmd/kiki-worker
podman build -f Containerfile.agent -t localhost/kiki-agent:0.13.0 bin/container
podman run --rm --network host -e KIKI_WORKER_TOKEN localhost/kiki-agent:0.13.0 -manage=false -gateway http://127.0.0.1:18780
```

## v0.14.0 · Podman node installation

Go binaries do not embed llama.cpp. Native defaults invoke separate `llama-server` and `rpc-server` executables. The [inference image](deploy/Containerfile) adds the agent and worker to an official llama.cpp server image. Select workers in Topology to deploy full replicas. Use native defaults for RPC layer splits.

```bash
# Linux, rootless Podman + systemd + Go
# Export KIKI_WORKER_TOKEN matching the local gateway first.
mode=cpu  # cpu | cuda (NVIDIA CDI) | wsl (/dev/dxg)
bash deploy/build.sh "$mode"
bash deploy/install.sh "$mode" http://127.0.0.1:8080 node01
systemctl --user status kiki-agent
journalctl --user -u kiki-agent -n 30
```

The [installer](deploy/install.sh) manages the user Quadlet `kiki-agent.container` and `~/.config/kiki/worker.env`. Enable `loginctl enable-linger "$USER"` for pre-login startup. WSL applies this when the distribution starts. Windows startup of WSL is separate. Start the gateway independently with persistent state. Set `KIKI_BASE` to a verified image digest for reproducible builds.

## v0.15.0 · Runtime Manager

Provide a trusted llama.cpp directory with `llama-server`, `rpc-server` or `ggml-rpc-server`, and their libraries. The [packager](deploy/pack-runtime.py) produces a ZIP and an entry with its SHA-256 digest. Match RPC builds on the gateway and agent and export the existing worker token.

```bash
python3 deploy/pack-runtime.py ./trusted-bin ./packages http://127.0.0.1:21590 b13728 cuda > entry.json
printf '[%s]\n' "$(cat entry.json)" > catalog.json
python3 -m http.server 21590 --bind 127.0.0.1 --directory ./packages &
kiki-agent join -gateway http://127.0.0.1:8080 -runtime-catalog "$PWD/catalog.json"
```

The catalog is a local JSON array. Add cuda, vulkan and cpu entries per OS and architecture. The first matching entry per backend wins. Serve packages over HTTPS or loopback HTTP. For Podman run `KIKI_RUNTIME_CATALOG="$PWD/catalog.json" bash deploy/install.sh wsl`. The installer copies the catalog into the user configuration directory. Update that copy for subsequent releases.

Stop models and all workers on the node before choosing Update or Rollback in Workers. Restart workers once ready. Omitting the catalog preserves the existing launch mode.

## v0.16.0 · Central Runtime Registry

Put entries from the v0.15 packager in a JSON array on the gateway. Use the same `version` release ID for packages that belong together across OS, architecture and backend combinations. Each ZIP must have a unique SHA-256. Set the existing authentication variables and run these commands in separate terminals.

```sh
kiki-gatewayd -listen 127.0.0.1:8080 -model-dir ./models -runtime-registry ./registry.json
kiki-agent join -gateway http://127.0.0.1:8080 -runtime-sync
```

On first launch the gateway selects the first entry for the preferred compatible backend. Later starts restore the saved release. Keep the active package in the catalog and restart the gateway after edits. In Workers, apply a release, roll back to the previous one or retry synchronization. Stop models and release all reservations before changes.

`-runtime-sync` authorizes execution of code distributed by the gateway. Use a trusted gateway and HTTPS for remote connections. For Podman, set `KIKI_RUNTIME_SYNC=1` at installation. Do not combine it with a local catalog.

## v0.17.0 · RPC preflight and automatic rollback

In Workers → Runtime Registry, use Check to test a candidate without activating it. Apply and Rollback repeat the checks. Release model reservations first. Arrows in the results table point from client to server.

Add `-runtime-canary /path/to/small.gguf` to the gateway to require actual generation after an update. Choose a model that fits on one connected RPC worker. Without this option validation stops after worker reconnection and RPC enumeration. Failure restores the prior release. If recovery is incomplete, check affected nodes and retry synchronization.
