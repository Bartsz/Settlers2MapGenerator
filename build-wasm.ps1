param(
    [string]$OutDir = "dist",
    [ValidateSet("tinygo", "go")]
    [string]$Compiler = "tinygo",
    [switch]$KeepInlining,
    [switch]$SkipWasmOpt
)

$ErrorActionPreference = "Stop"

$staticOut = Join-Path $OutDir "static"
New-Item -ItemType Directory -Path $staticOut -Force | Out-Null

$wasmOut = Join-Path $staticOut "settlers2.wasm"

function Resolve-ToolPath {
    param([string]$Name, [string[]]$FallbackPaths)
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($p in $FallbackPaths) {
        if (Test-Path $p) { return $p }
    }
    return $null
}

$wasmOpt = Resolve-ToolPath "wasm-opt" @(
    (Join-Path $env:LOCALAPPDATA "Programs\binaryen\bin\wasm-opt.exe")
)

if ($Compiler -eq "tinygo") {
    $tinygo = Resolve-ToolPath "tinygo" @(
        (Join-Path $env:LOCALAPPDATA "Programs\tinygo\bin\tinygo.exe"),
        "C:\tinygo\bin\tinygo.exe"
    )
    if (-not $tinygo) {
        throw "Could not locate tinygo. Install TinyGo or run with -Compiler go."
    }
    if ($wasmOpt -and -not $env:WASMOPT) {
        $env:WASMOPT = $wasmOpt
    }

    $tinygoRoot = (& $tinygo env TINYGOROOT).Trim()
    $wasmExec = Join-Path $tinygoRoot "targets\wasm_exec.js"
    if (-not (Test-Path $wasmExec)) {
        throw "Could not locate wasm_exec.js in TINYGOROOT ($tinygoRoot)"
    }

    $buildArgs = @(
        "build",
        "-target=wasm",
        "-opt=z",
        "-no-debug",
        "-panic=trap",
        "-o", $wasmOut,
        "./cmd/wasm"
    )

    Write-Host "Running: tinygo $($buildArgs -join ' ')"
    & $tinygo @buildArgs
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
} else {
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
}

if (-not $SkipWasmOpt -and $wasmOpt) {
    Write-Host "Running: wasm-opt -Oz on $wasmOut"
    & $wasmOpt -Oz --enable-bulk-memory --enable-mutable-globals --enable-sign-ext --enable-nontrapping-float-to-int $wasmOut -o $wasmOut
    if ($LASTEXITCODE -ne 0) {
        exit $LASTEXITCODE
    }
}

Copy-Item -Path "static\index.html" -Destination (Join-Path $OutDir "index.html") -Force
Copy-Item -Path "static\styles.css", "static\code.js", "static\wasm_worker.js" -Destination $staticOut -Force
Copy-Item -Path $wasmExec -Destination (Join-Path $staticOut "wasm_exec.js") -Force

$file = Get-Item $wasmOut
$sizeKB = [math]::Round($file.Length / 1KB, 1)
$sizeMB = [math]::Round($file.Length / 1MB, 2)
Write-Host "Built WASM bundle ($Compiler) in $OutDir (settlers2.wasm: $sizeKB KB / $sizeMB MB / $($file.Length) bytes)"
