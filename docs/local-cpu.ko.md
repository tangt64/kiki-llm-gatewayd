# P0-2 · 로컬 CPU와 CPU 워커의 단일 모델 추론

2026-12-17 · [진행 기록](../PROGRESS.md) · [재현 스크립트](../scripts/bench_local.py)

## 환경과 판정 범위

- Windows 11 Pro, Ryzen 7 5800X, 시스템 RAM 약 128 GiB, RTX 3070 8 GiB 한 장. 설치된 [llama.cpp b9354](https://github.com/ggml-org/llama.cpp/releases/tag/b9354)와 Vulkan을 사용했다.
- [Qwen3-8B Q4_K_M](https://huggingface.co/Qwen/Qwen3-8B-GGUF/blob/main/Qwen3-8B-Q4_K_M.gguf) 한 파일을 공통으로 사용했다. 서버 B에는 접속하지 않았다. RPC 워커도 같은 5800X의 CPU와 RAM을 사용한다.
- 시험 중 기존 사용자 작업을 유지했다. GPU 가용량이 작고 부하 변동이 커서 GPU 전체 적재를 시도하지 않았다. **각 모드의 작동 여부와 관측 속도**를 기록하는 시험이다. 모드 사이의 성능 차이에는 동시 부하와 메모리 배치 변화도 포함된다.

## 1. CPU 기준 성능

[llama-bench 원본 수치](measurements/2026-12-17-llama-bench-cpu.json)에서 GPU 레이어 0개, 장치 `none`, 호스트 연산 오프로딩 비활성화를 확인했다. 장치 정보에 Vulkan이 기재돼 있어도 이 시험의 추론은 CPU가 담당했다.

| 처리 단계 | 입력 또는 출력 길이 | 3회 평균 | 표준편차 |
|---|---:|---:|---:|
| 프롬프트 처리 | 128토큰 | 39.48토큰/초 | 5.76토큰/초 |
| 토큰 생성 | 32토큰 | 5.06토큰/초 | 0.09토큰/초 |

두 단계를 각각 측정한 합성 벤치마크다. 실제 대화에서 사용자에게 첫 글자가 보이기까지의 시간은 아래 HTTP 시험으로 확인했다.

## 2. 스트리밍 대화 시험

서버 문맥 4,096토큰, 동시 요청 1개, FP16 KV, CPU 8스레드, 배치 128, 마이크로배치 64, 온도 0, 추론 과정 출력과 프롬프트 캐시를 끈 상태에서 실행했다. 모델 적재 후 첫 질문인 `17 + 25`의 정답 `42`를 확인하고, 짧은 입력과 배경 문장을 추가한 입력으로 동일한 수열 생성을 요청했다. 입력은 각각 32토큰과 288토큰, 출력은 24토큰이다.

| 반복 레이어 배치 · 측정 파일 | 입력별 반복 | 입력 32토큰 · 첫 글자 | 생성 속도 | 입력 288토큰 · 첫 글자 | 생성 속도 |
|---|---:|---:|---:|---:|---:|
| [CPU 직접 실행](measurements/2026-12-17-cpu.json) | 3회 | 0.81초 | 4.89토큰/초 | 7.56초 | 4.28토큰/초 |
| [CPU 35층 + CPU 워커 1층](measurements/2026-12-17-rpc-one.json) | 3회 | 0.85초 | 3.51토큰/초 | 6.94초 | 3.47토큰/초 |
| [CPU 워커 36층](measurements/2026-12-17-rpc-cpu.json) | 3회 | 2.08초 | 2.20토큰/초 | 12.81초 | 2.50토큰/초 |
| [CPU 35층 + GPU 1층](measurements/2026-12-17-hybrid.json) | 3회 | 1.99초 | 1.83토큰/초 | 20.12초 | 3.40토큰/초 |
| [CPU 워커 35층 + GPU 1층](measurements/2026-12-17-rpc-hybrid.json) | 1회 | 1.32초 | 3.06토큰/초 | 11.35초 | 5.03토큰/초 |

앞의 네 구성은 3회 중앙값이다. 마지막 구성은 GPU를 다른 작업이 사용하고 있어 연결과 출력 확인용으로 한 번만 측정했다. 다섯 구성 모두 산술 정답을 반환했고 26개의 스트리밍 요청에서 같은 수열이 나왔다. 이 결과는 시험 입력에 대한 확인이며 일반적인 답변 품질 평가로 해석하지 않는다.

첫 글자 시간은 클라이언트가 요청을 보내기 직전부터 첫 번째 비어 있지 않은 텍스트 조각을 받을 때까지다. 모델 시작과 적재 시간은 포함하지 않는다. 생성 속도는 해당 요청에서 llama.cpp가 보고한 `predicted_per_second`다. 중앙값은 지표마다 따로 구했다.

### 실제 배치 확인

- **CPU 직접 실행** — 36개 반복 레이어와 출력층이 CPU에 배치됐고 KV 캐시는 576 MiB였다.
- **반복 레이어 하나만 CPU 워커에 배치** — 로컬 CPU가 0–34번, 워커가 35번을 담당했다. 워커에 모델 버퍼 116.95 MiB와 KV 16 MiB가 할당됐다. 이때 짧은 입력의 첫 글자까지 0.85초가 걸렸다. 24토큰을 모두 받는 데 걸린 시간은 CPU 직접 실행 5.72초, 한 레이어 전송 7.69초였다.
- **CPU 워커에서 전체 반복 레이어 실행** — 워커의 KV는 576 MiB다. 짧은 입력의 생성 속도가 1.72–4.93토큰/초로 변동해, 한 번의 측정으로 RPC 비용을 고정된 비율로 추정하기 어렵다.
- **Vulkan 부분 분할** — 로컬 CPU 또는 CPU 워커에 반복 레이어 35개와 KV 560 MiB를, RTX 3070에는 반복 레이어 1개와 KV 16 MiB를 배치했다. 두 경우 모두 `output.weight`는 호스트 메모리인 `Vulkan_Host`에 두었다. GPU 모델 버퍼 116.95 MiB, KV 16 MiB, 연산 버퍼 36.50 MiB는 엔진 로그에서 확인한 값이다. 이 합계에 드라이버 등 전체 VRAM 사용량이 포함되지는 않는다.

이 버전은 CPU를 노출한 RPC 장치도 GPU 오프로딩 개수에 포함해 표시한다. 따라서 `offloaded 37/37 layers to GPU` 한 줄만으로 물리 GPU에 전부 올라갔다고 판단할 수 없다. 워커의 CPU 이름, 레이어 로그, 장치별 KV 및 모델 버퍼를 함께 확인했다.

### 추가 측정 · GPU 반복 레이어 0–3개

Qwen3-8B의 반복 레이어 36개 중 0–3개를 RTX 3070에 적재했다. GPU 배치에서도 출력 가중치는 호스트 메모리에 유지했다. 각 설정에서 입력 32토큰과 288토큰을 두 번씩 처리했고, 출력은 요청당 24토큰이었다. 아래는 중앙값이다.

| CPU / GPU 레이어 | 입력 32토큰 첫 글자 | 생성 토큰/초 | 입력 288토큰 첫 글자 | 생성 토큰/초 |
|---|---:|---:|---:|---:|
| [36 / 0](measurements/2026-12-17-sweep-0.json) | 1.21초 | 3.53 | 7.38초 | 4.95 |
| [35 / 1](measurements/2026-12-17-sweep-1.json) | 1.50초 | 2.18 | 15.95초 | 2.33 |
| [34 / 2](measurements/2026-12-17-sweep-2.json) | 2.11초 | 2.29 | 16.15초 | 2.11 |
| [33 / 3](measurements/2026-12-17-sweep-3.json) | 1.53초 | 1.95 | 14.15초 | 3.53 |

시작 전 가용량은 배치별로 NVIDIA 606–1,059 MiB, Vulkan 902–937 MiB였다. 3레이어 배치에서 모델·KV·연산 GPU 버퍼는 약 435 MiB였다. 기존 작업의 부하가 바뀌는 상태에서 CPU 단독의 짧은 입력 생성 속도도 2.05–5.01토큰/초로 달라졌다. 이번 조건에서는 CPU 단독이 두 입력 모두 가장 빨랐다. 더 큰 분할과 전체 GPU 적재는 유휴 VRAM을 확보한 뒤 비교한다.

기존 재현 명령의 `hybrid` 모드에 `--gpu-layers 1`, `--gpu-layers 2`, `--gpu-layers 3`을 각각 지정하면 같은 배치를 실행할 수 있다.

## 3. 구형 제온 서버에 적용할 때

‘제온 2세대’만으로 정확한 모델과 속도를 정할 수 없다. 예를 들어 [Xeon E5-2690 v2](https://www.intel.com/content/www/us/en/products/sku/75279/intel-xeon-processor-e52690-v2-25m-cache-3-00-ghz/specifications.html)는 DDR3와 AVX를 지원한다. [2세대 Xeon Scalable Gold 6230](https://www.intel.com/content/www/us/en/products/sku/192437/intel-xeon-gold-6230-processor-27-5m-cache-2-10-ghz/specifications.html)은 DDR4와 AVX2·AVX-512를 지원한다. 두 제품은 구분을 위한 예시이며 실제 서버 모델은 미확인이다.

1. **용량이 목적이면** 로컬 GPU와 RAM으로 모델이 들어가는지 먼저 본다. 로컬 RAM도 부족할 때 원격 CPU에 일부 레이어를 맡기면 실행 가능한 모델 크기를 늘릴 여지가 있다.
2. **속도가 목적이면** [레이어 분할](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/multi-gpu.md)에서 한 토큰마다 원격 CPU의 연산과 전송을 기다리는 비용을 포함한다. 로컬에서 처리하던 구간보다 원격 처리와 통신의 합이 길면 생성은 느려진다. 루프백 결과를 실제 서버 속도로 환산할 수 없다.
3. **서버 접속이 가능해지면** 정확한 CPU 모델, 소켓 수, RAM 채널과 가용량을 확인한다. 같은 GGUF로 서버 CPU 단독 처리 속도를 먼저 재고, 유선망에서 원격 레이어를 소수만 배정해 로컬 실행과 비교한다. 느리면 모델 저장소나 게이트웨이 관리 호스트로 활용한다.

## 4. 재현 방법

아래는 Windows PowerShell에서 프로젝트 루트를 기준으로 실행하는 예다. 모델은 기존 캐시를 재사용한다. Python 3.9 이상과 b9354 실행 파일이 필요하다. 결과를 보존하도록 스크립트가 기존 출력 파일 덮어쓰기를 거부한다.

```powershell
$model = Join-Path $HOME '.cache/huggingface/hub/models--Qwen--Qwen3-8B-GGUF/snapshots/7c41481f57cb95916b40956ab2f0b139b296d974/Qwen3-8B-Q4_K_M.gguf'
llama-bench.exe -m $model -dev none -ngl 0 -nopo 1 -p 128 -n 32 -t 8 -b 128 -ub 64 -r 3 -o json

python.exe -B scripts/bench_local.py $model cpu --out cpu.json
python.exe -B scripts/bench_local.py $model rpc-cpu --out rpc-cpu.json
python.exe -B scripts/bench_local.py $model rpc-one --out rpc-one.json
python.exe -B scripts/bench_local.py $model hybrid --out hybrid.json
python.exe -B scripts/bench_local.py $model rpc-hybrid --repeats 1 --out rpc-hybrid.json
```

스크립트는 로컬 HTTP 서버와 필요한 CPU 워커만 임시로 실행하고 종료한다. `gpu` 모드는 여유 메모리를 확인한 뒤 별도로 실행하는 전체 GPU 적재용이다. RPC는 격리된 신뢰 환경에서만 사용한다. [업스트림 주의 사항](https://github.com/ggml-org/llama.cpp/blob/b9354/tools/rpc/README.md)
