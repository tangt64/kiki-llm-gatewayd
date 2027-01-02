# KIKI LLM Gateway roadmap

[한국어](TODO.md) · **English**

## v0.20.0-beta.9 · Release gate

- [x] Deploy Dustbox streaming, the queue and session quotas, performance metrics, connection history and chat restoration.
- [ ] Reconcile the 24-hour summary with both progress documents.
- [ ] Verify Windows and Linux packages, signatures, checksums, five GHCR images and SBOMs, then publish on GitHub and Gitea.
- Pause after publishing beta.9. A stable release date has not been set.

## v0.20.0-beta.8 · Layer and GPU inspection on a shared Windows server (public beta)

- [x] Verify Qwen3-8B block count, RTX 3070 Vulkan backend, absence of CUDA and process memory.
- [x] Test real chat, relay outage and recovery, and restore the conversation after a gateway restart.
- [x] Publish five beta.8 images with Cosign signatures and SPDX SBOMs. Verify all 34 anonymous downloads across both releases. [Record](PROGRESS.en.md)
- [ ] Confirm actual device counts and output assignment from detailed logs at the next scheduled start. Keep the current shared server running.

## v0.20.0-beta.7 · Shared Windows server and CUDA agent (public beta)

- [x] Configure the CUDA observer image without llama.cpp, detect RTX 3070 and verify Podman restart.
- [x] Verify regular and streaming Qwen3-8B chat, persistence and inference during observation loss using the existing Windows server.
- [ ] Validate real CPU/GPU layer placement and CUDA inference when observable on the shared server. Preserve service and avoid duplicate runtimes.
- [x] Publish beta.7, verify signatures, SBOMs and anonymous downloads for five images, and check all 34 attachments across both releases. [Record](PROGRESS.en.md)

## v0.20.0-beta.6 · Coordinator replicas and standby prefetch (public beta)

- [x] Publish four GHCR images, verify Cosign and SPDX, run Podman inference and four recovery trials, and compare all 15 public downloads on each forge. [Results](PROGRESS.en.md)
- [x] On-demand TLS replication, verified cache reuse and recovery on two CPU containers.
- [x] Prefetch Qwen3-8B on demand, verify cache reuse and test CPU coordinator recovery.
- [x] Compare beta.5 and beta.6 readiness and first complete response with the same RTX 3070, model, split and request.
- [x] Reconcile WSL driver memory, prevent duplicate UUID reservations and verify automatic RTX 3070 placement, rejection, release and UI.
- [ ] Validate UUID mapping on identical physical cards, repeat under controlled load and test physical LAN failover.

## v0.20.0-beta.5 · Worker-hosted coordinator (local build)

- [x] Automatic placement and Qwen3-8B split recovery on local Podman.
- [ ] Multi-host failover, cache replication, sustained throughput and recovery latency.

## v0.20.0-beta.4 · Coordinator split

- [x] GHCR × 4 · Cosign · SPDX · Podman · GitHub · Gitea

- [x] Separate coordinator and bounded placement retries.
- [ ] Test cross-host RPC, GPU and host boot. Measure relay overhead and large-model placement retries.

## v0.20.0-beta.3 · Published containers

- [x] Docker Compose, Podman, GHCR, Cosign, SPDX
- [ ] Quadlet boot recovery, GPU tests and initial placement race.

## P0 follow-up

- [x] CPU RPC auto threads (1–2), heartbeat grace and isolated chat process. See PROGRESS and BETA.
- [ ] Validate prolonged saturation and hard disconnects with the new 20 s expiry (previously 8 s). Verify OS quotas and perimeter controls on a dedicated external host.

## Certificate operations

- [x] Automatic server issuance and renewal, single-token join and console expiry display
- [ ] Rehearse root CA replacement and multi-host failure recovery

## v0.20.0-beta.2

- [x] Host-bound enrollment, reverse TLS 1.3 RPC and security UI tests
- [ ] Test physical network outages, reconnects and certificate rotation
- [ ] Scope direct deployment and central runtime sync for enrolled nodes

## Before distributing v0.20.0-beta.1

- [x] Apache-2.0, third-party notices and detached signatures
- [x] GitHub Actions on Ubuntu 24.04 and Podman CPU inference
- [ ] Run extended recovery tests across physical nodes.

[Overview](README.en.md) · [Architecture](ARCHITECTURE.en.md) · [Progress](PROGRESS.en.md) · [Roadmap](TODO.en.md) · [Releases](RELEASES.en.md)

Our capacity goal is to generate a complete answer with one model that cannot fit on either GPU alone, using two physical PCs. The [five local Qwen3-8B configurations](PROGRESS.en.md) establish a baseline. Implementation started on December 18 while the second GPU host was unavailable.

| P1 outcome | Evidence required |
|---|---|
| Connected | The remote device registers. Placement still needs verification. |
| Split verified | Both physical GPUs execute layers of the same model and a request completes. |
| Capacity extended | Neither GPU fits the full model alone. All repeating layers and output reside on GPUs. Verify KV placement and rule out system RAM fallback. |
| Partial | Inference completes with CPU layers or spill into system memory. |
| Inconclusive or failed | Evidence is missing or load errors, inference failures or damaged output recur. Keep logs and causes. |

## Immediate work

- [x] Automate CPU-only and 9/18/27/36 GPU-layer benchmarks and recommend a configuration.
- [ ] Measure streaming time to first token and peak VRAM separately from reservations.
- [ ] Test concurrent disk reservations, low-space warnings and simultaneous launch failures. Use the Xeon for networking and a second GPU host for capacity tests.

## P0 · Establish test conditions


### P0-1 · Inventory and connectivity

- [x] Record host A's OS, CPU, GPU, drivers, free RAM and storage.
- [x] Measure RTX 3070 memory use and utilization under existing load.
- [x] Connect a loopback CPU worker and check RPC operation.
- [ ] Remeasure idle VRAM and leave headroom for the owner's applications.
- [ ] Inventory host B's OS, CPU instructions, RAM and disk. Record CPU-only work separately.
- [ ] Restrict RPC to the coordinator on an isolated network. Measure RTT and throughput both ways.
- [ ] Record the second GPU's vendor, generation, driver and available memory before choosing a pair.

### P0-2 · Single-device baseline

- [x] Identify the locally cached Qwen3-8B Q4_K_M artifact.
- [x] Measure native CPU and local CPU RPC performance.
- [x] Compare full and partial Vulkan offload with identical requests.
- [x] Split one model across a CPU worker and local GPU.
- [ ] Pin the same llama.cpp commit on both hosts and record backend and RPC versions. Follow the [experiment](ARCHITECTURE.en.md).
- [ ] Choose a small control model and a [capacity target](docs/feasibility.ko.md). Check GGUF hashes on both machines.
- [x] Fix the baseline at context 4,096, concurrency one and FP16 KV.
- [ ] Run the same model and input independently on both GPUs.

## P1 · Run one model across two PCs


### P1-1 · Establish participation

- [ ] Start RPC with B's actual GPU name. Verify both local and remote devices on A.
- [ ] Force the control model across both GPUs. Verify layer placement, model and KV buffers, simultaneous activity and a complete streamed response.

### P1-2 · Exceed individual GPU capacity

- [ ] Run the target separately on each GPU and establish memory as the reason full offload fails.
- [ ] Select a larger model if it fits either card. Resolve driver or unsupported-operation errors first.
- [ ] Split across two devices, adding a third if needed. Compare automatic and manual placement, actual layer counts, system RAM and peak VRAM.
- [ ] Reload at least twice and complete at least three requests per load. Check known answers and long prompts.

## P2 · Performance and cost

- [ ] Compare the same GGUF on local GPU plus RAM, two hosts and optionally three. Log input and output lengths, context and cache state.
- [ ] Separate cold and warm remote cache loads. Exclude the first inference after loading and repeat under identical conditions.
- [ ] Measure time to first token, prefill and decode rates, failures, total Wh and Wh per 1,000 successful output tokens.
- [ ] Compare assigning more layers to faster hardware against dropping the slowest device. Collect transfer volumes, RTT and GPU utilization.
- [ ] Stop one worker deliberately. Time detection, stream termination, cleanup and restart.

## P3 · Gateway implementation and operations


### Core runtime

- [x] Build and test Go gateway and worker binaries.
- [x] Separate administrative and inference tokens. Register workers via heartbeats and expire stale workers.
- [x] Proxy model listings and SSE responses to a configured upstream.
- [x] Register a local CPU RPC worker and test a mock upstream.
- [x] Verify real llama-server inference with Qwen3-8B.
- [x] Plan splits from available memory, layer weights, output and per-device overhead.
- [x] Reserve devices exclusively and handle duplicate requests and release.
- [x] Read actual CPU RAM and validate generated runtime arguments.
- [x] Estimate per-layer GGUF weights and FP16 KV memory.
- [x] Connect reservation, launch, readiness, shutdown and release.
- [x] Test Qwen3-8B estimation, startup and invalid inputs.
- [x] Recover reservations after worker loss or model process exit.
- [x] Exercise CPU worker A-to-B failover and loss of all workers.
- [x] Separate heartbeats from telemetry and exclude stale readings.
- [x] Shorten heartbeat and expiry delays and notify the gateway on exit.
- [x] Kill an RPC child during streaming and verify recovery.

### Downloads and cache

- [x] Support public GGUF downloads with size, SHA-256 and format checks.
- [x] Limit cache usage and reserve space for active transfers.
- [x] Verify a real public GGUF against the publisher's hash.
- [x] Authenticate private Hugging Face requests and restrict credential forwarding.
- [x] Restore, reserve, delete and evict partial files.
- [x] Interrupt a Windows download, restart and resume with HTTP Range.
- [x] Mock private authentication and check CDN credential isolation.
- [ ] Verify live downloads with authorized private repository access when available.

### Console, sessions and models

- [x] Embed the administrative UI and authenticate management operations.
- [x] Expose download, resume, verification and deletion.
- [x] Exercise public downloads and model operations in Chrome.
- [x] Implement chat with a separate inference token and SSE.
- [x] Test Qwen3-8B CPU streaming and failure handling in Chrome.
- [x] Create, select, rename and delete saved chats.
- [x] Force a gateway restart and continue a saved conversation in Chrome.
- [x] Persist launch settings and restore managed models.
- [x] Test a Windows gateway crash and delayed worker registration.
- [x] Keep cached models pinned during restoration and handle failed restarts.
- [x] Isolate model runtimes, ports, inference concurrency and recovery.
- [x] Account for shared host RAM and device and RPC identity.
- [x] Run stories15M and Qwen3-8B concurrently.
- [ ] Validate failover across physical hosts and GPUs.
- [ ] Calibrate estimates and speed predictions against individual GPU measurements.

### Integration and operations

- [ ] Decide what to reuse from [Ollama Cluster](https://github.com/borism/ollama-cluster) and [LocalAI](https://localai.io/docs/administration/p2p-model-split/).
- [x] Implement worker registration, shared-token authentication, status reporting and lifecycle management.
- [ ] Block new work on an individual GPU and drain active inference.
- [ ] Choose the main host and placement from memory and measured performance across hosts.
- [x] Implement approved downloads, hash verification and disk caching.
- [x] Expose GET /v1/models and streaming POST /v1/chat/completions.
- [ ] Exercise authentication, cancellation and concurrency limits across hosts.
- [ ] Test worker loss, duplicate reservations and load failure across hosts.

## Further work

- [ ] Define how to handle queued and active work when a user reclaims a GPU.
- [x] Reserve replicas independently, distribute requests and fail over.
- [ ] Revisit placement with measured heterogeneous GPU results.
- [x] Fail over midstream and compare previously emitted text.

## Console checks

- [x] Separate the four management views and show real CPU worker memory.
- [ ] Validate device-specific VRAM on heterogeneous GPUs across hosts.

## Cluster topology

- [x] Account for per-worker CPU budgets and shared host RAM.
- [x] Use three CPU workers to interrupt a split replica and continue on a healthy one.
- [x] Persist events so a new tab shows past failures.
- [ ] Move a split replica to a spare worker on another host and test heterogeneous GPUs.
- [x] Display the service endpoint and replica assignments.
- [x] Verify automatic worker restart and event restoration across gateway restart.
- [ ] Measure load, RPC bandwidth and gateway process and memory limits on 100 physical hosts.

## Direct worker deployment

- [x] Select workers and a GGUF, copy per job and verify SHA-256.
- [x] Run independent llama-server instances, round-robin requests and stream through one service on three CPU replicas.
- [x] Preflight worker disk space, enforce cache limits and reclaim unused files.
- [ ] Add per-worker authentication and encrypted transfers. Test redeployment and recovery on distinct machines.
- [ ] Investigate Windows commit exhaustion and startup failures during concurrent loading.
- [ ] Coordinate concurrent reservations on shared disks and expose OS disk pressure.
- [x] Compare CPU-only Qwen3-8B with an 18 CPU / 18 GPU split.

### Measurement-based scheduling

- [x] Use the latest benchmark and free worker capacity to explain and execute placement.
- [x] Confirm CPU fallback for Qwen3-8B under low VRAM.
- [ ] Verify automatic partial and full offload when GPU memory permits.
- [ ] Keep benchmark histories by file hash and hardware and refresh stale results.

### Live relocation

- [x] Check GPU headroom, require repeated candidates and drain inference.
- [x] Test Qwen3-8B CPU → GPU → CPU transitions.
- [ ] Improve sequential migration of multiple replicas and the request queue.
- [ ] Measure partial transitions and differences in recovered VRAM across hosts.

### Replica transitions

- [x] Prepare a temporary replica and redirect new requests after readiness.
- [x] Verify streaming and ordinary traffic during transitions in both directions.
- [x] Check queue order and wait bounds during replica preparation.
- [ ] Test partially overlapping placements and cross-host transitions.

### Queues and autoscaling

- [x] Implement per-model FIFO, saturation, cancellation and worker-aware routing.
- [x] Configure replica bounds and queue-driven expansion and idle contraction.
- [x] Display live traffic and test 16 concurrent Qwen3-8B requests.
- [ ] Compare fixed replicas on independent hosts and check for recurring HTTP 503 errors over time.
- [ ] Refine prompt and output cost estimates and policy for long waits.

### Shared devices

- [x] Group CPUs by host and identify GPUs by UUID or override.
- [x] Compare four requests per configuration and drain harmful additions.
- [x] Route by estimated completion time and show the decision in the UI.
- [ ] Verify CUDA and Vulkan aliases and identical GPU models by UUID.
- [x] Use observed token counts and output lengths for mixed workloads.
- [ ] Increase samples on independent and shared hardware to validate thresholds.

### Persistent performance learning

- [x] Collect actual token usage for ordinary and streaming requests and track recent route performance.
- [x] Verify cumulative statistics and first-request prediction after restart.
- [x] Show model filters, worker and physical device profiles and prediction errors.
- [ ] Measure errors with long contexts, other quantizations and mixed GPUs.
- [x] Detect changed contents when a filename is reused.

### Network costs and model identity

- [x] Measure directional links between configured peers and expire stale readings.
- [x] Compare six routes on three CPU workers and run Qwen3-8B.
- [x] Bind profiles and benchmarks to GGUF SHA-256.
- [ ] Compare HTTP link estimates with actual RPC bytes on two hosts.
- [ ] Run a target exceeding individual VRAM limits across different GPUs.

## 2026-12-26 · Xeon LAN

- [x] Prepare the KIKI OS placement draft and check real local VRAM.
- [ ] Once reachable, inventory Xeon instructions, RAM and both RPC versions. Confirm distinct physical hosts on a trusted private path.
- [ ] Verify 18 CPU layers and 18 GPU layers plus output when VRAM permits. Inspect remote readiness and link status.
- [ ] Compare local and LAN conditions with context 2,048, input 35, output 64, cache off and seed 42. Warm up once and measure at least three times. Log first token, tokens/s, duration, RTT, MiB/s, NIC traffic and CPU/GPU use separately from loopback.

## 2026-12-26 · Operations UI

- [x] Replace sample views with a live overview and eleven detail pages.
- [x] Verify device registration, CPU splitting and restart recovery.
- [x] Run browser regressions for authentication, navigation and worker loss.
- [x] Isolate download, cache deletion, fault injection and autoscaling tests.
- [x] Check HTTP 422 for bad hashes, reservation cleanup and supervisor recovery.
- [x] Fix test assumptions about replica order, empty views and waiting.

## 2026-12-27 · Device-specific scaling

- [x] Save comparisons and suppress repeated regressions after restart.
- [x] Display decisions, supporting evidence and expiry times.
- [x] Run 40 requests on a shared CPU and verify restart behavior.
- [ ] Measure alternative selection on distinct hosts and GPUs and review hold lengths.

## 2026-12-27 · Adaptive holds

- [x] Use severity and consecutive regressions within seven days.
- [x] Support manual release and device-specific retesting.
- [x] Run four cycles totaling 80 requests on two CPU workers.

## 2026-12-27 · Immediate workload tests

- [x] Generate a test workload from the console without waiting for users.
- [x] Clear recovered holds, extend repeated regressions and release trial replicas.
- [x] Test Chrome and the admin API and cover automatic release.
- [ ] Measure recovery and automatic release on a separate physical device.

## 2026-12-27 · Scheduled idle retests

- [x] Wait for 20 seconds of gateway-wide inactivity after expiry.
- [x] Prioritize user requests and retry after returning to idle.
- [x] Use a controlled expiry to check the schedule, progress and result in Chrome.
- [ ] Verify automatic release and extended operation on independent devices.

### Local CPU contention

- [x] Control RPC threads and reproduce rollback on shared logical CPUs.
- [x] Separate CPU sets and test automatic release on a copy with an earlier expiry.
- [x] Distribute new traffic across two replicas and scale in after inactivity.
- [ ] Repeat full-duration holds on separate hardware.

### Qwen3-8B with real elapsed time

- [x] Verify a full six-hour hold, automatic idle retest, release and demand-driven expansion on two CPU workers.
- [ ] Evaluate ways to reduce 90-second queue timeouts during contention and loading.
- [ ] Keep physical-device and LAN tests at lower priority.

## v0.11.0 · Node Agent

- [x] Discover CPU, RAM, GPU and VRAM, register periodically, expire stale reports and display nodes in Workers.
- [x] Verify retry before gateway startup and legacy inference during agent downtime on Windows.
- [ ] Check discovery and backend aliases on Linux hardware and non-NVIDIA GPUs.
- [x] Implement automatic worker launch and node-level resource management in v0.12.0.

## v0.12.0 · Node management

- [x] Launch CPU and GPU workers and verify restart and model recovery after forced termination.
- [x] Verify host RAM and per-GPU ceilings, busy-worker protection, UI controls and GPU policy.
- [ ] Test multiple GPU aliases, identical GPUs, Linux hardware and multiple physical nodes.
- [x] Persist UI policies across simultaneous gateway and agent restarts.

## v0.13.0 · Node management

- [x] Shared cache, download deduplication, saved worker settings, supervisor and node deployment UI
- [ ] Validate container GPU inference and recovery across host reboots

## v0.14.0 · Automatic recovery

- [x] Podman CPU and WSL CUDA inference, forced container exit and service startup tests
- [ ] Test real host reboot, native Linux NVIDIA CDI and larger models

## v0.15.0 · Runtime management

- [x] Trusted catalog installation, verification, update and rollback, native and Podman RPC splits
- [ ] Test different upstream releases and separate LAN hosts, preflight gateway RPC compatibility
- [ ] Signed remote catalogs and old runtime storage management

## v0.16.0 · Release management

- [x] Central distribution, automatic synchronization, compatibility display and RPC rollout trials in two environments
- [ ] Different upstream builds, heterogeneous nodes on one gateway and RPC protocol preflight

## v0.17.0 · Rollout safeguards

- [x] Cross-build bidirectional RPC checks, automatic rollback, durable history and trials in two environments
- [ ] Test concurrent rollout and network loss on separate physical hosts
- [ ] Per-device canaries and numerical comparisons
