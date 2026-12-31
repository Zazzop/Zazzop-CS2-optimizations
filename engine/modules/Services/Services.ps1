# Services: classification, the plan of a profile, and the step that carries it out. Hardware-dependent groups stay when
# the hardware is there, and nothing is disabled that a service which stays enabled depends on.
Register-CsStep 'Services' 10 'Disable services a CS2 PC does not need (hardware- and dependency-aware)'

# Every service and driver of this PC from the registry: name, start value, type and declared dependencies. Per-user copies
# (<name>_1a2b3) are left out: their template stands for them.
function Get-CsServiceTable {
    $table = @{}
    foreach ($key in @(Get-ChildItem -LiteralPath 'HKLM:\SYSTEM\CurrentControlSet\Services' -ErrorAction SilentlyContinue)) {
        $type = $key.GetValue('Type'); $start = $key.GetValue('Start')
        if ($null -eq $type -or $null -eq $start) { continue }
        $table[$key.PSChildName] = [pscustomobject]@{
            Name = $key.PSChildName; Start = [int]$start; Type = [int]$type; DependsOn = @($key.GetValue('DependOnService') | Where-Object { $_ })
        }
    }
    foreach ($name in @($table.Keys)) { if ((Get-CsServiceTemplate $name $table) -ne $name) { $table.Remove($name) } }
    $table
}

# WpnUserService_5f3a1 -> WpnUserService, when that is a per-user template (type flag 0x40). Any other name stays as it is.
function Get-CsServiceTemplate([string]$Name, [hashtable]$Table) {
    $m = [regex]::Match($Name, '^(.+)_[0-9a-fA-F]+$')
    if ($m.Success -and $Table.ContainsKey($m.Groups[1].Value) -and ($Table[$m.Groups[1].Value].Type -band 0x40)) { $m.Groups[1].Value } else { $Name }
}

# Signs that somebody uses a service. A check that cannot run counts as "in use".
function Test-CsServiceInUse([string]$Check) {
    try {
        switch ($Check) {
            'Shares'        { $k = 'HKLM:\SYSTEM\CurrentControlSet\Services\LanmanServer\Shares'; (Test-Path -LiteralPath $k) -and @((Get-Item -LiteralPath $k -ErrorAction Stop).GetValueNames()).Count -gt 0 }
            'RemoteDesktop' { (Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Terminal Server' 'fDenyTSConnections') -eq 0 }
            'Wired8021X'    { (Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Services\dot3svc' 'Start') -eq 2 }   # on demand unless somebody set it up
            'XboxGames'     { (Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Services\GamingServices' 'Start') -in 2, 3 }
            'PortProxy'     { @(Get-ChildItem -Path 'HKLM:\SYSTEM\CurrentControlSet\Services\PortProxy' -Recurse -ErrorAction SilentlyContinue | Where-Object { $_.ValueCount }).Count -gt 0 }
            'LowMemory'     { (Get-CimInstance Win32_ComputerSystem -ErrorAction Stop).TotalPhysicalMemory -lt 15GB }   # 16 GB minus what the graphics chip takes
            default         { $true }
        }
    } catch { Write-Verbose "Check $Check : $($_.Exception.Message)"; $true }
}

# Category and, for listed services, the tier that switches it off first.
function Get-CsServiceCategory([string]$Name, $Catalog) {
    $data = $Catalog.Services
    foreach ($t in $script:Tiers) {
        $lists = $data[$t]
        if (@($lists['Groups'] | Where-Object { $_ -and (@($_.Services) + @($_.UserServices)) -contains $Name }).Count) { return [pscustomobject]@{ Category = 'HardwareDependent'; Tier = $t } }
        if ((@($lists['Services']) + @($lists['UserServices'])) -contains $Name) {
            return [pscustomobject]@{ Category = @{ Safe = 'Unnecessary'; Aggressive = 'Optional'; Extreme = 'Experimental' }[$t]; Tier = $t }
        }
    }
    $category = 'Unknown'
    foreach ($k in 'SecurityCritical', 'Gaming', 'HardwareDependent', 'Essential', 'Optional') {
        if (@($data.Categories[$k] | Where-Object { $Name -like $_ }).Count) { $category = $k; break }
    }
    if ($category -eq 'Unknown' -and $Catalog.FACEIT.Guard.ProtectedServices -contains $Name) { $category = 'Essential' }
    [pscustomobject]@{ Category = $category; Tier = '' }
}

# Who depends on what, declared (DependOnService) or listed in HiddenDependencies: name -> names of the dependents.
function Get-CsServiceDependents([hashtable]$Table, $Data) {
    $map = @{}
    $add = { param($Needed, $Dependent) if (-not $map.ContainsKey($Needed)) { $map[$Needed] = New-Object System.Collections.ArrayList }; [void]$map[$Needed].Add($Dependent) }
    foreach ($s in $Table.Values) { foreach ($d in $s.DependsOn) { & $add $d $s.Name } }
    foreach ($h in @($Data['HiddenDependencies'] | Where-Object { $_ -and $Table.ContainsKey($_.Dependent) })) { foreach ($d in $h.Needs) { & $add $d $h.Dependent } }
    $map
}

# What the chosen tier does with every listed service of this PC. Action: Disable, Keep or Off (is disabled already).
function Get-CsServicePlan($C, $O, [hashtable]$Table) {
    $data = $C.Services
    $plan = [ordered]@{}
    $set = {
        param($Names, [bool]$User, [string]$Action, [string]$Why)
        foreach ($n in @($Names | Where-Object { $_ -and $Table.ContainsKey($_) })) {
            $plan[$n] = [pscustomobject]@{ Name = $n; User = $User; Action = $(if ($Table[$n].Start -eq 4) { 'Off' } else { $Action }); Why = $Why }
        }
    }
    # Groups first: a higher tier may list a service without the hardware condition, and then that counts.
    foreach ($g in @(Get-CsTierItems $data $O 'Groups')) {
        $needed = (Test-CsOption $O "Keep$($g.Detect)") -or (Test-CsHardware $g.Detect)
        $action = if ($needed) { 'Keep' } else { 'Disable' }
        $why = if ($needed) { "$($g.Name): needed on this PC" } else { "$($g.Name): not needed on this PC" }
        & $set $g.Services $false $action $why
        & $set $g.UserServices $true $action $why
    }
    & $set (Get-CsTierItems $data $O 'Services') $false 'Disable' ''
    & $set (Get-CsTierItems $data $O 'UserServices') $true 'Disable' ''

    $mine = @(if (Test-CsOption $O 'KeepService') { $O['KeepService'] -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ } })
    foreach ($p in @($plan.Values | Where-Object { $_.Action -eq 'Disable' -and $mine -contains $_.Name })) { $p.Action = 'Keep'; $p.Why = 'you asked to keep it' }
    foreach ($u in @($data['InUse'] | Where-Object { $_ })) {
        if ($u.ContainsKey('MaxTier') -and (Get-CsTier $O) -ne $u.MaxTier -and (Test-CsTier $O $u.MaxTier)) { continue }
        $hit = @($plan.Values | Where-Object { $_.Action -eq 'Disable' -and $u.Services -contains $_.Name })
        if ($hit.Count -and (Test-CsServiceInUse $u.Check)) { foreach ($p in $hit) { $p.Action = 'Keep'; $p.Why = $u.Why } }
    }
    # A service that stays may need one of the others, and that one the next: repeat until nothing changes.
    $dependents = Get-CsServiceDependents $Table $data
    do {
        $changed = $false
        foreach ($p in @($plan.Values | Where-Object { $_.Action -eq 'Disable' -and $dependents.ContainsKey($_.Name) })) {
            $staying = @($dependents[$p.Name] | Where-Object { $Table.ContainsKey($_) -and $Table[$_].Start -ne 4 -and -not ($plan.Contains($_) -and $plan[$_].Action -eq 'Disable') } | Sort-Object -Unique)
            if ($staying.Count) { $p.Action = 'Keep'; $p.Why = "$($staying -join ', ') depends on it and stays enabled"; $changed = $true }
        }
    } while ($changed)
    $plan.Values
}

function Step-Services($C, $O) {
    Write-Step 'Services'
    $plan = @(Get-CsServicePlan $C $O (Get-CsServiceTable))
    foreach ($w in @($plan | Where-Object { $_.Why } | Group-Object Action, Why)) {
        $names = @($w.Group | ForEach-Object { $_.Name }) -join ', '
        if ($w.Group[0].Action -eq 'Keep') { Write-Skip "kept: $names ($($w.Group[0].Why))" }
        elseif ($w.Group[0].Action -eq 'Disable') { Write-Host "  [*] $($w.Group[0].Why)" -ForegroundColor White }
    }
    $services = @(Get-Service -ErrorAction SilentlyContinue)
    $titles = Get-CsServiceTitles $services
    # "Off" goes through as well: a template can be disabled and still have a UserServiceFlags value to set.
    $changes = @(foreach ($p in $plan) {
            if ($p.Action -eq 'Keep' -or ($p.Action -ne 'Disable' -and -not $p.User)) { continue }
            New-CsServiceChange $p.Name -UserTemplate:$p.User -Note (@($titles[$p.Name], $p.Why | Where-Object { $_ }) -join '. ')
        })
    $running = @($services | Where-Object { $_.Status -eq 'Running' } | ForEach-Object { $_.Name })
    $active = 0
    foreach ($x in $changes) {
        $n = $x.Entry.Name
        if ($running -contains $n -or @($running -like "${n}_*").Count) { $active++ }
    }
    Write-Host "  $($changes.Count) services to disable. $active of them are running now; the others only start on demand. Active after a reboot." -ForegroundColor White
    $changes
    New-CsRegChanges @(Get-CsTierItems $C.Services $O 'Registry')
}

# Name -> the name Windows shows. The copy of a template for a logon (<name>_1a2b3) counts for the template.
function Get-CsServiceTitles([object[]]$Services) {
    $titles = @{}
    foreach ($s in @($Services | Where-Object { $_ })) { $titles[($s.Name -replace '_[0-9a-f]{3,}$')] = "$(Get-CsProp $s 'DisplayName')" -replace '_[0-9a-f]{3,}$' }
    $titles
}

# ---------------------------------------------------------------- read-only report
# The options of a run with another tier.
function Get-CsTierOptions([hashtable]$Options, [string]$Tier) {
    $new = @{ Tier = $Tier }
    foreach ($k in $Options.Keys) { if ($k -ne 'Tier') { $new[$k] = $Options[$k] } }
    $new
}

function Get-CsServiceReport {
    <# One object per installed service: category, start type, state, what each profile would do, why, and who depends on it. Read-only. #>
    [CmdletBinding()] param([hashtable]$Options = @{})
    $catalog = Get-CsCatalog
    $table = Get-CsServiceTable
    $dependents = Get-CsServiceDependents $table $catalog.Services
    $running = @{}
    $services = @(Get-Service -ErrorAction SilentlyContinue)
    $titles = Get-CsServiceTitles $services
    foreach ($s in $services) { if ($s.Status -eq 'Running') { $running[(Get-CsServiceTemplate $s.Name $table)] = $true } }
    $plans = @{}
    foreach ($t in $script:Tiers) {
        $plans[$t] = @{}
        foreach ($p in @(Get-CsServicePlan $catalog (Get-CsTierOptions $Options $t) $table 6>$null)) { $plans[$t][$p.Name] = $p }
    }
    $why = @{
        Essential = 'Windows needs it'; Gaming = 'games or anti-cheat need it'; SecurityCritical = 'protects or updates the PC'
        HardwareDependent = 'belongs to a device or driver'; Optional = 'idle unless used, nothing to gain'; Unknown = 'other software or a driver, or not known to this tool: never touched'
    }
    foreach ($s in @($table.Values | Where-Object { $_.Type -band 0xF0 } | Sort-Object Name)) {   # 0xF0: programs, not drivers
        $cat = Get-CsServiceCategory $s.Name $catalog
        $row = [ordered]@{
            Name = $s.Name; Title = "$($titles[$s.Name])"; Category = $cat.Category; Start = @{ 0 = 'Boot'; 1 = 'System'; 2 = 'Automatic'; 3 = 'Manual'; 4 = 'Disabled' }[$s.Start]
            State = $(if ($running.ContainsKey($s.Name)) { 'Running' } else { 'Stopped' })
        }
        $reason = ''
        foreach ($t in $script:Tiers) {
            $p = if ($plans[$t].ContainsKey($s.Name)) { $plans[$t][$s.Name] }
            $row[$t] = if (-not $p) { 'Leave' } else { $p.Action }
            if ($p -and $p.Why) { $reason = $p.Why }
        }
        $row['Why'] = if ($reason) { $reason } elseif ($cat.Tier) { "not needed to play; off from $($cat.Tier) on" } else { $why[$cat.Category] }
        $row['DependsOn'] = @($s.DependsOn)
        $row['NeededBy'] = @(if ($dependents.ContainsKey($s.Name)) { $dependents[$s.Name] | Where-Object { $table.ContainsKey($_) -and $table[$_].Start -ne 4 } | Sort-Object -Unique })
        [pscustomobject]$row
    }
}

function Show-CsServiceReport([object[]]$Rows) {
    Write-Step 'Services by category (S / A / E: what Safe, Aggressive and Extreme do. x = disable, . = keep or leave, - = off already)'
    $mark = @{ Disable = 'x'; Off = '-'; Keep = '.'; Leave = '.' }
    foreach ($g in @($Rows | Group-Object Category | Sort-Object Name)) {
        Write-Host "`n  $($g.Name) ($($g.Count))" -ForegroundColor Cyan
        foreach ($r in $g.Group) {
            $needed = if (@($r.NeededBy).Count) { "; needed by $(@($r.NeededBy | Select-Object -First 4) -join ', ')$(if (@($r.NeededBy).Count -gt 4) { ' ...' })" }
            Write-Host ("    {0,-36} {1,-9} {2,-7}  {3} {4} {5}  {6}{7}" -f $r.Name, $r.Start, $r.State, $mark[$r.Safe], $mark[$r.Aggressive], $mark[$r.Extreme], $r.Why, $needed)
        }
    }
}
