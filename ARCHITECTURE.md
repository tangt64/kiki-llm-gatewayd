# 단일 LLM의 이기종 GPU 분할 아키텍처

**한국어** · [English](ARCHITECTURE.en.md)

## v0.20.0-beta.8 · Windows 공유 서버의 레이어와 GPU 관찰 (공개 베타)

`-shared-inspect`는 Windows 루프백 리스너의 소유 PID, 시작 시각, 로드된 ggml 모듈과 프로세스별 GPU 카운터를 확인한다. `GET /internal/ui/shared`의 `placement`는 관찰 시각, 전용·공유 메모리, CPU와 GPU 엔진 시간 차이를 제공한다. PID나 시작 시각이 바뀌면 이전 구간을 재사용하지 않는다. 30초 넘은 표본과 오프라인 상태는 제외한다.

관리자가 지정한 GGUF만 읽고 `/props`의 모델 경로와 대조한다. 시작 로그의 첫 512 KiB까지만 읽어 같은 실행의 적재 완료와 리스너를 확인한다. 반복층 수와 출력층을 분리하고, 개별 장치 배정이 모두 기록된 경우에만 번호별 지도를 표시한다. GPU 메모리나 단순 모듈 로드로 레이어 수를 추정하지 않는다. 프로세스 메모리 내용, 원본 로그, 모델 경로는 UI에 전송하지 않는다.

서버의 백엔드와 레이어 정보는 Windows 게이트웨이가 수집한다. 컨테이너 `kiki-agent-cuda`는 선택 사항이며 카드 전체의 VRAM만 별도로 보고한다. 공유 모드에서 다른 이미지 4개를 함께 기동할 필요는 없다. [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt)

## v0.20.0-beta.7 · Windows 공유 서버와 CUDA Agent (공개 베타)

Windows의 `kiki-gatewayd -shared-model Qwen3-8B`가 기존 루프백 서버의 `/health`와 `/v1/models`를 확인한 뒤 같은 모델의 채팅 요청만 전달한다. 다른 모델 요청은 400, 공유 서버 또는 모델이 준비되지 않으면 503을 반환한다. 관리형 모델 디렉터리나 런타임 레지스트리와 함께 사용할 수 없다.

`kiki-agent cuda-observe`는 `/dev/dxg`와 읽기 전용 WSL 드라이버로 CUDA UUID를 수집한다. 3초마다 nvidia-smi 표본과 대조해 전용 디렉터리의 `cuda.json`을 원자적으로 교체한다. 네트워크, 토큰, 모델 볼륨이 필요 없다. Gateway는 관리 인증이 필요한 `GET /internal/ui/shared`에서 12초 넘은 표본을 제외한다. 이 값은 관찰용으로만 사용한다. 공용 모델에 VRAM을 중복 예약하거나 Agent 장애를 모델 장애로 처리하지 않는다.

공개 이미지 5종 중 공유 서버 구성에 쓰는 컨테이너는 `kiki-agent-cuda` 하나다. 기존 서버와 네이티브 Gateway는 Windows에서 실행한다. `roles.txt`의 각 행은 역할, 태그, 서명된 다이제스트 참조 순서다. [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt)

## v0.20.0-beta.6 · Coordinator 모델 자동 복제와 사전 복제 (공개 베타)

GHCR의 Gateway, Coordinator, Agent, Demo는 Linux amd64 CPU 이미지다. RTX 3070 실측에는 별도로 빌드한 CUDA Agent를 사용했다. 기본 Compose 구성은 Agent에서 Coordinator를 실행한다. 별도 Coordinator를 사용하면 Gateway가 공유 IPC 볼륨으로 네트워크가 차단된 컨테이너와 통신한다. [두 구성의 복구 실측](PROGRESS.md)

### GPU 가용량과 예약

Agent와 워커는 PATH에서 `nvidia-smi`를 찾고 Linux에서는 `/usr/lib/wsl/lib/nvidia-smi`도 확인한다. 장치 이름이 유일하거나 지정한 UUID와 일치할 때만 측정값을 연결한다. CUDA 순번과 드라이버 순번이 같다고 가정하지 않는다. `devices[].vram`은 측정 출처와 드라이버·런타임 원본을 MiB로 보존한다. -1은 미측정, 0은 실제 0이다. 두 값이 있으면 작은 쪽을 `free_mib`에 기록한다. WSL 드라이버 조회 실패나 모호한 매핑은 신규 GPU 배치를 막는다. 드라이버 도구가 없는 일반 환경은 기존 런타임 단독 측정을 지원한다.

게이트웨이는 예약 잠금 안에서 최신 워커와 동일 UUID 별칭, 매칭되는 Agent의 작은 값을 취하고 GPU 여유 목표를 뺀 뒤 노드·워커 상한을 적용한다. 30초를 넘은 워커 표본과 20초 이상 지난 관리 노드는 제외한다. 동일 UUID는 한 게이트웨이에서 한 번만 예약한다. 메모리 기반 자동 배치에서 장치 수가 같고 GPU가 반복층을 하나 이상 담을 수 있으면 검증된 GPU를 출력 장치로 우선한다. 유효한 벤치마크와 명시한 레이어 수는 계속 우선한다. `group.vram`은 배치 당시의 측정값·한도·예약량을 보존한다. 다른 프로그램이 이후 사용하는 VRAM까지 통제하지는 않는다.

선택된 Agent는 GGUF가 없으면 가입 시 인증한 TLS 연결을 통해 Gateway에서 파일을 받는다. 모델 관리 화면에서 대기 노드를 선택해 실행 전에 파일을 복제할 수도 있다. 같은 노드의 워커에는 Agent가 관리하는 루프백 RPC로 직접 연결한다.

관리자가 지정한 호스트의 가입된 Coordinator 경로로만 사전 복제한다. Gateway당 한 건, 최대 30분이며 요청 취소 시 연결을 닫는다. 별도 세션에는 추론 키와 워커 경로가 없다. Agent의 검증 응답과 요청한 SHA-256이 일치하고 경로 세대가 유지되어야 성공한다. 배치 전 캐시 고정은 전송 세션 종료 시 해제한다. 같은 모델 세션에서 GPU를 포함한 원격 실행을 복구할 때만 llama-server에 `--no-warmup`을 전달한다. 첫 추론으로 초기화 비용이 이동할 수 있어 준비 시각과 첫 답변 완료 시각을 구분한다.

Gateway 보조 프로세스는 세션마다 지정된 파일 전용 스트림(255)을 한 번만 허용한다. 원격 RPC는 기존 배치 인덱스를 유지한다. 캐시 전송은 진입 잠금으로 직렬화한다. 할당량·디스크 여유를 확인하고 크기·SHA-256 검증과 디스크 동기화를 마친 임시 파일만 이름을 변경해 등록한다. llama-server 종료까지 삭제를 방지한다. 신뢰하는 저장소에서 파일 식별자·크기·수정 시각이 같으면 검증 결과를 메모리에서 재사용한다. Agent 재시작 후에는 재검증한다. 손상된 관리 캐시는 실행을 거부하므로 해당 항목을 삭제 후 재시도한다. 진행 중 요청과 KV 상태는 이전하지 않는다.

장애 직후에는 이전 실행의 준비 상태가 잠시 남을 수 있다. 복구를 측정할 때는 복구 횟수가 증가하고 모델이 준비된 시점을 함께 확인한다. [GPU 실측](PROGRESS.md)

## v0.20.0-beta.5 · 워커 노드 Coordinator (로컬 빌드)

Compose 환경에서 가입한 Agent가 llama-server를 실행한다. Gateway는 배정된 레이어 합계가 가장 큰 실행 가능 노드를 선택하고 동률이면 호스트 ID 순으로 정한다. 모델 화면에 coordinator_host를 표시한다. 후보 노드의 /models에 같은 GGUF를 준비해야 하며 Agent가 실행 전 SHA-256을 검증한다.

KIKI_COORDINATOR_OFFER=1로 가입한 노드가 역방향 TLS 연결로 실행 가능 상태를 알린다. KIKI_REMOTE_COORDINATOR=1로 원격 모드를 사용한다. Gateway 보조 프로세스가 yamux로 제어·RPC·HTTP를 중계하며 세션 종료 시 노드 프로세스를 정리한다. Gateway는 데이터 경로에 남는다. 신뢰하는 노드에서만 사용한다. 실행 상태 이전 및 GGUF 자동 복제는 포함하지 않는다.

## v0.20.0-beta.4 · 추론 코디네이터 분리

컨테이너 Gateway는 GPU와 llama.cpp 없이 동작한다. 별도 Coordinator가 llama-server를 관리하고 모든 모델 레이어와 출력층은 RPC 워커가 담당한다. 네이티브 모드에서는 기존 로컬 런타임도 지원한다.

Gateway는 인증·스케줄링·예약·준비 상태 확인·복구를 담당한다. 관리 대상 클라이언트가 작업별 Unix 소켓으로 HTTP 및 역방향 TLS RPC를 중계한다. 신뢰하는 두 서비스만 /run/kiki를 공유한다. Coordinator는 외부 네트워크 없이 모델과 캐시를 읽기 전용으로 마운트한다. 제어 연결 종료 시 자식 프로세스를 종료한다. 스택마다 독립 볼륨을 사용한다. 현재 Coordinator와 Gateway는 동일 호스트에 배치한다.

## v0.20.0-beta.3 · 컨테이너 공개

Gateway와 Agent는 SHA-256으로 확인한 b9400 CPU RPC 런타임을 사용한다. Gateway는 CA·채팅·모델 상태를, Agent는 가입 정보·캐시를 각각 독립 볼륨에 저장한다. scratch 게스트에는 공개 CA, 자체 TLS 키, 초대 및 추론 토큰만 제공한다. 루프백 HTTPS 28443·29443만 노출한다. llama-server는 여전히 Gateway에서 실행한다.

## 게이트웨이 자체 CA와 무중단 인증서 교체

`-tls-auto`는 영속 상태 폴더의 `tls` 아래에 P-256 CA와 서버 키 쌍을 저장한다. 가입 토큰은 서버가 설정한 HTTPS 주소, 호스트, 공개 CA, 난수를 담는다. 에이전트와 워커는 전용 신뢰 저장소에서 호스트와 체인을 검증한다. 노드 인증에는 기존 노드별 Bearer 자격 증명을 쓴다. 서버는 수명의 2/3가 지나면 새 서버 키와 인증서를 저장하고 TLS 핸드셰이크에서 교체한다. 실패하면 기존 인증서를 만료 시까지 유지하고 UI에 실패를 표시한다. 수동 PEM과 자동 모드는 동시에 사용하지 않는다.

## v0.20.0-beta.2 · 노드 인증과 RPC 전송

`/internal/enrollment`는 관리 전용이다. 호스트에 묶인 일회용 토큰은 HTTPS `/internal/enroll`에서 만료 전에 한 번만 교환한다. 게이트웨이는 `-model-state-dir/enrollment.json`에 SHA-256 다이제스트와 상태를 저장한다. 상태 디렉터리가 비어 있으면 메모리에만 저장한다. 노드 자격 증명은 해당 호스트의 인벤토리·워커 보고·종료·터널에만 사용한다.

워커는 게이트웨이 인증서를 검증하고 TLS 1.3 위에서 HTTP/1.1 Upgrade로 `/internal/rpc`에 연결한다. 게이트웨이와 워커에서 각각 루프백 구간만 평문이다. 워커가 새 대기 연결을 공급하고 게이트웨이가 실제 연결 수와 최근 연결 시각을 집계한다. 인증 방식은 서버 인증서와 노드별 Bearer 조합이다. 폐기하면 대기·활성 터널을 닫고 인벤토리와 워커를 제거한다.

## 베타 서명 검증

CI 산출물의 GitHub 다이제스트를 대조한 후 Windows CNG에 보관한 내보내기 금지 RSA-3072 키로 두 압축 파일, release.json, SHA256SUMS를 각각 SHA-256으로 서명했다. OpenSSL 검증 4건 통과, 변조본 거부. CI에는 개인 키를 전달하지 않는다.

## v0.20.0-beta.1 로컬 실행

`kiki start`는 데이터 폴더를 잠그고 OS별 llama.cpp b9400 압축 파일의 SHA-256을 확인한 뒤 게이트웨이와 에이전트를 실행한다. 매 실행마다 새 인증 정보를 사용하고 루프백에서 워커 등록을 확인한다. 모델과 대화 기록은 실행 파일과 분리된다. [실행 안내](BETA.md)

이 문서는 [kiki-llm-gatewayd](README.md)의 설계안이다. 아래 실험에는 기존 `llama-server`와 `ggml-rpc-server`만 사용한다. KIKI의 제어 기능은 실험 결과에 따라 구현한다.

> **현재 로컬 환경** — [P0-1](PROGRESS.md)에서 확인한 Windows용 b9354는 `rpc-server.exe`와 `Vulkan0`을 사용한다. 아래 Linux 예시는 v1.2.0 기준이다. 두 버전의 RPC 주 버전은 각각 [4](https://github.com/ggml-org/llama.cpp/blob/b9354/ggml/include/ggml-rpc.h)와 [12](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/ggml/include/ggml-rpc.h)로 다르므로 한 실험에서는 양쪽을 같은 커밋으로 맞춘다. 현재의 CPU 워커는 연결 확인용이며 추가 VRAM을 제공하지 않는다.

## 1. 실행 단위

**모델 파일 하나, 추론을 지휘하는 주 호스트 하나, GPU 두 개 이상**으로 한 실행 그룹을 만든다. 첫 실험에서는 PC A가 게이트웨이 역할과 주 호스트 역할을 겸하고 PC B가 원격 GPU를 제공한다. 그룹의 모든 GPU가 한 요청에 참여한다.

```text
                  클라이언트
                      │  HTTP /v1/chat/completions
PC A ┌────────────────┴────────────────────────────────────┐
     │ kiki-llm-gatewayd (예정)                            │
     │   장치 선택 · 자원 예약 · 시작/중지 · 상태 확인     │
     │                      │ 로컬 HTTP                    │
     │ llama-server ────────┴─ GGUF 원본 · 토큰화 · 샘플링 │
     │   ├── 로컬 GPU A ─────── 뒤쪽 레이어 · KV · 출력층  │
     │   └── RPC 클라이언트                                │
     └──────────┬──────────────────────────────────────────┘
                │ 격리망의 TCP 연결
PC B ┌──────────┴──────────────────────────────────────────┐
     │ ggml-rpc-server ──────── 원격 GPU B                 │
     │                          앞쪽 레이어 · KV           │
     └─────────────────────────────────────────────────────┘
```

1. A가 GGUF 파일을 읽는다. 원격 장치에 배치할 가중치를 RPC로 전달한다. B에는 전체 모델 파일을 미리 복제할 필요가 없다.
2. A에서 입력 토큰을 준비한다. B가 앞쪽 레이어를 실행하고 A가 이어서 나머지 레이어와 출력층을 계산한다. KV 캐시는 각 레이어를 담당하는 장치에 둔다.
3. A가 다음 토큰을 선택해 클라이언트로 보내고 같은 과정을 반복한다. 응답 중에는 장치 구성과 레이어 배치를 고정한다.
4. C까지 추가하면 B와 C는 각각 A에 연결된다. 서로 다른 RPC 서버 사이의 텐서 복사는 [주 호스트를 경유](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/ggml/src/ggml-rpc/ggml-rpc.cpp#L1112-L1127)할 수 있다. 배치 계산에 이 비용을 포함한다.

`--split-mode layer`를 기본으로 한다. 연속된 레이어를 한 장치에 모아 네트워크를 건너는 경계를 줄일 수 있다. `--split-mode tensor`는 레이어 내부에서도 장치 간 동기화가 필요하며 이 버전에서 실험 기능이다. [공식 다중 GPU 가이드](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/multi-gpu.md)

## 2. 장치 선택과 레이어 배치

| 구성 요소 | 책임 |
|---|---|
| 게이트웨이 · 구현 예정 | 인증, 모델 목록, 실행 그룹 선택, 요청 전달, 자원 예약과 회수 |
| 장치별 관리 에이전트 · 구현 예정 | GPU 식별자, 실제 백엔드, 가용 메모리, 온도와 사용 가능 상태 보고. 허용된 RPC 프로세스만 실행 |
| 주 호스트의 `llama-server` | 모델 적재, 실행 그래프와 KV 캐시 관리, 로컬·원격 연산 호출, 토큰 생성 |
| 원격 `ggml-rpc-server` | 지정된 장치에 버퍼 할당, 텐서 전송 및 연산 수행, 선택적 디스크 캐시 관리 |

### 배치 절차

1. **호환성 확인** — 같은 소스 커밋을 사용하고 장치마다 알맞은 백엔드를 빌드한다. 각 GPU의 단독 연산과 RPC 연결을 확인한다. RPC 장치 이름만으로 실제 GPU 종류를 확정하지 않는다. [서버가 CPU로 대체할 수 있다.](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/rpc-server.cpp#L154-L194)
2. **가용량 확인** — 실제 여유 메모리에서 사용자 작업용 여유분을 뺀다. 레이어별 가중치와 KV, 출력층, 연산 버퍼가 각 장치의 예산을 넘으면 해당 배치를 제외한다. 통합 메모리는 시스템 RAM과 중복 합산하지 않는다. [계산 예시](docs/feasibility.ko.md)
3. **후보 비교** — 가능하면 빠른 GPU와 모델 파일이 있는 PC를 주 호스트로 둔다. 모델이 들어가는 최소 장치 수부터 시작해 가용량 비례 배치와 빠른 장치에 더 배정한 구성을 비교한다.
4. **비율 지정** — `--rpc`로 장치를 등록한 후 `--device`로 순서를 고정한다. `--tensor-split` 값은 그 순서의 상대 비율이다. `layer` 모드에서는 [비율을 누적하고 레이어 경계로 변환](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/src/llama-model.cpp#L1944-L1979)한다. 지정한 비율과 실제 할당 바이트는 다를 수 있다.
5. **검증 후 공개** — 그룹 전체를 예약한 뒤 모델을 적재하고 시험 요청을 보낸다. 레이어 배치와 실제 메모리가 계획과 일치할 때만 준비 완료로 표시한다. 실패 시 시작한 그룹의 자원만 회수한다.

### 세 대로 확장하는 예

PC A에 12 GiB, B에 8 GiB, C에 6 GiB가 가용하다고 가정한다. 각각 1 GiB를 남기면 장치 순서 `RPC0,RPC1,CUDA0`의 예산은 B 7, C 5, A 11 GiB다. Qwen3-32B의 반복 레이어 64개와 출력층 하나를 모두 GPU에 올릴 때 첫 후보는 `--tensor-split 7,5,11`이다.

| 순서 | 장치 | 예상 배치 | 4,096토큰 FP16 KV |
|---|---|---|---:|
| 1 | B · RPC0 | 반복 레이어 0–19 | 320 MiB |
| 2 | C · RPC1 | 반복 레이어 20–33 | 224 MiB |
| 3 | A · CUDA0 | 반복 레이어 34–63과 출력층 | 480 MiB |

위 표는 v1.2.0의 배치 알고리즘에 따른 **예상치**다. 시작 로그와 대조한다. 출력층은 KV를 사용하지 않지만 별도 가중치가 있다. 입력 임베딩은 이 버전에서 CPU에 남을 수 있다. 여기서 ‘전체 GPU 적재’의 판정 범위는 반복 레이어와 출력층이며 CPU 사용량 0%를 요구하지 않는다.

## 3. 두 PC로 재현하는 첫 실험

**아래 명령은 업스트림 문서와 소스를 대조한 실험안이다. 실제 장비에서는 아직 실행하지 않았다.** Linux와 Bash를 예로 들었다. A는 NVIDIA CUDA, B는 AMD Vulkan으로 가정한다. 두 장치에서 먼저 작은 모델로 연결을 확인한 뒤, 한 장에 들어가지 않는 크기로 바꾼다. GPU가 각각 8 GiB라면 14B, 각각 12 GiB라면 32B가 시험 후보다. 실제 가용량과 단독 실행 결과로 최종 선택한다.

> [RPC 보안 경고](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)를 먼저 확인한다. 신뢰하는 두 호스트만 있는 격리 시험망, 비민감 데이터, 일반 사용자 권한을 전제로 한다. B의 예시 주소 `192.168.50.22`는 실제 시험망 주소로 교체한다. 방화벽에서 A만 B의 TCP 50052에 접근하도록 제한한다. 인터넷 포트 전달과 공용 인터페이스 바인딩을 피한다. 종료 후 RPC 프로세스를 중지한다.

### 3.1 빌드와 장치 확인

Git, CMake, C++ 빌드 도구와 각 백엔드의 드라이버·개발 의존성이 필요하다. [빌드 안내](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/build.md)와 [RPC 안내](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)를 따른다. 두 PC에서 별도 실험 디렉터리를 사용한다.

```bash
git clone --branch v1.2.0 --depth 1 https://github.com/ggml-org/llama.cpp.git
cd llama.cpp
git rev-parse HEAD
```

PC A에서 실행한다.

```bash
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release -DGGML_RPC=ON -DGGML_CUDA=ON
cmake --build build --config Release --target llama-server --parallel 4
./build/bin/llama-server --list-devices
```

PC B에서 실행한다. 단독 대조 시험을 위해 `llama-server`도 빌드한다. GPU에 따라 Vulkan 대신 CUDA, HIP 또는 Metal을 선택할 수 있다. 백엔드마다 지원하는 연산과 양자화가 다르므로 변경 시 다시 검증한다.

```bash
cmake -S . -B build -DCMAKE_BUILD_TYPE=Release -DGGML_RPC=ON -DGGML_VULKAN=ON
cmake --build build --config Release --target ggml-rpc-server llama-server --parallel 4
./build/bin/llama-server --list-devices
```

### 3.2 단독 실행과 대조

A의 `models/`에 [Qwen3-14B-Q4_K_M.gguf](https://huggingface.co/Qwen/Qwen3-14B-GGUF/blob/main/Qwen3-14B-Q4_K_M.gguf)를 준비한다. B에서도 단독 시험할 때만 동일 파일에 접근할 수 있게 한다. 양쪽의 `sha256sum` 결과를 배포처의 SHA-256과 대조한다. 아래 장치명은 조회 결과로 바꾼다. B의 단독 시험에서는 `CUDA0` 대신 `Vulkan0`을 사용한다.

```bash
sha256sum models/Qwen3-14B-Q4_K_M.gguf
./build/bin/llama-server --model models/Qwen3-14B-Q4_K_M.gguf \
  --alias kiki-test --device CUDA0 --gpu-layers all --fit off \
  --ctx-size 4096 --parallel 1 --cache-type-k f16 --cache-type-v f16 \
  --host 127.0.0.1 --port 8080 -lv 5
```

적재 성공 여부와 부족한 메모리, 오류 시점을 기록한다. 가장 빠른 PC에서는 `--fit off --gpu-layers all`을 `--fit on --gpu-layers auto`로 바꿔 RAM 병용 성능도 기록한다. 시험 사이에는 서버를 종료하고 메모리가 회수되었는지 확인한다. 드라이버 오류나 미지원 연산은 용량 부족과 구분한다.

### 3.3 원격 GPU 한 개를 연결해 분할

B에서 다음 프로세스를 실행한다. 첫 측정은 디스크 캐시를 끄고, 이후 `--cache`를 추가해 첫 적재와 재적재를 비교한다.

```bash
GGML_RPC_DEBUG=1 ./build/bin/ggml-rpc-server \
  --host 192.168.50.22 --port 50052 --device Vulkan0
```

A에서 원격 장치와 로컬 GPU가 함께 표시되는지 확인한다. B의 시작 로그가 실제 AMD GPU를 가리키는지 확인한 후 진행한다.

```bash
./build/bin/llama-server --rpc 192.168.50.22:50052 --list-devices
```

A에서 원격 장치가 `RPC0`, 로컬 장치가 `CUDA0`으로 확인된 경우의 예시다. 처음에는 양쪽에 비슷하게 분배한다. 자동 분배를 비교할 때는 `--tensor-split 1,1`을 생략한다.

```bash
GGML_RPC_DEBUG=1 ./build/bin/llama-server \
  --model models/Qwen3-14B-Q4_K_M.gguf --alias kiki-test \
  --rpc 192.168.50.22:50052 --device RPC0,CUDA0 \
  --split-mode layer --tensor-split 1,1 --gpu-layers all --fit off \
  --ctx-size 4096 --parallel 1 --cache-type-k f16 --cache-type-v f16 \
  --host 127.0.0.1 --port 8080 -lv 5
```

### 3.4 응답과 배치 증명

A의 별도 터미널에서 실행한다. 같은 요청을 단독 실행과 분할 실행에 공통으로 사용한다.

```bash
curl -fsS http://127.0.0.1:8080/health
curl -fsS -N http://127.0.0.1:8080/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -d '{"model":"kiki-test","messages":[{"role":"user","content":"Explain why the sky is blue in three sentences. /no_think"}],"temperature":0,"max_tokens":128,"stream":true}'
```

| 확인할 증거 | 판정 방법 |
|---|---|
| `assigned to device`와 `offloaded` | 양쪽 장치에 반복 레이어가 한 개 이상 있어야 한다. 14B에서는 40개와 출력층, 32B에서는 64개와 출력층을 확인한다. |
| `model buffer size`, `KV buffer size` | 장치별 모델 버퍼와 KV 할당, OS의 전용 GPU 메모리 사용량을 대조한다. RPC 이름과 실제 워커 로그를 연결한다. |
| 원격 연산 기록과 응답 | 같은 요청 시점에 B에서 그래프 실행과 GPU 활동이 관측되고, A가 정상적인 텍스트 스트림을 완료해야 한다. |
| CPU 대체와 메모리 이동 | 반복 레이어가 CPU에 남거나 전용 VRAM이 부족해 시스템 메모리로 이동하면 부분 성공으로 기록한다. 가속 장치의 메모리 상주 여부를 확인할 수 없으면 미확인으로 남긴다. |

로그 수준은 [RPC 디버그 옵션](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)과 [서버 옵션](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/server/README.md)을 따른다. 상세 로그는 배치 검증용으로만 사용한다. 성능 측정 시 양쪽의 디버그 출력을 줄이고 같은 조건으로 다시 실행한다.

## 4. 게이트웨이 구현 시 장애 처리

### 4.1 Go 초기 구현 (2026-12-18)

GPU 성능 비교보다 제어 기능 구현을 앞당겼다. Go 1.24 이상 표준 라이브러리를 사용하며 현재 실행 구조는 다음과 같다.

```text
worker → POST /internal/workers/heartbeat → gateway (기본 8초 TTL)
worker → RPC 프로세스 시작/종료
client → gateway /v1/* → 지정된 llama-server → RPC 장치
```

- `kiki-worker`는 지정 장치 하나를 RPC로 노출하고 기본 2초 간격으로 상태를 보고한다. 메모리 측정은 5초 간격이며 측정값이 없거나 30초 이상 오래되면 배치 후보에서 제외한다.
- `kiki-gatewayd`는 메모리에 워커 상태를 저장하고 만료된 상태를 조회 시 제거한다. 관리용 토큰과 추론용 토큰은 분리한다.
- 관리 모드의 `GET /v1/models`는 준비된 모델 목록을 반환하고 `POST /v1/chat/completions`는 model ID에 해당하는 llama-server로 전달한다. SSE 응답을 즉시 전달하며 복제본별 동시 생성 요청을 하나로 제한한다. 수동 upstream 모드는 기존 단일 제한을 사용한다.
- 워커 등록부는 장치의 가용 메모리를 기준으로 자동 배치 계획과 예약을 제공한다. 운영자는 계획에서 반환된 llama-server 인수를 사용해 추론을 시작하고 종료 후 해제한다. 실행 프로세스의 자동 시작 및 장애 시 재구성은 후속 개발 범위다.
- RPC 및 HTTP 제어 접속은 격리된 신뢰망에서 시험한다. 기본 주소는 루프백이다.

### Windows 실행 예시

Go가 설치된 환경에서 `go build -o bin/kiki-gatewayd.exe ./cmd/kiki-gatewayd`와 `go build -o bin/kiki-worker.exe ./cmd/kiki-worker`를 실행한다. 같은 토큰 설정을 필요한 터미널에 적용하고 별도의 임의 값을 사용한다.

```powershell
$env:KIKI_WORKER_TOKEN = 'replace-with-worker-token'
$env:KIKI_API_TOKEN = 'replace-with-client-token'
.\bin\kiki-gatewayd.exe -upstream http://127.0.0.1:8081
```

다른 터미널에서 동일한 워커 토큰을 설정한 후 실행한다.

```powershell
$env:KIKI_WORKER_TOKEN = 'replace-with-worker-token'
.\bin\kiki-worker.exe -id local-cpu -device CPU
```

워커 등록 이후 기존 모델 파일로 llama-server를 포트 8081에서 시작한다. 설치된 b9354의 CPU RPC 장치 이름이 RPC0인지 확인한 후 `--rpc 127.0.0.1:50052 --device RPC0 --gpu-layers all`을 사용한다. 게이트웨이는 포트 8080의 OpenAI 호환 경로를 제공한다. upstream 인증을 사용하면 게이트웨이의 `KIKI_UPSTREAM_TOKEN`에도 해당 키를 설정한다.

아래 원래 장애 처리 흐름은 이후 구현 목표다.

### 4.2 자동 분할 계획과 자원 예약

`POST /internal/groups`에 모델 식별자, 그룹 ID, 반복 레이어 수와 메모리 추정값을 전달한다. 단위는 MiB이며 `layer_mib`는 레이어 가중치와 KV 캐시의 합, `output_mib`는 출력층, `overhead_mib`는 각 장치의 연산 버퍼 및 여유분을 포함해야 한다.

```json
{"id":"qwen-01","model":"Qwen3-8B","layers":36,"layer_mib":140,"output_mib":500,"overhead_mib":512,"allow_cpu":true}
```

1. 유효한 heartbeat와 가용량을 보고한 장치만 후보로 삼는다. CPU는 명시적으로 허용해야 하며, CPU 가용 RAM은 RPC 조회값을 활용한다.
2. 워커 ID, RPC 주소, 호스트 ID와 장치명을 기준으로 중복 예약을 막는다. 각 워커는 RPC 장치 하나를 제공한다. 장치마다 overhead를 먼저 빼고 출력층을 마지막 장치에 배치할 수 있는 후보를 비교한다.
3. 반복 레이어와 출력층을 모두 수용하는 계획 중 사용 장치 수가 가장 적은 계획을 예약한다. 장치 순서와 레이어 비율은 `llama_args`의 `--rpc`, `--device`, `--tensor-split`로 반환한다. 비율에는 마지막 출력층 슬롯도 포함한다.
4. 동일 ID와 동일 요청은 같은 예약을 반환한다. 다른 요청이면 409, 공간 부족은 503이다. `GET /internal/groups`로 상태를 조회한다.
5. 모델 서버를 종료한 다음 `DELETE /internal/groups/{id}`로 예약을 해제한다. 다시 호출해도 204로 끝난다. 워커가 만료되거나 재시작하면 그룹 상태는 `lost`가 되고 운영자가 모델 서버를 정리하기 전까지 남은 장치의 예약을 유지한다.

세 API 모두 관리용 `KIKI_WORKER_TOKEN`이 필요하다. 첫 버전의 예약은 게이트웨이 내부 독점 할당으로, 운영체제나 외부 llama-server의 메모리 사용을 강제 제어하지 않는다. 메모리 추정 오차, 통합 메모리 공유, 다른 백엔드가 동일 물리 GPU를 보고하는 구성은 별도 검증이 필요하다. 현재 등록부 및 예약은 메모리에 유지되므로 게이트웨이 재시작 전 모델 서버를 정리해야 한다.

PowerShell에서 계획을 예약하는 예시.

```powershell
$headers = @{ Authorization = "Bearer $env:KIKI_WORKER_TOKEN" }
$body = @{ id='qwen-01'; model='Qwen3-8B'; layers=36; layer_mib=140; output_mib=500; overhead_mib=512; allow_cpu=$true } | ConvertTo-Json
$group = Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/groups -Headers $headers -ContentType 'application/json' -Body $body
$llamaArgs = @($group.llama_args)
llama-server.exe --model $model @llamaArgs --ctx-size 4096 --parallel 1 --host 127.0.0.1 --port 8081
# 모델 서버를 종료한 뒤 실행
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/groups/qwen-01 -Headers $headers
```

여기서 `$model`은 로컬 GGUF 파일 경로이며 예시 메모리 추정은 이전에 사용한 Qwen3-8B의 4K FP16 KV 단일 요청을 가정했다. CPU나 GPU의 모든 장치는 게이트웨이가 생성한 순서대로 RPC로 노출해야 한다.

### 4.3 GGUF 자동 추정과 관리형 모델 실행

`-model-dir` 옵션을 주면 게이트웨이가 모델 프로세스와 예약의 수명을 함께 관리한다. 기본 수동 upstream 모드도 지원한다.

```text
POST /internal/models → GGUF 읽기 → 메모리 추정 → 장치 예약
→ llama-server 시작 → /health 준비 확인 → ready → 추론
DELETE /internal/models/{id} 또는 워커/프로세스 장애
→ 프로세스 종료 및 Wait → 예약 해제
```

GGUF v2/v3의 tensor offset과 정렬 정보를 읽어 각 블록의 가중치 공간을 계산한다. 지원 대상은 단일 파일 llama, qwen2, qwen3 밀집 모델이다. 각 레이어의 FP16 KV를 다음 식으로 계산한다.

```text
KV bytes = context × KV heads × (key dimension + value dimension) × 2
layer_mib = ceil(max(layer weights bytes + KV bytes) / MiB)
```

스케줄러는 가장 큰 레이어의 추정값을 모든 레이어에 적용한다. 출력층과 장치별 여유 공간(기본 512 MiB)은 별도로 예약한다. 입력 임베딩 등 호스트 가중치 추정량도 반환하지만 현재 호스트 전체 RAM 예약과 자동 문맥 조정은 지원하지 않는다. 실제 메모리 요구량은 실행 백엔드와 연산 버퍼에 따라 달라질 수 있다. [GGUF 형식](https://github.com/ggml-org/ggml/blob/master/docs/gguf.md)

관리 API는 모델 디렉터리 바로 아래 GGUF 파일명만 받는다. 내부 경로 또는 외부로 연결된 심볼릭 링크는 허용하지 않는다. 시작은 기본 4,096 문맥, 동시 요청 한 개, FP16 KV로 실행된다. 하나의 관리 모델만 실행하며 준비 확인에 실패하거나 요청이 취소되면 프로세스와 예약을 정리한다. 워커 heartbeat 만료 및 프로세스 종료를 1초 간격으로 확인한다. 관리 모드에서 기존 수동 예약 생성·해제 API는 409로 응답한다.

```powershell
# 터미널 1: 관리·추론 토큰을 설정한 뒤
.\bin\kiki-gatewayd.exe -model-dir 'D:\models' -upstream http://127.0.0.1:8081

# 터미널 2: 동일한 워커 토큰을 설정한 뒤
.\bin\kiki-worker.exe -id local-cpu -device CPU

# 터미널 3: 워커 등록 후
$headers = @{ Authorization = "Bearer $env:KIKI_WORKER_TOKEN" }
$body = @{ id='qwen-01'; file='Qwen3-8B-Q4_K_M.gguf'; context=4096; allow_cpu=$true } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/models -Headers $headers -ContentType 'application/json' -Body $body -TimeoutSec 100
Invoke-RestMethod -Uri http://127.0.0.1:8080/internal/models -Headers $headers
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/models/qwen-01 -Headers $headers
```

실행 중에는 기존 `/v1/models`와 `/v1/chat/completions`를 사용한다. 관리 모델이 준비되지 않았으면 503을 반환한다.

### 4.4 실행 그룹 자동 장애 복구

관리 모델별로 하나의 복구 감독 루프를 둔다. 워커 heartbeat의 기본 만료 시간은 8초이며 250ms 간격으로 만료 여부를 확인한다. 워커의 종료 알림, 재시작으로 인한 그룹 손실 및 llama-server 자체 종료도 감시한다.

```text
ready → recovering → 이전 process 종료/Wait 및 예약 해제
                  → 최신 가용량으로 동일 모델 재예약/적재
                  → ready (복구 횟수 증가)
                  → waiting (공간 부족·적재 실패)
                        └─ 1초 후 다시 예약 시도
DELETE → 복구 취소 → 프로세스 종료/Wait → 예약 해제
```

- 자동 복구는 모델 파일, 논리적인 모델 ID, 문맥 길이, 메모리 여유분과 CPU 허용 정책을 그대로 사용한다. 기존 예약 해제 후 최신 워커 목록으로 분할 계획을 다시 계산한다.
- `GET /internal/models`에서 `state`(ready, recovering, waiting), 누적 성공 복구 횟수 `recoveries`, 재시도 횟수 `recovery_attempts`, 최근 장애 또는 대기 사유 `last_error`를 조회한다.
- 복구 중에는 새 추론 요청을 503으로 거부한다. 기존 실행과 연결된 요청 컨텍스트를 취소하여 진행 중인 스트림을 끝내고, 이전 요청을 자동 재생하지 않는다. 클라이언트는 모델이 다시 ready 상태가 된 이후 새 요청을 보내야 한다.
- 대체 자원이 없으면 예약을 유지한 채 대기하는 대신 먼저 기존 프로세스와 그룹을 정리하고 재시도한다. 명시적 모델 삭제 및 게이트웨이 정상 종료는 복구 세션을 취소한다.
- 실제 KV 캐시와 진행 중인 응답 상태는 새 실행에 이전되지 않는다. 이 복구 기능은 단일 게이트웨이 프로세스의 수명 동안 유지된다.

워커는 RPC 프로세스의 생존 보고와 메모리 조회를 별도 실행한다. 모델 적재 중 RPC 메모리 조회가 지연되어도 heartbeat를 계속 보낸다. Windows와 Linux의 CPU 워커는 운영체제의 가용 RAM을 직접 조회하며, 새 예약에는 최근 30초 이내의 메모리 표본만 사용한다. 오래된 표본은 기존 정상 실행 그룹의 장애로 처리하지 않는다.

워커 종료 시 RPC 프로세스가 종료된 뒤 `POST /internal/workers/departure`로 워커 ID, 인스턴스 ID, RPC 주소를 알린다. 등록된 세 값이 일치할 때만 해당 워커를 제거하고 예약 그룹을 lost 상태로 전환한다. 모델 서버가 먼저 중단되면 이전 실행을 종료하고 기존 RPC 주소에 최대 500ms의 TCP 연결 검사를 한 번 수행해 연결 실패한 인스턴스를 제외한다. 모델 실행 중에는 추가 RPC 연결 검사를 반복하지 않는다. 네트워크 환경에 따라 게이트웨이의 `-worker-ttl`과 워커의 `-heartbeat` 값을 조정할 수 있다.

Windows에서 Qwen3-8B와 같은 호스트의 두 CPU RPC 워커를 사용해 A→B 전환과 모든 워커가 사라진 뒤 A의 재연결 복구를 확인했다. 복구 실측 및 재현 스크립트는 [진행 기록](PROGRESS.md)에 있다.

감지 및 재시도 개선 후 동일한 유휴 전환 시험에서 16.45초(기존 60.65초), 스트리밍 중 RPC 자식 강제 종료 시험에서 13.50초를 기록했다. 기존 스트림은 0.45초 후 정상 완료 표시 없이 끊겼고 대체 워커에서는 새로운 요청이 성공했다.

### 4.5 모델 다운로드 · SHA-256 · 디스크 캐시

`-cache-dir`로 기존 `-model-dir`과 별도 관리 디렉터리를 지정한다. `-cache-mib`의 기본값은 20,480 MiB이며, 게이트웨이 하나가 캐시 디렉터리를 독점 잠근다. 기존 모델 폴더의 파일은 캐시 제거 대상에서 제외된다.

```text
POST /internal/cache → 예상 크기만큼 디스크 예산 예약
→ .resume-* 부분 파일 디렉터리에 HTTP 스트리밍 다운로드
→ 중단 시 받은 파일과 예약 유지, 재요청 시 Range로 이어받기
→ 파일 길이 + SHA-256 + GGUF magic 확인
→ entry.json과 model.gguf를 하나의 .entry 디렉터리로 확정
→ 추론 시작 시 재검증 및 pin → 자동 복구 포함 모델 세션 유지
→ 모델 종료 확인 후 unpin → 필요 시 삭제 또는 LRU 정리
```

관리 API는 모두 관리용 워커 토큰을 사용한다.

| API | 기능 |
|---|---|
| POST /internal/cache | 파일명·URL·SHA-256·size_bytes로 다운로드. 동일 해시 재요청은 검증한 기존 파일 재사용 |
| GET /internal/cache | 용량 한도, 모델 파일 사용량, 진행 중 다운로드 예약량, 목록 및 pin 상태 |
| POST /internal/cache/{file}/verify | 디스크 파일을 읽어 재검증 |
| DELETE /internal/cache/{file} | 미사용 캐시 파일 삭제 |
| POST /internal/cache/prune | target_bytes 이하로 오래된 미사용 캐시부터 정리 |

캐시 파일명은 단순 GGUF 파일명으로 제한한다. 기본 원격 다운로드는 HTTPS Hugging Face 및 HF 배포 도메인을 허용하며 리디렉션에도 같은 검사를 적용한다. 로컬 미러 시험은 `-cache-local-http` 옵션으로 127.0.0.1 HTTP만 허용한다.

비공개 또는 gated 모델을 다운로드하려면 게이트웨이 실행 환경의 `HF_TOKEN`에 모델 접근 권한이 있는 읽기 토큰을 설정한다. 기존 호환 환경 변수 `HUGGING_FACE_HUB_TOKEN`도 지원한다. 토큰은 HTTPS의 정확한 `huggingface.co` 호스트에만 Bearer 인증으로 보내고 CDN 리디렉션에서는 제거한다. 관리 API나 캐시 메타데이터에는 토큰을 저장하지 않으며, 오프라인 llama-server 자식 환경에서도 제거한다. Hugging Face 권한 거절(401/403)은 게이트웨이에서 403으로 표시한다. [Hugging Face 토큰 안내](https://huggingface.co/docs/hub/security-tokens)

예상 크기와 SHA-256은 요청자가 모델 배포처에서 확인해야 한다. 네트워크 중단 또는 취소 시 이미 받은 파일은 `partials`로 유지하며 전체 예상 크기를 디스크 한도에 예약한다. 바이트를 받기 전에 실패하면 예약을 제거한다. 동일 파일명·크기·해시로 다시 POST하면 남은 바이트를 요청한다. `206`의 Content-Range 시작·끝·전체 길이를 검사하고, 서버가 `200`으로 전체 파일을 반환하면 부분 파일을 처음부터 다시 받는다. 최종 크기와 전체 SHA-256이 일치할 때만 캐시로 확정한다. 최종 해시 불일치 시 부분 파일과 예약을 제거한다. 서로 다른 예상 해시 또는 크기로 재시도하면 409이며 먼저 부분 파일을 삭제해야 한다.

한도 초과 시 기본 507이며 `evict:true`를 명시하면 사전에 필요한 LRU 정리를 수행한다. 이후 다운로드가 실패해도 이미 정리한 캐시는 복원되지 않는다. 목표 용량에 도달할 수 없으면 삭제 전에 실패한다. 진행 중인 다운로드나 실행 세션에서 pin된 파일은 409 또는 정리 불가로 응답한다. 중단된 부분 파일은 DELETE 또는 명시적 LRU 정리로 회수할 수 있다.

재시작하면 디렉터리 잠금을 확보한 뒤 기존 entry.json 및 모델 파일 크기를 읽어 캐시와 유효한 부분 파일을 복원한다. 이전 버전의 임시 디렉터리와 유효하지 않은 부분 파일은 정리한다. GET 결과에는 부분 파일의 예상 크기, 수신 바이트, 활동 상태가 포함되며 `pending_bytes`에는 중단 상태도 포함한다. 완료 파일의 `resumed_from_bytes`는 마지막 성공한 다운로드가 이어받은 시작 오프셋이다(생략 시 0). 파일 해시는 재사용·별도 검증·관리 모델 시작 시 실제로 읽어 확인한다. 현재 한도는 모델 바이트 기준이며 작은 JSON 메타데이터 및 파일시스템 오버헤드는 별도다.

PowerShell 예시 (공개 llama.cpp 시험용 소형 모델).

```powershell
.\bin\kiki-gatewayd.exe -model-dir 'D:\models' -cache-dir 'D:\kiki-cache' -cache-mib 20480

# 다른 터미널에서 같은 관리 토큰 사용
$h = @{ Authorization = "Bearer $env:KIKI_WORKER_TOKEN" }
$body = @{
  file='stories15M.gguf'
  url='https://huggingface.co/ggml-org/tiny-llamas/resolve/main/stories15M-q4_0.gguf'
  sha256='6151b1929d7f5aa3385d9ddef3393e55587c0a55de661562322bc51dfda93a04'
  size_bytes=19077344
} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/cache -Headers $h -ContentType 'application/json' -Body $body
Invoke-RestMethod -Uri http://127.0.0.1:8080/internal/cache -Headers $h
# CPU RPC 워커 또는 가용 GPU 워커 등록 후
$model = @{id='tiny';file='stories15M.gguf';context=128;allow_cpu=$true} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/internal/models -Headers $h -ContentType 'application/json' -Body $model
# 모델 종료 후 캐시 파일 삭제
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/models/tiny -Headers $h
Invoke-RestMethod -Method Delete -Uri http://127.0.0.1:8080/internal/cache/stories15M.gguf -Headers $h
```

예시 해시와 파일 크기의 출처는 [ggml-org/tiny-llamas 모델 파일](https://huggingface.co/ggml-org/tiny-llamas/blob/main/stories15M-q4_0.gguf)이다. 이 모델은 기능 시험용이다.

```text
대기 → 그룹 예약 → 모델 적재 → 시험 추론 → 서비스 가능 → 요청 종료 대기 → 해제
          └──────── 적재 실패 또는 워커 이탈 → 서비스 중지 → 자원 회수 → 재계획
```

- 게이트웨이는 준비가 확인된 모델을 `GET /v1/models`에 표시하고 `POST /v1/chat/completions`를 주 호스트로 전달한다. 모델 관리 권한과 추론 권한을 분리한다.
- 워커 이탈 시 해당 모델의 새 요청을 막는다. 이미 시작한 스트림은 중단 사실을 알리고 종료한다. 다른 장치에서 KV가 그대로 이어진다고 가정하지 않는다.
- 남은 GPU로 같은 설정을 수용할 수 있으면 그룹을 다시 만들고 모델을 재적재한다. 수용할 수 없으면 HTTP 503과 부족한 자원 정보를 반환한다. 사용자가 지정한 문맥 길이, 양자화 방식과 모델을 유지한다.
- 개인 작업으로 GPU를 회수할 때는 새 요청을 중지하고 진행 중인 요청을 마친 뒤 그룹을 재구성한다. 사용 중인 레이어를 즉시 다른 PC로 옮기는 기능은 초기 범위에서 제외한다.

## Web UI 관리 콘솔

게이트웨이 바이너리는 `GET /`에서 내장 HTML을, `/ui/styles.css`, `/ui/app.js`에서 CSS 및 JavaScript를 제공한다. Node.js는 통합 테스트에만 필요하다.

- 브라우저는 관리 토큰을 메모리에 보관하고 모든 관리 요청에 Bearer 인증을 사용한다. 연결 해제·페이지 새로고침 시 다시 인증한다. 정적 파일에는 토큰이 포함되지 않는다.
- 인증된 `GET /internal/ui/config`는 모델·캐시 관리 기능 활성 여부를 반환한다. 실제 상태 및 조작은 기존 workers, groups, models, cache API에 연결한다.
- 2초 폴링으로 GPU/CPU 가용 메모리, 예약량, 마지막 측정 지연, 모델 실행·복구 상태, 다운로드 진행률 및 디스크 한도를 표시한다. 브라우저 세션에서 이전에 확인한 워커가 등록 목록에서 사라지면 연결 끊김으로 표시한다.
- GGUF 파일명, URL, SHA-256, 크기와 LRU 허용을 입력해 다운로드한다. 중단 파일의 재개 설정은 파일명·해시·크기를 채우고 URL은 사용자가 다시 입력한다. 비공개 HF 인증은 기존 게이트웨이 환경 변수 설정을 사용한다.
- 캐시 검증·삭제·정리, 모델 시작·종료를 기존 API에 위임한다. 실행·복구 중 pin 보호 및 예약 회수도 기존 서버 로직을 따른다.
- 정적 화면은 CSP, no-store, nosniff 헤더를 사용한다. 기본 루프백 주소에서 운용하며 원격 접속 시 신뢰망의 HTTPS 보호가 필요하다. 실제 이기종 GPU와 비공개 모델 원격 인증 검증은 후순위다.

### Web UI 채팅 및 스트리밍

- 관리 모델의 상태와 ID는 인증된 모델 상태 API에서 2초마다 읽는다. ready 상태에서만 채팅 전송이 활성화된다.
- 브라우저는 사용자가 별도로 입력한 `KIKI_API_TOKEN`으로 기존 `POST /v1/chat/completions`를 호출한다. 관리 토큰과 추론 토큰의 기존 구분, 요청 크기 및 동시 추론 제한을 유지한다.
- Fetch ReadableStream과 TextDecoder로 SSE의 이벤트 경계 및 UTF-8 분할을 처리하고 delta.content를 즉시 표시한다. 정상 완료는 [DONE] 이벤트로 판단한다.
- 네트워크 오류, HTTP 오류 또는 [DONE] 이전 종료 시 중단 상태를 표시하고 생성된 부분 텍스트를 보존한다. 정상 완료된 사용자·모델 메시지 쌍만 다음 요청에 포함한다.
- 추론 장애 발생 시 기존 서버의 실행 컨텍스트 취소와 자동 배치 복구를 그대로 사용한다. 브라우저는 진행 중 요청을 자동 재전송하지 않고, 모델 ready 복귀 후 사용자가 새 요청을 보낼 수 있다. 사용자 생성 중지에는 AbortController를 사용한다.
- 토큰은 브라우저 메모리에만 유지되며 연결 해제 또는 페이지 갱신 시 초기화된다. 대화 이력 저장·복원은 아래 세션 저장소를 사용한다.

### 채팅 세션 저장소

- `-chat-dir` 기본값은 실행 위치의 `kiki-chat`이다. 빈 값은 저장을 비활성화한다. 세션 저장소는 모델 디스크 캐시와 독립적으로 관리한다.
- `GET/POST /internal/chat/sessions`로 목록 및 생성, `GET/PATCH/DELETE /internal/chat/sessions/{id}`로 조회·이름 변경·삭제, `POST /internal/chat/sessions/{id}/turns`로 대화 차례 추가를 제공한다. 기존 관리 Bearer 토큰을 사용하며 응답은 no-store 처리한다.
- 세션마다 무작위 ID, 제목, 모델 ID, GGUF 파일명, 수정 시각, revision과 대화 차례를 JSON에 기록한다. 각 차례에는 ID, 사용자 메시지, 모델 출력, 완료/중단 상태가 포함된다. 토큰은 기록하지 않는다.
- 갱신은 같은 디렉터리 임시 파일에 쓰고 동기화한 뒤 교체한다. 디렉터리 OS 잠금은 동일 디렉터리를 여러 게이트웨이가 동시에 쓰는 것을 막고, revision은 오래된 수정·삭제를 409로 거부한다. 같은 차례 ID와 내용의 재시도는 중복 추가하지 않는다.
- 세션은 최대 256개, 저장 파일당 2 MiB로 제한한다. 저장 한도·실패는 UI에서 표시하고 저장 재시도를 제공한다. JSON은 로컬 평문이며 디렉터리 접근 권한을 관리한다.
- 로그인 후 가장 최근 세션을 복원한다. 복원된 완료 차례를 다음 SSE 채팅의 messages에 포함하며 중단 차례는 표시만 한다. 모델 ID와 GGUF 파일명이 모두 일치하는 ready 모델에만 전송하도록 한다. 게이트웨이 재시작 시 저장된 모델 실행 설정이 자동 복원되고 자원과 모델 준비 상태가 확인되면 동일 세션을 이어갈 수 있다.
- 스트리밍 완료 또는 중단이 감지된 시점에 저장한다. 디스크 저장 성공 이전에 브라우저가 종료되거나 서버 연결을 잃으면 생성 중인 차례는 유실될 수 있다.

### 게이트웨이 재시작 시 모델 자동 복원

- `-model-state-dir` 기본값은 실행 위치의 `kiki-model-state`다. 채팅 및 모델 캐시와 독립된 저장소이며 빈 값은 자동 복원을 비활성화한다.
- 정상적으로 시작된 모델의 요청 ID, GGUF 파일명, 문맥 길이, CPU 허용 및 여유 메모리 설정을 `models/<ID SHA-256>/model.json`에 기록한다. 임시 파일 동기화·교체 및 OS 디렉터리 잠금을 사용한다. 이전 워커 주소·예약·토큰·프로세스 ID는 저장하지 않는다.
- 신규 게이트웨이는 저장 설정으로 복원 세션을 만들고 보고된 워커가 없으면 waiting 상태로 표시한다. 1초 간격으로 재시도하며 가용 메모리와 새로운 워커 인스턴스 heartbeat에 기반해 기존 스케줄러에서 새 예약을 수행한다. 실패한 시도는 예약을 해제하고, 캐시 모델은 정상 실행·복구 대기 중 pin을 유지한다.
- 기존 관리 모델 API의 상태, 준비된 모델에만 추론 허용, 자원 예약 및 장애 복구 로직을 공유한다. 복원 모델에는 `restored` 상태 표시를 추가했다. 명시 종료는 저장 설정을 지우고 런타임 종료 시에는 설정을 보존한다.
- Windows에서는 Job Object의 kill-on-close로 게이트웨이 종료 시 자식 llama-server의 생명주기를 관리한다. Linux에서는 자식 프로세스의 parent-death signal을 사용한다. 다른 OS의 강제 종료 시 자식 정리는 플랫폼에 따라 별도 확인이 필요하다.
- 채팅 관리 토큰 인증과 추론 토큰 입력은 기존 방식대로 유지한다. 복원된 모델 ID 및 GGUF 파일명과 저장 세션이 일치하고 ready가 되면 기존 완료 대화 문맥이 다음 요청에 포함된다.

### 다중 모델 실행·추론·복구

- ModelFleet은 모델 ID마다 기존 독립 ModelManager, llama-server 프로세스, 실행 컨텍스트, 포트 및 동시 추론 제한을 소유한다. 첫 모델은 기존 upstream 포트, 추가 모델은 서로 구분되는 루프백 포트를 사용한다. 모델을 시작·종료·복구하는 동안 다른 모델의 실행 컨텍스트와 예약을 유지한다.
- 공용 Registry에서 모델 ID별 Group을 원자적으로 예약한다. GPU는 물리 호스트·GPU 장치 단위로 독점하며 CPU는 각각 다른 RPC 워커가 필요하다. 동일 물리 호스트의 CPU 워커가 공유하는 RAM은 신선한 가용 메모리 표본의 최솟값에서 해당 호스트의 기존 CPU 예약 합계를 차감해 보수적으로 산정한다. 한 모델 그룹에서 같은 호스트 CPU 별칭을 중복 합산하지 않는다.
- `GET /internal/models`는 실행·시작·대기·복구 상태 전체를 반환한다. `POST /internal/models`는 고유 ID를 요구하고, `DELETE /internal/models/{id}`는 해당 모델만 종료한다. 준비된 모델만 `GET /v1/models` 목록에 나타난다.
- `POST /v1/chat/completions`는 model 필드로 라우팅하며 알 수 없는 ID는 404, 준비 전에는 503, 해당 모델의 모든 준비된 복제본이 사용 중이면 FIFO 큐에 대기한다. 다른 모델은 독립적으로 요청을 처리한다. 기존 수동 upstream 모드는 기존 단일 동시성 제한을 유지한다.
- 캐시 pin은 모델별 참조 카운트를 사용하므로 같은 캐시 파일을 여러 모델 ID에서 쓰는 경우 마지막 사용자가 종료된 후 삭제할 수 있다.
- 이전 버전의 단일 `model.json`은 다음 기동 시 ID 해시 기반 모델 디렉터리로 이동한다. 기존 상태 디렉터리의 OS 잠금을 유지하고, 모델별 설정과 예약을 독립 복원한다. 명시 종료 시 해당 모델의 지속 설정만 제거한다.
- Web UI에서는 모델 목록, 레이어 예약·워커별 예약량, 복구 성공 및 시도 횟수를 함께 표시한다. 채팅 모델 선택 또는 저장된 모델별 세션 선택으로 대화 대상을 바꾼다. 한 브라우저 페이지의 채팅 조작은 한 세션씩 처리하며 다른 브라우저 탭이나 API는 별도 모델에 동시 요청할 수 있다.

### 동일 모델 복제본과 부하 분산

- 관리 모델 시작 요청의 `replicas`는 1~100이다. 생략하거나 0이면 기존 설정과 호환되도록 하나를 실행한다. 첫 복제본이 성공해야 설정을 저장하며 추가 복제본은 독립적으로 예약과 시작을 재시도한다. 모델 ID마다 저장한 설정에서 재시작 시 복제본 수를 복원한다.
- 각 복제본은 별도 llama-server, 포트, RPC 예약 그룹, 캐시 참조, 추론 슬롯과 장애 복구 루프를 갖는다. 추가 그룹 ID에는 모델 ID 해시와 번호를 사용한다. 추론 별칭과 채팅 세션 모델 ID는 공통이다.
- 관리 모델 목록의 replicas 배열에서 번호·상태·예약·배정 건수·진행 여부·복구 횟수를 조회한다. 배정 건수는 현재 게이트웨이 프로세스 기준이며 재시도도 포함한다. 모델 목록은 사용 가능한 모델 ID를 한 번씩 노출한다.
- 요청마다 비어 있는 복제본 중 처리 시간 기준으로 슬롯을 획득한다. 큐 포화 또는 대기 시간 초과는 429, 준비된 복제본이 없으면 전환 중 대기를 제외하고 503이다. 응답 헤더 전 연결 오류는 다른 복제본에 한 번 재시도한다. 전송 중인 일반 텍스트 SSE가 끊기면 아래 절차로 이어쓰기를 시도한다.

### 텍스트 스트림 이어쓰기

복제본이 2개 이상인 단일 선택지 텍스트 요청에서 게이트웨이가 SSE 연결을 유지한다. 시드가 없거나 -1이면 최초 요청 전에 임의 시드를 정한다. 장애 발생 시 기존 슬롯을 해제하고 이전 주소를 제외한 유휴 복제본 한 곳에 동일 요청을 보낸다. KV 캐시 이전 없이 처음부터 재생성하므로 전환 대기 시간은 기존 출력 길이에 따라 늘어난다.

이미 전달한 delta.content의 UTF-8 바이트와 새 스트림을 청크 경계에 관계없이 비교한다. 일치한 구간은 제거하고 새 내용만 전달한다. 최초 응답 ID를 유지하며 SSE 주석으로 start, switch, resume 및 복제본 번호를 전달한다. UI는 같은 말풍선에 이어 쓰고 완료된 차례를 한 번 저장한다. 전환 표시는 현재 화면에만 유지한다.

출력 불일치, 대체 슬롯 부재 또는 두 번째 장애 시 오류를 전달하고 부분 답변을 보존한다. 사용자 취소는 재시도하지 않는다. 도구 호출·여러 선택지·별도 추론 내용 및 4 MiB 초과 출력은 이어쓰기 대상에서 제외한다. 단일 복제본은 기존 스트림 중단 처리 방식을 사용한다.

### 콘솔 화면 전환과 메모리 이력

Go 실행 파일에 포함된 콘솔은 URL 해시로 화면을 선택하고 비활성 영역을 숨긴다. 관리 API 폴링과 채팅 스트림은 같은 문서에서 계속 실행된다. 브라우저는 워커 ID, 인스턴스, 장치 이름별로 측정 시각이 다른 최근 60개 표본을 메모리에 보관한다. 워커 연결이 끊기거나 로그아웃 또는 새로고침하면 해당 이력이 사라진다.

### 로컬 토폴로지 실험

- Windows 단일 PC에서 게이트웨이를 `-local-ui -listen 127.0.0.1:19880 -upstream http://127.0.0.1:19881`로 실행한다. 별도 상태·캐시·채팅 디렉터리와 기존 GGUF 디렉터리를 사용한다. 동일한 관리 토큰과 서로 다른 워커 ID 및 RPC 포트가 필요하다.
- 세 워커는 `-device CPU -gateway http://127.0.0.1:19880`을 공통으로 사용한다. 호스트 ID는 모두 동일하게 유지한다.

| 워커 ID | RPC | -cpu-quota-mib |
|---|---|---:|
| cpu-a | 127.0.0.1:19882 | 6000 |
| cpu-b | 127.0.0.1:19883 | 3200 |
| cpu-c | 127.0.0.1:19884 | 3200 |

모델 관리에서 Qwen3-8B-Q4_K_M.gguf, 문맥 2048, 여유 512 MiB, CPU 허용, 복제본 2개로 시작한다. 기존 무제한 CPU 후보는 호스트별 하나로 묶는다. 한도를 지정한 CPU 프로세스는 서로 다른 RPC를 사용하면 개별 후보가 된다. 호스트별 가용 RAM 최솟값에서 기존 예약을 뺀 범위 안에 새 배치의 합계가 들어와야 한다. 한도는 프로세스별 스케줄링 예산이다.

토폴로지는 워커, 그룹, 모델 API를 2초마다 조회한다. 복제본 배치 배열을 누적해 0부터 시작하는 레이어 범위와 출력 위치를 표시한다. 이는 스케줄러 계획이며 네트워크 트래픽이나 런타임별 레이어 실측치는 아니다. ID와 인스턴스를 비교해 재접속 이전의 할당을 구별한다. 같은 PC의 복제본은 호스트 전체 장애를 견디지 못한다.


### 서비스 컨트롤러와 복구 기록

클라이언트는 게이트웨이의 단일 추론 경로와 모델 ID만 사용한다. 유휴 복제본의 처리 시간 예측을 비교하고 동률을 순환 배정하며 한 복제본의 요청은 하나씩 처리한다. 100개 복제본을 지정하면 모델 전체를 100번 적재할 자원이 필요하다. 하나의 복제본이 여러 장치를 점유할 수 있어 워커 수와 준비 복제본 수가 다를 수 있다. RPC 분할 모드에서는 게이트웨이 호스트에 복제본별 llama-server가 실행된다. 워커 직접 실행 모드에서는 선택한 각 워커가 GGUF를 내려받고 자체 llama-server를 실행한다. 컨트롤러는 현재 브라우저의 origin을 기준으로 서비스 주소를 표시한다.

워커의 선택 옵션 `-supervise`는 별도 부모가 동일한 실행 옵션으로 자식을 재실행한다. 실패가 반복되면 대기 시간을 1초부터 최대 30초까지 두 배로 늘린다. Windows Job Object와 Linux 부모 종료 신호를 사용해 종료된 워커의 자식 RPC를 정리한다. 게이트웨이는 바뀐 인스턴스를 구분하고 예약과 모델을 복구한다.

게이트웨이는 500ms마다 워커 및 모델 상태 변화를 관찰한다. 중간 상태가 짧으면 누락될 수 있다. 인증된 `GET /internal/ui/events`로 최근 500건을 제공한다. Web UI는 2초마다 조회한다. `-model-state-dir` 아래 events.json을 임시 파일로 쓴 뒤 교체한다. 디렉터리 옵션을 빈 값으로 설정하면 메모리에서만 유지되며 쓰기 오류는 UI의 디스크 미저장 표시와 서버 로그로 확인한다.


### 워커 직접 실행과 모델 배포

관리 API `POST /internal/models`의 요청 예시

```json
{"id":"Qwen3-8B","file":"Qwen3-8B-Q4_K_M.gguf","context":2048,"overhead_mib":512,"allow_cpu":true,"workers":["cpu-a","cpu-b","cpu-c"],"replicas":3}
```

1. `workers`가 없으면 기존 RPC 경로를 사용한다. 있으면 고유 워커 ID의 개수와 복제본 수가 같아야 한다. 순서대로 각 복제본을 지정한 워커에 고정하고 모델 전체와 KV, 여유 메모리를 예약한다. 한 워커가 부족해도 임의의 다른 워커로 바꾸지 않는다. 최초 복제본 준비 후 설정을 저장하고 추가 복제본을 시작하므로 첫 성공이 전체 준비를 의미하지 않는다.
2. 게이트웨이는 관리 캐시 또는 모델 디렉터리에서 GGUF를 열고 크기와 SHA-256을 계산한다. 워커는 관리 토큰으로 `GET /internal/deployment`를 폴링한다. 현재 워커 ID와 인스턴스에 대응하는 작업만 반환하며 파일 요청에는 작업 ID도 필요하다. 이 API는 로컬 Web UI 자동 로그인 대상에서 제외한다.
3. 각 워커는 전용 디렉터리에서 해시 이름의 파일을 검증한다. 재사용할 수 없으면 임시 파일로 전송받고 크기와 SHA-256을 확인한 뒤 이름을 바꾼다. 배포된 파일은 게이트웨이 캐시 정리와 별도로 관리한다. 워커 전용 디렉터리별 한도와 미사용 파일 정리 정책은 아래와 같다.
4. 워커가 자체 llama-server를 자식 프로세스로 실행한다. 워커와 게이트웨이에서 준비를 확인한 뒤 서비스에 합류한다. 주소는 워커의 `-serve`이며 호스트 IP는 게이트웨이가 관찰한 워커 IP와 같아야 한다. 모델 ID로 준비된 유휴 워커를 순환 선택하며 스트리밍도 기존 게이트웨이 경로를 사용한다.
5. 예약 해제 시 배포 지시가 사라지고 워커는 다음 조회에서 자식 프로세스를 종료한다. 조회 실패가 30초 이상 지속되면 실행을 중지한다. 게이트웨이 복원 시 저장된 워커 ID에 다시 배포한다. 이 경로는 평문 HTTP와 공유 관리 토큰을 사용한다. 격리된 신뢰망에서만 운용하고 공개망에 노출하지 않는다.


### 워커 디스크 관리

각 배포 워커는 전용 디렉터리 잠금을 획득한 뒤 Windows GetDiskFreeSpaceExW 또는 Linux/macOS Statfs를 사용한다. heartbeat에 디스크 전체·가용 바이트, 캐시 사용량과 한도, 전송 예약, 자동 정리 수, 가장 오래된 파일 최대 100개의 해시·크기·최종 사용 시각·보호 상태를 포함한다. 공유 볼륨의 여유 공간을 합산하지 않는다. 캐시 사용량에는 소문자 SHA-256 64자리 이름의 일반 GGUF 파일만 포함한다.

새 파일을 받을 때 기존 사용량과 요청 크기가 한도 이내이고 전송 완료 후에도 지정한 여유 공간이 남도록 오래된 미사용 파일부터 정리한다. 파일 수정 시각을 마지막 검증 후 사용 시각으로 갱신한다. 정리해도 부족한 경우에는 삭제 전에 거절한다. 삭제 후 실제 여유를 다시 확인한다. 동일 디스크의 다른 프로세스와 동시에 공간을 예약하지는 않으므로 실제 쓰기가 실패할 수도 있다. 캐시 재사용 시에는 추가 여유 공간을 요구하지 않는다.

인증된 POST /internal/ui/worker-cache 요청에는 worker와 instance, action을 보낸다. limit은 limit_mib, delete는 hash, prune은 추가 인수 없이 미사용 파일 전체를 대상으로 한다. 202는 명령 접수만 의미한다. 게이트웨이는 다음 heartbeat 응답으로 작업을 전송하고 워커가 후속 heartbeat에 ack와 결과를 보고한다. 워커별 동시 명령 1개, 만료 30초, UI 대기 35초다. 명령은 게이트웨이 재시작 시 소멸한다. 워커는 전송 중 변경 및 보호된 모델 삭제를 거절한다. 저장된 한도는 .limit-mib에 남는다.

### 지정 레이어 수와 런타임 확인

모델 요청의 gpu_layers가 양수이면 RPC 스케줄러는 CPU 한 대에 앞부분을, GPU 한 대에 지정한 반복층과 출력층을 예약한다. 필요한 장치나 메모리가 부족하면 임의 비율로 바꾸지 않는다. workers 지정 배포와는 함께 사용할 수 없다. 36층 모델에서 18을 요청하면 RPC 순서는 CPU, GPU이고 --tensor-split 18,19로 출력 한 슬롯을 추가한다. 설정은 모델 의도 파일에 보존된다.

KIKI_LAYER_TRACE=1로 게이트웨이를 시작하면 지정 배치 모델의 llama-server 상세 로그 중 레이어 번호와 장치 배정 행만 남긴다. 일반 측정에서는 이 값을 설정하지 않는다. GPU 워커는 점유 중인 RPC 포트에 별도 연결을 요구하지 않고 장치를 조회한다. NVIDIA 장치 이름이 nvidia-smi에서 유일하게 일치하면 전체 및 가용 VRAM을 해당 수치로 갱신하며 그 외에는 llama.cpp 보고값을 사용한다.

### 단일 모델 벤치마크

관리 인증을 거쳐 /internal/ui/benchmark 경로로 GET(상태), POST(시작, 본문 {"id":"Qwen3-8B"}), DELETE(취소)를 요청한다. 모델의 원래 실행 의도를 유지한 채 기존 런타임을 중지하고 각 조건마다 별도 임시 모델 관리자를 사용해 RPC 자원을 예약한다. CPU 전용 조건에서는 GPU 후보를 제외한다. 시험 도중 모델 생성과 종료, 해당 모델의 일반 추론을 차단한다. 조건이 끝날 때 임시 프로세스와 예약을 회수한다. 재시작 시 측정 결과는 복원되지만 중단된 벤치마크는 자동 재개하지 않는다.

각 조건에서 llama-server의 루프백 /v1/chat/completions에 같은 요청을 보낸다. 생성 속도는 timings.predicted_per_second, 요청 시간은 HTTP 요청부터 응답 JSON 디코딩까지다. 적재 시간과 예열은 중앙값에 포함하지 않는다. 실패하거나 3회 미완료인 조건은 추천에서 제외한다. 동률에서는 GPU 층이 적은 구성이 먼저다. 모델별 KV 메모리 및 현재 장치 여유가 충분한 환경에서 실행한다.

### 실측 기반 자동 예약

모델 상태 디렉터리를 사용하는 RPC 모델에서 gpu_layers=0이면 시작·복구 시 benchmark.json을 읽는다. 명시적 층수나 워커 지정 배포, 벤치마크의 임시 실행에는 적용하지 않는다. 동일 GGUF 파일명, SHA-256과 문맥의 36층 결과 중 3회 완료된 후보만 비교한다. 워커 ID, 호스트 ID, 장치 이름을 확인한 뒤 새 인스턴스와 RPC 주소로 예약한다. 현재 파일명만 같고 내용이 변경된 경우 재측정해야 한다.

Registry.reserve의 잠금 안에서 만료·점유·공유 RAM·워커 한도를 반영한다. 워커마다 레이어 수 × GGUF 층별 추정량 + 여유분 + 해당 장치가 맡은 출력층 크기를 계산한다. 실행 가능한 후보 중 생성 속도 중앙값이 가장 큰 조합을 고르고 동률이면 GPU 층이 적은 쪽을 택한다. 일치하는 실측 후보가 없으면 기존 용량 기반 스케줄러로 배치한다. group.decision에 선택 당시의 판정을, group.allocations에 실제 예약을 담는다. 실행 중 재평가는 아래 절차를 따른다.

### 실행 중 재배치와 요청 보호

MonitorMoves는 2초마다 현재 예약과 워커 보고를 복사한다. 대상 모델만 해제한 것으로 가정하고 장치 가용량에 해당 예약량을 더하되 총량으로 제한한다. 실제 회수량은 추정과 다를 수 있다. 자동 예약에서는 GPU 여유 목표를 차감한다. 후보 평가가 실제 예약이나 장치 보고를 변경하지 않는다. 수동 층수, 워커 지정, 복제본 여러 개, 벤치마크 중인 모델은 이동 대상에서 제외한다.

GPU 층수가 달라지는 후보가 3회 연속 유지되면 기존 예약을 그대로 둔 채 임시 루프백 서버와 별도 예약 ID를 사용해 모델을 시작한다. 준비 중에는 모델 단위 작업 잠금을 유지하고 게이트웨이 전체 잠금을 풀어 기존 서버가 계속 추론한다. 예약 실패, 목표 층수 불일치, 준비 실패 시 임시 서버를 정리하고 20초 후 재평가한다. 같은 워커를 양쪽에서 요구하는 분할은 보류될 수 있다.

health HTTP 200 및 ReadyContext 확인 후 ModelFleet의 추론 진입 잠금 안에서 모델의 실행 의도, 신규 요청 경로, 슬롯을 전환한다. 외부 모델 ID와 서비스 URL은 고정된다. 기존 요청의 반환 함수는 처음 획득한 슬롯을 계속 참조한다. 이전 슬롯이 비었을 때만 기존 프로세스와 예약을 회수한다. 자동 전환 중에는 Dispatch가 429 또는 503 상태를 최대 90초까지 재확인하며 요청 취소를 수용한다. 전환 상태가 종료되면 일반 동시성 제한으로 복귀한다. 정상 회수 후 20초간 재이동을 보류한다.

관리 API GET /internal/ui/benchmark 응답의 moves에 현재 경로(routes), 정책과 이력이 포함된다. PUT으로 {"headroom":384}를 보내 설정한다. 상태 폴더의 moves.json에 목표와 최신 100건을 임시 파일 교체 방식으로 보존한다. 게이트웨이 재시작 시 이력과 설정을 읽고 현재 보고로 새 배치를 결정한다.


### 동시 추론과 복제본 자동 증감

일반 요청과 SSE 요청이 ModelFleet.Dispatch를 공유한다. 모델마다 최대 64개 대기 표를 순서대로 관리하며 맨 앞 요청만 유휴 슬롯을 획득한다. 슬롯 반환과 증설 완료 시 다음 요청에 신호를 보낸다. 요청 취소·모델 종료·90초 초과 시 대기 표를 제거한다. FIFO는 슬롯 진입 순서에 적용한다. 완료 순서는 달라질 수 있다.

배치별로 성공한 추론의 슬롯 점유 시간에 최근 관측치 가중치 0.25를 적용한다. 요청 길이를 반영한 예상 소요 시간이 가장 짧은 유휴 경로를 우선한다. 표본이 없거나 30초 이상 배정되지 않은 경로는 다시 측정한다. 동률은 순환 탐색 순서로 결정한다. 배치가 여러 워커로 구성되면 해당 조합을 하나의 경로로 집계한다. 대시보드의 워커별 처리 시간은 실제 점유 시간의 이동 평균이며 아래의 길이별 예상값과 구분한다.

250ms마다 큐를 확인한다. 최근 연속 성공 4건의 기준값이 있고 선두 요청 대기가 250ms 이상이며 최대치 미만이면 별도 주소와 예약 ID로 한 개를 준비해 ready 이후 분산 대상에 추가한다. 실패 시 10초간 재시도를 보류한다. 큐가 비고 마지막 처리 완료 또는 증설 이후 20초가 지나면 마지막 추가 복제본의 슬롯이 비었을 때만 한 개씩 제거한다. 최소·최대 설정은 실행 의도에 저장하고 재시작 시 기본 개수부터 복원한다. 증설 및 회수는 모델 작업 잠금으로 직렬화한다.

GET /internal/ui/benchmark의 traffic은 모델별 최근 30초 성공 처리량, 최근 성공 200건의 평균 큐 대기 및 대기 포함 P95, 누적 성공·실패·거절·취소, 워커별 처리 시간, 최근 증감 20건을 제공한다. 재시도는 별도 실행 시도로 집계한다. 관리 모델의 HTTP 연결은 요청마다 새로 열고 프록시 연결 오류는 게이트웨이 로그에 기록한다.

### 물리 장치 식별 및 증설 평가

CPU의 자원 그룹 키는 host-id와 cpu다. 같은 호스트의 여러 CPU 워커는 RAM 예산을 공유한다. 개별 CPU 소켓이나 코어 친화도는 식별하지 않는다. GPU는 host-id와 물리 ID를 사용한다. NVIDIA는 장치 설명과 nvidia-smi 이름이 유일하게 일치하면 UUID를 읽는다. 이름이 중복되거나 다른 제조사이면 -physical-id로 백엔드마다 같은 장치 식별자를 설정할 수 있다. 미확인 장치는 backend와 장치명으로 묶으며 다른 별칭의 동일성은 보장할 수 없다. GPU 예약 시 물리 키가 중복되면 후보에서 제외한다.

입력 추정치는 messages와 tools JSON 바이트 합을 3으로 나눠 올림한 값이다. 출력 예산은 max_completion_tokens, max_tokens, 기본 128 순으로 정한다. 예상 작업량은 출력 예산에 입력 추정치의 1/8을 더한다. 경로별 단위 작업량당 처리 시간을 64 이하, 256 이하, 256 초과 구간으로 나눠 가중치 0.25로 갱신한다. 해당 구간의 표본이 없으면 전체 구간의 단위 시간을 사용한다. 슬롯 배정 시점부터 응답 종료까지의 예측치이며 정확한 토큰 수, 큐 대기 시간, 완료 시각을 보장하지 않는다.

증설 전 최근 연속 성공 4건을 고정한다. 증설 중 시작한 요청을 제외하고, 새 복제본 준비 후 기준 평균 작업량의 ±25% 범위에 속하는 연속 표본 4건이 두 경로 이상에서 모이면 비교한다. 처리량은 표본 수를 첫 배정부터 마지막 완료까지의 경과 시간으로 나눈다. 표본 4건의 최근접 순위 P95는 최댓값이다. 대기 포함 지연은 누적 대기의 영향을 받으므로 별도로 표시한다.

처리량이 10% 이상 감소하거나 처리 P95가 25% 초과 증가하고 처리량 증가가 10% 미만이면 마지막 추가 복제본에 신규 배정을 중단한다. 진행 중 요청 종료 후 해당 예약을 반환하고 120초간 증설을 보류한다. 정책은 공유 여부와 관계없이 적용한다. 비교 중에는 추가 증설을 보류하고 90초 후 표본 부족으로 처리한다. 기존 유휴 축소는 별도로 동작한다. GET /internal/ui/benchmark의 hardware, traffic[].Comparison 및 traffic[].Routing에서 장치 그룹, 비교값과 최근 배정 근거를 확인할 수 있다.

### 실제 토큰 기반 처리 시간 예측과 저장

관리 모델의 응답 본문에서 usage.prompt_tokens와 usage.completion_tokens를 읽는다. 일반 JSON은 최대 8 MiB까지 관측하고 SSE는 요청별로 사용량을 수집한다. 게이트웨이가 include_usage를 추가한 경우 별도의 사용량 전용 프레임은 클라이언트에 노출하지 않는다. 클라이언트가 요청한 사용량 프레임은 유지한다. 실패·취소, 완료 신호 없는 SSE, 사용량 누락 및 0토큰 응답은 프로파일에 반영하지 않는다. 64 KiB를 넘는 단일 SSE 행은 그대로 통과시키고 학습용으로 파싱하지 않는다.

키는 모델 ID, 파일명, SHA-256, 문맥 길이, 워커별 레이어 구성, 물리 장치 목록의 조합이다. 재시작마다 달라지는 RPC 인스턴스와 포트는 제외한다. 프로파일별 최근 64건은 입력 추정치와 출력 예산, 실제 입력·출력 토큰, 큐 제외 처리 시간, 사전 예측 두 가지를 보관한다. 누적 표본 수와 토큰 합계, 평균 절대 오차(MAE), 평균 절대 백분율 오차(MAPE)는 64건을 넘어서도 유지한다.

배정 시 최근 표본에서 입력 추정치와 출력 예산의 로그 거리가 가까운 요청에 가중치를 높여 실제 입력 길이와 출력 사용량을 예상한다. 출력은 현재 요청의 예산으로 제한한다. 다시 실제 토큰 수가 가까운 표본의 시간을 작업량 비율로 보정한다. 가중치는 시간순 감쇠와 거리 기반 감쇠를 함께 사용한다. 각 경로에서 예상한 시간을 배정 전에 고정하고 응답 완료 후 해당 예측의 오차를 갱신한다. 기존 예산 기반 이동 평균은 동일 요청의 비교 기준으로 계산하고, 복원할 때 보관 표본으로 재구성한다. 표본이 없는 경로는 초기 측정 기회를 준다.

모델 상태 폴더의 profiles-v1 아래에 프로파일별 JSON을 임시 파일로 기록하고 Sync 및 Close 후 Rename으로 교체한다. 디스크 쓰기는 추론 배정 잠금 밖에서 직렬화하고 더 오래된 스냅샷의 덮어쓰기를 방지한다. 게이트웨이 기동 시 모델 복원 전에 로드한다. 관리 API GET /internal/ui/benchmark의 profiles에는 누적값과 최근 표본만, traffic[].Routing에는 실제 배정 시 사용한 예측을 노출한다. 저장 장애 시 UI에 오류를 노출한다. 큐와 증감 이력의 수명은 기존과 같다.

### 네트워크 기반 분할 경로 선택

설정된 워커끼리 전용 HTTP POST /kiki/link로 측정한다. 연결 예열 후 24회씩 3묶음의 평균 RTT 중 중앙값과 1 MiB 업로드 2회의 총 바이트 / 소요 시간을 heartbeat의 links에 포함한다. 성공 시 60초, 일부 실패 시 10초 후 다시 측정한다. 대상은 워커당 최대 32개다. 120초 이상 오래됐거나 미래로 5초 넘게 벗어난 표본 및 양수가 아닌 측정은 사용하지 않는다.

기존 RAM·VRAM 예약과 우선순위를 유지한다. 메모리 기준에서 2개 워커가 필요한 경우 가능한 방향별 쌍을 비교한다. 3~7개는 기존 배치의 출력 담당을 고정하고 나머지 순서를 비교한다. 8개 이상, 고정 레이어 지정, 벤치마크에서 선택된 배치는 기존 순서의 비용만 계산한다. 경로 전체의 측정값을 확보하지 못한 경우 메모리 배치를 유지한다.

경계당 전송량은 임베딩 차원 × 4바이트로 가정하고 차원이 없으면 16 KiB를 사용한다. 각 경계의 RTT와 전송량 / 실효 전송률을 합산한다. 이는 직접 HTTP 경로로 구한 대리 지표다. 실제 llama.cpp RPC의 중앙 호스트 경유, 전송 형식, 배치 크기와 동기화 비용은 달라질 수 있다. 프로파일의 네트워크 비용을 실측 추론 시간에 중복 가산하지 않는다.

RPC 모델은 세션 시작 시 GGUF 전체를 SHA-256으로 읽는다. 같은 세션에서 파일 식별자, 크기, 수정 시각이 같으면 재시도 시 재사용한다. 지정 워커 배포는 기존 전송 검증 해시를 사용한다. 새 해시는 성능 프로파일 키와 benchmark.json에 포함한다. 해시 없는 과거 프로파일은 화면에서 구분하고 자동 예측에서 제외한다. 기존 해시 없는 벤치마크를 사용하려면 재측정한다.

## 이전 분할 계획 초안 (2026-12-26, 운영 UI로 대체됨)

- 기존 게이트웨이에 별도 정적 화면을 내장한다. KIKI OS의 밝은 패널과 하단 독, KI2의 짙은 제목 표시줄과 노란 강조색을 사용한다.
- 로컬 UI에서 GET /internal/workers를 5초마다 조회한다. local-rtx3070의 Vulkan0 RTX 3070 보고값이 30초 이상 지났거나 연결이 끊기면 가용량을 미확인으로 표시한다. 이 값은 장치 여유이며 스케줄러가 예약을 보장한 양이 아니다.
- Qwen3-8B Q4_K_M 문맥 2048 전용 계획이다. GPU가 n층과 출력을 담당하고 원격 CPU가 앞 36−n층을 담당한다. RAM은 125×(36−n)+512 MiB, VRAM은 125×n+487+512 MiB로 추정한다. CPU와 LAN 영역은 연결 전 상태로 고정한 초안이다. 실제 배치와 링크 보고는 운영 UI에서 확인한다.

## KIKI LLM Gateway 운영 UI (2026-12-26)

- 루트에서 Go 내장 HTML·CSS·JS를 제공하며 /draft는 루트로 이동한다. 초기 화면은 #/home이고 기존 상세 주소와 #/chat은 계속 지원한다. 토큰 인증과 로컬 동일 출처 검사를 유지한다.
- refresh가 2초마다 workers, groups, models, cache, ui/events, ui/files, ui/benchmark를 읽는다. 운영 개요와 상세 화면에서 같은 응답을 사용한다. 세션과 채팅은 기존 저장 API와 /v1/chat/completions 스트림을 사용한다.
- 준비 모델 수는 ready 복제본의 할당 워커 인스턴스까지 확인해 계산한다. CPU·GPU 수는 워커가 보고한 논리 장치 수다. 복수 워커의 공유 물리 메모리를 합산하지 않는다.
- 처리량 그래프는 모델별 최근 30초 RPS 합계를 브라우저에서 최대 2분 보관한다. 새로고침 시 그래프가 초기화된다. 지연은 완료 요청이 있는 모델별 P95 중 최댓값이며 전체 요청의 통합 P95가 아니다. 운영 개요에는 최신 이벤트 3개, 이벤트 이력에는 게이트웨이가 반환한 전체 기록을 표시한다.

## 2026-12-26 · 운영 UI 회귀 검증 기준

- 실서비스와 분리한 임시 게이트웨이에서 새 Chrome 프로필과 CPU RPC 워커를 사용한다. 인증·장치 표시 검사의 모의 GPU는 연결 해제 후 제거하고 실제 추론은 CPU로 실행한다.
- 유휴 장치별 속도와 예측값에 따라 순차 요청 배정 횟수가 달라진다. 고정 복제본 2개가 준비되면 동시 SSE 요청으로 두 복제본의 카운터 증가를 확인한다. 장애 중에는 생존 복제본의 증가분을 확인한다.
- 모델별 대기열이 있으므로 사용 중인 슬롯에 들어온 두 번째 요청은 즉시 거절되지 않는다. 큐 포화나 대기 만료와 구별한다. 자동 증감은 UI의 가동·축소 이력과 /internal/groups의 예약 수를 대조한다.

- 감시 모드 시험은 해당 감시 프로세스의 stderr에서 자식 PID를 읽어 그 프로세스만 종료한다. PID 변경과 워커 인스턴스 교체, 그룹 수, 모델 상태 배지, 이벤트 기록, 채팅을 각각 검증한다. 게이트웨이의 재예약 기능과 워커 측 프로세스 감시의 역할을 구분한다.

## 증설 비교 내구성 및 장치별 재시도 정책 (2026-12-27)

- ModelFleet은 증설 전후 4개씩 비슷한 작업량의 요청을 비교한다. 증설 후 최소 두 경로가 관측되고 비교가 끝나면 유지·반환 결과를 기록한다. 표본 부족이나 비교 중 장치 변경은 보류 근거로 저장하지 않는다.
- 모델 SHA-256, 문맥, 기존 복제본별 물리 장치 목록, 추가 장치 목록과 증설 단계를 대조한다. CPU는 호스트, GPU는 호스트와 장치 식별자에 기반한다. UUID가 없으면 백엔드 이름에 의존하므로 서로 다른 백엔드의 동일 GPU 판별에는 한계가 있다.
- 최근 256개 비교 중 작업량 범위가 맞는 최신 결과를 우선한다. 처리율 10% 이상 감소 또는 처리 P95 25% 초과 증가와 처리율 증가 10% 미만 조건을 만족하면 판정 시점부터 저하 폭과 반복 횟수에 따라 30분~48시간 보류한다. 기존 축소 직후 2분 대기와 별도로 동작한다.
- 모든 워커가 같은 보류 장치라면 모델 시작 전 검사를 끝낸다. 혼합 환경은 Registry 잠금 안에서 배치 결과를 검사한 뒤 해당 조합의 장치를 제외하고 대안을 찾는다. 허용된 계획만 그룹으로 등록한다. 이 검사는 자동 증설의 첫 예약에만 적용한다.
- 디스크 쓰기는 요청 배정 잠금을 해제한 뒤 직렬화한다. 임시 파일 동기화와 이름 변경으로 교체한다. 읽기 오류가 있으면 원본을 보호하고 메모리로 동작한다. 관리 API GET /internal/ui/benchmark의 scale_history에 저장 여부, 오류와 비교 이력을 제공한다. 현재 보류 이벤트는 모델별 실행 중 이력으로 별도 표시한다.

## 2026-12-27 · 가변 보류 및 관리자 제어

- 기존 scale-history-v1.json을 유지한다. 고정 기간으로 기록된 이전 데이터는 오래된 순서부터 새 정책으로 계산한다. 저하 폭에 따라 30분, 2시간, 6시간 중 하나를 선택하고 유사 조건의 직전 저하가 7일 안이라면 기본 시간 × 2^(연속 횟수−1)을 48시간으로 제한한다. 정상 비교 결과가 나오면 이전 보류를 대체한다.
- 관리 인증을 거친 PATCH /internal/ui/benchmark 요청에 At(원본 판정 시각)와 Action(release 또는 retest)을 전달한다. 만료·중복·대체된 이력은 409로 거부한다. 해제 및 시험 시작 시각과 판정, 오류를 이력에 기록한다.
- 재시험은 즉시 비동기로 실행한다. 모델 변경 잠금으로 증감·이동과 경합하지 않게 하고 동시에 재시험 하나만 허용한다. 일반 요청을 우선해 새 요청 도착 시 시험 컨텍스트를 취소한다. 5분 제한 및 게이트웨이 종료 시 정리 경로를 갖는다.
- 각 구간은 복제본별 8토큰 이내의 예열 1건 후 동일한 고정 문장과 생성 예산으로 max(8, 증설 후 복제본 수)건을 분산한다. 출력 예산은 64토큰, 원래 작업량과 문맥 여유 중 가장 작은 값으로 정한다. 각 복제본은 슬롯 하나에서 직렬 처리하고 여러 복제본은 병렬 실행한다. 처리 시간은 개별 요청 시작부터, 대기 포함 시간은 구간 시작부터 계산한다.
- 시험용 ModelManager는 같은 모델 해시와 보류된 물리 장치 구성을 확인하고 실행 의도 저장 및 일반 추론 라우팅에서 제외한다. 시험 후 Shutdown으로 예약을 반환한다. 판정 전에도 원래 배치를 다시 확인한다. 부분 응답이나 측정 실패는 판정에 쓰지 않는다.
- 합성 표본은 Synthetic 및 Tokens로 구분한다. Units는 차단 대상인 원래 작업량 범위를 식별한다. 요청량·학습·채팅에는 합산하지 않는다. 정상 판정은 최신 성공 기록으로 기존 제한을 해제하고 저하 판정은 연속 횟수를 반영한다. 새 기한이 원래 기한보다 앞설 때는 이전 기간의 두 배를 적용하되 최대 48시간으로 제한한다.

## 만료 시 유휴 재시험 스케줄링

ModelFleet의 250ms 부하 감시 주기에서 저장된 최신 유효 보류를 확인한다. Until은 최초 실행 가능 시각, RetryAt은 실패 후 재시도 하한이다. 기한이 지난 기록도 성능 회복 또는 수동 해제까지 스케줄러의 장치 제한에 반영한다. 재시작하면 저장된 기한과 실패 시각을 읽고 워커 및 모델 복구를 기다린다.

게이트웨이 내 모든 모델의 슬롯, 대기열, 이동·증감·벤치마크 상태와 마지막 처리 시각을 확인한다. 물리 호스트에서 실행 중인 다른 게이트웨이의 부하는 알 수 없다. 한 번에 한 시험만 수행하며 일반 요청은 자동 시험의 취소 함수를 호출한다. 실패한 시험은 비교 표본에 넣지 않는다. 적용된 새 비교가 이전 보류를 대체한다.

관리 API의 scale_history에 가장 빠른 다음 실행 시각 NextProbe와 상태 Schedule을 계산해 표시한다. AutoAttempt는 이번 실행 방식, Automatic은 완료된 비교 결과의 출처다. 예약은 브라우저 타이머에 의존하지 않는다.

### CPU 경합과 자동 재시험 재현 (2026-12-27)

CPU 워커의 -rpc-threads 1은 rpc-server에 --threads 1을 전달한다. 기본값 0은 기존 런타임 설정을 유지한다. 음수와 GPU의 양수 지정은 거부한다. Windows 프로세서 선호도는 RPC 프로세스 재시작 후 다시 적용해야 한다.

1. 격리 게이트웨이 20380에 CPU 워커 2개와 elastic 모델(최소 1, 최대 2, 컨텍스트 1024, 추가 메모리 512 MiB)을 준비한다. KIKI_WORKER_TOKEN과 KIKI_API_TOKEN을 환경 변수로 설정한다.
2. 두 RPC의 선호도 마스크를 16으로 설정하고 node scripts/test_cpu_cycle.mjs degrade degrade.json 을 실행한다. 일반 요청은 temperature 0, seed 42, 프롬프트 캐시 비활성화, 64토큰 생성으로 고정한다.
3. 보류 후 두 번째 RPC 마스크만 4096으로 바꾼다. 마스크는 해당 시험 장비 기준이다. 만료 전에 node scripts/test_cpu_cycle.mjs recover recover.json 을 실행한다. 이 단계는 추론 요청 없이 자동 비교를 관찰한다. 이번 시험에서는 게이트웨이를 중지한 뒤 scale-history-v1.json의 Until만 약 40초 뒤로 조정한 상태 사본으로 재시작했다.
4. 해제 후 node scripts/test_cpu_cycle.mjs burst burst.json 을 실행한다. 일반 요청이 증설을 유발하는지, 두 워커가 처리하는지, 이후 유휴 축소되는지 확인한다.

### Qwen3-8B 실시간 보류 시험

scripts/test_cpu_cycle.mjs는 CYCLE_TOKENS와 CYCLE_CONCURRENCY로 출력 길이와 동시 요청 수를 지정한다. recover는 저장된 Until까지 최대 15초 간격으로 상태만 읽고 이후 0.5초마다 최대 10분간 자동 판정을 확인한다. 이번 시험은 게이트웨이 재시작, 시스템 시간 및 보류 기록 변경 없이 실행한다. 4스레드 RPC 두 개의 선호도 마스크를 15로 설정하고 보류 발생 후 두 번째만 21760으로 변경했다. 자동 해제 확인 시 25초 뒤 일반 부하를 보낸다.

이번 시험의 일반 요청은 CYCLE_TOKENS=8로 고정했다. degrade와 repeat 단계는 CYCLE_CONCURRENCY=16, burst는 10이다. repeat는 자동 해제 후 첫 증설 유지 기록이 남고 유휴 축소된 상태에서 실행했다. 동시 요청 오류는 보고서에 남긴 후 성공 여부를 검사한다.

## v0.11.0 · 물리 노드 등록

에이전트는 시작 시점과 이후 5초 주기로 `POST /internal/nodes/heartbeat`를 호출한다. 게이트웨이는 수신 시간을 기록하고 대소문자를 구분하지 않는 host_id로 최신 상태를 교체한다. 마지막 보고 후 20초가 지난 항목은 조회·갱신 시 제외한다. `GET /internal/nodes`는 활성 노드만 반환한다. 두 API는 워커 토큰을 요구한다. 로컬 UI는 조회에만 자동 인증을 적용한다. 공유 토큰을 사용하므로 신뢰망에서 호스트 ID를 고유하게 설정한다.

Windows는 레지스트리와 GlobalMemoryStatusEx, Linux는 /proc/cpuinfo와 /proc/meminfo를 이용한다. 논리 CPU 수는 Go 런타임 기준이다. NVIDIA UUID와 VRAM은 nvidia-smi에서 읽고 llama-server --list-devices로 다른 장치를 보완한다. NVIDIA 중복과 RPC 장치를 제외한다. 백엔드별 별칭과 공유 메모리는 추가 검증이 필요하다. 탐색 도구를 쓸 수 없는 경우 UI에 측정 불가를 표시한다.

노드 목록은 메모리에 유지하며 재시작 후 다음 보고로 복원한다. 워커의 기존 heartbeat 및 예약 처리는 독립적이다. 노드 만료는 워커의 예약이나 실행 모델에 영향을 주지 않는다.

## v0.12.0 · 관리 워커 수명과 예약

기존 5초 보고 주기를 3초로 변경했다. 에이전트는 CPU와 GPU별 실행 상태를 managed 목록으로 보내고 게이트웨이가 회신한 목표 상태를 적용한다. 기존 인벤토리 전용 요청은 HTTP 204로 호환된다. 에이전트는 같은 디렉터리의 kiki-worker를 실행하며 -worker-bin으로 경로를 바꿀 수 있다. 기본 RPC 주소는 127.0.0.1, 시작 포트는 50052다. -rpc-host는 신뢰된 격리망 주소로만 지정한다. CPU부터 장치별로 포트를 배정한다. 워커 또는 RPC 프로세스 종료 시 다음 보고에서 장애를 확인하고 재시도한다.

관리자 POST /internal/nodes/control 본문 예시는 `{"host_id":"CHG-WORKS","worker":"chg-works-vulkan0","action":"exclude"}`다. start, stop, allow, exclude를 지원한다. 예약이 남은 중지·제외는 409, 시작 옵션으로 잠근 장치는 403이다. UI 변경은 메모리에 유지되므로 게이트웨이와 에이전트를 모두 재시작해도 유지할 제한은 실행 옵션으로 설정한다.

같은 게이트웨이에서 호스트 RAM 예산을 공유하고 GPU는 물리 장치마다 독점 예약한다. MiB 한도 0은 별도 상한이 없다는 뜻이다. 자동 배치에서는 측정한 VRAM에서 여유분을 뺀 값과 GPU별 상한 중 작은 쪽을 사용한다. 노드 총예약량은 그룹 할당의 합이다. 제어와 예약은 같은 잠금으로 직렬화한다. 보고가 만료된 관리 워커는 신규 배치에서 제외한다. 수동 워커의 프로세스는 제어하지 않는다. 이 예산은 OS 메모리 강제 제한이 아니다.

## v0.13.0 · 노드 공유 캐시와 복구

관리 워커는 노드 잠금 아래 SHA-256 확인, 다운로드, 파일 교체와 사용 잠금 획득을 순서대로 수행합니다. 서로 다른 모델 전송도 직렬화합니다. 마지막 사용 잠금이 풀리기 전까지 삭제를 거부합니다. 게이트웨이 캐시와 복제본별 RAM·VRAM 예약은 별도입니다.

v0.12의 메모리 정책을 `-model-state-dir` 아래 `node-policies-v1.json`에 원자적으로 저장합니다. 빈 경로는 저장을 끕니다. CLI 장치 제한이 우선합니다. 기본 감독 프로세스는 자식 에이전트 비정상 종료 시 1~30초 간격으로 재시도합니다. 감독 프로세스까지 종료되면 OS 서비스나 컨테이너 재시작 정책이 필요합니다.

## v0.14.0 · 컨테이너 수명 주기

사용자 systemd의 default.target이 Quadlet을 시작합니다. 컨테이너 종료 시 3초 뒤 재시도하고 내부 감독 프로세스가 에이전트 자식을 복구합니다. `/cache`는 Podman 볼륨으로 유지합니다. 호스트 네트워크에서 루프백 게이트웨이를 사용합니다. `KIKI_DIRECT_ONLY=1`은 RPC 실행을 생략하고 서비스 주소로 예약을 식별합니다. `direct_only` 워커는 대상 지정 배포에만 참여합니다.

## v0.15.0 · 런타임 선택과 전환

에이전트는 로컬 카탈로그에서 CUDA → Vulkan → CPU 순으로 선택합니다. 첫 설치에서 GPU가 열거되지 않으면 CPU 항목을 시도합니다. SHA-256 검증 후 평면 ZIP을 임시 경로에 풀고 장치 목록 및 RPC 옵션을 검사합니다. `<cache-dir>/.runtimes/state.json`이 현재 및 이전 패키지를 가리킵니다. 재시작 시 저장된 ZIP도 재검증합니다. 런타임 파일은 모델 캐시 한도와 별도입니다.

게이트웨이는 실행 중이거나 예약된 워커가 있으면 요청을 거부합니다. 명령은 인스턴스와 요청 ID에 연결되며 다운로드 URL과 해시는 노드에서만 관리합니다. 게이트웨이의 llama-server 업데이트는 별도입니다.

## v0.16.0 · 중앙 버전 동기화

관리 API `GET/POST /internal/runtimes`는 버전 목록, 현재·이전 버전 및 전환 상태를 제공합니다. 변경 요청은 현재 버전이 다르거나 예약이 있으면 HTTP 409를 반환합니다. 게이트웨이는 검증을 통과한 패키지의 실행 경로와 상태를 변경합니다. 저장 위치는 모델 상태 디렉터리 아래 `runtime-registry`입니다.

에이전트는 하트비트로 대상 패키지와 명령 ID를 받고 유휴 워커를 중지합니다. 인증된 `/internal/runtimes/packages/{hash}`에서 ZIP을 받아 독립적으로 검증하고 워커를 재기동합니다. 스케줄러는 활성 배포판에서 해당 노드용으로 선택한 해시, 에이전트와 워커의 해시, 하트비트 및 정책을 대조합니다. 실패 노드는 배치에서 제외되며 UI에서 재시도할 수 있습니다. 중앙 관리가 활성화된 게이트웨이에는 동기화에 참여하는 워커만 배치됩니다. 서로 다른 플랫폼의 RPC 프로토콜 호환성은 운영자가 목록을 구성할 때 확인해야 합니다.

## v0.17.0 · RPC 전환 절차

1. 게이트웨이가 SHA-256을 검증하고 후보를 별도 경로에 준비합니다. 임시 루프백 CPU RPC 서버로 후보 자체, 후보 클라이언트 → 기존 서버, 기존 클라이언트 → 후보 서버 순서로 실제 RPC0 열거를 확인합니다. 한 건이라도 실패하면 적용하지 않습니다.
2. 전환 중 새 예약을 차단합니다. 시작 시점의 중앙 관리 노드와 사용 대상 워커를 최대 150초 동안 확인합니다. 패키지 해시 및 하트비트를 확인하고 실제 워커별 RPC 장치를 조회합니다. 시험 모델이 지정된 경우 주소순 첫 워커에서 1토큰을 생성합니다.
3. 성공 시에만 게이트웨이 state.json을 교체합니다. 실패하면 직전 버전을 다시 지시하고 워커와 RPC 연결을 재검증합니다. 이 재검증이 실패하면 복구 미완료로 기록합니다. 최근 50건은 모델 상태 디렉터리의 `runtime-registry/rpc-history.json`에 저장합니다.

사전 검사는 게이트웨이용 패키지에서 실행합니다. 모든 원격 장치 조합의 연산 정확도나 성능을 보장하지 않습니다.
