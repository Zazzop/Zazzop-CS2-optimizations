# GPU step: detection, opt-in rule, preview and restore coverage. Hardware and registry writes are mocked.

BeforeAll {
    $root = Split-Path -Parent $PSScriptRoot
    Import-Module (Join-Path $root 'src\CSFPSOS.psm1') -Force -DisableNameChecking
    $cfg = Import-PowerShellDataFile (Join-Path $root 'src\profile.psd1')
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
        Mock Get-CimInstance -ModuleName CSFPSOS { $sample }.GetNewClosure()
        Mock Get-CsRegValue -ModuleName CSFPSOS { $null }
        $g = @(Get-CsGpus)
        $g.Count | Should -Be 1
        $g[0].Vendor | Should -Be $Vendor
        $g[0].IsDiscrete | Should -Be $Discrete
        $g[0].DriverDate | Should -Be '2026-10-05'
        $g[0].AdapterRamGB | Should -Be 1
    }
    It 'returns both GPUs of a hybrid laptop' {
        Mock Get-CimInstance -ModuleName CSFPSOS {
            foreach ($id in 'PCI\VEN_8086&DEV_A7A0\3&1', 'PCI\VEN_10DE&DEV_28E0\4&1') { [pscustomobject]@{ Name = 'GPU'; PNPDeviceID = $id; DriverVersion = '1'; DriverDate = $null; AdapterRAM = $null } }
        }
        Mock Get-CsRegValue -ModuleName CSFPSOS { $null }
        @(Get-CsGpus).Vendor | Should -Be @('Intel', 'NVIDIA')
    }
    It 'reads the full memory size when the driver reports it' {
        InModuleScope CSFPSOS {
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
        Mock Get-CimInstance -ModuleName CSFPSOS { if ($id -ne 'none') { [pscustomobject]@{ Name = 'x'; PNPDeviceID = $id; DriverVersion = $null; DriverDate = $null; AdapterRAM = $null } } }.GetNewClosure()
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
            InModuleScope CSFPSOS -Parameters @{ Options = $Options; Supported = $Supported; Enabled = $Enabled; GpuCount = $GpuCount } {
                param($Options, $Supported, $Enabled, $GpuCount)
                $gpu = [pscustomobject]@{ Name = 'GPU'; Vendor = 'NVIDIA'; DriverVersion = '1'; DriverDate = $null; IsDiscrete = $true }
                $state = [pscustomobject]@{ HagsSupported = $Supported; HagsEnabled = $Enabled; HwSchMode = $null; OverlayTestMode = $null; MpoDisabled = $false }
                Mock Get-CsGpus { if ($GpuCount) { $gpu } }.GetNewClosure()
                Mock Get-CsGpuState { $state }.GetNewClosure()
                Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
                Mock Write-Host { }
                Step-Gpu (Get-CsProfile) $Options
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
        foreach ($s in $cfg.Gpu.Settings) {
            foreach ($k in 'Label', 'Option', 'Needs', 'Active', 'Reboot', 'Path', 'Name', 'Kind', 'Value') { $s.ContainsKey($k) | Should -BeTrue -Because "$($s.Name) needs $k" }
        }
    }
    It 'Restore accepts every GPU setting' {
        InModuleScope CSFPSOS {
            $p = Get-CsProfile; $allow = Get-CsRestoreAllowList $p
            foreach ($s in $p.Gpu.Settings) {
                Test-CsRestoreRegistry ([pscustomobject]@{ Path = $s.Path; Name = $s.Name; Existed = $false; Kind = $null; Value = $null }) $allow | Should -BeTrue -Because $s.Name
                Test-CsRestoreRegistry ([pscustomobject]@{ Path = $s.Path; Name = $s.Name; Existed = $true; Kind = $s.Kind; Value = 1 }) $allow | Should -BeTrue -Because $s.Name
            }
        }
    }
    It 'Restore rejects other values in the graphics driver key' {
        InModuleScope CSFPSOS {
            $allow = Get-CsRestoreAllowList (Get-CsProfile)
            Test-CsRestoreRegistry ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers'; Name = 'TdrLevel'; Existed = $true; Kind = 'DWord'; Value = 0 }) $allow | Should -BeFalse
        }
    }
    It 'touches no FACEIT-checked, debugging, power or per-app key' {
        foreach ($s in $cfg.Gpu.Settings) {
            "$($s.Path)\$($s.Name)" | Should -Not -Match 'DeviceGuard|HypervisorEnforced|SecureBoot|CI\\Config|Tdr|Power|UserGpuPreferences|OverlayTestMode|\\Class\\'
        }
    }
}
