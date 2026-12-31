param([switch]$AllModels,[switch]$Voice,[switch]$Large,[switch]$Coder,[switch]$CpuOnly,[switch]$Prebuilt)
$ErrorActionPreference='Stop'
Set-Location -LiteralPath $PSScriptRoot
if (Get-Process qook-llm-host -ErrorAction SilentlyContinue) { throw 'Exit QOOK before setup.' }
New-Item -ItemType Directory -Force .tools,models,runtime | Out-Null
function Get-VerifiedAsset($Url,$File,$Sha) {
    if (Test-Path -LiteralPath $File) {
        if ((Get-FileHash -LiteralPath $File).Hash -ne $Sha) { throw "Hash mismatch: $File" }
        return
    }
    curl.exe -fL --retry 3 $Url -o "$File.part"
    if ($LASTEXITCODE -or (Get-FileHash -LiteralPath "$File.part").Hash -ne $Sha) { throw "Download failed: $File" }
    Move-Item -LiteralPath "$File.part" -Destination $File
}
$base='https://github.com/ggml-org/llama.cpp/releases/download/b13863'
Get-VerifiedAsset "$base/llama-b13863-bin-win-cpu-x64.zip" .tools/llama.zip bc2450096f2ea7d178f7479a00edc008176bb3a6db47b46e03404c02e36a0f78
tar.exe -xf .tools/llama.zip -C runtime
if ($LASTEXITCODE) { throw 'CPU extraction failed' }
if (!$CpuOnly) {
    New-Item -ItemType Directory -Force runtime/vulkan | Out-Null
    Get-VerifiedAsset "$base/llama-b13863-bin-win-vulkan-x64.zip" .tools/vk.zip 20467695d754d1339914a7415156fe6de7cec3fa73f15d95ece4d4710a19968b
    tar.exe -xf .tools/vk.zip -C runtime/vulkan
    if ($LASTEXITCODE) { throw 'Vulkan extraction failed' }
}
Get-VerifiedAsset 'https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/resolve/23749fefcc72300e3a2ad315e1317431b06b590a/Qwen3-0.6B-Q8_0.gguf' models/Qwen3-0.6B-Q8_0.gguf 9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031
if ($Large -or $AllModels) {
    Get-VerifiedAsset 'https://huggingface.co/Qwen/Qwen3-4B-GGUF/resolve/bc640142c66e1fdd12af0bd68f40445458f3869b/Qwen3-4B-Q4_K_M.gguf' models/Qwen3-4B-Q4_K_M.gguf 7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5
}
if ($Coder -or $AllModels) {
    Get-VerifiedAsset 'https://huggingface.co/Qwen/Qwen2.5-Coder-7B-Instruct-GGUF/resolve/13fb94bfda8c8cf22497dc57b78f391a9acb426a/qwen2.5-coder-7b-instruct-q4_k_m.gguf' models/qwen2.5-coder-7b-instruct-q4_k_m.gguf 509287f78cb4d4cf6b3843734733b914b2c158e43e22a7f4bf5e963800894d3c
}
if ($AllModels -or $Voice) {
    New-Item -ItemType Directory -Force runtime/voice | Out-Null
    foreach($entry in (Get-Content extra-models.txt)) {
        if (!$entry.Trim()) { continue }
        $repo,$rev,$name,$size,$sha=$entry.Split(' ')
        if ($name -like '*.bin') {
            if (!$Voice) { continue }
            $path="runtime/voice/$name"
        } else {
            if (!$AllModels) { continue }
            $path="models/$name"
        }
        Get-VerifiedAsset "https://huggingface.co/$repo/resolve/$rev/$name" $path $sha
    }
    if ($Voice) {
        Get-VerifiedAsset 'https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-x64.zip' .tools/voice.zip ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b
        tar.exe -xf .tools/voice.zip -C runtime/voice
        if ($LASTEXITCODE) { throw 'Whisper extraction failed' }
    }
}
if (!$Prebuilt) {
    $go=if(Test-Path .tools/go/bin/go.exe){'.\.tools\go\bin\go.exe'}else{'go'}
    & $go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    & $go build -o qook-llm-host.exe .
    if ($LASTEXITCODE) { throw 'Build failed' }
}
if (!(Test-Path qook-llm-host.exe)) { throw 'Missing executable' }
Write-Output 'Start: .\qook-llm-host.exe'
