# GPU step: detection, opt-in rule, preview and restore coverage. Hardware and registry writes are mocked.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $cfg = Get-CsCatalog
}

Describe 'GPU detection' {
    It 'recognises <Vendor> from <Id>' -ForEach @(
        @{ Id = 'PCI\VEN_10DE&DEV_2684&SUBSYS_889D1043&REV_A1\4&1'; Name = 'NVIDIA GeForce RTX 4090'; Vendor = 'NVIDIA'; Discrete = $true }
        @{ Id = 'PCI\VEN_1002&DEV_744C&SUBSYS_0&REV_C8\6&1'; Name = 'AMD Radeon RX 7900 XTX'; Vendor = 'AMD'; Discrete = $true }
        @{ Id = 'PCI\VEN_1002&DEV_164E&SUBSYS_0&REV_C1\4&2'; Name = 'AMD Radeon(TM) Graphics'; Vendor = 'AMD'; Discrete = $false }
        @{ Id = 'PCI\VEN_1002&DEV_15BF&SUBSYS_0&REV_C1\4&2'; Name = 'AMD Radeon 780M Graphics'; Vendor = 'AMD'; Discrete = $false }
        @{ Id = 'pci\ven_8086&dev_4680&subsys_0&rev_0c\3&1'; Name = 'Intel(R) UHD Graphics 770'; Vendor = 'Intel'; Discrete = $false }
        @{ Id = 'PCI\VEN_8086&DEV_E20B&SUBSYS_0&REV_00\6&1'; Name = 'Intel(R) Arc(TM) B580 Graphics'; Vendor = 'Intel'; Discrete = $true }
        @{ Id = 'PCI\VEN_8086&DEV_64A0&SUBSYS_0&REV_04\3&1'; Name = 'Intel(R) Arc(TM) 140V GPU'; Vendor = 'Intel'; Discrete = $false }
        @{ Id = 'PCI\VEN_15AD&DEV_0405&SUBSYS_0&REV_00\3&1'; Name = 'VMware SVGA 3D'; Vendor = 'Other'; Discrete = $null }
    ) {
        $sample = [pscustomobject]@{ Name = $Name; PNPDeviceID = $Id; DriverVersion = '1.2.3.4'; DriverDate = [datetime]'2026-10-05'; AdapterRAM = [uint32]1GB }
        Mock Get-CimInstance -ModuleName ZazzopCS2 { $sample }.GetNewClosure()
        Mock Get-CsRegValue -ModuleName ZazzopCS2 { $null }
        $g = @(Get-CsGpus)
        $g.Count | Should -Be 1
        $g[0].Vendor | Should -Be $Vendor
        $g[0].IsDiscrete | Should -Be $Discrete
        $g[0].DriverDate | Should -Be '2026-10-05'
        $g[0].AdapterRamGB | Should -Be 1
    }
    It 'returns both GPUs of a hybrid laptop' {
        Mock Get-CimInstance -ModuleName ZazzopCS2 {
            foreach ($id in 'PCI\VEN_8086&DEV_A7A0\3&1', 'PCI\VEN_10DE&DEV_28E0\4&1') { [pscustomobject]@{ Name = 'GPU'; PNPDeviceID = $id; DriverVersion = '1'; DriverDate = $null; AdapterRAM = $null } }
        }
        Mock Get-CsRegValue -ModuleName ZazzopCS2 { $null }
        @(Get-CsGpus).Vendor | Should -Be @('Intel', 'NVIDIA')
    }
    It 'reads the full memory size when the driver reports it' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { if ($Name -eq 'Driver') { '{4d36e968-e325-11ce-bfc1-08002be10318}\0000' } else { [long]24GB } }
            Get-CsGpuMemoryGB 'PCI\VEN_10DE\1' ([uint32]4293918720) | Should -Be 24
        }
    }
    It 'returns nothing for <Case>' -ForEach @(
        @{ Case = 'the basic display adapter'; Id = 'ROOT\BASICDISPLAY\0000' }
        @{ Case = 'a Hyper-V VM'; Id = 'VMBUS\{DA0A7802-E377-4AAC-8E77-0558EB1073F8}\1' }
        @{ Case = 'a Microsoft PCI adapter'; Id = 'PCI\VEN_1414&DEV_008E\1' }
        @{ Case = 'an adapter without an ID'; Id = $null }
        @{ Case = 'no adapter at all'; Id = 'none' }
    ) {
        $id = $Id
        Mock Get-CimInstance -ModuleName ZazzopCS2 { if ($id -ne 'none') { [pscustomobject]@{ Name = 'x'; PNPDeviceID = $id; DriverVersion = $null; DriverDate = $null; AdapterRAM = $null } } }.GetNewClosure()
        { Get-CsGpus } | Should -Not -Throw
        @(Get-CsGpus).Count | Should -Be 0
    }
    It 'reads the state on this PC without error' {
        { Get-CsGpuState } | Should -Not -Throw
    }
}

Describe 'GPU step' {
    BeforeAll {
        function Invoke-TestGpuStep([hashtable]$Options, $Supported, $Enabled, [int]$GpuCount = 1) {
            InModuleScope ZazzopCS2 -Parameters @{ Options = $Options; Supported = $Supported; Enabled = $Enabled; GpuCount = $GpuCount } {
                param($Options, $Supported, $Enabled, $GpuCount)
                $gpu = [pscustomobject]@{ Name = 'GPU'; Vendor = 'NVIDIA'; DriverVersion = '1'; DriverDate = $null; IsDiscrete = $true }
                $state = [pscustomobject]@{ HagsSupported = $Supported; HagsEnabled = $Enabled; HwSchMode = $null; OverlayTestMode = $null; MpoDisabled = $false }
                Mock Get-CsGpus { if ($GpuCount) { $gpu } }.GetNewClosure()
                Mock Get-CsGpuState { $state }.GetNewClosure()
                Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
                Mock Write-Host { }
                Step-GPU (Get-CsCatalog) $Options
            }
        }
    }
    It 'changes nothing without an opt-in switch' {
        Invoke-TestGpuStep @{} $true $false | Should -BeNullOrEmpty
    }
    It 'turns GPU scheduling on when asked and supported' {
        $c = @(Invoke-TestGpuStep @{ Hags = $true } $true $false)
        $c.Count | Should -Be 1
        $c[0].Entry.Name | Should -Be 'HwSchMode'
        $c[0].New.Value | Should -Be 2
        $c[0].Text | Should -Match 'needs a reboot'
    }
    It 'changes nothing when <Case>' -ForEach @(
        @{ Case = 'the GPU does not support it'; Supported = $false; Enabled = $false; Count = 1 }
        @{ Case = 'support is unknown'; Supported = $null; Enabled = $null; Count = 1 }
        @{ Case = 'it is already on'; Supported = $true; Enabled = $true; Count = 1 }
        @{ Case = 'there is no GPU'; Supported = $true; Enabled = $false; Count = 0 }
    ) {
        Invoke-TestGpuStep @{ Hags = $true } $Supported $Enabled $Count | Should -BeNullOrEmpty
    }
}

Describe 'GPU profile and restore' {
    It 'every GPU setting is opt-in and complete' {
        foreach ($s in $cfg.GPU.Settings) {
            foreach ($k in 'Label', 'Option', 'Needs', 'Active', 'Reboot', 'Path', 'Name', 'Kind', 'Value') { $s.ContainsKey($k) | Should -BeTrue -Because "$($s.Name) needs $k" }
        }
    }
    It 'Restore accepts every GPU setting' {
        InModuleScope ZazzopCS2 {
            $p = Get-CsCatalog
            foreach ($s in $p.GPU.Settings) {
                Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = $s.Path; Name = $s.Name; Existed = $false; Kind = $null; Value = $null }) $p | Should -BeTrue -Because $s.Name
                Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = $s.Path; Name = $s.Name; Existed = $true; Kind = $s.Kind; Value = 1 }) $p | Should -BeTrue -Because $s.Name
            }
        }
    }
    It 'Restore rejects other values in the graphics driver key' {
        InModuleScope ZazzopCS2 {
            $p = Get-CsCatalog
            Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers'; Name = 'TdrLevel'; Existed = $true; Kind = 'DWord'; Value = 0 }) $p | Should -BeFalse
        }
    }
    It 'touches no FACEIT-checked, debugging, power or per-app key' {
        foreach ($s in $cfg.GPU.Settings) {
            "$($s.Path)\$($s.Name)" | Should -Not -Match 'DeviceGuard|HypervisorEnforced|SecureBoot|CI\\Config|Tdr|Power|UserGpuPreferences|OverlayTestMode|\\Class\\'
        }
    }
}

Describe 'GPU driver version in the format of the vendor' {
    It '<Vendor> <Version> is <Expected>' -ForEach @(
        @{ Vendor = 'NVIDIA'; Version = '32.0.15.6094'; Expected = '560.94' }
        @{ Vendor = 'NVIDIA'; Version = '32.0.16.2147'; Expected = '621.47' }
        @{ Vendor = 'NVIDIA'; Version = '31.0.15.71'; Expected = '500.71' }
        @{ Vendor = 'NVIDIA'; Version = '1.2'; Expected = $null }
        @{ Vendor = 'Intel'; Version = '32.0.101.6876'; Expected = '101.6876' }
        @{ Vendor = 'Intel'; Version = '10.18.15.4256'; Expected = $null }
        @{ Vendor = 'Other'; Version = '1.2.3.4'; Expected = $null }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ V = $Vendor; N = $Version; E = $Expected } { param($V, $N, $E) ConvertTo-CsVendorVersion $V $N '' | Should -Be $E }
    }
    It 'takes the Adrenalin version from the driver key, and says nothing without one' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { '24.6.1' }
            ConvertTo-CsVendorVersion 'AMD' '32.0.11021.1011' 'HKLM:\x' | Should -Be '24.6.1'
            ConvertTo-CsVendorVersion 'AMD' '32.0.11021.1011' '' | Should -BeNullOrEmpty
        }
    }
}

Describe 'PCIe link and Resizable BAR' {
    BeforeAll {
        # A card with a switch on it: root port, upstream port, downstream port, GPU.
        function Set-TestBus([string]$Vendor) {
            InModuleScope ZazzopCS2 -Parameters @{ Ven = $Vendor } {
                param($Ven)
                $script:TestParent = @{ "PCI\VEN_$Ven&DEV_GPU" = "PCI\VEN_$Ven&DEV_DOWN"; "PCI\VEN_$Ven&DEV_DOWN" = "PCI\VEN_$Ven&DEV_UP"; "PCI\VEN_$Ven&DEV_UP" = 'PCI\VEN_1022&DEV_ROOT' }
                $script:TestPci = @{
                    "PCI\VEN_$Ven&DEV_GPU" = @{ 1 = 3; 9 = 4; 10 = 16; 11 = 4; 12 = 16 }
                    "PCI\VEN_$Ven&DEV_DOWN" = @{ 1 = 10 }
                    "PCI\VEN_$Ven&DEV_UP" = @{ 1 = 9; 9 = 3; 10 = 4; 11 = 4; 12 = 16 }
                }
                Mock Get-CsDeviceParent { $script:TestParent[$Id] }
                Mock Get-CsPciNumber { if ($script:TestPci.ContainsKey($Id)) { $script:TestPci[$Id][$Property] } }
            }
        }
    }
    It 'reads the slot link of a card that carries its own switch' {
        Set-TestBus '1002'
        $l = InModuleScope ZazzopCS2 { Get-CsGpuLink 'PCI\VEN_1002&DEV_GPU' }
        $l.Width | Should -Be 4
        $l.Generation | Should -Be 3
    }
    It 'reads the card itself when the ports above belong to the mainboard' {
        Set-TestBus '1002'
        $l = InModuleScope ZazzopCS2 { $script:TestParent['PCI\VEN_1002&DEV_GPU'] = 'PCI\VEN_1022&DEV_ROOT'; Get-CsGpuLink 'PCI\VEN_1002&DEV_GPU' }
        $l.Width | Should -Be 16
    }
    It 'returns nothing when Windows does not report a link' {
        InModuleScope ZazzopCS2 { Mock Get-CsDeviceParent { }; Mock Get-CsPciNumber { }; Get-CsGpuLink 'PCI\VEN_8086&DEV_1' } | Should -BeNullOrEmpty
    }
    It '<MB> MB on <Case> is <Expected>' -ForEach @(
        @{ Case = 'a card'; Discrete = $true; MB = 256; Expected = $false }
        @{ Case = 'a card'; Discrete = $true; MB = 16384; Expected = $true }
        @{ Case = 'a card'; Discrete = $true; MB = 0; Expected = $null }
        @{ Case = 'integrated graphics'; Discrete = $false; MB = 4096; Expected = $null }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ D = $Discrete; M = $MB; E = $Expected } {
            param($D, $M, $E)
            Mock Get-CsDeviceMemoryMB { $M }
            Test-CsResizableBar ([pscustomobject]@{ IsDiscrete = $D; PnpDeviceId = 'x' }) | Should -Be $E
        }
    }
    It 'warns about missing lanes, not about an idle link speed' {
        InModuleScope ZazzopCS2 {
            $g = [pscustomobject]@{ Name = 'Card'; DriverDate = '2020-01-01'; DriverAgeDays = 400; ResizableBar = $null; PcieLink = [pscustomobject]@{ Generation = 1; MaxGeneration = 4; Width = 16; MaxWidth = 16 } }
            @(Get-CsGpuChecks $g | ForEach-Object Status) | Should -Be @('warn', 'ok')
            $g.PcieLink.Width = 4; $g.DriverAgeDays = 10
            @(Get-CsGpuChecks $g | ForEach-Object Status) | Should -Be @('ok', 'warn')
        }
    }
}

Describe 'Display on the wrong GPU' {
    BeforeAll {
        function Get-Verdict([string[]]$Displays, [bool]$Laptop, [switch]$OneGpu) {
            InModuleScope ZazzopCS2 -Parameters @{ D = $Displays; L = $Laptop; One = [bool]$OneGpu } {
                param($D, $L, $One)
                $gpus = @([pscustomobject]@{ Name = 'Fast'; PnpDeviceId = 'PCI\VEN_10DE&DEV_1\4&1'; IsDiscrete = $true })
                if (-not $One) { $gpus += [pscustomobject]@{ Name = 'Slow'; PnpDeviceId = 'PCI\VEN_8086&DEV_2\3&1'; IsDiscrete = $false } }
                Get-CsMonitorCheck $gpus @($D | ForEach-Object { [pscustomobject]@{ Id = $_; Primary = $true } }) $L | ForEach-Object Status
            }
        }
    }
    It 'warns on a desktop only' {
        Get-Verdict 'PCI\VEN_8086&DEV_2' $false | Should -Be 'warn'
        Get-Verdict 'PCI\VEN_8086&DEV_2' $true | Should -Be 'skip'
        Get-Verdict 'pci\ven_10de&dev_1' $false | Should -Be 'ok'
        Get-Verdict 'PCI\VEN_10DE&DEV_1' $false -OneGpu | Should -BeNullOrEmpty
    }
}

Describe 'Bottleneck verdict' {
    BeforeAll {
        function Get-Verdict($Gpu, $Core, [string[]]$Limits = @(), [int]$Count = 10) {
            InModuleScope ZazzopCS2 -Parameters @{ G = $Gpu; C = $Core; L = $Limits; N = $Count } {
                param($G, $C, $L, $N)
                Get-CsBottleneckVerdict @(for ($i = 0; $i -lt $N; $i++) { [pscustomobject]@{ Gpu = $G; MaxCore = $C; AllCores = 30 } }) $L
            }
        }
    }
    It 'GPU <Gpu> %, core <Core> %, limit "<Limit>" is <Expected>' -ForEach @(
        @{ Gpu = 97; Core = 90; Limit = ''; Expected = 'GPU-bound' }
        @{ Gpu = 97; Core = 90; Limit = 'fps_max 400'; Expected = 'GPU-bound' }
        @{ Gpu = 60; Core = 95; Limit = ''; Expected = 'CPU-bound' }
        @{ Gpu = 60; Core = 50; Limit = 'fps_max 200'; Expected = 'fps-capped' }
        @{ Gpu = 60; Core = 95; Limit = 'fps_max 200'; Expected = 'unclear' }
        @{ Gpu = 60; Core = 50; Limit = ''; Expected = 'unclear' }
        @{ Gpu = 88; Core = 90; Limit = ''; Expected = 'unclear' }
    ) {
        $r = Get-Verdict $Gpu $Core @($Limit)
        $r.Verdict | Should -Be $Expected
        $r.Reason | Should -Not -BeNullOrEmpty
    }
    It 'does not judge a minimized game, missing counters or a handful of readings' {
        (Get-Verdict 1 90).Verdict | Should -Be 'unclear'
        (Get-Verdict $null 90).Samples | Should -Be 0
        (Get-Verdict 99 90 @() 4).Verdict | Should -Be 'unclear'
        InModuleScope ZazzopCS2 { (Get-CsBottleneckVerdict @() @()).Verdict } | Should -Be 'unclear'
    }
    It 'takes the median, so that one loading screen does not decide' {
        InModuleScope ZazzopCS2 {
            Get-CsMedian @(9, 1, 5) | Should -Be 5
            Get-CsMedian @(1, 2, 3, 10) | Should -Be 2.5
            Get-CsMedian @() | Should -BeNullOrEmpty
        }
    }
    It 'measures nothing while CS2 is not running' {
        InModuleScope ZazzopCS2 {
            Mock Get-Process { }
            Mock Get-CimInstance { throw 'not expected' }
            (Get-CsBottleneck -Seconds 20).Verdict | Should -Be 'unclear'
            Should -Invoke Get-CimInstance -Times 0 -Exactly
        }
    }
    It 'reads only the 3D engines of the game and ignores the totals of the CPU' {
        InModuleScope ZazzopCS2 {
            Mock Get-CimInstance {
                [pscustomobject]@{ Name = 'pid_42_luid_0x0_phys_0_eng_0_engtype_3D'; UtilizationPercentage = 70 }
                [pscustomobject]@{ Name = 'pid_42_luid_0x0_phys_0_eng_3_engtype_VideoEncode'; UtilizationPercentage = 99 }
            } -ParameterFilter { $ClassName -like '*GPUEngine' }
            Mock Get-CimInstance { foreach ($x in @('0,0', 20), @('0,1', 80), @('0,_Total', 50), @('_Total', 50)) { [pscustomobject]@{ Name = $x[0]; PercentProcessorTime = $x[1] } } } -ParameterFilter { $ClassName -like '*ProcessorInformation' }
            $s = Get-CsLoadSample 42
            $s.Gpu | Should -Be 70
            $s.MaxCore | Should -Be 80
            $s.AllCores | Should -Be 50
        }
    }
    It 'takes the limit of the launch options before the saved one' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsCs2Info { [pscustomobject]@{ Accounts = @([pscustomobject]@{ FpsMax = '400'; Video = [pscustomobject]@{ VSync = $true }; LaunchOptions = @([pscustomobject]@{ Name = '+fps_max'; Value = '0' }) }) } }
            Get-CsFrameLimits | Should -Be @('V-Sync')
            Mock Get-CsCs2Info { [pscustomobject]@{ Accounts = @([pscustomobject]@{ FpsMax = '400'; Video = $null; LaunchOptions = @() }) } }
            Get-CsFrameLimits | Should -Be @('fps_max 400')
        }
    }
}

Describe 'GPU report' {
    It 'gives every vendor guidance with a level and a source, and nothing a step could write' {
        foreach ($v in 'NVIDIA', 'AMD', 'Intel', 'All') {
            foreach ($x in $cfg.GPU.Guidance[$v]) {
                $x.Level | Should -BeIn @('Recommended', 'Optional', 'Experimental')
                $x.Source | Should -Match '^https://'
                $x.Keys | Should -Not -Contain 'Kind'
            }
        }
        foreach ($v in 'NVIDIA', 'AMD', 'Intel') { @($cfg.GPU.Guidance[$v].Level) | Should -Contain 'Recommended' }
    }
    It 'reads the per-user graphics settings' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { 'SwapEffectUpgradeEnable=1;VRROptimizeEnable=0;' }
            $s = Get-CsGraphicsSettings
            $s.WindowedOptimizations | Should -BeTrue
            $s.VariableRefreshRate | Should -BeFalse
            Mock Get-CsRegValue { }
            (Get-CsGraphicsSettings).VariableRefreshRate | Should -BeNullOrEmpty
        }
    }
    It 'measures shader caches without naming the user' {
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$TestDrive" } {
            param($Dir)
            New-Item -ItemType Directory "$Dir\DXCache" | Out-Null
            [IO.File]::WriteAllBytes("$Dir\DXCache\a.bin", (New-Object byte[] 2097152))
            $env:ZAZZOP_TEST = $Dir
            Mock Get-CsSteamLibraries { }
            try { $r = @(Get-CsShaderCaches @{ GPU = @{ ShaderCaches = @(@{ Name = 'A'; Folder = '%ZAZZOP_TEST%\DXCache' }, @{ Name = 'B'; Folder = '%ZAZZOP_TEST%\none' }) } }) } finally { $env:ZAZZOP_TEST = $null }
            $r.Count | Should -Be 1
            $r[0].MB | Should -Be 2
            $r[0].Path | Should -Be '%ZAZZOP_TEST%\DXCache'
        }
    }
    It 'works on a PC without a GPU' {
        InModuleScope ZazzopCS2 {
            Mock Get-CimInstance { }
            Mock Get-CsShaderCaches { }
            Mock Write-Host { }
            { Show-CsGpuDetails } | Should -Not -Throw
        }
    }
}
