# KIKI LLM Gateway 릴리즈 기록

**한국어** · [English](RELEASES.en.md)

**beta.2 추가 변경** · 자동 TLS, 단일 토큰 가입, 인증서 만료·갱신 상태 및 새 고양이 노드 아이콘을 추가했다.

## v0.20.0-beta.9 · 공개 후보

24시간 공개 시험에서 288건 모두 성공했다. 첫 텍스트 p50/p95는 424/789 ms, 생성 처리량은 42.77/56.46 tok/s였다. 가용 VRAM은 23–682 MiB(286건), 장애 전환은 0건이었다.

- Dustbox 데모에서 실시간 채팅, 세션별 한도, 대기열과 성능 지표를 제공한다.
- 공유 서버와 SSH 릴레이 상태를 구분하고 장애·복구 이력을 저장한다. 채팅 창은 Dustbox 데스크톱 안에서 열린다.
- 로컬 대화 복원과 복원 코드로 다른 기기에서 서버 대화를 불러오는 기능을 제공한다.
- CPU·GPU별 반복층 수와 출력층은 현재 운영 로그로 확인 가능한 경우에만 표시한다.
- Linux 배포 파일에 Podman 빠른 시작, Compose·Quadlet과 이미지 pull 검증 명령을 포함한다.
- [24시간 운영 기록](PROGRESS.md). 시험 결과와 검증된 파일·이미지 목록은 공개 시 추가한다.

## v0.20.0-beta.8 · Windows 공유 서버의 레이어와 GPU 관찰 (공개 베타)

2026-12-30 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.8/SHA256SUMS)

Windows 공유 서버의 GPU 백엔드, CUDA 사용 근거, 프로세스 메모리, 로그 기반 레이어 배치를 UI에 추가했다. [실제 시험](PROGRESS.md)에서 Qwen3-8B Q4_K_M의 반복 레이어 36개를 확인했다. 기존 Windows llama.cpp b9354 서버는 RTX 3070에서 Vulkan을 사용했고 CUDA 모듈은 로드하지 않았다. 현재 시작 로그에 레이어 분할 기록이 없어 CPU·GPU별 층수와 출력층은 미확인이다.

| GHCR · Linux amd64 | SPDX 2.3 |
|---|---|
| `ghcr.io/tangt64/kiki-gateway:v0.20.0-beta.8` | `gateway.spdx.json` |
| `ghcr.io/tangt64/kiki-coordinator:v0.20.0-beta.8` | `coordinator.spdx.json` |
| `ghcr.io/tangt64/kiki-agent:v0.20.0-beta.8` | `agent.spdx.json` |
| `ghcr.io/tangt64/kiki-agent-cuda:v0.20.0-beta.8` | `agent-cuda.spdx.json` |
| `ghcr.io/tangt64/kiki-demo:v0.20.0-beta.8` | `demo.spdx.json` |

두 릴리즈에 각각 17개 파일을 첨부했다. Windows 압축에는 `start_shared.ps1`이 들어 있다. CUDA Agent는 관찰 전용이다. [Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882000) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882271)

## v0.20.0-beta.7 · Windows 공유 서버와 CUDA Agent (공개 베타)

2026-12-30 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.7/SHA256SUMS)

Windows에서 실행 중인 `Qwen3-8B` 한 개를 KIKI의 로컬 UI와 API에서 공유한다. Podman의 `kiki-agent-cuda`는 GPU와 VRAM만 관찰한다. 이 이미지에는 llama.cpp와 모델 가중치가 없으며, 추론 서버의 레이어를 변경하지 않는다.

태그 워크플로에 다섯 번째 이미지의 빌드, Cosign 서명과 SPDX 증명 단계를 구성했다. 로컬 시험에서는 관찰 Agent 종료 후 12.599초 만에 측정이 재개됐다. 기존 Windows 서버에서는 CPU와 Vulkan 모듈이 확인됐다. CUDA 모듈이나 실제 레이어 분할 수는 확인되지 않았다. 이 시험은 CUDA 분할 추론이나 모델 장애 복구를 입증하지 않는다.

| GHCR · Linux amd64 | SPDX 2.3 |
|---|---|
| `ghcr.io/tangt64/kiki-gateway:v0.20.0-beta.7` | `gateway.spdx.json` |
| `ghcr.io/tangt64/kiki-coordinator:v0.20.0-beta.7` | `coordinator.spdx.json` |
| `ghcr.io/tangt64/kiki-agent:v0.20.0-beta.7` | `agent.spdx.json` |
| `ghcr.io/tangt64/kiki-agent-cuda:v0.20.0-beta.7` | `agent-cuda.spdx.json` |
| `ghcr.io/tangt64/kiki-demo:v0.20.0-beta.7` | `demo.spdx.json` |

두 릴리즈에 각각 첨부 파일 17개를 게시했다. Windows 압축에는 `start_shared.ps1`이 포함된다. [Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815588) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815342)

## v0.20.0-beta.6 · Coordinator 모델 자동 복제와 사전 복제 (공개 베타)

2026-12-30 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [images.txt](docs/releases/v0.20.0-beta.6/images.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.6/SHA256SUMS)

GHCR의 Gateway, Coordinator, Agent, Demo는 Linux amd64 CPU 이미지다. RTX 3070 실측에는 별도로 빌드한 CUDA Agent를 사용했다. 이미지 4종의 Cosign 서명과 SPDX 증명서를 검증했다. 공식 이미지로 주 Agent를 중지한 뒤 대기 노드에서 첫 답변까지 1.787초 걸렸다. [장애 4종 실측](PROGRESS.md)

WSL 컨테이너에서 드라이버 측정 도구를 찾지 못해 가용 VRAM을 과대평가하던 문제를 수정했다. 같은 GPU UUID는 게이트웨이 내에서 중복 예약할 수 없다. [Qwen3-8B 시험](PROGRESS.md)에서 CPU 26층, GPU 10층과 출력층을 자동 배치하고 예약 해제를 확인했다.

선택된 Agent는 GGUF가 없으면 가입 시 인증한 TLS 연결을 통해 Gateway에서 파일을 받는다. 모델 관리 화면에서 대기 노드를 선택해 실행 전에 파일을 복제할 수도 있다. 같은 노드의 워커에는 Agent가 관리하는 루프백 RPC로 직접 연결한다.

관리 API와 Web UI에 대기 노드 사전 복제를 추가했다. 원격 GPU 복구 시 초기 워밍업을 생략하는 경로를 추가했다. [RTX 3070 실측](PROGRESS.md)에서 첫 답변까지 CUDA 워커 중단 후 19.897초, llama-server 중단 후 10.758초 걸렸다(각 1회).

공개 전 로컬 빌드는 Rocky-9 WSL의 단일 물리 호스트에서 루트리스 Podman CPU Agent 2개, llama.cpp b9400, stories15M(98,357,920바이트)으로 검증했다. 두 Agent 모두 Gateway 모델 디렉터리를 마운트하지 않았다. pod-cpu 중지 후 backup으로 Coordinator가 이동해 2초 만에 게스트 HTTPS 답변을 받았다. backup의 llama-server 강제 종료 후 답변까지 3초였다. 각각 1회, 조회 대기 포함이다. backup 최초 복제는 640.7ms, 캐시 재사용 준비는 0.260ms였다. 이 두 수치에는 모델 적재와 생성 시간이 포함되지 않는다. 양쪽 볼륨을 각각 sha256sum으로 검사해 원본과 일치했다. Go 전체 테스트, vet, 대상 패키지 경쟁 조건 검사를 통과했다. 이 stories15M 시험의 범위는 동일 호스트 CPU 복구였다.

## v0.20.0-beta.5 · 워커 노드 Coordinator (로컬 빌드)

Compose 환경에서 가입한 Agent가 llama-server를 실행한다. Gateway는 배정된 레이어 합계가 가장 큰 실행 가능 노드를 선택하고 동률이면 호스트 ID 순으로 정한다. 모델 화면에 coordinator_host를 표시한다. 후보 노드의 /models에 같은 GGUF를 준비해야 하며 Agent가 실행 전 SHA-256을 검증한다.

Rocky-9 WSL 루트리스 Podman, 단일 Ryzen 7 5800X 호스트에서 Qwen3-8B Q4_K_M, 문맥 1024, CUDA RPC 런타임 b13728(3aac6b710)을 사용했다. CPU 30층(4142 MiB 예약), RTX 3070 CUDA0 6층과 출력층(1725 MiB 예약), Coordinator pod-3070으로 실행했다. 입력 22·출력 5토큰, KIKI OK, HTTP 200, 3.228초, 생성 4.09토큰/초였다. GPU 워커는 3초 만에 재시작했다. SIGKILL 후 다음 HTTP 200 응답 완료까지 조회 간격 포함 CUDA 워커 69초, llama-server 263초였다. 각 1회 측정하며 후자의 추론 요청 자체는 87.94초 걸렸다. WSL 접속 시간 초과(0x8007274c)가 간헐적으로 발생했으며 WSL은 재시작하지 않았다. Go 테스트·vet·JS 구문 검사 통과. 별도 물리 호스트 및 LAN 처리량은 검증하지 않았다.

## v0.20.0-beta.4 · 추론 코디네이터 분리

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

Rocky-9 WSL 공개 이미지 시험. 익명으로 받은 이미지 4종 모두 서명 다이제스트와 일치했고 첨부 SPDX와 서명된 증명 내용도 대조했다. 새 스택에서 stories15M CPU 6층 및 출력층(194 MiB)을 TLS RPC로 실행했다. 개별 SIGKILL 이후 HTTPS 추론 재성공까지 Coordinator 4초, Agent 6초, Gateway 7초, Demo 4초였다. 각 1회 측정이며 조회 대기 시간을 포함한다. 양쪽 릴리즈에 각각 15개 파일을 첨부했다. Windows·Linux 배포 파일 서명은 OpenSSL로 검증했다. WSL은 재시작하지 않았다.

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989687) · [Linux + Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989556)

컨테이너 Gateway는 GPU와 llama.cpp 없이 동작한다. 별도 Coordinator가 llama-server를 관리하고 모든 모델 레이어와 출력층은 RPC 워커가 담당한다. 네이티브 모드에서는 기존 로컬 런타임도 지원한다.

## v0.20.0-beta.3 · 컨테이너 공개

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3)

Gateway·Agent·Demo linux/amd64 이미지를 공개했다. 익명 Podman pull로 세 이미지의 서명 대상 다이제스트를 대조하고 별도 신규 환경에서 HTTPS 추론에 성공했다. Syft SPDX 목록은 각각 117·119·3개 항목이다. 양쪽 릴리즈에 바이너리 서명·SBOM·검증 기록을 포함해 14개씩 첨부했다.

[Docker Compose / Cosign](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429490456) · [Linux / Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429052773)

## v0.20.0-beta.2 · 공개 베타

[보안 가입](BETA.md), TLS 1.3 RPC, 노드별 연결 상태 및 즉시 폐기를 추가했다. Windows CPU 실추론과 Chrome 검증 완료. [릴리즈](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.2)

**v0.20.0-beta.1 · Apache-2.0** — [GitHub Actions #52228412789](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52228412789) 산출물에 분리 서명을 적용했다. [SHA256SUMS](docs/releases/v0.20.0-beta.1/SHA256SUMS) 및 같은 폴더의 검증 파일에 CI 압축 파일 두 개를 추가한 뒤 아래 명령으로 확인한다. Windows Authenticode 서명은 포함하지 않는다.

`python scripts/verify_release.py docs/releases/v0.20.0-beta.1 056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709`

## v0.20.0-beta.1 · [첫 공개 베타](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.1)

[한 명령으로 시작](BETA.md), 런타임 검증, UI 버전 표시, Windows·Linux amd64 패키지 및 SHA256SUMS 생성을 추가했다. `python scripts/package_beta.py`로 빌드한다. 모델과 llama.cpp는 포함하지 않는다.

2026-12-27까지의 [개발 및 시험 기록](PROGRESS.md)을 기능별로 정리했다. Git 저장소 생성 전 기록을 기준으로 했다. 아래 v0.x 번호는 변경 내용을 찾아보기 위해 부여한 **임시 개발 버전**이다. 날짜는 구현 또는 시험 기록을 기준으로 하며, 공개 배포일은 확인되지 않았다.

## v0.17.0 · RPC 호환성 사전 검사와 자동 롤백

버전 적용 전에 양방향 RPC 연결을 확인하고 전환 후 동기화·장치 조회·선택적 시험 추론에 실패하면 기존 버전을 복원합니다. Web UI에서 최근 50건을 확인할 수 있습니다. [JSON](docs/measurements/2026-12-28-rpc017.json)

## v0.16.0 · 중앙 Runtime Registry

게이트웨이가 패키지를 제공하고 워커가 자동 동기화됩니다. Web UI에서 버전 적용, 호환 상태 확인, 재시도와 롤백을 지원합니다. 네이티브·Podman에서 총 6회 RPC 분할 추론을 확인했습니다. [JSON](docs/measurements/2026-12-28-registry016.json)

## v0.15.0 · Runtime Manager

노드별 패키지 자동 선택, SHA-256 검증 및 설치, 워커 화면의 업데이트와 롤백을 추가했습니다. CPU·Vulkan 및 CPU·CUDA RPC 분할 추론에 성공했습니다. [실측](PROGRESS.md)

## v0.14.0 · Podman 추론 이미지와 Quadlet

CPU, NVIDIA CDI, WSL GPU 배포 설정과 전체 모델 전용 워커를 추가했습니다. Rocky 9에서 CPU와 RTX 3070 추론 및 컨테이너 장애 복구를 확인했습니다. [시험 기록](PROGRESS.md)

## v0.13.0 · 노드 공유 캐시와 자동 복구

노드별 디스크 관리와 배포, 워커 설정 및 GPU 정책 저장, 에이전트 자동 재시작을 추가했습니다. Windows에서 복제본 2개에 파일 1개를 사용하고 장애 후 9.357초에 복구했습니다. 선택형 Podman 이미지는 등록까지 검증했습니다. [JSON](docs/measurements/2026-12-27-agent013.json)

## v0.12.0 · 노드 워커 자동 관리

2026-12-27

- CPU·GPU별 워커 자동 실행과 장애 재시작, 노드별 RAM 및 GPU별 VRAM 예약 한도, GPU 허용·제외와 워커 시작·중지 UI를 추가했다.
- [실제 동시 장애 시험](docs/measurements/2026-12-27-agent012.json)에서 CPU·GPU 모델이 모두 11.64초 이내에 복구됐다.

## v0.11.0 · Node Agent

2026-12-27

- CPU·RAM·GPU·VRAM을 자동 탐색하고 게이트웨이에 등록하는 kiki-agent를 추가했다. 워커 현황에서 물리 노드와 연결 워커를 확인할 수 있다.
- [Windows 실측](PROGRESS.md)에서 게이트웨이 지연 시작 후 자동 등록과 에이전트 만료 중 기존 워커의 8토큰 추론을 확인했다.

## v0.10.0 · 성능 회복 감지와 자동 재증설

2026-12-27

- 보류 만료 후 유휴 상태에서 기준 복제본과 시험 복제본의 성능을 비교한다. 성능이 회복되면 보류를 해제하고 시험 복제본을 반환한다. 이후 일반 요청이 몰리면 다시 증설한다.
- 운영 화면에 재시험 일정, 측정 단계, 판정과 이력을 표시한다. CPU 워커에 `-rpc-threads` 옵션을 추가했다.
- Qwen3-8B와 로컬 CPU 워커 2개로 보류 시간 6시간을 그대로 경과했다. 17시 4분 58초에 자동 재시험이 시작됐고 17시 6분 30초에 보류가 해제됐다.

| 시험 | 복제본 1개 → 2개 처리량(건/초) | 결과 |
|---|---:|---|
| [CPU 경합](docs/measurements/2026-12-27-qwen-long-degrade.json) | 0.121 → 0.059 | 증설 취소 및 6시간 보류. 20건 중 10건 HTTP 429 |
| [유휴 재시험](docs/measurements/2026-12-27-qwen-long-recover.json) | 0.196 → 0.293 | 처리 P95는 5.28초에서 7.25초로 증가했으나 처리량이 49.3% 늘어 자동 해제 |
| [일반 요청 재유입](docs/measurements/2026-12-27-qwen-long-burst.json) | 0.236 → 0.354 | 14건 모두 성공, 증설 유지 |
| [최초와 같은 부하](docs/measurements/2026-12-27-qwen-long-repeat.json) | 0.238 → 0.339 | 20건 모두 성공, 유휴 시 1개로 축소 |

## v0.9.0 · 증설 이력 저장과 재시험 제어

2026-12-27

- 모델과 물리 장치별 증설 전후 처리량 및 지연을 저장한다. 게이트웨이 재시작 후에도 성능이 저하됐던 조합의 재증설을 보류한다.
- 성능 저하 폭과 반복 횟수에 따라 보류 기간을 조정한다. 운영자는 화면에서 보류를 해제하거나 즉시 시험 부하를 발생시켜 재평가할 수 있다.

## v0.8.0 · 운영 화면 개편과 워커 간 통신 측정

2026-12-25~26

- 워커 간 왕복 시간과 실효 전송 속도를 배치 후보 비교에 반영했다. [동일 PC의 CPU 워커 2개에 Qwen3-8B를 18층씩 분할해 추론했다](docs/measurements/2026-12-25-network-run.json).
- 예시 데이터를 제거하고 [데스크톱](docs/measurements/2026-12-26-gateway.png)과 [모바일](docs/measurements/2026-12-26-gateway-mobile.png) 운영 화면을 실제 API에 연결했다. 캐시 관리, 워커 장애 복구, 복제본 증감을 브라우저에서 회귀 시험했다.

## v0.7.0 · 동시 요청 큐와 성능 기반 복제본 관리

2026-12-24

- 대기 요청에 따라 복제본을 증설하고 유휴 시 축소한다. 같은 물리 CPU·GPU를 공유하는 워커를 식별하고 증설 효과가 나쁘면 추가 복제본을 반환한다.
- 입력·출력 토큰 수와 장치별 처리 기록으로 예상 완료 시간을 계산해 요청을 분산한다. 모델별 성능 프로파일과 예측 오차를 저장하고 재시작 후 복원을 검증했다.

## v0.6.0 · CPU·GPU 자동 배치와 실행 중 전환

2026-12-23~24

- 장치별 레이어 배치를 시각화했다. 벤치마크 결과와 가용 메모리로 분할 비율을 추천하고 모델을 자동 배치한다.
- GPU 여유가 달라지면 임시 복제본을 준비해 신규 요청을 전환하고 기존 추론이 끝난 뒤 이전 자원을 해제한다. CPU와 GPU 간 양방향 전환을 시험했다.
- 로컬 RTX 3070과 Qwen3-8B에서 GPU 0·9·18·27·36층의 생성 속도 중앙값은 각각 2.34·5.85·8.94·16.68·38.05토큰/초였다.

## v0.5.0 · 서비스 컨트롤러와 클러스터 토폴로지

2026-12-22

- 컨트롤러에서 모델과 워커를 선택해 파일을 배포하고 실행한다. 단일 서비스 엔드포인트에서 요청을 분산한다.
- 모델 분할, 복제본, 워커 관계를 시각화했다. 워커 자동 재시작과 장애·복구 이력 저장을 추가했다.
- 워커별 디스크 여유 공간과 캐시 한도를 확인하고 미사용 모델을 정리할 수 있다.

## v0.4.0 · 다중 모델과 스트리밍 장애 전환

- 모델별 자원 예약, 독립 복구, 채팅 세션 관리와 동일 모델 복제본 간 부하 분산을 지원한다.
- 스트리밍 중 워커가 중단되면 다른 복제본에서 이미 출력한 내용을 대조해 중복 전송을 방지한다. Qwen3-8B 고정 입력 시험에서 전환 후 최종 116자가 정상 응답과 일치했다.

## v0.3.0 · Web UI와 대화 복원

- 워커, 모델, 캐시, 복구 상태를 관리하는 화면과 스트리밍 채팅을 추가했다. 로컬 접속 시 토큰 입력을 생략할 수 있다.
- 채팅 세션과 실행 모델 설정을 저장한다. 재시작 후 워커가 늦게 연결돼도 자원을 다시 예약하고 모델을 복원해 대화를 이어갈 수 있다.

## v0.2.0 · 모델 파일 관리와 장애 복구

- GGUF 메타데이터로 필요한 메모리를 추정하고 모델 서버 시작·종료와 자원 예약·해제를 연동했다. 워커 장애 시 모델을 재배치하고 재실행한다.
- 모델 다운로드, SHA-256 검증, 디스크 캐시 관리, Hugging Face 인증과 중단된 다운로드 재개를 추가했다.

## v0.1.0 · Go 게이트웨이와 워커

2026-12-18 초기 구현

- Go 기반 게이트웨이와 워커를 구성하고 llama.cpp RPC로 추론을 연결했다. 워커별 가용 메모리를 기준으로 레이어를 분할하고 필요한 자원을 예약·해제한다.

## 검증 범위와 남은 과제

로컬 CPU 워커 간 분할과 CPU·RTX 3070 조합을 검증했다. 별도 물리 서버를 연결한 LAN 시험, 이기종 GPU 간 분할, 비공개 Hugging Face 모델 실접속은 남아 있다. 운영 제약과 후속 작업은 [README](README.md), [아키텍처](ARCHITECTURE.md), [TODO](TODO.md)에 기록한다.
