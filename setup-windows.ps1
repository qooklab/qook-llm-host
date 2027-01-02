param([switch]$AllModels,[switch]$Voice,[switch]$Large,[switch]$Coder,[switch]$CpuOnly,[switch]$Prebuilt,
    # Developers from China are left out unless this is given.
    [switch]$AllowChinese,
    # PlanOnly lists what would be downloaded and stops. Yes skips the question.
    [switch]$PlanOnly,[switch]$Yes)
$ErrorActionPreference='Stop'
Set-Location -LiteralPath $PSScriptRoot
if (!$PlanOnly -and (Get-Process qook-llm-host -ErrorAction SilentlyContinue)) { throw 'Exit QOOK before setup.' }
if ($Coder -and !$AllowChinese) { throw 'The coding model (Qwen2.5-Coder, Alibaba) is from China. Add -AllowChinese to download it.' }
$chinese='(?i)qwen|deepseek'
$plan=New-Object System.Collections.ArrayList
function Add-Asset($Url,$File,$Sha,$Size) { [void]$plan.Add([pscustomobject]@{Url=$Url;File=$File;Sha=$Sha;Size=[long]$Size}) }
# A file that is already here is only checked. A download takes its name only
# after its hash matches.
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
Add-Asset "$base/llama-b13863-bin-win-cpu-x64.zip" .tools/llama.zip bc2450096f2ea7d178f7479a00edc008176bb3a6db47b46e03404c02e36a0f78 27841785
if (!$CpuOnly) {
    Add-Asset "$base/llama-b13863-bin-win-vulkan-x64.zip" .tools/vk.zip 20467695d754d1339914a7415156fe6de7cec3fa73f15d95ece4d4710a19968b 31264206
}
$list=@{}
foreach($entry in (Get-Content extra-models.txt)) {
    if (!$entry.Trim()) { continue }
    $repo,$rev,$name,$size,$sha=$entry.Split(' ')
    $list[$name]=[pscustomobject]@{Url="https://huggingface.co/$repo/resolve/$rev/$name";Sha=$sha;Size=$size}
}
function Add-Listed($Name,$Folder) { $m=$list[$Name]; Add-Asset $m.Url "$Folder/$Name" $m.Sha $m.Size }
$installed=@(Get-ChildItem models -Filter *.gguf -ErrorAction SilentlyContinue | Where-Object Name -notmatch 'mmproj')
$asked=$Large -or $Coder -or $AllModels
if ($installed.Count -and !$asked) {
    Write-Output "Using the models already in the models folder: $($installed.Name -join ', ')"
} else {
    Add-Listed google_gemma-3-1b-it-Q4_K_M.gguf models
}
if ($Large -and !$AllModels) { Add-Listed gemma-3-4b-it-Q4_K_M.gguf models }
if ($AllowChinese -and ($asked -or !$installed.Count)) {
    Add-Asset 'https://huggingface.co/Qwen/Qwen3-0.6B-GGUF/resolve/23749fefcc72300e3a2ad315e1317431b06b590a/Qwen3-0.6B-Q8_0.gguf' models/Qwen3-0.6B-Q8_0.gguf 9465e63a22add5354d9bb4b99e90117043c7124007664907259bd16d043bb031 639446688
    if ($Large -or $AllModels) {
        Add-Asset 'https://huggingface.co/Qwen/Qwen3-4B-GGUF/resolve/bc640142c66e1fdd12af0bd68f40445458f3869b/Qwen3-4B-Q4_K_M.gguf' models/Qwen3-4B-Q4_K_M.gguf 7485fe6f11af29433bc51cab58009521f205840f5b4ae3a32fa7f92e8534fdf5 2497280256
    }
    if ($Coder -or $AllModels) {
        Add-Asset 'https://huggingface.co/Qwen/Qwen2.5-Coder-7B-Instruct-GGUF/resolve/13fb94bfda8c8cf22497dc57b78f391a9acb426a/qwen2.5-coder-7b-instruct-q4_k_m.gguf' models/qwen2.5-coder-7b-instruct-q4_k_m.gguf 509287f78cb4d4cf6b3843734733b914b2c158e43e22a7f4bf5e963800894d3c 4683073536
    }
}
if ($AllModels) {
    foreach($name in $list.Keys) {
        if ($name -like '*.bin' -or (!$AllowChinese -and $name -match $chinese)) { continue }
        if (!($plan | Where-Object File -eq "models/$name")) { Add-Listed $name models }
    }
}
if ($Voice) {
    Add-Listed ggml-small.bin runtime/voice
    Add-Asset 'https://github.com/ggml-org/whisper.cpp/releases/download/b5907/whisper-bin-x64.zip' .tools/voice.zip ecca07b277d943e9b9f4712856a144b857271a6b333104e511e1988e80db582b 9168428
}

# Engine, device and disk, then exactly what will be downloaded.
$need=[long]0
foreach($a in $plan) { if (!(Test-Path -LiteralPath $a.File)) { $need+=$a.Size } }
$gpu=@(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue | ForEach-Object Name) -join ', '
$free=(Get-PSDrive -Name (Get-Location).Drive.Name).Free
Write-Output ("Engine: llama.cpp b13863 (CPU{0})" -f $(if($CpuOnly){''}else{' and Vulkan'}))
Write-Output "Graphics: $(if($gpu){$gpu}else{'not detected'})"
Write-Output ("Disk: {0:N1} GB free, {1:N1} GB to download" -f ($free/1GB),($need/1GB))
foreach($a in $plan) {
    $state=if(Test-Path -LiteralPath $a.File){'present, will be verified'}else{'{0:N0} MB' -f ($a.Size/1MB)}
    Write-Output "  $($a.File)  [$state]  $(([uri]$a.Url).Host)"
}
if ($PlanOnly) { return }
# Archives are unpacked too, so leave room beyond the downloads.
if ($need -and $free -lt $need+1GB) { throw 'Not enough free disk space.' }
if ($need -and !$Yes -and ![Console]::IsInputRedirected) {
    if ((Read-Host 'Download these files? (y/N)') -notmatch '^[yY]') { throw 'Nothing was downloaded.' }
}
New-Item -ItemType Directory -Force .tools,models,runtime | Out-Null
if ($Voice) { New-Item -ItemType Directory -Force runtime/voice | Out-Null }
foreach($a in $plan) { Get-VerifiedAsset $a.Url $a.File $a.Sha }
tar.exe -xf .tools/llama.zip -C runtime
if ($LASTEXITCODE) { throw 'CPU extraction failed' }
if (!$CpuOnly) {
    New-Item -ItemType Directory -Force runtime/vulkan | Out-Null
    tar.exe -xf .tools/vk.zip -C runtime/vulkan
    if ($LASTEXITCODE) { throw 'Vulkan extraction failed' }
}
if ($Voice) {
    tar.exe -xf .tools/voice.zip -C runtime/voice
    if ($LASTEXITCODE) { throw 'Whisper extraction failed' }
}
if (!$Prebuilt) {
    $go=if(Test-Path .tools/go/bin/go.exe){'.\.tools\go\bin\go.exe'}else{'go'}
    & $go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    & $go build -o qook-llm-host.exe .
    if ($LASTEXITCODE) { throw 'Build failed' }
}
if (!(Test-Path qook-llm-host.exe)) { throw 'Missing executable' }
Write-Output 'Start: .\qook-llm-host.exe   then type your first question in the page that opens.'
