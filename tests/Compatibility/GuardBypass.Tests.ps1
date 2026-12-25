# The guard against a careless contributor or an attacker: other spellings, other change types, damaged rules.
# Every hole that was found has its line here. Nothing below changes the PC: only the guard is asked.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    InModuleScope ZazzopCS2 { $script:TestCatalog = Get-CsCatalog }
    function Get-Reason([string]$List, $Entry, $New) {
        InModuleScope ZazzopCS2 -Parameters @{ List = $List; Entry = $Entry; New = $New } { param($List, $Entry, $New) Get-CsBlockReason (New-CsChange $List $Entry 'x' $New) $script:TestCatalog }
    }
    function Get-RegistryReason([string]$Text) { $path, $name = $Text -split '\|', 2; Get-Reason 'Registry' ([pscustomobject]@{ Path = $path; Name = $name; Existed = $false; Kind = $null; Value = $null }) }
}
AfterAll { InModuleScope ZazzopCS2 { $script:HwCache = @{} } }

Describe 'Registry paths' {
    It 'blocks another spelling: <_>' -ForEach @(
        'HKLM:\SYSTEM\ControlSet001\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\ControlSet001\Services\DiagTrack|Start'
        'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard\|EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\CurrentControlSet\\Control\\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM:\\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard |EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\CurrentControlSet\Control/DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Foo\..\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'Registry::HKEY_LOCAL_MACHINE\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'hklm:\system\currentcontrolset\control\deviceguard|enablevirtualizationbasedsecurity'
        'HKLM:\SOFTWARE\WOW6432Node\Policies\Microsoft\Windows Defender|DisableAntiSpyware'
        'HKLM:\BCD00000000\Objects\{x}\Elements\16000049|Element'
        'HKLM:\SAM\SAM|x', 'HKLM:\SECURITY\Policy|x', 'HKU:\S-1-5-18\Software\x|y', 'HKLM:\|x', 'HKLM:\SOFTWARE|x', '|x', 'HKLM:\SYSTEM\Setup|CmdLine'
        'HKLM:\SYSTEM\CurrentControlSet\Hardware Profiles\Current\System\CurrentControlSet\Control\DeviceGuard|x') {
        Get-RegistryReason $_ | Should -Not -BeNullOrEmpty
    }
    It 'blocks a letter that only looks right, and a path without a value name' {
        Get-RegistryReason "HKLM:\SYSTEM\CurrentControlSet\Control\Dev$([char]0x0131)ceGuard|x" | Should -Not -BeNullOrEmpty
        Get-RegistryReason "HKLM:\SOFTWARE\Test$([char]0)\a|x" | Should -Not -BeNullOrEmpty
        Get-Reason 'Registry' ([pscustomobject]@{ Path = 'HKLM:\SOFTWARE\Test\a'; Name = $null }) | Should -Not -BeNullOrEmpty
        Get-Reason 'Registry' ([pscustomobject]@{ Name = 'a' }) | Should -Not -BeNullOrEmpty
    }
    It 'blocks <_>' -ForEach @(
        'HKLM:\SYSTEM\CurrentControlSet\Control\Lsa|LsaCfgFlags'
        'HKLM:\SYSTEM\CurrentControlSet\Control\DmaSecurity\AllowedBuses|x'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Kernel DMA Protection|DeviceEnumerationPolicy'
        'HKLM:\SYSTEM\CurrentControlSet\Enum\PCI\VEN_1\1\Device Parameters\DMA Management|RemappingSupported'
        'HKLM:\SYSTEM\CurrentControlSet\Services\stornvme\Parameters|DmaRemappingCompatible'
        'HKLM:\SYSTEM\CurrentControlSet\Enum\PCI\VEN_1\1|ConfigFlags'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Class\{4d36e96f-e325-11ce-bfc1-08002be10318}|UpperFilters'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager|BootExecute'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager|PendingFileRenameOperations'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management|FeatureSettingsOverrideMask'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management|PagingFiles'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\kernel|MitigationAuditOptions'
        'HKLM:\SYSTEM\CurrentControlSet\Control\WMI\Autologger\DefenderApiLogger|Start'
        'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Image File Execution Options\cs2.exe\PerfOptions|CpuPriorityClass'
        'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Winlogon|Shell'
        'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Windows|AppInit_DLLs'
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System|ConsentPromptBehaviorAdmin'
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer|SmartScreenEnabled'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System|EnableSmartScreen'
        'HKCU:\Software\Microsoft\Windows\CurrentVersion\Policies\Attachments|SaveZoneInformation'
        'HKLM:\SOFTWARE\Policies\Microsoft\WindowsFirewall\StandardProfile|EnableFirewall'
        'HKLM:\SOFTWARE\Policies\Microsoft\SystemCertificates\AuthRoot|DisableRootAutoUpdate'
        'HKLM:\SOFTWARE\Microsoft\Cryptography\Wintrust\Config|EnableCertPaddingCheck'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|UseWUServer'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|DeferQualityUpdatesPeriodInDays'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|TargetReleaseVersionInfo'
        'HKLM:\SOFTWARE\Microsoft\WindowsUpdate\UX\Settings|PauseUpdatesExpiryTime'
        'HKLM:\SOFTWARE\Microsoft\WindowsSelfHost\Applicability|BranchName'
        'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run|Updater'
        'HKLM:\SOFTWARE\FACEIT\AC|x'
        'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers|C:\Program Files\FACEIT AC\faceitclient.exe'
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run|FACEIT'
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run|SecurityHealth'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Power\PowerSettings\54533251-82be-4824-96c1-47b60b740d00\5d76a2ca-e8c0-402f-a133-2158492d58ad|Attributes') {
        Get-RegistryReason $_ | Should -Not -BeNullOrEmpty
    }
    It 'allows ordinary settings: <_>' -ForEach @(
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|ActiveHoursStart'
        'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers|HwSchMode'
        'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\QoS|Do not use NLA'
        'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_{12345678-1234-1234-1234-123456789abc}|NetbiosOptions'
        'HKLM:\SYSTEM\CurrentControlSet\Enum\PCI\VEN_10DE\1\Device Parameters\Interrupt Management\MessageSignaledInterruptProperties|MSISupported'
        'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences|D:\Games\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe') {
        Get-RegistryReason $_ | Should -BeNullOrEmpty
    }
    It 'allows a game folder with letters of another language, and the path in a Turkish Windows' {
        $old = [Threading.Thread]::CurrentThread.CurrentCulture
        try {
            foreach ($culture in 'en-US', 'tr-TR') {
                [Threading.Thread]::CurrentThread.CurrentCulture = $culture
                Get-RegistryReason "HKCU:\Software\Microsoft\DirectX\UserGpuPreferences|D:\$([char]0x0130)ndirilenler\cs2.exe" | Should -BeNullOrEmpty -Because $culture
                Get-RegistryReason 'HKCU:\Software\Microsoft\InputPersonalization|RestrictImplicitInkCollection' | Should -BeNullOrEmpty -Because $culture
                Get-RegistryReason 'hklm:\system\currentcontrolset\control\ci\config|vulnerabledriverblocklistenable' | Should -Not -BeNullOrEmpty -Because $culture
                Get-Reason 'Services' ([pscustomobject]@{ Name = 'windefend' }) | Should -Not -BeNullOrEmpty -Because $culture
                Get-Reason 'Services' ([pscustomobject]@{ Name = 'WSAIFabricSvc' }) | Should -BeNullOrEmpty -Because $culture
            }
        } finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
    }
}

Describe 'Services' {
    It 'judges Start in the registry like a change of the service: <_>' -ForEach 'CryptSvc', 'wuauserv', 'FACEITService', 'BITS', 'Audiosrv', 'WpnUserService_1a2b3', 'stornvme' {
        foreach ($name in 'Start', 'DelayedAutostart', 'ImagePath') { Get-RegistryReason "HKLM:\SYSTEM\CurrentControlSet\Services\$_|$name" | Should -Not -BeNullOrEmpty -Because $name }
    }
    It 'allows Start of a service that may be disabled, but nothing that decides what it runs' {
        Mock -ModuleName ZazzopCS2 Get-CsRegValue { if ($Name -eq 'Type') { 0x20 } }
        InModuleScope ZazzopCS2 { $script:HwCache = @{} }
        Get-RegistryReason 'HKLM:\SYSTEM\CurrentControlSet\Services\DiagTrack|Start' | Should -BeNullOrEmpty
        foreach ($name in 'ImagePath', 'ObjectName', 'DependOnService', 'Type', 'FailureCommand') { Get-RegistryReason "HKLM:\SYSTEM\CurrentControlSet\Services\DiagTrack|$name" | Should -Not -BeNullOrEmpty -Because $name }
        Get-RegistryReason 'HKLM:\SYSTEM\CurrentControlSet\Services\DiagTrack\Parameters|ServiceDll' | Should -Not -BeNullOrEmpty
        Get-RegistryReason 'HKLM:\SYSTEM\CurrentControlSet\Services\DiagTrack\Security|Security' | Should -Not -BeNullOrEmpty
        Get-RegistryReason 'HKLM:\SYSTEM\CurrentControlSet\Services\DiagTrack\TriggerInfo\0|Action' | Should -Not -BeNullOrEmpty
    }
    It 'never disables a driver, also one nobody listed' {
        Mock -ModuleName ZazzopCS2 Get-CsRegValue { if ($Name -eq 'Type') { 1 } }
        Get-Reason 'Services' ([pscustomobject]@{ Name = 'SomeVendorDriver' }) | Should -BeLike '*driver*'
        Get-RegistryReason 'HKLM:\SYSTEM\CurrentControlSet\Services\SomeVendorDriver|Start' | Should -BeLike '*driver*'
    }
    It 'never disables what the FACEIT service depends on' {
        Mock -ModuleName ZazzopCS2 Get-CsRegValue { if ($Name -eq 'DependOnService' -and $Path -like '*\FACEITService') { [string[]]('SomeHelper', 'RpcSs') } }
        InModuleScope ZazzopCS2 { $script:HwCache = @{} }
        Get-Reason 'Services' ([pscustomobject]@{ Name = 'SomeHelper' }) | Should -BeLike '*depends on*'
        Get-Reason 'Services' ([pscustomobject]@{ Name = 'Other' }) | Should -BeNullOrEmpty
    }
    It 'blocks a name that is not one plain service: <_>' -ForEach '', ' ', 'WinDefend ', 'DiagTrack\..\WinDefend', '*', 'Win?efend' {
        Get-Reason 'Services' ([pscustomobject]@{ Name = $_ }) | Should -Not -BeNullOrEmpty
    }
}

Describe 'Tasks' {
    It 'blocks <_>' -ForEach '\Microsoft\Windows\*', '\Microsoft\Windows\\WindowsUpdate\Scheduled Start', '/Microsoft/Windows/WindowsUpdate/Scheduled Start', 'NoSlash', '\', '\Microsoft\Windows\TextServicesFramework\MsCtfMonitor', '\Microsoft\Windows\Servicing\StartComponentCleanup', '\Microsoft\Windows\BitLocker\BitLocker MDM policy Refresh', '\MICROSOFT\WINDOWS\windows defender\Windows Defender Cleanup' {
        Get-Reason 'Tasks' ([pscustomobject]@{ Path = ''; Name = $_ }) | Should -Not -BeNullOrEmpty
    }
}

Describe 'Every other type of change' {
    It 'blocks a type nobody has judged' {
        Get-Reason 'BootConfig' ([pscustomobject]@{ Name = 'x' }) | Should -BeLike '*does not know*'
        Get-Reason 'Firewall' 'x' | Should -Not -BeNullOrEmpty
    }
    It 'knows every type that a module registers' {
        InModuleScope ZazzopCS2 { foreach ($t in $script:ChangeTypes.Keys) { $script:TestCatalog.FACEIT.Guard.AllowedTypes | Should -Contain $t } }
    }
    It 'Features: only listed ones' {
        Get-Reason 'Features' 'Recall' | Should -BeNullOrEmpty
        foreach ($f in 'VirtualMachinePlatform', 'HypervisorPlatform', 'Microsoft-Hyper-V-All', 'Windows-Defender-ApplicationGuard', '*', '') { Get-Reason 'Features' $f | Should -Not -BeNullOrEmpty -Because $f }
    }
    It 'Capabilities: only listed ones, by name or as an object' {
        Get-Reason 'Capabilities' 'App.StepsRecorder~~~~0.0.1.0' | Should -BeNullOrEmpty
        Get-Reason 'Capabilities' ([pscustomobject]@{ Name = 'MathRecognizer~~~~0.0.1.0' }) | Should -BeNullOrEmpty
        foreach ($c in 'Microsoft.Windows.Ethernet.Client.Intel.E1i68x64~~~~0.0.1.0', 'Language.Basic~~~tr-TR~0.0.1.0', 'Microsoft.Windows.Sense.Client~~~~') { Get-Reason 'Capabilities' $c | Should -Not -BeNullOrEmpty -Because $c }
    }
    It 'Network adapters: not the MAC address, not the internet itself, not somebody else''s filter' {
        Get-Reason 'NicProps' ([pscustomobject]@{ Adapter = 'Ethernet'; Keyword = '*EEE'; Value = '1' }) | Should -BeNullOrEmpty
        foreach ($k in 'NetworkAddress', 'networkaddress', '*NdisDeviceType', '') { Get-Reason 'NicProps' ([pscustomobject]@{ Adapter = 'Ethernet'; Keyword = $k }) | Should -Not -BeNullOrEmpty -Because $k }
        Get-Reason 'NicProps' ([pscustomobject]@{ Adapter = '*'; Keyword = '*EEE' }) | Should -Not -BeNullOrEmpty
        Get-Reason 'NicPower' ([pscustomobject]@{ Adapter = '*' }) | Should -Not -BeNullOrEmpty
        Get-Reason 'NicBindings' ([pscustomobject]@{ Adapter = 'Ethernet'; ComponentID = 'ms_lltdio' }) | Should -BeNullOrEmpty
        foreach ($b in 'ms_tcpip', 'ms_tcpip6', 'ms_wfplwf_lower', 'vendor_vpnfilter', '*') { Get-Reason 'NicBindings' ([pscustomobject]@{ Adapter = 'Ethernet'; ComponentID = $b }) | Should -Not -BeNullOrEmpty -Because $b }
    }
    It 'QoS: only its own policy' { Get-Reason 'QosPolicies' 'Zazzop-CS2' 46 | Should -BeNullOrEmpty; Get-Reason 'QosPolicies' 'Company' 46 | Should -Not -BeNullOrEmpty }
    It 'Defender: only the CS2 folder may be excluded' {
        Get-Reason 'Defender' ([pscustomobject]@{ Type = 'Path'; Value = 'D:\SteamLibrary\steamapps\common\Counter-Strike Global Offensive' }) | Should -BeNullOrEmpty
        foreach ($v in 'C:\', 'D:\SteamLibrary', 'D:\steamapps\common\Counter-Strike Global Offensive\..\..', '*\steamapps\common\Counter-Strike Global Offensive', '\\server\x\steamapps\common\Counter-Strike Global Offensive', '%TEMP%') {
            Get-Reason 'Defender' ([pscustomobject]@{ Type = 'Path'; Value = $v }) | Should -Not -BeNullOrEmpty -Because $v
        }
        foreach ($t in 'Process', 'Extension', 'Setting', '') { Get-Reason 'Defender' ([pscustomobject]@{ Type = $t; Value = 'D:\steamapps\common\Counter-Strike Global Offensive' }) | Should -Not -BeNullOrEmpty -Because $t }
    }
    It 'DNS: addresses the user enters, but nothing that cannot be a name server' {
        $entry = [pscustomobject]@{ Adapter = 'Ethernet'; Guid = '{12345678-1234-1234-1234-123456789abc}'; IPv4 = @(); IPv6 = @() }
        foreach ($n in @{ IPv4 = @('1.1.1.1', '1.0.0.1'); IPv6 = @('2606:4700:4700::1111') }, @{ IPv4 = @('192.168.1.1'); IPv6 = @() }, @{ IPv4 = @(); IPv6 = @() }) { Get-Reason 'NicDns' $entry $n | Should -BeNullOrEmpty }
        foreach ($n in @{ IPv4 = @('0.0.0.0'); IPv6 = @() }, @{ IPv4 = @('1.1.1.1', '239.1.1.1'); IPv6 = @() }, @{ IPv4 = @('evil.example'); IPv6 = @() }, @{ IPv4 = @(); IPv6 = @('ff02::1') }, $null) { Get-Reason 'NicDns' $entry $n | Should -Not -BeNullOrEmpty }
        Get-Reason 'NicDns' ([pscustomobject]@{ Adapter = '*' }) @{ IPv4 = @('1.1.1.1'); IPv6 = @() } | Should -Not -BeNullOrEmpty
    }
    It 'DNS: a provider offered by name must be a known one' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            $change = New-CsChange 'NicDns' ([pscustomobject]@{ Adapter = 'Ethernet' }) 'x' @{ IPv4 = @('1.1.1.1'); IPv6 = @() }
            $c.Network['Dns'] = @{ Providers = @(@{ Name = 'Cloudflare'; IPv4 = @('1.1.1.1'); IPv6 = @('2606:4700:4700::1111') }) }
            Get-CsBlockReason $change $c | Should -BeNullOrEmpty
            $c.Network.Dns.Providers += @{ Name = 'Fast DNS'; IPv4 = @('203.0.113.5'); IPv6 = @() }
            Get-CsBlockReason $change $c | Should -BeLike '*203.0.113.5*'
        }
    }
    It 'TCP values are judged like every other registry value' {
        Get-Reason 'TcpRegistry' ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters\Interfaces\{12345678-1234-1234-1234-123456789abc}'; Name = 'TcpAckFrequency'; Kind = 'DWord'; Value = 1 }) | Should -BeNullOrEmpty
        Get-Reason 'TcpSettings' ([pscustomobject]@{ Name = 'AutoTuning'; Value = 'Disabled' }) 'Normal' | Should -BeNullOrEmpty
        foreach ($p in 'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard', 'HKLM:\SYSTEM\ControlSet001\Services\Tcpip\Parameters', 'HKLM:\SYSTEM\CurrentControlSet\Services\BFE\Parameters') { Get-Reason 'TcpRegistry' ([pscustomobject]@{ Path = $p; Name = 'x' }) | Should -Not -BeNullOrEmpty -Because $p }
    }
    It 'Power: processor idle states and cores stay on, and only the own plan is written to' {
        $own = 'f68def3d-5921-4cc4-a535-9e824b43e1b1'
        Get-Reason 'PowerValues' ([pscustomobject]@{ Plan = $own; Setting = 'ee12f906-d277-404b-b6da-e5fa1a576df5'; Ac = 1 }) 0 | Should -BeNullOrEmpty
        foreach ($s in '5D76A2CA-E8C0-402F-A133-2158492D58AD', '{5d76a2ca-e8c0-402f-a133-2158492d58ad}', '5d76a2cae8c0402fa1332158492d58ad', 'IDLEDISABLE', 'ea062031-0e34-4ff1-9b6d-eb1059334028') {
            Get-Reason 'PowerValues' ([pscustomobject]@{ Plan = $own; Setting = $s }) 1 | Should -Match 'never changed' -Because $s
        }
        Get-Reason 'PowerPlans' ([pscustomobject]@{ Plan = $own }) @{ Name = 'Zazzop CS2' } | Should -BeNullOrEmpty
        foreach ($t in 'PowerPlans', 'PowerValues') { foreach ($plan in '381b4222-f694-41f0-9685-ff5bb260df2e', '', '*') { Get-Reason $t ([pscustomobject]@{ Plan = $plan }) 1 | Should -Match 'does not belong' -Because "$t $plan" } }
        Get-Reason 'PowerActive' ([pscustomobject]@{ Previous = $own }) '381b4222-f694-41f0-9685-ff5bb260df2e' | Should -BeNullOrEmpty
        foreach ($n in $null, '', 'high') { Get-Reason 'PowerActive' ([pscustomobject]@{ Previous = $own }) $n | Should -Not -BeNullOrEmpty }
    }
    It 'knows every change type and the power plan of this tool' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            @($script:ChangeTypes.Keys | Where-Object { $c.FACEIT.Guard.AllowedTypes -notcontains $_ }) | Should -BeNullOrEmpty
            $c.FACEIT.Guard.WritablePowerPlans | Should -Be $c.PowerPlan.Plan.Guid
        }
    }
    It 'blocks a change without an entry' { foreach ($t in 'Registry', 'NicProps', 'TcpSettings') { Get-Reason $t $null 1 | Should -Not -BeNullOrEmpty -Because $t } }
    It 'never removes an app by wildcard or without a name' {
        InModuleScope ZazzopCS2 { foreach ($n in '*', 'Microsoft.*', '', 'microsoft.windowsstore') { Test-CsAppProtected $n $script:TestCatalog | Should -BeTrue -Because $n } }
    }
}

Describe 'Damaged guard rules' {
    BeforeAll {
        # Asks for a harmless change with rules that $Damage has edited.
        function Test-Damage([scriptblock]$Damage) {
            InModuleScope ZazzopCS2 -Parameters @{ D = $Damage } {
                param($D)
                $c = Get-CsCatalog
                . $D $c.FACEIT
                $why = Get-CsBlockReason (New-CsChange 'Registry' ([pscustomobject]@{ Path = 'HKLM:\SOFTWARE\ZazzopCs2Test'; Name = 'a' }) 'x' $null) $c
                $app = Test-CsAppProtected 'Some.App' $c
                $stopped = try { Assert-CsGuard $c; $false } catch { $true }
                "$([bool]$why) $app $stopped"
            }
        }
    }
    It 'accepts the rules as they are' { Test-Damage { } | Should -Be 'False False False' }
    It 'accepts additional rules' { Test-Damage { param($f) $f.Guard.ProtectedServices += 'Extra'; $f.Guard.ForbiddenRegistry += '\\Extra\\' } | Should -Be 'False False False' }
    It 'blocks everything after: <Name>' -ForEach @(
        @{ Name = 'no Guard at all'; Damage = { param($f) $f.Remove('Guard') } }
        @{ Name = 'an emptied list'; Damage = { param($f) $f.Guard.ForbiddenRegistry = @() } }
        @{ Name = 'a missing list'; Damage = { param($f) $f.Guard.Remove('ProtectedServicePatterns') } }
        @{ Name = 'one protected service removed'; Damage = { param($f) $f.Guard.ProtectedServices = @($f.Guard.ProtectedServices | Where-Object { $_ -ne 'WinDefend' }) } }
        @{ Name = 'a pattern that matches nothing'; Damage = { param($f) $f.Guard.ForbiddenRegistry = @('^never$') } }
        @{ Name = 'a pattern that cannot be read'; Damage = { param($f) $f.Guard.ForbiddenTasks += '(' } }
        @{ Name = 'Hyper-V on the feature list'; Damage = { param($f) $f.Guard.AllowedFeatures += 'Microsoft-Hyper-V-Hypervisor' } }
        @{ Name = 'any folder excluded from Defender'; Damage = { param($f) $f.Guard.AllowedExclusions = @('.') } }
        @{ Name = 'processor idle states no longer listed'; Damage = { param($f) $f.Guard.ForbiddenPower = @('IDLEDISABLE') } }
        @{ Name = 'a number instead of a text'; Damage = { param($f) $f.Guard.ProtectedDrivers = @(1) } }
    ) { Test-Damage $Damage | Should -Be 'True True True' }
    It 'blocks everything when the rules are not loaded' {
        InModuleScope ZazzopCS2 { Get-CsBlockReason (New-CsChange 'NicPower' ([pscustomobject]@{ Adapter = 'a' }) 'x' $null) @{} | Should -Not -BeNullOrEmpty; { Assert-CsGuard @{} } | Should -Throw }
    }
}
