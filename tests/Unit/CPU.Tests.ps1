# CPU detection, the check for left-over tweaks, interrupts and the hardware report. All hardware answers are made up.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $catalog = Get-CsCatalog

    # Builds the bytes GetLogicalProcessorInformationEx returns (64-bit layout).
    function New-Relation([int]$Kind, [int]$Size, [hashtable]$Bytes, [int]$MaskAt, [uint64]$Mask, [int]$Group = 0) {
        $b = New-Object byte[] $Size
        [BitConverter]::GetBytes($Kind).CopyTo($b, 0); [BitConverter]::GetBytes($Size).CopyTo($b, 4)
        foreach ($k in $Bytes.Keys) { $v = $Bytes[$k]; if ($v -is [byte]) { $b[$k] = $v } else { [BitConverter]::GetBytes($v).CopyTo($b, [int]$k) } }
        if ($MaskAt) { [BitConverter]::GetBytes($Mask).CopyTo($b, $MaskAt); [BitConverter]::GetBytes([uint16]$Group).CopyTo($b, $MaskAt + 8) }
        , $b
    }
    function New-Core([int]$Class, [uint64]$Mask, [int]$Group = 0) { , (New-Relation 0 48 @{ 9 = [byte]$Class; 30 = [uint16]1 } 32 $Mask $Group) }
    function New-Cache([int]$Level, [double]$MB, [uint64]$Mask, [int]$Group = 0) { , (New-Relation 2 56 @{ 8 = [byte]$Level; 12 = [uint32]($MB * 1MB); 38 = [uint16]1 } 40 $Mask $Group) }
    function New-Numa { , (New-Relation 1 48 @{ 30 = [uint16]1 } 32 1) }
    # $Cores with two threads each per cache in $CacheMB.
    function New-Topology([int]$CoresPerDie, [double[]]$CacheMB) {
        $all = New-Object System.Collections.Generic.List[byte]
        $bit = 0
        foreach ($mb in $CacheMB) {
            [uint64]$die = 0
            for ($i = 0; $i -lt $CoresPerDie; $i++) { [uint64]$m = [uint64]3 -shl $bit; $die = $die -bor $m; $bit += 2; $all.AddRange([byte[]](New-Core 0 $m)); $all.AddRange([byte[]](New-Cache 2 1 $m)) }
            $all.AddRange([byte[]](New-Cache 3 $mb $die))
        }
        $all.AddRange([byte[]](New-Numa))
        , $all.ToArray()
    }
    function Get-Cpu([string]$Name, [string]$Vendor, $Bytes, [string[]]$Services = @()) {
        $script:svc = $Services; $script:bytes = $Bytes; $script:cpuName = $Name; $script:cpuVendor = $Vendor
        Mock Get-CsCpuName -ModuleName ZazzopCS2 { $script:cpuName }
        Mock Get-CsRegValue -ModuleName ZazzopCS2 { if ($Name -eq 'VendorIdentifier') { $script:cpuVendor } }
        Mock Test-Path -ModuleName ZazzopCS2 { $script:svc -contains ($LiteralPath -split '\\')[-1] }
        Mock Read-CsTopologyBytes -ModuleName ZazzopCS2 { if (-not $script:bytes) { throw 'no answer' }; , [byte[]]$script:bytes }
        Mock Get-CsFormFactor -ModuleName ZazzopCS2 { 'Desktop' }
        Mock Test-CsVirtualMachine -ModuleName ZazzopCS2 { $false }
        InModuleScope ZazzopCS2 { $script:HwCache = @{}; try { Get-CsCpu } finally { $script:HwCache = @{} } }
    }
}

Describe 'CPU detection' {
    It 'reads a 7950X3D: two dies, one with extra cache' {
        $c = Get-Cpu 'AMD Ryzen 9 7950X3D 16-Core Processor' 'AuthenticAMD' (New-Topology 8 96, 32)
        $c.Vendor | Should -Be 'AMD'
        $c.Cores | Should -Be 16
        $c.Threads | Should -Be 32
        $c.L3.SizeMB | Should -Be @(96, 32)
        $c.L3.Cores | Should -Be @(8, 8)
        $c.X3D | Should -BeTrue
        $c.DualCcdX3D | Should -BeTrue
        $c.Hybrid | Should -BeFalse
    }
    It 'knows that <Name> needs no parking for its cache' -ForEach @(
        @{ Name = 'AMD Ryzen 7 9800X3D 8-Core Processor'; Caches = @(, 96) }
        @{ Name = 'AMD Ryzen 9 9950X3D2 16-Core Processor'; Caches = 96, 96 }
    ) {
        $c = Get-Cpu $Name 'AuthenticAMD' (New-Topology 8 $Caches)
        $c.X3D | Should -BeTrue
        $c.DualCcdX3D | Should -BeFalse
    }
    It 'recognises an X3D CPU by its caches when the name is unknown' { (Get-Cpu 'AMD Eng Sample' 'AuthenticAMD' (New-Topology 8 96, 32)).DualCcdX3D | Should -BeTrue }
    It 'does not take an uneven mobile APU for an X3D' {
        $c = Get-Cpu 'AMD Ryzen AI 9 HX 370' 'AuthenticAMD' (New-Topology 4 16, 8)
        $c.X3D | Should -BeFalse
        $c.DualCcdX3D | Should -BeFalse
    }
    It 'leaves parking to AMD only with two dies and the driver' {
        (Get-Cpu 'AMD Ryzen 9 9950X' 'AuthenticAMD' (New-Topology 8 32, 32) 'AmdPpkgSvc').VendorParking | Should -BeTrue
        (Get-Cpu 'AMD Ryzen 9 9950X' 'AuthenticAMD' (New-Topology 8 32, 32)).VendorParking | Should -BeFalse
        (Get-Cpu 'AMD Ryzen 7 3700X' 'AuthenticAMD' (New-Topology 4 16, 16) 'AmdPpkgSvc').VendorParking | Should -BeFalse
    }
    It 'reads P- and E-cores' {
        $all = New-Object System.Collections.Generic.List[byte]
        0..7 | ForEach-Object { $all.AddRange([byte[]](New-Core 1 ([uint64]3 -shl (2 * $_)))) }
        16..31 | ForEach-Object { $all.AddRange([byte[]](New-Core 0 ([uint64]1 -shl $_))) }
        $all.AddRange([byte[]](New-Cache 3 36 4294967295))
        $c = Get-Cpu '13th Gen Intel(R) Core(TM) i9-13900K' 'GenuineIntel' $all.ToArray()
        $c.Hybrid | Should -BeTrue
        $c.Classes | Should -Be 2
        $c.PCores | Should -Be 8
        $c.ECores | Should -Be 16
        $c.Threads | Should -Be 32
        $c.L3[0].Cores | Should -Be 24
        $c.X3D | Should -BeFalse
    }
    It 'keeps processor groups apart on a PC with more than 64 threads' {
        $all = New-Object System.Collections.Generic.List[byte]
        foreach ($g in 0, 1) { $all.AddRange([byte[]](New-Core 0 1 $g)); $all.AddRange([byte[]](New-Cache 3 32 1 $g)) }
        $c = Get-Cpu 'x' 'AuthenticAMD' $all.ToArray()
        $c.L3.Cores | Should -Be @(1, 1)
    }
    It 'falls back to the name when Windows does not report the layout' {
        $c = Get-Cpu 'AMD Ryzen 9 7950X3D 16-Core Processor' 'AuthenticAMD' $null
        $c.Cores | Should -Be 0
        $c.DualCcdX3D | Should -BeTrue
        $c.Hybrid | Should -BeFalse
    }
    It 'survives a cut-off answer' {
        $b = [byte[]](New-Topology 8 32)
        { InModuleScope ZazzopCS2 -Parameters @{ B = [byte[]]$b[0..100] } { param($B) ConvertFrom-CsTopology $B 8 } } | Should -Not -Throw
    }
    It 'reads this PC' {
        InModuleScope ZazzopCS2 { $script:HwCache = @{} }
        $c = Get-CsCpu
        $c.Threads | Should -Be ([Environment]::ProcessorCount)
        $c.PCores + $c.ECores | Should -Be $c.Cores
    }
}

Describe 'Form factor' {
    It 'type <Type>, chassis <Chassis>, battery <Battery>: <Want>' -ForEach @(
        @{ Type = 1; Chassis = 3; Battery = $true; Want = 'Desktop' }    # a UPS
        @{ Type = 2; Chassis = 10; Battery = $true; Want = 'Laptop' }
        @{ Type = 2; Chassis = 3; Battery = $false; Want = 'Laptop' }
        @{ Type = 1; Chassis = 31; Battery = $false; Want = 'Laptop' }
        @{ Type = 0; Chassis = 2; Battery = $true; Want = 'Laptop' }
        @{ Type = 1; Chassis = 1; Battery = $false; Want = 'Desktop' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ T = $Type; X = $Chassis; B = $Battery; W = $Want } {
            param($T, $X, $B, $W)
            $script:HwCache = @{}
            Mock Get-CimInstance { [pscustomobject]@{ PCSystemType = $T } } -ParameterFilter { $ClassName -eq 'Win32_ComputerSystem' }
            Mock Get-CimInstance { [pscustomobject]@{ ChassisTypes = @([uint16]$X) } } -ParameterFilter { $ClassName -eq 'Win32_SystemEnclosure' }
            Mock Test-CsHardware { $B }
            Get-CsFormFactor | Should -Be $W
            $script:HwCache = @{}
        }
    }
    It 'counts as a laptop when Windows does not answer' {
        InModuleScope ZazzopCS2 {
            $script:HwCache = @{}
            Mock Get-CimInstance { throw 'x' }
            Get-CsFormFactor | Should -Be 'Laptop'
            $script:HwCache = @{}
        }
    }
    It 'knows a virtual machine: <M> / <N>' -ForEach @(
        @{ M = 'Microsoft Corporation'; N = 'Virtual Machine'; Want = $true }, @{ M = 'VMware, Inc.'; N = 'VMware20,1'; Want = $true }
        @{ M = 'innotek GmbH'; N = 'VirtualBox'; Want = $true }, @{ M = 'Microsoft Corporation'; N = 'Surface Pro 9'; Want = $false }
        @{ M = 'LENOVO'; N = '20TJS2MP00'; Want = $false }
    ) {
        $pc = [pscustomobject]@{ Manufacturer = $M; Model = $N }
        Mock Get-CimInstance -ModuleName ZazzopCS2 { $pc }.GetNewClosure()
        InModuleScope ZazzopCS2 { Test-CsVirtualMachine } | Should -Be $Want
    }
}

Describe 'CPU step' {
    BeforeEach {
        Mock Write-Host -ModuleName ZazzopCS2 { }
        $script:reg = @{}
        Mock Get-CsRegValue -ModuleName ZazzopCS2 { $script:reg[$Name] }
        Mock Get-CsRegState -ModuleName ZazzopCS2 { @{ Existed = $script:reg.ContainsKey($Name); Kind = 'DWord'; Value = $script:reg[$Name] } }
        function Get-Plan([hashtable]$O) { @(InModuleScope ZazzopCS2 -Parameters @{ C = $catalog; O = $O } { param($C, $O) Step-CPU $C $O }) }
    }
    It 'plans nothing on a clean Windows, on any tier' {
        $script:reg = @{ SystemResponsiveness = 20; NetworkThrottlingIndex = 10; Win32PrioritySeparation = 2 }
        foreach ($t in 'Safe', 'Aggressive', 'Extreme') { (Get-Plan @{ Tier = $t }).Count | Should -Be 0 }
        (Get-Plan @{ Tier = 'Safe'; ResetCpuTweaks = $true }).Count | Should -Be 0
    }
    It 'reports tweaks of others and changes them only when asked' {
        $script:reg = @{ NetworkThrottlingIndex = -1; Win32PrioritySeparation = 42; GlobalTimerResolutionRequests = 1; PowerThrottlingOff = 1 }
        (Get-Plan @{ Tier = 'Extreme' }).Count | Should -Be 0
        $p = Get-Plan @{ Tier = 'Safe'; ResetCpuTweaks = $true }
        $p.Entry.Name | Should -Be @('NetworkThrottlingIndex', 'Win32PrioritySeparation', 'GlobalTimerResolutionRequests', 'PowerThrottlingOff')
        $p.New.Value | Should -Be @(10, 2, 0, 0)
        foreach ($x in $p) { InModuleScope ZazzopCS2 -Parameters @{ X = $x; C = $catalog } { param($X, $C) Get-CsBlockReason $X $C } | Should -BeNullOrEmpty }
    }
    It 'does not report values that mean the same as the default' {
        $script:reg = @{ SystemResponsiveness = 0; Win32PrioritySeparation = 38 }
        InModuleScope ZazzopCS2 { @(Get-CsCpuTweaks).Count } | Should -Be 0
    }
    It 'can still restore SystemResponsiveness from a backup of an older version' {
        $e = [pscustomobject]@{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; Name = 'SystemResponsiveness'; Existed = $true; Kind = 'DWord'; Value = 20 }
        InModuleScope ZazzopCS2 -Parameters @{ E = $e; C = $catalog } { param($E, $C) Test-CsRestoreEntry 'Registry' $E $C } | Should -BeTrue
    }
}

Describe 'Interrupts' {
    It 'tells message-signaled and shared line-based interrupts apart' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsDevices { 'GPU', 'NIC', 'SMB' | ForEach-Object { [pscustomobject]@{ InstanceId = "PCI\$_"; FriendlyName = "My $_"; Class = @{ GPU = 'Display'; NIC = 'Net'; SMB = 'System' }[$_] } } }
            Mock Get-CimInstance {
                foreach ($r in @('GPU', 4294967270), @('GPU', 4294967271), @('NIC', 16), @('SMB', 16)) {
                    [pscustomobject]@{ Antecedent = [pscustomobject]@{ CimClass = [pscustomobject]@{ CimClassName = 'Win32_IRQResource' }; IRQNumber = [uint32]$r[1] }; Dependent = [pscustomobject]@{ DeviceID = "PCI\$($r[0])" } }
                }
            }
            $d = @(Get-CsInterruptDevices)
            ($d | Where-Object Name -EQ 'My GPU').Mode | Should -Be 'MSI'
            ($d | Where-Object Name -EQ 'My GPU').Count | Should -Be 2
            ($d | Where-Object Name -EQ 'My GPU').SharedWith | Should -Be 0
            ($d | Where-Object Name -EQ 'My NIC').Mode | Should -Be 'Line'
            ($d | Where-Object Name -EQ 'My NIC').SharedWith | Should -Be 1
        }
    }
}

Describe 'Hardware report' {
    It 'reads the kit speed from <Part>: <Want>' -ForEach @(
        @{ Part = 'F5-6000J3038F16G'; Want = 6000 }, @{ Part = 'CMK32GX5M2B6000C30'; Want = 6000 }, @{ Part = 'F4-3600C16-8GVKC'; Want = 3600 }
        @{ Part = 'M471A2K43DB1-CWE'; Want = $null }, @{ Part = 'KF560C36-16'; Want = $null }, @{ Part = ''; Want = $null }
    ) { InModuleScope ZazzopCS2 -Parameters @{ P = $Part } { param($P) Get-CsMemoryKitSpeed $P } | Should -Be $Want }
    It 'notices memory at <Configured> with <Speed> and <Part>: <Want>' -ForEach @(
        @{ Configured = 4800; Speed = 4800; Part = 'F5-6000J3038F16G'; Want = $true }
        @{ Configured = 6000; Speed = 4800; Part = 'F5-6000J3038F16G'; Want = $false }
        @{ Configured = 2133; Speed = 2134; Part = 'x'; Want = $false }
        @{ Configured = 2133; Speed = 3200; Part = 'x'; Want = $true }
        @{ Configured = 0; Speed = 0; Part = ''; Want = $null }
    ) {
        $m = [pscustomobject]@{ ConfiguredClockSpeed = [uint32]$Configured; Speed = [uint32]$Speed; PartNumber = $Part; Capacity = [uint64]16GB; SMBIOSMemoryType = 34 }
        Mock Get-CimInstance -ModuleName ZazzopCS2 { $m; $m }.GetNewClosure()
        $r = Get-CsMemory
        $r.BelowRated | Should -Be $Want
        $r.SizeGB | Should -Be 32
        $r.Type | Should -Be 'DDR5'
    }
    It 'survives a PC that reports nothing' {
        Mock Write-Host -ModuleName ZazzopCS2 { }
        Mock Get-CimInstance -ModuleName ZazzopCS2 { throw 'x' }
        foreach ($c in 'Get-CsPhysicalAdapters', 'Get-Partition', 'Get-CsDisplays', 'Get-CsGpus', 'Read-CsTopologyBytes') { Mock $c -ModuleName ZazzopCS2 { throw 'x' } }
        Mock Get-CsMemory -ModuleName ZazzopCS2 { [pscustomobject]@{ Modules = 0; SizeGB = 0; Type = 'RAM'; Configured = $null; Rated = $null; BelowRated = $null; Parts = @() } }
        InModuleScope ZazzopCS2 { $script:HwCache = @{} }
        { Show-CsHardwareReport } | Should -Not -Throw
        InModuleScope ZazzopCS2 { $script:HwCache = @{} }
    }
}
