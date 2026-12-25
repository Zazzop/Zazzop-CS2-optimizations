#requires -Version 5.1
<#
  Runs Audit and every step script with -Preview, each in its own Windows PowerShell 5.1 process.
  Fails if one exits with an error, prints an error, or touches the backup folder. Changes nothing.
  New files in .\scripts are picked up automatically.
#>
[CmdletBinding()]
param()
if ($PSVersionTable.PSEdition -eq 'Core') { throw 'Run this with Windows PowerShell 5.1 (powershell.exe).' }
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$ps = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
$backup = Join-Path $env:ProgramData 'CS-FPS-OS'
$out = [System.IO.Path]::GetTempFileName(); $err = [System.IO.Path]::GetTempFileName()

function Get-BackupListing {
    if (-not (Test-Path $backup)) { return 'absent' }
    'present ' + (@(Get-ChildItem $backup -Recurse -Force -ErrorAction SilentlyContinue | ForEach-Object { "$($_.FullName) $($_.LastWriteTimeUtc.Ticks)" }) -join '|')
}

$before = Get-BackupListing
$failed = @()
$runs = @(foreach ($s in Get-ChildItem (Join-Path $root 'scripts') -Filter *.ps1 | Where-Object { $_.BaseName -ne 'Restore' }) {
        @{ Name = $s.Name; Path = $s.FullName; Arguments = $(if ($s.BaseName -ne 'Audit') { ' -Preview' } else { '' }) }
    })
$runs += @{ Name = 'All.ps1 -Extended -Hags'; Path = Join-Path $root 'scripts\All.ps1'; Arguments = ' -Extended -Hags -Preview' }
foreach ($s in $runs) {
    $argList = "-NoProfile -ExecutionPolicy Bypass -File `"$($s.Path)`"$($s.Arguments)"
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $p = Start-Process $ps -ArgumentList $argList -Wait -PassThru -NoNewWindow -RedirectStandardOutput $out -RedirectStandardError $err
    $errText = "$(Get-Content $err -Raw)".Trim()
    $problems = @()
    if ($p.ExitCode) { $problems += "exit code $($p.ExitCode)" }
    if ($errText) { $problems += 'error output' }
    if ((Get-BackupListing) -ne $before) { $problems += "changed $backup" }
    if ($problems) {
        $failed += $s.Name
        Write-Host "[FAIL] $($s.Name): $($problems -join ', ')" -ForegroundColor Red
        Get-Content $out | Write-Host
        Write-Host $errText -ForegroundColor Red
    } else {
        Write-Host ("[ OK ] {0} ({1:N1} s, {2} lines)" -f $s.Name, $sw.Elapsed.TotalSeconds, @(Get-Content $out).Count) -ForegroundColor Green
    }
}
Remove-Item $out, $err -ErrorAction SilentlyContinue
if ($failed) { Write-Host "Failed: $($failed -join ', ')" -ForegroundColor Red; exit 1 }
