# Snapshot: measures the background load of Windows, so "before" and "after" can be compared. Loaded by CSFPSOS.psm1.
# It reads WMI raw counters, whose names are English on every Windows, and opens no handle to any process.
# This is background load. It says nothing about FPS.

$script:MetricNames = @('CpuBusyPct', 'DpcPct', 'DpcMaxCpuPct', 'IsrPct', 'InterruptsPerSec', 'DpcsPerSec', 'ContextSwitchesPerSec')
$script:T95 = 12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228, 2.201, 2.179, 2.160, 2.145, 2.131, 2.120, 2.110, 2.101

function Get-CsSnapshotDir { Join-Path $env:LOCALAPPDATA 'CS-FPS-OS\snapshots' }

function Get-CsSnapshotFile([string]$Name) {
    if ($Name -notmatch '^[\w-]{1,40}$') { throw "'$Name' is not a usable name: letters, digits, _ and - only" }
    Join-Path (Get-CsSnapshotDir) "$Name.json"
}

function Get-CsCounterSample {
    $sample = [pscustomobject]@{ Cpu = $null; System = $null; Process = $null }
    try { $sample.Cpu = @(Get-CimInstance Win32_PerfRawData_PerfOS_Processor -ErrorAction Stop) } catch { Write-Verbose $_.Exception.Message }
    try { $sample.System = Get-CimInstance Win32_PerfRawData_PerfOS_System -ErrorAction Stop | Select-Object -First 1 } catch { Write-Verbose $_.Exception.Message }
    try { $sample.Process = @(Get-CimInstance Win32_PerfRawData_PerfProc_Process -Property Name, IDProcess, PercentProcessorTime, Timestamp_Sys100NS -ErrorAction Stop) } catch { Write-Verbose $_.Exception.Message }
    $sample
}

# Difference of a 32-bit counter that may have started again from 0.
function Get-CsCounterStep($First, $Second) {
    $d = [double]$Second - [double]$First
    if ($d -lt 0) { $d += 4294967296 }
    $d
}

function Get-CsMedian([double[]]$Values) {
    if (-not $Values -or -not $Values.Count) { return $null }
    $s = @($Values | Sort-Object)
    $m = [int][math]::Floor($s.Count / 2)
    if ($s.Count % 2) { $s[$m] } else { ($s[$m - 1] + $s[$m]) / 2 }
}

# Two samples in, one window of numbers out. A counter that is missing gives $null, never 0.
function Measure-CsCounterDelta($First, $Second) {
    $out = @{ Processes = $null; Threads = $null; TopCpu = @{} }
    foreach ($n in $script:MetricNames) { $out[$n] = $null }
    $cpus = 0

    if ($First.Cpu -and $Second.Cpu) {
        $before = @{}
        foreach ($c in $First.Cpu) { $before["$($c.Name)"] = $c }
        $idle = @(); $dpc = @(); $isr = @(); $ints = 0.0; $dpcs = 0.0
        foreach ($c in $Second.Cpu) {
            $b = $before["$($c.Name)"]
            if ($c.Name -like '*_Total' -or -not $b) { continue }
            $t = [double]$c.Timestamp_Sys100NS - [double]$b.Timestamp_Sys100NS
            if ($t -le 0) { continue }
            $idle += 100 * ([double]$c.PercentIdleTime - [double]$b.PercentIdleTime) / $t
            $dpc  += 100 * ([double]$c.PercentDPCTime - [double]$b.PercentDPCTime) / $t
            $isr  += 100 * ([double]$c.PercentInterruptTime - [double]$b.PercentInterruptTime) / $t
            $ints += (Get-CsCounterStep $b.InterruptsPersec $c.InterruptsPersec) / ($t / 1e7)
            $dpcs += (Get-CsCounterStep $b.DPCsQueuedPersec $c.DPCsQueuedPersec) / ($t / 1e7)
        }
        $cpus = $idle.Count
        if ($cpus) {
            $out.CpuBusyPct = [math]::Max(0, 100 - ($idle | Measure-Object -Average).Average)
            $out.DpcPct = ($dpc | Measure-Object -Average).Average
            $out.DpcMaxCpuPct = ($dpc | Measure-Object -Maximum).Maximum
            $out.IsrPct = ($isr | Measure-Object -Average).Average
            $out.InterruptsPerSec = $ints
            $out.DpcsPerSec = $dpcs
        }
    }

    if ($First.System -and $Second.System) {
        $sec = ([double]$Second.System.Timestamp_PerfTime - [double]$First.System.Timestamp_PerfTime) / [double]$Second.System.Frequency_PerfTime
        if ($sec -gt 0) { $out.ContextSwitchesPerSec = (Get-CsCounterStep $First.System.ContextSwitchesPersec $Second.System.ContextSwitchesPersec) / $sec }
        $out.Processes = [int]$Second.System.Processes
        $out.Threads = [int]$Second.System.Threads
    }

    if ($First.Process -and $Second.Process -and $cpus) {
        $before = @{}
        foreach ($x in $First.Process) { $before["$($x.Name)|$($x.IDProcess)"] = $x }
        foreach ($x in $Second.Process) {
            $b = $before["$($x.Name)|$($x.IDProcess)"]
            $name = "$($x.Name)" -replace '#\d+$', ''
            if (-not $b -or $name -in '_Total', 'Idle', 'WmiPrvSE' -or $x.IDProcess -eq $PID) { continue }
            $t = [double]$x.Timestamp_Sys100NS - [double]$b.Timestamp_Sys100NS
            if ($t -le 0) { continue }
            $pct = 100 * ([double]$x.PercentProcessorTime - [double]$b.PercentProcessorTime) / $t / $cpus
            if ($pct -gt 0) { $out.TopCpu[$name] = [double]$out.TopCpu[$name] + $pct }
        }
    }
    $out
}

# Boot time as Windows measured it. $null when there is no record of THIS boot: after -Extended the service that
# writes it is off, and the last record would be the one from before.
function Select-CsBootMs($Records, [datetime]$BootedAt) {
    $r = $Records | Where-Object { $_ -and $_.Time -gt $BootedAt } | Sort-Object Time | Select-Object -Last 1
    if ($r) { [int]$r.BootMs } else { $null }
}

function Get-CsBootMs([datetime]$BootedAt) {
    try {
        $records = foreach ($e in @(Get-WinEvent -FilterHashtable @{ LogName = 'Microsoft-Windows-Diagnostics-Performance/Operational'; Id = 100 } -MaxEvents 3 -ErrorAction Stop)) {
            $data = @(([xml]$e.ToXml()).Event.EventData.Data | Where-Object { $_.Name -eq 'BootTime' })
            if ($data.Count) { [pscustomobject]@{ Time = $e.TimeCreated; BootMs = $data[0].'#text' } }
        }
        Select-CsBootMs $records $BootedAt
    } catch { Write-Verbose "Boot time: $($_.Exception.Message)"; $null }
}

# Seconds from the sign-in to the start of the desktop.
function Get-CsLogonSeconds([datetime]$BootedAt) {
    try {
        $logon = Get-WinEvent -FilterHashtable @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-Winlogon'; Id = 7001; StartTime = $BootedAt } -MaxEvents 1 -ErrorAction Stop
        $shell = Get-CimInstance Win32_Process -Filter "Name='explorer.exe'" -ErrorAction Stop | Sort-Object CreationDate | Select-Object -First 1
        $s = ($shell.CreationDate - $logon.TimeCreated).TotalSeconds
        if ($s -ge 0 -and $s -lt 300) { return [math]::Round($s, 1) }   # outside that, Explorer was restarted later
    } catch { Write-Verbose "Sign-in time: $($_.Exception.Message)" }
    $null
}

function Save-CsSnapshot {
    <# Measures the background load for about a minute and stores it under a name. One entry per boot. #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][string]$Name,
        [ValidateRange(1, 60)][int]$Windows = 12,
        [ValidateRange(1, 60)][int]$Seconds = 5
    )
    $file = Get-CsSnapshotFile $Name
    $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
    $boot = $os.LastBootUpTime
    $uptime = [math]::Round(((Get-Date) - $boot).TotalMinutes)
    Write-Step "Snapshot '$Name': $($Windows * $Seconds) seconds. Leave the PC alone."
    if ($uptime -lt 5) { Write-Bad "Windows started $uptime minute(s) ago and is still busy. Wait 5 minutes for a fair number." }
    if (@(Get-Process -Name cs2 -ErrorAction SilentlyContinue).Count) { Write-Bad 'CS2 is running: close it, this measures the background.' }

    $deltas = @()
    $a = Get-CsCounterSample
    for ($i = 0; $i -lt $Windows; $i++) {
        Start-Sleep -Seconds $Seconds
        $b = Get-CsCounterSample
        $deltas += Measure-CsCounterDelta $a $b
        $a = $b
    }
    $metrics = [ordered]@{}
    foreach ($m in $script:MetricNames) {
        $metrics[$m] = [double[]]@($deltas | ForEach-Object { $_[$m] } | Where-Object { $null -ne $_ } | ForEach-Object { [math]::Round($_, 3) })
    }
    $sum = @{}
    foreach ($d in $deltas) { foreach ($k in $d.TopCpu.Keys) { $sum[$k] = [double]$sum[$k] + $d.TopCpu[$k] } }
    $top = New-Object System.Collections.ArrayList
    foreach ($e in ($sum.GetEnumerator() | Sort-Object Value -Descending | Select-Object -First 5)) {
        [void]$top.Add([pscustomobject]@{ Name = $e.Key; Pct = [math]::Round($e.Value / $deltas.Count, 2) })
    }

    $os = Get-CimInstance Win32_OperatingSystem -ErrorAction Stop
    $cv = Get-Item 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    $session = [pscustomobject]@{
        Taken           = (Get-Date).ToString('yyyy-MM-dd HH:mm', [Globalization.CultureInfo]::InvariantCulture)
        Boot            = $boot.ToString('yyyy-MM-dd HH:mm', [Globalization.CultureInfo]::InvariantCulture)
        UptimeMin       = $uptime
        Windows         = "$($cv.GetValue('CurrentBuildNumber')).$($cv.GetValue('UBR'))"
        Processes       = $deltas[-1].Processes
        Threads         = $deltas[-1].Threads
        Svchost         = @(Get-Process -Name svchost -ErrorAction SilentlyContinue).Count
        RunningServices = @(Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'Running' }).Count
        RamUsedMB       = [math]::Round(($os.TotalVisibleMemorySize - $os.FreePhysicalMemory) / 1KB)
        CommitMB        = [math]::Round(($os.TotalVirtualMemorySize - $os.FreeVirtualMemory) / 1KB)
        BootMs          = Get-CsBootMs $boot
        LogonToShellSec = Get-CsLogonSeconds $boot
        Metrics         = [pscustomobject]$metrics
        TopCpu          = $top
    }

    $sessions = New-Object System.Collections.ArrayList
    if (Test-Path -LiteralPath $file) {
        foreach ($s in (Read-CsSnapshot $Name).Sessions) { if ($s.Boot -ne $session.Boot) { [void]$sessions.Add($s) } else { Write-Skip 'Replaces the one taken earlier since this boot' } }
    }
    [void]$sessions.Add($session)
    $dir = Get-CsSnapshotDir
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
    [pscustomobject]@{ Schema = 1; Name = $Name; Sessions = $sessions } | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $file -Encoding UTF8
    Write-Host "  Saved, boot $($sessions.Count) of '$Name': $file" -ForegroundColor Green
    Write-Host '  Compare two of them with: scripts\Audit.ps1 -Compare before,after' -ForegroundColor DarkGray
}

function Read-CsSnapshot([string]$Name) {
    $file = Get-CsSnapshotFile $Name
    if (-not (Test-Path -LiteralPath $file)) {
        $known = @(Get-ChildItem (Get-CsSnapshotDir) -Filter '*.json' -ErrorAction SilentlyContinue | ForEach-Object { $_.BaseName })
        throw "No snapshot '$Name'. $(if ($known.Count) { "You have: $($known -join ', ')" } else { 'Make one with -Save first.' })"
    }
    Get-Content -LiteralPath $file -Raw -Encoding UTF8 | ConvertFrom-Json
}

# Welch interval on the logarithm of the values: change in percent with its 95 % range. The boot is the sample,
# so it needs three boots on each side.
function Compare-CsBoots([double[]]$A, [double[]]$B) {
    if ($A.Count -lt 3 -or $B.Count -lt 3 -or @(@($A) + $B | Where-Object { $_ -le 0 }).Count) { return $null }
    $m = @(foreach ($side in 0, 1) {
            $logs = @(foreach ($x in @($A, $B)[$side]) { [math]::Log($x) })
            $mean = ($logs | Measure-Object -Average).Average
            $ss = 0.0
            foreach ($x in $logs) { $ss += ($x - $mean) * ($x - $mean) }
            @{ Mean = $mean; Var = $ss / ($logs.Count - 1) / $logs.Count; N = $logs.Count }
        })
    $d = $m[1].Mean - $m[0].Mean
    $v = $m[0].Var + $m[1].Var
    $df = 1
    if ($v -gt 0) { $df = [int][math]::Floor($v * $v / ($m[0].Var * $m[0].Var / ($m[0].N - 1) + $m[1].Var * $m[1].Var / ($m[1].N - 1))) }
    $h = $script:T95[[math]::Max(1, [math]::Min($df, 18)) - 1] * [math]::Sqrt($v)
    [pscustomobject]@{
        Delta = 100 * ([math]::Exp($d) - 1); Low = 100 * ([math]::Exp($d - $h) - 1); High = 100 * ([math]::Exp($d + $h) - 1)
        Verdict = if ($d - $h -gt 0) { 'higher' } elseif ($d + $h -lt 0) { 'lower' } else { 'unclear' }
    }
}

# Median and lowest..highest value of one number over all boots of a snapshot.
function Get-CsSnapshotRow($Snapshot, [string]$Field) {
    $perBoot = @(); $all = @()
    foreach ($s in $Snapshot.Sessions) {
        $v = if ($script:MetricNames -contains $Field) { @($s.Metrics.$Field | Where-Object { $null -ne $_ }) } else { @($s.$Field | Where-Object { $null -ne $_ }) }
        if ($v.Count) { $all += $v; $perBoot += Get-CsMedian $v }
    }
    if (-not $all.Count) { return $null }
    $range = $all | Measure-Object -Minimum -Maximum
    [pscustomobject]@{ Median = Get-CsMedian $perBoot; Min = $range.Minimum; Max = $range.Maximum; PerBoot = [double[]]$perBoot }
}

function Format-CsSnapshotRow($Row, [string]$Format) {
    if (-not $Row) { return 'not recorded' }
    if ($Row.Min -eq $Row.Max) { return "{0:$Format}" -f $Row.Median }
    "{0:$Format} ({1:$Format} to {2:$Format})" -f $Row.Median, $Row.Min, $Row.Max
}

function Compare-CsSnapshot {
    <# Prints two snapshots side by side. #>
    [CmdletBinding()]
    param([Parameter(Mandatory)][string]$Before, [Parameter(Mandatory)][string]$After)
    $a = Read-CsSnapshot $Before; $b = Read-CsSnapshot $After
    Write-Step "$Before and ${After}: background load, not FPS"
    Write-Host ("  {0,-26} {1,-28} {2,-28}" -f '', $Before, $After)
    $rows = @(
        @('Processes', 'Processes', 'N0'), @('svchost.exe', 'Svchost', 'N0'), @('Running services', 'RunningServices', 'N0'), @('Threads', 'Threads', 'N0'),
        @('RAM in use (MB)', 'RamUsedMB', 'N0'), @('Committed memory (MB)', 'CommitMB', 'N0'),
        @('CPU busy (%)', 'CpuBusyPct', 'N1'), @('Context switches/s', 'ContextSwitchesPerSec', 'N0'), @('Interrupts/s', 'InterruptsPerSec', 'N0'),
        @('DPC time (%)', 'DpcPct', 'N2'), @('DPC time, worst core (%)', 'DpcMaxCpuPct', 'N2'), @('Interrupt time (%)', 'IsrPct', 'N2'),
        @('Boot time (ms)', 'BootMs', 'N0'), @('Sign-in to desktop (s)', 'LogonToShellSec', 'N1')
    )
    foreach ($r in $rows) {
        $x = Get-CsSnapshotRow $a $r[1]; $y = Get-CsSnapshotRow $b $r[1]
        $note = ''
        if ($x -and $y) {
            $w = Compare-CsBoots $x.PerBoot $y.PerBoot
            if ($w) { $note = '{0:+0.0;-0.0} % (95 % range {1:+0.0;-0.0} to {2:+0.0;-0.0}): {3}' -f $w.Delta, $w.Low, $w.High, $w.Verdict }
            elseif ($x.Min -ne $x.Max -and $x.Max -ge $y.Min -and $y.Max -ge $x.Min) { $note = 'ranges overlap' }
        }
        Write-Host ("  {0,-26} {1,-28} {2,-28} {3}" -f $r[0], (Format-CsSnapshotRow $x $r[2]), (Format-CsSnapshotRow $y $r[2]), $note)
    }
    foreach ($s in $a, $b) {
        $last = @($s.Sessions)[-1]
        Write-Host "  Busiest in $($s.Name): $((@($last.TopCpu) | ForEach-Object { "$($_.Name) $($_.Pct) %" }) -join ', ')" -ForegroundColor DarkGray
        if (@($s.Sessions | Where-Object { $_.UptimeMin -lt 5 }).Count) { Write-Bad "$($s.Name) was taken within 5 minutes after a boot: Windows was still busy" }
    }
    if (@($b.Sessions)[-1].Windows -ne @($a.Sessions)[-1].Windows) { Write-Bad 'Windows was updated in between: that changes these numbers too' }
    Write-Host '  "Boot time not recorded" is normal after -Extended: it turns off the service that measures it.' -ForegroundColor DarkGray
    Write-Host "  Boots: $(@($a.Sessions).Count) and $(@($b.Sessions).Count). With fewer than 3 on each side this shows these boots, it proves nothing." -ForegroundColor White
}
