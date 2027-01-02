# KIKI LLM Gateway release history

[한국어](RELEASES.md) · **English**

**Additional beta.2 changes** · Automatic TLS, single-token enrollment, certificate expiry and renewal status, and the new cat and nodes icon.

## v0.20.0-beta.9 · Release candidate

All 288 public streaming requests succeeded over 24 hours. First text p50/p95 was 424/789 ms and throughput was 42.77/56.46 tok/s. Free VRAM was 23–682 MiB (286 samples). No incident transitions were recorded.

- The Dustbox demo provides live chat, session quotas, queueing and performance metrics.
- It displays shared-server and SSH relay status separately and records connection transitions. Chat opens in a Dustbox Desktop window.
- Local chat reopens in the browser. Recovery codes allow users to restore a server conversation on another device.
- CPU and GPU transformer block counts and output placement appear when supported by the running server’s logs.
- The Linux archive includes Podman quick start, Compose and Quadlet files, and a command to verify image pulls.
- [24-hour test](PROGRESS.en.md). Results and verified packages and images will be added when the release is published.

## v0.20.0-beta.8 · Layer and GPU inspection on a shared Windows server (public beta)

2026-12-30 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.8/SHA256SUMS)

The UI now reports the shared Windows server’s GPU backend, CUDA evidence, process memory and log-based placement. The [local trial](PROGRESS.en.md) confirmed 36 repeating layers in the Qwen3-8B Q4_K_M file. The existing Windows llama.cpp b9354 server used Vulkan on the RTX 3070 and loaded no CUDA module. Its startup log omitted the layer split, so per-device counts and output placement remain unknown.

| GHCR · Linux amd64 | SPDX 2.3 |
|---|---|
| `ghcr.io/tangt64/kiki-gateway:v0.20.0-beta.8` | `gateway.spdx.json` |
| `ghcr.io/tangt64/kiki-coordinator:v0.20.0-beta.8` | `coordinator.spdx.json` |
| `ghcr.io/tangt64/kiki-agent:v0.20.0-beta.8` | `agent.spdx.json` |
| `ghcr.io/tangt64/kiki-agent-cuda:v0.20.0-beta.8` | `agent-cuda.spdx.json` |
| `ghcr.io/tangt64/kiki-demo:v0.20.0-beta.8` | `demo.spdx.json` |

Each release has 17 attachments. The Windows archive includes `start_shared.ps1`. The CUDA agent observes devices only. [Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882000) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882271)

## v0.20.0-beta.7 · Shared Windows server and CUDA agent (public beta)

2026-12-30 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.7/SHA256SUMS)

The local UI and API share the existing Windows `Qwen3-8B` server. Podman runs `kiki-agent-cuda` to observe GPU devices and VRAM only. This image contains no llama.cpp or weights and cannot change inference layer placement.

The tag workflow now includes build, Cosign signing and SPDX attestation for a fifth image. Local observations resumed 12.599 s after the observer was killed. The existing Windows server loaded CPU and Vulkan modules. We could not confirm a CUDA backend or an actual layer count. This trial does not establish CUDA split inference or model recovery.

| GHCR · Linux amd64 | SPDX 2.3 |
|---|---|
| `ghcr.io/tangt64/kiki-gateway:v0.20.0-beta.7` | `gateway.spdx.json` |
| `ghcr.io/tangt64/kiki-coordinator:v0.20.0-beta.7` | `coordinator.spdx.json` |
| `ghcr.io/tangt64/kiki-agent:v0.20.0-beta.7` | `agent.spdx.json` |
| `ghcr.io/tangt64/kiki-agent-cuda:v0.20.0-beta.7` | `agent-cuda.spdx.json` |
| `ghcr.io/tangt64/kiki-demo:v0.20.0-beta.7` | `demo.spdx.json` |

Both releases contain 17 attachments. The Windows archive includes `start_shared.ps1`. [Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815588) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815342)

## v0.20.0-beta.6 · Coordinator replicas and standby prefetch (public beta)

2026-12-30 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [images.txt](docs/releases/v0.20.0-beta.6/images.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.6/SHA256SUMS)

The four GHCR images for Gateway, Coordinator, Agent and Demo are Linux amd64 CPU builds. RTX 3070 tests used a separately built CUDA agent. Cosign signatures and SPDX attestations passed verification for all four images. With the official builds, the standby answered 1.787 s after we stopped the primary agent. [Four recovery trials](PROGRESS.en.md)

Fixed inflated free VRAM when WSL containers could not locate the driver utility. A gateway now reserves each GPU UUID at most once. The [Qwen3-8B test](PROGRESS.en.md) placed 26 layers on CPU and 10 plus output on GPU, then released both reservations.

The selected agent fetches missing GGUF files from the gateway over the enrolled TLS session. Operators can also prefetch the file to a specific standby from the Models page. Co-located workers use their agent-managed loopback RPC endpoints.

Added targeted standby prefetch to the admin API and Web UI. A recovered remote GPU server skips the initial warmup. In the [RTX 3070 trials](PROGRESS.en.md), the first complete reply took 19.897 s after CUDA worker loss and 10.758 s after llama-server loss (one trial each).

Earlier local build on Rocky-9 WSL, one physical host, two rootless Podman CPU agents, llama.cpp b9400, stories15M (98,357,920 bytes). Neither agent mounted the gateway model directory. Stopping pod-cpu moved the coordinator to backup and yielded a completed guest HTTPS response in 2 s. Killing llama-server on backup yielded a completed response in 3 s. Single runs with polling. Cold copy on backup took 640.7 ms. Warm cache preparation took 0.260 ms, excluding server load and generation. Independent sha256sum matched the source on both volumes. Go tests, vet and targeted race tests passed. Not a GPU performance comparison or a physical LAN test.

## v0.20.0-beta.5 · Worker-hosted coordinator (local build)

Compose places llama-server on an enrolled agent. The gateway selects the eligible allocated host with the largest combined layer count, breaking ties by host ID. The Models view shows coordinator_host. Each eligible node needs the same GGUF in /models. The agent verifies SHA-256 before launching.

Rocky-9 WSL rootless Podman, one physical Ryzen 7 5800X host. Qwen3-8B Q4_K_M, 1024 context, CUDA RPC runtime b13728 (3aac6b710). CPU 30 layers (4142 MiB reserved), RTX 3070 CUDA0 six layers plus output (1725 MiB reserved). Coordinator pod-3070. 22 input / 5 output tokens, KIKI OK, HTTP 200 in 3.228 s, 4.09 generated tokens/s. The GPU worker restarted in 3 s. After SIGKILL, time through the next completed HTTP 200 including polling was 69 s for the CUDA worker and 263 s for llama-server, one trial each. The latter request itself took 87.94 s. WSL commands intermittently timed out (0x8007274c). WSL was not restarted. Go tests, vet and JS syntax checks passed. No separate physical host or LAN throughput test.

## v0.20.0-beta.4 · Coordinator split

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

Public image test on Rocky-9 WSL. All four anonymous pulls matched the signed digests and attached SPDX inventories matched their attestations. Fresh deployment ran stories15M via TLS RPC on six CPU layers plus output (194 MiB). After separate SIGKILLs, the first successful HTTPS inference was observed after 4 s for Coordinator, 6 s for Agent, 7 s for Gateway and 4 s for Demo. One trial each, including polling. Both releases have 15 assets. Windows and Linux archive signatures were verified with OpenSSL. No WSL restart.

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989687) · [Linux + Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989556)

The container gateway runs without llama.cpp or a GPU. A separate coordinator owns llama-server. All model layers and output use RPC workers. Native mode still supports a local runtime.

## v0.20.0-beta.3 · Published containers

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3)

Public linux/amd64 images for gateway, agent and demo. Verified anonymous Podman pulls against all three signed digests and ran HTTPS inference from a clean deployment. Syft SPDX inventories contain 117, 119 and 3 entries respectively. Both releases include 14 files with binary signatures, SBOMs and verification records.

[Docker Compose / Cosign](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429490456) · [Linux / Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429052773)

## v0.20.0-beta.2 · Public beta

Added [secure enrollment](BETA.en.md), TLS 1.3 RPC, per-node connection status and immediate revocation. Verified Windows CPU inference and Chrome controls. [Release](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.2)

**v0.20.0-beta.1 · Apache-2.0** — Detached signatures cover the artifacts from [GitHub Actions #52228412789](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52228412789). Place both CI archives beside [SHA256SUMS](docs/releases/v0.20.0-beta.1/SHA256SUMS) and the verification files, then run the command below. Windows Authenticode is not included.

`python scripts/verify_release.py docs/releases/v0.20.0-beta.1 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709`

## v0.20.0-beta.1 · [First public beta](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.1)

Added [one-command startup](BETA.en.md), runtime verification, UI version, Windows and Linux amd64 packaging and SHA256SUMS. Build with `python scripts/package_beta.py`. Models and llama.cpp are distributed separately.

[Overview](README.en.md) · [Architecture](ARCHITECTURE.en.md) · [Progress](PROGRESS.en.md) · [Roadmap](TODO.en.md) · [Releases](RELEASES.en.md)

This history groups changes recorded through December 27, 2026 in the [development log](PROGRESS.en.md). These records predate Git initialization. **The v0.x numbers are provisional development milestones.** Dates refer to implementation or testing. Public release dates remain unconfirmed.

## v0.17.0 · RPC preflight and automatic rollback

Bidirectional RPC checks precede activation. Failed synchronization, RPC enumeration or optional canary inference restores the previous release. The Web UI shows the latest 50 records. [JSON](docs/measurements/2026-12-28-rpc017.json)

## v0.16.0 · Central Runtime Registry

The gateway distributes packages to automatically synchronized workers. The Web UI supports release selection, compatibility status, retries and rollback. Six RPC split inference trials passed across native Windows and Podman. [JSON](docs/measurements/2026-12-28-registry016.json)

## v0.15.0 · Runtime Manager

Added per-node package selection, SHA-256 verification and installation, plus update and rollback controls in Workers. Verified CPU/Vulkan and CPU/CUDA RPC inference. [Results](PROGRESS.en.md)

## v0.14.0 · Podman inference images and Quadlet

Added CPU, NVIDIA CDI and WSL GPU deployment profiles and full-replica workers. Verified CPU and RTX 3070 inference and container recovery on Rocky 9. [Test results](PROGRESS.en.md)

## v0.13.0 · Shared node cache and automatic recovery

Added node disk controls and deployment, persistent worker and GPU policies, and automatic agent restart. Two Windows replicas shared one file and recovered in 9.357 s. The optional Podman image passed registration testing. [JSON](docs/measurements/2026-12-27-agent013.json)

## v0.12.0 · Node-managed workers

December 27, 2026

- Added automatic CPU and GPU worker launch and restart, host RAM and per-GPU VRAM reservation ceilings, GPU policy and start/stop controls.
- Both CPU and GPU models recovered within 11.64 seconds in the [simultaneous failure test](docs/measurements/2026-12-27-agent012.json).

## v0.11.0 · Node Agent

December 27, 2026

- Added kiki-agent for automatic CPU, RAM, GPU and VRAM discovery and gateway registration. The Workers view links physical nodes to existing workers.
- [Windows tests](PROGRESS.en.md) confirmed automatic registration after delayed gateway startup and eight-token inference on an existing worker after agent expiry.

## v0.10.0 · Automatic retesting and recovery

December 27, 2026

- Once a hold expires and the gateway is idle, it compares the baseline with a temporary replica. If performance recovers, the gateway clears the hold and releases the trial replica. Subsequent user demand triggers scaling.
- The console shows the schedule, measurement phase, verdict and history. CPU workers now accept `-rpc-threads`.
- Two local CPU workers running Qwen3-8B completed a full six-hour hold. The probe started at 17:04:58 KST and cleared the hold at 17:06:30.

| Test | Requests/s with 1 → 2 replicas | Decision |
|---|---|---|
| [CPU contention](docs/measurements/2026-12-27-qwen-long-degrade.json) | 0.121 → 0.059 | Rolled back for six hours. 10 of 20 requests received HTTP 429. |
| [Idle retest](docs/measurements/2026-12-27-qwen-long-recover.json) | 0.196 → 0.293 | Cleared the hold after throughput rose 49.3%, even though service P95 rose from 5.28 to 7.25 seconds. |
| [New demand](docs/measurements/2026-12-27-qwen-long-burst.json) | 0.236 → 0.354 | All 14 succeeded. Kept both replicas. |
| [Original load repeated](docs/measurements/2026-12-27-qwen-long-repeat.json) | 0.238 → 0.339 | All 20 succeeded. Returned to one replica when idle. |

## v0.9.0 · Scaling history and retest controls

December 27, 2026

- Saved before-and-after throughput and latency by model and physical device. Holds survive gateway restarts.
- Adjusted hold duration to the severity and frequency of regressions. Operators can clear a hold or generate an immediate comparison workload from the console.

## v0.8.0 · Operations console and worker links

December 25–26, 2026

- Added round-trip time and effective transfer speed to placement decisions. [Two local CPU workers ran 18 layers each](docs/measurements/2026-12-25-network-run.json).
- Replaced sample data with live APIs across [desktop](docs/measurements/2026-12-26-gateway.png) and [mobile](docs/measurements/2026-12-26-gateway-mobile.png) views. Browser regression tests covered cache management, worker recovery and scaling.

## v0.7.0 · Request queues and performance-aware scaling

December 24, 2026

- Added scale-out under queue pressure and scale-in after inactivity. The gateway identifies shared CPUs and GPUs and rolls back harmful scale-outs.
- Routing uses observed token counts and device performance to predict completion times. Model profiles and prediction errors persist across restarts.

## v0.6.0 · Automatic CPU and GPU placement

December 23–24, 2026

- Visualized layer ranges by device. Benchmarks and free memory guide placement.
- Verified transitions in both directions using a temporary replica. New traffic switches when ready and old reservations remain until active requests finish.
- With Qwen3-8B on a local RTX 3070, median generation rates for 0, 9, 18, 27 and 36 GPU layers were 2.34, 5.85, 8.94, 16.68 and 38.05 tokens/s respectively.

## v0.5.0 · Service controller and cluster topology

December 22, 2026

- Deploy model files to selected workers and serve them through a shared endpoint.
- Inspect splits, replicas and worker relationships. Workers can restart automatically and the gateway retains failure and recovery events.
- Check free disk space, set worker cache budgets and remove unused files.

## v0.4.0 · Multiple models and streaming failover

- Added independent reservations, recovery and chat sessions per model and load balancing across replicas.
- A replacement replica regenerates and compares the emitted prefix to avoid duplicate text. In a fixed-input Qwen3-8B test, all 116 characters matched the uninterrupted response.

## v0.3.0 · Web console and conversation recovery

- Added worker, model, cache and recovery views alongside streaming chat. Trusted local access can skip token entry.
- Saved conversations and launch settings. After restart, late worker registration triggers reservation and restoration so existing chats can continue.

## v0.2.0 · Model storage and failure recovery

- Estimated memory from GGUF metadata. Linked server startup and shutdown to resource reservations. Reallocated and restarted models after worker failure.
- Added downloads, SHA-256 verification, disk caching, Hugging Face authentication and resumable transfers.

## v0.1.0 · Go gateway and worker

Initial implementation on December 18, 2026

- Connected a Go gateway and workers to llama.cpp RPC. Assigned layers according to available memory and implemented reservation and release.

## Validation scope

Tests cover local CPU splits and a CPU paired with an RTX 3070. A physical LAN, heterogeneous GPUs and live private Hugging Face downloads remain open. See the [overview](README.en.md), [architecture](ARCHITECTURE.en.md) and [roadmap](TODO.en.md).
