# Updates this folder from a downloaded bundle. Models, runtime and config are not
# touched. The bundle must match SHA256SUMS beside it; on failure the old files
# come back.
param([Parameter(Mandatory=$true)][string]$Zip)
$ErrorActionPreference='Stop'
$root=$PSScriptRoot
$Zip=(Resolve-Path -LiteralPath $Zip).Path
$exe=Join-Path $root 'qook-llm-host.exe'
if (Get-Process qook-llm-host -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $exe }) { throw 'Exit QOOK before updating.' }
$sums=Join-Path (Split-Path $Zip) 'SHA256SUMS'
if (!(Test-Path -LiteralPath $sums)) { throw 'Put SHA256SUMS from the same release next to the zip.' }
$name=Split-Path $Zip -Leaf
$line=Get-Content -LiteralPath $sums | Where-Object { ($_ -split '\s+')[1] -eq $name } | Select-Object -First 1
if (!$line -or (Get-FileHash -LiteralPath $Zip).Hash -ne ($line -split '\s+')[0]) { throw "Hash mismatch: $name" }
$new=Join-Path $root '.update\new'
$old=Join-Path $root '.update\previous'
if (Test-Path -LiteralPath (Join-Path $root '.update')) { Remove-Item -LiteralPath (Join-Path $root '.update') -Recurse -Force }
New-Item -ItemType Directory -Force $new,$old | Out-Null
Expand-Archive -LiteralPath $Zip -DestinationPath $new
# The new program has to start before anything is replaced.
$version=try { & (Join-Path $new 'qook-llm-host.exe') --version } catch { $null }
if (!$version -or $LASTEXITCODE) { throw 'The new program does not run. Nothing was changed.' }
$files=Get-ChildItem -LiteralPath $new -File
$done=@()
try {
    foreach ($f in $files) {
        $target=Join-Path $root $f.Name
        if (Test-Path -LiteralPath $target) { Copy-Item -LiteralPath $target -Destination $old }
    }
    foreach ($f in $files) {
        Copy-Item -LiteralPath $f.FullName -Destination (Join-Path $root $f.Name) -Force
        $done+=$f.Name
    }
} catch {
    $why=$_
    # Only what was replaced is put back; one file must not stop the others.
    $left=@()
    foreach ($name in $done) {
        $saved=Join-Path $old $name
        try {
            if (Test-Path -LiteralPath $saved) { Copy-Item -LiteralPath $saved -Destination (Join-Path $root $name) -Force }
            else { Remove-Item -LiteralPath (Join-Path $root $name) }
        } catch { $left+=$name }
    }
    if ($left) { throw "Update failed. Copy these back from .update\previous: $($left -join ', ') ($why)" }
    throw "Update failed, the previous files were put back: $why"
}
Write-Output "Updated to $version. Previous files are in .update\previous"
