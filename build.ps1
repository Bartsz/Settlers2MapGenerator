param(
    [string]$Output = "bin\Settlers2_Generator.exe",
    [switch]$GuiOnly,
    [switch]$KeepInlining,
    [switch]$Upx
)

$ErrorActionPreference = "Stop"

$outDir = Split-Path -Parent $Output
if ($outDir -and -not (Test-Path $outDir)) {
    New-Item -ItemType Directory -Path $outDir -Force | Out-Null
}

$env:CGO_ENABLED = "0"

$ldflags = "-s -w"
if ($GuiOnly) {
    $ldflags += " -H=windowsgui"
}

$buildArgs = @(
    "build",
    "-trimpath",
    "-buildvcs=false"
)

if (-not $KeepInlining) {
    $buildArgs += '-gcflags=all=-l'
}

$buildArgs += @(
    "-ldflags=$ldflags",
    "-o", $Output,
    "."
)

Write-Host "Running: go $($buildArgs -join ' ')"
& go @buildArgs
if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
}

if ($Upx) {
    $upxCmd = Get-Command upx -ErrorAction SilentlyContinue
    if (-not $upxCmd) {
        Write-Warning "UPX not found in PATH; skipping binary compression."
    } else {
        & upx --best --lzma $Output
        if ($LASTEXITCODE -ne 0) {
            exit $LASTEXITCODE
        }
    }
}

$file = Get-Item $Output
$sizeMB = [math]::Round($file.Length / 1MB, 2)
Write-Host "Built: $($file.FullName) ($sizeMB MB / $($file.Length) bytes)"
