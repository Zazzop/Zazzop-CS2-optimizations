# Frame times of CS2: reads captures of PresentMon, CapFrameX and the summary CS2 prints itself, and compares sets of runs.
#  * It reads files. It does not touch the game. The definitions are in docs\BENCHMARKING.md.
#  * A set is a name with one entry per run. The run is the sample: 20,000 frames of one run are one measurement, not 20,000.
#
# Columns: https://github.com/GameTechDev/PresentMon/blob/main/README-ConsoleApplication.md (2.x) and
#          https://github.com/GameTechDev/PresentMon/blob/v1.10.0/README.md (1.x)
# JSON:    https://github.com/CXWorld/CapFrameX/blob/master/source/CapFrameX.Data.Session/Classes/SessionCaptureData.cs

$script:StutterFactor = 2.5     # times the median of the frames before it
$script:StutterMs     = 4.0     # and at least this much longer
$script:StutterWindow = 30      # frames before it; an even number
$script:MinRunSeconds = 30
$script:MinRunFrames  = 1000

# Label, field, format, what is better.
$script:FrameRows = @(
    @('Average FPS', 'AvgFps', 'N1', 'higher'), @('Median frame time (ms)', 'MedianMs', 'N2', 'lower'), @('P95 frame time (ms)', 'P95Ms', 'N2', 'lower'),
    @('P99 frame time (ms)', 'P99Ms', 'N2', 'lower'), @('1 % low FPS', 'Low1Fps', 'N1', 'higher'), @('0.1 % low FPS', 'Low01Fps', 'N1', 'higher'),
    @('Frame time deviation (ms)', 'StdDevMs', 'N2', 'lower'), @('Stutters per minute', 'StuttersPerMin', 'N1', 'lower'), @('P1 FPS, as CS2 prints it', 'P1Fps', 'N1', 'higher')
)

# A number written with a point, whatever the Windows region. $null for "NA", nothing and NaN.
function ConvertTo-CsNumber([string]$Text) {
    $n = 0.0
    if (-not [double]::TryParse($Text.Trim(' ', '"'), [Globalization.NumberStyles]::Float, [Globalization.CultureInfo]::InvariantCulture, [ref]$n)) { return $null }
    if ([double]::IsNaN($n) -or [double]::IsInfinity($n)) { return $null }
    $n
}

function Test-CsGameProcess([string]$Name) { ($Name.Trim(' ', '"') -replace '\.exe$', '') -eq 'cs2' }

# ---------------------------------------------------------------- statistics
# Nearest rank: the smallest value that at least $Percent % of the values do not exceed. $Sorted is ascending.
function Get-CsFramePercentile([double[]]$Sorted, [double]$Percent) {
    $rank = [int][math]::Ceiling([math]::Round($Sorted.Count * $Percent / 100, 6))
    $Sorted[[math]::Max(1, $rank) - 1]
}

# x % low: the slowest x % of all frames (rounded up), their average frame time, written as FPS.
function Get-CsLowFps([double[]]$Sorted, [double]$Percent) {
    $n = [int][math]::Ceiling([math]::Round($Sorted.Count * $Percent / 100, 6))
    $sum = 0.0
    for ($i = $Sorted.Count - $n; $i -lt $Sorted.Count; $i++) { $sum += $Sorted[$i] }
    1000 * $n / $sum
}

# A frame is a stutter when it took more than 2.5 times the median of the 30 frames before it, and at least 4 ms longer.
function Get-CsStutterCount([double[]]$Times) {
    $size = $script:StutterWindow; $half = $size / 2
    $window = New-Object 'System.Collections.Generic.List[double]' ($size + 1)   # kept sorted
    $count = 0
    for ($i = 0; $i -lt $Times.Count; $i++) {
        $t = $Times[$i]
        if ($window.Count -eq $size) {
            $median = ($window[$half - 1] + $window[$half]) / 2
            if ($t -gt $script:StutterFactor * $median -and $t - $median -ge $script:StutterMs) { $count++ }
            $window.RemoveAt($window.BinarySearch($Times[$i - $size]))
        }
        $at = $window.BinarySearch($t)
        if ($at -lt 0) { $at = -bnot $at }
        $window.Insert($at, $t)
    }
    $count
}

function Measure-CsFrameTimes([double[]]$Times) {
    if ($null -eq $Times -or -not $Times.Count) { throw 'No usable frame times' }
    $sorted = [double[]]$Times.Clone()
    [Array]::Sort($sorted)
    $n = $sorted.Count
    $sum = 0.0; foreach ($t in $sorted) { $sum += $t }
    $mean = $sum / $n
    $ss = 0.0; foreach ($t in $sorted) { $ss += ($t - $mean) * ($t - $mean) }
    $stutters = Get-CsStutterCount $Times
    [pscustomobject]@{
        Frames         = $n
        Seconds        = [math]::Round($sum / 1000, 2)
        AvgFps         = [math]::Round(1000 * $n / $sum, 2)      # frames divided by time, not the average of FPS values
        MedianMs       = [math]::Round(($sorted[[int][math]::Floor(($n - 1) / 2)] + $sorted[[int][math]::Floor($n / 2)]) / 2, 3)
        P95Ms          = [math]::Round((Get-CsFramePercentile $sorted 95), 3)
        P99Ms          = [math]::Round((Get-CsFramePercentile $sorted 99), 3)
        Low1Fps        = [math]::Round((Get-CsLowFps $sorted 1), 2)
        # Below 1000 frames this would be the one slowest frame and no statistic at all.
        Low01Fps       = if ($n -ge 1000) { [math]::Round((Get-CsLowFps $sorted 0.1), 2) } else { $null }
        StdDevMs       = if ($n -gt 1) { [math]::Round([math]::Sqrt($ss / ($n - 1)), 3) } else { $null }
        Stutters       = $stutters
        StuttersPerMin = [math]::Round(60000 * $stutters / $sum, 2)
    }
}

# ---------------------------------------------------------------- files
# One list of values per column, one entry per frame. Plain lists and few function calls: a capture has 100,000 rows.
function New-CsRawFrames { @{ Ms = New-Object 'System.Collections.Generic.List[object]'; Dropped = New-Object 'System.Collections.Generic.List[bool]'; Type = New-Object 'System.Collections.Generic.List[string]' } }

# The usable frame times of one capture. Dropped is $null when the file does not say which frames were displayed.
# With -DisplayedOnly the time of a frame that never reached the screen is added to the next one: the time did pass.
function Select-CsFrames([hashtable]$Raw, [string]$Metric, [switch]$DisplayedOnly) {
    $times = New-Object 'System.Collections.Generic.List[double]'
    $known = $Raw.Dropped.Count -gt 0; $typed = $Raw.Type.Count -gt 0
    if ($DisplayedOnly -and -not $known) { throw 'the file does not say which frames were displayed: import it without -DisplayedOnly' }
    $dropped = 0; $skipped = 0; $generated = 0; $carry = 0.0
    for ($i = 0; $i -lt $Raw.Ms.Count; $i++) {
        if ($typed -and $Raw.Type[$i] -and $Raw.Type[$i] -notin 'Application', 'NotSet', 'Unspecified', 'Repeated', 'Unknown') { $generated++; continue }
        $ms = $Raw.Ms[$i]
        if ($null -eq $ms -or $ms -le 0) { $skipped++; continue }
        if ($known -and $Raw.Dropped[$i]) {
            $dropped++
            if ($DisplayedOnly) { $carry += $ms; continue }
        }
        $times.Add($ms + $carry); $carry = 0.0
    }
    [pscustomobject]@{ Metric = $Metric; Times = $times.ToArray(); Dropped = if ($known) { $dropped } else { $null }; Skipped = $skipped; Generated = $generated }
}
# The line with the column names, its separator and the position of each column. CapFrameX writes "//Name=Value" lines above it.
function Find-CsFrameHeader([string[]]$Lines) {
    $timeColumns = 'MsBetweenPresents', 'FrameTime', 'MsBetweenAppStart', 'CPUBusy', 'MsCPUBusy'
    $process = $null
    for ($i = 0; $i -lt [math]::Min(100, $Lines.Count); $i++) {
        $line = $Lines[$i]
        if ($line.StartsWith('//')) { if ($line -match '^//\s*ProcessName\s*=\s*(.+)$') { $process = $Matches[1] }; continue }
        foreach ($separator in ',', ';', "`t") {
            $names = $line.Split([char]$separator)
            if ($names.Count -lt 2) { continue }
            $columns = @{}
            for ($k = 0; $k -lt $names.Count; $k++) { $columns[$names[$k].Trim(' ', '"')] = $k }
            $time = @($timeColumns | Where-Object { $columns.ContainsKey($_) })
            if ($time.Count) { return [pscustomobject]@{ Row = $i; Separator = [char]$separator; Columns = $columns; Metric = $time[0]; Process = $process } }
        }
    }
    throw 'no column with frame times found (MsBetweenPresents or FrameTime): not a frame file of PresentMon or CapFrameX'
}

function Get-CsFrameColumn($Header, [string[]]$Names) {
    foreach ($n in $Names) { if ($Header.Columns.ContainsKey($n)) { return [int]$Header.Columns[$n] } }
    -1
}

function Read-CsFrameCsv([string[]]$Lines, [switch]$DisplayedOnly) {
    $h = Find-CsFrameHeader $Lines
    $width = $h.Columns.Count
    $comma = $h.Separator -ne ','      # a spreadsheet saved it: the decimal sign may be a comma
    $time = Get-CsFrameColumn $h $h.Metric
    $wait = if ($h.Metric -eq 'CPUBusy') { Get-CsFrameColumn $h 'CPUWait' } elseif ($h.Metric -eq 'MsCPUBusy') { Get-CsFrameColumn $h 'MsCPUWait' } else { -1 }
    if ($h.Metric -in 'CPUBusy', 'MsCPUBusy' -and $wait -lt 0) { throw 'the file has the CPU busy time but not the whole frame time' }
    $metric = if ($wait -ge 0) { 'CPUBusy + CPUWait' } else { $h.Metric }
    $app = Get-CsFrameColumn $h 'Application'; $id = Get-CsFrameColumn $h 'ProcessID'; $chain = Get-CsFrameColumn $h 'SwapChainAddress'
    $type = Get-CsFrameColumn $h 'FrameType'; $droppedAt = Get-CsFrameColumn $h 'Dropped'
    $shown = if ($droppedAt -lt 0) { Get-CsFrameColumn $h 'DisplayedTime', 'MsUntilDisplayed' } else { -1 }
    if ($app -lt 0 -and $h.Process -and -not (Test-CsGameProcess $h.Process)) { throw "the file is a capture of $($h.Process), not of cs2.exe" }

    $style = [Globalization.NumberStyles]::Float; $culture = [Globalization.CultureInfo]::InvariantCulture
    $chains = @{}; $isGame = @{}; $broken = 0; $n = 0.0; $w = 0.0; $s = 0.0
    for ($i = $h.Row + 1; $i -lt $Lines.Count; $i++) {
        if (-not $Lines[$i]) { continue }
        $f = $Lines[$i].Split($h.Separator)
        if ($f.Count -lt $width) { $broken++; continue }   # the last line of a stopped capture
        if ($app -ge 0) {
            $name = $f[$app]
            if (-not $isGame.ContainsKey($name)) { $isGame[$name] = Test-CsGameProcess $name }
            if (-not $isGame[$name]) { continue }
        }
        # An overlay in the game has its own swap chain. Each one is a sequence of its own.
        $key = if ($chain -ge 0) { $f[$chain] } else { '' }
        if ($id -ge 0) { $key += '|' + $f[$id] }
        if (-not $chains.ContainsKey($key)) { $chains[$key] = New-CsRawFrames }
        $raw = $chains[$key]
        if ($comma) { for ($k = 0; $k -lt $f.Count; $k++) { $f[$k] = $f[$k].Replace(',', '.') } }
        # "NA" and nothing are not numbers; NaN is one for .NET, but is not above 0.
        $ok = [double]::TryParse($f[$time].Trim('"'), $style, $culture, [ref]$n)
        if ($ok -and $wait -ge 0) { $ok = [double]::TryParse($f[$wait].Trim('"'), $style, $culture, [ref]$w); $n += $w }
        $raw.Ms.Add($(if ($ok -and $n -gt 0) { $n } else { $null }))
        if ($droppedAt -ge 0) { $raw.Dropped.Add(($f[$droppedAt].Trim('"') -in '1', 'True')) }
        elseif ($shown -ge 0) { $raw.Dropped.Add(-not ([double]::TryParse($f[$shown].Trim('"'), $style, $culture, [ref]$s) -and $s -gt 0)) }
        if ($type -ge 0) { $raw.Type.Add($f[$type].Trim('"')) }
    }
    if (-not $chains.Count) { throw "no frame of cs2.exe in the file$(if ($isGame.Count) { ". It holds: $(@($isGame.Keys | Sort-Object | Select-Object -First 5) -join ', ')" })" }
    if ($app -lt 0 -and -not $h.Process) { Write-Bad 'The file does not name the game. It is taken as CS2.' }
    if ($chains.Count -gt 1) { Write-Skip "$($chains.Count - 1) other swap chain(s) of cs2.exe left out (overlay or an earlier start)" }
    $list = Select-CsFrames @($chains.Values | Sort-Object { $_.Ms.Count } -Descending)[0] $metric -DisplayedOnly:$DisplayedOnly
    $list.Skipped += $broken
    $list
}
# One list per run of a CapFrameX record.
function Read-CsFrameJson([string]$Text, [switch]$DisplayedOnly) {
    $d = try { $Text | ConvertFrom-Json } catch { throw 'not a readable JSON file' }
    $runs = @(Get-CsProp $d 'Runs' | Where-Object { $_ })
    if (-not $runs.Count) { throw 'no runs in it: not a CapFrameX record' }
    $process = "$(Get-CsProp (Get-CsProp $d 'Info') 'ProcessName')"
    if ($process -and -not (Test-CsGameProcess $process)) { throw "the file is a capture of $process, not of cs2.exe" }
    if (-not $process) { Write-Bad 'The file does not name the game. It is taken as CS2.' }
    foreach ($run in $runs) {
        $data = Get-CsProp $run 'CaptureData'
        $ms = @(Get-CsProp $data 'MsBetweenPresents')
        if ($ms.Count -lt 2) { throw 'a run has no MsBetweenPresents values' }
        $dropped = @(Get-CsProp $data 'Dropped'); $types = @(Get-CsProp $data 'FrameType')
        $raw = New-CsRawFrames
        foreach ($v in $ms) { $raw.Ms.Add($(if ($null -eq $v) { $null } elseif ($v -is [string]) { ConvertTo-CsNumber $v } else { [double]$v })) }
        if ($dropped.Count -eq $ms.Count) { foreach ($v in $dropped) { $raw.Dropped.Add([bool]$v) } }
        if ($types.Count -eq $ms.Count) { foreach ($v in $types) { $raw.Type.Add("$v") } }
        Select-CsFrames $raw 'MsBetweenPresents' -DisplayedOnly:$DisplayedOnly
    }
}
# What CS2 prints after a benchmark map or a match:
#   [VProf] Summary of 54846 frames.  (0 frames excluded from analysis.)
#   [VProf] FPS: Avg=187.5, P1=104.7
function Read-CsVProf([string]$Text) {
    $number = '(\d+(?:[.,]\d+)?)'
    $frames = $null
    foreach ($line in $Text -split '\r?\n') {
        if ($line -match '\[VProf\]\s+Summary of (\d+) frames') { $frames = [int64]$Matches[1] }
        elseif ($line -match "\[VProf\]\s+FPS:\s*Avg\s*=\s*$number\s*,\s*P1\s*=\s*$number") {
            $avg = ConvertTo-CsNumber $Matches[1].Replace(',', '.'); $p1 = ConvertTo-CsNumber $Matches[2].Replace(',', '.')
            if ($avg -gt 0) {
                $seconds = if ($frames) { [math]::Round($frames / $avg, 2) } else { $null }
                New-CsFrameRun 'CS2 console' 'CS2 console' "$frames|$avg|$p1" @{ Frames = $frames; AvgFps = $avg; P1Fps = $p1; Seconds = $seconds }
            }
            $frames = $null
        }
    }
}

# $Content decides whether two runs are the same one, so that a file imported twice does not count twice.
function New-CsFrameRun([string]$Source, [string]$Metric, [string]$Content, [hashtable]$Values) {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try { $key = [BitConverter]::ToString($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($Content))).Replace('-', '').Substring(0, 16) } finally { $sha.Dispose() }
    $run = [ordered]@{ Source = $Source; Metric = $Metric; Taken = $null; Key = $key }
    foreach ($n in 'Frames', 'Seconds', 'AvgFps', 'MedianMs', 'P95Ms', 'P99Ms', 'Low1Fps', 'Low01Fps', 'StdDevMs', 'Stutters', 'StuttersPerMin', 'P1Fps', 'Dropped', 'Skipped', 'Generated', 'DisplayedOnly', 'FrameTimes') {
        $run[$n] = $Values[$n]
    }
    [pscustomobject]$run
}

function ConvertTo-CsFrameRun($List, [string]$Source, [switch]$DisplayedOnly) {
    if (-not $List.Times.Count) { throw 'no usable frame times of cs2.exe in the file' }
    $culture = [Globalization.CultureInfo]::InvariantCulture
    $text = @(foreach ($t in $List.Times) { $t.ToString('0.###', $culture) }) -join ' '
    $v = @{ Dropped = $List.Dropped; Skipped = $List.Skipped; Generated = $List.Generated; DisplayedOnly = [bool]$DisplayedOnly; FrameTimes = $text }
    foreach ($p in (Measure-CsFrameTimes $List.Times).PSObject.Properties) { $v[$p.Name] = $p.Value }
    New-CsFrameRun $Source $List.Metric $text $v
}

function Get-CsRunTimes($Run) {
    $text = "$(Get-CsProp $Run 'FrameTimes')"
    if (-not $text) { return }
    $culture = [Globalization.CultureInfo]::InvariantCulture
    foreach ($t in $text.Split(' ')) { [double]::Parse($t, $culture) }
}

# All runs in one file, whatever it is: a frame file, a CapFrameX record or a console log.
function Read-CsFrameFile([string]$Path, [switch]$DisplayedOnly) {
    $text = [IO.File]::ReadAllText($Path)
    $runs = @(
        if ($text -match '^\s*\{') { foreach ($l in Read-CsFrameJson $text -DisplayedOnly:$DisplayedOnly) { ConvertTo-CsFrameRun $l 'CapFrameX' -DisplayedOnly:$DisplayedOnly } }
        elseif ($text -match '\[VProf\]\s+FPS:') { Read-CsVProf $text }
        else {
            $lines = $text -split '\r?\n'
            $list = Read-CsFrameCsv $lines -DisplayedOnly:$DisplayedOnly
            ConvertTo-CsFrameRun $list $(if ($lines[0].StartsWith('//')) { 'CapFrameX' } else { 'PresentMon' }) -DisplayedOnly:$DisplayedOnly
        }
    )
    foreach ($r in $runs) { $r.Taken = Format-CsDate ([IO.File]::GetLastWriteTime($Path)) 'yyyy-MM-dd HH:mm'; $r }
}

# ---------------------------------------------------------------- sets of runs
function Get-CsFrameDir { Join-Path $script:UserDir 'frames' }

function Get-CsFrameSetFile([string]$Name) { Join-Path (Get-CsFrameDir) (Split-Path (Get-CsSnapshotFile $Name) -Leaf) }

function Read-CsFrameSet([string]$Name) {
    $file = Get-CsFrameSetFile $Name
    if (-not (Test-Path -LiteralPath $file)) {
        $known = @(Get-ChildItem (Get-CsFrameDir) -Filter '*.json' -ErrorAction SilentlyContinue | ForEach-Object { $_.BaseName })
        throw "No frame runs named '$Name'. $(if ($known.Count) { "You have: $($known -join ', ')" } else { 'Add some with -ImportFrames first.' })"
    }
    Get-Content -LiteralPath $file -Raw -Encoding UTF8 | ConvertFrom-Json
}

# What makes a run weak, as text.
function Get-CsFrameRunWarnings($Run) {
    if ($Run.Frames -and ($Run.Frames -lt $script:MinRunFrames -or $Run.Seconds -lt $script:MinRunSeconds)) {
        "short run: $($Run.Frames) frames in $(Format-CsNumber $Run.Seconds '0.#') s. Use at least $script:MinRunSeconds s and $script:MinRunFrames frames"
    }
    if ($Run.FrameTimes -and $Run.Frames -lt 10000) { 'below 10,000 frames the 0.1 % low rests on a handful of frames: mostly chance' }
    if ($Run.Generated) { "$($Run.Generated) frames made by frame generation were left out: this capture is no basis for a comparison" }
}

function Show-CsFrameRun($Run, [int]$Number) {
    $n = { param($Value, $Format) if ($null -eq $Value) { 'not available' } else { Format-CsNumber $Value $Format } }
    Write-Host "  Run ${Number}: $(& $n $Run.AvgFps 'N1') FPS on average$(if ($Run.Frames) { ", $($Run.Frames) frames in $(& $n $Run.Seconds 'N1') s" })" -ForegroundColor Green
    if ($null -ne $Run.P1Fps) { Write-Host "    P1 $(& $n $Run.P1Fps 'N1') FPS (as CS2 prints it)" }
    else {
        Write-Host "    1 % low $(& $n $Run.Low1Fps 'N1') FPS   0.1 % low $(& $n $Run.Low01Fps 'N1') FPS   median $(& $n $Run.MedianMs 'N2') ms   P95 $(& $n $Run.P95Ms 'N2') ms   P99 $(& $n $Run.P99Ms 'N2') ms"
        Write-Host "    deviation $(& $n $Run.StdDevMs 'N2') ms   stutters $($Run.Stutters)   never displayed: $(if ($null -eq $Run.Dropped) { 'not available' } else { $Run.Dropped })"
    }
    foreach ($w in Get-CsFrameRunWarnings $Run) { Write-Bad $w }
}

function Import-CsFrames {
    <#
      Adds runs of CS2 to a named set.
      -File           PresentMon CSV, CapFrameX CSV or JSON, or a console.log of CS2. One run per file; a record may hold several.
      -Text           text copied from the CS2 console with a "[VProf] FPS:" line
      -Last           only the last n runs found: a console.log also holds the summaries of matches
      -DisplayedOnly  count only frames that reached the screen
      -Replace        start the set again
    #>
    [CmdletBinding()]
    param([string[]]$File, [string]$Text, [Parameter(Mandatory)][string]$Name, [int]$Last, [switch]$DisplayedOnly, [switch]$Replace)
    $target = Get-CsFrameSetFile $Name
    $new = New-Object System.Collections.ArrayList
    Write-Step "Frame times for '$Name'"
    if ($Text) { foreach ($r in Read-CsVProf $Text) { $r.Taken = Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm'; [void]$new.Add($r) } }
    foreach ($f in @($File | Where-Object { $_ })) {
        $found = @(if (Test-Path -LiteralPath $f -PathType Leaf) { Get-Item -LiteralPath $f } else { Get-Item -Path $f -ErrorAction SilentlyContinue | Where-Object { -not $_.PSIsContainer } | Sort-Object LastWriteTime })
        if (-not $found.Count) { throw "File not found: $f" }
        foreach ($item in $found) {
            try { foreach ($r in Read-CsFrameFile $item.FullName -DisplayedOnly:$DisplayedOnly) { [void]$new.Add($r) } }
            catch { throw "$($item.Name): $(Get-CsErrorText $_)" }
        }
    }
    if (-not $new.Count) { throw 'No run found. The CS2 line looks like this: [VProf] FPS: Avg=517.3, P1=183.5' }
    if ($Last -gt 0) { $new = @($new | Select-Object -Last $Last) }

    $runs = New-Object System.Collections.ArrayList
    if (-not $Replace -and (Test-Path -LiteralPath $target)) { foreach ($r in (Read-CsFrameSet $Name).Runs) { [void]$runs.Add($r) } }
    foreach ($r in $new) {
        if (@($runs | Where-Object { $_.Key -eq $r.Key }).Count) { Write-Skip 'the same run is already in the set: not added again'; continue }
        if ($runs.Count) {
            $first = $runs[0]
            if ($first.Metric -ne $r.Metric) { throw "'$Name' holds runs measured as '$($first.Metric)', this one is '$($r.Metric)'. Use another name, or -Replace." }
            if ([bool]$first.DisplayedOnly -ne [bool]$r.DisplayedOnly) { throw "'$Name' holds runs imported with another -DisplayedOnly. Use another name, or -Replace." }
        }
        [void]$runs.Add($r)
        Show-CsFrameRun $r $runs.Count
    }
    if (-not (Test-Path -LiteralPath (Get-CsFrameDir))) { New-Item -ItemType Directory -Path (Get-CsFrameDir) | Out-Null }
    [pscustomobject]@{ Schema = 1; Name = $Name; Runs = $runs } | ConvertTo-Json -Depth 4 | Set-Content -LiteralPath $target -Encoding UTF8
    Write-Host "  '$Name' has $($runs.Count) run(s): $target" -ForegroundColor Green
    if ($runs.Count -lt 3) { Write-Host '  A comparison needs at least 3 runs on each side, better 5.' -ForegroundColor DarkGray }
}

# The comparison rows, plus Better: better, worse or unclear.
function Get-CsFrameComparison($A, $B) {
    foreach ($r in $script:FrameRows) {
        $x = New-CsValueRow @($A.Runs | ForEach-Object { Get-CsProp $_ $r[1] } | Where-Object { $null -ne $_ })
        $y = New-CsValueRow @($B.Runs | ForEach-Object { Get-CsProp $_ $r[1] } | Where-Object { $null -ne $_ })
        if (-not $x -and -not $y) { continue }
        $row = New-CsComparisonRow $r[0] $x $y $r[2] 'runs'
        $better = if ($row.Verdict -eq 'unclear') { 'unclear' } elseif ($row.Verdict -eq $r[3]) { 'better' } else { 'worse' }
        if ($better -ne 'unclear') { $row.Note += " ($better)" }
        $row | Add-Member -NotePropertyName Better -NotePropertyValue $better -PassThru
    }
}

function Get-CsFrameWarnings($A, $B) {
    $x = @($A.Runs)[0]; $y = @($B.Runs)[0]
    if ($x.Metric -ne $y.Metric) { "The two were measured differently ($($x.Metric) and $($y.Metric)): use the same tool and version for both sides" }
    elseif ([bool]$x.DisplayedOnly -ne [bool]$y.DisplayedOnly) { 'One side counts only displayed frames, the other counts all: the two cannot be compared' }
    foreach ($s in $A, $B) {
        $runs = @($s.Runs)
        if ($runs.Count -lt 3) { "$($s.Name) has $($runs.Count) run(s): nothing can be concluded from fewer than 3" }
        $weak = @($runs | Where-Object { @(Get-CsFrameRunWarnings $_).Count }).Count
        if ($weak) { "$($s.Name): $weak run(s) are short, or were made with frame generation. Below 1,000 frames nothing is reliable, below 10,000 the 0.1 % low is not" }
    }
}

function Compare-CsFrames {
    <# Prints two sets of runs side by side. -Html <file>: also write a report with a frame time plot. #>
    [CmdletBinding()]
    param([Parameter(Mandatory)][string]$Before, [Parameter(Mandatory)][string]$After, [string]$Html)
    $a = Read-CsFrameSet $Before; $b = Read-CsFrameSet $After
    $rows = @(Get-CsFrameComparison $a $b)
    Write-Step "$Before ($(@($a.Runs).Count) runs) and $After ($(@($b.Runs).Count) runs): CS2 frame times"
    Write-Host ('  {0,-28} {1,-28} {2,-28}' -f '', $Before, $After)
    foreach ($r in $rows) {
        $color = switch ($r.Better) { 'better' { 'Green' } 'worse' { 'Yellow' } default { 'Gray' } }
        Write-Host ('  {0,-28} {1,-28} {2,-28} {3}' -f $r.Label, $r.Before, $r.After, $r.Note) -ForegroundColor $color
    }
    foreach ($w in Get-CsFrameWarnings $a $b) { Write-Bad $w }
    Write-Host '  Each cell: median of the runs (lowest to highest run). "unclear": the runs of one side differ too much to tell the sides apart.' -ForegroundColor DarkGray
    if ($Html) { Write-Host "  Report: $(Export-CsFrameReport $a $b $rows $Html)" -ForegroundColor Green }
}

function Show-CsBenchmarkList {
    <# Lists the stored measurements. #>
    [CmdletBinding()] param()
    Write-Step 'Background load (compare with -Compare a,b)'
    $load = @(Get-ChildItem (Get-CsSnapshotDir) -Filter '*.json' -ErrorAction SilentlyContinue)
    if (-not $load.Count) { Write-Skip 'none yet: -Save <name>' }
    foreach ($f in $load) { $s = @((Read-CsSnapshot $f.BaseName).Sessions); Write-Host "  $($f.BaseName): $($s.Count) boot(s), last $($s[-1].Taken)" }
    Write-Step 'CS2 frame times (compare with -CompareFrames a,b)'
    $frames = @(Get-ChildItem (Get-CsFrameDir) -Filter '*.json' -ErrorAction SilentlyContinue)
    if (-not $frames.Count) { Write-Skip 'none yet: -ImportFrames <file> -Name <name>' }
    foreach ($f in $frames) { $r = @((Read-CsFrameSet $f.BaseName).Runs); Write-Host "  $($f.BaseName): $($r.Count) run(s), $($r[-1].Source), last $($r[-1].Taken)" }
}
