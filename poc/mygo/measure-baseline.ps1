param(
    [switch]$SkipLaunch,
    [switch]$KeepRunning,
    [string]$ExePath = (Join-Path $PSScriptRoot "..\..\dist\bin\shareme.exe"),
    [int]$Samples = 6,
    [int]$IntervalSeconds = 5
)

$ErrorActionPreference = "Stop"

function Get-TreeRSSMB([int]$RootPid) {
    $all = Get-CimInstance Win32_Process
    $ids = New-Object System.Collections.Generic.HashSet[int]
    [void]$ids.Add($RootPid)
    $added = $true
    while ($added) {
        $added = $false
        foreach ($p in $all) {
            if ($ids.Contains([int]$p.ParentProcessId) -and -not $ids.Contains([int]$p.ProcessId)) {
                [void]$ids.Add([int]$p.ProcessId)
                $added = $true
            }
        }
    }
    $sum = 0.0
    $names = @()
    foreach ($id in $ids) {
        $proc = Get-Process -Id $id -ErrorAction SilentlyContinue
        if ($proc) {
            $sum += $proc.WorkingSet64
            $names += $proc.ProcessName
        }
    }
    return [pscustomobject]@{ RSSMB = [math]::Round($sum / 1MB, 1); Names = ($names -join ", ") }
}

function Sample-Loop([int]$RootPid) {
    $values = @()
    for ($i = 1; $i -le $Samples; $i++) {
        $t = Get-TreeRSSMB -RootPid $RootPid
        Write-Output ("  sample {0}: {1} MB  [{2}]" -f $i, $t.RSSMB, $t.Names)
        $values += $t.RSSMB
        if ($i -lt $Samples) { Start-Sleep -Seconds $IntervalSeconds }
    }
    $avg = [math]::Round(($values | Measure-Object -Average).Average, 1)
    $peak = ($values | Measure-Object -Maximum).Maximum
    Write-Output ("RESULT: avg={0} MB peak={1} MB" -f $avg, $peak)
}

if ($SkipLaunch) {
    $running = Get-Process -Name "shareme" -ErrorAction SilentlyContinue
    if (-not $running) {
        Write-Output "No running shareme.exe found. Start the app first (ball only, then open the workbench) and rerun with -SkipLaunch."
        exit 1
    }
    Write-Output ("Sampling existing shareme.exe tree (pid {0})..." -f $running[0].Id)
    Sample-Loop -RootPid $running[0].Id
    exit 0
}

if (-not (Test-Path -LiteralPath $ExePath)) {
    Write-Output ("shareme.exe not found: {0}" -f $ExePath)
    Write-Output "Build it first: powershell -ExecutionPolicy Bypass -File .\scripts\build-desktop.ps1 -Platform windows/amd64"
    exit 1
}

Write-Output "Phase 1 (ball only): launching $ExePath"
$proc = Start-Process -FilePath $ExePath -PassThru
try {
    Start-Sleep -Seconds 3
    Sample-Loop -RootPid $proc.Id
    Write-Output ""
    if ($KeepRunning) {
        Write-Output ("Instance kept running (pid {0}). Open the workbench (double-click the floating ball)," -f $proc.Id)
        Write-Output "then run in another terminal: powershell -ExecutionPolicy Bypass -File measure-baseline.ps1 -SkipLaunch"
        Write-Output ("Stop it afterwards with: Stop-Process -Id {0}" -f $proc.Id)
    } else {
        Write-Output "Phase 2 (workbench open) needs the instance alive; rerun with -KeepRunning,"
        Write-Output "open the workbench, then sample with: powershell -ExecutionPolicy Bypass -File measure-baseline.ps1 -SkipLaunch"
    }
} finally {
    if (-not $KeepRunning -and -not $proc.HasExited) {
        Stop-Process -Id $proc.Id -Force
        Write-Output "Stopped the instance started by this script."
    }
}
