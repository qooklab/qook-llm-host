# qook-llm-host

Windows와 Ubuntu x86-64에서 로컬 GGUF 모델을 실행하는 개인 스터디 프로젝트입니다. Go 표준 라이브러리로 웹 화면과 llama.cpp 프로세스를 관리합니다. [설계서](qook-design.html)는 브라우저로 직접 열 수 있습니다.

## v0.10 · LOCAL HOSTED

[한국어 설치 가이드](INSTALL.ko.md) · [English installation guide](INSTALL.en.md) · [측정 원본](benchmark.json)

모델 비교 탭과 설계서에서 기준 PC의 8문항 실측표를 확인하세요. 추가 후보 Qwen3 8B, Qwen2.5-Coder 3B는 수동 설치 대상입니다. 모델 안내에서 배포처와 이용 조건을 확인하세요. 앱을 종료하고 호환되는 단일 GGUF를 models에 넣은 후 다시 실행하세요.

재측정은 앱이 준비된 상태에서 다른 사용자가 없을 때 Node.js 18 이상으로 node benchmark.cjs 를 실행합니다. 모든 로컬 모델을 순차 로드하며 문맥 4096, 온도 0으로 실행한 뒤 원래 설정으로 복구합니다. 강제 중단하면 설정을 직접 복원하세요. benchmark-local.json에 결과를 남기며 화면의 기준값은 자동으로 변경되지 않습니다.

## 언어 및 Code Agent

상단 EN / 한국어 버튼으로 화면 언어를 변경합니다. 선택은 브라우저에 저장됩니다. 대화 내용과 벤치마크 원문은 보존하며 음성 인식은 한국어입니다. 대화를 시작하면 GPU 사용률, VRAM, RAM이 작은 원형 지표로 표시됩니다.

1. 데스크톱 Chrome 또는 Edge에서 Code Agent → 폴더 선택으로 작업할 폴더를 엽니다. 서버에 접속했을 때도 브라우저를 실행한 컴퓨터의 폴더입니다.
2. 하위 폴더로 이동하고 기존 파일을 열거나 새 파일 이름을 입력합니다. 숨김 경로와 node_modules는 목록에서 제외합니다. 지원하는 확장자의 UTF-8 텍스트만 파일당 32 KiB까지 처리합니다.
3. 작업 요청을 입력하고 수정안 생성을 누릅니다. 현재 파일 이름·편집 중인 내용·요청이 모델 서버로 전달됩니다. 비밀 값은 제외하세요. 문맥이 짧으면 파일을 더 줄여야 합니다.
4. 원본과 수정안을 비교하고 직접 편집한 뒤 검토 후 저장을 눌러 경로를 확인합니다. 외부에서 변경된 파일은 다시 여세요. 파일 삭제와 터미널 실행은 지원하지 않습니다.
5. 모델을 전환해도 열린 폴더와 초안은 탭에 남습니다. 브라우저 새로고침이나 연결 해제 전에 저장하세요. 코드 작업은 대화 기록에 저장되지 않습니다.

## 모델 안내와 비교

첫 화면에는 현재 모델과 GPU 사용률, 그래픽 메모리, 시스템 RAM을 원형으로 표시합니다. 수치는 다른 앱을 포함합니다. **모델 안내**에서 전체 목록을 열고 모델을 선택한 뒤 **불러오기**를 누르세요. 첫 답변을 받은 뒤 모델을 바꾸고 **모델 비교**에서 이전 질문을 다시 보낼 수 있습니다. 지난 대화는 같은 브라우저에 저장되며 데스크톱에서는 첫 질문으로 검색할 수 있습니다.

개발사 기준으로 Qwen은 Alibaba(중국), EXAONE은 LG AI연구원(대한민국), Gemma는 Google DeepMind(영국 연구 거점, 미국 Google), DeepSeek은 DeepSeek(중국), Phi는 Microsoft(미국), Llama는 Meta(미국), Mistral은 Mistral AI(프랑스)입니다. 등록되지 않은 GGUF의 정보는 미확인으로 표시됩니다. 글꼴 Josefin Sans와 Pretendard 및 라이선스는 HTML에 내장되어 있습니다.

## 시작과 대화 이전

- [채팅 열기](http://127.0.0.1:17831/). 실행 파일을 다시 누르면 기존 서버를 사용합니다. 상단에서 밝은 테마와 어두운 테마를 전환합니다.
- 이전 포트에 저장한 대화는 그대로 남습니다. 같은 PC와 브라우저 프로필에서 이전 주소의 포트가 비어 있을 때만 PowerShell에서 프로젝트 폴더로 이동해 .\qook-llm-host.exe --export-old 를 실행하세요. 실행에 실패하면 이전 주소를 열지 마세요.
- 위 명령을 성공적으로 시작하고 5분 안에 http://127.0.0.1:8080/ 에서 QOOK 대화 이전 화면을 열고 JSON 백업을 저장합니다. 새 주소의 설정 → 이전 주소의 대화 가져오기에서 선택합니다. 기존 ID는 덮어쓰지 않습니다. 백업은 평문이므로 보관에 유의하세요. 일반 실행은 17831만 사용합니다.

## 음성 사용

1. 채팅에서 음성 입력을 누르고 마이크 권한을 허용합니다. 한국어로 말한 뒤 녹음 종료를 누릅니다. 최대 60초입니다.
2. 받아쓴 내용을 검토하고 전송합니다. 원음은 QOOK이 파일로 보관하지 않습니다. 입력된 문장은 일반 대화의 저장 설정을 따릅니다. 서버로 접속한 경우 오디오가 해당 서버에서 처리됩니다.
3. 답변 읽기 / 정지는 브라우저가 제공하는 한국어 로컬 음성을 사용합니다. 소스 코드 블록은 읽지 않습니다. 지원 음성이 없으면 해당 PC에서 한국어 음성 팩을 확인하세요.
4. Windows 전체 설치는 앱 종료 후 .\setup-windows.ps1 -AllModels -Voice 입니다. 11개 채팅 모델과 Whisper를 준비합니다. 음성 파일은 runtime/voice/Release/whisper-cli.exe와 runtime/voice/ggml-small.bin입니다. [whisper.cpp b5907](https://github.com/ggml-org/whisper.cpp/releases/tag/b5907)과 다국어 small을 사용합니다.
5. Ubuntu는 ALL_MODELS=1 VOICE=1 bash setup-linux.sh 로 모델을 받습니다. Linux용 whisper-cli 실행 파일과 필요한 공유 라이브러리는 별도로 runtime/voice에 준비해야 합니다. Windows와 달리 Linux용 음성 엔진은 자동 설치되지 않습니다.

추가 모델들의 GGUF 출처·고정 리비전·용량·해시는 extra-models.txt에 기록했습니다. 새 PC에서 다운로드할 때는 각 모델의 라이선스와 사용 제한을 확인하세요. 일부 파일은 커뮤니티 양자화판입니다.

## 이 PC에서 사용하기

qook-llm-host.exe 실행 후 [웹 채팅](http://127.0.0.1:17831/)을 엽니다. 앱을 업데이트한 뒤 기존 탭은 새로고침하세요. 브라우저의 로컬 자동 저장 설정을 확인하세요. 종료 버튼 또는 콘솔 Ctrl+C로 엔진까지 닫으세요.

- 상단에서 실제 장치와 모델을 확인하세요. Vulkan 가속을 시도하고 장치가 없거나 GPU 적재 실패 시 CPU로 전환합니다. 장치는 설정 파일에 고정하지 않습니다.
- **두 모델 비교** — 새 대화에서 질문 하나를 보낸 뒤 모델 탭에서 다른 파일을 선택하고 불러오기를 누르세요. 준비 후 ‘이전 질문을 입력창에 넣기’를 눌러 다시 전송하세요. 모델 탭에 같은 질문의 답변이 최대 네 개까지 남습니다. 새 대화, 새로고침, 다른 질문은 비교 기록을 초기화합니다.
- 모델 전환은 현재 대화를 비웁니다. 문맥 예산에 맞춰 오래된 문답부터 제외하며 출력 상한은 2,048토큰입니다. 설정에서 문맥 길이와 Temperature를 바꿀 수 있습니다.
- 0.6B Q8_0은 약 639MB, 4B Q4_K_M은 약 2.50GB, Qwen2.5-Coder 7B Instruct Q4_K_M은 약 4.68GB입니다. 모델 파일 크기 외에 실행 메모리도 필요합니다. 노트북에서는 작은 모델부터 시작하세요.

## v0.5 대화와 코딩

- 기록 메뉴로 이전 대화를 열거나 삭제합니다. 로컬 자동 저장은 기본으로 켜져 있습니다. 브라우저의 해당 주소(127.0.0.1:17831)별 IndexedDB에 완료된 질문·답변·첨부 본문을 평문으로 저장합니다. 공용 PC에서는 입력 전 저장을 끄세요. 이미 저장한 기록은 개별 삭제가 필요합니다. 같은 주소로 SSH 터널을 사용하면 기록도 공유되므로 이전 대화 선택에 유의하세요.
- 새 대화로 시작하면 이전 문맥을 보내지 않습니다. 저장한 기록을 열면 현재 활성 모델이 이어서 답합니다. 모델 비교 시에는 같은 첫 질문과 설정을 사용하세요.
- UTF-8 소스 파일을 한 번에 32 KiB까지 첨부해 입력창에서 검토할 수 있습니다. 질문과 합쳐 문맥을 초과하면 파일을 줄이세요. 키, 비밀번호, 개인 정보는 입력하지 마세요. 생성한 코드는 자동 실행하지 않습니다.
- 코드 블록에는 기본 문법 색상과 복사 버튼이 있습니다. 본문은 제목, 굵은 글씨와 인라인 코드를 지원합니다.
- 채팅은 최대 8,192토큰입니다. 새 질문과 출력 공간을 우선하고 필요한 경우 가장 오래된 문답부터 제외합니다. 긴 대화에서 전송 분량은 약 1.5MB로 먼저 제한합니다. 제외한 문답 수는 답변 아래에 표시합니다.
- 각 답변의 입력·출력 토큰은 엔진 usage 값입니다. 대화 누적은 완료된 요청 합계로 반복 전송된 과거 문맥도 매번 포함합니다. 중지한 요청과 엔진이 보고하지 않은 값은 제외합니다. 로컬 사용량에 별도 API 청구는 없습니다.
- GPU 전체와 VRAM은 nvidia-smi의 첫 번째 NVIDIA 장치 샘플입니다. 약 1.5초마다 갱신되며 다른 앱을 포함합니다. 짧은 피크는 놓칠 수 있고 다중 GPU에서는 추론 장치와 다를 수 있습니다. 측정 불가와 CPU 실행은 별개입니다.

## 다른 Windows x64 PC로 옮기기

이미 준비된 경우 **qook-llm-host.exe, runtime 폴더, models 폴더**만 같은 구조로 복사하세요. runtime/linux는 제외하고, GPU 없는 기기는 runtime/vulkan도 생략할 수 있습니다. .tools와 config는 필요 없습니다. 쓰기 가능한 위치에서 실행합니다. 모델을 하나만 복사해도 됩니다. 첫 실행은 Qwen3 0.6B가 있으면 우선 선택합니다.

소스부터 준비한다면 저장소의 최신 작업 파일을 옮기고 Go 1.23 이상, PowerShell, curl.exe, tar.exe가 있는 환경에서 아래 명령을 사용하세요. Git에 올리지 않은 변경은 다른 PC의 clone에 포함되지 않습니다.

~~~powershell
# 기본 0.6B와 4B, Coder 7B, CPU 및 Vulkan
.\setup-windows.ps1 -Large -Coder
.\qook-llm-host.exe
~~~

- 최소 설치는 .\setup-windows.ps1 -CpuOnly 입니다. 이미 받은 exe를 쓰려면 -Prebuilt를 추가합니다. -CpuOnly는 GPU 파일 다운로드를 생략하며 이미 있는 파일은 유지합니다.
- 강제 CPU 시험은 현재 PowerShell에서 $env:QOOK_CPU_ONLY="1" 설정 후 실행합니다. 종료 후 Remove-Item Env:QOOK_CPU_ONLY 로 되돌립니다.
- 로컬 Go는 이 PC의 .tools/go/bin/go.exe를 우선 사용합니다. 기본 PATH의 go도 지원합니다. 스크립트 실행이 제한된 환경은 위 복사 방식을 이용하세요.

## Linux 서버 또는 Ubuntu 노트북

대상은 Ubuntu x86-64입니다. Windows exe를 실행할 수 없으므로 Linux 전용 qook-llm-host와 runtime/linux를 사용합니다. models의 GGUF는 운영체제와 무관하게 재사용합니다. Linux 파일 시스템의 쓰기 가능한 경로에 두세요. ARM 및 Alpine은 검증하지 않았습니다.

### A. 준비된 파일로 실행

이 PC에서 만든 확장자 없는 qook-llm-host와 setup-linux.sh를 복사합니다. 모델을 미리 models에 복사하면 체크섬만 확인합니다. 아래는 Ubuntu 기본 패키지를 준비한 뒤 **일반 사용자**로 실행하는 예입니다.

~~~bash
sudo apt update
sudo apt install -y curl ca-certificates tar gzip libgomp1
# 작은 모델과 CPU 엔진을 준비합니다. Go 설치는 생략합니다.
PREBUILT=1 bash setup-linux.sh
./qook-llm-host
~~~

이미 호환되는 Linux용 runtime/linux와 models를 모두 옮겼다면 설치 스크립트를 생략할 수 있습니다. 심볼릭 링크를 유지하고 chmod +x qook-llm-host runtime/linux/llama-server 를 적용하세요. 다른 Ubuntu 버전에서는 libgomp1 등 시스템 라이브러리를 해당 버전에 맞게 준비합니다.

### B. 소스에서 빌드

Go 1.23 이상을 준비하고 프로젝트 루트에서 실행하세요. PREBUILT를 생략하면 테스트와 빌드도 수행합니다. 설치 중 앱은 종료해 둡니다.

~~~bash
go version
LARGE=1 CODER=1 bash setup-linux.sh
./qook-llm-host
~~~

- LARGE=1은 4B, CODER=1은 Coder 7B를 추가합니다. 둘 다 생략하면 0.6B만 받습니다. 기존 모델은 그대로 둡니다.
- GPU=1 LARGE=1 CODER=1 bash setup-linux.sh 로 Vulkan 엔진을 추가합니다. GPU 드라이버와 Vulkan 로더가 필요합니다. 서버에서 그래픽 드라이버를 변경하기 전에 해당 환경 정책을 확인하세요. GPU=1은 설치 옵션이고 실행 시 자동 판별합니다.
- CPU 강제 실행은 QOOK_CPU_ONLY=1 ./qook-llm-host 입니다.
- Windows에서 Linux용으로 다시 빌드할 때는 별도 PowerShell 창에서 다음을 실행합니다.

~~~powershell
$env:GOOS="linux"
$env:GOARCH="amd64"
$env:CGO_ENABLED="0"
.\.tools\go\bin\go.exe build -o qook-llm-host .
~~~

### 원격 브라우저 접속

서버는 127.0.0.1:17831에서만 수신합니다. 서버에서 앱을 실행한 채 클라이언트 PC의 로컬 QOOK을 먼저 종료하고 아래 명령의 계정과 주소를 바꾸세요. 로컬 포트도 17831이어야 Host 검사를 통과합니다.

~~~bash
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:17831:127.0.0.1:17831 user@server
~~~

클라이언트 브라우저에서 http://127.0.0.1:17831/ 을 엽니다. 작업 후 앱을 종료하고 터널은 Ctrl+C로 닫습니다. 17831을 인터넷에 공개하지 마세요. 이 앱은 개인용이며 같은 호스트의 다른 사용자에 대한 접근 통제 기능은 없습니다.

### 오류 점검

- 장치가 CPU로 표시되면 로그를 확인하세요. Windows에서 runtime\vulkan\llama-server.exe --list-devices 로 확인할 수 있습니다. Vulkan 파일이 없으면 CPU가 정상입니다.
- Ubuntu에서 LD_LIBRARY_PATH=runtime/linux ldd runtime/linux/llama-server 로 누락된 라이브러리를 확인하세요. WSL Ubuntu 26.04에서는 libgomp.so.1이 필요했습니다.
- 다운로드 해시가 다르면 원본과 버전을 다시 확인하세요. 스크립트는 일치하지 않는 기존 파일을 덮어쓰지 않습니다.
- 모델이 너무 크거나 문맥 한도를 넘으면 작은 모델 또는 새 대화로 재시도하세요. 생성 중 모델 전환은 차단됩니다.

## 배포 출처와 재현

[llama.cpp b13863](https://github.com/ggml-org/llama.cpp/releases/tag/b13863) · [Qwen3 0.6B](https://huggingface.co/Qwen/Qwen3-0.6B-GGUF) · [Qwen3 4B](https://huggingface.co/Qwen/Qwen3-4B-GGUF)

[Qwen2.5-Coder 7B](https://huggingface.co/Qwen/Qwen2.5-Coder-7B-Instruct-GGUF/resolve/13fb94bfda8c8cf22497dc57b78f391a9acb426a/qwen2.5-coder-7b-instruct-q4_k_m.gguf) · SHA256 509287f78cb4d4cf6b3843734733b914b2c158e43e22a7f4bf5e963800894d3c

두 설치 스크립트에 리비전과 SHA256을 고정했습니다. 재배포 전 각 파일의 라이선스를 확인하세요. Git에는 실행 파일, 모델, 사용자 설정과 다운로드 캐시가 포함되지 않습니다. index.html과 chat.js는 Go 실행 파일에 내장되므로 변경 후 재빌드합니다.

## v0.5.1 모델 라이브러리와 브라우저 검증

모델 탭의 카드를 누르고 불러오기를 선택하세요. 계열 출시월, 개발사, 양자화, 추천 작업과 테스트 당시의 결과를 구분합니다. 수준은 프로젝트의 사용 가이드입니다. 파일명 기준으로 메타데이터를 표시하므로 원본을 확인하세요. 알려지지 않은 파일은 미분류입니다. 추가 후보의 배포 링크는 사용자가 열 때만 연결됩니다.

- [Qwen3](https://qwenlm.github.io/blog/qwen3/) · [Qwen2.5-Coder](https://qwenlm.github.io/blog/qwen2.5-coder/)
- [EXAONE 3.5 2.4B](https://huggingface.co/LGAI-EXAONE/EXAONE-3.5-2.4B-Instruct-GGUF) · [Gemma 3 4B IT](https://huggingface.co/ggml-org/gemma-3-4b-it-GGUF)

앱과 모델이 준비되면 PC 내부에서 텍스트로 채팅합니다. 마이크 버튼은 로컬 whisper.cpp를 사용합니다.

### Chrome 통합 테스트

앱이 실행 중이고 Coder 7B가 준비된 상태에서 Chrome과 Node.js를 사용합니다. 테스트 전용 도구는 앱 배포에 포함할 필요가 없습니다. 임시 프로필에서 테스트용 질문과 파일을 사용하며 복사 기능을 검사합니다. 생성 내용은 실행마다 달라질 수 있습니다.

~~~powershell
npm.cmd install --prefix .tools/web-test --ignore-scripts --no-audit --no-fund playwright-core@1.66.1
node web-test.cjs
~~~
