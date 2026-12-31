# Why Task Manager shows so many svchost.exe, and what the grouping of Extreme changes. Read-only.
#  * Windows gives almost every service its own svchost.exe on PCs with more than 3.5 GB of RAM. SvcHostSplitThresholdInKB above
#    the installed RAM puts them back together. The service manager reads it only when Windows starts.

# Running services inside svchost.exe, with what decides whether two of them can share a process.
function Get-CsSvchostServices {
    foreach ($s in @(Get-CimInstance Win32_Service -Filter "State='Running'" -ErrorAction Stop)) {
        $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($s.Name)"
        $path = if ($s.PathName) { $s.PathName } else { "$(Get-CsRegValue $key 'ImagePath')" }   # hidden for LSM without administrator rights
        if ($path -notlike '*\svchost.exe*' -or -not $s.ProcessId) { continue }
        # Per-user services end in the ID of the sign-in; services of two users never share a process.
        $session = if ($s.Name -match '_([0-9a-f]{4,})$') { $Matches[1] } else { '' }
        [pscustomobject]@{
            Name      = $s.Name
            ProcessId = $s.ProcessId
            Own       = [bool]([int](Get-CsRegValue $key 'Type') -band 0x10)   # SERVICE_WIN32_OWN_PROCESS: never shared
            NoSplit   = (Get-CsRegValue $key 'SvcHostSplitDisable') -eq 1      # shared even when Windows splits the others
            Host      = "$path|$($s.StartName)|$(Get-CsRegValue $key 'LaunchProtected')|$session".ToLowerInvariant()
        }
    }
}

# Now: svchost.exe processes that host a service. Grouped: how many the same services need when they share, an estimate.
# Split: Windows runs them apart at the moment, $null when there is nothing to tell it from.
function Measure-CsSvchost($Services) {
    $all = @($Services | Where-Object { $_ })
    $shared = @($all | Where-Object { -not $_.Own })
    $tell = @($shared | Where-Object { -not $_.NoSplit } | Group-Object Host | Where-Object Count -gt 1 | ForEach-Object { $_.Group })
    $hosts = @($tell | ForEach-Object { $_.ProcessId } | Sort-Object -Unique).Count
    [pscustomobject]@{
        Now     = @($all | ForEach-Object { $_.ProcessId } | Sort-Object -Unique).Count
        Grouped = ($all.Count - $shared.Count) + @($shared | ForEach-Object { $_.Host } | Sort-Object -Unique).Count
        Split   = $(if ($tell.Count) { $hosts * 2 -gt $tell.Count } else { $null })
    }
}

# True when the threshold is above the installed RAM. The registry returns 0xFFFFFFFF as -1.
function Test-CsGroupingSet($Value, [double]$RamKB) {
    if ($Value -isnot [int] -and $Value -isnot [long]) { return $false }   # missing, or text from another tool
    $n = [double]$Value
    if ($n -lt 0) { $n += 4294967296 }
    $n -gt $RamKB
}

function New-CsSvchostCheck([bool]$Set, $Count) {
    $name = 'svchost processes'
    if ($null -eq $Count -or $null -eq $Count.Split) { return New-CsCheck $name 'skip' 'services not readable' }
    if ($Set -and $Count.Split) {
        return New-CsCheck $name 'warn' "$($Count.Now). Grouping is set but not active yet, about $($Count.Grouped) when it is. Choose Restart: Shut down is not enough when Fast Startup is on"
    }
    if ($Set) { return New-CsCheck $name 'ok' "$($Count.Now), grouped" }
    if ($Count.Split) { return New-CsCheck $name 'ok' "$($Count.Now): Windows runs almost every service in its own process (the default). Grouped they would be about $($Count.Grouped): fewer processes, not more FPS" }
    New-CsCheck $name 'ok' "$($Count.Now), grouped until the next restart"
}

function Get-CsSvchostCheck([double]$RamKB) {
    $count = try { Measure-CsSvchost (Get-CsSvchostServices) } catch { Write-Verbose "Services not read: $($_.Exception.Message)"; $null }
    New-CsSvchostCheck (Test-CsGroupingSet (Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control' 'SvcHostSplitThresholdInKB') $RamKB) $count
}
