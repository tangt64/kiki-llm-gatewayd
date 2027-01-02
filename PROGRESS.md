# 진행 기록

**한국어** · [English](PROGRESS.en.md)

<!-- dustbox-soak:dustbox-soak-20270101-141328:start -->
## Dustbox 공개 스트리밍 24시간 시험

2027-01-01T05:13:28.838Z → 2027-01-02T05:13:28.838Z (UTC). 5분마다 Qwen3-8B에 1건 요청했다. 첫 토큰 지연은 공개 채팅 POST부터 첫 텍스트 조각까지의 시간이다.

| 지표 | 결과 |
|---|---|
| 예정 / 시도 / 성공 / 미측정 | 288 / 288 / 288 / 0 |
| 실패 / 시도 대비 실패율 | 0 / 0.00% |
| 실패 유형 | — |
| 첫 토큰 p50 / p95 / 최대 (ms) | 424 / 789 / 8374 |
| 생성 처리량 p50 / p95 / 최대 (tok/s) | 42.77 / 56.46 / 57.33 |
| GPU 가용 VRAM 최소 / p50 / 최대 (MiB) | 23 / 383 / 682 |
| 모델 전용 VRAM 최소 / p50 / 최대 (MiB) | 5997 / 6093 / 6157 |

로컬 SQLite 이력과 공개 상태 응답의 이벤트를 합쳐 중복을 제거했다.

측정 구간에 기록된 연결 상태 전환은 없었다.

원시 표본과 집계는 로컬 `bin/dustbox-soak-20270101-141328`에 보관했다.
<!-- dustbox-soak:dustbox-soak-20270101-141328:end -->

## 2027-01-01 · Podman 빠른 설치 경로

- `deploy/podman.sh`로 기존 Containerfile의 이미지 5종을 한 번에 빌드한다. 이미 실행 중인 llama.cpp를 연결하는 공유 모드와 별도 Linux 환경에 설치하는 관리형 CPU 데모 경로를 추가했다.
- Rocky-9의 Go 라이선스 위치를 지원하고 Podman 빌드에서 Gateway·CUDA Agent의 이미지 헬스체크 정의를 보존한다.
- Podman 5.8.2에서 Gateway, Coordinator, Agent, CUDA Agent, Demo 이미지 5종의 로컬 빌드를 완료했다. 시험용 HTTP 응답으로 공유 Gateway의 실행과 상태 API를 검증했다. 컨테이너를 제거한 뒤 대화 볼륨이 남았고, 관리형 데모 디렉터리 생성과 Compose 설정 검증도 통과했다. CUDA Agent 이미지에 llama.cpp 실행 파일이 포함되지 않음을 확인했다.
- 이번 검증에서 관리형 모델 추론이나 CUDA 추론을 새로 실행하지 않았다. 기존 Windows llama.cpp와 24시간 Dustbox 시험을 유지했고 PC와 WSL은 재시작하지 않았다. [Podman 실행 안내](BETA.md#podman으로-빌드하고-실행하기)

beta.9 Linux 후보 압축 파일에도 빠른 시작, Compose·Quadlet 및 Podman pull 검증 스크립트를 포함했다. 압축을 푼 환경에서 GHCR과 beta.9 기본값, Compose 설정을 확인했고 재빌드한 후보의 체크섬과 분리 서명 4개도 검증했다. GHCR 공개 pull 시험은 24시간 시험 이후 공개 절차에 포함했다.

## 2027-01-01 · 공유 서버 레이어 배치 확인

실행 중인 Windows llama.cpp(PID 49148)의 `model.err`에서 Qwen3-8B 로드, RTX 3070 Vulkan 장치 열거, 루프백 19326 수신 시작을 확인했다. 시작 구간에는 `assigned to device`, `offloaded X/Y layers`, 출력층 오프로딩 메시지가 없었다. Gateway 응답은 전체 반복층 36개를 보고했고, 해당 실행의 시작 로그를 검증된 배치 자료로 연결하지 못했다(`log_matched=false`). CPU·GPU별 반복층 수와 출력층 위치는 확정할 수 없다.

Dustbox 릴리스 `gateway-placement-01`은 전체 반복층, CPU 반복층, GPU 반복층, 출력층 장치를 별도 행에 표시한다. 공개 한영 UI의 실측 응답은 각각 36, 미확인, 미확인, 미확인이었다. 브라우저에 검증값을 주입한 시험에서 GPU 0층과 CPU 출력층이 표시되는 것도 확인했다. 이 주입값은 실제 배치가 아니다.

릴레이 소스의 `output` 전달 필드는 다음 릴레이 로드 시 적용된다. 이번 배포는 정적 UI 파일만 교체해 진행 중인 24시간 시험을 유지했다. llama.cpp, 릴레이, PC, WSL을 재시작하지 않았다.

### 재시작 없는 추가 확인

실행 중인 빌드 `b9354-9777256c3`에서 루프백 읽기 전용 API를 확인했다. `GET /props`는 모델 및 생성 설정, `GET /v1/models`는 모델 메타데이터, `GET /slots`는 슬롯과 토큰 처리 상태를 반환했다. 세 응답 모두 반복층별 장치나 출력층 장치를 제공하지 않았다. `GET /metrics`는 HTTP 501이었으며, 이 빌드의 문서에 있는 메트릭 목록에도 레이어 배치 항목은 없다. [해당 빌드의 서버 문서](https://github.com/ggml-org/llama.cpp/blob/9777256c3130fa3201327bfab44bae187f7caea2/tools/server/README.md)

실행 인자에도 장치별 레이어 수를 명시한 옵션이 없었다. GPU 활동과 VRAM은 사용 여부를 보여 주지만 층별 배치를 구분할 수 없다. 현재 서버를 그대로 사용하는 조건에서 실제 분할이나 출력층 위치를 검증할 수 있는 읽기 전용 경로를 찾지 못했다. Dustbox는 전체 반복층 36과 나머지 항목의 미확인 상태를 유지한다. 24시간 측정과 완료 확인 예약을 유지했으며 서버 설정이나 UI 배포를 변경하지 않았다.

## 2027-01-01 · Dustbox 연결 감시와 장애 이력

- Windows 릴레이가 기존 공유 llama.cpp의 `/health`와 `/v1/models`를 3초 간격으로 확인한다. 연속 2회 실패 시 모델 장애로 기록하며, Qwen3-8B가 다시 확인되면 이후 요청을 자동으로 받는다. 프로세스 자체를 시작하거나 재시작하는 기능은 없다.
- SSH는 5초 간격 왕복 신호와 연결 종료로 상태를 확인하며, 종료 후 12초 뒤 재접속을 시도한다. 한영 UI에서 모델 상태와 릴레이 상태를 따로 표시한다.
- Windows의 `bin/dustbox-health.sqlite3`에 최대 1,000건의 상태 전환을 저장한다. UI는 최근 20건을 표시한다. 단절 중에는 현재 탭이 마지막 조회 이력을 유지하고 재연결 시 최신 이력을 가져온다.
- 운영 릴리스 `gateway-health-01`은 최신 매니페스트, 아카이브, Nginx 설정과 기존 파일의 해시를 검증한 뒤 반영했다. 자동 복원과 수동 롤백 절차를 유지했고 백업 해시를 확인했다.

공개 Dustbox를 Chrome으로 연 상태에서 데모 전용 원격 릴레이 컨테이너만 한 차례 중단했다. 중단 명령을 보낸 뒤 5.4초에 UI에서 단절을 확인했고 22.5초에 상태와 이력이 복구됐다. 두 측정에는 SSH 명령 실행과 브라우저 조회 간격이 포함된다. SQLite에 기록된 실제 릴레이 단절과 다음 왕복 확인 사이 간격은 13.54초였다. SQLite를 다시 열고 브라우저를 새로고침해 동일한 기록을 확인했다. 영문 이력 화면과 복구 후 Qwen3-8B 응답 `43`도 검증했다.

공유 모델의 장애·복구 판정은 확인 결과를 주입해 검증했다. 운영 llama.cpp는 PID 49148 한 개가 계속 가동됐다. PC와 WSL은 재시작하지 않았다.

## v0.20.0-beta.9 · Dustbox 데모 스트리밍

- 채팅 응답은 NDJSON으로 스트리밍한다. llama.cpp가 보고하는 생성 토큰과 초당 토큰으로 화면을 갱신한다.
- 한 번에 1건을 추론하고 선착순으로 최대 4건을 대기시킨다. 세션당 동시 1건과 최근 60초 동안 최대 3건을 허용한다. 세션 제한은 자동 발급된 데모 세션에 적용된다.
- 최대 대기 시간은 45초다. 대기 중 연결이 닫히면 슬롯을 반환한다. 이미 실행 중인 요청은 종료될 때까지 추론 슬롯을 점유한다.
- GPU 가용·전체 VRAM은 NVIDIA 호스트 측정값이다. 모델 전용 VRAM은 Gateway가 관찰한 프로세스 측정값으로 따로 표시한다.

Windows 공유 Qwen3-8B를 승인받아 기존 단일 인스턴스로 복구했다. Gateway와 연결한 로컬 릴레이에서 6개 데모 세션 동시 요청 중 5건이 완료됐으며, 초과 1건은 HTTP 429였다. 최초 텍스트 수신은 0.32~6.82초, 완료는 1.68~8.54초였다. 모델이 보고한 생성 처리량은 50.2~50.6 tok/s였다. 동일 세션 4회 요청은 3건 완료 후 네 번째에 HTTP 429를 반환했다. GPU는 RTX 3070에서 가용 563 / 전체 8192 MiB, 모델 프로세스 전용 5981 MiB를 보고했다. PC와 WSL은 재시작하지 않았다.

공개 Dustbox에는 기존 릴레이가 실행 중이다. 세션 0 릴레이를 교체할 UAC 요청은 취소됐다. 페이지 배포는 운영 배포의 기준 정보가 바뀌어 검증 단계에서 멈췄고, 검증 조건을 완화한 재시도는 자동 승인 검토에서 거부됐다. 위 수치는 실제 모델을 연결한 로컬 시험 결과이며 공개 경로의 스트리밍은 아직 검증하지 않았다.

[부하 시험 코드](deploy/dustbox/load_test.py).

### 공개 Dustbox 검증 · 2027-01-01

- UAC 승인 후 Windows 세션 0의 데모 릴레이만 교체했다. 기존 Qwen3-8B 서버는 PID 49148 한 개로 유지했다. PC와 WSL은 재시작하지 않았다.
- 최신 운영본 `dg-policy-01`의 매니페스트·아카이브·Nginx 설정 해시와 기존 파일을 검증했다. 한영 데모 페이지 및 스크립트 3개를 `gateway-beta9-04`로 게시했다. 자동 복원과 수동 롤백 경로를 유지했으며, 이전 매니페스트·Nginx 설정·두 페이지의 백업 해시를 대조했다. 운영 롤백은 실행하지 않았다.
- 공개 HTTPS에서 Chrome으로 6개 세션을 동시에 호출했다. 5건은 모두 여러 텍스트 조각과 토큰 지표를 수신하고 끝까지 완료됐다. 1건은 대기열 초과로 HTTP 429를 반환했다. 최대 대기 순서는 4번이었다.
- 최초 텍스트는 3.50~14.99초에 수신했고, 완료까지 8.03~17.08초가 걸렸다. 대기 시간과 네트워크가 포함된 1회 실측이다. llama.cpp가 보고한 생성 속도는 33.9~34.7 tok/s였다.
- 동일 세션에서 3건이 완료된 후 네 번째는 세션 한도로 HTTP 429를 반환했다. 한영 UI에서 VRAM을 확인했다. RTX 3070 가용 354 / 전체 8192 MiB, 모델 프로세스 전용 6029 MiB였다. 한국어 화면에서 채팅과 속도 갱신도 검증했다.

## 2026-12-31 · 로그인 전 자동 시작

UAC 승인 후 Windows 부팅 트리거로 `KIKI Gateway Dustbox Boot`를 등록했다. 기본 Windows PowerShell과 일반 사용자 권한(S4U)으로 실행한다. 기존 로그인 작업은 중복 실행을 막기 위해 비활성화했다. 설정된 PC에서 재등록하려면 관리자 PowerShell에서 `./deploy/dustbox/install.ps1 -Mode Startup`을 실행한다. 감시 작업은 하나만 활성화한다.

재부팅 없이 예약 작업을 수동으로 시작했다. 기존 Gateway와 Python 릴레이를 각각 종료하자 감시 작업이 비대화형 세션 0에서 두 프로세스를 다시 실행했다. SSH 클라이언트도 세션 0에서 실행됐다. 첫 확인 스크립트는 세션 간 명령줄 일치 조건을 충족하지 못해 시간 초과됐다. 부모 PID와 세션 번호, 감시 로그로 재실행을 확인하고 Dustbox에서 준비 상태를 검증했다. 새 demo 세션에서 23 + 38을 물어 61을 받았다.

기존 llama.cpp 한 개만 세션 1에서 PID 29804로 유지했다. 감시 작업은 llama.cpp를 실행하지 않는다. 재부팅 뒤 채팅은 기존 공유 서버가 별도로 준비돼야 가능하다. Windows와 WSL을 재시작하지 않아 실제 부팅 트리거 작동 시점은 검증하지 않았다.

## 2026-12-31 · Windows Dustbox 자동 복구

[설치 스크립트](deploy/dustbox/install.ps1)와 [감시 스크립트](deploy/dustbox/watch.ps1)는 현재 사용자 권한으로 동작한다. 일반 권한으로 부팅 트리거 등록이 거부되어 로그인 작업을 등록하고 실행 중인 두 프로세스를 인계받았다. PC 재부팅이나 WSL 재시작은 하지 않았다.

| 강제 종료 대상 | 새 프로세스 확인 | 공개 상태 조회 성공 |
|---|---:|---:|
| Gateway | 3.38초 | 7.95초 |
| Python 릴레이 | 1.43초 | 8.15초 |
| SSH 연결 | 13.93초 | 15.18초 |

각 항목은 1회 실측했으며 조회 간격과 네트워크 시간이 포함된다. 상태 캐시 5초가 지난 뒤 새 demo 세션으로 준비 상태를 확인했다. 복구 후 공개 채팅에서 31 + 16의 답으로 47을 받았다. 기존 Windows llama.cpp PID는 시험 내내 29804로 유지됐다.

4초마다 실행 인자를 대조하고 재실행 간격을 최소 15초로 제한한다. Gateway 재실행 시 내부 토큰을 교체한다. 릴레이는 12초 뒤 재접속하며 10초마다 생존 신호를 보낸다. 원격 릴레이는 60초 넘게 신호가 없으면 종료한다. 릴레이 재시작 시 demo 세션이 만료돼 UI가 다시 로그인하며 진행 중이던 질문은 재전송이 필요할 수 있다.

버전 관리에서 제외한 bin/dustbox-host.json에는 호스트별 실행 인자가 있으므로 외부에 공개하지 않는다. bin/dustbox-watch.log와 Get-ScheduledTask로 상태를 확인한다. 이후 위 부팅 작업으로 교체했다. 최초 설치 시 기존 Gateway와 릴레이가 실행 중이어야 한다. 이 작업은 llama.cpp를 기동하지 않는다.

## v0.20.0-beta.8 · Windows 공유 서버의 레이어와 GPU 관찰 (공개 베타)

### 2026-12-30 · 배포 검증

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.8) · [roles.txt](docs/releases/v0.20.0-beta.8/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.8/SHA256SUMS)

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882000) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52767882271)

GitHub와 Gitea에 동일한 커밋 `9f9be65`를 태그했다. Go 테스트와 vet, JavaScript 구문 검사, 네이티브 압축 및 Compose 설정 검사를 통과했다. 추가 모델 서버를 실행하는 워크플로 단계는 건너뛰었다. 기존 Windows 공유 서버의 상태와 Qwen3-8B 모델 목록을 확인했다. WSL은 재시작하지 않았다.

- GHCR의 Linux amd64 이미지 5종에 Cosign으로 서명하고 각각 SPDX 2.3 증명서를 생성했다. CI에서 태그 워크플로 인증서와 OIDC 발급자를 지정해 검증했다.
- 익명으로 매니페스트, 이미지 구성, 서명, 증명서 및 중복을 제외한 레이어 19개(134,456,033바이트)를 내려받았다. 각 다이제스트와 SBOM을 대조하고 레이어의 SHA-256을 검증했다.
- 기존 공개 키로 Windows·Linux 패키지, release.json, SHA256SUMS의 분리 서명 4개를 확인했다. GitHub와 Gitea에서 각각 첨부 파일 17개를 익명으로 다시 내려받아 원본과 바이트 단위로 비교했다.

### 공개 전 로컬 시험

Qwen3-8B Q4_K_M은 반복 레이어 36개를 가진다. 기존 Windows llama.cpp b9354 서버는 RTX 3070에서 Vulkan을 사용했고 CUDA 모듈은 로드하지 않았다. 현재 시작 로그에 레이어 분할 기록이 없어 CPU·GPU별 층수와 출력층은 미확인이다.

2026-12-30 · 기존 Windows 공유 서버 `127.0.0.1:19326`, 문맥 8192, 슬롯 1개. PID와 시작 시각, 모델 경로와 포트를 대조했다. 로그의 `Vulkan0`, CPU·Vulkan 모듈, Windows 프로세스별 GPU 카운터를 확인했다. 전용 GPU 메모리 3,731 MiB, 공유 GPU 메모리 553 MiB를 관측했다. 카드 전체의 여유 VRAM과는 별도 값이다.

| 시험 | 결과 |
|---|---|
| Chrome 스트리밍 | `KIKI OK`, 저장 완료까지 109.972초 |
| 장애 전 실제 추론 | HTTP 200, `KIKI OK`, 30.678초 |
| 시험 중계만 종료 | 준비 해제, HTTP 503, 0.002초 |
| 같은 주소로 중계 복원 | 준비 상태 확인 26ms, 다음 요청 HTTP 200, `KIKI OK`, 1.533초 |
| 유휴 시험 게이트웨이 종료 후 최종 빌드로 재실행 | 상태 API 응답까지 791ms. Chrome에서 추가 추론 없이 저장된 대화 복원 |

중계 시험은 입력 22토큰, 출력 5토큰으로 각 1회 실행했다. 복구 후 입력 21토큰은 캐시에서 재사용했다. 준비 시간과 추론 시간은 별도 측정이며 공유 서버 대기 시간을 통제하지 않았다. 공용 모델 프로세스 장애나 진행 중인 요청의 무중단 복구는 시험하지 않았다.

별도 요청 구간에서 입력 21토큰, 출력 4토큰, 요청 18811ms를 기록했다. 요청 전후 18898.0ms 표본에서 같은 PID의 CPU 누적 실행 시간은 72250.0ms, 3D·Compute GPU 엔진 시간은 1621.83ms 증가했다. 여러 CPU 스레드와 GPU 엔진의 합이며 공용 서버 전체에 해당한다.

Go 전체 패키지 테스트와 vet, JavaScript 구문 검사를 통과했다. 별도 llama.cpp 실행과 WSL 재시작은 없었다.

## v0.20.0-beta.7 · Windows 공유 서버와 CUDA Agent (공개 베타)

### 2026-12-30 · 공개 검증

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.7) · [roles.txt](docs/releases/v0.20.0-beta.7/roles.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.7/SHA256SUMS)

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815588) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52743815342)

GitHub와 Gitea의 태그 커밋은 `9ed7fa4`다. CI에서 Go 테스트와 vet, JavaScript 구문 검사, 네이티브 압축 파일과 두 Compose 구성 검사를 통과했다. 별도 추론 서버를 띄우는 단계는 beta.7에서 건너뛰었다. 공개 작업 중 기존 Windows 서버의 `/health`와 `/v1/models`에서 정상 상태와 Qwen3-8B를 확인했다. 추가 추론이나 WSL 재시작은 하지 않았다.

- GHCR Linux amd64 이미지 5종의 다이제스트에 Cosign으로 서명하고 SPDX 2.3 증명서를 발급했다. CI에서 태그 워크플로의 인증서와 OIDC 발급자를 지정해 두 종류의 서명을 검증했다.
- GHCR에서 인증 정보 없이 매니페스트, 구성, 서명과 증명서를 확인했다. 중복을 제외한 레이어 19개(134,451,137바이트)의 SHA-256을 검증했다. 다섯 증명서의 대상과 SBOM이 배포 자료와 일치했다.
- 기존 공개 키로 Windows·Linux 압축 파일, release.json과 SHA256SUMS의 분리 서명 4개를 검증했다. GitHub·Gitea 첨부 파일을 각각 17개씩 익명으로 내려받아 원본과 바이트 단위로 대조했다.

### 공개 전 로컬 시험

2026-12-30 · Windows WinGet llama.cpp b9354, Qwen3-8B Q4_K_M, 문맥 8192, 슬롯 1개. 기존 `127.0.0.1:19326` 서버와 인증 설정을 유지했다. WSL에서는 이 루프백 주소에 직접 접속되지 않았다. WSL을 재시작하지 않았고 별도 llama-server, RPC 서버나 모델을 실행하지 않았다.

| 시험 | 실측 |
|---|---|
| Rocky-9 루트리스 Podman | 전용 이미지 빌드, 네트워크 none, CUDA Driver API와 nvidia-smi에서 RTX 3070 UUID 일치, 총 8,192 MiB |
| Windows Gateway → 공유 서버 | HTTP 200, `KIKI OK`, 입력 22·출력 5토큰, 17.870초 |
| Chrome 채팅 | 모델과 VRAM 표시, 스트리밍 1건, `KIKI OK`와 대화 저장 완료 |
| 관찰 Agent SIGKILL | Podman 자동 재시작 1회, 새 인스턴스의 첫 기록까지 12.599초 |
| 관찰 Agent 일시정지 | 12초가 지난 표본 제외, HTTP 200, `KIKI OK`, 입력 22·출력 5토큰, 81.534초. 재개 후 상태 갱신 |

요청별 1회 측정이며 공유 서버 대기 시간도 포함한다. 두 번째 요청은 입력 21토큰이 캐시됐고 다른 부하를 통제하지 않았다. 속도 비교에 사용하지 않는다. Go 전체 테스트, vet, JS 구문 검사를 통과했다.

기존 Windows 서버에서는 CPU와 Vulkan 모듈이 확인됐다. CUDA 모듈이나 실제 레이어 분할 수는 확인되지 않았다. 이 시험은 CUDA 분할 추론이나 모델 장애 복구를 입증하지 않는다.

## v0.20.0-beta.6 · Coordinator 모델 자동 복제와 사전 복제 (공개 베타)

### 2026-12-30 · 공식 이미지 배포와 복구 검증

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.6) · [images.txt](docs/releases/v0.20.0-beta.6/images.txt) · [SHA256SUMS](docs/releases/v0.20.0-beta.6/SHA256SUMS)

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52718915615) · [Windows / Linux](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52718914969)

태그 커밋 `458affa`에서 Go 테스트와 vet, JS 구문 검사, Linux·Podman CPU 추론, TLS 가입·인증서 갱신과 RPC 추론을 통과했다. GHCR 이미지 4종을 빈 인증 파일로 내려받았다. 실행 중인 컨테이너의 다이제스트를 CI에서 Cosign으로 검증한 서명 및 증명서와 대조했다. 첨부한 SPDX JSON 4개도 증명서의 내용과 일치했다. Windows·Linux amd64 패키지와 release.json, SHA256SUMS의 서명 4건을 검증했다. GitHub와 Gitea에 한영 노트를 공개하고 각각 첨부 파일 15개를 익명으로 다시 받아 원본과 바이트 단위로 비교했다.

Rocky-9 WSL의 단일 호스트에서 루트리스 Podman 5.8.2로 새 스택 두 개를 배포했다. 기본 구성은 Agent에 Coordinator를 두고 별도 구성은 전용 컨테이너를 사용했다. 두 구성 모두 stories15M(98,357,920바이트)으로 HTTPS `/ask` 요청에 답했고 인증 없는 요청은 401을 반환했다. 대기 노드 사전 복제는 683ms, 같은 SHA-256의 캐시 재확인은 63ms였다.

| 장애 | 준비 | HTTPS 답변 완료 |
|---|---:|---:|
| Agent llama-server SIGKILL | 1.830 s | 2.037 s |
| CPU worker SIGKILL | 9.649 s | 9.875 s |
| Sidecar llama-server SIGKILL | 3.116 s | 3.377 s |
| 주 Agent 중지 → 사전 복제한 대기 노드 | 1.436 s | 1.787 s |

각 1회, 장애 명령부터 상태 조회 대기를 포함해 측정했다. 복구 횟수 증가 또는 대상 노드 전환과 ready 상태를 확인한 후 새 요청의 답변을 측정했다. 진행 중인 요청의 연속성이나 물리 LAN 성능은 측정하지 않았다. WSL은 재시작하지 않았다. GHCR의 Gateway, Coordinator, Agent, Demo는 Linux amd64 CPU 이미지다. RTX 3070 실측에는 별도로 빌드한 CUDA Agent를 사용했다.

### 2026-12-30 · RTX 3070 가용 VRAM과 자동 예약

Rocky-9 WSL 루트리스 Podman에서 기존 컨테이너의 PATH에 WSL 드라이버 도구가 없었다. 호스트 측정 1,288MiB, 컨테이너에서 절대 경로로 조회한 값 1,312MiB, 기존 워커 보고 4,378MiB였다. 수정 후 [측정값 7건](docs/measurements/2026-12-30-rtx3070-vram.csv)에서 독립적으로 조회한 호스트와 워커 값의 절대 차이는 0~158MiB였다. 워커는 5초, Agent는 3초 주기로 측정하므로 동시 표본은 아니다.

- 호스트 1,075MiB, 워커 드라이버 1,064MiB, 런타임 4,627MiB에서 GPU 36층 요청을 HTTP 503으로 거부했다. 잔여 예약은 RAM·VRAM 모두 0이었다.
- 기존 beta.5 유휴 확인 후 잠시 중지했다. 시험 Agent RAM 상한 4,600MiB, GPU 여유 목표 384MiB, 장치당 오버헤드 512MiB, 문맥 1024, `gpu_layers=0`으로 Qwen3-8B Q4_K_M을 배치했다. CPU 단독을 피하려고 RAM 상한을 설정했다. 드라이버 2,661MiB와 런타임 7,098MiB에서 GPU 한도는 2,277MiB였다. CPU 26층에 3,658MiB, CUDA0 10층과 출력층에 2,209MiB를 예약했다.
- llama.cpp b13728에서 적재 16.764초, 첫 요청 2.784초, 입력 22·출력 5토큰, HTTP 200과 `KIKI OK`를 확인했다. 적재 후 호스트 1,007MiB, 워커 1,008MiB, 런타임 4,045MiB였다. DELETE는 204, 양쪽 예약은 0이었다. 각 시나리오는 1회 시험했다.
- 기존 beta.5를 CPU 30층·GPU 6층으로 복원해 동일 응답을 확인했다. WSL은 재시작하지 않았다. 새 빌드에는 stories15M을 실행해 Chrome에서 워커별 측정값과 GPU 한도 893MiB, 예약 194MiB를 확인했다. Go 전체 패키지 테스트·vet, 관련 race 검사와 JS 구문 검사를 통과했다.

선택된 Agent는 GGUF가 없으면 가입 시 인증한 TLS 연결을 통해 Gateway에서 파일을 받는다. 모델 관리 화면에서 대기 노드를 선택해 실행 전에 파일을 복제할 수도 있다. 같은 노드의 워커에는 Agent가 관리하는 루프백 RPC로 직접 연결한다.

### 2026-12-30 · RTX 3070 장애 복구 비교

SIGKILL 명령부터 새 실행이 준비되고 첫 답변이 완료되기까지의 누적 시간(초)이다. 단축률은 답변 완료 기준이다. [실측 CSV](docs/measurements/2026-12-30-qwen3-8b-cuda-recovery.csv)

| 중단 대상 | beta.5 준비 | beta.6 준비 | beta.5 답변 완료 | beta.6 답변 완료 | 단축률 |
|---|---:|---:|---:|---:|---:|
| CUDA 워커 | 39.161 | 16.857 | 41.947 | 19.897 | 52.6% |
| llama-server | 31.640 | 8.028 | 35.010 | 10.758 | 69.3% |

Rocky-9 WSL 한 대에서 두 버전을 별도 루트리스 Podman 환경으로 실행했다. Ryzen 7 5800X, RTX 3070 8GB, llama.cpp b13728-3aac6b710, Qwen3-8B Q4_K_M을 사용했다. CPU 30층, CUDA 6층과 출력층, 문맥 1024, 장치당 여유 메모리 512MiB로 맞췄다. 정상 응답 후 유휴 CUDA 워커를 중단했고, 복구 응답을 확인한 뒤 유휴 llama-server를 별도로 중단했다. 0.5초 간격으로 준비 상태와 복구 횟수 증가를 함께 확인했다. 이후 `Reply only KIKI OK /no_think`를 온도 0, 최대 12토큰으로 비스트리밍 요청을 보냈다. 네 건 모두 입력 22·출력 5토큰, HTTP 200과 `KIKI OK`를 반환했다.

beta.5는 GGUF를 읽기 전용으로 마운트했다. 마운트를 누락한 첫 구성은 기동에 실패해 측정에서 제외했다. beta.6은 실행 전 5,027,783,488바이트를 33.079초에 사전 복제했다. 두 복구 모두 검증한 캐시를 재사용하고 루프백 RPC 두 개를 사용했으며 워밍업을 생략했다. 분할 인자 `30,7`의 GPU 몫에는 출력층이 포함된다. CUDA 워커 복구 도중 지정된 분할에 필요한 자원을 잠시 기다렸다.

beta.6부터 각 조건을 1회씩 측정했다. 호스트 부하와 VRAM 여유는 달랐다. 워커가 보고한 여유 메모리와 호스트 nvidia-smi 관측값에도 차이가 있었다. CSV에는 장애 직전 nvidia-smi 값을 기록했다. 여러 변경을 함께 비교한 결과로 워밍업 생략만의 효과, 진행 중 요청의 무중단 처리, 물리 LAN 전환은 확인하지 않았다. 기존 beta.5는 중지할 때마다 유휴 상태를 확인했고, 동일 분할로 복원해 추론 응답을 검증했다. WSL은 재시작하지 않았다.

### 2026-12-30 · Qwen3-8B 사전 복제 및 CPU 복구

Rocky-9 WSL의 별도 Podman Gateway와 CPU Agent 한 대에서 Qwen3-8B Q4_K_M(5,027,783,488바이트), b13728, 문맥 1024로 측정했다. 실행 중인 모델 없이 사전 복제를 요청했다. 최초 요청은 61.462초, 동일 파일 재요청은 8.770초였다. 원본 해시 계산을 포함한 API 시간이다. Agent 내부 준비는 각각 52.491초와 0.150ms였다. 양쪽 sha256sum 결과는 `d98cdcbd03e17ce47681435b5150e34c1417f50b5c0019dd560e4882c5745785`로 일치했다.

CPU 36층으로 실행해 29.177초에 준비됐고, 첫 요청은 3.491초에 HTTP 200과 `KIKI OK`를 반환했다. 유휴 llama-server를 SIGKILL로 종료한 뒤 같은 Agent에서 준비까지 42초, 다음 답변 완료까지 총 62초였다. 복구 시 Agent 캐시 확인은 4.864ms, 복구 후 추론은 19.684초였다. 입력 22·출력 5토큰, 각 1회이며 복구 시간에는 상태 조회 대기가 포함된다. RAM 부족으로 일시적으로 재예약을 기다렸다. 이 CPU 시험 중에는 기존 GPU 서비스를 유지했다. 이 결과로 GPU 복구 단축이나 물리 노드 간 전환 성능을 판단할 수 없다.

Go 전체 테스트, cmd 및 internal 하위 패키지 vet, 사전 복제·캐시·프로토콜 대상 race 검사, JS 구문 검사, 사전 복제 비인증 HTTP 401을 확인했다.

### stories15M · CPU 장애 전환

Rocky-9 WSL의 단일 물리 호스트에서 루트리스 Podman CPU Agent 2개, llama.cpp b9400, stories15M(98,357,920바이트)으로 검증했다. 두 Agent 모두 Gateway 모델 디렉터리를 마운트하지 않았다. pod-cpu 중지 후 backup으로 Coordinator가 이동해 2초 만에 게스트 HTTPS 답변을 받았다. backup의 llama-server 강제 종료 후 답변까지 3초였다. 각각 1회, 조회 대기 포함이다. backup 최초 복제는 640.7ms, 캐시 재사용 준비는 0.260ms였다. 이 두 수치에는 모델 적재와 생성 시간이 포함되지 않는다. 양쪽 볼륨을 각각 sha256sum으로 검사해 원본과 일치했다. Go 전체 테스트, vet, 대상 패키지 경쟁 조건 검사를 통과했다. 이 stories15M 시험의 범위는 동일 호스트 CPU 복구였다.

## v0.20.0-beta.5 · 워커 노드 Coordinator (로컬 빌드)

Compose 환경에서 가입한 Agent가 llama-server를 실행한다. Gateway는 배정된 레이어 합계가 가장 큰 실행 가능 노드를 선택하고 동률이면 호스트 ID 순으로 정한다. 모델 화면에 coordinator_host를 표시한다. 후보 노드의 /models에 같은 GGUF를 준비해야 하며 Agent가 실행 전 SHA-256을 검증한다.

Rocky-9 WSL 루트리스 Podman, 단일 Ryzen 7 5800X 호스트에서 Qwen3-8B Q4_K_M, 문맥 1024, CUDA RPC 런타임 b13728(3aac6b710)을 사용했다. CPU 30층(4142 MiB 예약), RTX 3070 CUDA0 6층과 출력층(1725 MiB 예약), Coordinator pod-3070으로 실행했다. 입력 22·출력 5토큰, KIKI OK, HTTP 200, 3.228초, 생성 4.09토큰/초였다. GPU 워커는 3초 만에 재시작했다. SIGKILL 후 다음 HTTP 200 응답 완료까지 조회 간격 포함 CUDA 워커 69초, llama-server 263초였다. 각 1회 측정하며 후자의 추론 요청 자체는 87.94초 걸렸다. WSL 접속 시간 초과(0x8007274c)가 간헐적으로 발생했으며 WSL은 재시작하지 않았다. Go 테스트·vet·JS 구문 검사 통과. 별도 물리 호스트 및 LAN 처리량은 검증하지 않았다.

beta.5 컨테이너 3개를 기존 볼륨으로 다시 만들자 모델이 복원됐고 게스트 /ask에서 HTTP 200과 KIKI OK 응답을 받았다. UI 번들에서 Coordinator 호스트 표시 코드도 확인했다.

## v0.20.0-beta.4 · 추론 코디네이터 분리

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.4) · [SHA-256](docs/releases/v0.20.0-beta.4/images.txt)

Rocky-9 WSL 공개 이미지 시험. 익명으로 받은 이미지 4종 모두 서명 다이제스트와 일치했고 첨부 SPDX와 서명된 증명 내용도 대조했다. 새 스택에서 stories15M CPU 6층 및 출력층(194 MiB)을 TLS RPC로 실행했다. 개별 SIGKILL 이후 HTTPS 추론 재성공까지 Coordinator 4초, Agent 6초, Gateway 7초, Demo 4초였다. 각 1회 측정이며 조회 대기 시간을 포함한다. 양쪽 릴리즈에 각각 15개 파일을 첨부했다. Windows·Linux 배포 파일 서명은 OpenSSL로 검증했다. WSL은 재시작하지 않았다.

[Cosign + SPDX](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989687) · [Linux + Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52434989556)

### 이전 로컬 빌드 시험

컨테이너 Gateway는 GPU와 llama.cpp 없이 동작한다. 별도 Coordinator가 llama-server를 관리하고 모든 모델 레이어와 출력층은 RPC 워커가 담당한다. 네이티브 모드에서는 기존 로컬 런타임도 지원한다.

Rocky-9 WSL 루트리스 Podman 4개 컨테이너에서 stories15M의 6층과 출력층을 별도 CPU 워커에 배치하고 194 MiB를 예약했다. 워커 0개에서 POST 1회 후 4초 뒤 Agent를 시작하자 10.218초에 200을 받았다. 게스트 HTTPS 추론도 200이었다. SIGKILL부터 추론 재성공까지 조회 간격 포함 Coordinator 5초, Agent 9초, Gateway 6초였다. 양쪽 UI 루트 200, Go 테스트·소켓 왕복·vet 통과. Quadlet 모의 실행으로 유닛 9개를 생성했다. WSL 재시작이나 별도 물리 호스트·GPU 시험은 하지 않았다.

## v0.20.0-beta.3 · 컨테이너 공개

[GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.3)

Gateway·Agent·Demo linux/amd64 이미지를 공개했다. 익명 Podman pull로 세 이미지의 서명 대상 다이제스트를 대조하고 별도 신규 환경에서 HTTPS 추론에 성공했다. Syft SPDX 목록은 각각 117·119·3개 항목이다. 양쪽 릴리즈에 바이너리 서명·SBOM·검증 기록을 포함해 14개씩 첨부했다.

[Docker Compose / Cosign](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429490456) · [Linux / Podman](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52429052773)

Rocky-9 WSL 루트리스 Podman 5.8.2 및 podman-compose 1.5.0에서 이미지 3종을 빌드했다. stories15M CPU 6층, 194 MiB를 예약하고 TLS RPC로 추론했다. Agent 및 Gateway를 각각 SIGKILL로 종료한 뒤 게스트 HTTPS 추론 200을 각각 8초, 5초에 재확인했다. 측정에는 조회 간격이 포함된다. 별도 포트의 신규 설치에서 모델 생성 시 일시적 503이 재현됐으며 자동 재시도로 추론에 성공했다. Linux Go 전체 시험 통과, Quadlet dry-run 6개 유닛 생성. WSL 재시작 없음.

## 2026-12-29 · P0 부하 및 게스트 격리 시험 (개발 빌드)

Windows Ryzen 7 5800X. 신규 로컬 ZIP은 기본 제한 90초 안에 입력 32·출력 8토큰 추론에 성공했다. 공개 beta.2 바이너리는 그대로다. 기본 시험은 동시 6건으로 40/40 성공했다. 두 부하 시험을 동시에 시작하고 처음 45초간 CPU 부하 프로세스 12개를 실행했다. 요청당 최대 16토큰이며 전체 시간에는 부하 종료 후 남은 요청도 포함한다.

| CPU 모델 | 동시성 | HTTP 200 | 전체 시간 | 중앙값 / p95 | 워커 조회 |
|---|---:|---:|---:|---:|---:|
| Qwen3-8B Q4_K_M, TLS | 2 | 6/6 | 57.90초 | 18.66 / 23.93초 | 114 |
| stories15M | 8 | 600/600 | 70.87초 | 0.44 / 3.04초 | 140 |

게이트웨이 직접 호출에서 503, 워커 인스턴스 변경, 조회 실패 모두 0건이었다. 별도 게스트 시험에서 동시 6건 중 2건은 200, 4건은 429였다. 관리 및 원본 추론 경로는 404였다. HTTPS에서 토큰 누락과 오입력은 401, 정상 인증 후 모델 변경 시도는 400이었다. Go 전체 시험을 통과했다. 외부망 및 GPU 적재는 시험하지 않았다.

## v0.20.0-beta.2 · 공개 베타와 로컬 데모

- [GitHub](https://github.com/tangt64/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.2) · [Gitea](https://git.vlab.dustbox.kr/terminal-lab/kiki-llm-gatewayd/releases/tag/v0.20.0-beta.2) · [CI](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52307227176). Linux 및 Podman 설치 시험 통과. Linux TLS 추론에서 인증서 자동 갱신 전후 각각 8토큰을 생성했다.
- Windows 로컬 데모(25882)에 CPU와 RTX 3070 Vulkan 워커를 TLS로 연결했다. Qwen3-8B Q4_K_M은 입력 23토큰에 `KIKI OK.`(6토큰)로 응답했다. VRAM 여유가 적어 36층 모두 CPU에 배치했다. GPU 및 LAN 성능은 측정하지 않았다.
- 부하가 높을 때 초기 실행 제한 90초와 짧은 워커 만료 시간으로 실패했다. 모델 크기에 따라 시작 제한 시간을 늘렸고 데모에는 CPU 2스레드와 워커 만료 시간 60초를 적용했다. 상태 수집은 여전히 지연될 수 있다.
- 두 저장소에서 익명으로 받은 파일 각 10개의 SHA-256이 모두 원본과 일치했다. Windows ZIP 첫 추론 시험은 클라이언트 제한 시간 90초를 넘겼다. 제한만 늘리면 HTTP 503이 발생했다. CPU 2스레드 정책을 사전 설정한 별도 설치에서는 기본 90초 이내에 32토큰 입력과 8토큰 출력을 확인했다.

## beta.2 · 자동 인증서 검증

Windows에서 `python scripts/test_secure_rpc.py bin/beta2 bin/beta-ci.gguf --ui --auto` 통과. 에이전트에 접속 주소, 호스트, CA 파일, 저장 경로를 따로 지정하지 않았다. 수명 60초로 시험했고 42초 후 서버 인증서 만료가 12:57:52 UTC에서 12:58:34 UTC로 바뀌었다. 서버 지문은 변경되고 CA 지문은 유지됐다. stories15M 6층 CPU RPC 추론은 갱신 전 32→8, 갱신 후 33→8토큰이었다. Chrome에서 자동 발급, 만료일, 갱신 예정, 아이콘 로드, 발급 및 폐기를 확인했다. 임시 브라우저에는 검증된 서버 키만 지정했다. 기존 수동 PEM 경로도 Chrome 및 32→8토큰 추론을 통과했다. Go 테스트와 vet 통과. 별도 장치 간 시험은 남아 있다.

## v0.20.0-beta.2 · 로컬 검증

Windows 단일 PC에서 임시 인증서와 llama.cpp b9400으로 `scripts/test_secure_rpc.py bin/beta2 bin/beta-ci.gguf --ui` 실행. stories15M.gguf 6층을 beta2-cpu에 배치하고 TLS 1.3 터널 1개가 활성인 상태에서 입력 32·출력 8토큰을 확인했다. 모델 종료 전 폐기 후 노드와 워커 목록에서 제거됐다. Chrome에서 TLS 표시, 일회용 토큰 발급·폐기와 토큰 지우기를 확인했다. Go 전체 테스트, vet 및 JS 구문 검사 통과. 만료·재사용·HTTP·타 호스트 요청 거부와 저장소 재개방 후 폐기 유지도 검사했다. Windows ZIP과 Linux amd64 TAR.GZ를 빌드하고 체크섬을 대조했다. Windows ZIP 신규 설치 후 기존 HTTP 로컬 실행도 입력 32·출력 8토큰으로 통과했다. Linux 실행·별도 물리 호스트·GPU·Podman은 이번에 시험하지 않았다.

## 2026-12-28 · 베타 P0 검증 완료

[GitHub Actions #52228412789](https://github.com/tangt64/kiki-llm-gatewayd/actions/runs/52228412789) (d2888a8)에서 Go 테스트·vet, JS 검사, 양 플랫폼 패키징 및 Ubuntu 24.04와 네트워크를 끈 Podman python:3.12-trixie 컨테이너의 신규 설치·CPU 추론 통과. 같은 CI Windows ZIP도 로컬에서 통과했다. 세 환경 모두 UI 버전, 익명 관리 요청 401, 워커 등록, stories15M.gguf 입력 32·출력 8토큰(b9400-c8914ad4f), 모델 해제를 확인했다. Rocky-9 WSL은 접속 시간 초과로 재시작하지 않았다. GPU 및 호스트 재부팅은 이번 시험 범위에서 제외했다.

## v0.20.0-beta.1 · 로컬 베타 검증

`go test -count=1 ./...`, `go vet ./...`, Web UI의 `node --check` 통과. `scripts/smoke_beta.py`로 Windows ZIP을 새 위치에 풀고 b9400 자동 다운로드, 익명 관리 요청 401, CPU 워커 등록과 UI 버전을 확인했다. stories15M.gguf 추론은 입력 32·출력 8토큰(`b9400-c8914ad4f`)으로 완료하고 모델을 해제했다.

두 패키지와 release.json의 SHA-256을 대조했다. Linux 실행 파일 4개는 x86-64 ELF 및 실행 권한을 확인했다. Rocky-9 WSL 접속 시간 초과(`0x8007274c`)로 Linux·Podman 실행은 미검증이다. WSL 재시작, 원격 CI 실행, 공개 배포는 하지 않았다.

## 비공개 모델 인증 및 다운로드 재개

- 게이트웨이 실행 환경의 `HF_TOKEN`(또는 `HUGGING_FACE_HUB_TOKEN`)을 사용해 HTTPS Hugging Face 모델 다운로드에 읽기 토큰을 전달한다. CDN 리디렉션에는 토큰을 보내지 않고 오프라인 llama-server 자식 환경에서도 제거했다.
- 중단된 다운로드의 파일과 예상 크기·해시를 별도 디렉터리에 보존한다. 새 요청에서 서버의 HTTP Range 응답을 검증하고 전체 파일 해시가 일치할 때만 최종 캐시로 확정한다. 부분 파일 용량은 전체 예상 크기로 예약하며 재시작 복원, 삭제 및 명시적 LRU 정리와 연동한다.

| 검증 | 결과 |
|---|---|
| 토큰이 필요한 모의 Hugging Face HTTP 흐름, CDN 토큰 제거, 권한 거부 | 통과 |
| 실제 Windows HTTP 다운로드 단절, 9바이트 남긴 후 게이트웨이 재시작 및 Range 재개 | 통과 |
| 공개 Stories15M 전체 파일 | 19,077,344바이트, 최종 빌드 최초 다운로드 4.05초 |
| 실제 Hugging Face Range 재개 | 1,048,576바이트부터 이어받기 |
| 원본 전체 SHA-256 일치 및 실제 CPU RPC 추론 | 통과 |
| 중단된 Range의 잘못된 Content-Range 거부, Range 미지원 시 전체 재다운로드 | 통과 |
| 재개 데이터 최종 해시 불일치 시 부분 파일 및 예약 제거 | 통과 |
| 재개된 모델의 장애 복구 중 pin 유지, 정상 종료 후 삭제 | 통과 |
| Go race 테스트, vet 및 Windows 빌드 | 통과 |

실제 비공개 저장소용 토큰은 현재 실행 환경에 설정되어 있지 않아 실서비스의 비공개 접근 권한은 아직 확인하지 못했다. 인증 로직은 모의 보호 저장소와 실제 HTTP 리디렉션 시험으로 검증했다. 공개 모델의 Range 재개는 로컬 HTTP 미러에서 첫 1 MiB를 받은 뒤 실제 Hugging Face CDN으로 요청했다. [Hugging Face 읽기 토큰 문서](https://huggingface.co/docs/hub/security-tokens)

[Windows 로컬 재개 결과](docs/measurements/model-resume-local-20261219-120940.json) · [공개 모델 실제 재개 결과](docs/measurements/model-resume-public-20261219-121129.json) · [최종 빌드 통합 재검증](docs/measurements/model-resume-final-20261219-121331.json) · [재현 스크립트](scripts/test_model_cache.py)

## LLM 모델 다운로드 및 디스크 캐시

- 실제 이기종 GPU 시험은 후순위로 유지한다. Go 게이트웨이에 관리용 다운로드, 조회, 해시 재검증, 삭제 및 LRU 정리 API를 추가했다. 다운로드 전에는 예상 파일 크기만큼 디스크 예산을 예약하고 임시 파일의 길이와 SHA-256, GGUF magic이 일치했을 때만 캐시에 확정한다.
- 캐시는 실행 모델 및 장애 복구 대기 동안 파일을 pin하고 모델 세션 종료 이후 해제한다. 메타데이터는 디스크에 저장하며 캐시 디렉터리 단독 사용 잠금으로 중복 게이트웨이의 정리를 막는다.
- 공개 다운로드는 기본 HTTPS Hugging Face 배포 도메인으로 제한한다. 예상 SHA-256 및 크기는 관리 요청에 직접 지정한다.

| Windows 실제 통합 시험 | 결과 |
|---|---|
| 로컬 HTTP 다운로드, 권한, 해시 불일치 및 용량 초과 | 통과 |
| 재검증, LRU 정리, 캐시 잠금 및 재시작 복원 | 통과 |
| 공개 stories15M GGUF 다운로드 | 19,077,344바이트, 3.03초 |
| 배포처 SHA-256 대조 | 일치 |
| 다운로드된 모델 실제 CPU RPC 추론 | 통과 |
| 실행 중 삭제 및 정리 거부 | 통과 |
| 워커 중단 및 복구 대기 중 pin 유지, 재연결 후 추론 | 통과 |
| 모델 종료 후 pin 해제 및 캐시 삭제 | 통과 |
| Go race 테스트, vet 및 Windows 빌드 | 통과 |

공개 모델 다운로드 시험은 [ggml-org/tiny-llamas 배포 파일](https://huggingface.co/ggml-org/tiny-llamas/blob/main/stories15M-q4_0.gguf)을 사용했다. 최초 샌드박스 외부 요청은 실패했으나 외부 네트워크 접근 승인 후 검증에 성공했다. 파일은 시험용 임시 캐시에서 삭제했다.

[실측 결과 JSON](docs/measurements/model-cache-recovery-20261218-200848.json) · [재현 스크립트](scripts/test_model_cache.py)

## 장애 복구 가속 및 스트리밍 중 워커 강제 종료

- 워커 heartbeat 기본 간격을 5초에서 2초, 만료 기준을 30초에서 8초로 줄였다. 감독 루프는 250ms 간격으로 손실을 확인하고 예약 공간이 부족할 때 1초 간격으로 재시도한다.
- 워커 정상 종료 또는 RPC 자식 종료 시 인스턴스 ID가 포함된 종료 알림을 보낸다. llama-server가 먼저 종료되면 기존 RPC 주소에 최대 500ms TCP 연결 검사를 수행해 응답하지 않는 동일 인스턴스를 후보에서 제거한다. 이전 워커의 오래된 알림이 새 인스턴스를 제거하지 않는지 테스트했다.

| 복구 측정 (Qwen3-8B, 동일 PC CPU RPC) | 이전 | 개선 후 |
|---|---:|---:|
| 유휴 상태 워커 A→B 전환 | 60.65초 | 16.45초 |
| 자원 부족 대기 후 A 재연결부터 ready | 53.20초 | 14.09초 |
| 스트리밍 중 RPC 자식 강제 종료 후 B 전환 | 미측정 | 13.50초 |
| 스트리밍 중 워커 중단 후 기존 스트림 종료 | 미측정 | 0.45초 |

유휴 상태 전환은 기존 단일 측정 대비 약 72.9% 단축됐다. 실행 시점의 시스템 부하는 통제하지 않았으므로 개선 정도는 관측값이다.

스트리밍 시험에서는 실제 Qwen3-8B가 텍스트 조각 3개를 반환한 뒤 RPC 자식 프로세스를 강제 종료했다. 기존 스트림은 0.45초 후 EOF로 종료됐고 `[DONE]` 및 완료 사유를 수신하지 않았다. 복구 중 새 요청은 HTTP 503을 반환했다. B에서 새 산술 요청의 정답 42를 확인했고, B 중단 및 A 재연결 시에도 자동 실행됐다(12.03초). 두 시험 모두 2회 복구, 3회 복구 시도, 최종 예약 0개와 모델 포트 종료를 확인했다.

Go race 테스트 및 vet 통과. 측정은 같은 Windows PC의 실제 CPU RPC 프로세스 두 개에서 진행했다. 별도 호스트나 GPU의 장애 복구는 아직 실측하지 않았다.

- [유휴 상태 비교 원본](docs/measurements/model-fast-recovery-20261218-174340.json)
- [스트리밍 장애 원본](docs/measurements/model-stream-recovery-20261218-174238.json)
- [재현 스크립트](scripts/test_model_recovery.py)에서 `--stream-fault`를 사용하면 스트리밍 도중 RPC 자식을 종료한다.

## 워커 장애 자동 재배치 및 재실행

- 관리 모델의 실행 세션과 이전 프로세스·예약을 분리했다. 워커 이탈 또는 모델 서버 종료 시 요청을 차단하고 프로세스 종료 확인 후 기존 예약을 해제한다. 동일한 모델 설정으로 최신 장치 목록을 사용해 다시 예약 및 실행하고, 용량이 없으면 5초 간격으로 재시도한다.
- 첫 실제 복구 시험에서는 모델 적재 중 CPU RPC 메모리 탐색 지연으로 정상 워커가 잘못 만료됐다. 상태 보고와 메모리 조회를 별도로 진행하도록 고쳤고 Windows/Linux CPU RAM은 운영체제에서 직접 조회한다. 오래된 메모리 표본은 신규 예약에서만 제외한다.

| 실제 장애 복구 시험 | 결과 |
|---|---|
| Qwen3-8B 초기 실행 (워커 A) | 정답 42 |
| 워커 A 강제 중지 후 B로 자동 전환 | 준비 완료까지 60.65초, 정답 42 |
| 워커 B 중지, 가용 워커 없음 | waiting 상태, HTTP 503, 예약 0개 |
| 워커 A 재연결 후 자동 실행 | 재연결 시작부터 준비까지 53.20초, 정답 42 |
| 누적 복구 / 시도 | 2회 성공 / 3회 시도 |
| 최종 모델 종료 | 예약 0개, 모델 포트 닫힘 |

두 워커는 동일한 Windows PC의 독립 CPU RPC 프로세스다. 당시 진행 중 스트림의 장애는 미시험이었으며 최신 결과는 위에 기록했다. 실제 서로 다른 호스트 및 GPU 간 전환은 아직 수행하지 않았다. Go race 및 vet, 예약·오래된 표본·복구 대기 중 취소 단위 테스트는 통과했다.

[실측 JSON](docs/measurements/model-recovery-20261218-164822.json) · [복구 통합 시험 스크립트](scripts/test_model_recovery.py)

## GGUF 자동 메모리 추정 및 관리형 모델 실행

- GGUF tensor offset과 정렬된 데이터 크기를 읽어 레이어별 가중치 및 단일 요청 FP16 KV 용량을 계산하는 Go 패키지 `internal/gguf`를 구현했다. GGUF v2/v3 단일 파일 llama, qwen2, qwen3 지원으로 시작한다. 다른 아키텍처 및 분할 GGUF는 명시적으로 거부한다.
- 관리형 모델 시작·종료 API를 추가했다. 모델 시작 시 자동 예약하고 준비 확인 후 추론을 허용하며, 시작 실패·종료·워커 만료에는 프로세스 종료 확인 후 예약을 해제한다.
- 실제 Windows 환경에서 Qwen3-8B Q4_K_M의 메타데이터를 분석하고 CPU RPC 워커로 실행했다.

| 실측 또는 추정 항목 | 결과 |
|---|---:|
| GGUF 반복 레이어 수 | 36 |
| 레이어별 가중치 추정 | 104–117 MiB |
| FP16 KV (4,096 context, 레이어당) | 16 MiB |
| 보수적 레이어 예약량 | 133 MiB |
| 출력층 추정 | 487 MiB |
| 호스트 가중치 추정 | 334 MiB |
| 장치 여유분 | 512 MiB |
| 전체 RPC 예약량 | 5,787 MiB |

| 통합 테스트 | 판정 |
|---|---|
| 모델 시작, 준비 상태, 실제 SSE 정답 42 | 통과 |
| 잘못된 파일 경로, CPU 미허용 및 중복 모델 시작 거부 | 통과 |
| 잘못된 엔진 실행 파일로 시작 실패 후 예약 회수 | 통과 |
| 모델 종료 후 포트 닫힘 및 예약 해제 | 통과 |
| 새 모델 시작 후 워커 중지·만료 및 자동 해제 | 통과 |
| GGUF 구조/잘린 파일 단위 테스트, Go race 및 vet | 통과 |

메모리 수치는 GGUF와 KV 설정을 기반으로 한 예약 추정이며 실제 메모리 피크를 직접 측정한 값은 아니다. 모델 프로세스는 하나씩 관리한다. 실제 이기종 GPU 장비 시험은 후속 과제다.

## 자동 분할 스케줄러 및 자원 예약

- 가용 메모리와 레이어별 추정량, 출력층, 장치별 여유량을 기반으로 참여 워커와 레이어 비율을 자동 결정한다. 그룹 예약은 원자적으로 처리하고 동일 그룹의 재요청을 멱등하게 처리한다.
- Windows CPU RPC 워커에서 가용 RAM 27,980 MiB를 확인하고 Qwen3-8B의 36개 반복 레이어 및 출력층을 6,052 MiB 예산으로 예약했다. 예약에서 생성한 인수로 실제 llama-server를 실행하고 게이트웨이 스트리밍 응답으로 17+25의 정답 42를 받았다. 중복 예약은 HTTP 503으로 거부했고 모델 종료 후 해제 및 새 예약에 성공했다. RPC 포트 닫힘도 확인했다.
- Go race 테스트와 vet를 통과했다. 가상 두 장치의 분할, 동시 예약, 동일 엔드포인트 및 장치 별칭, CPU 허용 여부, 미확인 RAM, 워커 재시작 및 만료를 검증했다.
- 당시 남은 작업은 GGUF 자동 메모리 추정, 실제 서로 다른 GPU 분할, llama-server 자동 실행·중지 및 예약 상태와 추론 요청의 연동이었다. 현재 구현 상태는 위 기록에 반영했다.

## 2026-12-18 · Go 게이트웨이 및 워커 초기 구현

사용자 결정에 따라 GPU 성능 비교를 뒤로 미루고 P3 구현을 시작했다.

- `cmd/kiki-gatewayd`와 `cmd/kiki-worker`, 공유 등록부 `internal/control`을 추가했다.
- WSL Rocky-9의 Go 1.25.9로 컴파일했고 Windows amd64 실행 파일 두 개를 `bin/`에 생성했다.
- Windows 루프백에서 실제 CPU RPC 워커의 등록 및 종료 후 RPC 포트 닫힘을 확인했다. 모의 OpenAI 호환 upstream으로 모델 목록과 SSE 전달도 성공했다.
- 실제 Qwen3-8B Q4_K_M을 CPU RPC 워커에서 실행하고 게이트웨이 경유 SSE 응답으로 17+25의 정답 42를 확인했다. 종료 후 RPC 포트도 닫혔다.
- Go race 테스트 및 vet 통과. 다음 구현은 자동 모델 배치와 자원 예약·해제다. 현재는 운영자가 지정한 llama-server로 요청을 전달한다.

**2026-12-17 기준** · P0-2 로컬 CPU 추론, CPU 워커와 RTX 3070 일부 활용 시험 완료. 제온 서버와 두 물리 호스트 간 분할 추론은 미측정이다.

## 목표 변경 이력

| 시점 | 판단과 근거 |
|---|---|
| 1차 조사 | 여러 PC를 한 API로 연결하고 요청마다 한 워커를 선택하는 방식을 먼저 검토했다. LocalAI, GPUStack, Olla 등의 모델 배치와 라우팅 기능을 비교했다. |
| 목표 확정 | 사용자가 여러 장치의 서로 다른 GPU 메모리를 함께 사용해 대형 모델 **하나**를 실행하는 것으로 목표를 구체화했다. 같은 모델의 복제본에 요청을 나눠 보내는 방식은 용량 문제를 해결하지 못하므로 후순위로 옮겼다. |
| 2차 조사 | 단일 모델의 레이어 분할을 첫 검증 대상으로 정했다. 주 호스트와 원격 GPU 사이의 통신, 이기종 실행 사례, 장치별 메모리 한도와 장애 시 재적재 조건을 검토했다. |

## 확인한 내용

- **업스트림 동작** — [llama.cpp v1.2.0](https://github.com/ggml-org/llama.cpp/releases/tag/v1.2.0)을 문서의 기준 버전으로 정했다. [RPC 장치 등록](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/common/arg.cpp#L1194-L1213), [레이어 할당](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/src/llama-model.cpp#L1920-L1979), [KV 캐시 할당](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/src/llama-kv-cache.cpp)을 소스에서 확인했다.
- **공개 실험** — [Ollama Cluster](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx)의 NVIDIA·Apple 및 NVIDIA·AMD 사례, [Netferencer](https://github.com/mpesce/netferencer)의 Windows PC 3대 사례를 검토했다. 이 수치는 각 프로젝트가 보고한 결과다.
- **용량 검토** — Qwen3 14B와 32B의 가중치 파일 크기와 모델 설정에서 FP16 KV 캐시를 계산했다. [산식과 가정](docs/feasibility.ko.md)을 기록했다.
- **설계** — 분할 실행 중에는 참여 GPU를 한 그룹으로 관리하고, 구성 변경 시 모델을 다시 적재하도록 설계했다. [실험 절차](ARCHITECTURE.md)와 [판정 기준](TODO.md)을 작성했다.

## P0-1 · 장비 기록표

로컬 PC A를 주 호스트로 정했다. 서버 B는 사용자 설명에 따르면 GPU가 없으며 현재 접속 대상이 없어 조사에서 제외했다. ‘제온 2세대’라는 정보만으로 CPU 모델, 명령어 지원 범위, 코어 수를 추정하지 않았다.

| 기록 항목 | PC A · 로컬 실측 | 서버 B · 사용자 제공 정보 |
|---|---|---|
| 운영체제 | Windows 11 Pro x64, 빌드 26300 | 미확인 |
| CPU | AMD Ryzen 7 5800X, 8코어 16스레드 | 구형 Intel Xeon, 정확한 모델 미확인 |
| 시스템 RAM | OS 인식 127.91 GiB, 조회 시 가용 40.32 GiB | 미확인 |
| GPU | NVIDIA GeForce RTX 3070 한 장, 인덱스 0, 전용 8,192 MiB | 없음 |
| 드라이버와 백엔드 | NVIDIA 621.40, CUDA 연산 능력 8.6, Vulkan 1.4.357 | 미확인 |
| 추론 장치 | 설치된 llama.cpp에서 `Vulkan0` 확인. 이 빌드의 장치 목록에 `CUDA0`은 없음 | 향후 CPU 워커 후보 |
| 여유 디스크 | C 74.0 GiB, D 100.2 GiB, 프로젝트가 있는 E 24.0 GiB | 미확인 |
| 네트워크 | Wi-Fi 연결 속도 2.4 Gbit/s. Realtek 2.5GbE 유선 포트 미연결 | 상대 호스트가 없어 왕복 지연과 양방향 전송률 미측정 |

네트워크 어댑터의 연결 속도는 두 호스트 간 실효 대역폭과 다르다. 서버의 RAM도 GPU 메모리 합계에 넣지 않는다.

### GPU 사용 중 측정

2026-12-17에 기존 작업을 유지한 채 `nvidia-smi`로 두 차례 측정했다. 각 구간에서 약 2초 간격으로 10개씩 총 20개 표본을 수집했다. 아래 시간은 한국 표준시다. [원본 측정값](docs/measurements/2026-12-17-gpu-a.csv)

| 측정 구간 | GPU 사용률 | 사용 VRAM | 가용 VRAM | 가용 VRAM 중앙값 |
|---|---:|---:|---:|---:|
| 12:12:33–12:12:52 | 97–100% | 6,560–6,725 MiB | 1,294–1,459 MiB | 1,422 MiB |
| 12:16:31–12:16:50 | 96–100% | 6,524–6,608 MiB | 1,411–1,495 MiB | 1,488 MiB |

별도로 실행한 `llama-server --list-devices`는 Vulkan 가용량을 처음에 847–946 MiB로 보고했다. 두 번째 측정 직전 한 번은 7,038 MiB로 표시됐지만 두 번째 구간의 시작과 끝에서는 각각 307 MiB, 309 MiB였다. 일시적인 최댓값으로는 안정적인 적재 용량을 판단할 수 없다. **유휴 시 가용량과 추론 예산은 아직 미확정이다.** 기존 작업 종료 후 같은 방법으로 다시 측정하고, 실행 직전 엔진의 가용량과 사용자 작업용 여유분을 확인한다.

PowerShell에서 재측정할 때는 다음 명령을 사용한다. 모델을 적재하거나 기존 프로세스를 중지하지 않는다.

```powershell
1..10 | ForEach-Object {
    nvidia-smi.exe --query-gpu=timestamp,index,memory.total,memory.used,memory.free,utilization.gpu --format=csv,noheader,nounits
    if ($_ -lt 10) { Start-Sleep -Seconds 2 }
}
llama-server.exe --list-devices
```

### 로컬 RPC 연결 시험

설치된 [llama.cpp b9354](https://github.com/ggml-org/llama.cpp/releases/tag/b9354) 커밋 `9777256c3`에서 `rpc-server.exe`를 CPU 전용, 1스레드, 루프백 전용 임시 포트로 실행했다. `llama-server.exe --rpc ... --list-devices`에서 두 장치가 함께 표시됐다.

| 장치 | 실제 자원 | 연결 결과 |
|---|---|---|
| `Vulkan0` | 로컬 RTX 3070 | 확인 |
| `RPC0` | 같은 PC의 Ryzen 7 5800X와 시스템 RAM | TCP, RPC v4.0.0 연결 확인 |

장치 확인 직후 워커가 종료되고 포트가 닫힌 것을 확인했다. 이 단계에서는 장치만 열거했다. 실제 모델 적재와 응답은 아래 P0-2에서 별도로 확인했다.

### 실험에 사용한 모델

로컬 Hugging Face 캐시에서 [Qwen3-8B-Q4_K_M.gguf](https://huggingface.co/Qwen/Qwen3-8B-GGUF/blob/main/Qwen3-8B-Q4_K_M.gguf)를 확인했다. 크기 5,027,783,488바이트와 SHA-256이 배포처와 일치했다.

```text
d98cdcbd03e17ce47681435b5150e34c1417f50b5c0019dd560e4882c5745785
```

[모델 설정](https://huggingface.co/Qwen/Qwen3-8B/raw/main/config.json)의 36개 레이어, KV 헤드 8개, 헤드 차원 128을 적용하면 4,096토큰 단일 요청의 FP16 KV는 576 MiB다. [계산식](docs/feasibility.ko.md)에 따른 파일과 KV의 합은 약 5.24 GiB이며 연산 버퍼 등은 별도다. 측정 당시에는 전체 GPU 적재 여유가 부족했다.

## P0-2 · 로컬 추론 결과

- [추가 레이어 배치 비교](docs/local-cpu.ko.md#추가-측정--gpu-반복-레이어-03개)에서 CPU 단독과 GPU 1·2·3레이어 배치를 각 입력별 두 번씩 확인했다. 기존 작업 부하가 있는 조건에서 CPU 단독의 생성 속도 중앙값이 가장 높았다.

- CPU 8스레드로 실행한 [합성 벤치마크](docs/measurements/2026-12-17-llama-bench-cpu.json)에서 프롬프트 처리 평균 39.48토큰/초, 생성 평균 5.06토큰/초를 기록했다.
- [스트리밍 시험](docs/local-cpu.ko.md)에서 CPU 단독, 반복 레이어 1개 또는 36개를 CPU 워커에 맡기는 구성, 로컬 CPU 또는 CPU 워커를 Vulkan과 조합한 구성까지 다섯 가지로 응답을 확인했다. Vulkan 분할 시 KV는 CPU 560 MiB와 RTX 3070 16 MiB로 나뉘었다.
- GPU 전체 적재와 두 PC의 분산 성능은 검증하지 않았다. 설치된 엔진은 CPU 워커도 GPU 오프로딩 개수에 포함하므로 실제 워커의 장치 정보와 버퍼 로그를 함께 확인한다.

## 아직 확인하지 않은 내용

| 항목 | 상태 | 다음에 남길 증거 |
|---|---|---|
| 유휴 상태의 추론 예산 | 사용 중 측정만 완료 | 유휴 시 VRAM과 실행 직전 Vulkan 가용량 |
| GPU 전체 적재 | VRAM 부족으로 미실행 | GPU가 한가할 때 Vulkan 전체 적재 및 속도 비교 |
| 서버의 CPU·RAM과 연결 환경 | 실측 보류 | 접속 가능한 장비 확보 후 OS, CPU, RAM, 왕복 지연과 양방향 전송률 |
| 두 PC의 이기종 추론 | 미실행 | 동일 실행의 레이어별 로그, 워커별 GPU 사용량과 응답 |
| 한 장의 용량을 초과한 모델 | 미실행 | 단독 실행 결과, 분할 시 전체 반복 레이어와 출력층의 배치 |
| 장비 간 성능과 비용 | 단일 PC의 첫 토큰 지연과 속도만 측정 | 별도 장비의 속도, 최대 메모리, 소비 전력량 |
| 게이트웨이와 워커 | 미구현 | 실험 통과 후 구현할 프로세스·API 및 복구 테스트 |

## P1 실험 비교표

각 행에서 같은 모델을 비교할 때는 파일 해시, 문맥 길이, KV 자료형, 입력을 고정한다. 세 번째 GPU를 추가하면 그 장치의 단독 결과와 세 대의 분할 결과도 추가한다.

| 실험 | 확인할 내용 | 결과 | 로그 |
|---|---|---|---|
| 작은 모델 · A 단독 / B 단독 | 각 GPU에서 정상 응답 | 미실행 | — |
| 작은 모델 · A+B | 한 요청에 양쪽 GPU 참여 | 미실행 | — |
| 목표 모델 · A 단독 | 전체 GPU 적재 여부와 실패 원인 | 미실행 | — |
| 목표 모델 · B 단독 | 전체 GPU 적재 여부와 실패 원인 | 미실행 | — |
| 목표 모델 · A+B | 반복 레이어·출력층의 GPU 배치, KV 위치, 응답 완료 | 미실행 | — |

## 실험 결과 기록 양식

실험마다 아래 내용을 복사하고 원본 로그의 위치를 적는다. 원격 GPU가 하나라도 CPU로 대체되면 결과에 표시한다. 시험용 입력만 사용하고 IP, 토큰, 개인 대화는 공개 로그에서 제거한다.

```text
실험 ID / 날짜 / 판정 (성공·부분 성공·실패)
주 호스트 및 워커별 OS, GPU, 드라이버, 백엔드, 시작 전 가용 GiB
llama.cpp 커밋, RPC 버전, GGUF 파일명과 SHA-256
장치 순서, 분할 비율, 문맥 길이, 동시 요청 수, KV 자료형
장치별 실제 레이어 범위, 모델·KV·연산 버퍼, 최대 VRAM과 RAM
네트워크 왕복 지연, 실효 대역폭, 콜드·웜 적재 시간
입력·출력 토큰 수, 첫 토큰 지연, 생성 토큰/초, 총 Wh, 반복 횟수
단독 실행 및 RAM 병용 결과, 오류와 재현 조건, 로그 경로
```


## Web UI 구현 및 통합 시험

- Go 게이트웨이에 HTML/CSS/JavaScript를 내장하고 관리용 Bearer 토큰 연결, 2초 상태 폴링, GPU/CPU 워커·메모리·레이어 예약 및 장애 복구 상태를 구현했다.
- GGUF 다운로드·재개 설정, SHA-256 검증, 캐시 삭제·정리, 모델 실행·종료를 기존 관리 API와 연결했다. 캐시 사용량과 다운로드 진행 상태, 모델 사용 중 pin 보호도 표시한다.
- `node --check`, `go test -race ./...`, `go vet ./...` 및 Windows 게이트웨이 빌드 통과.
- 실제 Windows Chrome 통합 시험(`scripts/test_web_ui.mjs`) 통과. 잘못된 토큰 거부 및 로그인, 실제 CPU RPC 워커 표시, 모의 GPU 등록·이탈 표시와 공개 stories15M GGUF(19,077,344 bytes) 다운로드 및 SHA-256 검증을 확인했다.
- 동일 모델을 UI로 실행하고 실행 중 캐시 보호를 확인했다. CPU 워커 프로세스 트리를 강제 종료한 뒤 자원 대기 표시, 새 CPU 워커 기동 후 복구 성공 1회 표시, UI에서 모델 종료, pin 해제, 캐시 삭제·목표 용량 0으로 정리 및 연결 해제까지 통과했다.
- 실제 이기종 GPU 및 비공개 Hugging Face 원격 접속 검증은 후순위다. 모의 GPU 등록은 UI 표시만 검증했다. 중단 다운로드의 UI 재개 설정은 구현했으며 재개 자체는 기존 캐시 통합 시험에서 검증한 API를 사용한다.

## Web UI 채팅 및 스트리밍 장애 시험

- 실행 중인 모델 ID와 준비 상태를 자동 반영하고 별도 추론 토큰, 최대 생성 토큰, 대화 이력, 스트리밍 출력, 생성 중지·새 대화를 구현했다.
- 기존 OpenAI 호환 채팅 API의 SSE를 브라우저에서 처리한다. [DONE] 전에 스트림이 종료되면 응답 중단 상태와 이미 수신한 텍스트를 보존한다. 실패한 대화 차례는 이후 문맥에서 제외하며 사용자가 복구 후 새 요청을 전송한다.
- `node --check`, `go test -race ./...`, `go vet ./...`, Windows 게이트웨이 빌드 모두 통과.
- 실제 Windows Chrome 및 stories15M 공개 GGUF CPU RPC 시험에서 관리 토큰의 추론 요청 거부(401), 추론 토큰으로 정상 완료된 스트리밍 응답을 확인했다.
- 소형 모델의 최초 장애 주입은 응답이 빠르게 끝나 중단 조건을 충족하지 못했다. 로컬 Qwen3-8B Q4_K_M, 문맥 4096, 최대 생성 512토큰으로 다시 시험하여 화면에 생성 중인 텍스트가 표시된 직후 CPU 워커 프로세스 트리를 강제 종료했다. 브라우저에서 응답 중단 및 부분 출력 보존, 모델 자원 대기 상태 표시를 확인했다.
- 새 CPU 워커로 자동 재배치 후 복구 성공 1회, 채팅 전송 재활성화 및 새 스트리밍 응답 정상 완료를 확인했다. 모델 종료, 캐시 삭제·정리, 연결 해제까지 통과했다.
- 재현 명령은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로>`이다. 경로를 생략하면 소형 모델 정상 스트리밍과 유휴 워커 복구를 검증한다.
- 경로를 생략한 기본 Windows Chrome 통합 시험도 재실행하여 정상 채팅, 유휴 워커 복구, 캐시 관리 및 로그아웃까지 통과했다.

## Web UI 채팅 세션 저장 및 재시작 복원 시험

- 게이트웨이의 `-chat-dir` 저장소, 인증 세션 API, Web UI의 자동 생성·목록 선택·제목 변경·삭제 및 정상/중단 차례 저장을 구현했다. 완료된 대화 문맥은 복원하여 다음 SSE 요청에 포함하고 중단된 출력은 기록에만 표시한다.
- 저장 파일 교체, OS 디렉터리 잠금, revision 충돌 방지, 중복 차례 저장 재시도와 저장 한도를 구현했다. 관리·추론 토큰은 디스크에 저장하지 않는다.
- `node --check`, `go test -race ./...`, `go vet ./...`, Windows 게이트웨이 빌드 통과. 저장소 단위 시험에서 동일 디렉터리 중복 소유 거절, 차례 재시도 중복 방지, 오래된 revision 수정·삭제 거절, 저장소 닫기·재열기·조회·삭제를 확인했다.
- 실제 Windows Chrome, 공개 stories15M 및 로컬 Qwen3-8B Q4_K_M CPU RPC 통합 시험을 수행했다. 테스트는 관리 토큰과 추론 토큰 분리, 정상 스트리밍, 세션 저장, 제목 변경, 다른 세션 전환 및 삭제를 확인했다.
- Qwen3-8B에게 테스트 코드 KIWI-742를 기억하도록 요청하고 응답과 첫 차례를 디스크에 저장했다. 실제 게이트웨이 프로세스 트리를 강제 종료하고 같은 저장 디렉터리로 새 프로세스를 기동했다. Chrome 페이지 새로고침 및 관리 토큰 재로그인 후 저장 세션 ID, 제목 및 첫 응답이 보존됨을 확인했다.
- 같은 모델 ID와 GGUF를 다시 실행한 뒤 후속 질문을 전송했다. CDP 네트워크 기록에서 첫 사용자 메시지와 첫 모델 답변이 후속 요청 messages에 포함됐음을 확인했고 실제 모델 응답에서 KIWI-742가 재현되었다. 세션에 두 차례가 저장됐고 추론 토큰은 페이지 새로고침 시 초기화됐다.
- 첫 통합 실행은 이전 장애 복구 시험 단계의 64토큰 생성 제한 시간 초과로 중단됐다. 재시작 집중 시험의 첫 실행에서는 세션·모델 준비 확인 전 후속 폼 제출로 대기 시간이 초과됐다. 전송 버튼 활성 여부를 기다리도록 시험을 보강한 뒤 재실행하여 게이트웨이 재시작, 문맥 복원, 실제 후속 추론 및 세션 관리, 기존 캐시 정리·로그아웃까지 모두 통과했다.
- 재현 명령은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --persistence-only`이다. 저장 성공 이후 재시작을 검증했으며 모델 자체는 기존 UI에서 다시 시작한다. 저장 완료 전 브라우저·프로세스가 갑자기 종료되는 경우 생성 중 차례가 유실될 수 있다.

## 게이트웨이 재시작 모델 자동 복원 및 지연 워커 시험

- 관리 모델 설정을 별도 상태 디렉터리에 저장하고, 게이트웨이 시작 시 복원 세션을 만들도록 구현했다. 과거 예약은 저장하지 않고 새 heartbeat·메모리 정보를 통해 기존 스케줄러로 다시 예약한다. 워커가 부족하면 1초 간격 재시도하며 명시 모델 종료 시 지속 설정을 삭제한다.
- 모델 프로세스 소유권을 Windows Job Object 및 Linux parent-death signal로 관리한다. 게이트웨이 정상 종료는 실행 설정을 보존하고 런타임 자원만 해제한다.
- WSL Rocky-9 실행이 Wsl/Service/0x8007274c 오류로 차단되어 공식 SHA-256 검증한 임시 Windows Go 1.24.0 도구로 `go test ./...`, `go vet ./...`, Windows 게이트웨이 빌드를 통과했다. Node JavaScript 구문 검사 또한 통과했다.
- 단위 시험에서 설정 파일 저장·재열기, 중복 디렉터리 소유 거부, 복구 대기 상태에서 추론·중복 실행 거부, 정상 종료 시 설정 보존, 명시 종료 시 재기동에서 모델 미복원을 확인했다.
- 실제 Windows Chrome 및 Qwen3-8B Q4_K_M CPU RPC 시험에서 기존 채팅을 저장한 후 게이트웨이 프로세스만 강제 종료해 기존 llama-server가 함께 종료됨을 확인했다. 워커를 종료한 상태로 새 게이트웨이를 시작해 모델 설정과 채팅을 복원했다.
- 5초 추가 지연 동안 새 워커·예약은 없었고, 복구 시도는 6회로 증가했다. 추론은 503이며 UI의 전송은 비활성 상태였다. 새 RPC 포트 및 새 인스턴스로 실제 CPU 워커를 시작하자 새로운 ready 예약 한 개가 생성됐고, 복구 성공 1회 및 채팅 전송 재활성화를 확인했다.
- 추가 대기 시작부터 모델 준비까지 19.82초(의도적으로 삽입한 5초 지연 포함)였다. 저장된 이전 두 메시지를 실제 후속 SSE 요청에 포함했고 Qwen3-8B가 KIWI-742를 정확히 출력했다. 관련 세션에는 두 차례가 저장됐다.
- UI로 모델을 명시 종료한 후 같은 게이트웨이 설정으로 재시작하고 워커가 연결된 뒤에도 모델·예약이 비어 있음을 확인했다. 세션 관리, 기존 캐시 정리, 연결 해제도 통과했다.
- 재현 명령은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --persistence-only`이다.
- 공개 stories15M GGUF 캐시 모델로 같은 지연 재연결 시험을 반복했다. 워커가 없는 복구 대기와 재실행 후 모두 캐시 pin이 유지됐고, 추가 대기 시작부터 ready까지 9.94초(5초 인위 지연 포함), 정상적인 새 스트리밍 응답 및 이전 대화 문맥 전송, 명시 종료 후 pin 해제와 다음 재시작 미실행을 확인했다. 소형 모델은 기억 코드 자체를 재현하지 못했으나 후속 요청의 이전 메시지와 응답은 확인했다. Qwen3-8B에서 기억 코드 재현에 성공했다.
- Windows Go로 Linux amd64 전체 패키지 교차 빌드까지 통과했다. Race Test는 WSL 서비스 시간 초과 및 Windows cgo 컴파일러 부재로 이번 실행에서는 수행하지 못했다. Windows 일반 단위 테스트와 실제 Chrome 복구 통합 시험은 통과했다.

## 다중 모델 동시 실행·예약·복구 및 Web UI 시험

- 모델 ID별 독립 ModelManager를 관리하는 ModelFleet을 구현했다. 각 모델의 llama-server, 루프백 포트, 생성 제한, 프로세스·예약 수명, 복구 횟수 및 지속 설정은 독립적이다. 공용 Registry와 디스크 캐시를 사용하고 관리 API 및 OpenAI 호환 추론 API를 모델 ID에 따라 연결한다.
- GPU 물리 장치와 RPC 엔드포인트 독점 예약을 유지하면서 동일 호스트의 복수 CPU 워커는 가용 RAM 최솟값과 기존 예약량 합계로 보수적으로 공유한다. CPU 워커별 별도 RPC 엔드포인트를 요구한다.
- 이전 단일 모델 상태 설정을 모델 ID 해시별 디렉터리로 이전하고 새 게이트웨이에서 모든 저장 모델을 독립적으로 복원한다. Web UI에서 모델별 상태 및 예약, 복구 횟수·오류, 개별 시작·종료와 채팅 모델 선택·세션 전환을 구현했다.
- Windows Go의 `go test ./...`, `go vet ./...`, Windows 게이트웨이 빌드 및 JavaScript 구문 검사 통과. 단위 시험에서 같은 호스트 CPU 공유 RAM 초과 예약 거부, RPC 독점, 예약 해제 후 재예약, 단일 상태 마이그레이션과 복수 모델 재시작, 하나만 종료 후 독립 복원 확인.
- 실제 Windows Chrome 및 동일 호스트의 두 CPU RPC 워커로 공개 stories15M GGUF와 로컬 Qwen3-8B Q4_K_M(`large`)을 동시에 실행했다. 두 모델 모두 ready, 서로 다른 RPC 워커 예약 및 OpenAI 호환 모델 목록에 두 ID 표시를 확인했다. Web UI에서 두 모델의 별도 채팅 세션을 생성했고 저장된 모델 ID가 일치함을 확인했다.
- Qwen3-8B가 스트리밍 중일 때 동일 모델의 두 번째 생성 요청은 429로 거부되고 stories15M 요청은 200으로 허용됐다. 두 모델 스트리밍 모두 [DONE]으로 완료됐다. 알 수 없는 모델 ID는 404였다.
- stories15M 담당 실제 CPU 워커를 강제 종료했다. 장애 모델은 waiting 및 503, Qwen3-8B는 기존 예약·인스턴스를 유지하고 새로운 스트리밍 추론을 완료했다. 새로운 RPC 포트로 장애 워커를 시작하자 소형 모델만 복구 성공 1회, Qwen3-8B 복구 성공 0회, 기존 세션 문맥의 후속 스트리밍을 확인했다.
- 게이트웨이 프로세스만 강제 종료한 뒤 동일 설정으로 재시작했다. 두 모델이 모두 자동 복구되고 두 예약이 다시 생성됐다. Chrome 페이지를 다시 열어 이전 Qwen3-8B 세션을 선택한 뒤 후속 질문에서 KIWI-742 코드를 정확하게 답했다.
- Web UI에서 소형 모델만 명시 종료한 뒤 Qwen3-8B의 ready 및 예약 유지, 소형 모델 캐시 pin 해제와 Qwen3-8B의 새 추론을 확인했다. 나머지 모델 종료 후 예약 목록은 비어 있었다.
- 재현 명령은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --multi`이다. 같은 PC의 실제 CPU RPC 워커로 검증했으며 실제 이기종 GPU 또는 여러 물리 호스트의 성능은 후순위다. 한 브라우저 페이지는 한 채팅 세션을 사용하며 모델 간 동시 추론은 별도 API 요청 또는 브라우저 탭에서 가능하다.
- 기존 단일 모델 공개 GGUF 회귀 시험도 재실행하여 게이트웨이 재시작·5초 지연 워커·캐시 pin·저장된 채팅 문맥 재전송·명시 종료 다음 재시작 미실행을 통과했다. Linux amd64 교차 빌드도 통과했다. 이전 WSL/cgo 환경 제약으로 Race Test는 이번 실행에서 별도로 수행하지 않았다.

## 동일 모델 복제본 부하 분산 및 자동 전환

- 기존 단일·다중 모델 실행 경로를 검토하고 공통 모델 ID 아래 복제본별 독립 프로세스, 워커 예약, 슬롯, 복구 및 캐시 보호를 연결했다. UI에서 복제본 수와 준비 비율, 워커·예약량·배정 건수·추론 여부·복구 상태를 확인한다.
- Windows Chrome과 동일 PC의 CPU RPC 워커 두 개로 공개 stories15M GGUF를 두 번 적재했다. 순차 요청 4건은 각각 2건씩, 동시 SSE 요청 2건을 더해 각각 3건씩 배정됐으며 모두 [DONE]으로 완료됐다.
- 첫 워커 프로세스 트리를 강제 종료하고 대기 상태에서 공통 ID로 API 요청과 Web UI 채팅을 전송했다. 두 요청 모두 남은 복제본이 처리했다. 복구 워커를 새 포트에서 실행하고 해당 복제본이 요청을 다시 받는 것을 확인했다.
- 첫 시험에서 정상 복제본 최초 실행을 복구 1회로 집계한 오류를 수정했다. 전체 시험 재실행에서 정상 복제본의 복구 횟수 0, 게이트웨이 강제 재시작 후 두 예약 복원과 추론, UI 종료 후 전체 예약 및 캐시 pin 해제를 확인했다.
- Windows Go 단위 시험과 vet, 게이트웨이 빌드 및 `node scripts/test_web_ui.mjs --replicas` 통과. 장애 후 새 요청을 검증했으며 응답 헤더 이전 연결 실패 재시도와 송신 중인 SSE 중단은 이 복제본 시험에서 별도로 주입하지 않았다. 실제 이기종 GPU 및 물리 호스트 간 장애 전환은 후순위다.
- 단일 모델 회귀 시험 `node scripts/test_web_ui.mjs --persistence-only`도 통과했다. 지연 복구 9.97초(의도적 5초 지연 포함), 기존 문맥 전송 및 후속 생성, 명시 종료 후 재기동 미실행을 확인했다. stories15M은 기억 코드를 재현하지 못했다.

## 스트리밍 도중 복제본 자동 전환

- Windows Chrome에서 동일 PC의 두 CPU RPC 워커에 Qwen3-8B Q4_K_M 복제본을 각각 적재했다. 소형 stories15M 시험에서는 전환을 관측하지 못해 Qwen3-8B로 검증했다.
- 동일 입력과 temperature 0, seed 42, 최대 64토큰 조건으로 정상 기준 답변을 확보했다. Web UI에서 4자 출력 관측 직후 복제본 2 담당 워커 프로세스 트리를 강제 종료했다. 복제본 1에서 이어 쓴 최종 116자가 정상 기준 답변과 완전히 일치했고 UI의 2 → 1 완료 표시 및 저장된 차례 1건과 내용 일치를 확인했다.
- 한글 청크 경계가 달라지는 경우와 기존 출력 불일치 시 새 내용 차단을 Go 테스트로 확인했다. Windows 빌드, go test ./..., go vet ./..., JavaScript 구문 검사 통과. 이기종 장치 및 임의 샘플링의 동일 출력 재현은 미검증이다.
- 재현은 `node scripts/test_web_ui.mjs <로컬 Qwen3-8B GGUF 경로> --replicas --midstream`을 사용한다.

## KIKI 관리 콘솔 화면 분리

- 워커 현황, 모델 관리, 캐시 관리, 모델 채팅을 메뉴로 분리하고 장치별 가용 메모리 추이 그래프를 추가했다.
- Windows에서 Go 전체 테스트 통과. Chrome에서 같은 PC의 CPU RPC 워커 두 개로 stories15M과 Qwen3-8B를 동시에 실행했다. 공개 GGUF 다운로드와 SHA-256 검증, Qwen 한국어 응답 및 세션 저장을 확인했다.
- 이번 검증은 실제 이기종 GPU와 별도 서버를 포함하지 않는다.

## 2026-12-22 클러스터 토폴로지 및 복제본 장애 실험

Windows Chrome에서 실제 CPU RPC 프로세스 3개와 Qwen3-8B Q4_K_M 복제본 2개를 실행했다. 분할 복제본의 cpu-b 워커와 자식 RPC를 종료하고 재연결했다.

| 관찰 지점 | 실측 결과 |
|---|---|
| 초기 준비 2/2 | #1 cpu-a L0–35 + 출력 5,499 MiB. #2 cpu-c L0–18 2,887 MiB → cpu-b L19–35 + 출력 3,124 MiB |
| 장애 발생 | Chrome에서 cpu-b 연결 끊김과 #2 복구 중, 준비 1/2 확인 |
| 중단 10초 후 | #2 waiting, #1이 신규 추론 요청에 OK 응답 |
| 약 13.2초 후 | 테스트 스크립트가 같은 ID와 RPC로 cpu-b 재시작 |
| 약 37.5초 후 | 2초 단위 API 관찰에서 2/2 준비, #2 자동 복구 시도 3회·성공 1회. 다시 #2가 OK 응답, 각각 요청 1건 |
| 회귀 검증 | go test ./... 및 go vet ./... 통과. 같은 호스트의 6,000 MiB 예산 초과 거절 및 9,000 MiB에서 분할 성공 확인 |

게이트웨이는 복제본을 재실행했다. 워커 프로세스 재시작은 실험 스크립트가 담당했다. 장애 중 신규 요청을 검증했으며 이번 시험에서는 스트리밍 도중 중단이나 다른 물리 호스트로의 이동은 검증하지 않았다.

## 2026-12-22 서비스 컨트롤러·자동 재시작·이력 복원

- 포트 19880에 게이트웨이와 감시 모드 CPU 워커 3개를 실행했다. Qwen3-8B 복제본 1은 cpu-a, 복제본 2는 cpu-c와 cpu-b를 사용했다. 포트 18780의 별도 채팅 환경은 변경하지 않았다.
- cpu-b 자식 PID 24564만 강제 종료했다. 부모 PID 32124가 새 워커 PID 47656과 RPC를 자동으로 시작했다. 테스트 측에서 워커 재시작 명령을 보내지 않았다.
- 게이트웨이 UTC 기록상 03:17:06 인스턴스 교체·재연결·복제본 2 복구 중, 03:17:19 복구 완료. 관찰된 복제본 복구 구간은 약 13초다. 강제 종료 직후의 최초 검증 명령에 줄바꿈 오류가 있어 조회와 추론을 다시 수행했다. 복구 중과 완료 후 같은 /v1/chat/completions 주소에서 OK 응답을 확인했다.
- 게이트웨이 프로세스를 교체한 뒤 기존 13건의 순서와 내용이 일치했다. 복제본 2개 모두 준비됐고 재시작 뒤 추론도 성공했다. 새 Chrome 프로필에서 과거 장애를 확인하고 새로고침 전후 이력 본문이 같은지 검증했다.
- go test ./... 및 go vet ./... 통과. 설정 검증에서 100개 허용·101개 거절, 모의 GPU 워커 100개에 별도 예약 100건 성공 및 추가 예약 거절을 확인했다. 실제 장비 100대나 100개 모델 동시 추론 실험은 수행하지 않았다.

## 2026-12-22 컨트롤러 지정 워커 배포와 직접 추론

기존 19880 환경은 유지하고 별도 19980 콘솔에서 Windows Chrome으로 Qwen3-8B-Q4_K_M.gguf와 CPU 워커 3개를 선택했다. 단일 PC의 서로 다른 디렉터리에 실제 전송했다.

| 검증 | 결과 |
|---|---|
| 워커 배포 | cpu-a, cpu-b, cpu-c 각각 5,027,783,488바이트, 전체 15,083,350,464바이트 |
| 무결성 | 원본과 3개 파일을 Get-FileHash로 독립 비교, 모두 SHA-256 d98cdcbd03e17ce47681435b5150e34c1417f50b5c0019dd560e4882c5745785 |
| 실행 위치 | 3개 llama-server의 부모가 모두 deploy-worker임을 확인. 각 복제본 36층과 출력, 예약 5,499 MiB |
| 기동 | 첫 복제본은 브라우저 관찰 약 28초, 전체 준비 약 97초. cpu-b와 cpu-c의 첫 기동 실패 후 자동 재시도로 준비 완료. 최초 실패 원인은 미확정 |
| 분산 추론 | 동일 서비스 모델 ID로 순차 6건 모두 응답. 배정 순서 A → B → C → A → B → C, 각 2건 |
| 스트리밍 | 별도 Chrome 요청에서 HTTP 200, 경로 이벤트, 본문과 종료 마커 확인 |
| 회귀 검사 | go test ./... 및 go vet ./... 통과. 잘림·초과·해시 불일치 거부, 검증 파일 재사용, 대상 워커 고정 및 예약 해제 검증 |

실측 당시 C 드라이브 잔여 약 5.9 GiB, Windows FreeVirtualMemory 약 1.6 GiB였다. 추가 복제 전에 용량 확보가 필요하다. 다중 물리 호스트·GPU·동시 부하 성능은 이번 결과에 포함하지 않는다.

## 2026-12-22 배포 워커 디스크 캐시 관리

- 워커별 가용 디스크, 사용량, 캐시 한도, 전송 예약과 보호 파일을 19980 콘솔 캐시 관리 화면에 추가했다. 워커별로 한도 적용, 개별 삭제와 미사용 전체 정리를 요청하고 heartbeat로 결과를 확인한다.
- Windows에서 go test ./...와 go vet ./... 통과. 임시 디렉터리에서 1 MiB 한도에 도달한 뒤 HTTP로 새 테스트 데이터를 전송할 때 기존 미사용 파일 하나가 자동 삭제되고 새 파일이 남았다. 테스트 데이터로 정리 순서, 보호 파일 삭제 차단, 전송 중 정리 차단, 저장된 한도 재로드, 여유 부족 시 삭제 없는 거절을 검증했다.
- 기존 19980 게이트웨이와 워커를 교체했다. 첫 상태 조회에서 cpu-a, cpu-b, cpu-c 각각 사용량 5,027,783,488바이트, 한도 21,474,836,480바이트, 동일 C 드라이브 여유 5,909,880,832바이트를 확인했다. 이후 C 드라이브 여유가 1 GiB 아래로 하락했고 게이트웨이 이벤트 파일 쓰기 오류가 발생했다. 워커의 여유 기준은 다운로드 시점에 적용되며 시스템 전체 공간을 보장하지 않는다.
- 내장 브라우저에서 19980 캐시 관리 화면을 열고 cpu-a·b·c 각각 모델 1개, 사용량 4.7 GiB, 한도 20 GiB, 미사용 정리 버튼 비활성 상태를 확인했다. 당시 디스크 여유는 약 516 MiB였다. 실제 한도 변경·테스트 파일 정리 작업은 자동 승인 검토 시간 초과로 실행하지 못했으며 삭제 및 제한 동작은 Go 임시 디렉터리 테스트에서 확인했다.

## 2026-12-23 로컬 레이어 배치 시각화

18780 콘솔에서 Qwen3-8B는 CPU L0–35 및 출력(예약 5,499 MiB), 해시를 검증한 stories15M은 RTX 3070 Vulkan0 L0–5 및 출력(예약 278 MiB)으로 실행했다. Chrome에서 GPU 레이어를 선택한 뒤 갱신 후에도 상세 표시가 유지됐고 GPU 모델로 8토큰 생성에 성공했다. Go 전체 테스트 통과. 한 모델의 이기종 분할 및 런타임별 개별 텐서 위치 실측은 포함하지 않았다.

## 2026-12-23 Qwen3-8B CPU 단독과 CPU 18층 + RTX 3070 18층 비교

Windows 18780 게이트웨이, 같은 PC의 CPU RPC와 RTX 3070 Vulkan0 RPC, Qwen3-8B-Q4_K_M.gguf, 문맥 2048, 여유 512 MiB. API는 비스트리밍 /v1/chat/completions, temperature 0, seed 42, cache_prompt false, ignore_eos true, max_tokens 64. 입력은 매회 35토큰, 출력 64토큰이었다. 프롬프트는 “Explain how a CPU and a GPU cooperate during large language model inference in five detailed paragraphs. /no_think”이다.

| 조건 | 예열 1회(초) | 본 측정 생성 속도 3회(tok/s) | 요청 전체 3회(초) | 중앙값(tok/s, 초) |
|---|---:|---|---|---|
| CPU 36층 + 출력 | 13.052 | 5.587 / 5.186 / 4.944 | 12.884 / 13.867 / 14.409 | 5.186, 13.867 |
| CPU 18층 + GPU 18층 및 출력 | 7.616 | 10.070 / 9.648 / 9.927 | 7.172 / 7.395 / 7.169 | 9.927, 7.172 |

생성 속도는 llama-server timings.predicted_per_second, 전체 시간은 PowerShell Stopwatch로 API 요청부터 응답 수신까지 측정했다. 예열과 진단 실행은 제외했다. 중앙값 기준 생성 속도 약 1.91배, 전체 시간 48.3% 감소. CPU 기준 측정 당시 GPU에는 이전 stories15M이 유휴 상태였고 분할 전 종료했다. 다른 앱의 사용량은 통제하지 않았으므로 이 PC의 짧은 단일 요청 비교로 한정한다.

실제 llama.cpp 진단 로그에서 RPC0 L0–17, RPC1 L18–35 및 출력 L36을 확인했다. CPU 예약 2,762 MiB, GPU 예약 3,249 MiB. Chrome에서 37개 셀 색상을 검사하고 L18 클릭 후 갱신에도 선택이 유지됨을 확인했다. 재시작 후 설정 복원과 GPU 측정 갱신도 확인했다. 최종 화면 장치 전체 사용량은 5,079/8,192 MiB로 모델 예약량과 구분한다. go test ./... 및 go vet ./... 통과.

## 2026-12-23 · GPU 레이어 자동 벤치마크와 추천

Ryzen 7 5800X와 RTX 3070 8 GiB(Vulkan0) 로컬 RPC 워커 2개에서 Qwen3-8B-Q4_K_M.gguf를 측정했다. 문맥 2048, FP16 KV, 동시 요청 1, 입력 35토큰, 출력 64토큰, temperature 0, seed 42, 프롬프트 캐시 비활성화로 고정했다. 조건마다 예열 1회 제외 후 3회씩 두 번 실행했다. GPU를 쓰는 경우 출력층도 GPU에 배정했다.

### [재측정 · UI 표시값](docs/measurements/2026-12-23-qwen3-8b-final.json)

| CPU / GPU 층 | 1회 | 2회 | 3회 | 중앙값 (tok/s) | 요청 중앙값 (초) | CPU 대비 |
|---|---:|---:|---:|---:|---:|---:|
| 36 / 0 | 3.34 | 2.34 | 2.24 | 2.34 | 29.475 | 1.00배 |
| 27 / 9 | 5.28 | 6.35 | 5.85 | 5.85 | 12.104 | 2.50배 |
| 18 / 18 | 8.94 | 9.24 | 7.56 | 8.94 | 8.037 | 3.82배 |
| 9 / 27 | 16.68 | 17.74 | 14.04 | 16.68 | 4.247 | 7.12배 |
| 0 / 36 | 38.05 | 40.14 | 37.40 | 38.05 | 1.789 | 16.25배 |

### [최초 측정](docs/measurements/2026-12-23-qwen3-8b-first.json)

| CPU / GPU 층 | 1회 | 2회 | 3회 | 중앙값 (tok/s) | 요청 중앙값 (초) | CPU 대비 |
|---|---:|---:|---:|---:|---:|---:|
| 36 / 0 | 6.61 | 6.84 | 6.63 | 6.63 | 10.747 | 1.00배 |
| 27 / 9 | 5.96 | 6.06 | 6.11 | 6.06 | 11.788 | 0.91배 |
| 18 / 18 | 8.71 | 7.08 | 3.63 | 7.08 | 9.751 | 1.07배 |
| 9 / 27 | 10.16 | 4.22 | 10.33 | 10.16 | 6.895 | 1.53배 |
| 0 / 36 | 63.03 | 62.05 | 63.43 | 63.03 | 1.098 | 9.51배 |

두 실행에서 모두 GPU 36층이 가장 빨랐다. 첫 실행 CPU 측정 후 VRAM 부족으로 9층이 대기했고 유휴 kiki-ops를 일시 중지하자 자동 재개됐다. 18층에서 Go 테스트가 겹쳐 재측정했다. 재측정은 처음부터 kiki-ops를 중지했지만 CPU 사용률 100%와 별도 컴파일, Windows 보안 검사 부하를 관찰했다. 각 배속은 같은 실행의 CPU 중앙값 기준이며 고정 성능으로 해석할 수 없다. 생성 속도와 요청 시간의 중앙값은 각각 독립 계산한다.

Go 테스트와 vet, JS 문법 검사 통과. Chrome에서 대기 상태, 완료 5/5, 3회 수치와 GPU 36층 추천을 대조했다. 종료 후 kiki-ops를 기존 옵션으로 재시작하고 8080 health 및 모델 ID를 확인했다. GPU 워커를 다시 연결했고 기존 18/18 모델은 가용 VRAM 부족으로 복구 대기 상태다.

## 2026-12-24 · 실측 기반 자동 배치 검증

기존 18780 서비스를 유지하고 18980에서 별도 상태 디렉터리와 전날 재측정한 Qwen3-8B Q4_K_M 결과로 시험했다. Chrome에서 측정 모델 자동 배치를 실행했다. 문맥 2048, CPU 허용, 장치당 여유 512 MiB다.

| CPU / GPU | 과거 중앙값 (tok/s) | 판정 근거 (MiB) |
|---|---:|---|
| 36 / 0 | 2.34 | CPU 66,653 중 5,499 예약 |
| 27 / 9 | 5.85 | GPU 157 가용, 2,124 필요 |
| 18 / 18 | 8.94 | GPU 157 가용, 3,249 필요 |
| 9 / 27 | 16.68 | GPU 157 가용, 4,374 필요 |
| 0 / 36 | 38.05 | GPU 157 가용, 5,499 필요 |

[후보별 판정](docs/measurements/2026-12-24-auto-placement.json)과 Chrome 표를 대조했다. local-cpu에 36층과 출력층을 예약하고 llama.cpp 로그의 RPC0 배정 37건을 확인했다. 모델은 ready였고 /v1/chat/completions에서 17 + 25에 42를 반환했다. 입력 32토큰, 출력 3토큰, 요청 시간 1.933초였다. 이번 실행에서는 GPU 서비스가 동작 중이어서 GPU 분할은 가용량을 바꾼 Go 테스트로 검증했다. 표의 속도는 전날 측정값이다.

go test ./..., go vet ./..., node --check 통과. 테스트용 층당 140 MiB, 출력 500 MiB, 여유 250 MiB에서 GPU 가용 5790 / 5789 / 3270 / 2010 / 2009 MiB에 각각 36 / 27 / 18 / 9 / 0층을 선택했다. CPU 비허용, 미완료 결과 제외, 예약 충돌, 파일 불일치 시 일반 배치도 확인했다.

## 2026-12-24 · Qwen3-8B 실행 중 CPU → GPU → CPU 재배치

19080에서 문맥 2048, Q4_K_M, 로컬 CPU 및 RTX 3070 Vulkan 워커를 사용했다. 기존 18980 서비스를 유지했다. 18780의 대기 중인 GPU 워커와 유휴 kiki-ops를 승인 후 일시 중지했다. [실제 이벤트 7건](docs/measurements/2026-12-24-layer-moves.json)을 저장했다.

| 시각 (KST) | 관측 |
|---|---|
| 09:22:22.257 | CPU에서 스트리밍 첫 데이터 수신. 생성 한도 160토큰 |
| 09:22:26.520 | GPU 36층 후보 확인 |
| 09:22:30.515 | 추론 종료 대기. 대기 중 GPU 여유 6,172 MiB 관측 |
| 09:23:08.099 | 데이터 행 162개 뒤 SSE [DONE] 수신 |
| 09:23:08.512 | 스트림 종료 후 재적재 시작 |
| 09:23:24.513 | GPU 36층 ready, 5,499 MiB 예약. 재적재 중 보낸 17+25 요청이 총 18.024초 후 42 반환 |
| 09:23:44.512 | 확보 목표를 8,192 MiB로 올려 GPU 0층 후보 확인 |
| 09:23:48.513 ~ 09:24:00.512 | CPU 36층 및 출력층 복귀 완료 |

복귀는 설정으로 가용 예산을 줄여 유도했다. 외부 프로그램으로 VRAM을 강제 고갈시키지 않았다. kiki-ops의 health와 모델 ID, 18780 GPU 워커 재연결을 확인하고 목표를 384 MiB로 복원했다. Chrome 새로고침 후 이력 7건과 CPU 예약 5,499 MiB를 확인했다. Go 테스트에서 예약 불변성, GPU 36·18·0층 후보, 대기 취소와 이력 재로딩을 확인했다.

## 2026-12-24 · Qwen3-8B 임시 복제본 양방향 전환

19180의 같은 /v1/chat/completions 주소와 Qwen3-8B 모델 ID로 실제 요청 5건을 처리했다. Q4_K_M, 문맥 2048, 로컬 CPU 및 RTX 3070 Vulkan RPC 워커를 사용했다. [전환 이력](docs/measurements/2026-12-24-rolling-events.json)과 [신규 요청 기록](docs/measurements/2026-12-24-rolling-requests.json)을 보관했다.

| 시각 (KST) | 관측 |
|---|---|
| 09:38:42.236 | CPU 스트림 첫 데이터 수신. 출력 한도 320토큰 |
| 09:38:50.764 | GPU 복제본 준비 시작. 기존 CPU 응답 유지 |
| 09:38:50.971 | 17+25 요청 도착. 기존 슬롯 사용 중으로 대기 |
| 09:39:14.414 | GPU 준비 확인 후 신규 요청 전환. CPU 요청 1건 유지 |
| 09:39:18.844 | GPU에서 42 반환. 대기 포함 27.873초 |
| 09:39:19.132 | 전환 후 36+37 요청에 GPU에서 73 반환. 0.230초 |
| 09:39:48.295 | 기존 CPU 스트림 데이터 322행 뒤 [DONE] 수신 |
| 09:39:48.889 | CPU 복제본 해제 |
| 09:40:12.763 | GPU 여유 목표 8192 MiB 설정으로 CPU 복제본 준비 |
| 09:40:13.305 | 준비 중 기존 GPU가 52+35 요청에 87 반환. 0.429초 |
| 09:40:23.864 | 신규 요청 CPU 전환 |
| 09:40:24.011 | GPU 복제본 해제 |

CPU 복귀 후 21+42 요청에 63 반환, 남은 예약은 local-cpu 1건이었다. Chrome에서 두 경로 동시 표시 및 새로고침 후 이력 10건을 확인했다. kiki-ops 상태와 모델 ID, 18780 GPU 워커 복귀, 19080 및 19180 여유 목표 384 MiB 복원을 확인했다. 다섯 요청에서 오류는 없었다. 준비 중 사용 가능한 슬롯이 없으면 응답 지연이 발생한다. go test ./..., go vet ./..., JS 문법 검사 통과. 슬롯 분리, 외부 ID 보존 및 중복 예약 거부를 회귀 테스트에 추가했다.

## 2026-12-24 · Qwen3-8B 동시 추론 및 자동 증감 실측

게이트웨이 19280, 같은 물리 PC의 CPU RPC 워커 3개(각 예약 한도 8192 MiB), Q4_K_M 문맥 2048, 최소 1개·최대 3개로 실행했다. 각 시험에서 서로 다른 입력으로 16건을 동시에 전송했다. 일반 12건과 SSE 4건, 생성 상한 10토큰, temperature 0, 프롬프트 캐시 비활성 조건이다. 일반 응답은 HTTP 성공과 비어 있지 않은 본문 내용을, SSE는 오류 없이 [DONE] 도착을 검사했다. 답변의 수학적 정확도는 평가하지 않았다.

| 항목 | [첫 시험](docs/measurements/2026-12-24-queue.json) | [재시험](docs/measurements/2026-12-24-queue-final.json) |
|---|---:|---:|
| 성공 | 15/16 | 16/16 |
| 최대 대기 | 15 | 15 |
| 전체 소요 시간 | 70.646초 | 83.319초 |
| 전체 구간 성공 처리량 | 0.212건/초 | 0.192건/초 |
| 성공 요청 평균 큐 대기 | 29.67초 | 34.59초 |
| 클라이언트 P95 | 70.646초 | 83.319초 |

첫 시험 일반 요청 한 건은 재시도까지 실패해 503을 받았다. 프록시 연결 재사용을 해제하고 오류 로그를 추가했다. 같은 조건의 재시험은 성공했지만 최초 장애 원인은 확정하지 못했다. 클라이언트 P95는 16개 표본에서 최댓값에 해당한다. 재시험 게이트웨이 P95는 83.29초였다. 화면 처리량은 최근 30초 이동 구간이라 시험 전체 평균과 다르다.

재시험에서 10:31:19 증설을 시작해 10:31:37 복제본 2개, 10:32:03 복제본 3개가 됐다. cpu-1, cpu-2, cpu-3가 각각 10·4·2건을 처리했다. 최종 처리 시간 이동 평균은 각각 9.87초, 14.77초, 18.95초였다. 10:33:02와 10:33:22에 3 → 2 → 1로 축소한 뒤 실제 예약은 cpu-1 한 건만 남았다. 동일 CPU를 공유하며 복제본 준비 시간도 포함하므로 독립 호스트의 성능이나 증설에 따른 속도 향상을 입증하는 수치는 아니다.

Chrome에서 부하 중 대기열 및 증설 상태와 축소 후 이력을 확인했다. FIFO, 큐 포화, 취소, 빠른 경로 우선 선택과 바쁜 경로 제외 회귀 테스트를 추가했다. go test ./..., go vet ./..., UI와 부하 시험 스크립트 문법 검사 통과.

## 2026-12-24 · 공유 장치의 증설 전후 성능과 자동 반환

19380에 Qwen3-8B Q4_K_M, 문맥 2048, 최소 1개·최대 3개를 설정했다. 로컬 CPU 워커 3개를 chg-works/cpu로 묶었다. 8192 MiB씩 예약 한도를 설정하고 [동시 요청 16건](docs/measurements/2026-12-24-adaptive.json)을 보냈다. 일반 12건과 SSE 4건 모두 HTTP 200 및 테스트 응답 조건을 만족했다. 각 요청 출력 한도는 10토큰이다. 전체 59.400초, 성공 0.269건/초, 평균 큐 대기 27.78초, 클라이언트 P95 59.40초였다.

| 지표 | 증설 전 1개 | 증설 후 2개 | 변화 |
|---|---:|---:|---:|
| 성공 비교 표본 | 4 | 4 | 동일 |
| 처리량 (건/초) | 0.299 | 0.257 | -13.9% |
| 처리 P95 (초) | 3.64 | 7.20 | +97.7% |
| 큐 대기 포함 P95 (초) | 13.40 | 50.14 | +274.3% |

12:47:12 대기 11건에서 증설을 시작했다. 12:47:34에 cpu-2가 준비됐다. 12:47:49에 성능 저하를 감지해 cpu-2의 추가 배정을 중지하고 12:47:55에 2개에서 1개로 줄였다. 큐에 1건이 남아 있었고 유휴 타이머에 따른 축소는 아니었다. cpu-1이 13건, cpu-2가 3건을 완료했고 API에서 cpu-1 예약 하나만 남은 것을 확인했다. Chrome에서 물리 그룹과 판단표, 이력을 검증했다. 비교 구간이 짧아 P95는 각 구간 최댓값이며 이후 요청은 큐 대기가 누적됐다는 점에 유의한다.

[입력 길이별 실측](docs/measurements/2026-12-24-eta.json)은 별도 모델 ID eta-check에 CPU 복제본 2개를 고정하고 출력 한도 6토큰으로 6건을 순차 실행했다. 초기 2건은 경로별 학습용이다. 실제 입력 47토큰은 cpu-2를 선택해 예상 1.96초, 실제 2.064초였다. 실제 479토큰은 cpu-3를 선택해 예상 13.51초, 실제 18.240초였다. 나머지 경로에서 동시에 동일 요청을 실행하지 않았으므로 선택이 항상 최적임을 입증하지 않는다. 시험용 복제본을 반환했다. 산술 질문 12+23에서 6건 중 3건이 25를 출력했다. 이 기록은 성능 및 라우팅 확인용이며 답변 정확도는 성공 조건에 포함하지 않았다.

물리 GPU 별칭 중복 예약 거부, 독립 GPU 허용, 비교 임계값, 최소 표본 수와 요청 길이에 따른 예상 순위 역전을 Go 테스트로 검증했다. 전체 Go 테스트와 vet, JavaScript 문법 검사 통과. GPU 별칭은 모의 장치로 검증했다.

## 2026-12-24 · Qwen3-8B 성능 프로파일 재시작 실측

포트 19480, cpu-profile 워커, chg-works/cpu, 36층 및 출력층, Qwen3-8B-Q4_K_M.gguf, 문맥 2048에서 [시험 스크립트](scripts/test_profiles.mjs)를 실행했다. 다른 서비스는 유지하고 해당 시험 게이트웨이만 유휴 상태에서 종료해 같은 상태 디렉터리로 새 프로세스를 시작했다. 매 단계 일반 요청 4개와 SSE 4개를 순차 처리했다. 사용량 명시 요청은 응답과 프로파일 토큰 수를 대조하고 기본 스트리밍에서는 추가 사용량 프레임이 노출되지 않는지 확인했다.

| 구간 | 요청 / 비교 건수 | 기존 방식 MAE | 실제 토큰 학습 MAE |
|---|---:|---:|---:|
| [재시작 전](docs/measurements/2026-12-24-profiles-before.json) | 8 / 7 | 1.867초 | 0.141초 |
| [재시작 후](docs/measurements/2026-12-24-profiles-after.json) | 8 / 8 | 1.150초 | 0.216초 |
| [다른 길이의 요청](docs/measurements/2026-12-24-profiles-mixed.json) | 8 / 8 | 1.048초 | 0.664초 |
| 합계 | 24 / 23 | 1.333초 | 0.349초 |

재시작 직전 학습 8건, 입력 256토큰, 출력 24토큰, MAE 140.874ms가 새 프로세스에서 그대로 복원됐다. 재시작 후 첫 요청이 기존 8개 표본으로 1.729초를 예측했고 실제 1.416초가 걸렸다. 첫 두 구간은 출력 예산 8·48·16·32를 번갈아 사용했지만 실제 입력 32토큰, 출력 3토큰으로 동일해 토큰 학습에 유리했다. 별도 혼합 길이 구간에서는 입력 31~119토큰, 출력 4~14토큰을 사용했다. 마지막 요청은 실제 6.983초, 학습 예측 6.813초, 기존 예측 6.925초로 기존 방식의 오차가 더 작았다.

Chrome에서 재시작 복원 8건, 누적 24건, 실제 입력 1048토큰 및 출력 116토큰, MAPE 73.2% → 13.1%를 확인했다. 같은 요청에서 큐 대기를 제외한 처리 시간을 비교했다. 한 CPU와 한 양자화 모델의 작은 표본이므로 다른 장치에서의 개선 폭은 확인하지 않았다. 전체 Go 테스트, vet, UI 및 시험 스크립트 문법 검사 통과. 회귀 테스트는 저장 순서, 복원, 64건 제한, 키 분리, 사용량 누락과 SSE 중단을 포함한다.

## 2026-12-25 · 워커 링크 측정과 Qwen3-8B 분할 실행

19580 게이트웨이와 동일 호스트의 CPU RPC 워커 3개를 실행했다. 각 워커의 RAM 한도는 3300 MiB로, 모델 단독 예약량 5499 MiB보다 작게 설정했다. 첫 실행의 개별 RTT가 Windows에서 0ms로 기록돼 24회 묶음 측정으로 변경했다. 측정값이 도착한 뒤 방향별 6개 후보를 모두 비교했다.

- [배치 당시 측정값](docs/measurements/2026-12-25-links.json)에서 cpu-2 → cpu-3를 선택했다. RTT 0.255575ms, 실효 업로드 357.04 MiB/s, 경계 16384바이트 가정으로 0.29934ms/토큰을 추정했다.
- [실제 추론](docs/measurements/2026-12-25-network-run.json)에서 cpu-2에 18층 2762 MiB, cpu-3에 18층과 출력 3249 MiB를 예약했다. 문맥 2048, 입력 31토큰, 출력 3토큰, 17 + 25 응답 42, HTTP 요청 시간 1.915초였다.
- Chrome에서 경로·배치·최신 측정값과 성능 프로파일의 동일 해시 표시를 확인했다. go test ./..., go vet ./..., JS 문법 검사 통과. 경로 선택과 만료 표본 제외, 동일 파일명 내용 변경 시 학습 키 및 벤치마크 분리를 테스트했다.
- 이번 실측 범위는 로컬 루프백과 공유 RAM이다. 별도 PC의 GPU 합산, 네트워크 최적화 전후 속도 개선은 검증하지 않았다.

## 2026-12-26 · KIKI OS 초안과 LAN 사전 확인

- 19680에 별도 게이트웨이와 19683에 Vulkan0 워커를 루프백으로 실행했다. [실제 화면](docs/measurements/2026-12-26-kikios.png)에서 VRAM 8,192 MiB 중 308 MiB 여유를 확인했다. 18층과 출력 예약 예상량 3,249 MiB에 2,941 MiB 부족했다. 제온 측 18층 예상량은 2,762 MiB다.
- Chrome 1360×960에서 GPU 18→9→18층 조작 시 3,249→2,124→3,249 MiB를 확인했다. 모바일 390×844에서 문서 폭은 390px이었다. go test ./... 및 go vet ./... 통과.
- 기존 게이트웨이 8개의 등록 워커는 모두 CHG-WORKS였다. 사용자 확인 결과 제온 접속 대상이 없다. 모델 파일 5,027,783,488바이트를 확인했으며 이번 시험에서는 모델을 적재하지 않았다. 실제 LAN 추론, RTT, 전송률, 병목은 미측정이다. 기존 프로세스는 중지하지 않았다.

## 2026-12-26 · KIKI LLM Gateway 운영 화면 전환

- 초안 전용 자산과 가상 클러스터를 제거하고 운영 UI의 모든 메뉴에 공통 레이아웃을 적용했다. [실행 화면](docs/measurements/2026-12-26-gateway.png)과 [모바일 화면](docs/measurements/2026-12-26-gateway-mobile.png)을 저장했다.
- 127.0.0.1:19880에서 Qwen3-8B Q4_K_M, 문맥 2048, 복제본 1개를 실행했다. 같은 PC의 cpu-02에 L0–17 2,762 MiB, cpu-01에 L18–35와 출력 3,249 MiB를 예약했다. local-rtx3070은 메모리 조회용으로 연결했고 해당 모델의 GPU 배치는 없었다. 제온 LAN 시험과 구분한다.
- Chrome에서 17 + 25 채팅 응답 42 확인. 게이트웨이 재시작 후 recovering → ready, 저장된 첫 대화 복원, 후속 스트리밍 응답 42와 누적 완료 1건, 0.03건/초 표시 확인. 처리율은 단건 시험의 30초 집계값이다.
- Go test ./... 및 go vet ./..., JS 구문 검사 통과. scripts/test_web_ui.mjs --navigation-only로 격리된 브라우저에서 인증, 12개 경로, 메뉴 검색, CPU 연결 및 모의 GPU 이탈 검사 통과. 실서비스 화면에는 모의 데이터가 없다. 최종 빌드의 실제 워커 3개와 모델 1개, 1360px 화면 경로별 표시 및 390px 운영 개요 폭 확인. 전체 다운로드·삭제·장애 주입 시나리오는 이번에 재실행하지 않았다.

## 2026-12-26 · 새 운영 화면 Chrome 회귀 시험

19880 서비스와 독립된 임시 게이트웨이, 실제 Windows CPU RPC, Chrome으로 시험했다. 공개 모델은 stories15M-q4_0.gguf (19,077,344바이트), 대형 모델은 로컬 Qwen3-8B Q4_K_M이다.

| 시나리오 | 관찰 결과 |
|---|---|
| 인증 및 탐색 | 관리자 인증 실패·성공, 12개 화면과 메뉴 검색, CPU 등록 및 모의 GPU 이탈 표시 통과 |
| 해시 검증 | 의도적으로 잘못된 SHA-256은 HTTP 422, 등록 항목과 예약 바이트 모두 0. 정상 공개 모델 다운로드 후 UI 재검증 통과 |
| 캐시 수명 | 실행 중 삭제 버튼 비활성, 종료 뒤 고정 해제, 개별 삭제, 재다운로드 후 목표 0 정리 통과 |
| 단일 모델 장애 | Qwen3-8B 스트리밍 첫 글자 뒤 시험 워커 강제 종료. 부분 응답 보존, 새 워커 연결 후 모델 자동 복구와 후속 채팅 통과 |
| 게이트웨이 재시작 | 워커 없이 재시작 후 지연 연결. Qwen3-8B 재예약 및 준비까지 약 39.98초, 저장된 두 번째 턴에서 이전 코드 회상 확인. 명시적으로 종료한 모델은 재시작 후 비어 있음 |
| 고정 복제본 | 순차 4건은 3/1 배정, 동시 2건은 각 1건 처리. 한 워커 중단 중 API와 UI 채팅 성공. 복귀 후 두 경로 사용, 게이트웨이 재시작 후 두 예약 복원, 종료 뒤 그룹 0개 |
| 스트리밍 전환 | Qwen3-8B 복제본 2가 4글자를 보낸 후 종료. 복제본 1로 전환, 기준 답변 116글자와 일치, 대화 한 턴 저장 |
| 자동 증감 | 기준 4건과 동시 16건 모두 성공, 최대 대기 15건. 18시 41분 05초 증설 준비, 07초 2개 가동, 40초 유휴 기준 20초 충족으로 1개 복귀. 화면 이력과 그룹 1개 확인 후 종료하고 0개 확인 |

초기 병렬 실행에서 복제본 준비와 채팅이 시간 초과돼 CPU 부하가 큰 시나리오를 분리했다. 자동 증감의 첫 비교 구간도 다른 시험과 겹쳐 성능 개선 수치로 해석하지 않는다. 순차 라우팅이 항상 균등하고 복구 직후 첫 요청이 반드시 복구 경로로 간다는 시험 가정을 수정했다. 스트리밍 시험은 UI의 실제 경로를 읽고 해당 시험 워커만 중단한다. go test -count=1 ./..., go vet ./..., node --check scripts/test_web_ui.mjs 통과.

### 추가 검증과 수정

- 감시 모드에서 자식 워커만 강제 종료했다. 감시 프로세스가 새 PID로 재기동했고 같은 워커 ID의 새 인스턴스에 예약 1건을 복원했다. 종료 직전부터 화면에 복구 성공이 나타날 때까지 5.915초였다. 이벤트 이력의 복구 완료와 후속 스트리밍 채팅도 통과했다.
- CPU 부하를 분리한 자동 증감 재시험에서 실제 요청 20/20건 완료, 최대 대기 15건을 확인했다. 모델별 비교 구간에서 1→2개 증설 후 처리량 7.303→4.486건/초, 처리 P95 0.17→0.46초가 기록돼 성능 저하 판정으로 2→1개 자동 반환했다. 같은 물리 CPU를 공유한 로컬 단기 시험이다. 첫 시험의 유휴 축소와 별개로 검증했다.
- 다중 모델 시험에서 동시 스트림, 큐 대기 후 완료, 한쪽 워커 장애 중 정상 모델의 기존 예약 유지와 추론, 원래 세션 재개, 게이트웨이 재시작 후 두 모델 복구와 개별 종료를 확인했다.
- 회귀 스크립트의 실행 여부 검사가 빈 화면 문구 ‘실행 중인 모델이 없습니다’도 참으로 판정했다. 모델 카드의 실제 상태 배지를 정확히 비교하도록 변경했다. 다운로드·검증·종료·삭제는 해당 화면에서 제어 요소의 활성 상태를 확인하며 수행한다. 바쁜 모델의 요청은 즉시 429를 기대하던 검사 대신 큐 진입과 완료를 확인한다.
- 시험 종료 후 19880 응답 HTTP 200, cpu-01, cpu-02, local-rtx3070 연결 및 Qwen3-8B ready를 확인했다. 운영 워커나 모델 캐시에는 장애를 주입하지 않았다.

## 2026-12-27 · 증설 비교 저장과 재시작 후 자동 보류

같은 CHG-WORKS 물리 CPU의 워커 2개, stories15M GGUF, 문맥 1024, 기본 1개 / 최대 2개로 시험했다. 19980 게이트웨이에서 순차 4건과 동시 16건을 재시작 전후 각각 실행했다. 요청당 출력 예산 512토큰, temperature 0, ignore_eos true를 사용했다.

| 비교 구간 | 표본 | 처리율(건/초) | 처리 P95 | 대기 포함 P95 |
|---|---:|---:|---:|---:|
| 증설 전 | 4 | 2.513 | 774 ms | 774 ms |
| 증설 후 | 4 | 1.124 | 1,520 ms | 5,373 ms |

- [최초 부하](docs/measurements/2026-12-27-scale-learn.json) 20건 성공, 최대 대기 15건. 처리율 약 55.3% 감소로 1→2→1개 자동 반환. 비교 이력 1개 저장.
- [재시작 후 부하](docs/measurements/2026-12-27-scale-restart.json) 20건 성공, 최대 대기 15건. 기존 기록을 그대로 복원하고 2026-12-28 00:50:00 KST까지 재증설을 보류했다. 추가 가동 이벤트 없이 복제본 1개, 예약 그룹 1개를 확인했다. 단기 표본이며 장기 성능 개선율은 측정하지 않았다.
- [Chrome 운영 화면](docs/measurements/2026-12-27-scale.png)에서 비교 수치, 공유 CPU 식별자, 보류 사유와 기한을 확인했다. 모바일 390px에서 문서 가로 폭은 390px이었다. 기존 19880 서비스는 유지했다.
- go test ./..., go vet ./..., JS 구문 검사 통과. 저장 복원, 다른 모델·문맥·장치·작업량 구분, 만료, 최신 성공 결과 우선, 손상 파일 보호와 대체 호스트 선택을 단위 시험했다.

## 2026-12-27 · 자동 보류 시간과 수동 제어 실부하 검증

기존 19880·19980과 분리한 20080 게이트웨이에서 실제 CPU 워커 2개가 같은 호스트를 공유했다. stories15M GGUF, 문맥 1024, 출력 예산 512, temperature 0으로 매회 순차 4건과 동시 16건을 보냈다. 처리율과 처리 P95는 증설 전후 각각 4건의 비교 구간 값이다.

| 단계 | 처리량 전→후 (건/초) | 처리 P95 전→후 | 결과 |
|---|---|---|---|
| [첫 증설](docs/measurements/2026-12-27-hold-learn.json) | 7.119 → 6.007 | 190 → 314 ms | 1회, 기본 2시간 |
| [Chrome 재시험](docs/measurements/2026-12-27-hold-retest.json) | 6.899 → 3.510 | 161 → 500 ms | 2회, 6시간 × 2 |
| [Chrome 수동 해제 후 증설](docs/measurements/2026-12-27-hold-release.json) | 6.883 → 4.710 | 151 → 417 ms | 3회, 6시간 × 4 |
| [게이트웨이 재시작](docs/measurements/2026-12-27-hold-restart.json) | 미증설 | 미비교 | 3건 복원, 복제본·예약 각 1개 유지 |

총 80/80건 성공, 최대 15건 대기. 재시작 후 2026-12-28 03:06:55 KST까지 보류 판정을 확인했다. [재시험 대기](docs/measurements/2026-12-27-hold-retest.png), [수동 해제](docs/measurements/2026-12-27-hold-release.png), [최종 화면](docs/measurements/2026-12-27-hold-view.png)을 Chrome에서 확인했다. 장기 만료를 기다리는 대신 단위 시험으로 시간 경계와 48시간 상한을 검사했다. go test -count=1 ./..., go vet ./..., JS 구문 검사 통과.

## 2026-12-27 · 버튼으로 즉시 부하 재시험

20180 시험 게이트웨이에 20080의 실측 이력을 복사했다. CHG-WORKS CPU 워커 2개, stories15M GGUF, 문맥 1024, 기본 1개와 최대 2개로 검증했다. 첫 시도는 512토큰 요청에서 73토큰만 반환돼 판정을 중단했다. 기존 보류와 예약 1개가 유지됐다. 이후 고정 출력 상한을 64토큰으로 낮추고 구간별 측정 수를 8개 이상으로 늘렸다.

| 시험 | 처리량 전→후 (건/초) | 처리 P95 전→후 | 결과 |
|---|---|---|---|
| [Chrome 버튼](docs/measurements/2026-12-27-probe-result.json) | 5.348 → 3.565 | 359 → 774 ms | 4회 연속 저하, 24시간 → 48시간 |
| [관리 API 재검증](docs/measurements/2026-12-27-probe-repeat.json) | 8.589 → 5.500 | 161 → 480 ms | 5회 연속 저하, 48시간 상한 적용 |

[실제 화면](docs/measurements/2026-12-27-probe-retest.png)에서 예열 3건과 측정 16건을 버튼만으로 실행했다. 두 번째 시험도 관리 API로만 요청했다. 두 시험 모두 사용자 요청 수 증가 없이 종료 후 복제본과 예약 그룹 각 1개를 확인했다. 같은 CPU에서 두 차례 모두 성능이 저하됐다. 성능 회복 시 자동 해제 경로는 단위 시험으로 검증했다. Go 전체 테스트와 vet, Web UI 및 회귀 스크립트 JS 구문 검사 통과. 합성 표본은 장문 실서비스 성능을 그대로 나타내지 않는다.

## 2026-12-27 · 보류 만료 후 유휴 자동 재시험

20280에 독립 게이트웨이를 실행하고, 이전에 같은 CPU에서 실제로 측정한 5회 연속 저하 기록의 사본에만 판정 시각과 만료 시각을 조정했다. 48시간 간격은 유지하고 최종 시험 시작 45초 후 기한이 도래하도록 설정했다. 시스템 시계 및 기존 서비스 이력은 변경하지 않았다. 시험 모델은 stories15M GGUF, 문맥 1024, 같은 호스트의 CPU 워커 2개다.

- [첫 시험](docs/measurements/2026-12-27-idle.json)에서 일반 요청 완료 후 20.194초에 재시도했다. 이전 수동 시험이 자동 시험으로 잘못 표시돼 원래 판정 출처와 현재 실행 방식을 분리했다.
- [최종 실측](docs/measurements/2026-12-27-idle-final.json)에서 만료 후 버튼 조작 없이 기준 측정이 시작됐다. 일반 채팅 요청 1건을 보내자 시험을 중단하고 요청에 응답했다. 완료 후 20.158초 뒤 다시 시험을 시작해 복제본을 추가하고 전후 각 8건을 비교했다.
- 처리량 4.127 → 1.376건/초, 처리 P95 451 → 2,170ms, 대기 포함 P95 1,938 → 5,812ms. 저하가 이어져 48시간 보류했다. 다음 실행 가능 시각은 2026-12-29 10:34:47 KST다. 시험 종료 후 예약 그룹 1개, 일반 완료 요청 1건을 확인했다.
- Chrome에서 [예정 시각](docs/measurements/2026-12-27-idle-schedule.png), [진행 상태](docs/measurements/2026-12-27-idle-running.png), [최종 결과](docs/measurements/2026-12-27-idle-result.png)를 확인했다. 실제 두 시험은 모두 저하 판정이다. 회복 판정 이후 자동 해제, 다른 모델의 대기열·활성 슬롯 차단, 유휴 시간 경계와 실패 후 재시도 기한은 단위 시험으로 검증했다.
- go test -count=1 ./..., go vet ./..., 운영 JS와 scripts/test_idle_probe.mjs 구문 검사 통과.

## 2026-12-27 · 동일 CPU 경합 해소 후 자동 재증설 (KST)

CHG-WORKS의 cycle-cpu-1·2에서 stories15M Q4_0을 elastic으로 실행했다. 각 단계의 처리량과 처리 P95는 복제본 1개와 2개의 비교 표본이다. 대기 포함 P95는 별도로 기록했다.

|단계|요청/초|처리 P95(ms)|대기 포함 P95(ms)|판정|
|---|---:|---:|---:|---|
|[경합](docs/measurements/2026-12-27-cycle-degrade.json)|3.283 → 3.344|333 → 561|333 → 2841|10:45:58 축소 및 2시간 보류|
|[유휴 자동 재시험](docs/measurements/2026-12-27-cycle-recover.json)|2.491 → 6.147|481 → 336|3212 → 1301|10:47:22 보류 자동 해제|
|[일반 요청 재유입](docs/measurements/2026-12-27-cycle-burst.json)|2.292 → 3.269|455 → 489|455 → 2569|10:47:50 증설 유지|

- 두 RPC를 논리 CPU 4에 고정하자 처리 P95가 68.5% 늘고 처리량 개선이 1.9%에 그쳐 1 → 2 → 1로 복귀했다. 이후 두 번째 RPC만 논리 CPU 12로 옮겼다.
- 격리 게이트웨이의 원본 상태를 보존하고 사본에서 Until만 10:47:16으로 앞당겨 재시작했다. 2시간 전체 대기는 생략했다. 수동 해제나 재시험 호출 없이 유휴 상태에서 예열 3건을 제외하고 양쪽 각 8건을 비교했다. 시험 복제본은 반납했다.
- 일반 부하는 단계마다 직렬 4건과 동시 24건으로 구성했다. 두 단계 모두 최대 23건 대기, 28/28 성공. 각 4건씩 비교한 재증설 표본에서 처리량 +42.6%, 처리 P95 +7.4%였다. 직렬 대비 동시 부하에서 대기 포함 지연은 증가했다. 재유입 요청은 각각 17건과 11건 처리했고 실패와 거절은 없었다. [유휴 20초 후](docs/measurements/2026-12-27-cycle-idle.json) 10:48:14에 1개로 정상 축소했다.
- 실제 UI [일정](docs/measurements/2026-12-27-cycle-schedule.png) · [진행](docs/measurements/2026-12-27-cycle-running.png) · [해제](docs/measurements/2026-12-27-cycle-result.png) · [재증설](docs/measurements/2026-12-27-cycle-burst.png)
- go test -count=1 ./... 및 go vet ./... 통과. 소형 모델과 짧은 표본에 한정한 동작 검증이다.

## 2026-12-27 · Qwen3-8B 실시간 보류 시험 (KST)

20480 전용 게이트웨이, 동일 Ryzen 7 5800X의 CPU RPC 2개, Qwen3-8B-Q4_K_M.gguf, elastic, 문맥 2048, 1~2개 복제본. 첫 부하는 8토큰 직렬 4건 후 동시 16건. [경합 시점 API 기록](docs/measurements/2026-12-27-qwen-long-degrade.json)에서 처리량 0.1206 → 0.0585건/초, 처리 P95 8.90 → 40.02초로 악화됐다. 완료 10건, 대기 한도 초과 10건(HTTP 429)으로 전체 성공 검사는 실패했다. 11:04:58 추가 복제본 반환, 17:04:58까지 6시간 보류. 두 번째 RPC의 CPU 선호도를 분리하고 실시간 만료를 관찰하기 시작했다.

### 6시간 경과 후 결과

- [자동 재시험](docs/measurements/2026-12-27-qwen-long-recover.json) 17:04:58 시작, 17:05:45 시험 복제본 적재 시작, 17:05:58 증설 후 측정, 17:06:30 자동 해제. 일반 요청 0건. 출력 14토큰, 전후 각 8표본, 처리량 0.196 → 0.293건/초(+49.3%), 처리 P95 5.28 → 7.25초(+37.3%). 처리량 증가가 10% 이상이라 지연 증가만으로 보류를 연장하지 않았다. 시험 복제본을 반납했다.
- [일반 요청 재유입](docs/measurements/2026-12-27-qwen-long-burst.json) 첫 부하의 대기 제한을 고려해 직렬 4건과 동시 10건으로 조정했다. 14/14 성공. 17:07:13 대기 9건에서 증설 시작, 17:07:28 가동, 17:07:39 유지 판정. 전후 각 4표본에서 0.236 → 0.354건/초(+49.9%), 처리 P95 4.31 → 4.81초, 대기 포함 P95 4.31 → 26.63초. 워커별 요청 카운터 증가량 10건과 4건. [17:08:03 유휴 축소](docs/measurements/2026-12-27-qwen-long-idle.json) 후 복제본 1개.
- 동일 호스트의 짧은 출력 시험이다. 시간대별 외부 부하가 통제되지 않아 첫 기준 성능과 6시간 뒤 기준 성능 차이를 코어 분리 효과로 단정할 수 없다.

[동일 부하 재검증](docs/measurements/2026-12-27-qwen-long-repeat.json)에서는 최초와 같은 직렬 4건과 동시 16건을 모두 처리했다. 워커별 13건과 7건, 처리량 0.2383 → 0.3386건/초(+42.1%), 처리 P95 4.23 → 5.16초, 대기 포함 P95 4.23 → 27.06초로 증설을 유지했다. 17:09:49 다시 1개로 축소했다. 일반 요청 누계 54건 중 완료 44건, 초기 거절 10건, 실행 실패 0건. 보류 해제 후 34/34 성공.

## 2026-12-27 · v0.11.0 Node Agent

Windows amd64, 20580 시험 게이트웨이. 19:10:05에 에이전트를 먼저 실행해 연결 거절을 확인했다. 19:10:06에 게이트웨이가 시작됐고 19:10:10에 자동 등록됐다. 인증 없는 노드 조회는 HTTP 401이었다.

- 19:10:15 표본에서 Ryzen 7 5800X 논리 CPU 16개, RAM 가용 41,969 / 전체 130,977 MiB, RTX 3070 한 장의 VRAM 가용 610 / 전체 8,192 MiB를 확인했다. 직후 nvidia-smi의 가용량은 611 MiB였다.
- 기존 recovery-worker.exe를 legacy-cpu로 실행해 stories15M을 적재했다. 에이전트만 중지하고 22초 뒤 노드 0대, 워커 인스턴스 불변, 채팅 8토큰 생성을 확인했다. 에이전트를 다시 실행하자 19:11:47에 노드 1대로 복귀했다.
- 브라우저에서 물리 노드와 연결 워커, RAM·VRAM, 워커 예약 534 MiB를 확인했다. GPU는 탐색만 수행했다. Go 1.24 전체 테스트, go vet, JavaScript 구문 검사와 Linux amd64 교차 빌드 통과. Linux 실기 및 비 NVIDIA 장치는 미검증이다.

## 2026-12-27 · v0.12.0 관리 워커 실측

Windows amd64, Ryzen 7 5800X와 RTX 3070 Vulkan0, 20680 게이트웨이에서 에이전트가 20683·20684 RPC 워커를 자동 실행했다. 브라우저에서 CPU 중지·시작과 GPU 제외·허용 후 재등록을 확인했다. 관리 모드에서 수동 그룹 API가 409를 반환해 실제 모델 API로 검증했다. 자동 GPU 배치에서 예약 한도에 여유분까지 차감하던 오류를 수정했다.

[최종 측정 JSON](docs/measurements/2026-12-27-agent012.json) 기준 RAM 상한 4,096 MiB와 GPU당 512 MiB 초과 요청은 각각 503이었다. stories15M 두 인스턴스가 RAM 534 MiB와 VRAM 150 MiB를 예약했다. 실행 중 중지는 양쪽 모두 409였다. 두 워커를 동시에 강제 종료한 뒤 7.74초에 새 인스턴스 두 개가 등록되고 11.64초 이내에 두 모델 모두 ready를 확인했다. 워커별 재시작과 모델별 복구가 각각 1회였다. 장애 전후 각각 양쪽 모두 8토큰을 생성했다. 모델 삭제 후 두 예약이 0 MiB였다.

Go 전체 테스트, vet, JS 구문 검사와 Linux amd64 교차 빌드가 통과했다. 실제 측정은 단일 Windows 호스트에서 수행했다.

## v0.13.0 · 로컬 검증 [JSON](docs/measurements/2026-12-27-agent013.json)

Windows Ryzen 5800X와 RTX 3070에 stories15M.gguf 복제본 2개를 배포했습니다. 전송 1회, 파일 1개(19,077,344바이트), 사용 중 삭제 HTTP 409를 확인했습니다. 에이전트 자식 강제 종료 후 재등록 1.574초, 두 복제본 복구 9.357초로 추가 전송은 없었습니다. 장애 전후 각각 8토큰 요청 2건이 성공했습니다. 진행 중 스트림 연속성은 측정하지 않았습니다.

게이트웨이와 에이전트 재시작 후 CPU 중지·2스레드·2,048 MiB와 GPU 제외가 유지됐습니다. UI에서 두 워커를 온라인으로 복원하고 캐시 18.2/128 MiB와 노드별 배포 선택을 확인했습니다. Rocky 9 Podman에서는 등록만 검증했습니다. Go 전체 테스트, vet, JS 구문 검사를 통과했습니다.

## v0.14.0 · 2026-12-28 Podman 실측

Rocky 9 WSL2, rootless Podman 5.8.2에서 stories15M.gguf를 CPU와 RTX 3070 CUDA0에 각각 배포했습니다. 요청별 입력 32토큰, 출력 8토큰이었습니다. WSL 라이브러리만 연결하면 CUDA 초기화가 실패해 /usr/lib/wsl 전체를 읽기 전용으로 연결했습니다. CUDA0에 레이어가 배정됐고 Flash Attention은 CPU로 처리됐습니다.

- CPU 이미지와 WSL GPU 이미지 각각 강제 종료 후 systemd 재시작 1회와 추론 성공을 확인했습니다.
- 두 서비스를 중지한 뒤 게이트웨이를 먼저 시작하고 3초 뒤 에이전트를 시작했습니다. 두 모델이 캐시에서 복구되고 각 8토큰을 생성했습니다. 이후 컨테이너 강제 종료 후에도 두 워커 모두 ready, 누적 복구 각 2회였습니다.
- 사용자 default.target에 두 서비스가 연결됐고 Linger=yes였습니다. 호스트 재부팅은 수행하지 않았습니다.
- Windows 별도 시험에서도 CPU·Vulkan0 에이전트 자식 종료 후 두 복제본이 복구됐습니다. Go 전체 테스트와 vet, JS 구문 검사를 통과했습니다.

## v0.15.0 · 2026-12-28 · 실제 RPC 분할

로컬 HTTP 저장소의 ZIP을 자동 다운로드했습니다. stories15M.gguf(6층), 컨텍스트 1,024, 출력 상한 8토큰을 사용했습니다.

| 환경 | 런타임 | RPC 배치 | 생성 |
|---|---|---|---|
| Windows 네이티브 | b9354 | CPU 3 + Vulkan0 3 | 8토큰 |
| Rocky 9 WSL2 Podman | b13728, 3aac6b710 | CPU 3 + CUDA0 3 | 8토큰 |

RTX 3070 한 대에서 환경별로 별도 시험했습니다. Linux는 공식 이미지와 같은 커밋으로 ggml-rpc-server와 libggml-rpc.so를 빌드해 추가했습니다. v0.15.0 이미지로 컨테이너를 교체한 뒤에도 저장 모델이 복구됐고 8토큰을 생성했습니다. 시험용 게이트웨이는 컨테이너 안에서 별도로 시작했습니다.

Windows 관리 API에서 사용 중 변경 HTTP 409, b9354 → b9354-r2 업데이트, 잘못된 해시 거부 및 기존 버전 유지, b9354 롤백과 재시작 후 재추론을 확인했습니다. r2는 같은 빌드의 경량 패키지입니다. 전체 Go 테스트, vet, JS 및 셸 구문 검사 통과.

## v0.16.0 · 2026-12-28 · 중앙 배포 실측 [JSON](docs/measurements/2026-12-28-registry016.json)

독립된 두 게이트웨이에서 각각 에이전트 1개와 워커 2개를 실행했습니다. stories15M.gguf, 컨텍스트 1,024, 입력 32토큰으로 시험했습니다.

| 환경 | 적용 순서 | RPC 레이어 | 생성 토큰 |
|---|---|---|---|
| Windows 네이티브 | b9354 → b9354-r2 → b9354 | CPU 3 + Vulkan0 3 | 8 / 8 / 8 |
| Rocky 9 WSL2 Podman | b13728 → b13728-r2 → b13728 | CPU 3 + CUDA0 3 | 8 / 8 / 8 |

각 단계에서 두 워커가 대상 SHA-256으로 재등록됐는지 확인했습니다. 두 환경 모두 모델 사용 중 변경은 HTTP 409로 차단됐습니다. r2는 같은 upstream 빌드를 재패키징한 배포판입니다. 초기 포트 충돌은 전용 포트로 분리하고 Podman 기동 시 게이트웨이가 응답할 때까지 기다린 뒤 시험했습니다. Go 전체 테스트와 vet, JS 구문 검사가 통과했습니다.

Chrome의 워커 현황에서도 b9354-r2 적용과 이전 버전 롤백을 실행했습니다. 검증 중 호환 0/1, 복원 후 호환 1/1과 원래 해시, CPU·Vulkan0 온라인을 확인했습니다. 호환 표시와 워커 온라인 상태는 별도로 갱신됩니다.

## v0.17.0 · 2026-12-28 · 서로 다른 llama.cpp 빌드 실측 [JSON](docs/measurements/2026-12-28-rpc017.json)

Windows 네이티브(21781)와 Rocky 9 WSL2 Podman(21780)에서 b9354와 b9400의 양방향 검사가 모두 성공했습니다. b8200은 자체 조회에 성공했지만 b9354와 양방향 조회에 실패해 차단됐습니다.

| 환경 | 자동 복귀 후 b9354 | 정상 적용 b9400 | 수동 복귀 b9354 |
|---|---|---|---|
| Windows CPU 3층 + RTX 3070 Vulkan 3층 | 8토큰 | 8토큰 | 8토큰 |
| Podman CPU RPC 6층 | 8토큰 | 8토큰 | 8토큰 |

별도 시험용 GGUF 복사본만 손상시켜 후보 버전에서 시험 서버가 종료되도록 했습니다. 두 환경 모두 자동 복귀한 뒤 원본 stories15M.gguf로 생성했습니다. 정상 전환에서는 1토큰 시험과 별도 입력 32토큰·출력 8토큰 요청을 확인했습니다. 실제 빌드 지문은 b9354-9777256c3 및 b9400-c8914ad4f입니다.

Windows 수동 복귀 첫 시도에서 디렉터리 이름 변경 실패로 b9400이 자동 복원됐습니다. 제한된 재시도 추가 후 재시작 시 5건의 기록을 확인하고 수동 복귀에 성공했습니다. Podman도 컨테이너 교체 후 이력과 추론을 확인했습니다. Go 전체 테스트, vet, JS 구문 검사를 통과했습니다.
