# Tells what limits the frame rate while CS2 runs. Reads only the Windows performance counters (WMI classes, whose names
# are the same in every language). The game process is never opened: its ID comes from the process list, and the GPU
# counters carry that ID in their names.

# One reading: GPU load of the game, load of the busiest logical CPU, load of all of them. In percent.
function Get-CsLoadSample([int]$ProcessId) {
    $gpu = $null
    # Several engines and adapters: the busiest one is what limits.
    foreach ($e in @(Get-CimInstance Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine -Filter "Name LIKE 'pid[_]${ProcessId}[_]%'" -Property Name, UtilizationPercentage -ErrorAction Stop)) {
        if ($e.Name -like '*_engtype_3D*') { $gpu = [math]::Max([double]$gpu, [double]$e.UtilizationPercentage) }
    }
    $cores = @(Get-CimInstance Win32_PerfFormattedData_Counters_ProcessorInformation -Property Name, PercentProcessorTime -ErrorAction Stop |
            Where-Object { $_.Name -notlike '*_Total' } | ForEach-Object { [double]$_.PercentProcessorTime })
    $m = $cores | Measure-Object -Maximum -Average
    [pscustomobject]@{ Gpu = $gpu; MaxCore = $m.Maximum; AllCores = [math]::Round($m.Average, 1) }
}

function Get-CsMedian([double[]]$Values) {
    $v = @($Values | Sort-Object)
    if (-not $v.Count) { return $null }
    $half = [int][math]::Floor($v.Count / 2)
    if ($v.Count % 2) { $v[$half] } else { ($v[$half - 1] + $v[$half]) / 2 }
}

# Limits the player has set in CS2 itself, as text. The driver and tools such as RTSS can hold another one.
function Get-CsFrameLimits {
    $a = @((Get-CsCs2Info).Accounts) | Select-Object -First 1
    if (-not $a) { return }
    $launch = @($a.LaunchOptions | Where-Object { $_.Name -eq '+fps_max' -and $_.Value }) | Select-Object -Last 1
    $fps = 0.0
    $text = if ($launch) { $launch.Value } else { "$($a.FpsMax)" }
    if ([double]::TryParse($text, [Globalization.NumberStyles]::Float, [Globalization.CultureInfo]::InvariantCulture, [ref]$fps) -and $fps -gt 0) { "fps_max $([int]$fps)" }
    if ($a.Video -and $a.Video.VSync -eq $true) { 'V-Sync' }
}

# Pure decision, so that it can be tested. The thresholds are a rule of thumb: a GPU that is the limit is busy over 92 %
# of the time (Reflex and Anti-Lag keep it just below 100). Windows moves the main thread of a game between cores, so
# 80 % on the busiest one already points to a full thread, but a low value does not prove a free CPU.
function Get-CsBottleneckVerdict([object[]]$Samples, [string[]]$Limits) {
    $use = @($Samples | Where-Object { $_ -and $null -ne $_.Gpu -and $_.Gpu -ge 5 })   # below 5 % the game is minimized or loading
    $limitText = @($Limits | Where-Object { $_ }) -join ' and '
    $r = [pscustomobject]@{
        Verdict = 'unclear'; Reason = ''; Samples = $use.Count
        Gpu = Get-CsMedian @($use | ForEach-Object { $_.Gpu })
        BusiestCore = Get-CsMedian @($use | ForEach-Object { $_.MaxCore })
        AllCores = Get-CsMedian @($use | ForEach-Object { $_.AllCores })
        Limits = $limitText
    }
    if ($use.Count -lt 5) { $r.Reason = "only $($use.Count) usable reading(s): keep playing in the foreground while it measures"; return $r }
    $facts = "GPU $([math]::Round($r.Gpu)) %, busiest CPU thread $([math]::Round($r.BusiestCore)) %"
    if ($r.Gpu -ge 92) {
        $r.Verdict = 'GPU-bound'
        $r.Reason = "$facts. The graphics card has no time left: a lower resolution, MSAA, shadow or effect setting can raise the frame rate, CPU tweaks do not"
    } elseif ($r.Gpu -ge 85) {
        $r.Reason = "$facts. Between the two: the limit changes with the scene"
    } elseif ($r.BusiestCore -ge 80 -and -not $limitText) {
        $r.Verdict = 'CPU-bound'
        $r.Reason = "$facts. The graphics card waits for the CPU: lower video settings change little, background load and memory speed count. Common in CS2 at low settings"
    } elseif ($r.BusiestCore -lt 80 -and $limitText) {
        $r.Verdict = 'fps-capped'
        $r.Reason = "$facts, and CS2 has a limit: $limitText. Neither part is full, so most likely the limit decides. That is good for even frametimes"
    } elseif ($limitText) {
        $r.Reason = "$facts, and CS2 has a limit: $limitText. If the game reaches it, the limit decides, otherwise the CPU. Compare with the FPS in the game (cl_hud_telemetry_frametime_show 2)"
    } else {
        $r.Reason = "$facts. The GPU is not the limit and no limit was found in CS2. Either the CPU, whose main thread moves between cores, or a limit in the driver or another tool"
    }
    $r
}

function New-CsNoVerdict([string]$Reason) { $r = Get-CsBottleneckVerdict @() @(); $r.Reason = $Reason; $r }

function Get-CsBottleneck {
    <# Measures for -Seconds while CS2 runs and returns the verdict with its numbers. Read-only. #>
    [CmdletBinding()] param([ValidateRange(20, 600)][int]$Seconds = 60)
    $game = @(Get-Process -Name 'cs2' -ErrorAction SilentlyContinue | ForEach-Object { $_.Id }) | Select-Object -First 1
    if (-not $game) { return New-CsNoVerdict 'CS2 is not running. Start a match or a deathmatch, then run this again and play on' }
    $clock = [Diagnostics.Stopwatch]::StartNew()
    $samples = New-Object System.Collections.ArrayList
    while ($clock.Elapsed.TotalSeconds -lt $Seconds) {
        $began = $clock.Elapsed.TotalMilliseconds
        try { [void]$samples.Add((Get-CsLoadSample $game)) }
        catch { return New-CsNoVerdict "the performance counters cannot be read: $(Get-CsErrorText $_)" }
        # Asking costs CPU time itself: often enough for a median, rare enough not to show up in it.
        Start-Sleep -Milliseconds ([int][math]::Max(500, 2500 - ($clock.Elapsed.TotalMilliseconds - $began)))
    }
    Get-CsBottleneckVerdict @($samples) @(Get-CsFrameLimits)
}

function Show-CsBottleneck($Result) {
    Write-Step 'What limits the frame rate'
    Write-Host "  $($Result.Verdict)" -ForegroundColor $(if ($Result.Verdict -eq 'unclear') { 'Yellow' } else { 'Green' })
    Write-Host "  $($Result.Reason)"
    if ($Result.Samples) { Write-Host "  $($Result.Samples) reading(s), median values. All CPU threads together: $([math]::Round($Result.AllCores)) %" -ForegroundColor DarkGray }
}
