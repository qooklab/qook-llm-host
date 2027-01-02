# QOOK LLM · LOCAL HOSTED installation guide

[한국어](INSTALL.ko.md) · English

Use a personal Windows 10/11 x64 PC or a dedicated Ubuntu x86-64 machine. Choose one path below. Stop QOOK before installing or updating. Use a writable folder and run the application as a regular user.

## 1. Install from a bundle

Use qook-<version>-windows-x64.zip or qook-<version>-linux-x64.zip. Each contains the program, setup and update scripts, model list and guides. The first setup downloads the inference engine and model. No Go, Python, Node.js or Git installation is required. If you cloned the source repository, use section 4 instead. The ZIP and binaries are not stored in Git.

### Windows · PowerShell

Extract the archive to a new folder. Open PowerShell there. Check that curl.exe and tar.exe are available, then run these commands.

~~~powershell
.\setup-windows.ps1 -Prebuilt
.\qook-llm-host.exe
~~~

The default setup downloads Gemma 3 1B (Google, about 806 MB) and the CPU and Vulkan engines. It first lists the engine, graphics device, free disk and files, then asks. -PlanOnly only lists, -Yes does not ask, and an existing GGUF in models is used instead. Models from China (Qwen, DeepSeek) are downloaded only with -AllowChinese (ALLOW_CHINESE=1 on Linux). QOOK falls back to CPU if a compatible GPU is unavailable. Add -CpuOnly to skip downloading the GPU engine on a laptop, or -Large to include Gemma 3 4B. The coding model Qwen2.5-Coder 7B needs -Coder -AllowChinese.

For every listed chat model outside China and offline dictation, replace the setup command with the following. Check each model's license before use. Some models have research-only terms.

~~~powershell
.\setup-windows.ps1 -Prebuilt -AllModels -Voice
~~~

### Ubuntu · Terminal

Upload the archive to your server and open its directory. If you already extracted it, install the packages and run the last two commands from the extracted folder.

~~~bash
sudo apt update
sudo apt install -y unzip curl ca-certificates tar gzip libgomp1
unzip qook-*-linux-x64.zip -d qook-local
cd qook-local
PREBUILT=1 bash setup-linux.sh
./qook-llm-host --no-browser
~~~

The default Linux setup uses the CPU. For Vulkan, prepare a compatible GPU driver and Vulkan loader. Replace the setup command with the following to include GPU support and both larger models.

~~~bash
PREBUILT=1 GPU=1 LARGE=1 bash setup-linux.sh
~~~

Use PREBUILT=1 ALL_MODELS=1 bash setup-linux.sh for every listed model outside China, adding ALLOW_CHINESE=1 for the rest. Add VOICE=1 to download the Whisper model. On Linux, supply the Linux whisper-cli executable and its shared libraries separately in runtime/voice. Keep the server terminal open.

## 2. Connect and verify

1. On the host, open http://127.0.0.1:17831/ in your browser. For a remote machine, first open the tunnel below.
2. Look for LOCAL HOSTED and 준비 (Ready). Open 모델 (Models) to check the active model and GPU or CPU.
3. In 채팅 (Chat), send “What is 2 + 3? Reply with a number.” Check the output token count and speed below the answer.
4. Select a different model in 모델 (Models) and click 불러오기 (Load). If memory runs low, try a context length of 2048 in 설정 (Settings). Use 종료 (Exit) to stop both the app and the engine.
5. History stays in the browser profile for that address. A local app and a tunnel use the same address, so separate profiles help keep conversations apart. Remote sessions send prompts, attachments and dictation audio to the server. On a phone, 127.0.0.1 refers to the phone itself.

### Remote access over SSH

Start QOOK on the server. Stop any local QOOK instance on the client. Replace user@server with your SSH account and host, then run this command on the client.

~~~bash
ssh -N -o ExitOnForwardFailure=yes -L 127.0.0.1:17831:127.0.0.1:17831 user@server
~~~

Keep this terminal open and visit http://127.0.0.1:17831/ on the client. Use port 17831 on both ends for the app's Host check. Stop QOOK and press Ctrl+C to close the tunnel. Keep port 17831 private. The app has no per-user access controls for accounts on the same host.

## 3. Offline transfer

### Windows to Windows

Copy qook-llm-host.exe, runtime and models together. Include at least one compatible GGUF file. You can omit runtime/linux, .tools and config. On CPU-only machines you can also omit runtime/vulkan. Start the executable. On first launch Gemma 3 1B is preferred, then any model that is not from a Chinese developer. Use this method if the machine restricts PowerShell scripts.

### Ubuntu to Ubuntu

Copy qook-llm-host, runtime/linux and models to a writable Linux directory. Preserve symbolic links. Include runtime/voice if needed. Prepare compatible system libraries such as libgomp1 before going offline. GGUF files can be reused across operating systems. Use the Linux executable on Linux. ARM and Alpine are untested.

~~~bash
chmod +x qook-llm-host runtime/linux/llama-server
./qook-llm-host --no-browser
~~~

If you have only the Linux binary and setup script, follow the online setup in section 1. Place existing GGUF files in models first so the script can verify and reuse matching files.

## 4. Build from source

Install Go 1.25 or newer and open the repository root. Keep the app closed during setup. Omitting the prebuilt option runs the tests and builds the executable.

### Windows

~~~powershell
.\setup-windows.ps1 -Large
.\qook-llm-host.exe
~~~

The script prefers .tools/go/bin/go.exe and otherwise uses Go from PATH. For a minimal installation, use .\setup-windows.ps1 -CpuOnly. Existing GPU files stay in place. To force CPU mode, set $env:QOOK_CPU_ONLY="1" before launch. After exiting, run Remove-Item Env:QOOK_CPU_ONLY.

### Ubuntu

Install the packages from section 1. From the repository root, run the following commands.

~~~bash
go version
LARGE=1 bash setup-linux.sh
./qook-llm-host
~~~

Omit LARGE and CODER for the small model only. Add GPU=1 for Vulkan. For a CPU-only test, run QOOK_CPU_ONLY=1 ./qook-llm-host.

### Cross-compile for Linux from Windows

Open a separate PowerShell window in the project root. Substitute go for the local tool path if you use Go from PATH.

~~~powershell
$env:GOOS="linux"
$env:GOARCH="amd64"
$env:CGO_ENABLED="0"
.\.tools\go\bin\go.exe build -o qook-llm-host .
~~~

## 5. Troubleshooting

- If the app uses CPU unexpectedly, open 로그 (Logs). On Windows, run runtime\vulkan\llama-server.exe --list-devices to check GPU detection.
- On Ubuntu, run LD_LIBRARY_PATH=runtime/linux ldd runtime/linux/llama-server and check for missing libraries. Install libgomp1 if libgomp.so.1 is missing.
- If a checksum differs, verify the download source and revision. Setup keeps existing files with mismatched hashes untouched.
- If memory or context runs out, try a smaller model or a new conversation. Wait for generation to finish before switching models.

## Connect a Code Agent project

Project mode accesses files on the machine running QOOK. Choose a trusted personal project. Commands and test scripts run with your account permissions and can access the network and files outside the project. Run QOOK as a regular user.

On Windows, choose Code Agent next to Chat and select Open Windows folder. Approve the folder only if the picker ID matches the browser ID. The picker opens on the Windows host even when you connect remotely.

For a server or command-line session, stop the running app first. Run one of these commands with your actual project path.

~~~powershell
.\qook-llm-host.exe --project "C:\work\sample"
~~~

~~~bash
./qook-llm-host --project /home/user/sample
~~~

Choose Code Agent and Pair with server. Enter the one-time code from the QOOK terminal. Keep it private. One project and one tab can connect at a time. Restart the CLI host for a new code after a disconnect or reload.

Select files to read or enter a task and choose Analyze & suggest files. Check the suggested relative paths, one per line. Review drafts against originals and save before running tests. Save your changes and choose Exit in the top right to stop the engine and server. Closing the browser tab leaves the host running.

## Install and update from a bundle

Build the bundles with `go run package.go`. No version is published as a GitHub Release yet.

New install: unzip into an empty folder and run:

- Windows: `powershell -ExecutionPolicy Bypass -File .\setup-windows.ps1 -Prebuilt`
- Linux: `PREBUILT=1 bash setup-linux.sh`

Update: quit QOOK, keep the new zip and `SHA256SUMS` in one folder, and run from the install folder:

- Windows: `powershell -ExecutionPolicy Bypass -File .\update-windows.ps1 -Zip <zip path>`
- Linux: `bash update-linux.sh <zip path>` (needs unzip)

Nothing changes if the hash differs or the new program does not start. Previous files stay in `.update/previous`; `models`, `runtime` and `config` are not touched.

To roll back, quit QOOK and copy the files in `.update/previous` over the install folder: `Copy-Item .update\previous\* . -Force` on Windows, `cp -a .update/previous/. .` on Linux.
