# Background load: measures what Windows does while nobody uses it, so "before" and "after" can be compared.
# It reads WMI raw counters, whose names are English on every Windows, and opens no handle to any process.
# This is background load. It says nothing about FPS. Definitions and limits: docs\BENCHMARKING.md.
# A value that cannot be read is stored as null and shown as "not available", never as 0.

$script:MetricNames = @('CpuBusyPct', 'DpcPct', 'DpcMaxCpuPct', 'IsrPct', 'InterruptsPerSec', 'DpcsPerSec', 'ContextSwitchesPerSec')
$script:T95 = 12.706, 4.303, 3.182, 2.776, 2.571, 2.447, 2.365, 2.306, 2.262, 2.228, 2.201, 2.179, 2.160, 2.145, 2.131, 2.120, 2.110, 2.101

# Label, field of a session or metric, number format. The order of the comparison table.
$script:LoadRows = @(
    @('Processes', 'Processes', 'N0'), @('svchost.exe', 'Svchost', 'N0'), @('Running services', 'RunningServices', 'N0'), @('Threads', 'Threads', 'N0'),
    @('Startup apps switched on', 'StartupApps', 'N0'), @('RAM in use (MB)', 'RamUsedMB', 'N0'), @('Committed memory (MB)', 'CommitMB', 'N0'),
    @('CPU busy (%)', 'CpuBusyPct', 'N1'), @('CPU clock while busy (MHz)', 'CpuMHz', 'N0'), @('CPU performance (% of base)', 'CpuPerfPct', 'N0'),
    @('GPU busy (%)', 'GpuPct', 'N1'), @('GPU temperature (C)', 'GpuTempC', 'N0'),
    @('Context switches/s', 'ContextSwitchesPerSec', 'N0'), @('Interrupts/s', 'InterruptsPerSec', 'N0'),
    @('DPC time (%)', 'DpcPct', 'N2'), @('DPC time, worst core (%)', 'DpcMaxCpuPct', 'N2'), @('Interrupt time (%)', 'IsrPct', 'N2'),
    @('Router round trip (ms)', 'PingMs', 'N2'), @('Router jitter (ms)', 'PingJitterMs', 'N2'), @('Router packet loss (%)', 'PingLossPct', 'N1'),
    @('Boot time (ms)', 'BootMs', 'N0'), @('Sign-in to desktop (s)', 'LogonToShellSec', 'N1')
)

function Get-CsSnapshotDir { Join-Path $script:UserDir 'load' }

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
    if ($null -eq $Values -or -not $Values.Count) { return $null }   # not "-not $Values": that is also true for one value of 0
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

# ---------------------------------------------------------------- clock, GPU, network: one value per measurement
# Read once at the start and once at the end: listing the GPU engines in every window would itself be load.
function Get-CsClockGpuSample {
    $sample = [pscustomobject]@{ Cpu = $null; Gpu = $null }
    try { $sample.Cpu = Get-CimInstance Win32_PerfRawData_Counters_ProcessorInformation -Filter "Name='_Total'" -ErrorAction Stop | Select-Object -First 1 } catch { Write-Verbose $_.Exception.Message }
    try { $sample.Gpu = @(Get-CimInstance Win32_PerfRawData_GPUPerformanceCounters_GPUEngine -Property Name, UtilizationPercentage, Timestamp_Sys100NS -ErrorAction Stop) } catch { Write-Verbose $_.Exception.Message }
    $sample
}

# "% Processor Performance" is the average clock while the CPU was not idle, relative to its base clock (above 100 = boost).
function Measure-CsCpuClock($First, $Second) {
    $out = [pscustomobject]@{ PerfPct = $null; MHz = $null }
    if (-not $First -or -not $Second) { return $out }
    $base = Get-CsCounterStep $First.PercentProcessorPerformance_Base $Second.PercentProcessorPerformance_Base
    $work = [double]$Second.PercentProcessorPerformance - [double]$First.PercentProcessorPerformance
    if ($base -le 0 -or $work -le 0) { return $out }
    $out.PerfPct = [math]::Round($work / $base, 1)
    if ([double]$Second.ProcessorFrequency -gt 0) { $out.MHz = [math]::Round([double]$Second.ProcessorFrequency * $work / $base / 100) }
    $out
}

# Each process has its own counter for each engine: "pid_1_luid_0x0_0x1_phys_0_eng_0_engtype_3D". The time of all processes
# on one engine is added up, and the busiest engine is the result, the way Task Manager shows a GPU.
function Measure-CsGpuBusy($First, $Second) {
    if (-not $First -or -not $Second) { return $null }
    $before = @{}
    foreach ($x in $First) { $before["$($x.Name)"] = $x }
    $engines = @{}
    foreach ($x in $Second) {
        $b = $before["$($x.Name)"]
        if (-not $b -or "$($x.Name)" -notmatch '^pid_\d+_(luid_.+_eng_\d+)') { continue }
        $engine = $Matches[1]
        $t = [double]$x.Timestamp_Sys100NS - [double]$b.Timestamp_Sys100NS
        if ($t -le 0) { continue }
        $engines[$engine] = [double]$engines[$engine] + [math]::Max(0, 100 * ([double]$x.UtilizationPercentage - [double]$b.UtilizationPercentage) / $t)
    }
    if (-not $engines.Count) { return $null }
    [math]::Round([math]::Min(100, ($engines.Values | Measure-Object -Maximum).Maximum), 2)
}

# From System32, where the NVIDIA driver puts it, never from PATH: other programs can add folders to that.
# Not on laptops: asking wakes up a sleeping graphics card and then reports that it is warm.
function Get-CsGpuTemperature {
    $exe = Join-Path $env:SystemRoot 'System32\nvidia-smi.exe'
    if (-not (Test-Path -LiteralPath $exe) -or (Test-CsHardware 'Laptop')) { return $null }
    try { ConvertFrom-CsGpuTemperature @(Invoke-CsNative $exe @('--query-gpu=temperature.gpu', '--format=csv,noheader,nounits')) }
    catch { Write-Verbose "GPU temperature: $($_.Exception.Message)"; $null }
}

function ConvertFrom-CsGpuTemperature([string[]]$Lines) {
    $values = @(foreach ($l in $Lines) { $n = ConvertTo-CsNumber $l; if ($null -ne $n -and $n -gt 0 -and $n -lt 130) { $n } })
    if ($values.Count) { ($values | Measure-Object -Maximum).Maximum } else { $null }
}

function Get-CsGateway {
    try {
        Get-NetRoute -DestinationPrefix '0.0.0.0/0' -ErrorAction Stop | Where-Object { $_.NextHop -ne '0.0.0.0' } |
            Sort-Object { [int]$_.RouteMetric + [int]$_.InterfaceMetric } | Select-Object -First 1 -ExpandProperty NextHop
    } catch { Write-Verbose "Default route: $($_.Exception.Message)" }
}

# Milliseconds, or nothing when no answer came. Own clock: the ping class of .NET only knows whole milliseconds.
function Send-CsPing($Ping, [string]$Address) {
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    try { $reply = $Ping.Send($Address, 1000) } catch { return $null }
    if ("$($reply.Status)" -eq 'Success') { $clock.Elapsed.TotalMilliseconds }
}

# A router that answers no ping at all does not prove 100 % loss, so then nothing is known.
function Measure-CsPing([object[]]$Replies) {
    $out = [pscustomobject]@{ Ms = $null; JitterMs = $null; LossPct = $null }
    $got = @($Replies | Where-Object { $null -ne $_ })
    if (-not $got.Count) { return $out }
    $out.Ms = [math]::Round((Get-CsMedian $got), 2)
    $out.LossPct = [math]::Round(100 * ($Replies.Count - $got.Count) / $Replies.Count, 1)
    if ($got.Count -gt 1) {
        $sum = 0.0
        for ($i = 1; $i -lt $got.Count; $i++) { $sum += [math]::Abs($got[$i] - $got[$i - 1]) }
        $out.JitterMs = [math]::Round($sum / ($got.Count - 1), 2)
    }
    $out
}

# Only to the router: a server on the internet would measure the provider, not this PC. The address is not stored.
function Test-CsGateway([int]$Count = 50) {
    $address = Get-CsGateway
    if (-not $address) { return Measure-CsPing @() }
    $ping = New-Object System.Net.NetworkInformation.Ping
    try {
        [void](Send-CsPing $ping $address)   # the first one also looks up the hardware address
        Measure-CsPing @(for ($i = 0; $i -lt $Count; $i++) { , (Send-CsPing $ping $address); Start-Sleep -Milliseconds 100 })
    } finally { $ping.Dispose() }
}

function Get-CsStartupCount {
    try { @(Get-CsStartupEntries | Where-Object { -not $_.Off }).Count } catch { Write-Verbose "Startup apps: $($_.Exception.Message)"; $null }
}

# Boot time as Windows measured it. $null when there is no record of THIS boot: after Extreme Experimental the service that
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
    Write-Step "Background load '$Name': about $($Windows * $Seconds + 10) seconds. Leave the PC alone."
    if ($uptime -lt 5) { Write-Bad "Windows started $uptime minute(s) ago and is still busy. Wait 5 minutes for a fair number." }
    if (@(Get-Process -Name cs2 -ErrorAction SilentlyContinue).Count) { Write-Bad 'CS2 is running: close it, this measures the background.' }

    $deltas = @()
    $clockA = Get-CsClockGpuSample
    $a = Get-CsCounterSample
    for ($i = 0; $i -lt $Windows; $i++) {
        Start-Sleep -Seconds $Seconds
        $b = Get-CsCounterSample
        $deltas += Measure-CsCounterDelta $a $b
        $a = $b
    }
    $clockB = Get-CsClockGpuSample
    $clock = Measure-CsCpuClock $clockA.Cpu $clockB.Cpu
    $net = Test-CsGateway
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
        StartupApps     = Get-CsStartupCount
        CpuPerfPct      = $clock.PerfPct
        CpuMHz          = $clock.MHz
        GpuPct          = Measure-CsGpuBusy $clockA.Gpu $clockB.Gpu
        GpuTempC        = Get-CsGpuTemperature
        PingMs          = $net.Ms
        PingJitterMs    = $net.JitterMs
        PingLossPct     = $net.LossPct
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
    Write-Host '  Compare two of them with: scripts\Benchmark.ps1 -Compare before,after' -ForegroundColor DarkGray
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

# Median and lowest..highest value of one number over all boots of a snapshot. Fields that an older version did not
# record yet are missing in its files, which is the same as not available.
function Get-CsSnapshotRow($Snapshot, [string]$Field) {
    $perBoot = @(); $all = @()
    foreach ($s in $Snapshot.Sessions) {
        $v = @(if ($script:MetricNames -contains $Field) { Get-CsProp $s.Metrics $Field } else { Get-CsProp $s $Field }) | Where-Object { $null -ne $_ }
        $v = @($v)
        if ($v.Count) { $all += $v; $perBoot += Get-CsMedian $v }
    }
    New-CsValueRow $perBoot $all
}

function New-CsValueRow([double[]]$PerSample, [double[]]$All = $PerSample) {
    if ($null -eq $PerSample -or -not $PerSample.Count) { return $null }
    $range = $All | Measure-Object -Minimum -Maximum
    [pscustomobject]@{ Median = Get-CsMedian $PerSample; Min = $range.Minimum; Max = $range.Maximum; PerBoot = $PerSample }
}

function Format-CsNumber($Value, [string]$Format) { ([double]$Value).ToString($Format, [Globalization.CultureInfo]::InvariantCulture) }

function Format-CsSnapshotRow($Row, [string]$Format) {
    if (-not $Row) { return 'not available' }
    if ($Row.Min -eq $Row.Max) { return Format-CsNumber $Row.Median $Format }
    "$(Format-CsNumber $Row.Median $Format) ($(Format-CsNumber $Row.Min $Format) to $(Format-CsNumber $Row.Max $Format))"
}

function Format-CsRange($Welch) {
    $f = '+0.0;-0.0;0.0'
    "$(Format-CsNumber $Welch.Delta $f) % (95 % range $(Format-CsNumber $Welch.Low $f) to $(Format-CsNumber $Welch.High $f)): $($Welch.Verdict)"
}

# One line of a comparison: both sides as text and what can honestly be said about the difference.
function New-CsComparisonRow([string]$Label, $X, $Y, [string]$Format, [string]$Unit) {
    $note = ''; $verdict = 'unclear'
    if ($X -and $Y) {
        $w = Compare-CsBoots $X.PerBoot $Y.PerBoot
        if ($w) { $note = Format-CsRange $w; $verdict = $w.Verdict }
        elseif ($X.PerBoot.Count -lt 3 -or $Y.PerBoot.Count -lt 3) { $note = "unclear: needs 3 $Unit on each side" }
        else { $note = 'unclear: no range for values of 0' }
    }
    [pscustomobject]@{ Label = $Label; Before = Format-CsSnapshotRow $X $Format; After = Format-CsSnapshotRow $Y $Format; Note = $note; Verdict = $verdict }
}

# What a reader has to know before trusting the numbers.
function Get-CsLoadWarnings($A, $B) {
    foreach ($s in $A, $B) {
        if (@($s.Sessions | Where-Object { $_.UptimeMin -lt 5 }).Count) { "$($s.Name) was taken within 5 minutes after a boot: Windows was still busy" }
    }
    if (@($B.Sessions)[-1].Windows -ne @($A.Sessions)[-1].Windows) { 'Windows was updated in between: that changes these numbers too' }
    $n = @(@($A.Sessions).Count, @($B.Sessions).Count)
    if ($n[0] -lt 3 -or $n[1] -lt 3) { "Boots: $($n[0]) and $($n[1]). With fewer than 3 on each side this shows these boots, it proves nothing" }
}

function Compare-CsSnapshot {
    <# Prints two background load measurements side by side. -Html <file>: also write a report file. #>
    [CmdletBinding()]
    param([Parameter(Mandatory)][string]$Before, [Parameter(Mandatory)][string]$After, [string]$Html)
    $a = Read-CsSnapshot $Before; $b = Read-CsSnapshot $After
    $rows = @(foreach ($r in $script:LoadRows) { New-CsComparisonRow $r[0] (Get-CsSnapshotRow $a $r[1]) (Get-CsSnapshotRow $b $r[1]) $r[2] 'boots' })
    Write-Step "$Before and ${After}: background load, not FPS"
    Write-Host ('  {0,-28} {1,-28} {2,-28}' -f '', $Before, $After)
    foreach ($r in $rows) { Write-Host ('  {0,-28} {1,-28} {2,-28} {3}' -f $r.Label, $r.Before, $r.After, $r.Note) }
    foreach ($s in $a, $b) { Write-Host "  Busiest in $($s.Name): $((@(@($s.Sessions)[-1].TopCpu) | ForEach-Object { "$($_.Name) $($_.Pct) %" }) -join ', ')" -ForegroundColor DarkGray }
    foreach ($w in Get-CsLoadWarnings $a $b) { Write-Bad $w }
    Write-Host '  "Boot time not available" is normal after Extreme Experimental: it turns off the service that measures it.' -ForegroundColor DarkGray
    if ($Html) { Write-Host "  Report: $(Export-CsLoadReport $a $b $rows $Html)" -ForegroundColor Green }
}
