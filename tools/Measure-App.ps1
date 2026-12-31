<#
.SYNOPSIS
  Measures cs2opt itself: start-up time, run time, CPU time, peak memory.
.DESCRIPTION
  Read-only. Uses a temporary data folder. CPU % is CPU time divided by wall
  time of one logical processor, for cs2opt.exe without its child processes.
.EXAMPLE
  .\tools\Measure-App.ps1 -Exe dist\cs2opt.exe
#>
param([string]$Exe = 'bin\cs2opt.exe', [string]$Json)
$ErrorActionPreference = 'Stop'
$Exe = (Resolve-Path $Exe).Path
$data = Join-Path ([IO.Path]::GetTempPath()) ('cs2opt-perf-' + [IO.Path]::GetRandomFileName())
$saved = $env:CS2OPT_HOME
$env:CS2OPT_HOME = $data

function Measure-Run([string[]]$Arguments) {
    $psi = [Diagnostics.ProcessStartInfo]::new($Exe)
    foreach ($a in $Arguments) { $psi.ArgumentList.Add($a) }
    $psi.RedirectStandardOutput = $true; $psi.RedirectStandardError = $true; $psi.UseShellExecute = $false
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $p = [Diagnostics.Process]::Start($psi)
    $null = $p.StandardOutput.ReadToEndAsync(); $null = $p.StandardError.ReadToEndAsync()
    $peak = 0
    while (-not $p.WaitForExit(10)) {
        try { $p.Refresh(); $peak = [Math]::Max($peak, $p.PeakWorkingSet64) } catch { }
    }
    $sw.Stop()
    [pscustomobject]@{ Ms = $sw.Elapsed.TotalMilliseconds; CpuMs = $p.TotalProcessorTime.TotalMilliseconds; PeakMB = $peak / 1MB; Exit = $p.ExitCode }
}

try {
    $null = Measure-Run @('version')   # warm the file cache, create the data folder
    $start = 1..20 | ForEach-Object { (Measure-Run @('version')).Ms } | Sort-Object
    $rows = @([pscustomobject]@{ Command = 'version (median of 20)'; WallMs = [math]::Round($start[10]); CpuMs = $null; CpuPct = $null; PeakMB = $null })
    foreach ($c in @(
            @('doctor'), @('scan', '--quick', '--json'), @('system', 'info', '--json'),
            @('gpu', 'telemetry', '--duration', '10s', '--interval', '1s', '--json'),
            @('network', 'monitor', '--duration', '15s', '--json'))) {
        $r = Measure-Run $c
        $rows += [pscustomobject]@{ Command = $c -join ' '; WallMs = [math]::Round($r.Ms); CpuMs = [math]::Round($r.CpuMs)
            CpuPct = [math]::Round(100 * $r.CpuMs / $r.Ms, 1); PeakMB = [math]::Round($r.PeakMB, 1) }
        if ($r.Exit) { Write-Warning "$($c -join ' ') exited with $($r.Exit)" }
    }
    $rows | Format-Table -AutoSize | Out-Host
    if ($Json) { $rows | ConvertTo-Json | Set-Content $Json -Encoding utf8NoBOM }
} finally {
    $env:CS2OPT_HOME = $saved
    Remove-Item $data -Recurse -Force -ErrorAction SilentlyContinue
}
