# Network module: adapters, step, TCP repair, DNS and the connection test. Every command that could change the PC is mocked,
# and nothing goes out to the network.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    InModuleScope ZazzopCS2 {
        function script:New-TestProp([string]$Keyword, [string]$Value, [string[]]$Valid, $Default = $null, $Min = $null, $Max = $null) {
            [pscustomobject]@{ RegistryKeyword = $Keyword; RegistryValue = @($Value); ValidRegistryValues = $Valid; DisplayName = "name of $Keyword"; DisplayValue = "text of $Value"; DefaultRegistryValue = $Default; NumericParameterMinValue = $Min; NumericParameterMaxValue = $Max }
        }
        function script:New-TestAdapter([hashtable]$With = @{}) {
            $a = @{ Name = 'Ethernet'; InterfaceDescription = 'Test adapter'; InterfaceGuid = '{12345678-1234-1234-1234-123456789abc}'; NdisPhysicalMedium = 14; Status = 'Up'; ifIndex = 7
                PnPDeviceID = 'PCI\VEN_8086&DEV_15F3&SUBSYS_0&REV_03\1'; Speed = [uint64]1e9; FullDuplex = $true; DriverVersion = '1.2.3'; DriverDate = '2026-01-15'; DriverProvider = 'Intel' }
            foreach ($k in $With.Keys) { $a[$k] = $With[$k] }
            [pscustomobject]$a
        }
        function script:Get-TestNic([hashtable]$With, [object[]]$Props) {
            $adapter = New-TestAdapter $With
            Mock Get-CsPhysicalAdapters { $adapter }.GetNewClosure()
            Mock Get-NetAdapterAdvancedProperty { $Props }.GetNewClosure()
            @(Get-CsNetAdapters)[0]
        }
        function script:New-TestStats([string]$Name, $P50, [double]$Loss = 0, [int]$Lost = 0, $Jitter = 0.5, [bool]$Answers = $true) {
            [pscustomobject]@{ Name = $Name; Address = $Name; Answers = $Answers; Sent = 120; Lost = $Lost; LossPercent = $Loss; P50Ms = $P50; P95Ms = $P50; P99Ms = $P50; MaxMs = $P50; JitterMs = $Jitter }
        }
    }
}

Describe 'Adapter detection' {
    It 'reads <Vendor> from <Id>' -ForEach @(
        @{ Id = 'PCI\VEN_8086&DEV_15F3&SUBSYS_0'; Vendor = 'Intel'; Bus = 'PCI' }
        @{ Id = 'pci\ven_10ec&dev_8125&subsys_0'; Vendor = 'Realtek'; Bus = 'PCI' }
        @{ Id = 'PCI\VEN_1969&DEV_E0B1&SUBSYS_0'; Vendor = 'Qualcomm Atheros'; Bus = 'PCI' }
        @{ Id = 'PCI\VEN_1D6A&DEV_07B1&SUBSYS_0'; Vendor = 'Marvell Aquantia'; Bus = 'PCI' }
        @{ Id = 'PCI\VEN_14C3&DEV_7922&SUBSYS_0'; Vendor = 'MediaTek'; Bus = 'PCI' }
        @{ Id = 'PCI\VEN_17CB&DEV_1107&SUBSYS_0'; Vendor = 'Qualcomm'; Bus = 'PCI' }
        @{ Id = 'PCI\VEN_14E4&DEV_1657&SUBSYS_0'; Vendor = 'Broadcom'; Bus = 'PCI' }
        @{ Id = 'USB\VID_0BDA&PID_8156\0001'; Vendor = 'Realtek'; Bus = 'USB' }
        @{ Id = 'USB\VID_0B95&PID_1790\0001'; Vendor = 'ASIX'; Bus = 'USB' }
        @{ Id = 'PCI\VEN_FFFF&DEV_0001'; Vendor = 'Unknown'; Bus = 'PCI' }
        @{ Id = 'ROOT\NET\0000'; Vendor = 'Unknown'; Bus = '' }
        @{ Id = ''; Vendor = 'Unknown'; Bus = '' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Id = $Id; Vendor = $Vendor; Bus = $Bus } {
            param($Id, $Vendor, $Bus)
            $r = ConvertFrom-CsNicId $Id (Get-CsCatalog).Network
            $r.Vendor | Should -Be $Vendor; $r.Bus | Should -Be $Bus
        }
    }
    It 'tells wired, Wi-Fi and mobile adapters apart' {
        InModuleScope ZazzopCS2 {
            (Get-TestNic @{ NdisPhysicalMedium = 14 } @()).Kind | Should -Be 'Ethernet'
            (Get-TestNic @{ NdisPhysicalMedium = 9 } @()).Kind | Should -Be 'Wi-Fi'
            (Get-TestNic @{ NdisPhysicalMedium = 8 } @()).Kind | Should -Be 'Mobile'
            (Get-TestNic @{ InterfaceDescription = 'Killer E3100G 2.5 Gigabit Ethernet Controller' } @()).Killer | Should -BeTrue
        }
    }
    It 'survives an adapter that reports almost nothing' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsPhysicalAdapters { [pscustomobject]@{ Name = 'x'; InterfaceDescription = 'y'; InterfaceGuid = '{0}'; NdisPhysicalMedium = $null; Status = 'Disconnected' } }
            Mock Get-NetAdapterAdvancedProperty { }
            $n = @(Get-CsNetAdapters)[0]
            $n.LinkMbps | Should -Be 0; $n.Vendor | Should -Be 'Unknown'; $n.Checks.Count | Should -Be 0
        }
    }
    It 'knows the fastest speed of the adapter: <Valid>' -ForEach @(
        @{ Valid = @('0', '1', '2', '3', '4', '6'); Max = 1000 }, @{ Valid = @('0', '4', '6', '2500'); Max = 2500 }, @{ Valid = @('0', '7'); Max = 10000 }, @{ Valid = @('0', '3', '4'); Max = 100 }, @{ Valid = @(); Max = 0 }) {
        InModuleScope ZazzopCS2 -Parameters @{ Valid = $Valid; Max = $Max } { param($Valid, $Max) Get-CsNicMaxSpeed ([pscustomobject]@{ Valid = $Valid }) | Should -Be $Max }
    }
    It 'warns about 100 Mbit/s on a gigabit adapter, not about a gigabit router' {
        InModuleScope ZazzopCS2 {
            $speeds = @(New-TestProp '*SpeedDuplex' '0' @('0', '4', '6', '2500'))
            $slow = @((Get-TestNic @{ Speed = [uint64]1e8 } $speeds).Checks)
            $slow.Count | Should -Be 1; $slow[0].Status | Should -Be 'warn'; $slow[0].Detail | Should -Match 'cable'
            @((Get-TestNic @{ Speed = [uint64]1e9 } $speeds).Checks | Where-Object Status -eq 'warn').Count | Should -Be 0
            @((Get-TestNic @{ Speed = [uint64]1e8; Status = 'Disconnected' } $speeds).Checks).Count | Should -Be 0
            @((Get-TestNic @{ Speed = [uint64]1e8 } @(New-TestProp '*SpeedDuplex' '0' @('0', '3', '4'))).Checks).Count | Should -Be 0
        }
    }
    It 'warns about half duplex on a cable, not on Wi-Fi' {
        InModuleScope ZazzopCS2 {
            (Get-TestNic @{ FullDuplex = $false } @()).Checks[0].Detail | Should -Match 'half duplex'
            @((Get-TestNic @{ FullDuplex = $false; NdisPhysicalMedium = 9 } @()).Checks).Count | Should -Be 0
        }
    }
    It 'judges the driver by date, and leaves the 2006 date of Windows drivers alone' {
        InModuleScope ZazzopCS2 {
            (Get-TestNic @{ DriverDate = '2019-03-01' } @()).Checks[0].Status | Should -Be 'warn'
            (Get-TestNic @{ DriverDate = '2006-06-21'; DriverProvider = 'Microsoft' } @()).Checks[0].Status | Should -Be 'skip'
            @((Get-TestNic @{ DriverDate = 'unknown' } @()).Checks).Count | Should -Be 0
        }
    }
    It 'gives the I225/I226 note only for these chips and only while EEE is on' {
        InModuleScope ZazzopCS2 {
            (Get-TestNic @{} @(New-TestProp '*EEE' '1' @('0', '1'))).Checks[0].Detail | Should -Match 'I225'
            @((Get-TestNic @{} @(New-TestProp '*EEE' '0' @('0', '1'))).Checks).Count | Should -Be 0
            @((Get-TestNic @{ PnPDeviceID = 'PCI\VEN_8086&DEV_15B8&X' } @(New-TestProp '*EEE' '1' @('0', '1'))).Checks).Count | Should -Be 0
            @((Get-TestNic @{ PnPDeviceID = 'PCI\VEN_10EC&DEV_15F3&X' } @(New-TestProp '*EEE' '1' @('0', '1'))).Checks).Count | Should -Be 0
        }
    }
    It 'reports an offload that somebody turned off, but not a missing default' {
        InModuleScope ZazzopCS2 {
            (Get-TestNic @{} @(New-TestProp '*UDPChecksumOffloadIPv4' '0' @('0', '3') '3')).Checks[0].Status | Should -Be 'warn'
            @((Get-TestNic @{} @(New-TestProp '*UDPChecksumOffloadIPv4' '3' @('0', '3') '3')).Checks).Count | Should -Be 0
            @((Get-TestNic @{} @(New-TestProp '*UDPChecksumOffloadIPv4' '0' @('0', '3'))).Checks).Count | Should -Be 0
        }
    }
}

Describe 'Network step' {
    BeforeAll {
        function Get-Plan([hashtable]$Options, [string]$Id, [int]$Medium, [object[]]$Props) {
            InModuleScope ZazzopCS2 -Parameters @{ Options = $Options; Id = $Id; Medium = $Medium; Props = $Props } {
                param($Options, $Id, $Medium, $Props)
                $made = @($Props | ForEach-Object { New-TestProp @_ })
                $adapter = New-TestAdapter @{ PnPDeviceID = $Id; NdisPhysicalMedium = $Medium }
                Mock Get-CsPhysicalAdapters { $adapter }.GetNewClosure()
                Mock Get-NetAdapterAdvancedProperty { $made }.GetNewClosure()
                Mock Get-NetAdapterPowerManagement { throw 'not supported' }
                Mock Get-NetAdapterBinding { }
                Mock Write-Host { }
                Mock Get-CsTcpRepairs { }
                Mock Test-Path { $false } -ParameterFilter { "$LiteralPath" -like '*NetBT*' }
                $r = @{}
                foreach ($c in @(Step-Network (Get-CsCatalog) $Options)) { $r[$c.Entry.Keyword] = $c.New }
                $r
            }
        }
        $intel = 'PCI\VEN_8086&DEV_2725&X'; $realtek = 'PCI\VEN_10EC&DEV_8852&X'
        $wifi = @(@('uAPSDSupport', '1', @('0', '1')), @('MIMOPowerSaveMode', '0', @('0', '1', '2', '3')), @('RoamingPreferredBandType', '0', @('0', '1', '2')))
    }
    It 'sets Intel Wi-Fi keywords only on Intel Wi-Fi, by tier' {
        $r = Get-Plan @{} $intel 9 $wifi
        $r.Keys | Should -Be @('uAPSDSupport'); $r['uAPSDSupport'] | Should -Be '0'
        $r = Get-Plan @{ Tier = 'Aggressive' } $intel 9 $wifi
        @($r.Keys | Sort-Object) | Should -Be @('MIMOPowerSaveMode', 'uAPSDSupport'); $r['MIMOPowerSaveMode'] | Should -Be '3'
        (Get-Plan @{ Tier = 'Extreme' } $realtek 9 $wifi).Count | Should -Be 0
        (Get-Plan @{ Tier = 'Extreme' } $intel 14 $wifi).Count | Should -Be 0
    }
    It 'prefers 5 GHz only when asked' {
        (Get-Plan @{ Tier = 'Extreme' } $intel 9 $wifi).ContainsKey('RoamingPreferredBandType') | Should -BeFalse
        (Get-Plan @{ PreferWifi5GHz = $true } $intel 9 $wifi)['RoamingPreferredBandType'] | Should -Be '2'
    }
    It 'turns interrupt moderation off only in Extreme' {
        $p = , @('*InterruptModeration', '1', @('0', '1'))
        (Get-Plan @{ Tier = 'Aggressive' } $intel 14 $p).Count | Should -Be 0
        (Get-Plan @{ Tier = 'Extreme' } $intel 14 $p)['*InterruptModeration'] | Should -Be '0'
    }
    It 'never plans offloads, buffers or queues on its own' {
        $p = @(@('*UDPChecksumOffloadIPv4', '0', @('0', '3'), '3'), @('*ReceiveBuffers', '64', @(), '512', '64', '4096'), @('*NumRssQueues', '1', @('1', '2', '4'), '2'), @('*FlowControl', '0', @('0', '3'), '3'), @('*WakeOnMagicPacket', '1', @('0', '1'), '1'))
        (Get-Plan @{ Tier = 'Extreme' } $intel 14 $p).Count | Should -Be 0
    }
    It 'puts offloads back to the driver default with -ResetTcp, and nothing else' {
        $p = @(@('*UDPChecksumOffloadIPv4', '0', @('0', '3'), '3'), @('*LsoV2IPv4', '0', @('0', '1')), @('*ReceiveBuffers', '64', @(), '512', '64', '4096'))
        $r = Get-Plan @{ ResetTcp = $true } $intel 14 $p
        $r.Keys | Should -Be @('*UDPChecksumOffloadIPv4'); $r['*UDPChecksumOffloadIPv4'] | Should -Be '3'
    }
    It 'keeps to the range a driver gives' {
        InModuleScope ZazzopCS2 {
            $p = [pscustomobject]@{ Valid = @(); Min = '64'; Max = '512' }
            Test-CsNicValue $p '32' | Should -BeFalse; Test-CsNicValue $p '256' | Should -BeTrue; Test-CsNicValue $p '1024' | Should -BeFalse
        }
    }
    It 'Restore accepts every keyword the step can set and no other' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            foreach ($k in 'uAPSDSupport', 'MIMOPowerSaveMode', 'RoamingPreferredBandType', '*UDPChecksumOffloadIPv4', '*IdleRestriction', '*EEE') {
                Test-CsRestoreEntry 'NicProps' ([pscustomobject]@{ Adapter = 'x'; Keyword = $k; Value = '1' }) $c | Should -BeTrue -Because $k
            }
            foreach ($k in '*ReceiveBuffers', 'NetworkAddress', 'IbssTxPower') { Test-CsRestoreEntry 'NicProps' ([pscustomobject]@{ Adapter = 'x'; Keyword = $k; Value = '1' }) $c | Should -BeFalse -Because $k }
        }
    }
}

Describe 'TCP settings' {
    BeforeAll {
        InModuleScope ZazzopCS2 {
            $script:goodTcp = @{ AutoTuning = 'Normal'; AutoTuningByPolicy = $false; CongestionProvider = 'CUBIC'; ReceiveSideScaling = 'Enabled'; ReceiveSegmentCoalescing = 'Enabled'; TaskOffload = 'Enabled'; Ecn = 'Enabled'; Timestamps = 'Disabled' }
        }
    }
    BeforeEach {
        InModuleScope ZazzopCS2 {
            $script:tcp = $script:goodTcp.Clone()
            Mock Get-CsTcpSettings { [pscustomobject]$script:tcp }
            Mock Get-CsTcpLeftovers { }
            Mock Get-CsRegValue { }
            Mock Write-CsRegValue { }; Mock Remove-CsRegValue { }; Mock Invoke-CsNative { }; Mock Set-NetOffloadGlobalSetting { }; Mock Write-Host { }
        }
    }
    It 'finds nothing to repair on a default Windows' {
        InModuleScope ZazzopCS2 {
            @(Get-CsTcpRepairs (Get-CsCatalog).Network.Tcp).Count | Should -Be 0
            @(Get-CsTcpChecks | Where-Object Status -eq 'warn').Count | Should -Be 0
        }
    }
    It 'reports and repairs what a tweak guide changed' {
        InModuleScope ZazzopCS2 {
            $script:tcp.AutoTuning = 'Disabled'; $script:tcp.TaskOffload = 'Disabled'
            Mock Get-CsTcpLeftovers { [pscustomobject]@{ Path = "$script:TcpipKey\Interfaces\{12345678-1234-1234-1234-123456789abc}"; Name = 'TcpAckFrequency'; Kind = 'DWord'; Value = 1 } }
            Mock Get-CsRegValue { -1 } -ParameterFilter { $Name -eq 'NetworkThrottlingIndex' }
            Mock Get-CsRegState { @{ Existed = $true; Kind = 'DWord'; Value = -1 } }
            @(Get-CsTcpChecks | Where-Object Status -eq 'warn' | ForEach-Object Check) | Should -Be @('AutoTuning', 'TaskOffload', 'TcpAckFrequency', 'NetworkThrottlingIndex')
            $fix = @(Get-CsTcpRepairs (Get-CsCatalog).Network.Tcp)
            @($fix | ForEach-Object List) | Should -Be @('TcpSettings', 'TcpSettings', 'TcpRegistry', 'Registry')
            $fix[0].New | Should -Be 'Normal'; $fix[0].Entry.Value | Should -Be 'Disabled'
            $fix[3].New.Value | Should -Be 10
            foreach ($f in $fix) { Test-CsRestoreEntry $f.List $f.Entry (Get-CsCatalog) | Should -BeTrue -Because $f.Text; Get-CsBlockReason $f (Get-CsCatalog) | Should -BeNullOrEmpty }
        }
    }
    It 'does not fight a group policy or touch a value it does not know' {
        InModuleScope ZazzopCS2 {
            $script:tcp.AutoTuning = 'Restricted'; $script:tcp.AutoTuningByPolicy = $true; $script:tcp.CongestionProvider = 'Something new'
            @(Get-CsTcpRepairs (Get-CsCatalog).Network.Tcp).Count | Should -Be 0
        }
    }
    It 'runs only with -ResetTcp' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsPhysicalAdapters { }
            Mock Get-CsTcpRepairs { }
            Step-Network (Get-CsCatalog) @{ Tier = 'Extreme' } | Out-Null
            Should -Invoke Get-CsTcpRepairs -Times 0 -Exactly
            Step-Network (Get-CsCatalog) @{ ResetTcp = $true } | Out-Null
            Should -Invoke Get-CsTcpRepairs -Times 1 -Exactly
        }
    }
    It 'counts a setting that Windows did not take as failed' {
        InModuleScope ZazzopCS2 {
            $script:tcp.AutoTuning = 'Disabled'
            { Set-CsTcpValue 'AutoTuning' 'Normal' } | Should -Throw '*Disabled*'
            Should -Invoke Invoke-CsNative -Times 1 -Exactly -ParameterFilter { $Arguments -contains 'autotuninglevel=normal' }
        }
    }
    It 'removes a value and puts it back' {
        InModuleScope ZazzopCS2 {
            Mock Test-Path { $true }
            $e = [pscustomobject]@{ Path = $script:TcpipKey; Name = 'DefaultTTL'; Kind = 'DWord'; Value = 64 }
            Invoke-CsChange (New-CsChange 'TcpRegistry' $e 'x' $null)
            Should -Invoke Remove-CsRegValue -Times 1 -Exactly -ParameterFilter { $Name -eq 'DefaultTTL' }
            Restore-CsEntry 'TcpRegistry' $e | Should -Be 'Done'
            Should -Invoke Write-CsRegValue -Times 1 -Exactly -ParameterFilter { $Name -eq 'DefaultTTL' -and $Value -eq 64 }
        }
    }
    It 'Restore rejects <Why>' -ForEach @(
        @{ Why = 'another TCP value'; List = 'TcpRegistry'; Entry = @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters'; Name = 'NameServer'; Kind = 'String'; Value = '1' } }
        @{ Why = 'another key'; List = 'TcpRegistry'; Entry = @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Dnscache'; Name = 'TcpAckFrequency'; Kind = 'DWord'; Value = 1 } }
        @{ Why = 'a global name in an interface key'; List = 'TcpRegistry'; Entry = @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\{12345678-1234-1234-1234-123456789abc}'; Name = 'DefaultTTL'; Kind = 'DWord'; Value = 1 } }
        @{ Why = 'text instead of a number'; List = 'TcpRegistry'; Entry = @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters'; Name = 'DefaultTTL'; Kind = 'String'; Value = 'calc.exe' } }
        @{ Why = 'an unknown setting'; List = 'TcpSettings'; Entry = @{ Name = 'Chimney'; Value = 'Enabled' } }
        @{ Why = 'an unknown value'; List = 'TcpSettings'; Entry = @{ Name = 'AutoTuning'; Value = 'normal & calc' } }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ List = $List; Entry = [pscustomobject]$Entry } { param($List, $Entry) Test-CsRestoreEntry $List $Entry (Get-CsCatalog) | Should -BeFalse }
    }
}

Describe 'DNS servers' {
    It 'accepts <Text> as <Family>' -ForEach @(
        @{ Text = '1.1.1.1'; Family = 'IPv4'; Out = '1.1.1.1' }, @{ Text = '192.168.1.10'; Family = 'IPv4'; Out = '192.168.1.10' }
        @{ Text = '2606:4700:4700:0:0:0:0:1111'; Family = 'IPv6'; Out = '2606:4700:4700::1111' }, @{ Text = 'fe80::1%12'; Family = 'IPv6'; Out = 'fe80::1%12' }, @{ Text = '::1'; Family = 'IPv6'; Out = '::1' }) {
        InModuleScope ZazzopCS2 -Parameters @{ Text = $Text; Family = $Family; Out = $Out } { param($Text, $Family, $Out) $a = ConvertTo-CsDnsAddress $Text -AsServer; $a.Family | Should -Be $Family; $a.Address | Should -Be $Out }
    }
    It 'refuses <_>' -ForEach '', '1', '1.1.1', '1.1.1.256', '01.1.1.1', '1.1.1.1.1', ' 1.1.1.1', "1.1.1.1`n", '0.0.0.0', '224.0.0.251', '255.255.255.255', '::', 'ff02::fb', '::ffff:1.1.1.1', '1.1.1.1:53', '[::1]', 'dns.google', 'fe80::1%eth0', '1.1.1.1;calc' {
        InModuleScope ZazzopCS2 -Parameters @{ Text = $_ } { param($Text) ConvertTo-CsDnsAddress $Text -AsServer | Should -BeNullOrEmpty }
    }
    It 'understands provider names, lists and Automatic' {
        InModuleScope ZazzopCS2 {
            $d = (Get-CsCatalog).Network.Dns
            (Resolve-CsDnsChoice 'cloudflare' $d).IPv4 | Should -Be @('1.1.1.1', '1.0.0.1')
            (Resolve-CsDnsChoice 'Quad9' $d).IPv6.Count | Should -Be 2
            (Resolve-CsDnsChoice 'Automatic' $d).IPv4.Count | Should -Be 0
            $r = Resolve-CsDnsChoice '192.168.1.10, fd00::10,192.168.1.10' $d
            $r.IPv4 | Should -Be @('192.168.1.10'); $r.IPv6 | Should -Be @('fd00::10')
            (Resolve-CsDnsChoice @('9.9.9.9', '1.1.1.1') $d).IPv4 | Should -Be @('9.9.9.9', '1.1.1.1')
            foreach ($bad in 'OpenDNS', '1.1.1.1,Google', '', '1.1.1.1,1.1.1.2,1.1.1.3,1.1.1.4,1.1.1.5') { { Resolve-CsDnsChoice $bad $d } | Should -Throw -Because $bad }
        }
    }
    It 'reads servers that Windows padded with NUL characters' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { if ($Name -eq 'NameServer' -and $Path -like '*\Tcpip\*') { "1.1.1.1,1.0.0.1$([string][char]0 * 9)" } }
            $r = Get-CsStaticDns '{12345678-1234-1234-1234-123456789abc}'
            $r.Readable | Should -BeTrue; $r.IPv4 | Should -Be @('1.1.1.1', '1.0.0.1')
        }
    }
    It 'has only valid provider addresses' {
        InModuleScope ZazzopCS2 {
            foreach ($p in (Get-CsCatalog).Network.Dns.Providers) {
                foreach ($f in 'IPv4', 'IPv6') { foreach ($a in $p[$f]) { (ConvertTo-CsDnsAddress $a -AsServer).Family | Should -Be $f -Because "$($p.Name) $a"; (ConvertTo-CsDnsAddress $a).Address | Should -Be $a } }
            }
        }
    }
    It 'reads servers entered by hand, comma or space separated' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { if ($Name -eq 'NameServer') { if ($Path -like '*Tcpip6*') { 'fd00::1' } else { '1.1.1.1,8.8.8.8 9.9.9.9' } } }
            $r = Get-CsStaticDns '{0}'
            $r.IPv4 | Should -Be @('1.1.1.1', '8.8.8.8', '9.9.9.9'); $r.IPv6 | Should -Be @('fd00::1'); $r.Readable | Should -BeTrue; $r.PerNetwork | Should -BeFalse
            Mock Get-CsRegValue { if ($Name -eq 'NameServer') { 'nonsense' } else { '1.1.1.1' } }
            $r = Get-CsStaticDns '{0}'; $r.Readable | Should -BeFalse; $r.PerNetwork | Should -BeTrue
        }
    }
}

Describe 'DNS step' {
    BeforeEach {
        InModuleScope ZazzopCS2 {
            $script:HwCache = @{ Domain = $false }
            $script:dns = @{ IPv4 = @(); IPv6 = @(); Readable = $true; PerNetwork = $false }
            $script:v6on = $true
            $script:stuck = $false
            Mock Write-Host { }
            Mock Start-Sleep { }
            Mock Get-CsPhysicalAdapters { New-TestAdapter; New-TestAdapter @{ Name = 'Wi-Fi'; Status = 'Disconnected' } }
            Mock Get-NetAdapter { New-TestAdapter }
            $script:v4on = $true
            Mock Get-NetIPInterface { if ($script:v4on) { [pscustomobject]@{ AddressFamily = 'IPv4' } }; if ($script:v6on) { [pscustomobject]@{ AddressFamily = 'IPv6' } } }
            Mock Get-CsStaticDns { $script:dns.Clone() }
            # Behaves like the cmdlet: reset clears both families, addresses replace only their own family.
            Mock Set-DnsClientServerAddress {
                if (@($ServerAddresses | Where-Object { $_ -like '*:*' }).Count % @($ServerAddresses).Count) { throw 'both families in one call' }
                if ($script:stuck -and $ServerAddresses -contains '9.9.9.9') { return }
                if ($ResetServerAddresses) { $script:dns.IPv4 = @(); $script:dns.IPv6 = @(); return }
                $v4 = @($ServerAddresses | Where-Object { $_ -notlike '*:*' }); $v6 = @($ServerAddresses | Where-Object { $_ -like '*:*' })
                if ($v4.Count) { $script:dns.IPv4 = $v4 }
                if ($v6.Count) { $script:dns.IPv6 = $v6 }
            }
        }
    }
    It 'does nothing without a choice, and is part of no profile' {
        InModuleScope ZazzopCS2 {
            @(Step-Dns (Get-CsCatalog) @{}).Count | Should -Be 0
            foreach ($p in Get-CsRunProfile) { $p.Steps | Should -Not -Contain 'Dns' }
        }
    }
    It 'changes only connected adapters and undoes it: <Case>' -ForEach @(
        @{ Case = 'automatic before'; V4 = @(); V6 = @(); Choice = 'Cloudflare' }
        @{ Case = 'static IPv4 before'; V4 = @('192.168.1.10'); V6 = @(); Choice = 'Google' }
        @{ Case = 'both static before'; V4 = @('192.168.1.10', '9.9.9.9'); V6 = @('fd00::1'); Choice = 'Quad9' }
        @{ Case = 'back to automatic'; V4 = @('1.1.1.1'); V6 = @('fd00::1'); Choice = 'Automatic' }
        @{ Case = 'only IPv4 given'; V4 = @(); V6 = @('fd00::1'); Choice = '192.168.1.10' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ V4 = $V4; V6 = $V6; Choice = $Choice } {
            param($V4, $V6, $Choice)
            $script:dns.IPv4 = @($V4); $script:dns.IPv6 = @($V6)
            $changes = @(Step-Dns (Get-CsCatalog) @{ Dns = $Choice })
            $changes.Count | Should -Be 1
            Should -Invoke Set-DnsClientServerAddress -Times 0 -Exactly
            # Through JSON, as in a backup file.
            $entry = $changes[0].Entry | ConvertTo-Json -Depth 5 | ConvertFrom-Json
            Test-CsRestoreEntry 'NicDns' $entry (Get-CsCatalog) | Should -BeTrue
            Invoke-CsChange $changes[0]
            $want = Resolve-CsDnsChoice $Choice (Get-CsCatalog).Network.Dns
            ($script:dns.IPv4 -join ',') | Should -Be ($want.IPv4 -join ',')
            ($script:dns.IPv6 -join ',') | Should -Be $(if ($Choice -like '*.*') { $V6 -join ',' } else { $want.IPv6 -join ',' })
            Restore-CsEntry 'NicDns' $entry | Should -Be 'Done'
            ($script:dns.IPv4 -join ',') | Should -Be ($V4 -join ','); ($script:dns.IPv6 -join ',') | Should -Be ($V6 -join ',')
        }
    }
    It 'puts the old servers back when Windows does not take the new ones' {
        InModuleScope ZazzopCS2 {
            $script:dns.IPv4 = @('192.168.1.10'); $script:stuck = $true
            $c = @(Step-Dns (Get-CsCatalog) @{ Dns = 'Quad9' })[0]
            { Invoke-CsChange $c } | Should -Throw '*did not take over*'
            $script:dns.IPv4 | Should -Be @('192.168.1.10')
        }
    }
    It 'gives an adapter without IPv6 only IPv4 servers' {
        InModuleScope ZazzopCS2 {
            $script:v6on = $false
            $c = @(Step-Dns (Get-CsCatalog) @{ Dns = 'Cloudflare' })[0]
            $c.New.IPv4.Count | Should -Be 2; @($c.New.IPv6).Count | Should -Be 0
            $script:v4on = $false   # half of a bridge
            @(Step-Dns (Get-CsCatalog) @{ Dns = 'Cloudflare' }).Count | Should -Be 0
        }
    }
    It 'leaves alone <Case>' -ForEach @(
        @{ Case = 'a domain PC'; Domain = $true; PerNetwork = $false; Readable = $true; Now = @() }
        @{ Case = 'servers set for one network in Settings'; Domain = $false; PerNetwork = $true; Readable = $true; Now = @() }
        @{ Case = 'something unreadable'; Domain = $false; PerNetwork = $false; Readable = $false; Now = @() }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Domain = $Domain; PerNetwork = $PerNetwork; Readable = $Readable } {
            param($Domain, $PerNetwork, $Readable)
            $script:HwCache = @{ Domain = $Domain }; $script:dns.PerNetwork = $PerNetwork; $script:dns.Readable = $Readable
            @(Step-Dns (Get-CsCatalog) @{ Dns = 'Google' }).Count | Should -Be 0
        }
    }
    It 'plans nothing when it is already set' {
        InModuleScope ZazzopCS2 {
            $script:dns.IPv4 = @('1.1.1.1', '1.0.0.1'); $script:dns.IPv6 = @('2606:4700:4700::1111', '2606:4700:4700::1001')
            @(Step-Dns (Get-CsCatalog) @{ Dns = 'Cloudflare' }).Count | Should -Be 0
        }
    }
    It 'Restore waits for an adapter that is not connected and rejects damaged entries' {
        InModuleScope ZazzopCS2 {
            $g = '{12345678-1234-1234-1234-123456789abc}'; $c = Get-CsCatalog
            Mock Get-CsEntryAdapter { }
            Restore-CsEntry 'NicDns' ([pscustomobject]@{ Adapter = 'x'; Guid = $g; IPv4 = @(); IPv6 = @() }) | Should -Be 'Waiting'
            foreach ($bad in @{ Guid = 'x'; IPv4 = @(); IPv6 = @() }, @{ Guid = $g; IPv4 = @('fd00::1'); IPv6 = @() }, @{ Guid = $g; IPv4 = @('evil.example'); IPv6 = @() }, @{ Guid = $g; IPv4 = @() }) {
                Test-CsRestoreEntry 'NicDns' ([pscustomobject]$bad) $c | Should -BeFalse
            }
        }
    }
}

Describe 'DNS test' {
    It 'builds a correct query' {
        InModuleScope ZazzopCS2 {
            $q = New-CsDnsQuery 'a.example' 0x1234
            $q -is [byte[]] | Should -BeTrue
            $q | Should -Be @(0x12, 0x34, 1, 0, 0, 1, 0, 0, 0, 0, 0, 0, 1, 97, 7, 101, 120, 97, 109, 112, 108, 101, 0, 0, 1, 0, 1)
        }
    }
    It 'accepts only an error-free answer to its own query' {
        InModuleScope ZazzopCS2 {
            $ok = [byte[]](0x12, 0x34, 0x81, 0x80, 0, 1, 0, 1, 0, 0, 0, 0)
            Test-CsDnsReply $ok 12 0x1234 | Should -BeTrue
            Test-CsDnsReply $ok 12 0x1235 | Should -BeFalse
            Test-CsDnsReply $ok 11 0x1234 | Should -BeFalse
            $ok[3] = 0x82; Test-CsDnsReply $ok 12 0x1234 | Should -BeFalse   # SERVFAIL
            $ok[3] = 0x80; $ok[2] = 1; Test-CsDnsReply $ok 12 0x1234 | Should -BeFalse   # a query, not an answer
        }
    }
    It 'recommends: <Case>' -ForEach @(
        @{ Case = 'keep when a little slower'; Cur = 20; CurFail = 0; New = 14; Out = '^Keep' }
        @{ Case = 'keep when 10 ms are not much'; Cur = 60; CurFail = 0; New = 48; Out = '^Keep' }
        @{ Case = 'change when clearly slower'; Cur = 60; CurFail = 0; New = 15; Out = 'clearly faster' }
        @{ Case = 'change when unreliable'; Cur = 10; CurFail = 20; New = 15; Out = 'failed 20 %' }
        @{ Case = 'change when dead'; Cur = $null; CurFail = 100; New = 15; Out = 'failed 100 %' }
        @{ Case = 'keep when nothing else answers'; Cur = 10; CurFail = 0; New = $null; Out = 'no other one' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Cur = $Cur; CurFail = $CurFail; New = $New; Out = $Out } {
            param($Cur, $CurFail, $New, $Out)
            $rows = @([pscustomobject]@{ Name = 'Current'; Address = '192.168.1.1'; Current = $true; MedianMs = $Cur; FailPercent = $CurFail }
                [pscustomobject]@{ Name = 'Google'; Address = '8.8.8.8'; Current = $false; MedianMs = $New; FailPercent = $(if ($null -eq $New) { 100 } else { 0 }) })
            Get-CsDnsAdvice $rows (Get-CsCatalog).Network.Dns | Should -Match $Out
        }
    }
    It 'measures the current and the public servers and gives up on a silent one' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsCurrentDns { '192.168.1.1', '8.8.8.8' }
            Mock Send-CsDnsQuery { if ($Server -eq '9.9.9.9') { return }; if ($Server -eq '192.168.1.1') { 5.0 } else { 20.0 } }
            $r = Test-CsDns -Rounds 3
            @($r.Servers | ForEach-Object Address) | Should -Be @('192.168.1.1', '8.8.8.8', '1.1.1.1', '9.9.9.9')
            @($r.Servers | Where-Object Current).Count | Should -Be 2
            $r.Servers[0].MedianMs | Should -Be 5; $r.Servers[0].Queries | Should -Be 18; $r.Servers[0].Failed | Should -Be 0
            $r.Servers[3].Queries | Should -Be 5; $r.Servers[3].FailPercent | Should -Be 100; $r.Servers[3].MedianMs | Should -BeNullOrEmpty
            $r.Advice | Should -Match '^Keep'
        }
    }
}

Describe 'Latency numbers' {
    It 'interpolates percentiles' {
        InModuleScope ZazzopCS2 {
            Get-CsPercentile @(40, 10, 30, 20) 50 | Should -Be 25
            Get-CsPercentile @(10, 20) 95 | Should -Be 19.5
            Get-CsPercentile @(7) 99 | Should -Be 7
        }
    }
    It 'takes jitter from neighbours only, never across a lost ping' {
        InModuleScope ZazzopCS2 {
            (Get-CsLatencyStats @(10, 12, 9, 9)).JitterMs | Should -Be 1.67
            $r = Get-CsLatencyStats @(10, 12, $null, $null, 50, 51)
            $r.JitterMs | Should -Be 1.5; $r.Lost | Should -Be 2; $r.LossPercent | Should -Be 33.33; $r.LongestLoss | Should -Be 2; $r.P50Ms | Should -Be 31
        }
    }
    It 'handles <Case>' -ForEach @(@{ Case = 'no answer at all'; Samples = @($null, $null); Sent = 2; Lost = 2 }, @{ Case = 'no samples'; Samples = @(); Sent = 0; Lost = 0 }) {
        InModuleScope ZazzopCS2 -Parameters @{ Samples = $Samples; Sent = $Sent; Lost = $Lost } {
            param($Samples, $Sent, $Lost)
            $r = Get-CsLatencyStats $Samples
            $r.Sent | Should -Be $Sent; $r.Lost | Should -Be $Lost; $r.P50Ms | Should -BeNullOrEmpty; $r.JitterMs | Should -BeNullOrEmpty
        }
    }
    It 'grades <Ms> ms of added latency <Grade>' -ForEach @(@{ Ms = 0; Grade = 'A+' }, @{ Ms = 5; Grade = 'A' }, @{ Ms = 59.9; Grade = 'B' }, @{ Ms = 60; Grade = 'C' }, @{ Ms = 399; Grade = 'D' }, @{ Ms = 400; Grade = 'F' }) {
        InModuleScope ZazzopCS2 -Parameters @{ Ms = $Ms; Grade = $Grade } { param($Ms, $Grade) Get-CsBufferbloatGrade $Ms (Get-CsCatalog).Network.Diagnostics.Grades | Should -Be $Grade }
    }
    It 'stops waiting for a target that never answers' {
        InModuleScope ZazzopCS2 {
            Mock Send-CsPing { if ($Address -eq 'b') { return }; 10.0 }
            Mock Start-Sleep { }
            $r = @(Measure-CsLatency @(@{ Name = 'A'; Address = 'a' }, @{ Name = 'B'; Address = 'b' }) 20 1)
            $r[0].Sent | Should -Be 20; $r[0].Answers | Should -BeTrue
            $r[1].Sent | Should -Be 5; $r[1].Answers | Should -BeFalse
        }
    }
    It 'finds the path MTU, and knows a firewall from a router that names the limit' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsMtuSize { if ($Mtu -le 1492) { 'Success' } else { 'PacketTooBig' } }
            $r = Get-CsPathMtu '1.1.1.1'; $r.Bytes | Should -Be 1492; $r.Reported | Should -BeTrue
            Mock Test-CsMtuSize { if ($Mtu -le 1024) { 'Success' } else { 'Silent' } }
            $r = Get-CsPathMtu '1.1.1.1'; $r.Bytes | Should -Be 1024; $r.Reported | Should -BeFalse
            Mock Test-CsMtuSize { 'Silent' }
            Get-CsPathMtu '1.1.1.1' | Should -BeNullOrEmpty
        }
    }
}

Describe 'Connection test' {
    BeforeAll {
        InModuleScope ZazzopCS2 {
            function script:Get-TestFindings([object[]]$Latency, $Mtu = $null, $Bufferbloat = $null) {
                $r = [pscustomobject]@{ Latency = $Latency; PathMtu = $Mtu; Dns = $null; Bufferbloat = $Bufferbloat }
                $h = @{}
                foreach ($c in @(Get-CsNetworkFindings $r (Get-CsCatalog).Network.Diagnostics.Limits)) { $h[$c.Check] = $c }
                $h
            }
        }
    }
    It 'blames the local link when the router loses pings, the line when only the internet does' {
        InModuleScope ZazzopCS2 {
            $f = Get-TestFindings @((New-TestStats 'Router' 2 3 4), (New-TestStats 'A' 20 3 4), (New-TestStats 'B' 25 3 4))
            $f['Router'].Status | Should -Be 'warn'; $f['Packet loss'].Detail | Should -Match 'local link above'
            $f = Get-TestFindings @((New-TestStats 'Router' 2), (New-TestStats 'A' 20 3 4), (New-TestStats 'B' 25 3 4))
            $f['Router'].Status | Should -Be 'ok'; $f['Packet loss'].Status | Should -Be 'warn'; $f['Packet loss'].Detail | Should -Match 'provider'
        }
    }
    It 'does not blame the line for one target, one lost ping or a silent router' {
        InModuleScope ZazzopCS2 {
            (Get-TestFindings @((New-TestStats 'Router' 2), (New-TestStats 'A' 20 3 4), (New-TestStats 'B' 25)))['Packet loss'].Status | Should -Be 'skip'
            $f = Get-TestFindings @((New-TestStats 'Router' 2 0.83 1), (New-TestStats 'A' 20 0.83 1))
            $f['Router'].Status | Should -Be 'ok'; $f['Packet loss'].Status | Should -Be 'ok'
            (Get-TestFindings @((New-TestStats 'Router' $null 100 5 $null $false), (New-TestStats 'A' 20)))['Router'].Status | Should -Be 'skip'
        }
    }
    It 'says so when nothing answers' {
        InModuleScope ZazzopCS2 { (Get-TestFindings @((New-TestStats 'Router' 2), (New-TestStats 'A' $null 100 5 $null $false)))['Internet'].Status | Should -Be 'fail' }
    }
    It 'warns about a small MTU only when it was named' {
        InModuleScope ZazzopCS2 {
            $l = @(New-TestStats 'A' 20)
            (Get-TestFindings $l ([pscustomobject]@{ Bytes = 1492; Reported = $true }))['Path MTU'].Status | Should -Be 'ok'
            (Get-TestFindings $l ([pscustomobject]@{ Bytes = 1200; Reported = $true }))['Path MTU'].Status | Should -Be 'warn'
            (Get-TestFindings $l ([pscustomobject]@{ Bytes = 1024; Reported = $false }))['Path MTU'].Status | Should -Be 'skip'
        }
    }
    It 'gives a bufferbloat grade only when there was load' {
        InModuleScope ZazzopCS2 {
            $d = (Get-CsCatalog).Network.Diagnostics
            $t0 = [datetime]'2026-01-01'; $before = [pscustomobject]@{ Received = 0; Sent = 0; Time = $t0 }
            $idle = @((New-TestStats 'Router' 1), (New-TestStats 'A' 20), (New-TestStats 'B' 25)); $loaded = @((New-TestStats 'Router' 300), (New-TestStats 'A' 60), (New-TestStats 'B' 115))
            $r = Get-CsBufferbloat $idle $loaded $before ([pscustomobject]@{ Received = 125e6; Sent = 0; Time = $t0.AddSeconds(10) }) $d
            $r.DownMbps | Should -Be 100; $r.AddedMs | Should -Be 90; $r.Target | Should -Be 'B'; $r.Grade | Should -Be 'C'
            (Get-TestFindings $idle $null $r)['Bufferbloat'].Detail | Should -Match 'SQM'
            $r = Get-CsBufferbloat $idle $loaded $before ([pscustomobject]@{ Received = 1e6; Sent = 0; Time = $t0.AddSeconds(10) }) $d
            $r.Grade | Should -BeNullOrEmpty; $r.Note | Should -Match 'no real load'
        }
    }
    It 'stops early without a route, and puts no text into the JSON output' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsNetworkPath { }
            Mock Get-CsNetAdapters { throw 'WMI is broken' }
            Mock Get-CsTcpChecks { }
            Mock Write-Host { }
            Mock Measure-CsLatency { throw 'must not run' }
            (Test-CsNetwork).Findings[0].Status | Should -Be 'fail'
            Should -Invoke Write-Host -Times 0 -Exactly
        }
    }
    It 'pings only plain addresses from the relay list' {
        InModuleScope ZazzopCS2 {
            Mock Invoke-RestMethod { '{"pops":{"a":{"desc":"A","relays":[{"ipv4":"evil.example"}]},"b":{"desc":"B"},"c":{"desc":"C","relays":[{"ipv4":"255.255.255.255"}]}}}' | ConvertFrom-Json }
            { Get-CsSteamRelays } | Should -Throw '*no addresses*'
        }
    }
    It 'chooses the default route with the lowest metric' {
        InModuleScope ZazzopCS2 {
            Mock Get-NetRoute { if ($DestinationPrefix -eq '0.0.0.0/0') { foreach ($m in 50, 5) { [pscustomobject]@{ NextHop = "10.0.0.$m"; RouteMetric = 0; InterfaceMetric = $m; ifIndex = $m; InterfaceAlias = "if$m" } } } }
            $p = Get-CsNetworkPath
            $p.InterfaceIndex | Should -Be 5; $p.Gateway | Should -Be '10.0.0.5'; $p.Family | Should -Be 'IPv4'
            Mock Get-NetRoute { if ($DestinationPrefix -eq '0.0.0.0/0') { [pscustomobject]@{ NextHop = '0.0.0.0'; RouteMetric = 0; InterfaceMetric = 1; ifIndex = 3; InterfaceAlias = 'vpn' } } }
            (Get-CsNetworkPath).Gateway | Should -BeNullOrEmpty
        }
    }
    It 'logs every ping to a new file and never overwrites one' {
        InModuleScope ZazzopCS2 -Parameters @{ File = (Join-Path $TestDrive 'ping.csv') } {
            param($File)
            Mock Get-CsNetworkPath { [pscustomobject]@{ InterfaceIndex = 1; Interface = 'x'; Family = 'IPv4'; Gateway = '10.0.0.1' } }
            Mock Send-CsPing { if ($Address -eq '8.8.8.8') { return }; 1.25 }
            Mock Start-Sleep { }
            $r = @(Start-CsNetworkMonitor -Minutes 0.05 -Path $File)
            $r.Count | Should -Be 3
            $rows = @(Import-Csv $File)
            $rows.Count | Should -Be 9
            $rows[0].Target | Should -Be 'Router'; $rows[0].Lost | Should -Be '0'; $rows[0].Ms | Should -Match '^1\.[23]$'
            $rows[2].Lost | Should -Be '1'; $rows[2].Ms | Should -Be ''
            { Start-CsNetworkMonitor -Minutes 0.05 -Path $File } | Should -Throw '*exists already*'
        }
    }
}
