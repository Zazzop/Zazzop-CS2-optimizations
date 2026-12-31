# Unit tests of the debloat modules: services, tasks, apps, features, startup, privacy. Nothing here changes the PC.

BeforeAll {
    Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    InModuleScope ZazzopCS2 {
        # name = @(start, type, dependencies)
        function script:New-TestTable([hashtable]$Services) {
            $t = @{}
            foreach ($n in $Services.Keys) { $s = @($Services[$n]); $t[$n] = [pscustomobject]@{ Name = $n; Start = $s[0]; Type = $s[1]; DependsOn = @($s | Select-Object -Skip 2) } }
            $t
        }
        function script:Get-TestAction($Plan, [string]$Name) { @($Plan | Where-Object { $_.Name -eq $Name } | ForEach-Object { $_.Action }) -join '' }
        function script:New-TestApp([string]$Name, [hashtable]$More = @{}) {
            $p = @{ Name = $Name; PackageFullName = "${Name}_1_x64"; IsFramework = $false; NonRemovable = $false; SignatureKind = 'Store'; Dependencies = @() }
            foreach ($k in $More.Keys) { $p[$k] = $More[$k] }
            [pscustomobject]$p
        }
    }
}

Describe 'Service classification' {
    It 'maps the per-user copy of a service to its template, and nothing else' {
        InModuleScope ZazzopCS2 {
            $t = New-TestTable @{ CDPUserSvc = 2, 0x60; CDPUserSvc_1a2b3 = 2, 0xE0; Vendor = 2, 0x10; Vendor_12 = 2, 0x10 }
            Get-CsServiceTemplate 'CDPUserSvc_1a2b3' $t | Should -Be 'CDPUserSvc'
            Get-CsServiceTemplate 'Vendor_12' $t | Should -Be 'Vendor_12' -Because 'Vendor is no per-user template'
            Get-CsServiceTemplate 'Other_abc' $t | Should -Be 'Other_abc'
        }
    }
    It '<Name> is <Category>' -TestCases @(
        @{ Name = 'WinDefend'; Category = 'SecurityCritical' }, @{ Name = 'wuauserv'; Category = 'SecurityCritical' }
        @{ Name = 'FACEITService'; Category = 'Gaming' }, @{ Name = 'Steam Client Service'; Category = 'Gaming' }
        @{ Name = 'Audiosrv'; Category = 'Essential' }, @{ Name = 'bthserv'; Category = 'HardwareDependent' }
        @{ Name = 'NVDisplay.ContainerLocalSystem'; Category = 'HardwareDependent' }, @{ Name = 'DiagTrack'; Category = 'Unnecessary' }
        @{ Name = 'WSearch'; Category = 'Optional' }, @{ Name = 'DPS'; Category = 'Experimental' }, @{ Name = 'SomeVendorAgent'; Category = 'Unknown' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Name = $Name; Category = $Category } { param($Name, $Category) (Get-CsServiceCategory $Name (Get-CsCatalog)).Category | Should -Be $Category }
    }
    It 'switches off nothing that the classification or the guard calls needed' {
        InModuleScope ZazzopCS2 {
            $all = Get-CsCatalog; $data = $all.Services
            $top = @{ Tier = 'Extreme' }
            $listed = @(foreach ($k in 'Services', 'UserServices') { Get-CsTierItems $data $top $k }) + @(Get-CsTierItems $data $top 'Groups' | ForEach-Object { @($_.Services) + @($_.UserServices) }) | Where-Object { $_ }
            foreach ($n in $listed) {
                foreach ($k in $data.Categories.Keys) { @($data.Categories[$k] | Where-Object { $n -like $_ }) | Should -BeNullOrEmpty -Because "$n is listed and also $k" }
                $all.FACEIT.Guard.ProtectedServices | Should -Not -Contain $n
            }
            foreach ($u in $data.InUse) { foreach ($n in $u.Services) { $listed | Should -Contain $n } }
        }
    }
}

Describe 'Service plan' {
    BeforeEach {
        InModuleScope ZazzopCS2 {
            Mock Test-CsHardware { $false }
            Mock Test-CsServiceInUse { $false }
        }
    }
    It 'follows a chain of dependencies' {
        InModuleScope ZazzopCS2 {
            # VendorVpn stays, needs lmhosts, and that needs WebClient here.
            $t = New-TestTable @{ VendorVpn = 2, 0x10, 'lmhosts'; lmhosts = 3, 0x20, 'WebClient'; WebClient = 3, 0x20; ALG = 3, 0x10 }
            $plan = @(Get-CsServicePlan (Get-CsCatalog) @{ Tier = 'Safe' } $t)
            Get-TestAction $plan 'lmhosts' | Should -Be 'Keep'
            Get-TestAction $plan 'WebClient' | Should -Be 'Keep'
            Get-TestAction $plan 'ALG' | Should -Be 'Disable'
            Get-TestAction $plan 'VendorVpn' | Should -Be '' -Because 'other software is not part of the plan'
            @($plan | Where-Object { $_.Name -eq 'lmhosts' })[0].Why | Should -Match 'VendorVpn'
        }
    }
    It 'ignores dependents that are disabled or go too' {
        InModuleScope ZazzopCS2 {
            $t = New-TestTable @{ Old = 4, 0x10, 'lmhosts'; lmhosts = 3, 0x20; SSDPSRV = 3, 0x20; upnphost = 3, 0x20, 'SSDPSRV' }
            $plan = @(Get-CsServicePlan (Get-CsCatalog) @{ Tier = 'Safe' } $t)
            Get-TestAction $plan 'lmhosts' | Should -Be 'Disable'
            Get-TestAction $plan 'SSDPSRV' | Should -Be 'Disable'
        }
    }
    It 'keeps connection sharing for WSL, Docker and Sandbox' {
        InModuleScope ZazzopCS2 {
            $all = Get-CsCatalog
            Get-TestAction @(Get-CsServicePlan $all @{ Tier = 'Safe' } (New-TestTable @{ SharedAccess = 3, 0x20; hns = 3, 0x20 })) 'SharedAccess' | Should -Be 'Keep'
            Get-TestAction @(Get-CsServicePlan $all @{ Tier = 'Safe' } (New-TestTable @{ SharedAccess = 3, 0x20 })) 'SharedAccess' | Should -Be 'Disable'
        }
    }
    It 'keeps what is in use, Xbox sign-in only in Safe' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsServiceInUse { $true }
            $t = New-TestTable @{ XblAuthManager = 3, 0x20; TermService = 3, 0x20; LanmanServer = 2, 0x20 }
            $safe = @(Get-CsServicePlan (Get-CsCatalog) @{ Tier = 'Safe' } $t); $aggressive = @(Get-CsServicePlan (Get-CsCatalog) @{ Tier = 'Aggressive' } $t)
            Get-TestAction $safe 'XblAuthManager' | Should -Be 'Keep'
            Get-TestAction $aggressive 'XblAuthManager' | Should -Be 'Disable'
            foreach ($n in 'TermService', 'LanmanServer') { Get-TestAction $aggressive $n | Should -Be 'Keep' }
        }
    }
    It 'keeps hardware groups when the hardware is there or the user asks' {
        InModuleScope ZazzopCS2 {
            $t = New-TestTable @{ bthserv = 3, 0x20; BluetoothUserService = 3, 0x60; Spooler = 2, 0x110 }
            $all = Get-CsCatalog
            Get-TestAction @(Get-CsServicePlan $all @{ Tier = 'Extreme' } $t) 'bthserv' | Should -Be 'Disable'
            Get-TestAction @(Get-CsServicePlan $all @{ Tier = 'Extreme'; KeepBluetooth = $true } $t) 'BluetoothUserService' | Should -Be 'Keep'
            Mock Test-CsHardware { $true } -ParameterFilter { $Kind -eq 'Printer' }
            Get-TestAction @(Get-CsServicePlan $all @{ Tier = 'Extreme' } $t) 'Spooler' | Should -Be 'Keep'
        }
    }
    It 'accepts -KeepService as one text or as a list, and keeps what that service needs' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsHardware { $false }
            $t = New-TestTable @{ fdPHost = 3, 0x20; FDResPub = 3, 0x20, 'fdPHost'; ALG = 3, 0x10 }
            foreach ($keep in 'FDResPub, ALG', @('FDResPub', 'ALG')) {
                $plan = @(Get-CsServicePlan (Get-CsCatalog) @{ Tier = 'Safe'; KeepService = $keep } $t)
                foreach ($n in 'FDResPub', 'fdPHost', 'ALG') { Get-TestAction $plan $n | Should -Be 'Keep' }
            }
        }
    }
    It 'the step plans only the services to disable' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsServiceTable { New-TestTable @{ ALG = 3, 0x10; RemoteRegistry = 4, 0x20; lmhosts = 3, 0x20; Vpn = 2, 0x10, 'lmhosts' } }
            Mock Get-Service { }
            $names = @(Step-Services (Get-CsCatalog) @{ Tier = 'Safe' } 6>$null | Where-Object { $_.List -eq 'Services' } | ForEach-Object { $_.Entry.Name })
            $names | Should -Be @('ALG')
        }
    }
    It 'reports every service with its category and all three tiers' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsServiceTable { New-TestTable @{ WSearch = 2, 0x10; SomeVendor = 2, 0x10; ADriver = 1, 1; DiagTrack = 4, 0x10 } }
            Mock Get-Service { [pscustomobject]@{ Name = 'WSearch'; Status = 'Running' } }
            $rows = @(Get-CsServiceReport)
            $rows.Name | Should -Be @('DiagTrack', 'SomeVendor', 'WSearch') -Because 'drivers are left out'
            $w = $rows | Where-Object { $_.Name -eq 'WSearch' }
            "$($w.State) $($w.Safe) $($w.Aggressive) $($w.Extreme)" | Should -Be 'Running Leave Disable Disable'
            ($rows | Where-Object { $_.Name -eq 'DiagTrack' }).Safe | Should -Be 'Off'
            ($rows | Where-Object { $_.Name -eq 'SomeVendor' }).Extreme | Should -Be 'Leave'
        }
    }
}

Describe 'A PC that an organisation manages' {
    It 'keeps the services management needs' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsHardware { $false }
            Mock Test-CsServiceInUse { $Check -eq 'Managed' }
            $t = New-TestTable @{ dmwappushservice = 3, 0x20; WinRM = 3, 0x20; RetailDemo = 3, 0x20 }
            $plan = @(Get-CsServicePlan (Get-CsCatalog) @{ Tier = 'Extreme' } $t)
            Get-TestAction $plan 'dmwappushservice' | Should -Be 'Keep'
            Get-TestAction $plan 'WinRM' | Should -Be 'Keep'
            Get-TestAction $plan 'RetailDemo' | Should -Be 'Disable'
        }
    }
    It 'is told by the domain or an enrollment with a provider' {
        InModuleScope ZazzopCS2 {
            $key = { param($State, $Provider) $k = [pscustomobject]@{ S = $State; P = $Provider }; $k | Add-Member ScriptMethod GetValue { param($n) if ($n -eq 'ProviderID') { $this.P } else { $this.S } } -PassThru }
            Mock Test-CsHardware { $false }
            Mock Get-ChildItem { & $key 1 $null }.GetNewClosure()
            Test-CsManaged | Should -BeFalse -Because 'a private Microsoft account has no provider'
            Mock Get-ChildItem { & $key 1 'MS DM Server' }.GetNewClosure()
            Test-CsManaged | Should -BeTrue
            Mock Get-ChildItem { }
            Test-CsManaged | Should -BeFalse
            Mock Test-CsHardware { $true }
            Test-CsManaged | Should -BeTrue
        }
    }
}

Describe 'Hardware that cannot be told' {
    It 'an unknown kind of disk counts as a hard disk, so SysMain stays' {
        InModuleScope ZazzopCS2 {
            foreach ($x in @('HDD', $true), @('Unspecified', $true), @('', $true), @('SSD', $false), @('SCM', $false)) {
                $script:HwCache = @{}
                $media = $x[0]
                Mock Get-CsSystemDiskKind { $media }.GetNewClosure()
                Test-CsHardware 'Hdd' | Should -Be $x[1] -Because "a disk of kind '$media'"
            }
            $script:HwCache = @{}
        }
    }
    It 'the printers of another account cannot be seen, so printing stays' {
        InModuleScope ZazzopCS2 {
            $script:HwCache = @{}
            Mock Get-CsPrinterNames { }
            Mock Get-CsUserMismatch { 'PC\Other' }
            Test-CsHardware 'Printer' | Should -BeTrue
            $script:HwCache = @{}
            Mock Get-CsUserMismatch { }
            Test-CsHardware 'Printer' | Should -BeFalse
            $script:HwCache = @{}
        }
    }
}

Describe 'In-use checks' {
    It 'count as in use when they cannot run' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { throw 'no access' }
            Mock Get-CimInstance { throw 'no WMI' }
            foreach ($check in 'RemoteDesktop', 'XboxGames', 'LowMemory', 'Managed', 'not a check') { Test-CsServiceInUse $check | Should -BeTrue -Because $check }
        }
    }
    It 'read the settings of the PC' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { 1 }
            Test-CsServiceInUse 'RemoteDesktop' | Should -BeFalse
            Mock Get-CsRegValue { }
            Test-CsServiceInUse 'XboxGames' | Should -BeFalse
            Mock Get-CimInstance { [pscustomobject]@{ TotalPhysicalMemory = 32GB } }
            Test-CsServiceInUse 'LowMemory' | Should -BeFalse
        }
    }
}

Describe 'Scheduled tasks' {
    It 'classifies every listed task, and lists none of a category that must stay' {
        InModuleScope ZazzopCS2 {
            $all = Get-CsCatalog
            $keep = @($all.ScheduledTasks.Categories | Where-Object { $_.Keep } | ForEach-Object { $_.Name })
            foreach ($n in @(Get-CsTierItems $all.ScheduledTasks @{ Tier = 'Extreme' } 'Tasks')) {
                $category = Get-CsTaskCategory $n $all
                $category | Should -Not -Be 'ThirdParty' -Because $n
                $keep | Should -Not -Contain $category -Because $n
            }
        }
    }
    It '<Path> is <Category>' -TestCases @(
        @{ Path = '\Microsoft\Windows\WindowsUpdate\Scheduled Start'; Category = 'Update' }, @{ Path = '\Microsoft\Windows\Windows Defender\Windows Defender Scheduled Scan'; Category = 'Security' }
        @{ Path = '\FACEIT Updater'; Category = 'AntiCheat' }, @{ Path = '\Microsoft\Windows\SystemRestore\SR'; Category = 'Recovery' }, @{ Path = '\NvDriverUpdateCheckDaily_{1}'; Category = 'Driver' }
        @{ Path = '\Vendor\Update'; Category = 'ThirdParty' }, @{ Path = '\Microsoft\Windows\Defrag\ScheduledDefrag'; Category = 'Maintenance' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Path = $Path; Category = $Category } { param($Path, $Category) Get-CsTaskCategory $Path (Get-CsCatalog) | Should -Be $Category }
    }
    It 'leaves the Xbox save task in Safe while Xbox app games are installed' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsServiceInUse { $true }
            Mock Get-ScheduledTask { [pscustomobject]@{ TaskPath = '\Microsoft\XblGameSave\'; TaskName = 'XblGameSaveTask'; State = 'Ready' } }
            @(Step-Tasks (Get-CsCatalog) @{ Tier = 'Safe'; KeepOneDrive = $true } 6>$null).Count | Should -Be 0
            @(Step-Tasks (Get-CsCatalog) @{ Tier = 'Aggressive'; KeepOneDrive = $true } 6>$null).Count | Should -Be 1
            $row = @(Get-CsTaskReport -Options @{ KeepOneDrive = $true })[0]
            "$($row.Category) $($row.Safe) $($row.Aggressive)" | Should -Be 'Sync Leave Disable'
        }
    }
}

Describe 'App plan' {
    BeforeEach { InModuleScope ZazzopCS2 { Mock Test-CsHardware { $false }; Mock Test-CsServiceInUse { $false } } }
    It 'keeps frameworks, system apps and apps that cannot be removed' {
        InModuleScope ZazzopCS2 {
            $apps = @((New-TestApp 'Microsoft.BingNews' @{ IsFramework = $true }), (New-TestApp 'Microsoft.BingWeather' @{ NonRemovable = $true }), (New-TestApp 'Microsoft.Todos' @{ SignatureKind = 'System' }), (New-TestApp 'MSTeams'))
            $plan = @(Get-CsAppPlan (Get-CsCatalog) @{ Tier = 'Aggressive' } $apps @())
            foreach ($n in 'Microsoft.BingNews', 'Microsoft.BingWeather', 'Microsoft.Todos') { Get-TestAction $plan $n | Should -Be 'Keep' }
            Get-TestAction $plan 'MSTeams' | Should -Be 'Remove'
        }
    }
    It 'keeps an app that a remaining app needs, along the whole chain' {
        InModuleScope ZazzopCS2 {
            $dep = { param($n) @{ Dependencies = @([pscustomobject]@{ Name = $n }) } }
            $apps = @((New-TestApp 'Vendor.App' (& $dep 'Microsoft.Todos')), (New-TestApp 'Microsoft.Todos' (& $dep 'MSTeams')), (New-TestApp 'MSTeams' (& $dep 'MSTeams'))
                (New-TestApp 'Microsoft.BingNews' (& $dep 'Microsoft.BingWeather')), (New-TestApp 'Microsoft.BingWeather' (& $dep 'Microsoft.BingWeather')))
            $plan = @(Get-CsAppPlan (Get-CsCatalog) @{ Tier = 'Aggressive' } $apps @())
            Get-TestAction $plan 'Microsoft.Todos' | Should -Be 'Keep'
            Get-TestAction $plan 'MSTeams' | Should -Be 'Keep'
            foreach ($n in 'Microsoft.BingNews', 'Microsoft.BingWeather') { Get-TestAction $plan $n | Should -Be 'Remove' -Because 'both go, and a reference to itself does not count' }
        }
    }
    It 'matches wildcards, and never a protected app' {
        InModuleScope ZazzopCS2 {
            $all = @{}; foreach ($e in (Get-CsCatalog).GetEnumerator()) { $all[$e.Key] = $e.Value }
            $all.WindowsDebloat = @{ Safe = @{ Appx = @('*') }; Aggressive = @{}; Extreme = @{}; Retired = @{} }
            $plan = @(Get-CsAppPlan $all @{ Tier = 'Safe' } @((New-TestApp 'Microsoft.WindowsStore'), (New-TestApp 'king.com.CandyCrushSaga')) @())
            Get-TestAction $plan 'Microsoft.WindowsStore' | Should -Be 'Blocked'
            Get-TestAction $plan 'king.com.CandyCrushSaga' | Should -Be 'Remove'
        }
    }
    It 'finds apps that exist only as a copy for new users' {
        InModuleScope ZazzopCS2 {
            $plan = @(Get-CsAppPlan (Get-CsCatalog) @{ Tier = 'Safe' } @() @([pscustomobject]@{ DisplayName = 'MSTeams'; PackageName = 'MSTeams_1' }))
            Get-TestAction $plan 'MSTeams' | Should -Be 'Remove'
            @($plan[0].Provisioned).Count | Should -Be 1
        }
    }
    It 'keeps the Xbox app in Safe while its games are installed' {
        InModuleScope ZazzopCS2 {
            $all = (Get-CsCatalog).WindowsDebloat
            Get-CsAppTargets $all @{ Tier = 'Safe' } | Should -Contain 'Microsoft.GamingApp'
            Mock Test-CsServiceInUse { $true }
            Get-CsAppTargets $all @{ Tier = 'Safe' } 6>$null | Should -Not -Contain 'Microsoft.GamingApp'
            Get-CsAppTargets $all @{ Tier = 'Aggressive' } | Should -Contain 'Microsoft.GamingApp'
        }
    }
    It 'never lists <_>' -ForEach @(
        'Microsoft.WindowsStore', 'Microsoft.DesktopAppInstaller', 'Microsoft.WindowsNotepad', 'Microsoft.WindowsCalculator', 'Microsoft.ScreenSketch', 'Microsoft.WindowsTerminal', 'Microsoft.GamingServices'
        'NVIDIACorp.NVIDIAControlPanel', 'RealtekSemiconductorCorp.RealtekAudioControl', 'AppUp.IntelGraphicsExperience', 'AdvancedMicroDevicesInc-2.AMDRadeonSoftware', 'SynapticsIncorporated.SynapticsControlPanel'
        'AD2F1837.OMENCommandCenter', 'AD2F1837.HPPowerManager', 'E046963F.LenovoCompanion', 'B9ECED6F.ArmouryCrate', 'B9ECED6F.ASUSPCAssistant', '9426MICRO-STARINTERNATION.MSICenter', 'AcerIncorporated.AcerCareCenterS'
        'SpotifyAB.SpotifyMusic', '5319275A.WhatsAppDesktop'
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Name = $_ } { param($Name) Test-CsAppListed $Name @(Get-CsAppTargets (Get-CsCatalog).WindowsDebloat @{ Tier = 'Extreme' }) | Should -BeFalse }
    }
    It 'every listed app passes the guard' {
        InModuleScope ZazzopCS2 {
            $all = Get-CsCatalog
            foreach ($n in @(Get-CsAppTargets $all.WindowsDebloat @{ Tier = 'Extreme' })) { Test-CsAppProtected $n $all | Should -BeFalse -Because $n }
        }
    }
    It 'removes exactly the planned packages' {
        InModuleScope ZazzopCS2 {
            Mock Get-AppxPackage { (New-TestApp 'MSTeams'), (New-TestApp 'Microsoft.BingNews' @{ NonRemovable = $true }), (New-TestApp 'Vendor.App') }
            Mock Get-AppxProvisionedPackage { [pscustomobject]@{ DisplayName = 'MSTeams'; PackageName = 'MSTeams_prov' } }
            $script:order = New-Object System.Collections.ArrayList
            Mock Remove-AppxPackage { [void]$script:order.Add('app') }
            Mock Remove-AppxProvisionedPackage { [void]$script:order.Add('copy') }
            Mock Save-CsState { }
            $state = New-CsState 'Test'
            Invoke-CsApps $state (Get-CsCatalog) @{ Tier = 'Safe' } 6>$null | Out-Null
            Should -Invoke Remove-AppxPackage -Times 1 -Exactly
            Should -Invoke Remove-AppxPackage -Times 1 -Exactly -ParameterFilter { $Package -eq 'MSTeams_1_x64' }
            Should -Invoke Remove-AppxProvisionedPackage -Times 1 -Exactly -ParameterFilter { $PackageName -eq 'MSTeams_prov' }
            @($state.AppxRemoved) | Should -Be @('MSTeams')
            $script:order | Should -Be @('copy', 'app') -Because 'removing the app for all users takes the copy for new users along'
        }
    }
    It 'says so when an app could be removed for one account only' {
        InModuleScope ZazzopCS2 {
            Mock Get-AppxPackage { New-TestApp 'MSTeams' }
            Mock Get-AppxProvisionedPackage { }
            Mock Remove-AppxPackage { if ($AllUsers) { throw 'refused' } }
            Mock Save-CsState { }
            $items = @(Invoke-CsApps (New-CsState 'Test') (Get-CsCatalog) @{ Tier = 'Safe' } 6>$null)
            "$($items[0].Status) $($items[0].Detail)" | Should -Be 'Done only for this account'
        }
    }
    It 'reports apps by kind' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsInstalledApps { (New-TestApp 'MSTeams'), (New-TestApp 'Microsoft.VCLibs' @{ IsFramework = $true }), (New-TestApp 'Shell.Part' @{ NonRemovable = $true }), (New-TestApp 'Microsoft.Paint') }
            Mock Get-CsProvisionedApps { }
            $rows = @(Get-CsAppReport)
            ($rows | Where-Object { $_.Name -eq 'Microsoft.VCLibs' }).Kind | Should -Be 'Framework'
            ($rows | Where-Object { $_.Name -eq 'Shell.Part' }).Kind | Should -Be 'System'
            $paint = $rows | Where-Object { $_.Name -eq 'Microsoft.Paint' }
            "$($paint.Safe) $($paint.Aggressive) $($paint.Extreme)" | Should -Be 'Keep Keep Remove'
        }
    }
}

Describe 'Feature report' {
    It 'works without administrator rights and asks Windows Update for nothing' {
        InModuleScope ZazzopCS2 {
            Mock Get-CimInstance { [pscustomobject]@{ Name = 'SMB1Protocol' }, [pscustomobject]@{ Name = 'NetFx3' } }
            Mock Get-WindowsCapability { [pscustomobject]@{ Name = 'OpenSSH.Server~~~~0.0.1.0'; State = 'Installed' }, [pscustomobject]@{ Name = 'Other'; State = 'NotPresent' } }
            Mock Test-CsAdmin { $false }
            $rows = @(Get-CsWindowsFeatureReport)
            $rows.Name | Should -Be @('NetFx3', 'SMB1Protocol')
            $rows[1].Advice | Should -Be 'Risk'
            Should -Invoke Get-WindowsCapability -Times 0 -Exactly
            Mock Test-CsAdmin { $true }
            @(Get-CsWindowsFeatureReport | Where-Object { $_.Kind -eq 'Capability' }).Name | Should -Be @('OpenSSH.Server~~~~0.0.1.0')
            Should -Invoke Get-WindowsCapability -Times 1 -Exactly -ParameterFilter { $LimitAccess }
        }
    }
    It 'filters by category, also when the list arrives as one text' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsServiceReport { 'A', 'B', 'C' | ForEach-Object { [pscustomobject]@{ Name = $_; Category = $_ } } }
            @(Get-CsDebloatReport -Show Services -Category 'A,C').Name | Should -Be @('A', 'C')
            @(Get-CsDebloatReport -Show Services).Count | Should -Be 3
        }
    }
}

Describe 'Things in use' {
    It 'a shared folder keeps the sharing protocol of the adapters too' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsHardware { $true }; Mock Get-CsNicPlan { @{} }; Mock Show-CsNetAdapter { }
            Mock Get-CsNetAdapters { [pscustomobject]@{ Name = 'Ethernet'; Guid = '{0}'; Properties = @() } }
            Mock Get-NetAdapterPowerManagement { }
            Mock Get-NetAdapterBinding { [pscustomobject]@{ ComponentID = 'ms_server'; Enabled = $true; DisplayName = 'x' }, [pscustomobject]@{ ComponentID = 'ms_lldp'; Enabled = $true; DisplayName = 'y' } }
            $ids = { param($O) @(Step-Network (Get-CsCatalog) $O 6>$null | Where-Object { $_.List -eq 'NicBindings' } | ForEach-Object { $_.Entry.ComponentID }) }
            Mock Test-CsServiceInUse { $true };  & $ids @{ Tier = 'Safe' } | Should -Be 'ms_lldp'
            Mock Test-CsServiceInUse { $false }; & $ids @{ Tier = 'Safe' } | Should -Be 'ms_server', 'ms_lldp'
            & $ids @{ Tier = 'Safe'; KeepService = 'Spooler, LanmanServer' } | Should -Be 'ms_lldp'
        }
    }
    It 'Xbox app games and port forwarding keep the IP Helper' {
        $rules = (Get-CsCatalog).Services.InUse | Where-Object { $_.Services -contains 'iphlpsvc' }
        $rules.Check | Should -Be 'XboxGames', 'PortProxy'
    }
}

Describe 'svchost processes' {
    BeforeAll {
        InModuleScope ZazzopCS2 {
            function script:New-TestHosted([string]$Name, [int]$Id, [string]$HostKey = 'netsvcs', [switch]$Own, [switch]$NoSplit) {
                [pscustomobject]@{ Name = $Name; ProcessId = $Id; Own = [bool]$Own; NoSplit = [bool]$NoSplit; Host = $HostKey }
            }
        }
    }
    It 'counts them, and how many are left when services share' {
        InModuleScope ZazzopCS2 {
            $c = Measure-CsSvchost @((New-TestHosted 'a' 1), (New-TestHosted 'b' 2), (New-TestHosted 'c' 3), (New-TestHosted 'd' 4 'other'))
            "$($c.Now) $($c.Grouped) $($c.Split)" | Should -Be '4 2 True'
            $c = Measure-CsSvchost @((New-TestHosted 'a' 1), (New-TestHosted 'b' 1), (New-TestHosted 'c' 1), (New-TestHosted 'd' 4 'other'))
            "$($c.Now) $($c.Grouped) $($c.Split)" | Should -Be '2 2 False'
        }
    }
    It 'knows services that never share, and services that always do' {
        InModuleScope ZazzopCS2 {
            (Measure-CsSvchost @((New-TestHosted 'a' 1 -Own), (New-TestHosted 'b' 2 -Own), (New-TestHosted 'c' 3))).Grouped | Should -Be 3
            (Measure-CsSvchost @((New-TestHosted 'RpcSs' 1 'rpcss' -NoSplit), (New-TestHosted 'RpcEptMapper' 1 'rpcss' -NoSplit))).Split | Should -BeNullOrEmpty
            (Measure-CsSvchost @()).Now | Should -Be 0
        }
    }
    It 'threshold <Value> with 16 GB groups: <Expected>' -ForEach @(
        @{ Value = $null; Expected = $false }, @{ Value = 3670016; Expected = $false }, @{ Value = 'text'; Expected = $false }
        @{ Value = -1; Expected = $true }, @{ Value = 4294967295; Expected = $true }, @{ Value = 33554432; Expected = $true }   # -1: 0xFFFFFFFF as the registry returns it
    ) {
        InModuleScope ZazzopCS2 -Parameters $_ { Test-CsGroupingSet $Value 16561496 | Should -Be $Expected }
    }
    It 'set <Set>, apart <Split>: <Status>' -ForEach @(
        @{ Set = $true; Split = $true; Status = 'warn'; Text = 'Choose Restart' }, @{ Set = $true; Split = $false; Status = 'ok'; Text = '60, grouped' }
        @{ Set = $false; Split = $true; Status = 'ok'; Text = 'about 25' }, @{ Set = $false; Split = $false; Status = 'ok'; Text = 'next restart' }, @{ Set = $true; Split = $null; Status = 'skip'; Text = 'not readable' }
    ) {
        InModuleScope ZazzopCS2 -Parameters $_ {
            $c = New-CsSvchostCheck $Set ([pscustomobject]@{ Now = 60; Grouped = 25; Split = $Split })
            $c.Status | Should -Be $Status; $c.Detail | Should -Match $Text
        }
    }
}

Describe 'Startup and privacy' {
    It 'startup entry "<Name>": stays = <Stays>' -TestCases @(
        @{ Name = 'Adobe Creative Cloud'; Stays = $false }, @{ Name = 'Creative App'; Stays = $true }, @{ Name = 'LoginHelper'; Stays = $false }, @{ Name = 'Logitech G HUB'; Stays = $true }
        @{ Name = 'IntelliJ Toolbox'; Stays = $false }, @{ Name = 'Intel Graphics'; Stays = $true }, @{ Name = 'NVDA'; Stays = $true }, @{ Name = 'WaveBrowser'; Stays = $false }
        @{ Name = 'GoogleUpdaterTaskUser160'; Stays = $true }, @{ Name = 'Spotify'; Stays = $false }, @{ Name = 'ESearch'; Stays = $false }
        @{ Name = 'Riot Vanguard'; Stays = $true }, @{ Name = 'ESEA Client'; Stays = $true }, @{ Name = 'DS4Windows'; Stays = $true }, @{ Name = 'reWASD'; Stays = $true }, @{ Name = 'EqualizerAPO Peace'; Stays = $true }, @{ Name = 'HPAudioSwitch'; Stays = $true }, @{ Name = 'Cisco Secure Client'; Stays = $true }, @{ Name = 'FortiClient'; Stays = $true }, @{ Name = 'CyberGhost'; Stays = $true }, @{ Name = 'Radmin VPN'; Stays = $true }, @{ Name = 'LogMeIn Hamachi'; Stays = $true }, @{ Name = 'Dropbox'; Stays = $true }, @{ Name = 'GoogleDriveFS'; Stays = $true }, @{ Name = 'Backblaze'; Stays = $true }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Name = $Name; Stays = $Stays } {
            param($Name, $Stays)
            $entry = [pscustomobject]@{ Name = $Name; Target = 'C:\Program Files\x.exe'; Approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run'; Off = $false }
            Mock Get-CsStartupEntries { $entry }.GetNewClosure()
            @(Step-Startup (Get-CsCatalog) @{ Tier = 'Aggressive'; KeepOneDrive = $true } 6>$null).Count | Should -Be ([int](-not $Stays))
        }
    }
    It 'a Windows account called Asus does not keep every app' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsStartupEntries { [pscustomobject]@{ Name = 'Notion'; Target = '"C:\Users\Asus\AppData\Local\Notion\Notion.exe"'; Approved = 'HKCU:\Software\ZazzopCs2Pester'; Off = $false } }
            @(Step-Startup (Get-CsCatalog) @{ Tier = 'Aggressive'; KeepOneDrive = $true } 6>$null).Count | Should -Be 1
        }
    }
    It 'deletes Recall snapshots only from Aggressive on' {
        InModuleScope ZazzopCS2 {
            Mock Get-WindowsOptionalFeature { [pscustomobject]@{ State = 'Enabled' } }
            $all = Get-CsCatalog
            @(Step-Privacy $all @{ Tier = 'Safe' } 6>$null | Where-Object { $_.List -eq 'Features' }).Count | Should -Be 0
            @(Step-Privacy $all @{ Tier = 'Aggressive' } 6>$null | Where-Object { $_.List -eq 'Features' }).Count | Should -Be 1
            @(Get-CsTierItems $all.Privacy @{ Tier = 'Safe' } 'Registry' | Where-Object { $_.Name -eq 'DisableAIDataAnalysis' }) | Should -BeNullOrEmpty
        }
    }
}
