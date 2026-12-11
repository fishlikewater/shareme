<#
.SYNOPSIS
  Unified build script for shareme -- builds the desktop app and packages for release.
.DESCRIPTION
  Two modes:
    - All-targets mode (default): builds desktop for DesktopPlatforms and packages them.
      Use for local release prep.
    - Single-platform CI mode (-Platform): builds and packages one platform only.
      Windows produces a single Inno Setup installer (shareme-setup-<version>.exe);
      other platforms build desktop + archive.
      Use in GitHub Actions matrix jobs.
.PARAMETER Platform
  Single platform for CI mode. When set, ignores -DesktopPlatforms.
  Values: windows/amd64, linux/amd64, linux/arm64, darwin/amd64, darwin/arm64, darwin/universal.
  windows/arm64 has no release artifact; Windows ARM64 runs the x64 build.
.PARAMETER SkipPackage
  Build but skip packaging step.
.PARAMETER DesktopPlatforms
  Comma-separated desktop platforms (all-targets mode only, default: windows/amd64).
.EXAMPLE
  # Local: build and package
  .\scripts\build.ps1

  # CI: single platform
  .\scripts\build.ps1 -Platform windows/amd64
  .\scripts\build.ps1 -Platform linux/arm64
#>

param(
    [string]$Platform = "",
    [switch]$SkipPackage,
    [string]$DesktopPlatforms = "windows/amd64"
)

$ErrorActionPreference = "Stop"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectDir = Resolve-Path "$ScriptDir/.."

# Determine mode
$CIMode = $Platform -ne ""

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

function Invoke-BuildDesktop {
    param([string]$P)
    & "$ScriptDir/build-desktop.ps1" -Platform $P
}

function Invoke-CIBuild {
    param([string]$P)

    Write-Host "`n========== CI Build: $P =========="

    # Windows ships only the installer; the packaging step compiles the desktop app itself.
    if ($P.StartsWith("windows")) {
        if ($SkipPackage) {
            Write-Host "`n--- Desktop ---"
            Invoke-BuildDesktop -P $P
        } else {
            Write-Host "`n--- Package ---"
            Invoke-Package -P $P
        }
        return
    }

    # Desktop
    Write-Host "`n--- Desktop ---"
    Invoke-BuildDesktop -P $P

    # Package
    if (-not $SkipPackage) {
        Write-Host "`n--- Package ---"
        Invoke-Package -P $P
    }
}

function Invoke-Package {
    param([string]$P)

    $releaseDir = "$ProjectDir\dist\release"
    New-Item -ItemType Directory -Force -Path $releaseDir | Out-Null

    # Windows ships a single per-user installer built by Inno Setup; no zip, no agent.
    if ($P.StartsWith("windows")) {
        Write-Host "Building Windows installer ($P, version $Version) ..."
        & "$ScriptDir/build-installer.ps1" -Platform $P -Version $Version
        if ($LASTEXITCODE -ne 0) {
            throw "installer build failed (exit code $LASTEXITCODE)"
        }
        $setupExe = "$ProjectDir\dist\installer\shareme-setup-$Version.exe"
        if (-not (Test-Path $setupExe)) {
            throw "installer output not found: $setupExe"
        }
        Copy-Item -Force -LiteralPath $setupExe -Destination $releaseDir
        Write-Host "Release asset created: $releaseDir\shareme-setup-$Version.exe"
        return
    }

    $platformMap = @{
        "linux/amd64"      = @{ Name = "shareme-linux-amd64";      Ext = ".tar.gz"; Desktop = "dist\bin\shareme" }
        "linux/arm64"      = @{ Name = "shareme-linux-arm64";      Ext = ".tar.gz"; Desktop = "dist\bin\shareme" }
        "darwin/amd64"     = @{ Name = "shareme-darwin-amd64";     Ext = ".zip";    Desktop = "dist\bin\shareme.app" }
        "darwin/arm64"     = @{ Name = "shareme-darwin-arm64";     Ext = ".zip";    Desktop = "dist\bin\shareme.app" }
        "darwin/universal" = @{ Name = "shareme-darwin-universal"; Ext = ".zip";    Desktop = "dist\bin\shareme.app" }
    }

    $info = $platformMap[$P]
    if (-not $info) {
        throw "Unknown platform for packaging: $P"
    }

    $pkgDir = "$ProjectDir\dist\package\$($info.Name)"

    New-Item -ItemType Directory -Force -Path $pkgDir | Out-Null

    if (Test-Path $info.Desktop) {
        Copy-Item -Recurse -Force -LiteralPath $info.Desktop -Destination "$pkgDir\"
    } else {
        throw "Desktop artifact not found: $($info.Desktop)"
    }

    $archive = "$releaseDir\$($info.Name)$($info.Ext)"
    Write-Host "Packaging $archive ..."

    if ($P.StartsWith("linux")) {
        & tar -czf $archive -C $pkgDir .
        if ($LASTEXITCODE -ne 0) { throw "tar failed" }
    } else {
        Compress-Archive -Path "$pkgDir\*" -DestinationPath $archive -Force
    }

    Write-Host "Package created: $archive"
}

# --- Main ---

if ($CIMode) {
    Invoke-CIBuild -P $Platform
    Write-Host "`n========== Done: dist\release\ =========="
    exit 0
}

# All-targets mode (local dev)
$platforms = $DesktopPlatforms -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ }

Write-Host "`n========== Building Desktop =========="
foreach ($p in $platforms) {
    Invoke-BuildDesktop -P $p
}

if (-not $SkipPackage) {
    Write-Host "`n========== Packaging =========="
    foreach ($p in $platforms) {
        Invoke-Package -P $p
    }
    Write-Host "`n========== Release assets in dist\release\ =========="
}
