# Network module: adapters, step, TCP repair, and undoing DNS changes of older versions. Every command that could change the PC is mocked,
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
        }
    }
    It 'repairs what a tweak guide changed' {
        InModuleScope ZazzopCS2 {
            $script:tcp.AutoTuning = 'Disabled'; $script:tcp.TaskOffload = 'Disabled'
            Mock Get-CsTcpLeftovers { [pscustomobject]@{ Path = "$script:TcpipKey\Interfaces\{12345678-1234-1234-1234-123456789abc}"; Name = 'TcpAckFrequency'; Kind = 'DWord'; Value = 1 } }
            Mock Get-CsRegValue { -1 } -ParameterFilter { $Name -eq 'NetworkThrottlingIndex' }
            Mock Get-CsRegState { @{ Existed = $true; Kind = 'DWord'; Value = -1 } }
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
        InModuleScope ZazzopCS2 -Parameters @{ Text = $Text; Family = $Family; Out = $Out } { param($Text, $Family, $Out) $a = ConvertTo-CsDnsAddress $Text; $a.Family | Should -Be $Family; $a.Address | Should -Be $Out }
    }
    It 'refuses <_>' -ForEach '', '1', '1.1.1', '1.1.1.256', '01.1.1.1', '1.1.1.1.1', ' 1.1.1.1', "1.1.1.1`n", '1.1.1.1:53', '[::1]', 'dns.google', 'fe80::1%eth0', '1.1.1.1;calc' {
        InModuleScope ZazzopCS2 -Parameters @{ Text = $_ } { param($Text) ConvertTo-CsDnsAddress $Text | Should -BeNullOrEmpty }
    }
    It 'reads servers that Windows padded with NUL characters' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { if ($Name -eq 'NameServer' -and $Path -like '*\Tcpip\*') { "1.1.1.1,1.0.0.1$([string][char]0 * 9)" } }
            $r = Get-CsStaticDns '{12345678-1234-1234-1234-123456789abc}'
            $r.Readable | Should -BeTrue; $r.IPv4 | Should -Be @('1.1.1.1', '1.0.0.1')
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

Describe 'DNS changes in backups of older versions' {
    BeforeEach {
        InModuleScope ZazzopCS2 {
            $script:dns = @{ IPv4 = @(); IPv6 = @(); Readable = $true; PerNetwork = $false }
            $script:stuck = $false
            Mock Write-Host { }
            Mock Start-Sleep { }
            Mock Get-NetAdapter { New-TestAdapter }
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
    It 'puts back what was there: <Case>' -ForEach @(
        @{ Case = 'automatic'; V4 = @(); V6 = @() }
        @{ Case = 'IPv4 by hand'; V4 = @('192.168.1.10'); V6 = @() }
        @{ Case = 'both by hand'; V4 = @('192.168.1.10', '9.9.9.9'); V6 = @('fd00::1') }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ V4 = $V4; V6 = $V6 } {
            param($V4, $V6)
            $script:dns.IPv4 = @('1.1.1.1', '1.0.0.1'); $script:dns.IPv6 = @('2606:4700:4700::1111')   # what the old run had set
            Mock Get-CsEntryAdapter { New-TestAdapter }
            # Through JSON, as in a backup file.
            $entry = [pscustomobject]@{ Adapter = 'Ethernet'; Guid = '{12345678-1234-1234-1234-123456789abc}'; IPv4 = @($V4); IPv6 = @($V6) } | ConvertTo-Json -Depth 5 | ConvertFrom-Json
            Test-CsRestoreEntry 'NicDns' $entry (Get-CsCatalog) | Should -BeTrue
            Restore-CsEntry 'NicDns' $entry | Should -Be 'Done'
            ($script:dns.IPv4 -join ',') | Should -Be ($V4 -join ','); ($script:dns.IPv6 -join ',') | Should -Be ($V6 -join ',')
        }
    }
    It 'says so when Windows does not take the servers, and leaves the old ones' {
        InModuleScope ZazzopCS2 {
            $script:dns.IPv4 = @('192.168.1.10'); $script:stuck = $true
            $c = New-CsChange 'NicDns' ([pscustomobject]@{ Adapter = 'Ethernet'; Guid = '{12345678-1234-1234-1234-123456789abc}'; IPv4 = @('192.168.1.10'); IPv6 = @() }) 'x' @{ IPv4 = @('9.9.9.9'); IPv6 = @() }
            { Invoke-CsChange $c } | Should -Throw '*did not take over*'
            $script:dns.IPv4 | Should -Be @('192.168.1.10')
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
