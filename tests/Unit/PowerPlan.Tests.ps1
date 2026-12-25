# Power plan engine: what is planned for which CPU, and a whole round trip against a power API that lives in a hashtable.
# No test calls the real functions that write: every one of them is mocked in BeforeEach.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $catalog = Get-CsCatalog
    $own = $catalog.PowerPlan.Plan.Guid
    $balanced = $catalog.PowerPlan.Balanced
    $high = '8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c'
    $vendorPlan = '12345678-aaaa-4bbb-8ccc-1234567890ab'
    function New-Cpu([hashtable]$With = @{}) {
        $cpu = @{ Name = 'Test CPU'; Vendor = 'AMD'; Cores = 8; Threads = 16; PCores = 8; ECores = 0; Hybrid = $false; Classes = 1; L3 = @(); X3D = $false; DualCcdX3D = $false; VendorParking = $false; Laptop = $false; Virtual = $false }
        foreach ($k in $With.Keys) { $cpu[$k] = $With[$k] }
        [pscustomobject]$cpu
    }
    function Get-Alias2($Entry) { ($catalog.PowerPlan.Settings | Where-Object { $_.Guid -eq $Entry.Setting }).Alias }
}

Describe 'Power plan data' {
    It 'gives every setting a known GUID format, a range and a unique alias' {
        $catalog.PowerPlan.Settings.Alias | Group-Object | Where-Object Count -gt 1 | Should -BeNullOrEmpty
        foreach ($s in @($catalog.PowerPlan.Settings) + @($catalog.PowerPlan.Shown)) { { [guid]$s.Guid; [guid]$s.Subgroup } | Should -Not -Throw }
        foreach ($s in $catalog.PowerPlan.Settings) { $s.Min | Should -BeLessThan $s.Max }
    }
    It 'uses only known settings and allowed values in <_>' -ForEach 'LowLatency', 'MaxPerformance', 'Balanced', 'AmdX3D', 'IntelHybrid' {
        $p = $catalog.PowerPlan.Profiles[$_]
        foreach ($k in $p.Values.Keys) {
            $s = $catalog.PowerPlan.Settings | Where-Object Alias -EQ $k
            $s | Should -Not -BeNullOrEmpty -Because $k
            $p.Values[$k] | Should -BeGreaterOrEqual $s.Min
            $p.Values[$k] | Should -BeLessOrEqual $s.Max
        }
    }
    It 'can never write the setting that turns processor idle states off' { $catalog.PowerPlan.Settings.Guid | Should -Not -Contain '5d76a2ca-e8c0-402f-a133-2158492d58ad' }
    It 'leaves parking and P/E-core scheduling alone for hybrid Intel' { $catalog.PowerPlan.Profiles.IntelHybrid.Values.Keys | Where-Object { $_ -match 'CPMIN|SCHED|HETERO' } | Should -BeNullOrEmpty }
    It 'uses the Windows plan unchanged for dual-die X3D' {
        $catalog.PowerPlan.Profiles.AmdX3D.Own | Should -BeFalse
        $catalog.PowerPlan.Profiles.AmdX3D.Values.Count | Should -Be 0
    }
    It 'uses the setting GUIDs of this Windows' {
        # Read-only, on whatever PC runs the tests. ASPM is missing in some virtual machines.
        InModuleScope ZazzopCS2 -Parameters @{ D = $catalog.PowerPlan } {
            param($D)
            foreach ($s in $D.Settings | Where-Object Alias -In 'PERFEPP', 'PROCTHROTTLEMIN', 'PROCTHROTTLEMAX', 'CPMINCORES', 'PERFBOOSTMODE') { Get-CsPowerValue $D.Balanced $s.Subgroup $s.Guid | Should -Not -BeNullOrEmpty -Because $s.Alias }
            Get-CsPowerValue $D.Balanced $D.Settings[0].Subgroup '00000000-1111-2222-3333-444444444444' | Should -BeNullOrEmpty
        }
    }
}

Describe 'Which profile fits' {
    It '<Case> on <Tier>: <Want>' -ForEach @(
        @{ Case = 'plain desktop'; Cpu = @{}; Tier = 'Safe'; Want = 'Balanced' }
        @{ Case = 'plain desktop'; Cpu = @{}; Tier = 'Aggressive'; Want = 'LowLatency' }
        @{ Case = 'plain desktop'; Cpu = @{}; Tier = 'Extreme'; Want = 'MaxPerformance' }
        @{ Case = 'dual-CCD X3D'; Cpu = @{ X3D = $true; DualCcdX3D = $true }; Tier = 'Extreme'; Want = 'AmdX3D' }
        @{ Case = 'single-CCD X3D'; Cpu = @{ X3D = $true }; Tier = 'Aggressive'; Want = 'LowLatency' }
        @{ Case = 'two dies with AMD parking driver'; Cpu = @{ VendorParking = $true }; Tier = 'Extreme'; Want = 'AmdX3D' }
        @{ Case = 'hybrid Intel'; Cpu = @{ Vendor = 'Intel'; Hybrid = $true }; Tier = 'Extreme'; Want = 'IntelHybrid' }
        @{ Case = 'hybrid of another vendor'; Cpu = @{ Vendor = 'Other'; Hybrid = $true }; Tier = 'Extreme'; Want = 'Balanced' }
        @{ Case = 'unknown layout'; Cpu = @{ Cores = 0 }; Tier = 'Extreme'; Want = 'Balanced' }
        @{ Case = 'virtual machine'; Cpu = @{ Virtual = $true }; Tier = 'Extreme'; Want = 'None' }
        @{ Case = 'laptop'; Cpu = @{ Laptop = $true }; Tier = 'Extreme'; Want = 'None' }
        @{ Case = 'laptop, opt-in'; Cpu = @{ Laptop = $true }; Tier = 'Extreme'; Opt = @{ PowerPlanOnLaptop = $true }; Want = 'Balanced' }
        @{ Case = 'laptop with a profile but no opt-in'; Cpu = @{ Laptop = $true }; Tier = 'Safe'; Opt = @{ PowerProfile = 'LowLatency' }; Want = 'None' }
        @{ Case = 'explicit choice'; Cpu = @{}; Tier = 'Safe'; Opt = @{ PowerProfile = 'MaxPerformance' }; Want = 'MaxPerformance' }
        @{ Case = 'None'; Cpu = @{}; Tier = 'Extreme'; Opt = @{ PowerProfile = 'None' }; Want = 'None' }
    ) {
        $o = @{ Tier = $Tier }
        if ($Opt) { foreach ($k in $Opt.Keys) { $o[$k] = $Opt[$k] } }
        InModuleScope ZazzopCS2 -Parameters @{ Cpu = (New-Cpu $Cpu); O = $o } { param($Cpu, $O) (Select-CsPowerProfile $Cpu $O).Name } | Should -Be $Want
    }
}

Describe 'Power plan step' {
    BeforeEach {
        # The fake Windows: plans with their values, and which one is active.
        $script:pc = @{ Active = $balanced; Plans = @{} }
        foreach ($g in $balanced, $high, $vendorPlan) {
            $script:pc.Plans[$g] = @{}
            foreach ($s in $catalog.PowerPlan.Settings) { $script:pc.Plans[$g][$s.Guid] = @{ PERFEPP = 33; PERFEPP1 = 33; PERFEPP2 = 33; PERFBOOSTMODE = 2; PROCTHROTTLEMIN = 5; PROCTHROTTLEMIN1 = 5; PROCTHROTTLEMAX = 100; PROCTHROTTLEMAX1 = 100; CPMINCORES = 10; ASPM = 1 }[$s.Alias] }
        }
        $script:log = New-Object System.Collections.ArrayList
        Mock Write-Host -ModuleName ZazzopCS2 { }
        Mock Get-CsActivePowerPlan -ModuleName ZazzopCS2 { $script:pc.Active }
        Mock Test-CsPowerPlan -ModuleName ZazzopCS2 { $script:pc.Plans.ContainsKey($Plan) }
        Mock Test-CsPowerPlanFree -ModuleName ZazzopCS2 { $true }
        Mock Get-CsPowerValue -ModuleName ZazzopCS2 { $script:pc.Plans[$Plan][$Setting] }
        Mock Set-CsPowerValue -ModuleName ZazzopCS2 { [void]$script:log.Add("value $Plan"); $script:pc.Plans[$Plan][$Setting] = [long]$Value }
        Mock Copy-CsPowerPlan -ModuleName ZazzopCS2 { [void]$script:log.Add("copy $Target"); $script:pc.Plans[$Target] = $script:pc.Plans[$Source].Clone() }
        Mock Remove-CsPowerPlan -ModuleName ZazzopCS2 { if ($script:pc.Active -eq $Plan) { throw 'active' }; [void]$script:log.Add("delete $Plan"); $script:pc.Plans.Remove($Plan) }
        Mock Set-CsActivePowerPlan -ModuleName ZazzopCS2 { if (-not $script:pc.Plans.ContainsKey($Plan)) { throw 'no such plan' }; [void]$script:log.Add("activate $Plan"); $script:pc.Active = $Plan }
        $script:cpu = New-Cpu
        Mock Get-CsCpu -ModuleName ZazzopCS2 { $script:cpu }
        function Get-Plan([hashtable]$O) { @(InModuleScope ZazzopCS2 -Parameters @{ C = $catalog; O = $O } { param($C, $O) Step-PowerPlan $C $O }) }
        # The real engine and the real Restore, without the locked folder: that needs administrator rights.
        Mock Save-CsState -ModuleName ZazzopCS2 { Set-Content -LiteralPath $State.File 'x' }
        function Invoke-Step([hashtable]$O) {
            InModuleScope ZazzopCS2 -Parameters @{ C = $catalog; O = $O; D = "$TestDrive" } {
                param($C, $O, $D)
                $script:BackupDir = $D
                $state = New-CsState 'PowerPlan'
                [void](Invoke-CsStep 'PowerPlan' $state $C $O)
                $state | ConvertTo-Json -Depth 8 | ConvertFrom-Json
            }
        }
        function Undo-Step($Backup) { InModuleScope ZazzopCS2 -Parameters @{ B = $Backup; C = $catalog } { param($B, $C) Restore-CsBackup 'backup-x.json' $B $C } }
    }

    It 'creates, fills and activates our plan, and touches no other plan' {
        $before = $script:pc.Plans[$balanced].Clone()
        [void](Invoke-Step @{ Tier = 'Aggressive' })
        $script:pc.Active | Should -Be $own
        $script:log[0] | Should -Be "copy $own"
        $script:log[-1] | Should -Be "activate $own"
        @($script:log | Where-Object { $_ -like 'value*' -and $_ -ne "value $own" }) | Should -BeNullOrEmpty
        foreach ($k in $before.Keys) { $script:pc.Plans[$balanced][$k] | Should -Be $before[$k] }
        $script:pc.Plans[$own]['36687f9e-e3a5-4dbf-b1dc-15eb381c6863'] | Should -Be 0
        $script:pc.Plans[$own]['0cc5b647-c1df-4637-891a-dec35c318583'] | Should -Be 100
        $script:pc.Plans[$own]['893dee8e-2bef-41e0-89c6-b55d0929964c'] | Should -Be 5
    }
    It 'restores: old plan active first, then our plan deleted' {
        $script:pc.Active = $vendorPlan
        $b = Invoke-Step @{ Tier = 'Aggressive' }
        $script:log.Clear()
        (Undo-Step $b).Left.Count | Should -Be 0
        $script:log[0] | Should -Be "activate $vendorPlan"
        $script:log[-1] | Should -Be "delete $own"
        $script:pc.Active | Should -Be $vendorPlan
        $script:pc.Plans.ContainsKey($own) | Should -BeFalse
    }
    It 'restores two runs, newest first, to the state before the first' {
        $first = Invoke-Step @{ Tier = 'Aggressive' }
        $mid = $script:pc.Plans[$own].Clone()
        $second = Invoke-Step @{ PowerProfile = 'MaxPerformance' }
        @($second.PowerPlans).Count | Should -Be 0
        @($second.PowerActive).Count | Should -Be 0
        [void](Undo-Step $second)
        foreach ($k in $mid.Keys) { $script:pc.Plans[$own][$k] | Should -Be $mid[$k] }
        [void](Undo-Step $first)
        $script:pc.Active | Should -Be $balanced
        $script:pc.Plans.ContainsKey($own) | Should -BeFalse
    }
    It 'leaves nothing of the old profile behind when the profile changes' {
        [void](Invoke-Step @{ PowerProfile = 'MaxPerformance' })
        [void](Invoke-Step @{ PowerProfile = 'Balanced' })
        $script:pc.Plans[$own]['893dee8e-2bef-41e0-89c6-b55d0929964c'] | Should -Be 5
        $script:pc.Plans[$own]['0cc5b647-c1df-4637-891a-dec35c318583'] | Should -Be 10
        $script:pc.Plans[$own]['36687f9e-e3a5-4dbf-b1dc-15eb381c6863'] | Should -Be 25
    }
    It 'plans nothing when everything is in place' {
        [void](Invoke-Step @{ Tier = 'Aggressive' })
        (Get-Plan @{ Tier = 'Aggressive' }).Count | Should -Be 0
    }
    It 'falls back to Balanced when the old plan was deleted in the meantime' {
        $script:pc.Active = $vendorPlan
        $b = Invoke-Step @{ Tier = 'Aggressive' }
        $script:pc.Plans.Remove($vendorPlan)
        (Undo-Step $b).Left.Count | Should -Be 0
        $script:pc.Active | Should -Be $balanced
    }
    It 'can delete our plan even when it was chosen again by hand' {
        $b = Invoke-Step @{ Tier = 'Aggressive' }
        $b.PowerActive = @()
        (Undo-Step $b).Left.Count | Should -Be 0
        $script:pc.Active | Should -Be $balanced
        $script:pc.Plans.ContainsKey($own) | Should -BeFalse
    }
    It 'restores nothing and fails nothing when our plan is already gone' {
        $b = Invoke-Step @{ Tier = 'Aggressive' }
        $script:pc.Active = $balanced; $script:pc.Plans.Remove($own)
        (Undo-Step $b).Left.Count | Should -Be 0
    }
    It 'changes nothing on the PC when the copy fails half-way' {
        Mock Copy-CsPowerPlan -ModuleName ZazzopCS2 { $script:pc.Plans[$Target] = @{}; throw 'half' }
        [void](Invoke-Step @{ Tier = 'Aggressive' })
        $script:pc.Active | Should -Be $balanced
        $script:pc.Plans.ContainsKey($own) | Should -BeFalse
    }
    It 'only switches to Balanced on a dual-die X3D CPU, on every tier' {
        $script:cpu = New-Cpu @{ X3D = $true; DualCcdX3D = $true }
        $script:pc.Active = $high
        foreach ($t in 'Safe', 'Extreme') {
            $p = Get-Plan @{ Tier = $t }
            $p.Count | Should -Be 1
            $p[0].List | Should -Be 'PowerActive'
            $p[0].New | Should -Be $balanced
            $p[0].Entry.Previous | Should -Be $high
        }
        $script:pc.Active = $balanced
        (Get-Plan @{ Tier = 'Extreme' }).Count | Should -Be 0
    }
    It 'keeps a plan the user chose on Safe, unless a profile is named' {
        $script:pc.Active = $vendorPlan
        (Get-Plan @{ Tier = 'Safe' }).Count | Should -Be 0
        (Get-Plan @{ Tier = 'Safe'; PowerProfile = 'Auto' }).Count | Should -Be 0
        (Get-Plan @{ Tier = 'Safe'; PowerProfile = 'LowLatency' }).Count | Should -BeGreaterThan 0
        (Get-Plan @{ Tier = 'Aggressive' }).Count | Should -BeGreaterThan 0
    }
    It 'does not set core parking on a hybrid CPU, whatever the profile' {
        $script:cpu = New-Cpu @{ Vendor = 'Intel'; Hybrid = $true; Classes = 2 }
        $set = Get-Plan @{ PowerProfile = 'MaxPerformance' } | Where-Object List -EQ 'PowerValues' | ForEach-Object { Get-Alias2 $_.Entry }
        $set | Should -Not -Contain 'CPMINCORES'
        $set | Should -Contain 'PERFEPP1'
        $set | Should -Not -Contain 'PERFEPP2'
    }
    It 'skips a setting this Windows does not have' {
        foreach ($g in @($script:pc.Plans.Keys)) { $script:pc.Plans[$g].Remove('ee12f906-d277-404b-b6da-e5fa1a576df5') }
        Get-Plan @{ Tier = 'Aggressive' } | Where-Object List -EQ 'PowerValues' | ForEach-Object { Get-Alias2 $_.Entry } | Should -Not -Contain 'ASPM'
    }
    It 'does nothing on a laptop or when a policy chooses the plan' {
        $script:cpu = New-Cpu @{ Laptop = $true }
        (Get-Plan @{ Tier = 'Extreme' }).Count | Should -Be 0
        $script:cpu = New-Cpu
        Mock Test-CsPowerPlanFree -ModuleName ZazzopCS2 { $false }
        (Get-Plan @{ Tier = 'Extreme' }).Count | Should -Be 0
    }
    It 'refuses a profile name it does not know' { { Get-Plan @{ PowerProfile = 'Turbo' } } | Should -Throw '*Unknown power profile*' }
    It 'is not blocked by the FACEIT guard' {
        foreach ($x in Get-Plan @{ Tier = 'Extreme' }) { InModuleScope ZazzopCS2 -Parameters @{ X = $x; C = $catalog } { param($X, $C) Get-CsBlockReason $X $C } | Should -BeNullOrEmpty }
    }
}

Describe 'What Restore accepts' {
    It '<List> <Case>: <Ok>' -ForEach @(
        @{ List = 'PowerPlans'; Case = 'our plan'; Entry = @{ Plan = 'OWN' }; Ok = $true }
        @{ List = 'PowerPlans'; Case = 'Balanced'; Entry = @{ Plan = '381b4222-f694-41f0-9685-ff5bb260df2e' }; Ok = $false }
        @{ List = 'PowerPlans'; Case = 'no plan'; Entry = @{ Plan = $null }; Ok = $false }
        @{ List = 'PowerValues'; Case = 'a setting of ours'; Entry = @{ Plan = 'OWN'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Setting = '36687f9e-e3a5-4dbf-b1dc-15eb381c6863'; Ac = 33 }; Ok = $true }
        @{ List = 'PowerValues'; Case = 'another plan'; Entry = @{ Plan = '381b4222-f694-41f0-9685-ff5bb260df2e'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Setting = '36687f9e-e3a5-4dbf-b1dc-15eb381c6863'; Ac = 33 }; Ok = $false }
        @{ List = 'PowerValues'; Case = 'idle states off'; Entry = @{ Plan = 'OWN'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Setting = '5d76a2ca-e8c0-402f-a133-2158492d58ad'; Ac = 1 }; Ok = $false }
        @{ List = 'PowerValues'; Case = 'a value out of range'; Entry = @{ Plan = 'OWN'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Setting = '36687f9e-e3a5-4dbf-b1dc-15eb381c6863'; Ac = 101 }; Ok = $false }
        @{ List = 'PowerValues'; Case = 'a value that is no number'; Entry = @{ Plan = 'OWN'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Setting = '36687f9e-e3a5-4dbf-b1dc-15eb381c6863'; Ac = '1; calc' }; Ok = $false }
        @{ List = 'PowerActive'; Case = 'a plan'; Entry = @{ Previous = '8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c' }; Ok = $true }
        @{ List = 'PowerActive'; Case = 'text'; Entry = @{ Previous = '..\8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c' }; Ok = $false }
        @{ List = 'PowerActive'; Case = 'nothing'; Entry = @{ Previous = '' }; Ok = $false }
    ) {
        $e = $Entry.Clone()
        if ($e.Plan -eq 'OWN') { $e.Plan = $own }
        InModuleScope ZazzopCS2 -Parameters @{ L = $List; E = [pscustomobject]$e; C = $catalog } { param($L, $E, $C) Test-CsRestoreEntry $L $E $C } | Should -Be $Ok
    }
}
