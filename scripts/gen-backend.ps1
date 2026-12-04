<#
.SYNOPSIS
  Regenerate ioc wiring for the shareme backend.
.DESCRIPTION
  Runs ginctl for both entry packages (desktop root package and
  cmd/shareme-agent) and lists the generated zz_*.gen.go files.
.EXAMPLE
  .\scripts\gen-backend.ps1
#>
$ErrorActionPreference = "Stop"
$ScriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
$ProjectDir = Resolve-Path "$ScriptDir/.."
$BackendDir = "$ProjectDir/backend"

$Ginctl = "github.com/longxi-go/ioc/adaptors/gin/cmd/ginctl@v0.3.1"

Push-Location $BackendDir
try {
    $env:GOTOOLCHAIN = "auto"
    $env:GOTELEMETRY = "off"

    Write-Host "=== Generating ioc wiring for shareme/backend (desktop) ==="
    go run $Ginctl generate --entry . --roots ./internal/...
    if ($LASTEXITCODE -ne 0) { throw "ginctl generate failed for desktop entry" }

    Write-Host "=== Generating ioc wiring for shareme/backend (agent) ==="
    go run $Ginctl generate --entry ./cmd/shareme-agent --roots ./internal/...
    if ($LASTEXITCODE -ne 0) { throw "ginctl generate failed for agent entry" }

    Write-Host "=== Generated files ==="
    Get-ChildItem -Recurse -Filter "zz_*.gen.go" | ForEach-Object {
        $_.FullName.Substring($BackendDir.Length + 1)
    }
}
finally {
    Pop-Location
}
