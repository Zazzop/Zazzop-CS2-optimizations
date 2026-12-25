#requires -Version 5.1
<#
  Runs every read-only command, each in its own Windows PowerShell 5.1 process, the way a user does.
  Fails if one exits with an error, prints an error, or touches the backup folder. Changes nothing.
  Add a line to $runs for a new script; the test fails when a script in .\scripts is missing from the list.
#>
[CmdletBinding()]
param()
if ($PSVersionTable.PSEdition -eq 'Core') { throw 'Run this with Windows PowerShell 5.1 (powershell.exe).' }
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$ps = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
$backup = Join-Path $env:ProgramData 'Zazzop-CS2'
$out = [System.IO.Path]::GetTempFileName(); $err = [System.IO.Path]::GetTempFileName()

function Get-BackupListing {
    if (-not (Test-Path $backup)) { return 'absent' }
    'present ' + (@(Get-ChildItem $backup -Recurse -Force -ErrorAction SilentlyContinue | ForEach-Object { "$($_.FullName) $($_.LastWriteTimeUtc.Ticks)" }) -join '|')
}

$runs = @(
    'Preview.ps1 -Profile SafeCompetitive'
    'Preview.ps1 -Profile AggressiveCompetitive'
    'Preview.ps1 -Profile ExtremeExperimental -Hags -QosDscp -NoFullscreenOptimizations -ResetTcp -PreferWifi5GHz'
    'Apply.ps1 -Profile SafeCompetitive -Steps Network,GPU -Preview'
    'Audit.ps1'
    'Dns.ps1 -Test -Rounds 1'
    'Dns.ps1 -Set Cloudflare -Preview'
    'NetworkTest.ps1 -Rounds 10'
    'Gpu.ps1'
    'Gpu.ps1 -Json'
    'Gpu.ps1 -Bottleneck -Seconds 20'
    'Cs2.ps1'
    'Cs2.ps1 -Json'
    'Cs2.ps1 -LaunchOptions'
    'Cs2.ps1 -ListBackups'
    'FaceitCheck.ps1'
    'FaceitCheck.ps1 -Json'
    'HealthCheck.ps1'
    'HealthCheck.ps1 -Json'
    'Benchmark.ps1 -List'
    'Benchmark.ps1 -Save ci -Windows 1'
    'Snapshot.ps1'
    'Snapshot.ps1 -List'
    'PowerPlan.ps1'
    'PowerPlan.ps1 -Set LowLatency -PowerPlanOnLaptop -Preview'
    'Hardware.ps1 -Interrupts'
    'Services.ps1'
    'Services.ps1 -Show Tasks'
    'Services.ps1 -Show Apps -Json'
    'Services.ps1 -Show Features'
)
$codes = @{ FaceitCheck = 0, 1, 3; HealthCheck = 0, 1 }   # these report the state of the PC in the exit code
$notRun = @('Restore')   # changes the PC; covered by tests\Integration
$before = Get-BackupListing
$failed = @()
foreach ($s in Get-ChildItem (Join-Path $root 'scripts') -Filter *.ps1) {
    if ($notRun -notcontains $s.BaseName -and -not @($runs | Where-Object { $_ -like "$($s.Name)*" }).Count) { $failed += "$($s.Name) (not in the list of tests\ci\Preview.ps1)" }
}
foreach ($run in $runs) {
    $name, $arguments = $run -split ' ', 2
    $argList = "-NoProfile -ExecutionPolicy Bypass -File `"$(Join-Path $root "scripts\$name")`" $arguments"
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $p = Start-Process $ps -ArgumentList $argList -Wait -PassThru -NoNewWindow -RedirectStandardOutput $out -RedirectStandardError $err
    $errText = "$(Get-Content $err -Raw)".Trim()
    $problems = @()
    $fine = $codes[($name -replace '\.ps1$', '')]; if (-not $fine) { $fine = @(0) }
    if ($fine -notcontains $p.ExitCode) { $problems += "exit code $($p.ExitCode)" }
    if ($errText) { $problems += 'error output' }
    if ((Get-BackupListing) -ne $before) { $problems += "changed $backup" }
    if ($problems) {
        $failed += $run
        Write-Host "[FAIL] ${run}: $($problems -join ', ')" -ForegroundColor Red
        Get-Content $out | Write-Host
        Write-Host $errText -ForegroundColor Red
    } else {
        Write-Host ("[ OK ] {0} ({1:N1} s, {2} lines)" -f $run, $sw.Elapsed.TotalSeconds, @(Get-Content $out).Count) -ForegroundColor Green
    }
}
Remove-Item $out, $err -ErrorAction SilentlyContinue
if ($failed) { Write-Host "Failed: $($failed -join ', ')" -ForegroundColor Red; exit 1 }
