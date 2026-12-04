<#
.SYNOPSIS
  Build shareme desktop app.
.DESCRIPTION
  Builds the Wails v3 desktop shell (floatball + workbench) for windows/amd64 and
  windows/arm64 with a PerMonitorV2 DPI manifest on amd64. Other platforms use
  scripts/build-desktop.sh on their native CI runners.
.PARAMETER Platform
  Platform string (windows/amd64, windows/arm64).
.EXAMPLE
  .\scripts\build-desktop.ps1 -Platform windows/amd64
  .\scripts\build-desktop.ps1 windows/arm64
#>
param(
    [string]$Platform = "windows/amd64"
)

$ErrorActionPreference = "Stop"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectDir = Resolve-Path "$ScriptDir/.."
$BackendDir = "$ProjectDir/backend"

Write-Host "=== Building shareme desktop for $Platform ==="

if ($Platform -eq "windows/amd64" -or $Platform -eq "windows/arm64") {
    $Arch = if ($Platform -eq "windows/amd64") { "amd64" } else { "arm64" }
    $FrontendDir = "$ProjectDir/frontend"
    $SysoSource = "$ScriptDir/windows/rsrc_windows_amd64.syso"
    $SysoTarget = "$BackendDir/rsrc_windows_amd64.syso"

    if (-not (Test-Path "$FrontendDir/node_modules")) {
        & npm --prefix $FrontendDir ci
        if ($LASTEXITCODE -ne 0) {
            throw "frontend install failed (exit code $LASTEXITCODE)"
        }
    }

    & npm --prefix $FrontendDir run build
    if ($LASTEXITCODE -ne 0) {
        throw "frontend build failed (exit code $LASTEXITCODE)"
    }

    New-Item -ItemType Directory -Force -Path "$BackendDir/build/bin" | Out-Null
    if ($Arch -eq "amd64") {
        Copy-Item -Force $SysoSource $SysoTarget
    }

    Push-Location $BackendDir
    try {
        $env:GOTOOLCHAIN = "auto"
        $env:GOOS = "windows"
        $env:GOARCH = $Arch
        & go build -tags "wails3 production" -trimpath -ldflags "-w -s -H windowsgui" -o "build/bin/shareme.exe" .
        if ($LASTEXITCODE -ne 0) {
            throw "wails v3 build failed (exit code $LASTEXITCODE)"
        }
    } finally {
        Pop-Location
        if ($Arch -eq "amd64") {
            Remove-Item -Force -ErrorAction SilentlyContinue $SysoTarget
        }
    }

    Write-Host "=== Build complete: backend\build\bin\shareme.exe ==="
    exit 0
}

Write-Error "Unsupported platform for build-desktop.ps1: $Platform"
exit 1

