<#
.SYNOPSIS
  Build shareme desktop app.
.DESCRIPTION
  Builds the MyGo native desktop shell (floatball + workbench) with the
  go.mod-locked mygo CLI for windows/amd64 and windows/arm64. The compiled app
  lands in dist/bin/shareme.exe; mygo's own packaging (installer/dmg/archive)
  is skipped so the existing scripts keep naming and SHA256SUMS compatibility.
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

function Resolve-Version {
    $tag = ""
    try {
        $tag = & git -C $ProjectDir describe --tags --abbrev=0 2>$null
    } catch {
        # 无 tag 的浅克隆下 git 会写 stderr，Stop 偏好将其转为 NativeCommandError；
        # 捕获后继续走 ref 名兜底。
        $tag = ""
    }
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($tag)) {
        # 浅克隆的 CI checkout 可能没有本地 tag；tag 触发的构建可用 ref 名兜底。
        $tag = $env:GITHUB_REF_NAME
    }
    if ([string]::IsNullOrWhiteSpace($tag) -or $tag.Trim() -notmatch '^v?[0-9]') {
        return "dev"
    }
    return ($tag.Trim() -replace '^v', '')
}

$Version = Resolve-Version

Write-Host "=== Building shareme desktop for $Platform (version $Version) ==="

if ($Platform -eq "windows/amd64" -or $Platform -eq "windows/arm64") {
    $StageOut = "$ProjectDir/dist/mygo"
    $PlatformDir = $Platform -replace '/', '-'

    New-Item -ItemType Directory -Force -Path "$ProjectDir/dist/bin" | Out-Null

    Push-Location $BackendDir
    try {
        $env:GOTOOLCHAIN = "auto"
        $env:MYGO_LDFLAGS = "-X shareme/backend/internal/buildinfo.Version=$Version"
        & go tool mygo build -platform $Platform -skip-installer -skip-dmg -skip-notarize `
            -version $Version -o $StageOut ./cmd/shareme
        if ($LASTEXITCODE -ne 0) {
            throw "mygo build failed (exit code $LASTEXITCODE)"
        }
    } finally {
        Pop-Location
        Remove-Item Env:MYGO_LDFLAGS -ErrorAction SilentlyContinue
    }

    $BuiltExe = "$StageOut/$PlatformDir/shareme.exe"
    if (-not (Test-Path $BuiltExe)) {
        throw "mygo build output not found: $BuiltExe"
    }
    Copy-Item -Force -LiteralPath $BuiltExe -Destination "$ProjectDir/dist/bin/shareme.exe"

    Write-Host "=== Build complete: dist\bin\shareme.exe ==="
    exit 0
}

Write-Error "Unsupported platform for build-desktop.ps1: $Platform"
exit 1
