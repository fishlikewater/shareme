<#
.SYNOPSIS
  Build the shareme Windows installer with Inno Setup.
.DESCRIPTION
  Builds the desktop app, prepares the WebView2 Evergreen Bootstrapper, then
  compiles the per-user installer into dist/installer.
.PARAMETER Platform
  Platform string passed to build-desktop.ps1 (default windows/amd64).
.PARAMETER Version
  Installer/app version used in the output file name (default: git tag without
  the leading "v", GITHUB_REF_NAME fallback, then "dev").
.PARAMETER SkipWebView2Bundle
  Skip downloading/bundling the WebView2 bootstrapper; the installer will then
  prompt the user to install the runtime manually.
.EXAMPLE
  .\scripts\build-installer.ps1 -Version 0.1.0
#>
param(
    [string]$Platform = "windows/amd64",
    [string]$Version = "",
    [switch]$SkipWebView2Bundle
)

$ErrorActionPreference = "Stop"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectDir = Resolve-Path "$ScriptDir/.."

function Resolve-Version {
    $tag = & git -C $ProjectDir describe --tags --abbrev=0 2>$null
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
$CacheDir = "$InstallerDir/cache"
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

New-Item -ItemType Directory -Force -Path $CacheDir | Out-Null

if (-not $SkipWebView2Bundle) {
    $Bootstrapper = Join-Path $CacheDir "MicrosoftEdgeWebView2Setup.exe"
    if (-not (Test-Path $Bootstrapper)) {
        Write-Host "=== Downloading WebView2 Evergreen Bootstrapper ==="
        Invoke-WebRequest -Uri "https://go.microsoft.com/fwlink/p/?LinkId=2124703" -OutFile $Bootstrapper -UseBasicParsing
    }
    $signature = Get-AuthenticodeSignature $Bootstrapper
    if ($signature.Status -ne "Valid" -or $signature.SignerCertificate.Subject -notmatch "Microsoft") {
        Remove-Item -Force $Bootstrapper -ErrorAction SilentlyContinue
        throw "WebView2 bootstrapper signature validation failed (status: $($signature.Status))"
    }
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
$isccArgs = @("/DMyAppVersion=$Version")
if ($SkipWebView2Bundle) {
    $isccArgs += "/DSHAREME_SKIP_WEBVIEW2_BUNDLE=1"
}
$isccArgs += $IssFile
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
