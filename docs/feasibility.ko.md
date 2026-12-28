# 여러 PC의 GPU로 대형 LLM 하나를 실행할 수 있는가?

2026-12-17 · [kiki-llm-gatewayd](../README.md) · 공개 문서, 소스 코드와 제3자 실험 검토

**가능하다.** 한 모델의 연속된 레이어를 여러 컴퓨터의 GPU에 나눠 배치하면, 각 GPU의 메모리 한도를 넘는 모델도 실행할 수 있다. 한 장치가 맡을 레이어와 작업 버퍼가 그 장치에 들어가야 하며, 모든 참여 장치가 해당 모델과 양자화 연산을 지원해야 한다. 이 문서의 수치는 외부 실험 또는 계산 예시다. [로컬 장비 조사 결과](../PROGRESS.md)는 별도로 기록했으며 두 GPU의 분할 추론은 아직 측정하지 않았다.

## 1. 공개 실험에서 확인한 범위

| 작성자와 구성 | 보고된 결과 | 프로젝트에 주는 의미 |
|---|---|---|
| [Ollama Cluster](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx) · Linux RTX A4500, Mac M2 Max와 M1 Air | `deepseek-r1:70b` Q4_K_M, 32K 문맥 설정에서 세 장치에 81개 층을 배치하고 약 3.41토큰/초를 기록했다. | 서로 다른 제조사와 운영체제를 묶어 단일 GPU에 들어가지 않는 모델을 실행한 사례다. 각 조건당 한 번 측정한 값이다. |
| [같은 프로젝트의 배치 실험](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx#placement-study-october-2026) · RTX A4500과 Intel MacBook Pro의 AMD Radeon Pro(Vulkan) | `gemma4:31b-it-qat`에서 가용 메모리 비례 배치 시 1.1토큰/초, A4500에 85%를 배정하면 4.4 ± 0.5토큰/초를 보고했다. | NVIDIA와 AMD를 함께 쓴 근거다. AMD 측에는 특정 Mac과 Vulkan을 사용했다. 다른 Radeon·OS·드라이버 조합은 별도 검증이 필요하다. |
| [Netferencer](https://github.com/mpesce/netferencer) · Windows PC 3대, NVIDIA 8 + 8 + 6 GB, 기가비트 이더넷 | Qwen3-Coder-30B-A3B-Instruct Q4_K_M을 실행했다. 4K 문맥, FP16 KV에서 약 30토큰/초를 보고했다. | 서로 다른 세대의 GPU를 유선 LAN에서 활용한 사례다. 일부 전문가만 활성화하는 MoE 모델의 속도를 일반 32B 밀집 모델에 적용할 수 없다. |
| [Metal과 CUDA의 10GbE 실험](https://github.com/kjaiswal/llama-cpp-distributed-benchmarks) · M2 Ultra와 DGX Spark | 한 대에도 들어가는 Qwen2.5-72B Q4_K_M의 생성 속도가 단독 11.1토큰/초에서 두 대 분할 시 5.9토큰/초로 떨어졌다. | 용량 확대와 생성 속도 개선을 분리해서 측정해야 한다. |

**70B 결과를 읽을 때 주의할 점**이 있다. 위 첫 보고서의 4K 설정에서 가장 빠른 5.58토큰/초는 원격 장치 한 대만 사용하고 81개 층 중 3개를 CPU에 남긴 결과다. 32K 설정에서는 원격 장치 두 대를 모두 사용했다. 문맥 설정값과 실제 입력 길이도 구분해야 한다. 이 사례의 질문은 짧았다. [원본 표와 각주](https://github.com/borism/ollama-cluster/blob/main/docs/cluster-benchmarks.mdx)

## 2. 오픈소스 선택

### 단일 모델 분할을 직접 다루는 프로젝트

| 프로젝트 | 역할과 제약 | 판단 |
|---|---|---|
| [llama.cpp RPC](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md) · MIT | 한 호스트가 로컬 GPU와 여러 원격 장치에 가중치와 KV 캐시를 배치한다. 장치별 백엔드와 분할 비율을 지정할 수 있다. RPC는 실험 단계다. | **첫 재현 실험의 기준 엔진.** 장치별 동작과 실패 원인을 직접 관찰할 수 있다. |
| [Ollama Cluster](https://github.com/borism/ollama-cluster) · MIT | Ollama의 별도 포크다. LAN 탐색, 가용량 보고, llama.cpp RPC를 이용한 이기종 분할을 구현했다. 조사 시점에 Windows 빌드는 제공하지 않는다. | **기능이 가장 가까운 비교 대상.** 자동 배치와 수동 최적화의 차이를 재현한다. 일반 Ollama 설치만으로 이 포크의 기능이 생기지 않는다. |
| [LocalAI Model-split](https://localai.io/docs/administration/p2p-model-split/) · MIT | 하나의 서버에 llama.cpp RPC 또는 MLX 워커를 붙인다. 독립 서버에서도 사용할 수 있고 워커 구성이 바뀌면 모델 재적재가 필요하다. | 워커 페어링과 관리 기능을 평가한다. 일반 Distributed Mode를 먼저 구성할 필요가 없다. |
| [gpupool](https://github.com/longduongbao29/gpupool) · MIT | 가용 VRAM을 측정해 하나 또는 여러 서버에 GGUF 레이어를 배치하고 추론 프로세스를 관리한다. 설치 문서는 NVIDIA 드라이버와 컨테이너 도구를 요구한다. | NVIDIA 여러 대의 배치 계획 및 메모리 추정 방식 참고. |
| [prima.cpp](https://github.com/OpenCPIL/prima.cpp) · MIT | 서로 다른 장치의 CPU, GPU, RAM과 저장장치를 활용하는 링 구조를 제안한다. README의 시험 구성에는 Mac과 Linux가 포함된다. | RPC의 주 호스트 경유 비용이 병목이 되거나 시스템 RAM까지 활용해야 할 때 비교한다. |
| [exo](https://github.com/exo-explore/exo) · Apache-2.0 | 장치를 발견하고 연결 상태에 따라 모델을 나눈다. 현재 README에 따르면 Mac과 Linux는 MLX 빌드가 달라 같은 클러스터에 참여할 수 없다. | 같은 빌드를 사용할 수 있는 Apple Silicon 장비 여러 대에 적합한 후보다. |

### 1차 조사에서 검토한 관리 도구

- [GPUStack](https://docs.gpustack.ai/latest/user-guide/model-deployment-management/)은 모델 배포와 GPU 선택, 복제본 관리에 유용하다. 문서상 워커 간 분산 옵션은 vLLM, SGLang, MindIE에 해당한다. [2.x의 공식 워커는 Linux 전용](https://docs.gpustack.ai/latest/migration/)이다. 서로 다른 제조사의 임의 GPU 조합을 지원한다고 볼 근거는 부족하다.
- [LocalAI Distributed Mode](https://localai.io/docs/administration/distributed-mode/)는 인증과 PostgreSQL을 사용하는 워커 배치 기능이고 [Federation](https://localai.io/docs/administration/federation/)은 여러 서버에 요청을 분배한다. 단일 모델의 용량 확대에는 위의 Model-split을 평가한다. [Windows 워커](https://localai.io/docs/start/install/windows/)는 지원 백엔드를 따로 확인한다.
- [Olla](https://thushan.github.io/olla/)는 기존 엔진에 대한 요청 라우팅과 장애 전환에 적합하다. [Flock](https://github.com/llmpy/flock)은 Go 기반 게이트웨이와 llama.cpp RPC 연동을 검토할 수 있는 베타 프로젝트다. [llmfit](https://github.com/AlexsJones/llmfit)은 장치별 모델 용량 추정에 참고한다.
- [llama.cpp 라우터](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/server/README.md)의 모델 관리 API와 Ollama의 [다운로드](https://docs.ollama.com/api/pull)·[실행 상태](https://docs.ollama.com/api/ps) API는 추후 모델 관리 기능에 활용할 수 있다. 첫 실험에서는 단일 모델을 명시적으로 실행해 실제 장치 배치를 확인한다.

## 3. GPU 메모리 예산

### 가중치와 KV 캐시

GGUF 파일 크기는 최초 추정에 쓰는 근삿값이다. 실행 시에는 CPU에 남는 입력 임베딩, 가중치 재배열, 패딩, 장치 드라이버와 연산 버퍼 때문에 파일 크기와 전용 VRAM 사용량이 달라진다. 메모리 수치는 1 GiB = 1,073,741,824바이트로 환산했다.

| 모델과 Q4_K_M 파일 | 파일 크기 | 반복 레이어 | FP16 KV 4,096토큰 | FP16 KV 8,192토큰 | 파일 + 4,096토큰 KV |
|---|---:|---:|---:|---:|---:|
| [Qwen3-14B](https://huggingface.co/Qwen/Qwen3-14B-GGUF/blob/main/Qwen3-14B-Q4_K_M.gguf) | 약 9.0 GB ≈ 8.38 GiB | 40 | 0.625 GiB | 1.25 GiB | 약 9.01 GiB |
| [Qwen3-32B](https://huggingface.co/Qwen/Qwen3-32B-GGUF/blob/main/Qwen3-32B-Q4_K_M.gguf) | [19,762,149,024바이트](https://huggingface.co/Qwen/Qwen3-32B-GGUF/raw/main/Qwen3-32B-Q4_K_M.gguf) ≈ 18.40 GiB | 64 | 1 GiB | 2 GiB | 약 19.40 GiB |

두 모델 모두 KV 헤드 8개, 헤드 차원 128이다. 키와 값을 FP16으로 저장하고 시퀀스 하나가 전체 문맥을 사용하는 조건에서 계산했다. [14B 설정](https://huggingface.co/Qwen/Qwen3-14B/raw/main/config.json) · [32B 설정](https://huggingface.co/Qwen/Qwen3-32B/raw/main/config.json) · [KV 할당 소스](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/src/llama-kv-cache.cpp)

```text
KV 바이트 = 2(K와 V) × 반복 레이어 수 × 토큰 수 × KV 헤드 수 × 헤드 차원 × 원소 바이트
레이어당 KV = 2 × 4,096 × 8 × 128 × 2 = 16 MiB
32B 전체 KV = 64 × 16 MiB = 1 GiB
장치별 필요량 ≈ 담당 가중치 + 담당 KV + 연산 버퍼 + 기타 할당
장치별 예산 = 실행 직전 가용 메모리 − 사용자 작업용 여유분
```

이 계산은 위 두 모델과 해당 캐시 형식에 한정한다. 문맥을 32,768토큰으로 늘리면 32B의 KV만 8 GiB다. 모델 가중치를 4비트로 양자화하더라도 KV 자료형은 별도로 설정한다. 여러 시퀀스를 처리할 때는 엔진이 실제로 예약하는 전체 캐시 크기를 다시 확인한다.

### 보유 장비에 적용하는 예

다음 숫자는 **실행 직전 가용 메모리**를 가정한다. 장치마다 1 GiB를 사용자 작업에 남기는 가상의 정책이다. 표시 용량이 같은 GPU라도 이미 화면 출력이나 다른 프로그램에 쓰는 메모리가 있으면 실제 예산은 줄어든다.

| 가용량 조합 | 여유분 차감 후 예산 | 목표 모델 · 4,096토큰 | 파일과 KV 차감 후 | 판단 |
|---|---:|---|---:|---|
| 8 + 8 GiB | 14 GiB | 14B | 약 4.99 GiB | 두 장치 분할의 첫 시험 후보 |
| 12 + 8 GiB | 18 GiB | 32B | 약 −1.40 GiB | 이 조건에서는 여유가 부족할 가능성이 높다. |
| 12 + 12 GiB | 22 GiB | 32B | 약 2.60 GiB | 출력층과 장치별 작업 버퍼를 확인한다. |
| 12 + 8 + 6 GiB | 23 GiB | 32B | 약 3.60 GiB | 세 장치 배치와 추가 통신 비용을 함께 검증한다. |

합계가 양수여도 특정 장치의 메모리가 부족할 수 있다. 실제 사용자 여유분과 연산 버퍼는 각각 측정한다. [장치 순서와 레이어 수 계산](../ARCHITECTURE.md)을 참고한다. 14B의 8.38 GiB는 배포처가 반올림한 9 GB를 환산한 값이다.

## 4. 네트워크 병목과 비용

- **처음 적재할 때** — 원격으로 보내는 가중치가 8 GiB라면 이상적인 전송 시간은 1 Gbit/s에서 약 68.7초, 2.5 Gbit/s에서 27.5초, 10 Gbit/s에서 6.9초다. 디스크, 직렬화와 프로토콜 비용은 별도다. [RPC 텐서 캐시](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)는 반복 적재 시 전송량을 줄인다.
- **입력을 처리할 때** — 두 Qwen 모델의 은닉 차원은 5,120이다. 경계 하나에서 토큰마다 FP32 벡터 하나를 보낸다고 가정하면 토큰당 20 KiB, 4,096토큰이면 80 MiB다. 실제 자료형, 분할 수, 추가 텐서와 호스트 경유에 따라 달라진다. 전체 네트워크 트래픽의 예측값으로 쓰지 않는다.
- **토큰을 생성할 때** — 앞쪽 레이어의 계산을 기다려야 다음 구간을 실행할 수 있다. 한 요청의 토큰당 시간은 각 구간의 연산 시간, 전송과 동기화 시간, 샘플링 시간을 합쳐 추정한다. 느린 GPU를 추가하거나 원격 구간을 늘리면 생성 속도가 떨어질 수 있다. [레이어 분할과 텐서 분할의 차이](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/docs/multi-gpu.md)
- **비용을 비교할 때** — 주 호스트가 GPU와 시스템 RAM을 함께 쓰는 대조군을 둔다. 같은 요청 묶음에서 켜 둔 모든 장비의 전력량을 더하고 성공적으로 생성한 토큰 수로 나눈다. 유휴 전력과 재적재 시간도 별도로 기록한다. 기존 유선망에서 병목을 측정한 후 네트워크 장비 구매를 판단한다.

## 5. 남은 위험과 대응

| 위험 | 확인 또는 대응 |
|---|---|
| 원격 장치가 CPU로 동작 | [서버는 GPU가 없을 때 CPU를 노출할 수 있다.](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/rpc-server.cpp#L154-L194) 실제 장치를 명시하고 양쪽의 할당 로그와 GPU 사용량을 확인한다. |
| 모델은 적재되지만 출력이 깨짐 | 동일 파일 해시와 고정 입력으로 단독 실행, 동일 제조사 조합, 이기종 조합을 분리해 비교한다. 긴 입력과 여러 번의 재적재도 시험한다. |
| 참여 PC 절전·종료 | 진행 중인 요청이 중단될 수 있다. 남은 GPU로 다시 배치할 수 있는지 확인하고 모델을 재적재한다. |
| RPC 신뢰 경계 | [업스트림 경고](https://github.com/ggml-org/llama.cpp/blob/v1.2.0/tools/rpc/README.md)에 따라 공개망과 민감한 환경에서는 실행하지 않는다. HTTP API 인증만으로 하위 RPC 연결은 보호되지 않는다. |

**권장 순서** — [두 PC 실험](../ARCHITECTURE.md)에서 이기종 실행과 용량 확장을 입증하고, [측정 계획](../TODO.md)에 따라 속도와 비용을 비교한다. 그 결과를 바탕으로 자동 배치와 게이트웨이 구현 범위를 결정한다.
