# KIKI LLM Gateway v0.20.0-beta.9
한국어 · [English](BETA.en.md)

**로컬 평가용 공개 베타**입니다. 개발용 PC 한 대에서 GGUF 모델을 실행합니다. 운영 배포, 인터넷 공개 및 여러 물리 노드 간 성능 보장은 범위 밖입니다.

## Podman으로 빌드하고 실행하기

Linux amd64에서 Podman, Bash, curl, OpenSSL, Python 3를 사용한다. 소스 빌드에는 Go 1.24 이상과 C 컴파일러가 필요하다. 관리형 데모에는 Podman Compose 공급자도 필요하다.

```bash
bash deploy/podman.sh build
```

현재 소스 버전으로 `localhost/kiki-gateway`, `kiki-coordinator`, `kiki-agent`, `kiki-agent-cuda`, `kiki-demo` 이미지를 만든다. 각 역할의 정의는 `deploy/Containerfile.*`에 있다. CUDA Agent는 기존 추론 서버의 CUDA 상태를 관찰하는 이미지다. 공식 공개 뒤에는 Linux 압축 파일을 풀고 다음 명령으로 이미지를 받을 수 있다. 압축 파일의 `deploy/podman.sh`는 해당 공개 버전과 GHCR을 기본값으로 사용한다. 소스 체크아웃에서는 `PREFIX=ghcr.io/tangt64 TAG=<공개된-버전>`으로 같은 이미지를 선택할 수 있다.

```bash
for role in gateway coordinator agent agent-cuda demo; do
  podman pull "ghcr.io/tangt64/kiki-$role:v0.20.0-beta.9"
done
```

### 기존 llama.cpp에 연결

```bash
KIKI_SHARED_PORT=19328 KIKI_LLAMA_PORT=19326 \
  KIKI_SHARED_MODEL=Qwen3-8B bash deploy/podman.sh shared-up
bash deploy/podman.sh shared-status
bash deploy/podman.sh shared-down
```

Gateway UI는 [로컬 19328번](http://127.0.0.1:19328/)에 열린다. Gateway만 실행하고 기존 llama.cpp를 사용한다. llama.cpp가 Podman을 실행하는 **같은 Linux 호스트**의 루프백에 있어야 한다. Windows에서 이미 llama.cpp를 사용 중이면 아래의 `start_shared.ps1` 절차를 사용한다. `shared-down`은 Gateway 컨테이너를 제거하고 대화 볼륨을 보존한다.

### 별도 Linux 환경의 관리형 CPU 데모

```bash
bash deploy/podman.sh demo-init "$HOME/kiki-demo" /path/to/your-model.gguf
bash deploy/podman.sh demo-up "$HOME/kiki-demo"
bash deploy/podman.sh demo-status "$HOME/kiki-demo"
bash deploy/podman.sh demo-down "$HOME/kiki-demo"
```

새 작업 디렉터리와 사용할 권한이 있는 GGUF를 지정한다. 첫 실행 때 전용 토큰, 인증서, 에이전트 가입 설정을 만든다. 데모는 [로컬 HTTPS 29443번](https://127.0.0.1:29443/)에 열리며 작업 디렉터리의 `demo.env`에 데모 토큰이 있다. 관리형 데모는 자체 추론 런타임이 필요한 별도 배포를 위한 경로다. 중지 후 다시 `demo-up` 하면 기존 상태 볼륨을 재사용한다.

## v0.20.0-beta.8 · Windows 공유 서버의 레이어와 GPU 관찰 (공개 베타)

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.8/SHA256SUMS)

두 압축 파일, 분리 서명 4개, `beta-public.pem`, `release.json`, `SHA256SUMS`를 같은 폴더에 내려받는다. 소스 루트에서 Python 3와 OpenSSL로 검증한다.

```bash
python3 scripts/verify_release.py /path/to/downloads 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709
```

기존 Windows 서버 `http://127.0.0.1:19326`의 `/health`와 `/v1/models`에서 Qwen3-8B를 먼저 확인한다. PowerShell 7.4 이상에서 한 가지 실행 방법만 선택한다. Windows 배포 파일을 검증하고 압축을 푼 폴더에서 다음 명령을 실행한다. 예시 경로를 현재 서버의 시작 로그와 GGUF 경로로 바꾼다. 게이트웨이만 시작하며 공유 모드에서는 전체 Compose 스택을 실행하지 않는다.

```powershell
./start_shared.ps1 -ServerLog 'C:\logs\model.err' -GGUF 'C:\models\Qwen3-8B-Q4_K_M.gguf'
```

소스에서 직접 빌드할 경우 저장소 루트에서 다음 두 명령을 실행한다.

```powershell
go build -o bin/kiki-beta8.exe ./cmd/kiki-gatewayd
./scripts/start_shared.ps1 -Gateway ./bin/kiki-beta8.exe -State ./bin/shared8 -Port 19328 -ServerLog 'C:\logs\model.err' -GGUF 'C:\models\Qwen3-8B-Q4_K_M.gguf'
```

[레이어 배치](http://127.0.0.1:19328/#/layers) · [채팅](http://127.0.0.1:19328/#/chat). `-ServerLog`와 `-GGUF`는 선택 사항이다. 시작 로그는 현재 프로세스 시작 시각과 5초 이내에 생성된 전용 파일이어야 한다. 로그에 모델 경로와 리스너, 적재 완료 및 오프로드 기록이 있어야 배치를 확인할 수 있다. 상세 기록이 없다면 다음 예정된 서버 시작 때 상세 로그를 남긴다. 운영 중인 서버를 재시작할 필요는 없다. CUDA 관찰 컨테이너는 장치 전체 메모리를 표시할 때만 선택적으로 사용한다.

실제 Qwen3-8B로 시험 경로의 연결 장애를 재현하려면 `python scripts/test_shared_recovery.py ./bin/kiki-beta8.exe`를 실행한다. 임시 게이트웨이와 루프백 중계만 생성하며 정상 추론 두 건을 실행한다.

### 선택 사항 · CUDA 관찰 Agent

카드 전체 메모리도 표시하려면 Windows와 같은 체크아웃에서 다음 명령을 사용한다. 먼저 릴리즈의 `images.txt`를 소스 루트에 내려받는다. 다섯 서명과 증명서를 확인하고 관찰 컨테이너만 시작한다. 이미 관찰 Agent가 있다면 기존 `cuda.json` 경로를 Windows의 `-Report`에 지정한다.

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

## v0.20.0-beta.7 · Windows 공유 서버와 CUDA Agent (공개 베타)

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.7/SHA256SUMS)

Windows에서 실행 중인 `Qwen3-8B` 한 개를 KIKI의 로컬 UI와 API에서 공유한다. Podman의 `kiki-agent-cuda`는 GPU와 VRAM만 관찰한다. 이 이미지에는 llama.cpp와 모델 가중치가 없으며, 추론 서버의 레이어를 변경하지 않는다.

공유 모드에서는 아래 beta.6 전체 스택, bootstrap, 런타임 빌드를 실행하지 않는다. 릴리즈의 Windows 압축 파일과 `*.sig`, Linux 압축 파일, `SHA256SUMS`, `release.json`, `beta-public.pem`을 한 폴더에 모은다. Python 3와 OpenSSL이 설치된 환경에서 소스 루트를 기준으로 검증한다.

```bash
python3 scripts/verify_release.py /path/to/downloads 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709
```

Windows에서 기존 서버의 `http://127.0.0.1:19326/health`와 `/v1/models`가 준비되어 있어야 한다. PowerShell 7.4 이상에서 Windows 배포 압축을 푼 폴더로 이동해 `./start_shared.ps1`을 한 번 실행한다. 스크립트는 게이트웨이만 시작한다. 소스에서 직접 빌드할 경우에만 다음 두 명령을 저장소 루트에서 실행한다.

```powershell
go build -o bin/kiki-gatewayd.exe ./cmd/kiki-gatewayd
./scripts/start_shared.ps1 -Gateway ./bin/kiki-gatewayd.exe
```

[채팅 UI](http://127.0.0.1:19327/#/chat)는 로컬에서만 사용한다. 외부 프록시에 연결하지 않는다. GPU 관찰이 필요하면 Windows와 같은 프로젝트 폴더에서 WSL NVIDIA 드라이버, Podman, podman-compose와 Cosign을 사용해 다음 명령을 실행한다. 확인한 다이제스트로 관찰 Agent만 시작한다.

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

Windows 스크립트의 `-Report` 값과 WSL에서 쓰는 `$KIKI_REPORT_DIR/cuda.json`은 같은 파일이어야 한다. 전용 측정 디렉터리만 공유한다. 다섯 이미지 전체를 확인할 때에는 `roles.txt`의 각 행에서 세 번째 필드를 위 Cosign 명령의 이미지 참조로 사용한다.

## v0.20.0-beta.6 · Coordinator 모델 자동 복제와 사전 복제 (공개 베타)

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [images.txt](docs/releases/v0.20.0-beta.6/images.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.6/SHA256SUMS)

두 릴리즈 모두 공식 이미지의 서명 검증 기록과 SBOM을 `image-evidence.zip`에 담았다. 서명된 `release.json`의 `local-preview`는 패키징 도구의 평가판 표기다.

공식 Linux amd64 이미지는 CPU 빌드다. Compose는 Gateway, Agent, Demo를 시작한다. 기본 Coordinator는 Agent에서 실행된다. 신뢰하는 Agent만 연결하고 인증 정보, 모델, IPC 볼륨은 공개하지 않는다.

beta.6 소스 루트에서 릴리즈에 첨부한 images.txt를 받아 Cosign으로 검증한다. 새 전용 디렉터리와 검증한 stories15M GGUF를 준비하고 이미지 다운로드와 Compose에 같은 로컬 저장소를 사용한다.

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

전용 Coordinator를 쓸 때는 초기화 전에 복사한 compose.yaml에서 `KIKI_REMOTE_COORDINATOR`를 `"0"`으로 바꾸고 `profiles: [sidecar]` 줄을 제거한다. bootstrap.sh의 `up -d agent`를 `up -d coordinator agent`로 바꿔 모델 배치 전에 Coordinator도 시작한다. 네이티브 배포 파일을 검증하려면 릴리즈 첨부 파일을 한 디렉터리에 모으고 Python 3와 OpenSSL이 설치된 환경에서 소스 루트 기준으로 다음 명령을 실행한다.

```bash
python3 scripts/verify_release.py /path/to/downloads 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709
```

CUDA Agent는 WSL에서 `/dev/dxg`와 `/usr/lib/wsl` 읽기 전용 마운트가 필요하다. [Compose 설정](deploy/compose.wsl.yaml)을 참고한다. Gateway와 Agent, 포함된 워커를 함께 업데이트한다. 워커 현황에서 호스트와 런타임의 가용 MiB를 비교하고 모델 관리에서 배치 당시 한도와 예약량을 확인한다. 호스트 조회 실패 시 컨테이너에서 `/usr/lib/wsl/lib/nvidia-smi --query-gpu=uuid,name,memory.total,memory.free --format=csv`가 동작하는지 확인한다.

선택된 Agent는 GGUF가 없으면 가입 시 인증한 TLS 연결을 통해 Gateway에서 파일을 받는다. 모델 관리 화면에서 대기 노드를 선택해 실행 전에 파일을 복제할 수도 있다. 같은 노드의 워커에는 Agent가 관리하는 루프백 RPC로 직접 연결한다.

**모델 관리 → 대기 노드 사전 복제**에서 Gateway에 있는 GGUF 파일명과 신뢰하는 노드를 선택한다. 관리 인증이 필요한 `POST /internal/models/prefetch`에 `{"file":"qwen.gguf","host":"standby-cpu"}`를 보내도 된다. `cached:true`는 대상에 검증된 파일이 있어 전송을 생략했다는 의미다. Gateway에서 원본을 다시 해시하는 시간은 포함된다. 전송 중에는 다른 사전 복제 요청에 409를 반환한다. 대상 Agent도 같은 빌드로 업데이트한다. 복제 후 미사용 파일은 캐시 정리 대상이며 배치 시 없으면 다시 받는다.

직접 빌드할 때만 `bash deploy/images.sh`로 Gateway와 Agent를 함께 만들고 초기화 시 `PREFIX=localhost`를 사용한다. models/demo.gguf는 Gateway에만 준비한다. Agent마다 별도의 가입 정보와 캐시 볼륨이 필요하다. 모델 크기를 고려해 캐시 한도와 디스크 여유를 설정한다. 모델 카드에서 Coordinator 호스트, 노드 캐시에서 해시를 확인한다. /models의 신뢰할 수 있는 읽기 전용 파일도 계속 사용할 수 있다. 모델 가중치를 전달해도 되는 신뢰하는 Agent에만 허용한다.

[RTX 3070 시험](PROGRESS.md)에는 GPU 패스스루와 CUDA 런타임이 포함된 Agent를 사용했다. 시험 전 워커와 호스트 양쪽에서 가용 VRAM을 확인한다.

## v0.20.0-beta.5 · 워커 노드 Coordinator (로컬 빌드)

Compose 환경에서 가입한 Agent가 llama-server를 실행한다. Gateway는 배정된 레이어 합계가 가장 큰 실행 가능 노드를 선택하고 동률이면 호스트 ID 순으로 정한다. 모델 화면에 coordinator_host를 표시한다. 후보 노드의 /models에 같은 GGUF를 준비해야 하며 Agent가 실행 전 SHA-256을 검증한다.

PREFIX=localhost로 로컬 빌드한다. 기본 압축 파일은 CPU 전용이다. WSL CUDA는 호환 llama-server, rpc-server 및 라이브러리를 담은 신뢰 가능한 디렉터리를 CUDA_RUNTIME_DIR에, 호환 CUDA 이미지를 CUDA_BASE에 지정하고 bash deploy/images.sh를 실행한다. compose.yaml에 compose.wsl.yaml을 병합해 /dev/dxg와 CUDA0을 활성화한다. 별도 비공개 스택으로 시작하고 sidecar 프로필은 비활성화한다. 아래 공개 beta.4 절차는 이전 구조용이다.

## v0.20.0-beta.4 · 추론 코디네이터 분리

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

컨테이너 Gateway는 GPU와 llama.cpp 없이 동작한다. 별도 Coordinator가 llama-server를 관리하고 모든 모델 레이어와 출력층은 RPC 워커가 담당한다. 네이티브 모드에서는 기존 로컬 런타임도 지원한다.

beta.4 태그를 체크아웃하고 릴리즈에서 images.txt를 받아 아래와 같이 검증한다. 새 전용 디렉터리에서 Compose 초기화를 실행한다. 모델 및 IPC 볼륨은 외부에 노출하지 않는다. 로컬 빌드는 생략한다.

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


Linux amd64에서 Go 1.24+, Podman, podman-compose, OpenSSL, curl, Python 3를 준비하고 저장소 루트에서 실행한다. Docker는 빌드 전 ENGINE=docker를 export한다. 전용 빈 디렉터리를 사용하고 아래 모델 경로를 실제 stories15M.gguf로 변경한다.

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

Gateway https://127.0.0.1:28443 인증 정보는 gateway.env에 있으며 인증서 내부 이름은 gateway다. Demo https://127.0.0.1:29443 초대 코드는 demo.env의 KIKI_DEMO_TOKEN이다. 디렉터리를 비공개로 유지한다. 데모 인증서는 30일간 유효하다. Quadlet은 별도 환경의 ~/.config/kiki에 동일 파일 구조를 준비하고 deploy/quadlet/*을 ~/.config/containers/systemd에 복사한다. 로컬 이미지명으로 변경하고 사용자 systemd 재로드 후 kiki-gateway를 시작한다. 해당 CA를 ca.pem으로 내보내고 신규 가입 토큰을 agent.env에 넣어 kiki-agent를 시작한다. stories 모델을 올리고 kiki-demo를 시작한다. 두 환경 간 포트나 가입 정보를 공유하지 않는다. images 워크플로는 일치하는 베타 태그 푸시 시 빌드 및 시험 후 GHCR로 배포한다.

## 소스 빌드 게스트 배포 (beta.2 이후)

전용 게이트웨이를 127.0.0.1:25901에 두고 워커, 모델 폴더, 인증 정보와 상태 디렉터리를 분리한다. 운영 시 백엔드 대화 저장과 로컬 UI를 끄고 대상 모델을 먼저 실행한다. `go build ./cmd/kiki-demo`로 빌드한다. 게스트 프로세스에는 백엔드 추론 키를 `KIKI_API_TOKEN`으로, 별도 난수 32바이트의 16진수 초대 코드를 `KIKI_DEMO_TOKEN`으로 제공한다. 관리자 키 접근 권한이 없는 별도 계정으로 실행한다.

`kiki-demo -listen :443 -cert fullchain.pem -key privkey.pem -port 25901 -model stories`

게스트 포트만 공개한다. 로컬 뷰어나 익명 미리보기는 프록시로 공개하지 않는다. 정적 페이지는 공개하며 루프백 외부에서 POST /ask는 게스트 Bearer 인증이 필수다. 입력 768바이트, 출력 48토큰, 60초, 동시 2건, 프로세스별 고정 1분 구간당 12건으로 제한한다. 초대 코드는 변경 후 재시작한다. 공개 전 IP별 제한과 OS 자원 할당량도 설정한다. 게스트 변수 생략 시 로컬 미리보기 기본값은 127.0.0.1:25900이다.

## 토큰 하나로 연결하기 · 자동 TLS

1. 게이트웨이에 서로 다른 관리용 `KIKI_WORKER_TOKEN`과 추론용 `KIKI_API_TOKEN`을 설정하고 models 폴더를 만든다. 양쪽 장치의 PATH에 RPC 지원 llama.cpp를 준비한다.
2. 실제 접속 가능한 주소로 `kiki-gatewayd -listen 192.168.50.10:8443 -tls-auto -model-dir models`를 실행한다. 모든 인터페이스에서 수신하려면 `-listen 0.0.0.0:8443 -tls-name gateway.example.org`처럼 노드에서 접근 가능한 이름을 지정한다.
3. 관리 브라우저에서 자체 CA를 신뢰하려면 게이트웨이의 `kiki-model-state/tls/ca.pem` 공개 인증서만 안전하게 전달하고 DER SHA-256 지문을 서버 로그와 대조한다. 신뢰 범위를 관리용 브라우저로 제한한다. 개인 키가 담긴 JSON 파일은 공유하지 않는다.
4. HTTPS 콘솔의 **워커 → 노드 보안**에서 호스트 ID와 유효 시간을 지정하고 토큰을 복사한다. 신뢰할 수 있는 경로로만 전달한다.
5. 에이전트에서 토큰을 한 번 입력한다. Bash에서는 `read -rs KIKI_JOIN_TOKEN` 실행 후 토큰을 붙여 넣고 Enter를 누른다. 이어서 `KIKI_JOIN_TOKEN="$KIKI_JOIN_TOKEN" kiki-agent join`을 실행한다. PowerShell 7에서는 `$env:KIKI_JOIN_TOKEN = Read-Host -MaskInput` 후 `.\kiki-agent.exe join`을 실행한다. 첫 가입 뒤 환경 변수에서 토큰을 지운다.

주소, 호스트 ID와 공개 CA는 토큰에 포함된다. 에이전트는 시스템 인증서 저장소를 변경하지 않는다. 사용자 설정 폴더의 `KIKI/node/identity.json`을 보호하고 재시작할 때는 `kiki-agent join`만 실행한다. 여러 인스턴스에는 `KIKI_NODE_FILE`을 각각 지정한다. 게이트웨이의 인증서와 가입 상태는 함께 백업한다. 기본 서버 인증서는 90일이며 약 30일이 남으면 교체된다. 10년짜리 자체 루트 CA 교체는 별도 작업이다.

## 수동 PEM으로 연결하기

기본 `kiki start`는 단일 PC용 HTTP 모드다. 여러 노드를 연결하려면 별도 게이트웨이를 실행한다. 아래 IP를 실제 주소로 바꾸고 해당 주소가 SAN에 포함된 서버 인증서와 개인 키를 준비한다. 게이트웨이에만 서로 다른 `KIKI_WORKER_TOKEN`(관리용)과 `KIKI_API_TOKEN`을 설정한다. 모델 폴더를 만들고 양쪽 PATH에 RPC 지원 llama.cpp를 설치한다.

```sh
kiki-gatewayd -listen 192.168.50.10:8443 -tls-cert server.pem -tls-key server.key -model-dir models
```

브라우저에서 게이트웨이 인증서를 신뢰하도록 설정한 뒤 `https://192.168.50.10:8443/#/workers`에서 관리 토큰으로 로그인한다. **노드 보안**에서 호스트 ID와 유효 시간을 선택한다. 토큰은 한 번 발급되고 화면에서 60초 후 숨겨진다. 에이전트에서 Bash 명령을 한 줄씩 실행하고 read 단계에서 토큰을 붙여 넣는다.

```sh
export KIKI_CA_FILE=/etc/kiki/ca.pem
export KIKI_NODE_FILE="$HOME/.kiki-node.json"
read -rs KIKI_JOIN_TOKEN
export KIKI_JOIN_TOKEN
kiki-agent join -gateway https://192.168.50.10:8443 -host-id cpu-01
```

시스템 신뢰 저장소를 사용하면 KIKI_CA_FILE을 생략한다. 자격 증명 파일은 모델·캐시 밖에 두고 소유자만 읽도록 한다. 재시작 시 가입 토큰은 제거하고 같은 파일을 지정한다. 폐기하면 활성 RPC가 종료되므로 추론이 끊길 수 있다. 재가입에는 새 파일 경로와 새 토큰이 필요하다. TLS 모드는 기존 공유 토큰 등록, 직접 배포, 중앙 런타임 동기화를 지원하지 않는다. HTTP 워커의 평문 RPC를 외부에 열지 않는다.

## 첫 실행

1. SHA256SUMS와 압축 파일의 해시를 비교하고 새 디렉터리에 전체를 풉니다. Windows는 `Get-FileHash <파일>`, Linux는 `sha256sum <파일>`을 사용합니다. 출처와 분리 서명도 확인하세요.
2. 압축을 푼 폴더에서 Windows PowerShell은 `.\kiki.exe start`, Linux x86-64는 `./kiki start`를 실행합니다. Windows는 Vulkan 드라이버, Linux는 Ubuntu 호환 glibc 및 libgomp가 필요합니다. 첫 실행 시 GitHub에서 llama.cpp b9400을 내려받아 SHA-256을 검증합니다. 런타임은 KIKI 바이너리와 별도입니다.
3. 터미널에 ready가 나타나면 [워커 현황](http://127.0.0.1:21880/#/workers)을 엽니다. 터미널에 표시되는 Models 폴더에 사용 권한이 있는 작은 GGUF를 넣고 새로고침합니다. 모델 관리에서 모델 ID와 파일명을 입력하고 CPU 사용을 허용해 실행합니다. 준비가 끝나면 모델 채팅에서 해당 ID를 선택합니다. 모델 파일은 제공되지 않습니다.
4. 종료는 Ctrl+C입니다. 중지하지 않은 모델은 다음 시작 때 복구될 수 있습니다. 모델, 다운로드 캐시, 대화 및 상태는 기본적으로 사용자 설정 폴더 아래 KIKI/beta에 남습니다. 백업 전에는 삭제하지 마세요.

## 설정과 안전

- `start -cpu`는 GPU 워커를 제외합니다. `-data DIR`은 저장 폴더, `-port 22880`은 UI 포트를 변경합니다. 추론은 UI 포트+1, RPC는 +100부터, 배포는 +229부터 사용합니다.
- 오프라인에서는 `start -runtime-file PATH`에 [공식 b9400](https://github.com/ggml-org/llama.cpp/releases/tag/b9400) 원본 압축 파일을 지정하세요. 파일명과 해시는 [참고 문서](THIRD_PARTY_NOTICES.md)에 있습니다.
- 기본 실행은 매번 별도 토큰을 생성하고 루프백으로 제한합니다. 로컬 프로세스와 사용자를 신뢰하는 환경에서만 사용하세요. 프록시, 터널, 외부 포트 개방을 피하세요. RPC를 신뢰하지 않는 네트워크에 노출하지 마세요.
- 장애 신고에는 `kiki version`, OS, 장치, 재현 단계, 기대값과 실제 결과를 포함하세요. 토큰, 대화, 개인 경로는 제거하세요. KIKI는 [Apache-2.0](LICENSE)을 적용합니다.


## 분리 서명

서명본은 별도 경로에서 공개 키 지문을 확인한 후 아래 명령으로 검증합니다. FILE은 압축 파일명으로 바꿉니다. CI 산출물은 별도 서명 전까지 미서명입니다.

```sh
openssl dgst -sha256 -verify beta-public.pem -signature FILE.sig FILE
```

## 로컬 데모

루프백 TLS 게이트웨이의 `-listen 127.0.0.1:25883 -tls-auto` 설정에 `-demo-listen 127.0.0.1:25882 -local-ui`를 추가한다. http://127.0.0.1:25882/#/topology 에서 토폴로지를, #/workers에서 인증서를 본다. 데모는 이 PC에서 HTTP로 열리고 워커와 게이트웨이는 TLS 1.3으로 통신한다. 관리 조회와 채팅 추론만 허용하며 관리 쓰기는 차단한다. 대화 저장은 `-chat-dir`에 빈 문자열을 전달해 끈다. 신뢰하는 PC에서만 사용하고 프록시나 터널로 외부에 노출하지 않는다.
