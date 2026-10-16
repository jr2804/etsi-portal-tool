# Browser debug helper: start / stop / status a CDP-enabled browser.
#
# Why: browser tracing (scripts/trace_upload.py, jev-ultrafast on top of
# browser-harness) needs a browser that exposes the DevTools protocol.
# browser-harness does not launch one itself on Windows - it looks for an
# existing port and fails with "DevToolsActivePort not found ... or set
# BU_CDP_WS". This script owns that browser so agents can start and stop it
# without hand-rolled command lines.
#
# Usage
#   powershell -NoProfile -File scripts/browser_debug.ps1 start  [-Port 9333]
#   powershell -NoProfile -File scripts/browser_debug.ps1 stop
#   powershell -NoProfile -File scripts/browser_debug.ps1 status
# or through mise:  mise run browser / browser-stop / browser-status
#
# start writes the WebSocket URL to <state>/ws.txt, which trace_upload.py
# reads when BU_CDP_WS is not set. Only the instances started here (matched by
# the debug port or the state directory) are ever stopped - a normally running
# Edge/Chrome window is left alone.

[CmdletBinding()]
param(
    [Parameter(Position = 0)]
    [ValidateSet('start', 'stop', 'status')]
    [string]$Action = 'status',

    [int]$Port = 9333,

    [switch]$Headed
)

$ErrorActionPreference = 'Stop'
$StateDir = Join-Path $env:TEMP 'etsi-portal-tool-browser'
$ProfileDir = Join-Path $StateDir 'profile'
$WsFile = Join-Path $StateDir 'ws.txt'
$VersionUrl = "http://127.0.0.1:$Port/json/version"

function Get-BrowserExe {
    $candidates = @(
        (Join-Path $env:ProgramFiles 'Google\Chrome\Application\chrome.exe'),
        (Join-Path ${env:ProgramFiles(x86)} 'Google\Chrome\Application\chrome.exe'),
        (Join-Path $env:LOCALAPPDATA 'Google\Chrome\Application\chrome.exe'),
        (Join-Path ${env:ProgramFiles(x86)} 'Microsoft\Edge\Application\msedge.exe'),
        (Join-Path $env:ProgramFiles 'Microsoft\Edge\Application\msedge.exe')
    )
    foreach ($c in $candidates) { if ($c -and (Test-Path -LiteralPath $c)) { return $c } }
    throw 'no Chrome or Edge found in the usual install locations'
}

function Get-CdpWs {
    try {
        $v = Invoke-RestMethod -Uri $VersionUrl -TimeoutSec 3
        return $v.webSocketDebuggerUrl
    } catch {
        return $null
    }
}

# The browser parent process carries the port/profile flags; its children do
# not, so a tree kill from the parent is what actually stops the browser.
function Get-DebugProcesses {
    Get-CimInstance Win32_Process -Filter "Name='msedge.exe' OR Name='chrome.exe'" -ErrorAction SilentlyContinue |
        Where-Object {
            $_.CommandLine -and (
                $_.CommandLine -match "--remote-debugging-port=$Port" -or
                $_.CommandLine -match [regex]::Escape($ProfileDir)
            )
        }
}

switch ($Action) {
    'start' {
        New-Item -ItemType Directory -Force -Path $StateDir, $ProfileDir | Out-Null

        $ws = Get-CdpWs
        if ($ws) {
            [System.IO.File]::WriteAllText($WsFile, $ws)
            Write-Host "already running on port $Port"
            Write-Host "BU_CDP_WS=$ws"
            exit 0
        }

        $exe = Get-BrowserExe
        $args = @(
            "--remote-debugging-port=$Port",
            "--user-data-dir=$ProfileDir",
            '--no-first-run',
            '--no-default-browser-check',
            '--disable-features=Translate'
        )
        if (-not $Headed) { $args += '--headless=new' }
        $args += 'about:blank'

        Start-Process -FilePath $exe -ArgumentList $args -WindowStyle Hidden
        Write-Host "starting $([System.IO.Path]::GetFileName($exe)) on port $Port ..."

        $deadline = (Get-Date).AddSeconds(20)
        while ((Get-Date) -lt $deadline) {
            Start-Sleep -Milliseconds 400
            $ws = Get-CdpWs
            if ($ws) { break }
        }
        if (-not $ws) {
            throw "browser did not expose CDP on port $Port within 20s (profile: $ProfileDir)"
        }
        [System.IO.File]::WriteAllText($WsFile, $ws)
        Write-Host "ready"
        Write-Host "BU_CDP_WS=$ws"
        Write-Host "ws file: $WsFile (trace_upload.py reads this when BU_CDP_WS is unset)"
    }

    'stop' {
        $procs = @(Get-DebugProcesses)
        if (-not $procs) {
            Write-Host "no debug browser instance on port $Port"
            Remove-Item -LiteralPath $WsFile -ErrorAction SilentlyContinue
            exit 0
        }
        # Kill the tree of the process that owns the debugging port first.
        $parent = $procs | Where-Object { $_.CommandLine -match "--remote-debugging-port=$Port" } | Select-Object -First 1
        if ($parent) {
            & taskkill.exe /PID $parent.ProcessId /T /F 2>&1 | Out-Null
        }
        Start-Sleep -Milliseconds 800
        $left = @(Get-DebugProcesses)
        foreach ($p in $left) { Stop-Process -Id $p.ProcessId -Force -ErrorAction SilentlyContinue }
        Start-Sleep -Milliseconds 500

        $after = @(Get-DebugProcesses)
        Remove-Item -LiteralPath $WsFile -ErrorAction SilentlyContinue
        Write-Host "stopped $($procs.Count - $after.Count) of $($procs.Count) debug process(es); $($after.Count) still alive"
        exit 0
    }

    'status' {
        $procs = @(Get-DebugProcesses)
        $ws = Get-CdpWs
        Write-Host "cdp port $Port : $(if ($ws) { 'reachable' } else { 'not reachable' })"
        if ($ws) { Write-Host "BU_CDP_WS=$ws" }
        Write-Host "debug processes matching port/profile: $($procs.Count)"
        if (Test-Path -LiteralPath $WsFile) {
            Write-Host "ws file: $WsFile"
        }
        exit 0
    }
}
