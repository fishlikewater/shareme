<#
.SYNOPSIS
  Build the shareme Windows installer with Inno Setup.
.DESCRIPTION
  Builds the native MyGo desktop app, then compiles the per-user installer
  into dist/installer. The app is fully self-contained; no system browser
  runtime is required on the target machine.
.PARAMETER Platform
  Platform string passed to build-desktop.ps1 (default windows/amd64).
.PARAMETER Version
  Installer/app version used in the output file name (default: git tag without
  the leading "v", GITHUB_REF_NAME fallback, then "dev").
.EXAMPLE
  .\scripts\build-installer.ps1 -Version 0.1.0
#>
param(
    [string]$Platform = "windows/amd64",
    [string]$Version = ""
)

$ErrorActionPreference = "Stop"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectDir = Resolve-Path "$ScriptDir/.."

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

if ([string]::IsNullOrWhiteSpace($Version)) {
    $Version = Resolve-Version
}
$InstallerDir = "$ProjectDir/dist/installer"
$IssFile = "$ScriptDir/installer/shareme.iss"

Write-Host "=== Building shareme installer $Version ($Platform) ==="

& "$ScriptDir/build-desktop.ps1" -Platform $Platform
if ($LASTEXITCODE -ne 0) {
    throw "desktop build failed (exit code $LASTEXITCODE)"
}

$AppExe = "$ProjectDir/dist/bin/shareme.exe"
if (-not (Test-Path $AppExe)) {
    throw "desktop build output not found: $AppExe"
}

$isccCandidates = @(
    "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe",
    "$env:ProgramFiles\Inno Setup 6\ISCC.exe",
    (Join-Path $env:LOCALAPPDATA "Programs\Inno Setup 6\ISCC.exe")
)
$iscc = $isccCandidates | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) {
    $command = Get-Command iscc -ErrorAction SilentlyContinue
    if ($command) {
        $iscc = $command.Source
    }
}
if (-not $iscc) {
    throw "Inno Setup 6 (ISCC.exe) not found. Install it first: winget install --id JRSoftware.InnoSetup -e"
}

Write-Host "=== Compiling installer with Inno Setup ==="
$isccArgs = @("/DMyAppVersion=$Version", $IssFile)
& $iscc @isccArgs
if ($LASTEXITCODE -ne 0) {
    throw "Inno Setup compile failed (exit code $LASTEXITCODE)"
}

$SetupExe = "$InstallerDir/shareme-setup-$Version.exe"
if (-not (Test-Path $SetupExe)) {
    throw "installer output not found: $SetupExe"
}

$sizeMB = [math]::Round((Get-Item $SetupExe).Length / 1MB, 1)
Write-Host "=== Installer ready: $SetupExe ($sizeMB MB) ==="
