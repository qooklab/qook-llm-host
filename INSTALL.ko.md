# QOOK LLM · LOCAL HOSTED 설치 가이드

한국어 · [English](INSTALL.en.md)

Git 저장소에는 실행 파일과 ZIP이 포함되지 않습니다. 소스를 복제했다면 3절의 소스 설치 방법을 이용하세요.

개인 PC 또는 전용 Ubuntu x86-64 서버에서 사용합니다. 설치 묶음은 운영체제별 qook-<버전>-windows-x64.zip과 qook-<버전>-linux-x64.zip이며 실행 파일, 설치·업데이트 스크립트, 모델 목록이 들어 있습니다. 모델과 추론 엔진은 최초 설치 시 내려받습니다. ZIP만 복사하면 오프라인 설치는 되지 않습니다.

## 1. 압축 파일로 처음 설치하기

쓰기 가능한 새 폴더에 압축을 풀고 그 폴더에서 터미널을 여세요. 설치 시 인터넷이 필요합니다. Git, Python, Node.js, Go는 이 방식에서 필요 없습니다. Windows와 Linux 중 한쪽만 진행하세요. 같은 장치에서 앱이 실행 중이면 먼저 종료하세요.

### Windows 10/11 x64 · PowerShell

curl.exe와 tar.exe가 있는 환경에서 아래 두 줄을 실행하세요. 기본은 Gemma 3 1B(Google, 약 806 MB)와 CPU·Vulkan 엔진입니다. GPU가 없으면 CPU를 사용합니다. 스크립트는 엔진, 그래픽 장치, 디스크 여유와 받을 파일을 먼저 보여 주고 확인을 받습니다. -PlanOnly는 목록만 보여 주고, -Yes는 묻지 않습니다. models 폴더에 GGUF가 이미 있으면 기본 모델을 받지 않습니다. 중국 개발사 모델(Qwen, DeepSeek)은 -AllowChinese를 붙일 때만 받습니다.

~~~powershell
.\setup-windows.ps1 -Prebuilt
.\qook-llm-host.exe
~~~

노트북에서 CPU만 준비할 때는 첫 줄에 -CpuOnly를 추가하세요. 더 큰 대화 모델(Gemma 3 4B)은 -Large를 추가하세요. 코딩용 Qwen2.5-Coder 7B는 -Coder -AllowChinese가 필요합니다. 중국 개발사를 뺀 대화 모델과 받아쓰기를 모두 설치하려면 첫 줄을 다음 명령으로 교체하세요. 이미 받은 모델은 해시를 검사해 재사용합니다.

~~~powershell
.\setup-windows.ps1 -Prebuilt -AllModels -Voice
~~~

### Ubuntu x86-64 · 일반 사용자 터미널

서버에 ZIP을 올렸다면 다음 명령을 사용하세요. 이미 압축을 풀었다면 해당 폴더에서 마지막 두 줄만 실행하세요. 이때도 curl, tar, gzip, ca-certificates, libgomp1이 필요합니다.

~~~bash
sudo apt update
sudo apt install -y unzip curl ca-certificates tar gzip libgomp1
unzip qook-*-linux-x64.zip -d qook-local
cd qook-local
PREBUILT=1 bash setup-linux.sh
./qook-llm-host --no-browser
~~~

기본은 CPU입니다. GPU를 사용할 서버에서는 Vulkan 드라이버와 로더를 먼저 준비한 후 설치 줄을 다음 명령으로 바꾸세요. 실행 터미널을 열어 두세요.

~~~bash
PREBUILT=1 GPU=1 LARGE=1 bash setup-linux.sh
~~~

목록의 대화 모델을 모두 받으려면 PREBUILT=1 ALL_MODELS=1 bash setup-linux.sh 를 사용하세요. 중국 개발사 모델까지 받으려면 ALLOW_CHINESE=1을 추가합니다. VOICE=1을 추가하면 Whisper 모델을 받습니다. Linux용 whisper-cli와 공유 라이브러리는 별도로 runtime/voice 아래에 준비해야 합니다.

## 2. 접속하고 정상 동작 확인하기

1. 같은 PC에서는 http://127.0.0.1:17831/ 을 여세요. 다른 서버는 아래 SSH 터널을 먼저 연결하세요.
2. 상단 LOCAL HOSTED와 준비 상태를 확인하세요. 모델 화면에서 사용 중인 모델과 GPU 또는 CPU를 확인하세요.
3. 채팅에 ‘2 더하기 3은? 숫자로만 답해.’를 보내세요. 답변 아래에 출력 토큰과 생성 속도가 표시되는지 확인하세요.
4. 모델 화면에서 다른 모델을 선택하고 불러오기를 누르세요. 메모리가 부족하면 설정에서 문맥을 2048로 낮추세요. 종료 버튼으로 서버와 모델을 함께 닫습니다.
5. 대화는 접속 브라우저의 해당 주소에 저장됩니다. 로컬과 SSH 터널이 같은 주소를 쓰므로 별도 브라우저 프로필을 권장합니다. 서버 모드에서는 질문과 첨부 내용이 그 서버로 전달됩니다. 스마트폰의 127.0.0.1은 스마트폰 자체입니다.

### 원격 브라우저 접속

서버는 127.0.0.1:17831에서만 수신합니다. 서버에서 앱을 실행한 채 클라이언트 PC의 로컬 QOOK을 먼저 종료하고 아래 명령의 계정과 주소를 바꾸세요. 로컬 포트도 17831이어야 Host 검사를 통과합니다.

~~~bash
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:17831:127.0.0.1:17831 user@server
~~~

클라이언트 브라우저에서 http://127.0.0.1:17831/ 을 엽니다. 작업 후 앱을 종료하고 터널은 Ctrl+C로 닫습니다. 17831을 인터넷에 공개하지 마세요. 이 앱은 개인용이며 같은 호스트의 다른 사용자에 대한 접근 통제 기능은 없습니다.

## 3. 오프라인 복사 및 소스 설치

### Windows PC에서 다른 Windows PC로 복사

이미 준비된 경우 **qook-llm-host.exe, runtime 폴더, models 폴더**만 같은 구조로 복사하세요. runtime/linux는 제외하고, GPU 없는 기기는 runtime/vulkan도 생략할 수 있습니다. .tools와 config는 필요 없습니다. 쓰기 가능한 위치에서 실행합니다. 모델을 하나만 복사해도 됩니다. 첫 실행은 Gemma 3 1B가 있으면 우선 선택하고, 없으면 중국 개발사가 아닌 모델을 먼저 고릅니다.

소스부터 준비한다면 저장소의 최신 작업 파일을 옮기고 Go 1.25 이상, PowerShell, curl.exe, tar.exe가 있는 환경에서 아래 명령을 사용하세요. Git에 올리지 않은 변경은 다른 PC의 clone에 포함되지 않습니다.

~~~powershell
# Gemma 3 1B와 4B, CPU 및 Vulkan
.\setup-windows.ps1 -Large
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

Go 1.25 이상을 준비하고 프로젝트 루트에서 실행하세요. PREBUILT를 생략하면 테스트와 빌드도 수행합니다. 설치 중 앱은 종료해 둡니다.

~~~bash
go version
LARGE=1 bash setup-linux.sh
./qook-llm-host
~~~

- LARGE=1은 Gemma 3 4B를 추가합니다. 생략하면 Gemma 3 1B만 받습니다. CODER=1 ALLOW_CHINESE=1은 Qwen2.5-Coder 7B를 추가합니다. PLAN_ONLY=1은 받을 목록만 보여 줍니다. 기존 모델은 그대로 둡니다.
- GPU=1 LARGE=1 bash setup-linux.sh 로 Vulkan 엔진을 추가합니다. GPU 드라이버와 Vulkan 로더가 필요합니다. 서버에서 그래픽 드라이버를 변경하기 전에 해당 환경 정책을 확인하세요. GPU=1은 설치 옵션이고 실행 시 자동 판별합니다.
- CPU 강제 실행은 QOOK_CPU_ONLY=1 ./qook-llm-host 입니다.
- Windows에서 Linux용으로 다시 빌드할 때는 별도 PowerShell 창에서 다음을 실행합니다.

~~~powershell
$env:GOOS="linux"
$env:GOARCH="amd64"
$env:CGO_ENABLED="0"
.\.tools\go\bin\go.exe build -o qook-llm-host .
~~~

### 오류 점검

- 장치가 CPU로 표시되면 로그를 확인하세요. Windows에서 runtime\vulkan\llama-server.exe --list-devices 로 확인할 수 있습니다. Vulkan 파일이 없으면 CPU가 정상입니다.
- Ubuntu에서 LD_LIBRARY_PATH=runtime/linux ldd runtime/linux/llama-server 로 누락된 라이브러리를 확인하세요. WSL Ubuntu 26.04에서는 libgomp.so.1이 필요했습니다.
- 다운로드 해시가 다르면 원본과 버전을 다시 확인하세요. 스크립트는 일치하지 않는 기존 파일을 덮어쓰지 않습니다.
- 모델이 너무 크거나 문맥 한도를 넘으면 작은 모델 또는 새 대화로 재시도하세요. 생성 중 모델 전환은 차단됩니다.

## Code Agent 프로젝트 연결

프로젝트 모드는 앱을 실행한 PC의 실제 파일에 접근합니다. 신뢰하는 개인용 프로젝트만 선택하세요. 터미널 명령과 테스트 코드는 앱 사용자 권한으로 실행되며 프로젝트 밖의 파일과 네트워크에도 접근할 수 있습니다. 관리자 권한으로 실행하지 마세요.

Windows에서는 채팅 옆 Code Agent → Windows 폴더 선택을 누르세요. 화면 ID와 선택 창 ID가 같을 때만 프로젝트 폴더를 승인하세요. 브라우저가 다른 기기에 있다면 선택 창은 앱을 실행한 Windows PC에 표시됩니다.

서버 또는 터미널에서 시작할 때는 실행 중인 QOOK을 먼저 종료하고 아래에서 운영체제에 맞는 명령 하나를 사용하세요. 경로는 실제 프로젝트로 바꾸세요.

~~~powershell
.\qook-llm-host.exe --project "C:\work\sample"
~~~

~~~bash
./qook-llm-host --project /home/user/sample
~~~

브라우저에서 Code Agent → 서버 코드 연결을 누르고 실행 터미널에 표시된 일회용 코드를 입력하세요. 코드를 공유하지 마세요. 한 번에 프로젝트 한 곳과 탭 하나만 연결됩니다. 새로고침하거나 연결을 해제하면 CLI 방식은 앱을 다시 시작해 새 코드를 발급하세요.

프로젝트 파일을 선택해 읽거나 작업 요청과 함께 AI 구조 분석을 실행하세요. 추천 경로를 확인하고 상대 경로를 한 줄에 하나씩 입력하세요. 원본과 수정안을 비교해 저장한 뒤 터미널에서 명령을 실행하세요. 변경 사항을 먼저 저장하고 오른쪽 위 종료를 누르면 추론 엔진과 서버가 종료됩니다. 브라우저 탭을 닫아도 서버는 계속 실행됩니다.

## 설치 묶음으로 설치하고 업데이트하기

묶음은 `go run package.go`로 만듭니다. 아직 GitHub Release로 공개한 버전은 없습니다.

새로 설치: zip을 빈 폴더에 풀고 실행합니다.

- Windows: `powershell -ExecutionPolicy Bypass -File .\setup-windows.ps1 -Prebuilt`
- Linux: `PREBUILT=1 bash setup-linux.sh`

업데이트: QOOK을 종료하고, 새 zip과 `SHA256SUMS`를 같은 폴더에 둔 뒤 설치 폴더에서 실행합니다.

- Windows: `powershell -ExecutionPolicy Bypass -File .\update-windows.ps1 -Zip <zip 경로>`
- Linux: `bash update-linux.sh <zip 경로>` (unzip 필요)

해시가 다르거나 새 프로그램이 실행되지 않으면 아무것도 바꾸지 않습니다. 이전 파일은 `.update/previous`에 남고, `models`, `runtime`, `config`는 건드리지 않습니다.

되돌리기: QOOK을 종료한 뒤 `.update/previous` 안의 파일을 설치 폴더에 덮어씁니다. Windows는 `Copy-Item .update\previous\* . -Force`, Linux는 `cp -a .update/previous/. .`입니다.
