# KIKI LLM Gateway v0.20.0-beta.1
[한국어](BETA.md) · English

This local evaluation candidate runs GGUF models on one development PC. Production, public Internet access and performance across physical hosts remain outside the tested scope.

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
