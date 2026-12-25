# Power plan data. How to read it: a profile lists the values it wants for plugged-in (AC) operation. Battery values are never written.
# Every value is one that Windows itself uses in "Best performance" mode or in its High performance plan; docs\CPU_POWER.md
# has the reasons, sources and the settings that were rejected.
@{
    # Our own plan is a copy of the user's Balanced plan under a fixed GUID. It is the only plan this tool writes to or deletes.
    # Copied from Balanced on every PC: that also works on Modern Standby, where Windows hides the other plans, and vendor
    # tuning for Balanced (Intel and AMD PPM packages, Game Mode) stays in effect for everything a profile does not name.
    Plan = @{
        Guid = 'f68def3d-5921-4cc4-a535-9e824b43e1b1'
        Name = 'Zazzop CS2'
        Text = 'Made by Zazzop CS2 Optimizations from your Balanced plan. Restore removes it.'
    }

    # https://learn.microsoft.com/windows/win32/power/power-setting-guids (built-in plans), power modes:
    # https://learn.microsoft.com/windows-hardware/customize/desktop/customize-power-slider
    Balanced = '381b4222-f694-41f0-9685-ff5bb260df2e'
    Known = @{
        '381b4222-f694-41f0-9685-ff5bb260df2e' = 'Balanced'
        '8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c' = 'High performance'
        'a1841308-3541-4fab-bc81-f71556f20b4a' = 'Power saver'
        'e9a42b02-d5df-448d-aa00-03f14749eb61' = 'Ultimate Performance'
    }
    Modes = @{
        '00000000-0000-0000-0000-000000000000' = 'Balanced'
        '961cc777-2547-4f9d-8174-7d86181b8a7a' = 'Best power efficiency'
        '3af9b8d9-7c97-431d-ad78-34a8bfea439f' = 'Better performance'
        'ded574b5-45a0-4f42-8737-46345c09c238' = 'Best performance'
    }

    # Everything a profile may set. Alias: the powercfg name, only used as a label. OneKind: skipped on a CPU with P- and E-cores.
    # Class: only on a CPU that has cores of this efficiency class.
    Settings = @(
        @{ Alias = 'PERFEPP';          Label = 'energy preference (0 = speed, 100 = saving)'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '36687f9e-e3a5-4dbf-b1dc-15eb381c6863'; Min = 0; Max = 100 }
        @{ Alias = 'PERFEPP1';         Label = 'energy preference, efficiency class 1'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '36687f9e-e3a5-4dbf-b1dc-15eb381c6864'; Min = 0; Max = 100; Class = 1 }
        @{ Alias = 'PERFEPP2';         Label = 'energy preference, efficiency class 2'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '36687f9e-e3a5-4dbf-b1dc-15eb381c6865'; Min = 0; Max = 100; Class = 2 }
        @{ Alias = 'PERFBOOSTMODE';    Label = 'turbo mode (2 = aggressive)'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = 'be337238-0d82-4146-a960-4f3749d470c7'; Min = 0; Max = 6 }
        @{ Alias = 'PROCTHROTTLEMIN';  Label = 'minimum processor state %'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '893dee8e-2bef-41e0-89c6-b55d0929964c'; Min = 0; Max = 100 }
        @{ Alias = 'PROCTHROTTLEMIN1'; Label = 'minimum processor state %, efficiency class 1'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '893dee8e-2bef-41e0-89c6-b55d0929964d'; Min = 0; Max = 100; Class = 1 }
        @{ Alias = 'PROCTHROTTLEMAX';  Label = 'maximum processor state %'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = 'bc5038f7-23e0-4960-96da-33abaf5935ec'; Min = 0; Max = 100 }
        @{ Alias = 'PROCTHROTTLEMAX1'; Label = 'maximum processor state %, efficiency class 1'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = 'bc5038f7-23e0-4960-96da-33abaf5935ed'; Min = 0; Max = 100; Class = 1 }
        @{ Alias = 'CPMINCORES';       Label = 'cores that are never parked %'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '0cc5b647-c1df-4637-891a-dec35c318583'; Min = 0; Max = 100; OneKind = $true }
        @{ Alias = 'ASPM';             Label = 'PCI Express link power saving (0 = off)'; Subgroup = '501a4d13-42af-4429-9fd1-a8218c268e20'; Guid = 'ee12f906-d277-404b-b6da-e5fa1a576df5'; Min = 0; Max = 2 }
    )

    # Only read, for scripts\PowerPlan.ps1. IDLEDISABLE = 1 would mean that somebody turned C-states off.
    Shown = @(
        @{ Alias = 'IDLEDISABLE';   Label = 'processor idle states off (0 = normal)'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '5d76a2ca-e8c0-402f-a133-2158492d58ad' }
        @{ Alias = 'CPMINCORES1';   Label = 'cores that are never parked %, efficiency class 1'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '0cc5b647-c1df-4637-891a-dec35c318584' }
        @{ Alias = 'SCHEDPOLICY';   Label = 'P- and E-core scheduling (5 = automatic)'; Subgroup = '54533251-82be-4824-96c1-47b60b740d00'; Guid = '93b8b6dc-0698-4d1c-9ee4-0644e900c85d' }
        @{ Alias = 'USB suspend';   Label = 'USB selective suspend (1 = on)'; Subgroup = '2a737441-1930-4402-8d77-b2bebba308a3'; Guid = '48e6b7a6-50f5-4782-a5d4-53bb8f07e226' }
        @{ Alias = 'Wi-Fi saving';  Label = 'wireless adapter power saving (0 = off)'; Subgroup = '19cbb8fa-5279-450e-9fac-8a3d5fedd0c1'; Guid = '12bbebe6-58d6-4636-95bb-3217ef867c1a' }
        @{ Alias = 'VIDEOIDLE';     Label = 'display off after (s, 0 = never)'; Subgroup = '7516b95f-f776-4464-8c53-06167f40cc99'; Guid = '3c0bc021-c8a8-4e07-a973-6b14cbcb2b7e' }
        @{ Alias = 'STANDBYIDLE';   Label = 'sleep after (s, 0 = never)'; Subgroup = '238c9fa8-0aad-41ed-83f4-97be242c8f20'; Guid = '29f6c1db-86da-48c5-9fdb-f2b67b1f44da' }
        @{ Alias = 'HIBERNATEIDLE'; Label = 'hibernate after (s, 0 = never)'; Subgroup = '238c9fa8-0aad-41ed-83f4-97be242c8f20'; Guid = '9d7815a6-7ee4-497e-8888-515a05f02364' }
    )

    # Own = $false: the profile is Windows' own Balanced plan, unchanged.
    Profiles = @{
        Balanced = @{
            Own = $true
            Text = 'Balanced with the energy preference of the Windows "Best performance" mode. Cores still clock down when idle.'
            Values = @{ PERFEPP = 25; PERFEPP1 = 25; PERFEPP2 = 25; PROCTHROTTLEMAX = 100; PROCTHROTTLEMAX1 = 100 }
        }
        LowLatency = @{
            Own = $true
            Text = 'Fastest clock ramp, no parked cores, PCI Express links stay awake. Cores still clock down when idle.'
            Values = @{ PERFEPP = 0; PERFEPP1 = 0; PERFEPP2 = 0; PERFBOOSTMODE = 2; PROCTHROTTLEMAX = 100; PROCTHROTTLEMAX1 = 100; CPMINCORES = 100; ASPM = 0 }
        }
        MaxPerformance = @{
            Own = $true
            Text = 'LowLatency plus a minimum processor state of 100%. More heat and power all the time, which can lower the boost clock.'
            Values = @{ PERFEPP = 0; PERFEPP1 = 0; PERFEPP2 = 0; PERFBOOSTMODE = 2; PROCTHROTTLEMIN = 100; PROCTHROTTLEMIN1 = 100; PROCTHROTTLEMAX = 100; PROCTHROTTLEMAX1 = 100; CPMINCORES = 100; ASPM = 0 }
        }
        IntelHybrid = @{
            Own = $true
            Text = 'Energy preference of "Best performance", PCI Express links stay awake. Core parking and P/E-core scheduling stay with Windows and Thread Director.'
            Values = @{ PERFEPP = 25; PERFEPP1 = 25; PERFEPP2 = 25; PROCTHROTTLEMAX = 100; PROCTHROTTLEMAX1 = 100; ASPM = 0 }
        }
        WindowsBalanced = @{
            Own = $false
            Text = 'The unchanged Balanced plan of Windows.'
            Values = @{}
        }
        AmdX3D = @{
            Own = $false
            Text = 'The unchanged Balanced plan of Windows. AMD tunes core parking for exactly this plan, and the second die has to be able to park.'
            Values = @{}
        }
    }
}
