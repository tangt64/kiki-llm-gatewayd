# KIKI LLM Gateway v0.20.0-beta.2
한국어 · [English](BETA.en.md)

**로컬 평가용 후보판**입니다. 개발용 PC 한 대에서 GGUF 모델을 실행합니다. 운영 배포, 인터넷 공개 및 여러 물리 노드 간 성능 보장은 범위 밖입니다.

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
