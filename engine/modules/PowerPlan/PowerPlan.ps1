# Power plan. Reads modules\PowerPlan\PowerPlan.psd1, picks a performance profile for this CPU and activates it.
#  * Only the plan "Zazzop CS2" (fixed GUID, a copy of Balanced) is ever written to or deleted. The user's plans stay as they are.
#  * Only plugged-in (AC) values. Laptops are left alone unless -PowerPlanOnLaptop asks for it.
#  * Idle states (C-states) are never touched.
Register-CsStep 'PowerPlan' 70 'Power plan for this CPU'

# ---------------------------------------------------------------- change types
# Restore goes through the types backwards: first the old plan is active again, then values are put back, then our plan is deleted.
Register-CsChangeType 'PowerPlans' -Apply {
    param($Entry, $New)
    try { Copy-CsPowerPlan $New.Source $Entry.Plan $New.Name $New.Text }
    catch {
        # Made, but not finished: the PC has to be as before.
        if (Test-CsPowerPlan $Entry.Plan) { try { Remove-CsPowerPlan $Entry.Plan } catch { Write-Verbose "Half-made plan: $(Get-CsErrorText $_)" } }
        throw
    }
} -Restore {
    param($Entry)
    if (-not (Test-CsPowerPlan $Entry.Plan)) { return 'Gone' }
    # Somebody chose our plan by hand after the run. Windows does not delete the active plan.
    if ((Get-CsActivePowerPlan) -eq (ConvertTo-CsGuid $Entry.Plan)) { Set-CsActivePowerPlan $script:BalancedPlan }
    Remove-CsPowerPlan $Entry.Plan
    'Done'
} -Validate {
    param($Entry, $Catalog)
    "$($Entry.Plan)" -eq $Catalog.PowerPlan.Plan.Guid
} -Text { param($Entry) "power plan $($Entry.Plan)" } -View { 'does not exist'; "$($args[1].Name)" }

Register-CsChangeType 'PowerValues' -Apply {
    param($Entry, $New)
    if (-not (Test-CsPowerPlan $Entry.Plan)) { throw 'the power plan does not exist' }
    Set-CsPowerValue $Entry.Plan $Entry.Subgroup $Entry.Setting ([uint32]$New)
} -Restore {
    param($Entry)
    if (-not (Test-CsPowerPlan $Entry.Plan)) { return 'Gone' }
    if ((Get-CsPowerValue $Entry.Plan $Entry.Subgroup $Entry.Setting) -ne [long]$Entry.Ac) { Set-CsPowerValue $Entry.Plan $Entry.Subgroup $Entry.Setting ([uint32]$Entry.Ac) }
    'Done'
} -Validate {
    param($Entry, $Catalog)
    if ("$($Entry.Plan)" -ne $Catalog.PowerPlan.Plan.Guid -or "$($Entry.Ac)" -notmatch '^\d{1,3}$') { return $false }
    @($Catalog.PowerPlan.Settings | Where-Object { $_.Subgroup -eq "$($Entry.Subgroup)" -and $_.Guid -eq "$($Entry.Setting)" -and [int]$Entry.Ac -ge $_.Min -and [int]$Entry.Ac -le $_.Max }).Count -eq 1
} -Text { param($Entry) "power setting $($Entry.Setting)" } -View { param($Entry, $New) "$($Entry.Ac)"; "$New" }

# Only selects a plan that already exists on the PC; it cannot change one.
Register-CsChangeType 'PowerActive' -Apply {
    param($Entry, $New)
    if ($New -ne $Entry.Previous) { Set-CsActivePowerPlan $New }
} -Restore {
    param($Entry)
    if (Test-CsPowerPlan $Entry.Previous) {
        if ((Get-CsActivePowerPlan) -ne (ConvertTo-CsGuid $Entry.Previous)) { Set-CsActivePowerPlan $Entry.Previous }
        return 'Done'
    }
    Set-CsActivePowerPlan $script:BalancedPlan   # the old plan was deleted in the meantime
    'Gone'
} -Validate {
    param($Entry)
    "$($Entry.Previous)" -match '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
} -Text { 'active power plan' } -View { param($Entry, $New) "$($Entry.Previous)"; "$New" }

# In every Windows; also used by Restore, which has no catalog.
$script:BalancedPlan = '381b4222-f694-41f0-9685-ff5bb260df2e'

# ---------------------------------------------------------------- which profile
# Returns Name (a key of PowerPlan.psd1 Profiles, or None) and Why. $Cpu: Get-CsCpu. Decides from the CPU and the tier alone.
function Select-CsPowerProfile($Cpu, $O) {
    $pick = { param($Name, $Why) [pscustomobject]@{ Name = $Name; Why = $Why } }
    $asked = if (Test-CsOption $O 'PowerProfile') { "$($O['PowerProfile'])" } else { 'Auto' }
    if ($asked -eq 'None') { return & $pick 'None' 'you asked for it' }
    if ($Cpu.Laptop -and -not (Test-CsOption $O 'PowerPlanOnLaptop')) { return & $pick 'None' 'laptop: heat, fan and battery tuning of the maker stay in charge (opt-in: -PowerPlanOnLaptop)' }
    if ($asked -ne 'Auto') { return & $pick $asked 'you asked for it' }
    if ($Cpu.Virtual) { return & $pick 'None' 'virtual machine: the host decides about power' }
    if ($Cpu.DualCcdX3D) { return & $pick 'AmdX3D' 'two dies with different caches: Windows has to park one while you play' }
    if ($Cpu.VendorParking) { return & $pick 'AmdX3D' "two dies and AMD's core parking driver" }
    if ($Cpu.Hybrid) {
        if ($Cpu.Vendor -eq 'Intel') { return & $pick 'IntelHybrid' 'Intel CPU with P- and E-cores' }
        return & $pick 'Balanced' 'CPU with two kinds of cores'
    }
    if (-not $Cpu.Cores) { return & $pick 'Balanced' 'the CPU layout could not be read' }
    if ($Cpu.Laptop -or -not (Test-CsTier $O 'Aggressive')) { return & $pick 'Balanced' 'mildest profile' }
    if (Test-CsTier $O 'Extreme') { return & $pick 'MaxPerformance' 'desktop CPU with one kind of core' }
    & $pick 'LowLatency' 'desktop CPU with one kind of core'
}

# What our plan has to contain for a profile: one line per setting this Windows and this CPU have.
# A setting the profile does not name gets the value of Balanced, so that switching profiles leaves nothing behind.
function Get-CsPowerTarget($Data, [string]$ProfileName, $Cpu) {
    $values = $Data.Profiles[$ProfileName].Values
    foreach ($s in $Data.Settings) {
        if ($Cpu.Classes -and $s.ContainsKey('Class') -and $s.Class -ge $Cpu.Classes) { continue }
        $base = Get-CsPowerValue $Data.Balanced $s.Subgroup $s.Guid
        if ($null -eq $base) { continue }
        $want = $base
        if ($values.ContainsKey($s.Alias) -and -not ($Cpu.Hybrid -and $s.ContainsKey('OneKind') -and $s.OneKind)) { $want = $values[$s.Alias] }
        [pscustomobject]@{ Setting = $s; Balanced = [long]$base; Value = [long]$want }
    }
}

function Step-PowerPlan($C, $O) {
    Write-Step 'Power plan'
    $data = $C.PowerPlan
    if ((Test-CsOption $O 'PowerProfile') -and @('Auto', 'None') + @($data.Profiles.Keys) -notcontains $O['PowerProfile']) {
        throw "Unknown power profile '$($O['PowerProfile'])'. There are: Auto, None, $(@($data.Profiles.Keys | Sort-Object) -join ', ')"
    }
    $cpu = Get-CsCpu
    $choice = Select-CsPowerProfile $cpu $O
    if ($choice.Name -eq 'None') { Write-Skip "left as it is: $($choice.Why)"; return }
    if (-not (Test-CsPowerPlanFree)) { Write-Skip 'left as it is: a policy of your organisation chooses the power plan'; return }
    if (-not (Test-CsPowerPlan $data.Balanced)) { Write-Skip 'left as it is: this Windows has no Balanced plan to start from'; return }

    $active = Get-CsActivePowerPlan
    $own = $data.Plan.Guid
    $explicit = (Test-CsOption $O 'PowerProfile') -and $O['PowerProfile'] -ne 'Auto'
    # Safe Competitive replaces only Balanced. Another plan is somebody's choice, except where it would break X3D parking.
    if (-not $explicit -and -not (Test-CsTier $O 'Aggressive') -and $active -notin $data.Balanced, $own -and $choice.Name -ne 'AmdX3D') {
        Write-Skip "left as it is: you use a plan of your own choice ($active). -PowerProfile $($choice.Name) replaces it"; return
    }
    $def = $data.Profiles[$choice.Name]
    Write-Host "  Profile: $($choice.Name) ($($choice.Why))" -ForegroundColor White
    Write-Host "  $($def.Text)"
    if ($explicit -and $cpu.DualCcdX3D -and $def.Own) { Write-Bad "This CPU needs core parking to keep games on the die with the extra cache. $($choice.Name) can break that; AmdX3D is the fitting profile." }

    $target = $data.Balanced
    if ($def.Own) {
        $target = $own
        $exists = Test-CsPowerPlan $own
        if (-not $exists) {
            New-CsChange 'PowerPlans' ([pscustomobject]@{ Plan = $own }) "create the power plan '$($data.Plan.Name)' from Balanced" @{ Source = $data.Balanced; Name = $data.Plan.Name; Text = $data.Plan.Text }
        }
        foreach ($t in @(Get-CsPowerTarget $data $choice.Name $cpu)) {
            $s = $t.Setting
            $now = if ($exists) { Get-CsPowerValue $own $s.Subgroup $s.Guid } else { $t.Balanced }
            if ($now -eq $t.Value) { continue }
            $entry = [pscustomobject]@{ Plan = $own; Subgroup = $s.Subgroup; Setting = $s.Guid; Ac = $now }
            New-CsChange 'PowerValues' $entry "$($data.Plan.Name): $($s.Label): $now -> $($t.Value)" $t.Value
        }
    }
    if ($active -ne $target) {
        New-CsChange 'PowerActive' ([pscustomobject]@{ Previous = $active }) "activate the power plan '$(if ($def.Own) { $data.Plan.Name } else { 'Balanced' })' (now: $(Get-CsPowerPlanLabel $data $active))" $target
    } else { Write-Skip "'$(if ($def.Own) { $data.Plan.Name } else { 'Balanced' })' is already the active plan" }
}

# English for the plans every Windows has, so that logs read the same everywhere; otherwise the GUID.
function Get-CsPowerPlanLabel($Data, [string]$Plan) {
    if ($Plan -eq $Data.Plan.Guid) { $Data.Plan.Name } elseif ($Data.Known.ContainsKey($Plan)) { $Data.Known[$Plan] } else { $Plan }
}

# ---------------------------------------------------------------- report
function Get-CsPowerReport {
    <# Plans, the active one's values, and the profile that fits. Read-only, no administrator rights needed. #>
    [CmdletBinding()] param([hashtable]$Options = @{})
    $data = (Get-CsCatalog).PowerPlan
    $active = Get-CsActivePowerPlan
    $mode = Get-CsPowerMode
    $cpu = Get-CsCpu
    $values = foreach ($s in @($data.Settings) + @($data.Shown)) {
        $ac = Get-CsPowerValue $active $s.Subgroup $s.Guid
        if ($null -eq $ac) { continue }
        [pscustomobject]@{
            Setting = $s.Alias; Meaning = $s.Label; PluggedIn = $ac
            Battery = Get-CsPowerValue $active $s.Subgroup $s.Guid -Battery
            Balanced = Get-CsPowerValue $data.Balanced $s.Subgroup $s.Guid
        }
    }
    [pscustomobject]@{
        Plans = @(Get-CsPowerPlans); Active = $active; ActiveName = Get-CsPowerPlanLabel $data $active
        Mode = $(if ($mode.Mode -and $data.Modes.ContainsKey($mode.Mode)) { $data.Modes[$mode.Mode] } else { $mode.Mode })
        ModernStandby = $mode.ModernStandby; Values = @($values); Fitting = Select-CsPowerProfile $cpu $Options
        PolicyLocked = -not (Test-CsPowerPlanFree)
    }
}

function Show-CsPowerReport {
    <# Prints Get-CsPowerReport. Changes nothing. #>
    [CmdletBinding()] param([hashtable]$Options = @{})
    $r = Get-CsPowerReport -Options $Options
    Write-Step 'Power plans'
    foreach ($p in $r.Plans) { Write-Host "  $(if ($p.Active) { '*' } else { ' ' }) $($p.Guid)  $($p.Name)" -ForegroundColor $(if ($p.Active) { 'White' } else { 'Gray' }) }
    Write-Host "  Power mode: $(if ($r.Mode) { $r.Mode } else { 'not reported' })"
    if ($r.ModernStandby) { Write-Host '  Modern Standby PC: Windows usually lists only Balanced here. That is normal.' }
    if ($r.PolicyLocked) { Write-Bad 'A policy chooses the power plan on this PC.' }
    Write-Step "Values of the active plan ($($r.ActiveName))"
    Write-Host ('  {0,-17} {1,10} {2,10} {3,10}  {4}' -f 'Setting', 'plugged in', 'battery', 'Balanced', 'Meaning')
    foreach ($v in $r.Values) { Write-Host ('  {0,-17} {1,10} {2,10} {3,10}  {4}' -f $v.Setting, $v.PluggedIn, $v.Battery, $v.Balanced, $v.Meaning) }
    if (@($r.Values | Where-Object { $_.Setting -eq 'IDLEDISABLE' -and $_.PluggedIn }).Count) {
        Write-Bad 'Processor idle states are off in this plan. That costs boost clock and a lot of power, and this tool did not do it.'
    }
    Write-Step 'Fitting profile'
    Write-Host "  $($r.Fitting.Name): $($r.Fitting.Why)"
}
