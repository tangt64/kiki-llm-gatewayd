# Running one LLM across heterogeneous devices

[한국어](ARCHITECTURE.md) · **English**

## v0.20.0-beta.8 · Layer and GPU inspection on a shared Windows server (public beta)

On Windows, `-shared-inspect` checks the loopback listener PID, start time, loaded ggml modules and process GPU counters. The `placement` field on `GET /internal/ui/shared` includes the sample time, dedicated and shared memory and CPU and GPU engine time deltas. A new PID or start time resets the measurement interval. Samples older than 30 seconds and offline results are excluded.

Only the operator-specified GGUF is opened and matched against the model path from `/props`. The first 512 KiB of the startup log must confirm the same load and listener. Repeating blocks and the output head are separate. The UI draws per-index placement only with a complete set of assignments. Memory sizes and module presence never determine layer counts. Process memory contents, raw logs and model paths are never sent to the UI.

The Windows gateway collects backend and layer information. The optional `kiki-agent-cuda` container separately reports card-wide VRAM. Shared mode does not require starting the other four images. [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt)

## v0.20.0-beta.7 · Shared Windows server and CUDA agent (public beta)

On Windows, `kiki-gatewayd -shared-model Qwen3-8B` checks `/health` and `/v1/models` before forwarding chat for the configured model on the existing loopback server. A different model returns 400. An unavailable server or model returns 503. Managed model directories and runtime registries are incompatible with this mode.

`kiki-agent cuda-observe` enumerates CUDA UUIDs through `/dev/dxg` and the read-only WSL driver. Every three seconds it matches the nvidia-smi samples and atomically replaces `cuda.json` in a dedicated directory. It needs no network, token or model volume. The admin endpoint `GET /internal/ui/shared` excludes samples older than 12 seconds. These observations never reserve VRAM for the shared model. Losing the observer does not trigger model recovery.

The shared setup uses only `kiki-agent-cuda` from the five published images. The native gateway and existing server run on Windows. Each row in `roles.txt` lists the role, tag and signed digest reference. [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt)

## v0.20.0-beta.6 · Coordinator replicas and standby prefetch (public beta)

The four GHCR images for Gateway, Coordinator, Agent and Demo are Linux amd64 CPU builds. RTX 3070 tests used a separately built CUDA agent. Compose defaults to an agent-hosted coordinator. In sidecar mode the gateway uses the shared IPC volume to reach the network-isolated coordinator container. [Recovery measurements for both configurations](PROGRESS.en.md)

### GPU memory and reservations

Agents and workers look for `nvidia-smi` on PATH and also check `/usr/lib/wsl/lib/nvidia-smi` on Linux. They match a unique device name or a specified matching UUID without relying on enumeration order. `devices[].vram` retains the source and both readings in MiB. A value of -1 means missing and zero is valid. With both sources present, `free_mib` uses the lower reading. WSL driver errors and ambiguous matches block new GPU placement. Native deployments without the driver tool retain runtime-only reporting.

Under the reservation lock the gateway takes the lower fresh reading across worker aliases of one UUID and the matching agent, subtracts GPU headroom and applies node and worker limits. It excludes worker samples older than 30 s and managed nodes at least 20 s old. Reservations are exclusive per GPU UUID within a gateway. For equally small memory-based plans, a verified GPU that can hold at least one repeating layer takes priority for output. Eligible benchmarks and explicit splits retain priority. `group.vram` records the readings, budget and reservation at placement. External programs can still consume memory after sampling.

The selected agent fetches missing GGUF files from the gateway over the enrolled TLS session. Operators can also prefetch the file to a specific standby from the Models page. Co-located workers use their agent-managed loopback RPC endpoints.

Prefetch uses the enrolled coordinator route for one explicit host. The gateway admits one transfer for up to 30 minutes and closes the connection on cancellation. This separate session carries no inference key or worker routes. Success requires the requested digest in the agent receipt and an unchanged route generation. The temporary cache pin ends with the transfer session. The remote server receives `--no-warmup` only on a GPU recovery within a previously ready model session. Initialization may move to the first inference, so measure both readiness and the first complete reply.

The gateway helper permits one model stream (255) per session, bound to its selected source file. Remote RPC streams keep their allocation indices. Cache admission serializes transfers, respects quota and free-space reserve, checks size and SHA-256, then syncs and renames the temporary file. A lease pins the entry until llama-server exits. Trusted unchanged files reuse the verification result in memory using file identity, size and modification time. Agent restarts trigger revalidation. A damaged managed entry fails closed and must be removed before retrying. No KV state or in-flight requests migrate.

When measuring recovery, wait for the recovery counter to increase and the model to be ready. The previous ready state can remain visible briefly after a process exits. [GPU test](PROGRESS.en.md)

## v0.20.0-beta.5 · Worker-hosted coordinator (local build)

Compose places llama-server on an enrolled agent. The gateway selects the eligible allocated host with the largest combined layer count, breaking ties by host ID. The Models view shows coordinator_host. Each eligible node needs the same GGUF in /models. The agent verifies SHA-256 before launching.

KIKI_COORDINATOR_OFFER=1 advertises a coordinator through the enrolled reverse TLS connection. KIKI_REMOTE_COORDINATOR=1 selects remote mode. The gateway helper multiplexes control, RPC and HTTP over yamux. Session closure cancels the node process. The gateway remains on the data path. Use trusted nodes only. No live state transfer or automatic GGUF replication is implied.

## v0.20.0-beta.4 · Coordinator split

The container gateway runs without llama.cpp or a GPU. A separate coordinator owns llama-server. All model layers and output use RPC workers. Native mode still supports a local runtime.

Gateway retains authentication, scheduling, reservations, readiness checks and recovery. A supervised client forwards HTTP and reverse TLS RPC via per-job Unix sockets. Only the two trusted services share /run/kiki. The coordinator has no external network and mounts models and cache read-only. Losing the control socket cancels its child. Each stack needs its own volumes. The coordinator and gateway currently share a host.

## v0.20.0-beta.3 · Published containers

Gateway and Agent use SHA-256 checked b9400 CPU RPC binaries. Gateway stores CA, chats and model state in its volume. Agent stores identity and cache separately. The scratch guest receives only the public CA, its own TLS key, guest and inference credentials. Only loopback HTTPS ports 28443 and 29443 are published. The gateway still runs llama-server.

## Private CA and live certificate rotation

`-tls-auto` persists a P-256 CA and server key pair under the state directory’s `tls` folder. Invitations contain the configured HTTPS origin, host ID, public CA and a nonce. Agents and workers validate hostname and chain against a dedicated trust pool. Node authentication uses the existing per-node bearer credential. After two thirds of the lifetime the gateway persists a fresh server key and certificate for new handshakes. Renewal failure keeps the previous certificate until expiry and is reported in the UI. Manual PEM and automatic TLS are mutually exclusive.

## v0.20.0-beta.2 · Node identity and RPC transport

`/internal/enrollment` is admin-only. Exchange a host-bound single-use grant before expiry over HTTPS at `/internal/enroll`. The gateway stores SHA-256 digests and state in `enrollment.json` under `-model-state-dir`, or in memory when that directory setting is empty. Credentials authorize only that host’s inventory, worker heartbeat, departure and tunnel.

Workers verify the gateway certificate and open `/internal/rpc` using HTTP/1.1 Upgrade over TLS 1.3. Only the loopback legs at each end carry plaintext. Workers replenish idle streams. The gateway tracks active streams and the most recent connection. Authentication combines a server certificate and a per-node bearer credential. Revocation closes pending and active streams and removes inventory and workers.

## Beta signature verification

After verifying the GitHub artifact digest, a non-exportable Windows CNG RSA-3072 key signed both archives, release.json and SHA256SUMS separately with SHA-256. OpenSSL verified all four signatures and rejected a modified input. CI receives no private key.

## v0.20.0-beta.1 local startup

`kiki start` locks the data directory, verifies the platform-specific llama.cpp b9400 archive with SHA-256, then launches the gateway and agent with fresh credentials and checks worker registration over loopback. Models and chats live outside the executable directory. [Quick start](BETA.en.md)

[Overview](README.en.md) · [Architecture](ARCHITECTURE.en.md) · [Progress](PROGRESS.en.md) · [Roadmap](TODO.en.md) · [Releases](RELEASES.en.md)

The design separates model placement from HTTP request routing. A **split** has a single inference process and multiple compute devices. A **replica** is another complete execution of the model and can itself span devices. See the [quick start](README.en.md#quick-start) for a local setup and the [test log](PROGRESS.en.md) for measured results.

## 1. Execution model

```text
Client → KIKI gateway → llama-server on host A
                         ├── GGUF, tokenizer, sampling
                         ├── GPU A, later layers, KV and output
                         └── RPC client
                               │ isolated TCP
                         RPC server on host B
                         └── GPU B, earlier layers and KV
```

The main host reads the original file and coordinates execution. In RPC mode, the remote worker supplies a device. In direct deployment mode each worker gets a full file and runs its own server. Neither mode creates a single OS-visible VRAM allocation.

Use `--split-mode layer` to keep consecutive layers together and minimize crossings. Tensor splitting requires synchronization within layers and is experimental in the reference version. See the [multi-GPU guide](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/multi-gpu.md).

## 2. Device selection and layer placement

Inventory the devices and record their current free memory. Reserve headroom for runtime buffers and other applications. Account for per-layer weights, context-dependent KV and the output tensor separately. Choose a feasible order, generate the RPC endpoint list and device ratios in that order, and check the server log against the plan. Smaller device sets reduce coordination costs.

### Three-host estimate

Assume A has 12 GiB free, B has 8 and C has 6. Keep 1 GiB free on each. For Qwen3-32B with 64 repeating layers and output, try `--device RPC0,RPC1,CUDA0 --tensor-split 7,5,11`.

| Device | Estimated assignment | FP16 KV at 4,096 tokens |
|---|---|---:|
| B · RPC0 | Layers 0–19 | 320 MiB |
| C · RPC1 | Layers 20–33 | 224 MiB |
| A · CUDA0 | Layers 34–63 and output | 480 MiB |

This is an estimate for v1.2.0. Output needs weights but no KV. Input embeddings may remain on CPU. Full offload here means that all repeating layers and output live on GPUs. Check for system memory spill before claiming a capacity gain.

## 3. Two-PC experiment

Run this standalone test separately from the managed gateway. The examples use an NVIDIA coordinator A and a Vulkan worker B. Replace sample addresses and names with the devices you discover. Use an isolated test network, permit RPC only from A and avoid sensitive data. The [RPC backend](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md) is experimental.

### 3.1 Build and discover devices

Check out the same revision on both hosts and record the commit.

```bash
git clone --branch v1.2.0 --depth 1 https://github.com/ggml-org/llama.cpp.git
cd llama.cpp
git rev-parse HEAD
```

Build the coordinator on A.

```bash
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release -DGGML_RPC=ON -DGGML_CUDA=ON
cmake --build build --config Release --target llama-server --parallel 4
./build/bin/llama-server --list-devices
```

Build the worker on B.

```bash
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release -DGGML_RPC=ON -DGGML_VULKAN=ON
cmake --build build --config Release --target ggml-rpc-server llama-server --parallel 4
./build/bin/llama-server --list-devices
```

### 3.2 Establish a single-device baseline

Check the GGUF hash, disable automatic fitting and hold context, cache type and parallelism constant. Repeat on each device with its own backend. Save the logs and stop the baseline before reusing its port.

```bash
sha256sum models/Qwen3-14B-Q4_K_M.gguf
./build/bin/llama-server --model models/Qwen3-14B-Q4_K_M.gguf \
  --alias kiki-test --device CUDA0 --gpu-layers all --fit off \
  --ctx-size 4096 --parallel 1 --cache-type-k f16 --cache-type-v f16 \
  --host 127.0.0.1 --port 8080 -lv 5
```

### 3.3 Split across two GPUs

Start B on the private address.

```bash
GGML_RPC_DEBUG=1 ./build/bin/ggml-rpc-server \
  --host 192.168.50.22 --port 50052 --device Vulkan0
```

Confirm visibility from A.

```bash
./build/bin/llama-server --rpc 192.168.50.22:50052 --list-devices
```

Run the distributed model on A. The final device receives output. Ratios are relative placement weights.

```bash
GGML_RPC_DEBUG=1 ./build/bin/llama-server \
  --model models/Qwen3-14B-Q4_K_M.gguf --alias kiki-test \
  --rpc 192.168.50.22:50052 --device RPC0,CUDA0 \
  --split-mode layer --tensor-split 1,1 --gpu-layers all --fit off \
  --ctx-size 4096 --parallel 1 --cache-type-k f16 --cache-type-v f16 \
  --host 127.0.0.1 --port 8080 -lv 5
```

### 3.4 Verify the result

```bash
curl -fsS http://127.0.0.1:8080/health
curl -fsS -N http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"kiki-test","messages":[{"role":"user","content":"Explain why the sky is blue in three sentences. /no_think"}],"temperature":0,"max_tokens":128,"stream":true}'
```

Collect server logs, layer assignments, model and KV buffers, simultaneous activity on both GPUs and the completed stream. Registration alone establishes connectivity. To demonstrate capacity beyond one GPU, show that neither card can fully offload the same model independently due to memory pressure. Repeat with two fresh loads and three responses per load.

## 4. Gateway and failure handling

### 4.1 Go control plane

The initial implementation on December 18, 2026 separated registration, inference and process management. Workers send `POST /internal/workers/heartbeat`, report resources and own the RPC process. The default worker TTL is eight seconds. Telemetry sampling is independent of liveness, so a responding worker can still have stale capacity information.

The gateway uses distinct bearer tokens for administration and inference. Build with the commands in the [quick start](README.en.md#quick-start). For the original externally managed upstream, use separate PowerShell terminals and replace both placeholder secrets with distinct values.

```powershell
$env:KIKI_WORKER_TOKEN = 'replace-with-worker-token'
$env:KIKI_API_TOKEN = 'replace-with-client-token'
.\bin\kiki-gatewayd.exe -upstream http://127.0.0.1:8081
```

```powershell
$env:KIKI_WORKER_TOKEN = 'replace-with-worker-token'
.\bin\kiki-worker.exe -id local-cpu -device CPU
```

After registration start llama-server on 8081 with the actual RPC device name. For a CPU exposed as RPC0, use `--rpc 127.0.0.1:50052 --device RPC0 --gpu-layers all`. If upstream authentication is enabled, set `KIKI_UPSTREAM_TOKEN` on the gateway. The client uses port 8080 for `GET /v1/models` and `POST /v1/chat/completions`.

### 4.2 Split planning and reservations

An explicit reservation request to `POST /internal/groups` can supply memory estimates directly.

```json
{"id":"qwen-01","model":"Qwen3-8B","layers":36,"layer_mib":140,"output_mib":500,"overhead_mib":512,"allow_cpu":true}
```

1. Filter unavailable workers and devices. Each worker provides a single RPC device. Check worker ID, endpoint, host and device identity to avoid conflicting allocations.
2. Deduct overhead from each budget, reserve output on the final device and choose the smallest feasible set. The returned `llama_args` includes RPC addresses, devices and tensor split ratios, counting the output slot.
3. Repeating an identical request with the same ID returns the reservation. A conflicting request returns 409. Insufficient space returns 503.
4. Check `GET /internal/groups`. In manual mode stop the server before deleting its group. Reservations are internal accounting and cannot prevent another application from consuming memory.

```powershell
$headers = @{ Authorization = "Bearer $env:KIKI_WORKER_TOKEN" }
$body = @{ id='qwen-01'; model='Qwen3-8B'; layers=36; layer_mib=140; output_mib=500; overhead_mib=512; allow_cpu=$true } | ConvertTo-Json
$group = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/groups -Headers $headers -ContentType 'application/json' -Body $body
$llamaArgs = @($group.llama_args)
llama-server.exe --model $model @llamaArgs --ctx-size 4096 --parallel 1 --host 127.0.0.1 --port 8081
# Run after stopping the server
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/groups/qwen-01 -Headers $headers
```

### 4.3 GGUF estimates and managed execution

`POST /internal/models` reads the GGUF, estimates memory, reserves devices and launches llama-server. A successful health check moves it to ready. The estimator uses conservative per-layer sizing for FP16 KV.

```text
KV bytes = context × KV heads × (key dimension + value dimension) × 2
layer_mib = ceil(max(layer weights bytes + KV bytes) / MiB)
```

Output and per-device overhead (512 MiB by default) are separate. Report host-side weights such as embeddings separately. Actual peaks depend on runtime buffers and hardware. A failed launch must terminate and reap its child before freeing resources.

```powershell
# Terminal 1 with both tokens set
.\bin\kiki-gatewayd.exe -model-dir 'D:\models' -upstream http://127.0.0.1:8081

# Terminal 2 with the same worker token
.\bin\kiki-worker.exe -id local-cpu -device CPU

# Terminal 3 after registration
$headers = @{ Authorization = "Bearer $env:KIKI_WORKER_TOKEN" }
$body = @{ id='qwen-01'; file='Qwen3-8B-Q4_K_M.gguf'; context=4096; allow_cpu=$true } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/models -Headers $headers -ContentType 'application/json' -Body $body -TimeoutSec 100
Invoke-RestMethod -Uri http://127.0.0.1:8080/internal/models -Headers $headers
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/models/qwen-01 -Headers $headers
```

### 4.4 Failure and restart

When a worker leaves or a child exits, stop routing to the affected runtime, cancel dependent requests, reap the old process and release its reservation. Replan from current capacity and retry when resources return. Without another replica, recovering requests receive 503 and an interrupted stream ends. A manual delete cancels recovery.

`GET /internal/models` exposes `state` (ready, recovering or waiting), `recoveries`, `recovery_attempts` and `last_error`. The gateway saves launch intent separately from live reservations. Windows uses kill-on-close jobs for child processes. A new gateway restores the desired configuration and waits for fresh heartbeats, including late workers.

### 4.5 Downloads and disk cache

| Administrative operation | Purpose |
|---|---|
| GET /internal/cache | Inspect files, progress and capacity |
| POST /internal/cache | Reserve expected bytes and download or resume |
| POST /internal/cache/{file}/verify | Recheck the artifact |
| DELETE /internal/cache/{file} | Remove an unused entry |
| POST /internal/cache/prune | Reclaim eligible entries |

Downloads stream into a temporary `.resume-*` directory. Interrupted transfers retain their partial data and budget for an HTTP Range retry. Check length, SHA-256 and GGUF magic before committing `entry.json` and `model.gguf` in one `.entry` directory. Revalidate and pin the artifact during launch and recovery. Unpin after shutdown so manual deletion or least-recently-used cleanup can proceed.

Use a read token in `HF_TOKEN` or `HUGGING_FACE_HUB_TOKEN` for gated repositories. Send it only to the exact HTTPS host `huggingface.co`. Strip credentials on CDN redirects and from offline server child environments. Keep secrets out of metadata and API responses. Upstream 401 and 403 responses map to 403. See [Hugging Face tokens](https://huggingface.co/docs/hub/security-tokens).

```powershell
.\bin\kiki-gatewayd.exe -model-dir 'D:\models' -cache-dir 'D:\kiki-cache' -cache-mib 20480

# Use the same admin token in another terminal
$h = @{ Authorization = "Bearer $env:KIKI_WORKER_TOKEN" }
$body = @{
  file='stories15M.gguf'
  url='https://huggingface.co/ggml-org/tiny-llamas/resolve/main/stories15M-q4_0.gguf'
  sha256='6151b1929d7f5aa3385d9ddef3393e55587c0a55de661562322bc51dfda93a04'
  size_bytes=19077344
} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/cache -Headers $h -ContentType 'application/json' -Body $body
Invoke-RestMethod -Uri http://127.0.0.1:8080/internal/cache -Headers $h
# After registering an available CPU or GPU worker
$model = @{id='tiny';file='stories15M.gguf';context=128;allow_cpu=$true} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/models -Headers $h -ContentType 'application/json' -Body $model
# After stopping the model
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/models/tiny -Headers $h
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/cache/stories15M.gguf -Headers $h
```

## 5. Console, sessions and model services

### Authentication and navigation

The embedded console loads at `GET /`. Authenticated `GET /internal/ui/config` describes enabled management features. Views poll the worker, group, model and cache APIs. Use `-local-ui` only on a private numeric loopback listener where all local users and processes are trusted. Never forward this listener. Outside that mode chat uses the inference token separately from administrative operations.

The December 26 operations UI superseded the placement prototype. The overview and eleven detail pages use live data. Ctrl+K opens navigation. The topology shows service → replica → worker relationships, layer ranges, RPC endpoints and persisted events. Memory charts show observed samples and reservations separately.

### Chat storage and streaming

`GET/POST /internal/chat/sessions` lists or creates sessions. Use GET, PATCH or DELETE on the session ID and POST to `/internal/chat/sessions/{id}/turns` to save a turn. Sessions live separately from model cache entries. A partial response remains available with its interruption status.

The first chat message creates a session. The gateway saves complete and interrupted responses under `kiki-chat/` by default. Managed model settings live under `kiki-model-state/`. Override these locations with `-chat-dir` and `-model-state-dir`. An empty value disables the corresponding persistence feature.

On restart, the gateway waits for worker heartbeats, reserves resources again, and relaunches managed models. Use `-supervise` on the worker for local process recovery. A supervisor still needs a running host.

With at least two replicas, a plain-text stream can make one continuation attempt on an idle replica. The replacement regenerates and compares the prefix before forwarding new text. A mismatch or unavailable replica leaves the partial answer visible with an interruption reason. Regenerating the prefix can introduce a pause.

Each managed model has a separate runtime, port, concurrency controls and recovery state. The gateway selects the model by request ID and uses a ready replica. During stream recovery it releases the failed slot and excludes that address. No KV state transfers between replicas.

### Local topology and service controller

The three-worker loopback experiment used CPU budgets of 6,000, 3,200 and 3,200 MiB on ports 19882–19884. A full replica and a split replica can coexist under those limits. CPU quotas do not isolate host RAM. The supervisor can restart a failed worker and its RPC child. `GET /internal/ui/events` exposes persisted events after refresh or restart.

### Direct deployments

Supply selected workers to `POST /internal/models`.

```json
{"id":"Qwen3-8B","file":"Qwen3-8B-Q4_K_M.gguf","context":2048,"overhead_mib":512,"allow_cpu":true,"workers":["cpu-a","cpu-b","cpu-c"],"replicas":3}
```

In Topology, select a cached GGUF, a service ID, and the target workers. Each worker needs space for the complete file on disk and in memory. Configure a separate serving address and deployment directory per worker, for example `-serve 127.0.0.1:19985 -deploy-dir D:\worker-a`. Use a different serving port for every worker on the same host.

The default deployment cache limit is 20 GiB (`-deploy-cache-mib 20480`) with 1 GiB reserved free (`-deploy-reserve-mib 1024`). Inspect free space, change limits, or clean unused models in Cache.

Workers verify existing files by digest, otherwise receive a temporary copy, check size and SHA-256 and rename it. The worker owns the server process. Both sides check readiness before adding the endpoint. Its serving IP must match the observed worker address. The gateway rotates through available replicas and streams through the same public route.

Each deployment directory has a lock. Workers use GetDiskFreeSpaceExW on Windows or Statfs on Linux and macOS. Administrative `POST /internal/ui/worker-cache` carries the worker, instance and action. Supply `limit_mib` for limit changes or a hash for deletion. Deployment caches and the gateway cache have independent lifetimes.

## 6. Benchmarks and live placement

Use authenticated GET, POST and DELETE on `/internal/ui/benchmark` to inspect, start and cancel a run. Supply the model ID when starting. Managed RPC models with automatic placement read `benchmark.json` at startup and recovery. Explicit layer counts, named deployment workers and temporary benchmark runs bypass this selection.

- [Layers](http://127.0.0.1:18780/#/layers) shows layer ranges and output placement by device. On a 36-layer Qwen3-8B model, allowing CPU placement and selecting 18 GPU layers places layers 0–17 on the CPU and 18–35 plus output on the GPU.
- [Benchmark](http://127.0.0.1:18780/#/benchmark) compares CPU-only and 9, 18, 27, and 36 GPU layers. Each configuration gets one warm-up and three measured runs. Zero GPU layers means CPU-only in the benchmark and automatic placement in the launch form.
- Automatic placement combines matching measurements with current free memory. Review the [placement decision](docs/measurements/2026-12-24-auto-placement.json) before comparing it with the actual allocation.
- For supported 36-layer single-RPC deployments with saved state, enable CPU placement and automatic GPU layers. After three consistent checks two seconds apart, KIKI prepares a temporary replica on another RPC worker. New requests switch when it is ready. Existing requests finish before the old reservation is returned. This requires enough spare capacity for both copies. See [transition events](docs/measurements/2026-12-24-rolling-events.json).

A per-model lock serializes migration and scaling. Keep the source reservation while preparing the target on a separate loopback port. If preparation fails, clean up the trial without replacing the current route. Distinguish planned allocation from evidence in the runtime log.

## 7. Request routing and scaling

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

### Scheduling details

Check queues every 250 ms. With four consecutive successful baseline requests, a head wait of at least 250 ms and room below the maximum, start one additional replica with a distinct reservation. Retry failed launches after ten seconds. With an empty queue and 20 seconds of inactivity, remove one idle extra replica at a time. Restart at the saved minimum.

Exclude requests started during launch. Compare four consecutive post-launch samples from at least two routes, each within 25% of baseline mean work. Throughput divides completions by elapsed time from first dispatch to last completion. Nearest-rank P95 for four samples is the maximum. Report queue-inclusive latency separately.

### Device and profile identity

CPU workers on the same host share a physical group. Use stable GPU UUIDs or physical ID overrides to reconcile backend aliases. Profile keys include model ID, filename, SHA-256, context, per-worker layer layout and physical devices. Omit transient RPC instances and ports. Keep 64 recent samples with input estimates, output budgets, actual usage, service duration and prior predictions. Cumulative token totals, sample counts, MAE and MAPE persist beyond that window.

### Network-aware placement

Set a shared `KIKI_LINK_TOKEN` for participating workers. Add the following flags to their respective launch commands. These examples measure loopback only.

```text
cpu-a   -link-listen 127.0.0.1:19591 -link-peers cpu-b=127.0.0.1:19592
cpu-b   -link-listen 127.0.0.1:19592 -link-peers cpu-a=127.0.0.1:19591
```

The scheduler uses measured round-trip time and transfer speed to estimate the cost of crossing a layer boundary. [Two local CPU workers each ran 18 layers](docs/measurements/2026-12-25-network-run.json). This test does not establish LAN performance.

Compare directional pairs when two workers are necessary. For three to seven workers keep the output device fixed while comparing other orders. Estimate each boundary as RTT plus bytes divided by effective throughput. Assume four bytes per embedding dimension, falling back to 16 KiB. Direct HTTP timing approximates RPC cost. Coordination through the main host, batch size and synchronization can change actual behavior. Avoid adding the estimate again to measured inference times.

## 8. Durable decisions and idle retests

Write `scale-history-v1.json` outside the dispatch lock using serialized temporary-file writes, synchronization and rename. On read errors preserve the source and continue in memory. The `scale_history` field on the benchmark API reports errors and saved comparisons. Recalculate legacy fixed holds oldest first. Prefer the latest comparable workload and device combination.

Only one probe runs at a time. Check active slots, queues, relocations, scaling, benchmarks and last activity across this gateway. Other gateways on the same machine are outside its view. Ordinary requests cancel a probe. Incomplete trials do not contribute samples. Measurement errors retry after five minutes. A completed comparison supersedes the previous hold.

### Reproducing CPU contention

Use an isolated gateway, model ID `elastic`, two CPU workers, minimum one replica and maximum two. Set both tokens. Run `node scripts/test_cpu_cycle.mjs <stage> <report.json> <port>` with separate report paths. Processor affinity masks below are specific to the test machine and must be reapplied after an RPC restart.

| Configuration | Small-model control | Qwen3-8B |
|---|---|---|
| Port and context | 20380, 1,024 | 20480, 2,048 |
| RPC threads | 1 | 4 |
| Initial masks | 16 and 16 | 15 and 15 |
| Second worker after rollback | 4096 | 21760 |
| Expiry | Only Until changed on a state copy | Full six hours with no restart or time change |

Start with `degrade`, move the second worker, then run `recover` before expiry. It polls at up to 15-second intervals, then every 500 ms for up to ten minutes after expiry. After release, run `burst`. For Qwen3-8B, use CYCLE_TOKENS=8 and CYCLE_CONCURRENCY=16 for degrade and repeat, 10 for burst. Wait 25 seconds after automatic release before burst. Run `repeat` after scale-in to reproduce the original load. Inspect the saved reports even if an assertion fails.

## v0.11.0 · Physical node registration

The agent posts to `/internal/nodes/heartbeat` immediately and on a five-second ticker. The gateway timestamps receipt and replaces the latest record by case-insensitive host_id. Reads and updates discard entries aged 20 seconds or more. `GET /internal/nodes` returns active nodes. Both endpoints use the worker token. Local browser authentication applies only to inventory reads. Use unique host IDs on a trusted network because agents share a token.

Windows uses the registry and GlobalMemoryStatusEx. Linux reads /proc/cpuinfo and /proc/meminfo. Logical CPU count comes from the Go runtime. The agent reads NVIDIA UUIDs and VRAM through nvidia-smi and supplements discovery through llama-server --list-devices. It filters remote RPC entries and overlapping NVIDIA rows. Other backend aliases and unified memory need further validation. The UI distinguishes unavailable probes from empty results.

Inventory lives in memory and repopulates on the next report after a restart. Worker heartbeats and reservations remain independent. Node expiry leaves running models and their allocations intact.

## v0.12.0 · Managed worker lifecycle and reservations

The reporting interval changed from five to three seconds. Agents send CPU and GPU process states in managed and reconcile the gateway response. Inventory-only reports retain HTTP 204 compatibility. The agent runs the sibling kiki-worker executable unless -worker-bin overrides it. RPC defaults to 127.0.0.1 starting at port 50052, CPU first. Set -rpc-host only on an isolated trusted network. When a worker or its RPC exits the agent detects the exit on a subsequent report and retries.

Administrative POST /internal/nodes/control accepts `{"host_id":"CHG-WORKS","worker":"chg-works-vulkan0","action":"exclude"}`. Actions are start, stop, allow and exclude. Stop and exclude return 409 while reserved. Launch restrictions return 403. UI changes live in memory. Use launch flags for restrictions that must survive restarting both gateway and agent.

One gateway shares the host RAM budget across workers and reserves GPUs exclusively by physical device. Zero disables an additional MiB ceiling. Automatic placement takes the lesser of measured VRAM after headroom and the per-device ceiling. Group allocations supply node totals. Control and scheduling share a registry lock. Stale managed nodes cannot receive new placements. Independent workers retain their process lifecycle. Budgets do not enforce OS memory limits.

## v0.13.0 · Shared storage and recovery

A node lock serializes SHA-256 checks, downloads, atomic replacement and reader pin acquisition, even across different models. Deletion waits for all readers to release their pins by rejecting requests while pinned. Gateway storage and per-replica RAM and VRAM reservations remain separate.

The gateway now atomically saves the v0.12 in-memory policies to `node-policies-v1.json` under `-model-state-dir`. An empty path disables persistence. CLI device restrictions take precedence. The default supervisor retries failed agent children with 1–30 s backoff. Loss of the supervisor requires an OS service or container restart policy.

## v0.14.0 · Container lifecycle

The user systemd default target starts the Quadlet. Systemd retries after 3 seconds on container exit. The internal supervisor handles agent child failure. A Podman volume persists `/cache`. Host networking reaches a loopback gateway. `KIKI_DIRECT_ONLY=1` skips RPC startup and uses the serving address for reservation identity. Only targeted deployments can select `direct_only` workers.

## v0.15.0 · Runtime selection and activation

The agent prefers CUDA, Vulkan, then CPU. On first install it tries the CPU entry if GPU enumeration returns no matching device. It verifies SHA-256, stages a flat ZIP, checks device listing and RPC options, then replaces `<cache-dir>/.runtimes/state.json` with current and previous package metadata. Cached ZIPs are verified again on restart. Runtime storage is outside model cache quotas.

The gateway rejects changes with running workers or reservations. Commands are bound to an agent instance and request ID. Only the node supplies URLs and digests. The gateway llama-server is updated separately.

## v0.16.0 · Central version synchronization

The authenticated `GET/POST /internal/runtimes` API lists releases and exposes active, previous and transition state. Stale changes or active reservations return HTTP 409. The gateway switches executable paths after package checks and persists state in `runtime-registry` under model state.

Heartbeat responses carry a target package and command ID. The agent stops idle workers, fetches the ZIP from authenticated `/internal/runtimes/packages/{hash}`, verifies it independently and restarts workers. Scheduling checks the node-specific target hash against agent and worker reports, heartbeat freshness and worker policy. Failed nodes remain excluded until synchronized. The UI supports retries. Only synchronized workers are eligible in registry mode. Operators must validate cross-platform RPC protocol compatibility when assembling a release.

## v0.17.0 · RPC rollout

1. The gateway verifies SHA-256 and stages the candidate. Temporary loopback CPU RPC servers test RPC0 enumeration for the candidate pair, candidate client → current server and current client → candidate server. Any failure blocks activation.
2. New reservations are fenced. A 150-second window covers synchronization and checks for participating central nodes and enabled workers present at rollout start. The gateway verifies hashes, heartbeats and live RPC endpoints. If configured, a one-token canary uses the first endpoint in sorted address order.
3. Only successful changes replace gateway state.json. Failure retargets the previous release and rechecks worker and RPC readiness. Failed recovery is recorded separately. The latest 50 records persist in `runtime-registry/rpc-history.json` under model state.

Preflight runs the gateway-platform packages. It does not establish correctness or performance for every remote device combination.
