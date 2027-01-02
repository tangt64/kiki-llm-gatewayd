# KIKI LLM Gateway v0.20.0-beta.9
[한국어](BETA.md) · English

This public evaluation beta runs GGUF models on one development PC. Production, public Internet access and performance across physical hosts remain outside the tested scope.

## Build and run with Podman

Use Linux amd64 with Podman, Bash, curl, OpenSSL and Python 3. Building from source also requires Go 1.24+ and a C compiler. The managed demo needs a Podman Compose provider.

```bash
bash deploy/podman.sh build
```

This builds five images for the current source version. They are `localhost/kiki-gateway`, `kiki-coordinator`, `kiki-agent`, `kiki-agent-cuda` and `kiki-demo`. Their definitions are in `deploy/Containerfile.*`. The CUDA Agent image observes an existing inference server. After publication, extract the Linux archive and pull the images with the commands below. Its bundled `deploy/podman.sh` defaults to GHCR and the packaged version. From a source checkout, set `PREFIX=ghcr.io/tangt64 TAG=<published-version>` to select the same images.

```bash
for role in gateway coordinator agent agent-cuda demo; do
  podman pull "ghcr.io/tangt64/kiki-$role:v0.20.0-beta.9"
done
```

### Connect to an existing llama.cpp server

```bash
KIKI_SHARED_PORT=19328 KIKI_LLAMA_PORT=19326 \
  KIKI_SHARED_MODEL=Qwen3-8B bash deploy/podman.sh shared-up
bash deploy/podman.sh shared-status
bash deploy/podman.sh shared-down
```

The Gateway UI opens on [loopback port 19328](http://127.0.0.1:19328/). This starts the Gateway and uses the existing llama.cpp instance. llama.cpp must be reachable on the loopback interface of the **same Linux host running Podman**. For an existing Windows llama.cpp server, use `start_shared.ps1` below. `shared-down` removes the Gateway container and keeps its chat volume.

### Managed CPU demo on a separate Linux deployment

```bash
bash deploy/podman.sh demo-init "$HOME/kiki-demo" /path/to/your-model.gguf
bash deploy/podman.sh demo-up "$HOME/kiki-demo"
bash deploy/podman.sh demo-status "$HOME/kiki-demo"
bash deploy/podman.sh demo-down "$HOME/kiki-demo"
```

Provide a new directory and a GGUF you are authorized to use. The first startup creates dedicated credentials, certificates and agent enrollment settings. The demo opens on [loopback HTTPS port 29443](https://127.0.0.1:29443/). Its token is in `demo.env` in the private working directory. This managed demo is intended for a separate deployment that needs its own inference runtime. Running `demo-up` after shutdown reuses the state volumes.

## v0.20.0-beta.8 · Layer and GPU inspection on a shared Windows server (public beta)

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.8/SHA256SUMS)

Download both archives, four detached signatures, `beta-public.pem`, `release.json` and `SHA256SUMS` into one directory. Verify from the source root with Python 3 and OpenSSL.

```bash
python3 scripts/verify_release.py /path/to/downloads 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709
```

For the existing Windows server, check `/health` and `/v1/models` at `http://127.0.0.1:19326` first. Use PowerShell 7.4 or later and choose one launch method. With the verified Windows archive, run the following from the extracted directory. Replace the sample paths with the server’s actual startup log and GGUF. This starts only the gateway. Do not run the full Compose stack for shared mode.

```powershell
./start_shared.ps1 -ServerLog 'C:\logs\model.err' -GGUF 'C:\models\Qwen3-8B-Q4_K_M.gguf'
```

For a source build, run these commands from the repository root.

```powershell
go build -o bin/kiki-beta8.exe ./cmd/kiki-gatewayd
./scripts/start_shared.ps1 -Gateway ./bin/kiki-beta8.exe -State ./bin/shared8 -Port 19328 -ServerLog 'C:\logs\model.err' -GGUF 'C:\models\Qwen3-8B-Q4_K_M.gguf'
```

[Layer view](http://127.0.0.1:19328/#/layers) · [Chat](http://127.0.0.1:19328/#/chat). Both `-ServerLog` and `-GGUF` are optional. Use a dedicated log created within five seconds of the current process start. The log must identify the same model path and listener, successful loading and actual offload. If detail is missing, enable detailed logging at the next scheduled server start. Leave the running server intact. The CUDA observer container is optional for card-wide memory readings.

To exercise the real Qwen3-8B connection path, run `python scripts/test_shared_recovery.py ./bin/kiki-beta8.exe`. It creates only a temporary gateway and loopback relay and makes two successful inference requests.

### Optional CUDA observer

For card-wide memory, use the same checkout as Windows and download `images.txt` from the release into the source root. These commands verify all five signatures and attestations and start only the observer. If an observer is already running, pass its existing `cuda.json` path to `-Report` on Windows.

```bash
set -euo pipefail
identity=https://github.com/tangt64/kiki-llm-gatewayd/.github/workflows/images.yml@refs/tags/v0.20.0-beta.8
opts=(--certificate-identity "$identity" --certificate-oidc-issuer https://token.actions.githubusercontent.com)
export KIKI_CUDA_IMAGE=ghcr.io/tangt64/kiki-agent-cuda@sha256:516e9db6027138ca7fd18b90e8b641ab226a0b88f419d065bb6fb160c80d5b66
grep -Fxq "$KIKI_CUDA_IMAGE" images.txt
while read -r ref; do
  cosign verify "${opts[@]}" "$ref"
  cosign verify-attestation "${opts[@]}" --type spdxjson "$ref"
done < images.txt
export KIKI_UID=$(id -u) KIKI_GID=$(id -g) KIKI_REPORT_DIR="$PWD/bin/cuda-report"
mkdir -p "$KIKI_REPORT_DIR"
podman-compose -p kikicuda8 -f deploy/compose.cuda-agent.yaml up -d
```

## v0.20.0-beta.7 · Shared Windows server and CUDA agent (public beta)

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.7/SHA256SUMS)

The local UI and API share the existing Windows `Qwen3-8B` server. Podman runs `kiki-agent-cuda` to observe GPU devices and VRAM only. This image contains no llama.cpp or weights and cannot change inference layer placement.

For shared mode, skip the full beta.6 stack, bootstrap and runtime builds below. Place both archives, all `*.sig` files, `SHA256SUMS`, `release.json` and `beta-public.pem` from the release in one directory. Verify from the source checkout using Python 3 and OpenSSL.

```bash
python3 scripts/verify_release.py /path/to/downloads 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709
```

The existing Windows endpoint must respond to `http://127.0.0.1:19326/health` and `/v1/models`. Use PowerShell 7.4 or later. From the extracted Windows archive, run `./start_shared.ps1` once. It starts only the gateway. If building from source instead, run the following from the repository root.

```powershell
go build -o bin/kiki-gatewayd.exe ./cmd/kiki-gatewayd
./scripts/start_shared.ps1 -Gateway ./bin/kiki-gatewayd.exe
```

Use the [chat UI](http://127.0.0.1:19327/#/chat) locally. Never expose it through a reverse proxy. For optional GPU reporting, use the WSL NVIDIA driver, Podman, podman-compose and Cosign in the same project folder as Windows. The following commands start only the observer by verified digest.

```bash
set -euo pipefail
export KIKI_CUDA_IMAGE=ghcr.io/tangt64/kiki-agent-cuda@sha256:9e997ccf17155ed2313036c481420bf9dcebb54f3173c42bd7a051479a433076
identity=https://github.com/tangt64/kiki-llm-gatewayd/.github/workflows/images.yml@refs/tags/v0.20.0-beta.7
opts=(--certificate-identity "$identity" --certificate-oidc-issuer https://token.actions.githubusercontent.com)
cosign verify "${opts[@]}" "$KIKI_CUDA_IMAGE"
cosign verify-attestation "${opts[@]}" --type spdxjson "$KIKI_CUDA_IMAGE"
export KIKI_UID=$(id -u) KIKI_GID=$(id -g) KIKI_REPORT_DIR="$PWD/bin/cuda-report"
mkdir -p "$KIKI_REPORT_DIR"
podman-compose -p kikicuda7 -f deploy/compose.cuda-agent.yaml up -d
```

The Windows launcher’s `-Report` argument must point to the same file as `$KIKI_REPORT_DIR/cuda.json` in WSL. Share only the dedicated report directory. To verify all five images, use the third field from each row of `roles.txt` as the image reference in both Cosign commands.

## v0.20.0-beta.6 · Coordinator replicas and standby prefetch (public beta)

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [images.txt](docs/releases/v0.20.0-beta.6/images.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.6/SHA256SUMS)

Both releases include signature verification records and SBOMs in `image-evidence.zip`. The packaging tool uses `local-preview` in the signed `release.json` for evaluation builds.

The official Linux amd64 images are CPU builds. Compose starts Gateway, Agent and Demo. The Agent hosts the coordinator by default. Use only trusted agents. Never publish credentials, models or the IPC volume.

From the beta.6 checkout, download images.txt from this release and verify each digest with Cosign before running bootstrap. Use a fresh private directory, a verified stories15M GGUF and the same local registry for pull and Compose.

```bash
set -euo pipefail
export PREFIX=ghcr.io/tangt64 TAG=v0.20.0-beta.6
opts=(--certificate-identity "https://github.com/tangt64/kiki-llm-gatewayd/.github/workflows/images.yml@refs/tags/$TAG" --certificate-oidc-issuer https://token.actions.githubusercontent.com)
for role in gateway coordinator agent demo; do
  image="$PREFIX/kiki-$role"
  ref=$(grep -E "^ghcr[.]io/tangt64/kiki-$role@sha256:[a-f0-9]{64}$" images.txt)
  cosign verify "${opts[@]}" "$ref"
  cosign verify-attestation "${opts[@]}" --type spdxjson "$ref"
  podman pull "$ref"
  podman tag "$ref" "$image:$TAG"
done
work=$(mktemp -d ~/kikiXXXXXX)
cp deploy/{compose.yaml,bootstrap.sh} "$work/"
mkdir "$work/models"
install -m 644 /path/to/stories15M.gguf "$work/models/demo.gguf"
(cd "$work" && bash bootstrap.sh)
```

For the dedicated sidecar, edit the copied files before running bootstrap. Set `KIKI_REMOTE_COORDINATOR` to `"0"`, remove `profiles: [sidecar]` in compose.yaml and change `up -d agent` to `up -d coordinator agent` in bootstrap.sh. This starts the coordinator before model placement. To verify the native archives, put the release attachments in one directory and run the following from the source checkout with Python 3 and OpenSSL.

```bash
python3 scripts/verify_release.py /path/to/downloads 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709
```

For a CUDA agent on WSL, expose `/dev/dxg` and mount `/usr/lib/wsl` read-only as shown in the [Compose override](deploy/compose.wsl.yaml). Upgrade the gateway, agent and bundled worker together. Workers show driver and runtime free MiB. Models show the placement budget and reservation. If the driver probe fails, check `/usr/lib/wsl/lib/nvidia-smi --query-gpu=uuid,name,memory.total,memory.free --format=csv` inside the agent container.

The selected agent fetches missing GGUF files from the gateway over the enrolled TLS session. Operators can also prefetch the file to a specific standby from the Models page. Co-located workers use their agent-managed loopback RPC endpoints.

In **Models → 대기 노드 사전 복제**, select a trusted node and enter the GGUF filename on the gateway. Alternatively, send `{"file":"qwen.gguf","host":"standby-cpu"}` to the admin endpoint `POST /internal/models/prefetch`. A response with `cached:true` means the node verified an existing file and skipped transfer. Elapsed time includes hashing the source again. A concurrent prefetch returns 409. Update the agent to the same build. Unused files may be evicted and fetched again at placement.

For optional local builds, run `bash deploy/images.sh` to build the gateway and agents together and set `PREFIX=localhost` during bootstrap. Put models/demo.gguf on the gateway only. Give each agent its own identity and cache volume. The model must fit the agent quota and disk headroom. Monitor the Models card for the coordinator host and the node cache for the digest. Optional trusted read-only files in /models remain supported. Only use this mode with trusted agents authorized to receive model weights.

The [RTX 3070 trial](PROGRESS.en.md) used a CUDA-enabled agent with GPU passthrough. Check available VRAM on the host as well as in the worker before testing.

## v0.20.0-beta.5 · Worker-hosted coordinator (local build)

Compose places llama-server on an enrolled agent. The gateway selects the eligible allocated host with the largest combined layer count, breaking ties by host ID. The Models view shows coordinator_host. Each eligible node needs the same GGUF in /models. The agent verifies SHA-256 before launching.

Build locally with PREFIX=localhost. The standard archive is CPU only. For WSL CUDA, set CUDA_RUNTIME_DIR to a trusted directory containing compatible llama-server, rpc-server and libraries, set CUDA_BASE to a matching CUDA image, and run bash deploy/images.sh. Merge compose.wsl.yaml with compose.yaml for /dev/dxg and CUDA0. Use a new private stack. Leave the sidecar profile disabled. The published beta.4 instructions below describe the older topology.

## v0.20.0-beta.4 · Coordinator split

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

The container gateway runs without llama.cpp or a GPU. A separate coordinator owns llama-server. All model layers and output use RPC workers. Native mode still supports a local runtime.

Use the beta.4 checkout. Download images.txt from the release, verify it as below, then run the Compose bootstrap in a new directory. Keep the model and IPC volumes private. No local build required.

```bash
export PREFIX=ghcr.io/tangt64
opts=(--certificate-identity https://github.com/tangt64/kiki-llm-gatewayd/.github/workflows/images.yml@refs/tags/v0.20.0-beta.4 --certificate-oidc-issuer https://token.actions.githubusercontent.com)
while read -r ref; do
  cosign verify "${opts[@]}" "$ref" || exit 1
  cosign verify-attestation "${opts[@]}" --type spdxjson "$ref" || exit 1
done < images.txt
for role in gateway coordinator agent demo; do
  podman pull ghcr.io/tangt64/kiki-$role:v0.20.0-beta.4
done
```


From repository root on Linux amd64 with Go 1.24+, Podman, podman-compose, OpenSSL, curl and Python 3. For Docker set ENGINE=docker before building. Use a fresh private directory per stack. Replace the fixture path with stories15M.gguf.

```bash
work=$(mktemp -d ~/kikiXXXXXX)
cp deploy/{compose.yaml,bootstrap.sh} "$work/"
mkdir "$work/models"
cp /path/to/stories15M.gguf "$work/models/demo.gguf"
chmod 755 "$work/models"
chmod 644 "$work/models/demo.gguf"
cd "$work"
export PREFIX=ghcr.io/tangt64  # localhost for locally built images
bash bootstrap.sh
```

Gateway https://127.0.0.1:28443 uses gateway.env and the internal certificate name gateway. Demo https://127.0.0.1:29443 uses KIKI_DEMO_TOKEN from demo.env. Keep this directory private. Demo certificate lasts 30 days. For Quadlet use a separate stack with the same file layout under ~/.config/kiki. Copy deploy/quadlet/* to ~/.config/containers/systemd, substitute local image names, reload systemd user units, start kiki-gateway, export its own ca.pem, issue a fresh invitation in agent.env, start kiki-agent, load stories and start kiki-demo. Never share ports or identities between stacks. The images workflow builds and tests before pushing on matching beta tags.

## Guest deployment from source (after beta.2)

Run a dedicated gateway on 127.0.0.1:25901 with its own worker, model directory, credentials and state. Disable chat storage and local UI on that backend in production. Load the chosen model first. Build with `go build ./cmd/kiki-demo`. Give the guest process only the backend inference secret in `KIKI_API_TOKEN` and a separate random 32-byte hex invite in `KIKI_DEMO_TOKEN`. Run under a dedicated restricted account with no access to admin keys.

`kiki-demo -listen :443 -cert fullchain.pem -key privkey.pem -port 25901 -model stories`

Expose only the guest listener. Never proxy the local viewer or anonymous preview. The static page is public. POST /ask requires the guest bearer token outside loopback. One prompt up to 768 bytes, 48 output tokens, 60 seconds, two concurrent requests, 12 per fixed minute per process. Rotate by restarting with a new invite. Apply edge IP limits and OS resource quotas before public rollout. Local preview defaults to 127.0.0.1:25900 without an invite when the guest variable is unset.

## Single-token enrollment with automatic TLS

1. On the gateway set distinct `KIKI_WORKER_TOKEN` (admin) and `KIKI_API_TOKEN` (inference) and create the models directory. Put RPC-enabled llama.cpp on PATH on both machines.
2. Run `kiki-gatewayd -listen 192.168.50.10:8443 -tls-auto -model-dir models` using your actual address. For a wildcard listener use a reachable name such as `-listen 0.0.0.0:8443 -tls-name gateway.example.org`.
3. For the admin browser, transfer only the public `kiki-model-state/tls/ca.pem` securely and compare the SHA-256 fingerprint of its DER certificate with the gateway log. Limit trust to the admin browser. Never share the private JSON files.
4. In **Workers → 노드 보안**, choose the host ID and lifetime. Copy the invitation and transfer it through a trusted channel.
5. On the agent, run `read -rs KIKI_JOIN_TOKEN` in Bash, paste the token, press Enter and run `KIKI_JOIN_TOKEN="$KIKI_JOIN_TOKEN" kiki-agent join`. In PowerShell 7 use `$env:KIKI_JOIN_TOKEN = Read-Host -MaskInput` followed by `.\kiki-agent.exe join`. Clear the token after enrollment.

The token supplies the HTTPS origin, host ID and public CA. The agent leaves system trust unchanged. Protect `KIKI/node/identity.json` under the user config directory and restart with `kiki-agent join`. Set distinct `KIKI_NODE_FILE` paths for concurrent instances. Back up gateway TLS and enrollment state together. Server certificates last 90 days by default and rotate with about 30 days left. Replacing the ten-year private root CA requires separate planning.

## Manual PEM setup

The default `kiki start` uses single-host HTTP. For multiple nodes, run a standalone gateway. Replace the example IP with the actual address and supply a certificate with a matching SAN and its private key. Set distinct `KIKI_WORKER_TOKEN` (admin) and `KIKI_API_TOKEN` on the gateway only. Create the models folder and put RPC-enabled llama.cpp on PATH on both hosts.

```sh
kiki-gatewayd -listen 192.168.50.10:8443 -tls-cert server.pem -tls-key server.key -model-dir models
```

Trust the gateway certificate in your browser and sign in with the admin token at `https://192.168.50.10:8443/#/workers`. In **노드 보안** choose a host ID and lifetime. The token is returned once and hidden after 60 seconds. Run these Bash commands individually on the agent, pasting the token at the read prompt.

```sh
export KIKI_CA_FILE=/etc/kiki/ca.pem
export KIKI_NODE_FILE="$HOME/.kiki-node.json"
read -rs KIKI_JOIN_TOKEN
export KIKI_JOIN_TOKEN
kiki-agent join -gateway https://192.168.50.10:8443 -host-id cpu-01
```

Omit KIKI_CA_FILE for system trust. Keep the identity file outside cache and model directories with owner-only access. On restart remove the join token and reuse the file. Revoking a node closes active RPC streams and may interrupt inference. Re-enroll with a new token and a new file path. TLS mode excludes shared-token registration, direct deployments and central runtime sync. Keep plaintext HTTP-mode RPC private.

## First run

1. Compare the archive digest with SHA256SUMS using Get-FileHash or sha256sum. Verify provenance separately and extract the entire archive into a new directory.
2. In the extracted directory run `.\kiki.exe start` on Windows or `./kiki start` on Linux x86-64. Windows needs a Vulkan driver. Linux needs Ubuntu-compatible glibc and libgomp. First start downloads llama.cpp b9400 from GitHub and checks SHA-256. The runtime is separate from the KIKI binaries.
3. After ready appears, open [Workers](http://127.0.0.1:21880/#/workers). Put a small authorized GGUF in the Models directory printed by the launcher and refresh. In 모델 관리, enter the model ID and filename, allow CPU and start. Choose the ID in 모델 채팅 after readiness. No model is bundled. The UI is in Korean.
4. Stop with Ctrl+C. Models left running may restore at next startup. Models, downloads, chats and state remain under KIKI/beta in the user configuration directory. Back up before removal.

## Safety and options

- `start -cpu` excludes GPU workers. Use `-data DIR` for storage and `-port 22880` to change the UI port. The upstream server uses port+1, RPC starts at +100 and deployment at +229.
- Offline, pass the original [b9400 archive](https://github.com/ggml-org/llama.cpp/releases/tag/b9400) with `start -runtime-file PATH`. See [notices](THIRD_PARTY_NOTICES.md) for filenames and hashes.
- The launcher generates separate tokens per run and binds to loopback. Only use on a trusted single-user host. Avoid proxies, tunnels or external port forwarding. Never expose RPC on untrusted networks.
- Include `kiki version`, OS, devices, steps, expected and observed behavior when reporting issues. Redact tokens, chats and personal paths. KIKI is licensed under [Apache-2.0](LICENSE).


## Detached signatures

For signed builds, confirm the public key fingerprint independently. Verify the archive with the command below. Replace FILE with its name. CI artifacts are unsigned until signed separately.

```sh
openssl dgst -sha256 -verify beta-public.pem -signature FILE.sig FILE
```

## Local demo

Add `-demo-listen 127.0.0.1:25882 -local-ui` to a loopback-only TLS gateway, for example `-listen 127.0.0.1:25883 -tls-auto`. Use http://127.0.0.1:25882/#/topology for topology and #/workers for certificate status. The demo uses HTTP on the local computer and TLS 1.3 between workers and the gateway. It permits management reads and chat completions, blocks management writes and requires a trusted local machine. Disable chat storage with an empty `-chat-dir`. Do not expose this listener through a proxy or tunnel.
