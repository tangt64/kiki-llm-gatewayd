# <img src="cmd/kiki-gatewayd/web/kiki-llm-gateway.svg" width="44" alt=""> KIKI LLM Gateway

**한국어** · [English](README.en.md)

[Podman 빠른 시작](BETA.md#podman으로-빌드하고-실행하기) · 이미지 5종 빌드, 기존 llama.cpp 연결, 별도 관리형 CPU 데모.

### v0.20.0-beta.9 후보

Dustbox에서 Qwen3-8B 스트리밍과 대기열, 세션 제한, VRAM, 연결 이력, 데스크톱 채팅 창 및 복원 코드로 기기 간 대화 이어가기를 제공한다. 공식 배포 파일·이미지 공개는 24시간 운영 결과와 릴리스 검증을 완료한 뒤 진행한다.

### [Dustbox 실시간 데모](https://www.dustbox.kr/project-gateway.html)

자동 발급되는 demo 세션은 상태 조회와 Qwen3-8B 채팅만 허용한다. Windows 작업 `KIKI Gateway Dustbox Boot`는 로그인 전 부팅 시 시작하도록 설정했으며 일반 사용자 권한(S4U)으로 Gateway와 SSH 릴레이를 감시한다. 기존 llama.cpp 서버가 별도로 가동 중이어야 한다. [복구 시험 결과](PROGRESS.md)를 참고한다.

[자동 TLS 설정](BETA.md)에서 가입 토큰만으로 노드를 연결하는 방법을 확인할 수 있다. 워커 화면에 인증서 상태·만료·갱신 일정이 표시된다.

**v0.20.0-beta.2** · [일회용 노드 가입 및 TLS 1.3 설정](https://github.com/tangt64/kiki-llm-gatewayd/blob/v0.20.0-beta.2/BETA.md). 워커 화면에서 가입 토큰을 발급·폐기하고 암호화 연결을 확인한다.

서명된 Windows·Linux 배포 파일 · [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8)

**v0.20.0-beta.1** · [로컬 베타 시작하기](https://github.com/tangt64/kiki-llm-gatewayd/blob/v0.20.0-beta.1/BETA.md) — Windows와 Linux x86-64용 평가판입니다. [첫 공개 베타 다운로드](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.1)

[Apache-2.0](LICENSE) · [GitHub Actions](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882271) · [서명 공개 키](beta-public.pem)

SHA-256 (beta-public.pem) `056F8190FDB07BA226A6AC8C8CAF5A52C600574D669A59A3C8288C3C6219E709`

Go 게이트웨이와 워커, 가용 메모리 기반 자동 분할 계획 및 자원 예약 API를 구현했다. GGUF의 인증 다운로드·SHA-256 검증·중단 후 재개·디스크 캐시와 관리 모델의 자동 시작·종료·장애 복구를 제공한다. [실행 방법과 API](ARCHITECTURE.md)에 Windows 로컬 구성 예시가 있다.

집이나 사무실에 있는 여러 컴퓨터의 GPU 메모리를 함께 활용해 **GPU 한 장에 들어가지 않는 대형 언어 모델 하나**를 실행하는 게이트웨이 프로젝트다. 새 GPU를 구매하기 전에 보유 장비로 어떤 모델을 어느 정도 속도로 실행할 수 있는지 확인하는 것이 목적이다.

**현재는 장비 검증 단계다.** [로컬 추론 시험](docs/local-cpu.ko.md)에서 Qwen3-8B를 Ryzen 7 5800X로 실행했고, CPU와 RTX 3070에 반복 레이어를 35개와 1개로 나눠서도 응답을 확인했다. CPU 전용 RPC 워커 역시 같은 PC에서 시험했다. [두 PC의 GPU를 연결하는 실험](ARCHITECTURE.md)은 아직 진행하지 않았다.

## v0.20.0-beta.8 · Windows 공유 서버의 레이어와 GPU 관찰 (공개 베타)

Qwen3-8B Q4_K_M은 반복 레이어 36개를 가진다. 기존 Windows llama.cpp b9354 서버는 RTX 3070에서 Vulkan을 사용했고 CUDA 모듈은 로드하지 않았다. 현재 시작 로그에 레이어 분할 기록이 없어 CPU·GPU별 층수와 출력층은 미확인이다. [실행 방법](BETA.md) · [연결 복구 실측](PROGRESS.md)

서명된 GHCR 이미지 5종과 SPDX 2.3 SBOM을 공개했다. [이미지 태그와 다이제스트](docs/releases/v0.20.0-beta.8/roles.txt)

## v0.20.0-beta.7 · Windows 공유 서버와 CUDA Agent (공개 베타)

Windows에서 실행 중인 `Qwen3-8B` 한 개를 KIKI의 로컬 UI와 API에서 공유한다. Podman의 `kiki-agent-cuda`는 GPU와 VRAM만 관찰한다. 이 이미지에는 llama.cpp와 모델 가중치가 없으며, 추론 서버의 레이어를 변경하지 않는다. [실행 방법](BETA.md) · [검증 결과](PROGRESS.md)

서명한 Linux amd64 이미지 5종과 SPDX SBOM을 공개했다. [이미지별 태그 및 다이제스트](docs/releases/v0.20.0-beta.7/roles.txt)

## v0.20.0-beta.6 · Coordinator 모델 자동 복제와 사전 복제 (공개 베타)

GHCR의 Gateway, Coordinator, Agent, Demo는 Linux amd64 CPU 이미지다. RTX 3070 실측에는 별도로 빌드한 CUDA Agent를 사용했다. [설치와 검증](BETA.md) · [이미지 다이제스트](docs/releases/v0.20.0-beta.6/images.txt)

워커 화면에 NVIDIA 드라이버와 llama.cpp의 가용 VRAM을 함께 표시한다. 모델 화면에서 배치 시점의 한도와 예약량을 확인할 수 있다. [RTX 3070과 Qwen3-8B 자동 배치 실측](PROGRESS.md)

선택된 Agent는 GGUF가 없으면 가입 시 인증한 TLS 연결을 통해 Gateway에서 파일을 받는다. 모델 관리 화면에서 대기 노드를 선택해 실행 전에 파일을 복제할 수도 있다. 같은 노드의 워커에는 Agent가 관리하는 루프백 RPC로 직접 연결한다.

사전 복제는 디스크에 파일만 준비한다. 모델을 실행하거나 RAM·VRAM을 예약하지 않는다. [사용 방법](BETA.md) · [Qwen3-8B 실측](PROGRESS.md)

[RTX 3070 복구 비교](PROGRESS.md)에서 Qwen3-8B의 준비 시간과 첫 답변 완료 시간을 확인할 수 있다.

## v0.20.0-beta.5 · 워커 노드 Coordinator (로컬 빌드)

Compose 환경에서 가입한 Agent가 llama-server를 실행한다. Gateway는 배정된 레이어 합계가 가장 큰 실행 가능 노드를 선택하고 동률이면 호스트 ID 순으로 정한다. 모델 화면에 coordinator_host를 표시한다. 후보 노드의 /models에 같은 GGUF를 준비해야 하며 Agent가 실행 전 SHA-256을 검증한다.

## v0.20.0-beta.4 · 추론 코디네이터 분리

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

컨테이너 Gateway는 GPU와 llama.cpp 없이 동작한다. 별도 Coordinator가 llama-server를 관리하고 모든 모델 레이어와 출력층은 RPC 워커가 담당한다. 네이티브 모드에서는 기존 로컬 런타임도 지원한다.

## v0.20.0-beta.3 · 컨테이너 공개

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3)

[컨테이너 설치 안내](BETA.md) · Linux amd64 · Docker Compose / Podman Quadlet

## 어떻게 하나의 모델을 실행하는가

한 컴퓨터가 모델 파일을 읽고 여러 GPU에 연속된 레이어를 배치한다. 각 장치는 담당 레이어의 가중치와 대화 문맥을 저장하는 KV 캐시를 유지한다. 한 토큰을 생성할 때마다 모든 구간이 같은 요청을 순서대로 계산한다.

```text
클라이언트 → KIKI 게이트웨이 → 주 호스트의 llama-server
                                    │
                 ┌──────────────────┴─────────────────┐
                 │                                    │
        PC B · 원격 GPU 8 GiB                 PC A · 로컬 GPU 12 GiB
        앞쪽 레이어와 KV 캐시   ── 중간값 ──→   뒤쪽 레이어와 KV 캐시
                 ↑                                    │
                 └──────── 다음 토큰 처리 ────────────┘
```

그림의 화살표는 계산 순서다. 실제 원격 통신은 주 호스트가 관리한다. 운영체제와 GPU 드라이버는 각 GPU를 별도 장치로 인식한다. **각 GPU의 메모리에 담당 레이어와 작업 버퍼가 모두 들어가야 한다.** [llama.cpp의 레이어 분할 방식](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/multi-gpu.md)

## 구현 가능성

**조건부로 가능하다.** 첫 후보는 [llama.cpp RPC](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)와 GGUF 모델이다. [Ollama Cluster의 공개 실험](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx)에는 NVIDIA와 Apple Silicon에서 70B 모델을 실행한 기록과 NVIDIA 및 AMD 조합의 분할 비율별 결과가 있다. 같은 조합에서도 모델 형식, 드라이버, 연결 상태에 따라 결과가 달라진다.

| 첫 검증 질문 | 확인 방법 |
|---|---|
| 서로 다른 제조사의 GPU가 한 응답을 함께 계산하는가? | 두 PC에서 동일한 요청을 처리할 때 양쪽의 레이어 배치, KV 캐시, 실제 GPU 활동을 확인한다. |
| 한 장의 용량을 넘어서는가? | 같은 설정으로 각 GPU에서 단독 적재에 실패한 모델을 분할하고, 반복 레이어와 출력층의 GPU 적재를 확인한다. |
| 보유 장비를 더 켤 가치가 있는가? | 가장 좋은 PC 한 대에서 GPU와 RAM을 함께 쓴 결과와 비교한다. 첫 토큰 지연, 생성 속도, 소비 전력량을 기록한다. |

예를 들어 Qwen3-32B Q4_K_M 파일은 약 18.40 GiB다. 문맥 길이를 4,096토큰으로 설정하고 요청 하나를 처리할 때 FP16 KV 캐시에 약 1 GiB가 더 필요하다. 12 GiB와 8 GiB 카드를 합쳐도 연산 버퍼와 다른 프로그램에 쓸 공간이 부족할 수 있다. [장치별 예산 계산과 3대 구성 예시](docs/feasibility.ko.md)를 먼저 확인한다.

> **실험 범위** — 업스트림은 RPC를 보안과 안정성이 미완성인 기능으로 명시한다. 민감한 데이터를 다루지 않는 격리된 신뢰망에서만 검증한다. RPC 포트를 인터넷이나 일반 사내망에 공개하지 않는다. [공식 경고](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)

## 문서 안내

- [RELEASES.md](RELEASES.md)에서 개발 버전별 변경 사항과 검증 결과를 확인한다.

- [ARCHITECTURE.md](ARCHITECTURE.md)에서 구성 요소, 분할 배치, 두 대로 시작하는 실험 명령과 장애 처리 방식을 확인한다.
- [기술 타당성 조사](docs/feasibility.ko.md)에서 외부 실측 사례와 오픈소스 비교, 메모리·통신 비용을 검토한다.
- [PROGRESS.md](PROGRESS.md)에서 확인된 내용과 검증이 남은 내용을 구분한다.
- [TODO.md](TODO.md)에서 실험 순서와 단계별 통과 조건을 확인한다.

## Web UI 실행

개인 PC에서만 게이트웨이에 `-local-ui -listen 127.0.0.1:18780`을 지정하면 [로컬 콘솔](http://127.0.0.1:18780/)이 채팅 화면으로 바로 열린다. 서버와 워커에는 기존 환경 변수 설정이 필요하다. 브라우저에는 관리·추론 토큰을 전달하거나 저장하지 않는다. 기본값은 수동 로그인이다.

이 옵션은 같은 PC의 사용자와 프로세스를 신뢰한다. 로컬 프로그램은 브라우저 요청 헤더를 재현할 수 있어 관리 권한과 채팅 기록에 접근할 수 있다. 공용 PC나 프록시·포트 포워딩으로 외부에 연결한 환경에서는 사용하지 않는다. 자동 접속을 끄려면 옵션을 빼고 게이트웨이를 재시작한다.

콘솔 메뉴는 워커 현황(`/#/workers`), 모델 관리(`/#/models`), 캐시 관리(`/#/cache`), 모델 채팅(`/#/chat`)으로 나뉜다. 메뉴를 이동해도 입력 중인 값과 채팅 스트림은 유지된다. 워커 현황의 막대는 전체 장치 메모리 대비 가용 비율이며 오른쪽이 최신 측정값이다. 같은 PC의 CPU 워커는 시스템 RAM을 공유하므로 합산하지 않는다.

게이트웨이 실행 후 브라우저에서 [http://127.0.0.1:8080/](http://127.0.0.1:8080/)을 열고 기존 관리 토큰 `KIKI_WORKER_TOKEN`으로 연결한다.

`-model-dir`과 `-cache-dir`을 지정하면 모델 실행과 캐시 관리 기능이 활성화된다. 워커는 각각의 장치에서 기존 방식으로 실행한다. UI는 연결된 GPU/CPU, 가용 메모리, 레이어 예약, 관리 모델의 복구 시도·성공 횟수, 다운로드 진행률과 캐시 상태를 2초마다 조회한다. 모델 실행·종료 및 캐시 검증·삭제·정리와 중단 다운로드 재개 설정을 제공한다.

Windows Chrome 통합 시험은 `node scripts/test_web_ui.mjs`로 재현할 수 있다. 공개 GGUF 다운로드와 로컬 CPU RPC 실행이 필요하다.

### Web UI 모델 채팅

모델을 실행한 뒤 채팅 메뉴에서 추론 토큰 `KIKI_API_TOKEN`을 별도로 입력한다. 실행 모델 ID가 자동으로 표시되며, 메시지와 최대 생성 토큰을 지정해 전송한다.

응답은 스트리밍으로 표시된다. 생성 중지와 새 대화를 지원하며, 장애로 중단된 응답은 화면에 보존한다. 모델 복구가 완료되면 새 요청을 전송할 수 있다. 대화 이력은 게이트웨이의 세션 디렉터리에 저장되며 추론 토큰은 브라우저 메모리에 유지된다.

실제 스트리밍 장애 시험은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로>`로 실행한다.

### 채팅 세션 저장·복원

기본 세션 저장 디렉터리는 게이트웨이 실행 위치의 `kiki-chat/`이다. 실행 위치가 달라져도 같은 대화를 유지하려면 예를 들어 `-chat-dir D:\kiki-chat`과 같이 동일한 경로를 지정한다. `-chat-dir ""`은 세션 저장을 비활성화한다.

- 새 대화에서 첫 메시지를 보내면 세션을 만들고 정상 응답 또는 중단된 응답을 자동 저장한다.
- 저장된 대화 목록에서 선택, 제목 변경, 삭제가 가능하다. 로그인하면 최근 수정된 대화를 복원한다.
- 게이트웨이 재시작 후 기존 관리 모델은 자동으로 복원된다. 워커가 준비되면 추론 토큰을 입력하고 저장된 대화를 이어갈 수 있다.
- 저장이 실패하면 화면에서 저장 재시도 또는 미저장 차례 폐기를 선택한다. 저장되지 않은 생성 중 텍스트는 프로세스나 페이지가 갑자기 종료되면 유실될 수 있다.
- 대화는 로컬 JSON 파일에 평문으로 기록된다. 저장 디렉터리 접근 권한을 관리해야 한다. 관리·추론 토큰은 저장하지 않는다.

재시작과 대화 복원에 집중한 Chrome 통합 시험은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --persistence-only`로 재현한다.

### 모델 자동 재실행

관리 모델을 실행하면 성공한 모델 설정이 기본 `kiki-model-state/` 디렉터리에 저장된다. 실행 위치에 관계없이 같은 설정을 복원하려면 다음과 같이 동일한 경로를 지정한다.

```powershell
.\bin\kiki-gatewayd.exe -model-dir "D:\models" -model-state-dir "D:\kiki-model-state" -chat-dir "D:\kiki-chat"
```

재시작 직후 연결된 워커가 없어도 관리 모델은 자원 대기 상태로 남는다. 워커 heartbeat가 다시 들어오고 충분한 자원이 확인되면 기존 설정으로 예약·실행해 채팅이 가능해진다. UI에서 모델을 명시적으로 종료하면 저장 설정도 삭제되어 이후 재시작 시 자동 실행하지 않는다. `-model-state-dir ""`은 자동 복원을 비활성화한다.

실제 복구 시험은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --persistence-only`로 실행한다. 워커 없는 게이트웨이 시작, 5초 지연 재연결, 자동 모델 예약 및 기존 대화 연속 추론을 확인한다. 모델 경로를 생략하면 공개 소형 캐시 모델로 같은 복구 흐름을 시험한다.

### 여러 모델 동시에 실행하기

Web UI의 모델 관리에서 서로 다른 모델 ID와 GGUF 파일을 지정해 여러 모델을 실행할 수 있다. 모델별 준비 및 복구 상태와 워커·레이어 예약을 확인하고 개별 종료한다. 채팅 메뉴에서 실행 모델 또는 저장된 모델별 세션을 선택한다.

같은 PC의 CPU에서 여러 모델을 실행하려면 충분한 RAM과 서로 다른 ID·RPC 포트의 CPU 워커를 각각 실행한다. 예를 들어 관리 토큰을 설정한 상태에서 두 터미널에서 실행한다.

```powershell
.\bin\kiki-worker.exe -id cpu-a -device CPU -rpc 127.0.0.1:50052
.\bin\kiki-worker.exe -id cpu-b -device CPU -rpc 127.0.0.1:50053
```

동일 물리 호스트의 RAM 예약은 합산 관리한다. GPU는 장치별 독점 예약을 유지한다. 추론 API는 `model`에 모델 ID를 지정하며 복제본별 한 요청 제한 아래 여러 모델을 동시에 호출할 수 있다.

다중 모델 Windows Chrome 통합 시험은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --multi`로 재현한다.

### 동일 모델 복제본과 자동 전환

Web UI에서 모델 실행 시 **복제본 수**를 지정한다. 기본 1개, 최대 100개이며 각 복제본에 별도 워커와 모델 전체를 적재할 자원이 필요하다. 위 CPU 워커 두 개로 시험하려면 CPU 허용을 켜고 복제본 수를 2로 설정한다. 첫 복제본이 준비되면 채팅할 수 있다. 나머지는 자원 확보 후 합류한다.

모델 카드에서 준비 수, 복제본별 워커·메모리, 배정 건수, 추론 상태, 복구 횟수를 확인한다. 채팅과 API에서는 동일한 모델 ID를 계속 사용한다. 준비된 유휴 복제본 중 예상 처리 시간이 짧은 경로를 우선하고 동률이면 순환 배정한다. 모든 슬롯이 사용 중이면 모델별 큐에서 대기한다. 종료는 해당 모델의 모든 복제본에 적용된다. 수량 변경은 모델을 종료한 뒤 다시 실행한다.

실제 Windows Chrome 시험은 `node scripts/test_web_ui.mjs --replicas`로 실행한다.

### 스트리밍 중 복제본 전환

동일 모델 복제본을 2개 이상 설정하면 일반 텍스트 채팅 도중 장애가 발생할 때 다른 유휴 복제본에서 한 번 이어쓰기를 시도한다. 같은 말풍선 아래에 생성 중, 전환 중, 이어쓰기 중, 완료와 복제본 번호가 표시된다. 이전 출력 전체를 다시 생성해 대조하는 동안 잠시 기다릴 수 있다. 이미 보낸 내용과 일치하는 부분은 건너뛴다. 결과가 달라지거나 대체 복제본이 없으면 부분 답변을 유지하고 중단 사유를 표시한다.

Windows에서 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --replicas --midstream`으로 시험한다. [전환 화면 시안](chat-preview.html)도 브라우저에서 열 수 있다.

### 클러스터 토폴로지

왼쪽 **토폴로지** 메뉴(`/#/topology`)에서 모델 → 복제본 → 레이어 순서와 워커별 예약량을 확인한다. 호스트 아래 워커를 펼치면 RPC 주소와 메모리가 표시된다. 게이트웨이가 연결 및 복구 이벤트를 최근 500건까지 저장한다. 모델 상태 디렉터리를 활성화하면 새로고침·재접속·게이트웨이 재시작 후에도 이력이 유지된다. 2초 사이의 짧은 추론이나 상태 변화는 화면에 잡히지 않을 수 있다.

로컬 실험은 [19880 콘솔](http://127.0.0.1:19880/#/topology)을 사용한다. 기존 18780과 별도 프로세스이며 대화와 모델 상태도 분리했다. 워커의 `-cpu-quota-mib`는 예약 상한이며 실제 OS 메모리 제한은 아니다. [테스트 구성](ARCHITECTURE.md#로컬-토폴로지-실험)을 참고한다.


### 서비스 주소와 워커 자동 재시작

[컨트롤러 화면](http://127.0.0.1:19880/#/topology) 상단에서 주소를 복사한다. API 클라이언트는 `POST /v1/chat/completions`에 `Authorization: Bearer <KIKI_API_TOKEN>`과 JSON 본문을 보낸다. 현재 테스트 주소는 이 PC 전용이다. 내장 Web UI에만 로컬 자동 연결을 적용한다.

```json
{"model":"Qwen3-8B","messages":[{"role":"user","content":"안녕하세요"}],"stream":true}
```

워커를 시작할 때 `-supervise`를 지정하면 같은 장치에 감시 프로세스가 남아 비정상 종료된 워커와 RPC를 재실행한다. 영구 중지할 때는 감시 프로세스까지 종료한다. 호스트 재부팅과 감시 프로세스 자체의 장애에는 별도 OS 서비스 관리가 필요하다.

### 선택한 워커에 GGUF 배포

[워커 직접 실행 콘솔](http://127.0.0.1:19980/#/topology)에서 **워커에 모델 배포**를 펼친다. 모델 디렉터리나 캐시에서 GGUF를 선택하고 서비스 모델 ID, 문맥 길이, 대상 워커를 지정한 뒤 **배포 및 실행**을 누른다. 현재 19980 실험에서는 세 워커가 모두 사용 중이다. 다시 선택하려면 모델 관리에서 기존 서비스를 종료한다. RPC 분할 실험용 19880과 상태 및 세션이 다르다.

- 각 워커의 디스크와 메모리에 전체 모델이 들어가야 한다. 별도 장치의 메모리를 합쳐야 하는 대형 모델은 기존 모델 관리 메뉴에서 RPC 분할을 사용한다.
- 기존 워커 실행 인수에 `-serve 127.0.0.1:19985 -deploy-dir <전용폴더>`를 추가한다. 같은 PC에서는 각 워커에 서로 다른 RPC·추론 포트와 폴더를 지정한다. 실험의 RPC 포트는 19982~19984, 추론 포트는 19985~19987이며 각 CPU 예약 한도는 6400 MiB다.
- 외부 클라이언트는 API 토큰과 서비스 모델 ID로 `POST http://127.0.0.1:19980/v1/chat/completions`에 요청한다. 현재 주소는 이 PC에서만 접근할 수 있다. [채팅](http://127.0.0.1:19980/#/chat)은 로컬 자동 접속을 지원한다.
- 배포 파일은 서비스 종료 후에도 남는다. 운영 전 디스크 여유를 확인한다. 전송은 신뢰하는 격리망에서만 사용한다.

### 배포 워커의 디스크 캐시

[캐시 관리](http://127.0.0.1:19980/#/cache) 상단에서 워커별 디스크 여유, 캐시 사용량, 전송 예약 및 모델 파일을 확인한다. 하단 게이트웨이 캐시와 별도로 관리한다.

- 기본 한도는 워커당 20 GiB(`-deploy-cache-mib 20480`), 새 파일 전송 후 유지할 여유는 1 GiB(`-deploy-reserve-mib 1024`)다. UI에서 한도를 적용하면 전용 디렉터리에 저장되어 재시작 후에도 기본값보다 우선한다.
- 한도 축소 또는 새 파일 전송 시 필요하면 가장 오래 사용하지 않은 모델부터 정리한다. 실행·검증 중인 파일은 보호한다. 한도를 보호 용량보다 작게 줄일 수 없다.
- **미사용 정리**는 선택한 워커의 미사용 모델 전체를 삭제한다. 파일 목록에서는 한 개씩 삭제할 수 있다. 원본 파일은 워커 배포 디렉터리 밖에 보관한다.
- 디스크 여유는 해당 볼륨의 현재 값이다. 같은 디스크를 사용하는 워커들의 수치를 더하면 안 된다. 예약은 워커별로 적용되며 운영체제의 다른 쓰기까지 제한하지 않는다.

### 레이어 배치 화면

[레이어 배치](http://127.0.0.1:18780/#/layers)에서 모델과 복제본별로 번호를 선택하면 담당 워커, 장치, 구간과 예약 메모리를 확인할 수 있다. 번호는 0부터 시작하고 출력층은 따로 표시한다. 배치는 스케줄러가 정한 순서이며, 상단 GPU 메모리는 다른 앱까지 포함하는 워커 보고값이다.

### CPU와 GPU의 레이어 수 지정

[모델 관리](http://127.0.0.1:18780/#/models)에서 CPU 사용을 허용하고 GPU 레이어 수를 18로 지정하면 36층 Qwen3-8B에서 CPU가 L0–17을, GPU가 L18–35 및 출력층을 맡는다. 0은 자동이며 CPU 단독 지정값이 아니다. [레이어 배치](http://127.0.0.1:18780/#/layers)에서 각 번호를 클릭해 워커와 구간 예약량을 확인한다.

### 자동 레이어 벤치마크

[벤치마크](http://127.0.0.1:18780/#/benchmark)에서 저장된 36층 RPC 모델 하나를 대상으로 자동 측정을 시작한다. 복제본이 하나이고 진행 중인 추론이 없어야 한다. 벤치마크를 시작하면 기존 추론 서비스가 일시 중지된다. CPU 단독과 GPU 9·18·27·36층에서 같은 입력으로 예열 1회, 본 측정 3회를 수행한다. 0층은 이 시험에서만 CPU로 강제된다. 모델 실행 폼의 0은 여전히 자동 배치다.

완료된 조건별 생성 속도 중앙값과 응답 시간을 비교한다. 속도가 가장 빠른 구성을 추천하며 자동 적용하지 않는다. 자원이 부족하면 5초마다 재시도한다. 작업 전체 제한 시간은 24시간이다. 중지 또는 완료 시 저장된 모델 설정으로 복원하며, 자원이 부족하면 복원도 대기한다. 최근 측정값은 모델 상태 디렉터리의 benchmark.json에서 확인할 수 있다.

[Qwen3-8B 실측 결과](PROGRESS.md)에서 RTX 3070의 GPU 36층이 두 번 모두 가장 빨랐다. 생성 속도 중앙값은 각각 63.03, 38.05 tok/s였다. 이 구성의 GPU 예약량은 5,499 MiB다.

### 실측 기반 자동 배치

모델 관리에서 GPU 레이어 수를 0으로 실행하면 저장된 최신 벤치마크와 워커 가용 메모리를 함께 확인한다. 양수는 지정 층수를 유지한다. [자동 배치 시험 UI](http://127.0.0.1:18980/#/benchmark)에서는 측정한 모델이 종료된 상태일 때 **측정 모델 자동 배치**를 누르면 측정 파일과 문맥, 여유 메모리 512 MiB, CPU 허용, 복제본 1개로 실행한다.

**실측 최고**는 과거 기록이고 **자동 배치 결정**은 실행 시점의 예약 결과다. 후보별 필요량과 가용량, 선택 또는 제외 사유, 실제 실행 워커와 예약량을 표시한다. 지원 모델은 실행 중에도 GPU 여유를 확인하고 복제본을 준비해 신규 요청 경로를 전환한다. [실제 판정 기록](docs/measurements/2026-12-24-auto-placement.json)

### 복제본 기반 실시간 레이어 재배치

[재배치 시험 UI](http://127.0.0.1:19180/#/benchmark)에서 GPU 여유 확보 목표와 최근 100건의 이력을 확인한다. 기본값은 장치당 384 MiB다. 값을 높이면 다른 프로그램에 남겨 둘 VRAM이 늘어난다. 이 설정은 자동 배치에 적용하며 GPU 메모리를 물리적으로 점유하지 않는다.

모델 상태 저장과 일치하는 벤치마크가 있는 36층 단일 RPC 모델에서 CPU 허용, GPU 레이어 0 자동을 선택한다. 같은 후보가 2초 간격으로 3회 확인되면 기존 서버를 유지하며 다른 RPC 워커에 임시 복제본을 준비한다. 새 서버가 준비되면 같은 /v1/chat/completions 주소에서 신규 요청을 전환한다. 이전 응답이 끝나야 기존 예약을 반환한다. 화면에서 현재 경로와 이전 경로, 전환 단계 및 이력을 확인할 수 있다.

두 배치를 동시에 수용할 별도 워커와 메모리가 필요하다. 중복 예약이나 준비 실패 시 기존 경로를 유지하고 전환을 보류한다. 기존 슬롯 사용 중에는 전환 과정에서 최대 90초까지 기다릴 수 있다. 동시성 한도, 클라이언트 시간 제한, 워커 자체 장애는 여전히 적용된다. [실제 전환 기록](docs/measurements/2026-12-24-rolling-events.json)

### 추론 대기열과 자동 증감

[추론 부하 화면](http://127.0.0.1:19280/#/traffic)에서 모델별 대기 건수, 처리 중인 복제본, 초당 완료 건수, 응답 시간 P95, 워커별 처리 시간과 증감 이력을 확인한다. 2초마다 갱신한다. 대시보드 지표와 최근 증감 이력은 해당 모델을 실행하는 동안 메모리에 보관한다.

모델 관리에서 기본 복제본 수를 1, 자동 증설 최대치를 3으로 지정하면 워커 여유에 따라 1~3개를 유지한다. 최대치 0은 기본 개수로 고정한다. 워커를 직접 지정한 배포는 고정 개수를 사용한다. 자동 증설에는 같은 모델을 추가로 적재할 수 있는 별도 RPC 자원이 필요하다.

관리 API POST /internal/models 예시

```json
{"id":"Qwen3-8B","file":"Qwen3-8B-Q4_K_M.gguf","context":2048,"allow_cpu":true,"replicas":1,"max_replicas":3}
```

모델별 최대 64건이 대기하며 대기 한도는 시도당 90초다. 운영 클라이언트는 모델 실행 시간을 포함한 타임아웃을 설정한다. 테스트는 [부하 시험 스크립트](scripts/test_queue.mjs)로 재현할 수 있다. KIKI_API_TOKEN 및 KIKI_WORKER_TOKEN이 설정된 환경에서 실행 중인 시험 게이트웨이를 대상으로 아래 명령을 실행한다.

```powershell
node scripts/test_queue.mjs 19280 Qwen3-8B 16 queue-test.json
```

### 물리 장치 공유와 성능 기반 자동 축소

[추론 부하 화면](http://127.0.0.1:19380/#/traffic)에서 같은 장치에 연결된 워커, 최근 요청의 입력 길이와 출력 예산, 후보별 예상 소요 시간, 증설 전후 처리량과 지연을 확인할 수 있다. 자동 증설 최대치를 기본 복제본 수보다 크게 지정하면 실제 처리 결과를 비교한다. 성능 저하 시 새 복제본의 진행 요청이 끝난 뒤 반환하고 2분 동안 재증설을 보류한다. 측정 및 판정 기준은 [아키텍처](ARCHITECTURE.md)에 정리했다.

같은 물리 호스트의 워커는 동일한 -host-id를 사용한다. NVIDIA GPU가 유일하게 식별되지 않으면 같은 물리 장치를 가리키는 CUDA 및 Vulkan 워커에 같은 -physical-id를 지정한다. UI의 backend 표시는 다른 백엔드와의 물리적 동일성이 확인되지 않은 경우다.

[실제 Qwen3-8B 동시 부하 기록](docs/measurements/2026-12-24-adaptive.json) · [입력 길이별 경로 선택 기록](docs/measurements/2026-12-24-eta.json)

### 워커별 성능 학습

[성능 학습 화면](http://127.0.0.1:19480/#/profiles)에서 모델을 선택하면 워커와 물리 장치, GGUF 파일명, 문맥 및 레이어 배치별로 누적 토큰 수, 복원 건수, 최근 처리 시간과 예측 오차를 확인할 수 있다. [추론 부하 화면](http://127.0.0.1:19480/#/traffic)에서는 최근 요청에 적용된 학습 건수와 예상 입출력 토큰을 확인한다.

게이트웨이에 -model-state-dir를 지정하면 해당 폴더의 profiles-v1 아래에 학습 결과를 저장한다. 같은 상태 폴더와 워커 ID로 재시작하면 자동 복원한다. 상태 폴더를 지정하지 않으면 메모리에서만 사용한다. 프로파일에는 대화 본문이나 인증 토큰을 저장하지 않는다. 새로 시작한 모델의 SHA-256이 달라지면 같은 파일명이어도 이전 프로파일과 분리한다.

일반 응답과 스트리밍 응답에서 사용량이 확인된 성공 요청을 학습한다. 첫 표본은 다음 요청의 학습용이며 오차 계산에서 제외한다. [재시작 전](docs/measurements/2026-12-24-profiles-before.json), [재시작 후](docs/measurements/2026-12-24-profiles-after.json), [혼합 길이](docs/measurements/2026-12-24-profiles-mixed.json) 시험 결과를 기록했다.

### 워커 간 네트워크 측정

[네트워크 화면](http://127.0.0.1:19580/#/network)에서 배치 당시의 경로·전송 비용 추정치, 현재 방향별 왕복 시간과 전송률, 모델 SHA-256을 볼 수 있다. [성능 학습 화면](http://127.0.0.1:19580/#/profiles)에서도 모델 해시를 확인할 수 있다.

워커에 별도 KIKI_LINK_TOKEN을 동일하게 설정하고 아래처럼 측정용 주소와 상대 워커를 지정한다. 토큰은 기존 워커 인증 토큰과 구분한다. 측정 포트는 RPC 포트와 별도다. HTTP로 전송하므로 격리된 신뢰망이나 루프백에서만 사용한다. 양쪽 시계를 동기화한다.

```text
cpu-1  -link-listen 127.0.0.1:19591 -link-peers cpu-2=127.0.0.1:19592,cpu-3=127.0.0.1:19593
cpu-2  -link-listen 127.0.0.1:19592 -link-peers cpu-1=127.0.0.1:19591,cpu-3=127.0.0.1:19593
cpu-3  -link-listen 127.0.0.1:19593 -link-peers cpu-1=127.0.0.1:19591,cpu-2=127.0.0.1:19592
```

측정은 선택 사항이며 미설정 시 기존 배치 기준을 유지한다. 방향별 링크 측정에는 성공 주기당 약 2 MiB가 사용된다. 측정치가 바뀌어도 실행 중인 모델이 네트워크 변화만으로 이동하지는 않는다.

## KIKI LLM Gateway 운영 화면

[운영 개요](http://127.0.0.1:19880/#/home) · [모델 채팅](http://127.0.0.1:19880/#/chat) · [데스크톱 캡처](docs/measurements/2026-12-26-gateway.png) · [모바일 캡처](docs/measurements/2026-12-26-gateway-mobile.png)

19880은 이번 로컬 실행 포트다. 다른 포트로 실행하면 해당 게이트웨이의 루트 주소를 연다. 왼쪽 메뉴 또는 Ctrl+K로 12개 화면을 검색한다. 운영 개요에서 실제 워커와 모델 상태, 예약량, 처리율, 최근 이벤트를 확인할 수 있다. 로컬 전용 모드는 루프백으로만 제공하고 외부 프록시로 노출하지 않는다.

이번 실행에는 같은 호스트의 CPU 워커 2개와 RTX 3070 워커 1개가 연결돼 있다. Qwen3-8B는 CPU에 18층씩 배치됐다. GPU는 연결만 되어 있다. 이전 디자인 초안의 예시 데이터는 제거했다.

### 운영 UI 회귀 시험

Windows에서 Go로 현재 소스의 bin/kiki-gatewayd.exe와 bin/kiki-worker.exe를 빌드한다. Chrome, Node.js, llama-server, rpc-server와 공개 모델을 받을 네트워크가 필요하다. 각 명령은 임시 디렉터리와 루프백 포트를 사용한다. 같은 CPU에서 여러 시험을 병렬로 돌리면 지연과 복구 시간에 영향을 준다.

| 명령 | 확인 항목 |
|---|---|
| `node scripts/test_web_ui.mjs --integrity` | 틀린 해시 거부, 정상 다운로드와 재검증, 실행 보호, 삭제 및 정리 |
| `node scripts/test_web_ui.mjs --supervised` | 자식 워커만 종료한 뒤 감시 프로세스의 자동 재시작과 후속 채팅 |
| `node scripts/test_web_ui.mjs --replicas` | 고정 복제본 장애 격리, 복귀, 재시작과 예약 해제 |
| `node scripts/test_web_ui.mjs --autoscale` | 기본 1개, 최대 2개, 기준 요청 4건 후 동시 요청 16건, 화면 이력과 예약 수 확인 |

일반 실행에서는 공개 stories15M GGUF를 사용한다. 스트리밍 장애와 다중 모델 검증에는 위의 Qwen3-8B 경로 인자를 추가한다. 시험이 종료한 프로세스와 삭제한 캐시는 시험 전용이다.

### 복제본 증설 판단 이력

[추론 부하 화면](http://127.0.0.1:20280/#/traffic) · [실제 캡처](docs/measurements/2026-12-27-scale.png)

게이트웨이에 `-model-state-dir`을 지정하면 완료된 증설 비교를 `scale-history-v1.json`에 최대 256건 저장한다. 같은 상태 디렉터리로 재시작하면 모델이 중지된 동안에도 비교 표를 볼 수 있다. 상태 디렉터리가 없으면 메모리에서만 유지한다. 화면에는 모델 해시, 문맥, 기존 및 추가 장치, 표본 수, 처리율, 처리·대기 포함 P95, 판정과 보류 기한이 표시된다.

성능이 저하된 구성은 저하 폭과 반복 횟수에 따라 30분~48시간 동안 비슷한 요청에서 자동 재증설을 보류한다. 모델 해시와 문맥, 기존·추가 물리 장치 구성, 복제본 단계가 같고 평균 예상 작업량이 기존 기준의 ±25% 이내인 경우에 적용한다. 별도 장치는 계속 후보가 된다. 수동 실행과 장애 복구에는 이 제한을 적용하지 않는다.

재현하려면 별도 로컬 19980 게이트웨이에 같은 CPU의 워커 두 개와 stories15M GGUF 모델을 준비한다. 모델 ID는 elastic, 문맥은 1024, 기본 1개와 최대 2개로 설정한다. 인증 환경 변수 KIKI_WORKER_TOKEN, KIKI_API_TOKEN을 설정하고 `node scripts/test_scale_history.mjs learn`을 실행한다. 실제 성능 저하가 관측된 경우에만 같은 상태 디렉터리로 재시작하고 `node scripts/test_scale_history.mjs restart`로 검증한다. 성능 저하가 재현되는지는 하드웨어와 부하에 따라 달라진다.

### 자동 보류 시간과 수동 제어

[추론 부하 → 복제본 증설 판단 이력](http://127.0.0.1:20280/#/traffic) · [Chrome 화면](docs/measurements/2026-12-27-probe-retest.png)

성능 저하 판정 후 다음 두 지표 중 더 긴 시간을 적용한다.

| 처리량 감소 | 처리 P95 증가 | 기본 보류 |
|---|---|---|
| 40% 이상 | 100% 이상 | 6시간 |
| 20% 이상 | 50% 이상 | 2시간 |
| 위 구간 미만 | 위 구간 미만 | 30분 |

직전 유사 비교가 7일 이내의 저하라면 연속 횟수를 올린다. 이번 기본 시간에 두 번째는 2배, 세 번째는 4배를 적용하며 최대 48시간이다. 비교 성공 또는 직전 유사 비교와 7일 초과 간격이면 횟수가 초기화된다.

- **보류 해제**는 해당 기록의 차단을 해제한다. 이후 일반 증설 기준을 적용하며 과거 저하 기록은 보존한다.
- **재시험**을 누르고 확인하면 즉시 게이트웨이가 고정된 시험 문장으로 부하를 만든다. 유휴 모델에서만 시작할 수 있다. 임시 복제본을 적재해 증설 전후 각각 최소 8건을 측정한다. 예열은 제외하고 요청당 최대 64토큰을 생성한다. 사용자의 대화는 재사용하지 않는다.
- 성능 저하가 없으면 자동 해제하고 다시 저하되면 최대 48시간까지 보류를 연장한다. 시험용 복제본은 결과와 관계없이 회수한다. 일반 요청이 들어오거나 장치 연결이 끊겨 비교를 완료하지 못하면 기존 보류를 유지한다.
- 회귀 시험은 활성 보류가 있는 elastic 모델과 관리 토큰으로 `node scripts/test_scale_history.mjs retest retest.json 20180`을 실행한다. 이 모드는 재시험 API만 호출하며, 별도로 사용자 추론을 전송하지 않는다.

### 만료 후 유휴 자동 재시험

[20280 추론 부하 화면](http://127.0.0.1:20280/#/traffic)에서 보류 기한, 가장 빠른 실행 시각, 대기 사유와 측정 단계를 확인한다. 별도의 브라우저나 버튼 조작 없이 게이트웨이 자체가 검사한다. 기한은 재시험을 시작할 수 있는 가장 이른 시점이다. 비교가 끝나기 전까지 해당 조합의 자동 증설은 계속 제한된다.

- 모든 관리 모델에 대기·처리 중인 요청이 없고 마지막 요청 종료 후 20초 이상 지났을 때 시험한다. 기존 모델과 물리 장치 구성, 증설 가능 수가 맞아야 한다.
- 일반 요청이 들어오면 자동 측정을 중단하고 다시 20초 이상 유휴 상태가 되기를 기다린다. 적재 실패나 측정 오류는 5분 후 재시도한다.
- 저하 기준을 벗어나면 보류가 자동 해제된다. 실제 증설은 이후 일반 부하 조건에서 진행한다. 성능이 계속 나쁘면 가변 보류 기간을 다시 적용한다.

### 로컬 CPU 복제본 회복 시험 (2026-12-27)

동일 호스트에서 두 CPU 워커의 연산을 한 논리 CPU에 집중한 뒤 서로 다른 논리 CPU로 분리했다. 유휴 자동 재시험이 보류를 해제했고 이후 일반 요청이 몰리자 복제본이 다시 2개로 늘었다. 일반 요청 56건이 모두 성공했다. 시험용 상태 사본에서 2시간 보류 만료 시각만 앞당겼다. [실측 기록](PROGRESS.md)과 [증설 화면](docs/measurements/2026-12-27-cycle-burst.png)을 참고한다.

### Qwen3-8B의 6시간 보류 실측 (2026-12-27)

로컬 CPU 워커 2개에서 6시간을 실제로 기다린 뒤 유휴 자동 재시험과 보류 해제, 일반 요청에 따른 재증설을 확인했다. 최초 경합 부하에서 20건 중 10건이 대기 한도를 초과했다. 해제 후 직렬 4건 및 동시 10건은 모두 성공했다. [시간대별 결과와 측정 파일](PROGRESS.md)을 참고한다.

최초와 동일한 조건으로 재검증한 [직렬 4건과 동시 16건](docs/measurements/2026-12-27-qwen-long-repeat.json)도 20건 모두 성공했다.

## v0.11.0 · Node Agent

Windows 또는 Linux에서 호스트당 한 개를 실행한다. 게이트웨이와 동일한 `KIKI_WORKER_TOKEN`을 설정하고 주소를 실제 게이트웨이에 맞춘다.

```powershell
go build -o bin/kiki-agent.exe ./cmd/kiki-agent
.\bin\kiki-agent.exe join --gateway http://127.0.0.1:18780
```

[워커 현황](http://127.0.0.1:18780/#/workers)의 물리 노드 표에 CPU, RAM, GPU, VRAM과 연결 워커가 표시된다. 호스트명 대신 `-host-id`를 지정한다면 같은 PC의 워커에도 같은 값을 사용한다. 에이전트는 장치를 보고하고 기존 워커가 추론을 담당한다. 로컬 시험에서는 RTX 3070 한 장을 감지했고 에이전트 종료 후에도 기존 CPU 워커가 추론을 완료했다.

## v0.12.0 · 워커 자동 실행

게이트웨이에 설정한 KIKI_WORKER_TOKEN을 에이전트에도 설정한다. rpc-server와 llama-server가 PATH에 있어야 한다. 같은 호스트에 에이전트 한 개를 실행하고 사용하지 않는 연속 포트를 지정한다. 아래 예시는 18780 게이트웨이를 사용한다.

```powershell
go build -o bin/ ./cmd/...
.\bin\kiki-agent.exe join --gateway http://127.0.0.1:18780 -rpc-base 20683 -gpu-allow Vulkan0 -ram-limit-mib 4096 -vram-limit-mib 512
```

기본값은 CPU와 llama.cpp에서 확인한 GPU 워커 자동 실행이다. 기존 수동 실행 예제와 함께 쓸 때는 포트와 워커 ID를 구분한다. 장치 조회만 하려면 `-manage=false`를 사용한다. `-gpu-allow`와 `-gpu-exclude`는 쉼표로 구분한 장치명 또는 식별 가능한 NVIDIA UUID를 받으며 제외가 우선이다. `-gpu-exclude "*"`는 CPU만 실행한다. 워커 현황에서 예약이 없는 관리 워커를 시작·중지하거나 GPU를 제외·허용할 수 있다. [로컬 시험 기록](PROGRESS.md)

## v0.13.0 · 노드 운영

워커 현황에서 노드의 디스크 여유와 공유 캐시를 확인하고 **모델 배포**에서 대상 워커를 선택합니다. **캐시 관리**에서 한도 변경과 미사용 파일 정리가 가능합니다. 워커를 중지한 뒤 **설정**에서 메모리 한도와 CPU 스레드 수를 지정하고 다시 시작합니다. 0은 기본값입니다. 에이전트의 기본 공유 경로는 `-cache-dir kiki-node-cache`입니다.

기본 실행은 네이티브 Go입니다. Linux에서 `KIKI_WORKER_TOKEN`을 환경에 설정한 후 아래 명령으로 등록 전용 컨테이너를 실행할 수 있습니다. 추론에는 `--build-arg RUNTIME_IMAGE=...`로 llama-server와 rpc-server가 포함된 이미지를 지정하고 UID 10001이 쓸 수 있는 영구 볼륨, `-manage=true -cache-dir /cache`, GPU 사용 시 장치와 드라이버를 제공하세요.

```sh
mkdir -p bin/container
CGO_ENABLED=0 GOOS=linux go build -o bin/container/ ./cmd/kiki-agent ./cmd/kiki-worker
podman build -f Containerfile.agent -t localhost/kiki-agent:0.13.0 bin/container
podman run --rm --network host -e KIKI_WORKER_TOKEN localhost/kiki-agent:0.13.0 -manage=false -gateway http://127.0.0.1:18780
```

## v0.14.0 · Podman 노드 설치

Go 바이너리에는 llama.cpp가 들어 있지 않습니다. 네이티브 기본 모드는 별도 `llama-server`, `rpc-server`를 호출합니다. [추론 이미지](deploy/Containerfile)는 공식 llama.cpp 서버 이미지에 에이전트와 워커를 추가합니다. 토폴로지에서 대상 워커를 선택해 전체 모델을 배포하세요. RPC 레이어 분할은 네이티브 기본 모드를 사용하세요.

```bash
# Linux, rootless Podman + systemd + Go
# Export KIKI_WORKER_TOKEN matching the local gateway first.
mode=cpu  # cpu | cuda (NVIDIA CDI) | wsl (/dev/dxg)
bash deploy/build.sh "$mode"
bash deploy/install.sh "$mode" http://127.0.0.1:8080 node01
systemctl --user status kiki-agent
journalctl --user -u kiki-agent -n 30
```

[설치 스크립트](deploy/install.sh)는 사용자 Quadlet `kiki-agent.container`와 `~/.config/kiki/worker.env`를 관리합니다. 로그인 전 시작은 `loginctl enable-linger "$USER"`가 필요합니다. WSL은 배포판 시작 시 적용됩니다. Windows 부팅 시 WSL 자동 시작은 별도입니다. 게이트웨이도 독립적으로 시작하고 상태 디렉터리를 유지해야 합니다. 재현 가능한 빌드에는 `KIKI_BASE`로 검증한 이미지 digest를 지정하세요.

## v0.15.0 · Runtime Manager

운영자가 신뢰하는 llama.cpp 실행 파일 두 개(`llama-server`, `rpc-server` 또는 `ggml-rpc-server`)와 라이브러리를 한 디렉터리에 준비합니다. [패키징 도구](deploy/pack-runtime.py)가 ZIP과 SHA-256을 포함한 항목을 만듭니다. 게이트웨이와 에이전트의 RPC 빌드를 맞추고 기존 워커 토큰을 환경에 설정하세요.

```bash
python3 deploy/pack-runtime.py ./trusted-bin ./packages http://127.0.0.1:21590 b13728 cuda > entry.json
printf '[%s]\n' "$(cat entry.json)" > catalog.json
python3 -m http.server 21590 --bind 127.0.0.1 --directory ./packages &
kiki-agent join -gateway http://127.0.0.1:8080 -runtime-catalog "$PWD/catalog.json"
```

카탈로그는 JSON 배열입니다. OS·아키텍처별로 cuda, vulkan, cpu 항목을 추가하세요. 각 백엔드에서 첫 항목이 설치 대상입니다. ZIP은 HTTPS 또는 루프백 HTTP로 제공합니다. Podman에서는 `KIKI_RUNTIME_CATALOG="$PWD/catalog.json" bash deploy/install.sh wsl`로 설치합니다. Quadlet은 설정 디렉터리에 카탈로그를 복사합니다. 이후 그 파일을 갱신하세요.

워커 현황에서 모델을 종료하고 노드의 모든 워커를 중지한 뒤 **런타임 업데이트** 또는 **롤백**을 선택합니다. 준비 완료 후 워커를 다시 시작합니다. 카탈로그를 지정하지 않으면 기존 방식으로 실행됩니다.

## v0.16.0 · 중앙 Runtime Registry

v0.15 패키징 도구로 만든 항목들을 JSON 배열에 담아 게이트웨이에 둡니다. 각 항목의 `version`은 배포판 식별자입니다. 같은 배포판에 속하는 OS·아키텍처·백엔드별 패키지에는 같은 식별자를 씁니다. 각 ZIP의 SHA-256은 고유해야 합니다. 기존 인증 환경 변수를 설정하고 두 명령을 별도 터미널에서 실행합니다.

```sh
kiki-gatewayd -listen 127.0.0.1:8080 -model-dir ./models -runtime-registry ./registry.json
kiki-agent join -gateway http://127.0.0.1:8080 -runtime-sync
```

첫 실행 시 호환 백엔드의 첫 항목을 사용합니다. 이후에는 저장된 버전을 복원합니다. 목록을 편집했다면 활성 패키지를 유지하고 게이트웨이를 재시작합니다. 워커 현황에서 중앙 버전 적용, 이전 버전 롤백 및 동기화 재시도를 선택할 수 있습니다. 모델을 종료하고 모든 예약을 해제해야 변경할 수 있습니다.

`-runtime-sync`는 게이트웨이가 제공한 코드를 실행하도록 허용합니다. 신뢰할 수 있는 게이트웨이에만 연결하세요. 원격 연결에는 HTTPS가 필요합니다. Podman 설치 시 `KIKI_RUNTIME_SYNC=1`을 설정합니다. 로컬 카탈로그와 동시에 사용하지 않습니다.

## v0.17.0 · RPC 사전 검사와 자동 롤백

워커 현황 → 중앙 Runtime Registry에서 **검사**를 선택하면 활성 버전을 유지한 채 후보 패키지를 검사합니다. **적용**과 **이전 버전 롤백**도 동일한 검사를 수행합니다. 모델 예약을 먼저 해제하세요. 결과 표에서 각 행의 화살표는 클라이언트에서 서버로 향합니다.

업데이트 후 실제 생성까지 검사하려면 게이트웨이에 `-runtime-canary /path/to/small.gguf`를 추가합니다. 연결된 RPC 워커 하나에서 실행할 수 있는 작은 모델을 사용하세요. 옵션을 생략하면 워커 재연결과 RPC 장치 조회까지만 검사합니다. 실패 시 기존 배포판으로 자동 복귀하며 **복구 미완료**가 보이면 해당 노드 상태를 점검하고 동기화를 재시도하세요.
