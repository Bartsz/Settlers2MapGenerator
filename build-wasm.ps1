param(
    [string]$OutDir = "dist",
    [switch]$KeepInlining
)

$ErrorActionPreference = "Stop"

$staticOut = Join-Path $OutDir "static"
New-Item -ItemType Directory -Path $staticOut -Force | Out-Null

$goroot = (& go env GOROOT).Trim()
$wasmExec = Join-Path $goroot "lib\wasm\wasm_exec.js"
if (-not (Test-Path $wasmExec)) {
    $wasmExec = Join-Path $goroot "misc\wasm\wasm_exec.js"
}
if (-not (Test-Path $wasmExec)) {
    throw "Could not locate wasm_exec.js in GOROOT ($goroot)"
}

$env:GOOS = "js"
$env:GOARCH = "wasm"
$env:CGO_ENABLED = "0"

$wasmOut = Join-Path $staticOut "settlers2.wasm"
$buildArgs = @(
    "build",
    "-trimpath",
    "-buildvcs=false"
)
if (-not $KeepInlining) {
    $buildArgs += "-gcflags=all=-l"
}
$buildArgs += @(
    "-ldflags=-s -w",
    "-o", $wasmOut,
    "./cmd/wasm"
)

Write-Host "Running: GOOS=js GOARCH=wasm go $($buildArgs -join ' ')"
& go @buildArgs
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

Copy-Item -Path "static\index.html" -Destination (Join-Path $OutDir "index.html") -Force
Copy-Item -Path "static\styles.css", "static\code.js", "static\wasm_worker.js" -Destination $staticOut -Force
Copy-Item -Path $wasmExec -Destination (Join-Path $staticOut "wasm_exec.js") -Force

$file = Get-Item $wasmOut
$sizeMB = [math]::Round($file.Length / 1MB, 2)
Write-Host "Built WASM bundle in $OutDir (settlers2.wasm: $sizeMB MB / $($file.Length) bytes)"
