# KIKI LLM Gateway v0.20.0-beta.2
[한국어](BETA.md) · English

This local evaluation candidate runs GGUF models on one development PC. Production, public Internet access and performance across physical hosts remain outside the tested scope.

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
