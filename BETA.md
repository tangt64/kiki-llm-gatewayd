# KIKI LLM Gateway v0.20.0-beta.1
한국어 · [English](BETA.en.md)

**로컬 평가용 후보판**입니다. 개발용 PC 한 대에서 GGUF 모델을 실행합니다. 운영 배포, 인터넷 공개 및 여러 물리 노드 간 성능 보장은 범위 밖입니다.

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
