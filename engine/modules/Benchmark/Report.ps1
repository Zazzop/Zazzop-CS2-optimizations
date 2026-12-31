# Report files: background load, frame times and the result of a run. One HTML file each: no scripts, nothing from outside.
# They are made to be shared: no computer, user or domain name, and every text from the system is HTML-encoded.

$script:SeriesColor = @{ Before = '#338ced'; After = '#e76624' }   # checked for colour vision deficiency and contrast on the card colour

function Get-CsReportDir { Join-Path $script:UserDir 'reports' }

function Get-CsReportFile([string]$Kind) { Join-Path (Get-CsReportDir) "$Kind-$(Format-CsDate (Get-Date) 'yyyyMMdd-HHmmss').html" }

# Account and computer names can be part of paths, task names and error messages.
function Hide-CsPersonal([string]$Text) {
    $flags = [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant'
    $t = [regex]::Replace($Text, 'S-1-\d+(-\d+)+', '<SID>', $flags)
    if ($env:USERPROFILE) { $t = [regex]::Replace($t, [regex]::Escape($env:USERPROFILE), '%USERPROFILE%', $flags) }
    foreach ($name in $env:USERNAME, $env:COMPUTERNAME) {
        if ("$name".Length -ge 3) { $t = [regex]::Replace($t, "(?<![\w])$([regex]::Escape($name))(?![\w])", '<name>', $flags) }
    }
    $t
}

# $Body is HTML, $Title and $Sub are text.
function ConvertTo-CsHtmlPage([string]$Title, [string]$Sub, [string]$Body) {
    @"
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>$(ConvertTo-CsHtml $Title)</title>
<style>
:root{--bg:#0b0d10;--card:#14171c;--line:#2a2e35;--text:#e4e4e4;--dim:#a0a5ad;--amber:#ffb400;--ok:#39ff88;--warn:#ffb400;--fail:#ff6b5e}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font:15px/1.5 "Segoe UI",sans-serif}
main,header{max-width:1040px;margin:0 auto;padding:24px 16px}
header{border-bottom:4px solid var(--amber)}
h1{margin:0;color:var(--amber);font:700 30px Consolas,monospace}
h2{margin:32px 0 10px;color:var(--amber);font-size:18px}
h3{margin:18px 0 4px;font-size:15px}
p{margin:4px 0 10px}
code{font-family:Consolas,monospace;overflow-wrap:anywhere}
.dim{color:var(--dim)}
.verdict{margin:0 0 12px;padding:12px 16px;background:var(--card);border-left:4px solid var(--warn);font-weight:600}
.verdict.pass{border-color:var(--ok)}.verdict.fail{border-color:var(--fail)}
.tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px}
.tiles div{background:var(--card);border:1px solid var(--line);padding:14px 16px}
.tiles strong{display:block;font:700 24px Consolas,monospace}
.tiles span{color:var(--dim)}
.scroll{overflow-x:auto}
table{width:100%;border-collapse:collapse}
th,td{padding:6px 12px 6px 0;border-bottom:1px solid var(--line);text-align:left;vertical-align:top}
th{color:var(--dim);font-weight:600}
.checks{margin:0;padding:0;list-style:none}
.checks li{display:flex;flex-wrap:wrap;gap:4px 12px;padding:7px 0;border-bottom:1px solid var(--line)}
.checks b{min-width:200px}
.tag{width:46px;font:700 13px/22px Consolas,monospace}
.ok{color:var(--ok)}.warn{color:var(--warn)}.fail{color:var(--fail)}.skip{color:var(--dim)}
.chart{margin:0 0 16px;padding:12px 16px;background:var(--card);border:1px solid var(--line)}
.chart figcaption{margin-bottom:6px;font-weight:600}
.chart svg{display:block;width:100%;height:auto}
.chart text{fill:var(--dim);font:12px "Segoe UI",sans-serif}
.hit{fill:transparent}.hit:hover{fill:#fff;fill-opacity:.12}
@media print{:root{--bg:#fff;--card:#fff;--line:#ccc;--text:#111;--dim:#555;--amber:#8a5a00;--ok:#0a7a3a;--warn:#8a5a00;--fail:#b3261e}h2,h3{break-after:avoid}li,tr,figure{break-inside:avoid}}
</style>
</head>
<body>
<header>
<h1>$(ConvertTo-CsHtml $Title)</h1>
<p class="dim">$(ConvertTo-CsHtml $Sub)</p>
</header>
<main>
$Body
</main>
</body>
</html>
"@
}

function ConvertTo-CsHtmlWarnings([string[]]$Lines) {
    foreach ($l in @($Lines | Where-Object { $_ })) { "<p class=""verdict"">$(ConvertTo-CsHtml $l)</p>" }
}

# ---------------------------------------------------------------- comparisons
function Get-CsReportSubtitle([string]$Text) { "$Text, made $(Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm') by $script:ToolName" }

function Export-CsLoadReport($A, $B, $Rows, [string]$Path) {
    $table = ConvertTo-CsHtmlTable @('Value', $A.Name, $B.Name, 'Difference') @($Rows | ForEach-Object { , @($_.Label, $_.Before, $_.After, $_.Note) })
    $boots = foreach ($s in $A, $B) {
        "<h3>$(ConvertTo-CsHtml $s.Name)</h3>"
        ConvertTo-CsHtmlTable @('Measured', 'Minutes after start', 'Windows build', 'Busiest programs') @(@($s.Sessions) | ForEach-Object {
                , @($_.Taken, $_.UptimeMin, $_.Windows, ((@($_.TopCpu) | ForEach-Object { "$($_.Name) $($_.Pct) %" }) -join ', ')) })
    }
    Write-CsReport $Path (ConvertTo-CsHtmlPage 'Background load' (Get-CsReportSubtitle "$($A.Name) and $($B.Name)") @"
<p class="verdict">What Windows does while nobody uses it. This is not FPS, and less background load does not have to mean more FPS.</p>
$((ConvertTo-CsHtmlWarnings @(Get-CsLoadWarnings $A $B)) -join "`n")
<h2>Comparison</h2>
<p class="dim">Each cell: median of the boots (lowest to highest value). The range is a 95 % interval over at least 3 boots on each side. "unclear" means that chance alone can explain the difference.</p>
$table
<h2>Boots</h2>
$($boots -join "`n")
"@)
}

# A round number a little above the value, for the end of an axis, and its step.
function Get-CsAxis([double]$Max) {
    $power = [math]::Pow(10, [math]::Floor([math]::Log10([math]::Max($Max, 0.001) / 4)))
    foreach ($m in 1, 2, 2.5, 5, 10) { if ($m * $power * 5 -ge $Max) { $step = $m * $power; break } }
    [pscustomobject]@{ Step = $step; Max = $step * [math]::Ceiling([math]::Round($Max / $step, 6)) }
}

# Frame times over the time of the run, in $Bins slices: lowest, median and highest frame of each.
function Get-CsPlotBins([double[]]$Times, [int]$Bins) {
    $total = ($Times | Measure-Object -Sum).Sum
    $width = $total / $Bins
    $bin = New-Object 'System.Collections.Generic.List[double]'
    $index = 0; $at = 0.0
    for ($i = 0; $i -le $Times.Count; $i++) {
        $slot = if ($i -lt $Times.Count) { [math]::Min($Bins - 1, [int][math]::Floor($at / $width)) } else { -1 }
        if ($slot -ne $index -and $bin.Count) {
            $bin.Sort()
            [pscustomobject]@{ Slot = $index; Min = $bin[0]; Median = Get-CsMedian $bin.ToArray(); Max = $bin[$bin.Count - 1] }
            $bin.Clear()
        }
        if ($slot -lt 0) { break }
        $index = $slot
        $bin.Add($Times[$i]); $at += $Times[$i]
    }
}

# One panel. All panels of a report get the same axes, so they can be compared by eye.
function New-CsFramePlot([double[]]$Times, [string]$Name, [string]$Color, [double]$AxisMs, [double]$StepMs, [double]$AxisSeconds, [double]$StepSeconds) {
    $f = { param($Value) ([double]$Value).ToString('0.##', [Globalization.CultureInfo]::InvariantCulture) }
    $left = 56; $right = 984; $top = 12; $bottom = 212
    $seconds = ($Times | Measure-Object -Sum).Sum / 1000
    $x = { param($s) $left + ($right - $left) * $s / $AxisSeconds }
    $y = { param($ms) $bottom - ($bottom - $top) * [math]::Min($ms, $AxisMs) / $AxisMs }
    $count = [math]::Max(1, [math]::Min(232, [int](232 * $seconds / $AxisSeconds)))
    $bins = @(Get-CsPlotBins $Times $count)
    $slice = $seconds / $count
    $svg = New-Object System.Text.StringBuilder
    $peak = ($Times | Measure-Object -Maximum).Maximum
    $label = "Frame time over time, $Name. Run of $(& $f $seconds) seconds, median $(& $f (Get-CsMedian $Times)) ms, slowest frame $(& $f $peak) ms."
    [void]$svg.AppendLine("<svg viewBox=""0 0 1000 262"" role=""img"" aria-label=""$(ConvertTo-CsHtml $label)"">")
    for ($v = 0; $v -le $AxisMs + $StepMs / 2; $v += $StepMs) {
        $p = & $f (& $y $v)
        [void]$svg.AppendLine("<line x1=""$left"" x2=""$right"" y1=""$p"" y2=""$p"" stroke=""#2a2e35""/><text x=""$($left - 8)"" y=""$p"" dy=""4"" text-anchor=""end"">$(& $f $v)</text>")
    }
    for ($v = 0; $v -le $AxisSeconds + $StepSeconds / 2; $v += $StepSeconds) { [void]$svg.AppendLine("<text x=""$(& $f (& $x $v))"" y=""$($bottom + 18)"" text-anchor=""middle"">$(& $f $v)</text>") }
    [void]$svg.AppendLine("<text x=""$(($left + $right) / 2)"" y=""$($bottom + 40)"" text-anchor=""middle"">Seconds since the start of the run</text>")
    [void]$svg.AppendLine("<text transform=""translate(14 $(($top + $bottom) / 2)) rotate(-90)"" text-anchor=""middle"">Frame time (ms)</text>")
    $mid = @($bins | ForEach-Object { & $x (($_.Slot + 0.5) * $slice) })
    $up = for ($i = 0; $i -lt $bins.Count; $i++) { "$(& $f $mid[$i]),$(& $f (& $y $bins[$i].Max))" }
    $down = for ($i = $bins.Count - 1; $i -ge 0; $i--) { "$(& $f $mid[$i]),$(& $f (& $y $bins[$i].Min))" }
    $line = for ($i = 0; $i -lt $bins.Count; $i++) { "$(& $f $mid[$i]),$(& $f (& $y $bins[$i].Median))" }
    [void]$svg.AppendLine("<polygon points=""$($up -join ' ') $($down -join ' ')"" fill=""$Color"" fill-opacity="".3""/>")
    [void]$svg.AppendLine("<polyline points=""$($line -join ' ')"" fill=""none"" stroke=""$Color"" stroke-width=""2"" stroke-linejoin=""round""/>")
    $w = ($right - $left) * $slice / $AxisSeconds
    for ($i = 0; $i -lt $bins.Count; $i++) {
        $b = $bins[$i]
        if ($b.Max -gt $AxisMs) { [void]$svg.AppendLine("<path d=""M$(& $f ($mid[$i] - 4)) $top h8 l-4 -7 z"" fill=""#e4e4e4""/>") }
        [void]$svg.AppendLine("<rect class=""hit"" x=""$(& $f ($mid[$i] - $w / 2))"" y=""$top"" width=""$(& $f $w)"" height=""$($bottom - $top)""><title>$(& $f (($b.Slot + 0.5) * $slice)) s: median $(& $f $b.Median) ms, slowest $(& $f $b.Max) ms, fastest $(& $f $b.Min) ms</title></rect>")
    }
    [void]$svg.Append('</svg>')
    $svg.ToString()
}

# The run whose average FPS is closest to the median of its set: a typical one, not the best.
function Get-CsTypicalRun($Set) {
    $runs = @($Set.Runs | Where-Object { Get-CsProp $_ 'FrameTimes' })
    if (-not $runs.Count) { return $null }
    $median = Get-CsMedian @($runs | ForEach-Object { [double]$_.AvgFps })
    @($runs | Sort-Object { [math]::Abs($_.AvgFps - $median) })[0]
}

function New-CsFramePlots($A, $B) {
    $panels = @(foreach ($p in @(@($A, 'Before'), @($B, 'After'))) {
            $run = Get-CsTypicalRun $p[0]
            if ($run) { [pscustomobject]@{ Name = $p[0].Name; Color = $script:SeriesColor[$p[1]]; Times = [double[]]@(Get-CsRunTimes $run); P99 = [double]$run.P99Ms; Fps = $run.AvgFps } }
        })
    if (-not $panels.Count) { return '<p class="dim">No plot: these runs hold no frame times, only the summary of CS2.</p>' }
    $peak = ($panels | ForEach-Object { ($_.Times | Measure-Object -Maximum).Maximum } | Measure-Object -Maximum).Maximum
    # One long spike would press everything else flat on the axis, so the axis ends early and marks what is above it.
    $axis = Get-CsAxis ([math]::Min($peak, 4 * ($panels | Measure-Object P99 -Maximum).Maximum))
    $longest = ($panels | ForEach-Object { ($_.Times | Measure-Object -Sum).Sum / 1000 } | Measure-Object -Maximum).Maximum
    $clock = Get-CsAxis $longest
    foreach ($p in $panels) {
        $above = @($p.Times | Where-Object { $_ -gt $axis.Max })
        $note = if ($above.Count) { " Triangles: $($above.Count) frame(s) above the axis, the slowest took $(Format-CsNumber ($above | Measure-Object -Maximum).Maximum '0.#') ms." } else { '' }
        "<figure class=""chart""><figcaption>$(ConvertTo-CsHtml $p.Name): typical run, $(Format-CsNumber $p.Fps '0.0') FPS on average</figcaption>"
        New-CsFramePlot $p.Times $p.Name $p.Color $axis.Max $axis.Step $clock.Max $clock.Step
        "<p class=""dim"">Line: median frame of each slice. Area: fastest to slowest frame.$note</p></figure>"
    }
}

function Export-CsFrameReport($A, $B, $Rows, [string]$Path) {
    $n = { param($Value, $Format) if ($null -eq $Value) { 'not available' } else { Format-CsNumber $Value $Format } }
    $runs = foreach ($s in $A, $B) {
        "<h3>$(ConvertTo-CsHtml $s.Name)</h3>"
        $i = 0
        ConvertTo-CsHtmlTable @('Run', 'Made', 'Source', 'Frames', 'Seconds', 'Average FPS', '1 % low', '0.1 % low', 'P1 of CS2', 'P99 (ms)', 'Stutters', 'Never displayed', 'Remarks') @(@($s.Runs) | ForEach-Object {
                $i++
                , @($i, $_.Taken, "$($_.Source), $($_.Metric)", (& $n $_.Frames 'N0'), (& $n $_.Seconds 'N1'), (& $n $_.AvgFps 'N1'), (& $n $_.Low1Fps 'N1'), (& $n $_.Low01Fps 'N1'),
                    (& $n $_.P1Fps 'N1'), (& $n $_.P99Ms 'N2'), (& $n $_.Stutters 'N0'), (& $n $_.Dropped 'N0'), (@(Get-CsFrameRunWarnings $_) -join '; ')) })
    }
    Write-CsReport $Path (ConvertTo-CsHtmlPage 'CS2 frame times' (Get-CsReportSubtitle "$($A.Name) and $($B.Name)") @"
$((ConvertTo-CsHtmlWarnings @(Get-CsFrameWarnings $A $B)) -join "`n")
<h2>Comparison</h2>
<p class="dim">Each cell: median of the runs (lowest to highest run). The range is a 95 % interval over at least 3 runs on each side. "unclear" means that chance alone can explain the difference.</p>
$(ConvertTo-CsHtmlTable @('Value', $A.Name, $B.Name, 'Difference') @($Rows | ForEach-Object { , @($_.Label, $_.Before, $_.After, $_.Note) }))
<h2>Frame times</h2>
$(@(New-CsFramePlots $A $B) -join "`n")
<h2>Runs</h2>
$($runs -join "`n")
<h2>Definitions</h2>
<p>Average FPS: frames divided by seconds. 1 % and 0.1 % low: the slowest 1 % and 0.1 % of all frames, their average frame time written as FPS. P95 and P99: 95 % and 99 % of the frames were this fast or faster.
Stutter: a frame that took more than $(Format-CsNumber $script:StutterFactor '0.#') times the median of the $script:StutterWindow frames before it and at least $(Format-CsNumber $script:StutterMs '0.#') ms longer. P1: printed by CS2, Valve has not published how it is computed.</p>
"@)
}

# ---------------------------------------------------------------- result of a run
function Export-CsRunReport {
    <# Writes the result object of Invoke-CsRun as HTML and JSON and returns both paths (Html, Json). Default folder: reports next to the measurements. #>
    [CmdletBinding()]
    param([Parameter(Mandatory)]$Result, [string]$Folder = (Get-CsReportDir))
    $r = $Result
    $base = Join-Path $Folder "run-$(Format-CsDate (Get-Date) 'yyyyMMdd-HHmmss')"
    $n = 1; $try = $base
    while ([IO.File]::Exists("$try.html") -or [IO.File]::Exists("$try.json")) { $n++; $try = "$base-$n" }
    $base = $try

    $items = @($r.Items | Where-Object { $_ } | ForEach-Object { [pscustomobject]@{ Step = "$($_.Step)"; Text = Hide-CsPersonal $_.Text; Status = "$($_.Status)"; Detail = Hide-CsPersonal $_.Detail } })
    $faceit = @{}
    foreach ($k in 'FaceitBefore', 'FaceitAfter', 'FaceitWorse') { $faceit[$k] = @($r.$k | Where-Object { $_ } | ForEach-Object { [pscustomobject]@{ Check = "$($_.Check)"; Status = "$($_.Status)"; Detail = Hide-CsPersonal $_.Detail } }) }
    $profileText = if ($r.Profile) { "$($r.Profile)" } else { 'single steps' }
    $failedSteps = @($r.FailedSteps | Where-Object { $_ })

    $json = [ordered]@{
        Schema = 1; Tool = $script:ToolName; Profile = $profileText; Tier = $r.Tier; Preview = [bool]$r.Preview; Started = $r.Started
        Changed = $r.Changed; Failed = $r.Failed; Blocked = $r.Blocked; FailedSteps = $failedSteps; Items = $items
        FaceitBefore = $faceit.FaceitBefore; FaceitAfter = $faceit.FaceitAfter; FaceitWorse = $faceit.FaceitWorse
        Backup = if ($r.Backup) { "$($r.Backup)" } else { $null }; Log = if ($r.Log) { "$($r.Log)" } else { $null }
    }

    $html = New-Object System.Collections.ArrayList
    $add = { param($Text) [void]$html.Add($Text) }
    if ($r.Preview) { & $add '<p class="verdict">Preview: this is what the run would change. Nothing was changed.</p>' }
    elseif ($faceit.FaceitWorse.Count) { & $add '<p class="verdict fail">FACEIT checks that passed before this run fail now. Undo the run, see "Undo".</p>' }
    elseif ($r.Failed -or $failedSteps.Count) { & $add '<p class="verdict">Finished with errors. What failed was not changed; the rest is in the backup.</p>' }
    else { & $add '<p class="verdict pass">Finished without errors. No FACEIT check got worse.</p>' }
    $tiles = foreach ($t in @(@($(if ($r.Preview) { 'planned' } else { 'changed' }), $r.Changed), @('failed', $r.Failed), @('blocked by the FACEIT guard', $r.Blocked), @('steps stopped early', $failedSteps.Count))) {
        "<div><strong>$(ConvertTo-CsHtml $t[1])</strong><span>$(ConvertTo-CsHtml $t[0])</span></div>"
    }
    & $add "<div class=""tiles"">$($tiles -join "`n")</div>"

    foreach ($part in @(@('Blocked', 'Blocked by the FACEIT guard, not changed'), @('Failed', 'Failed, not changed'))) {
        $rows = @($items | Where-Object { $_.Status -eq $part[0] } | ForEach-Object { , @($_.Step, $_.Text, $_.Detail) })
        if ($rows.Count) { & $add "<h2>$($part[1])</h2>"; & $add (ConvertTo-CsHtmlTable @('Step', 'Change', 'Why') $rows) }
    }
    if ($failedSteps.Count) { & $add "<h2>Steps that stopped early</h2><p>$(ConvertTo-CsHtml ($failedSteps -join ', ')). What they had changed is in the backup. The log says why they stopped.</p>" }

    & $add "<h2>$(if ($r.Preview) { 'Planned' } else { 'Changed' })</h2>"
    $done = @($items | Where-Object { $_.Status -in 'Done', 'Planned' })
    if (-not $done.Count) { & $add '<p class="dim">Nothing: everything was already set.</p>' }
    foreach ($g in @($done | Group-Object Step)) {
        & $add "<h3>$(ConvertTo-CsHtml "$($g.Name) ($($g.Count))")</h3>"
        & $add (ConvertTo-CsHtmlTable @('Change') @($g.Group | ForEach-Object { , @($_.Text) }))
    }

    & $add '<h2>FACEIT checks</h2>'
    if ($faceit.FaceitBefore.Count + $faceit.FaceitAfter.Count) {
        $names = @(@($faceit.FaceitBefore) + @($faceit.FaceitAfter) | ForEach-Object { $_.Check } | Select-Object -Unique)
        $rows = @(foreach ($name in $names) {
                $b = @($faceit.FaceitBefore | Where-Object { $_.Check -eq $name } | Select-Object -First 1); $a = @($faceit.FaceitAfter | Where-Object { $_.Check -eq $name } | Select-Object -First 1)
                $worse = @($faceit.FaceitWorse | Where-Object { $_.Check -eq $name }).Count -gt 0
                , @($name, $(if ($b.Count) { $b[0].Status } else { 'not listed' }), $(if ($a.Count) { $a[0].Status } else { 'not listed' }), "$(if ($worse) { 'WORSE. ' })$(if ($a.Count) { $a[0].Detail } else { $b[0].Detail })")
            })
        & $add (ConvertTo-CsHtmlTable @('Check', 'Before', 'After', 'Detail') $rows)
    } else { & $add '<p class="dim">Not run in a preview.</p>' }

    & $add '<h2>Undo</h2>'
    if ($r.Preview) { & $add '<p>Nothing to undo.</p>' }
    elseif ($r.Backup) {
        & $add "<p>In PowerShell as administrator, in the folder of this tool:</p><p><code>.\scripts\Restore.ps1 -BackupFile &quot;$(ConvertTo-CsHtml $r.Backup)&quot;</code> undoes this run.<br><code>.\scripts\Restore.ps1</code> undoes every run.</p><p>Then restart Windows. Removed apps do not come back; reinstall them from Microsoft Store.</p>"
    } else { & $add '<p>No backup: nothing was changed that can be undone.</p>' }
    if ($r.Log) { & $add "<p class=""dim"">Log: <code>$(ConvertTo-CsHtml $r.Log)</code></p>" }

    $page = ConvertTo-CsHtmlPage 'Run report' "$profileText, tier $($r.Tier), started $($r.Started), $script:ToolName" ($html -join "`n")
    [pscustomobject]@{ Html = Write-CsReport "$base.html" $page; Json = Write-CsReport "$base.json" ([pscustomobject]$json | ConvertTo-Json -Depth 6) }
}
