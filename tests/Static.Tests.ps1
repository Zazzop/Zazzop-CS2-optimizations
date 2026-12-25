# Static safety checks. Run: Invoke-Pester .\tests
# They stop anyone from adding a change that FACEIT, Steam or Windows itself depends on.

BeforeAll {
    $root = Split-Path -Parent $PSScriptRoot
    $cfg = Import-PowerShellDataFile (Join-Path $root 'src\profile.psd1')
    $code = (Get-ChildItem $root | Where-Object Name -NotIn '.git', '.claude' | Get-ChildItem -Recurse -File -Include *.ps1, *.psm1 -Exclude *.Tests.ps1 | ForEach-Object { Get-Content $_.FullName -Raw }) -join "`n"
    $older = Import-PowerShellDataFile (Join-Path $root 'tests\fixtures\older-versions.psd1')
    $x = $cfg.Extended
    $groups = @($cfg.Groups) + $x.Groups
    $registry = @($cfg.Registry) + $cfg.ActiveHours + $x.Registry
    # Default and Extended together: everything a run can disable.
    $disabled = @($cfg.Services) + $cfg.UserServices + $x.Services + $x.UserServices + @($groups | ForEach-Object { $_.Services; $_.UserServices })
}

Describe 'FACEIT / Steam safety' {
    It 'never disables a protected service' {
        $hit = $disabled | Where-Object { $cfg.Protected -contains $_ }
        $hit | Should -BeNullOrEmpty
    }
    It 'keeps the services FACEIT checks' {
        foreach ($s in 'FACEIT', 'Steam Client Service', 'wuauserv', 'UsoSvc', 'WaaSMedicSvc', 'CryptSvc', 'W32Time', 'Winmgmt', 'BFE', 'mpssvc', 'TBS', 'HvHost', 'SecurityHealthService', 'TextInputManagementService', 'Audiosrv') {
            $cfg.Protected | Should -Contain $s
        }
    }
    It 'has no duplicate service entries' {
        ($disabled | Group-Object | Where-Object Count -gt 1) | Should -BeNullOrEmpty
    }
    It 'never writes bcdedit or touches VBS / HVCI / Secure Boot / mitigations' {
        $code | Should -Not -Match 'bcdedit\W*/(set|deletevalue|debug)'
        $code | Should -Not -Match 'Set-ProcessMitigation|FeatureSettingsOverride|VulnerableDriverBlocklist'
        ($registry | Where-Object { $_.Path -match 'DeviceGuard|HypervisorEnforcedCodeIntegrity|SecureBoot|CI\\Config' }) | Should -BeNullOrEmpty
    }
    It 'never disables Defender or Windows Update outright' {
        ($registry | Where-Object { $_.Name -match 'DisableAntiSpyware|DisableRealtimeMonitoring|NoAutoUpdate|DisableWindowsUpdateAccess' }) | Should -BeNullOrEmpty
    }
    It 'keeps AppX frameworks, Store and the Security UI' {
        foreach ($k in 'Microsoft.VCLibs*', 'Microsoft.UI.Xaml*', 'Microsoft.DesktopAppInstaller', 'Microsoft.WindowsStore', 'Microsoft.SecHealthUI') { $cfg.AppxKeep | Should -Contain $k }
        foreach ($a in @($cfg.Appx) + $x.Appx + $x.AppxGameBar) { ($cfg.AppxKeep | Where-Object { $a -like $_ }) | Should -BeNullOrEmpty }
    }
    It 'never touches the power plan' {
        $code | Should -Not -Match 'powercfg|Set-CimInstance.*PowerPlan'
    }
    It 'only uses known hardware detectors' {
        foreach ($g in $groups) { $g.Detect | Should -BeIn @('Printer', 'Bluetooth', 'Wifi', 'Laptop', 'Touch', 'XboxPad', 'Hdd', 'SmartCard', 'DualCcdX3D', 'Domain') }
    }
    It 'keeps TCP/IP, IPv6, QoS scheduler and SMB client bound' {
        foreach ($b in 'ms_tcpip', 'ms_tcpip6', 'ms_pacer', 'ms_msclient') { $cfg.NicBindings | Should -Not -Contain $b }
    }
    It 'keeps Steam, FACEIT, security, touchpad and OEM tools at startup' {
        foreach ($n in 'Steam "C:\Program Files (x86)\Steam\steam.exe"', 'FACEIT', 'Discord', 'TeamSpeak3', 'Bitdefender Agent', 'SynTPEnh', 'ArmouryCrate', 'RtkAudUService') {
            [regex]::IsMatch($n, '\b(?:' + $cfg.StartupKeep + ')', 'IgnoreCase, CultureInvariant') | Should -BeTrue -Because $n
        }
    }
    It 'does not keep an app just because its path contains "Program Files"' {
        foreach ($n in 'Spotify "C:\Program Files\Spotify\Spotify.exe"', 'OneDrive "C:\Program Files\Microsoft OneDrive\OneDrive.exe"', 'MicrosoftEdgeAutoLaunch "C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"') {
            [regex]::IsMatch($n, '\b(?:' + $cfg.StartupKeep + ')', 'IgnoreCase, CultureInvariant') | Should -BeFalse -Because $n
        }
    }
    It 'keeps PPPoE / dial-up and taskbar calendar services' {
        foreach ($s in 'RasMan', 'RasAuto', 'SstpSvc', 'TapiSrv', 'UnistoreSvc', 'UserDataSvc') { $cfg.Protected | Should -Contain $s }
    }
    It 'keeps Bluetooth pairing UI together with Bluetooth' {
        $bt = $cfg.Groups | Where-Object Detect -eq 'Bluetooth'
        foreach ($s in 'DevicePickerUserSvc', 'DevicesFlowUserSvc', 'ConsentUxUserSvc') { $bt.UserServices | Should -Contain $s }
    }
    It 'lets Windows Update download on its own (FACEIT blocks unpatched PCs)' {
        ($registry | Where-Object { $_.Name -in 'AUOptions', 'NoAutoUpdate', 'DeferQualityUpdates' }) | Should -BeNullOrEmpty
    }
}

Describe 'Default, Extended and Retired' {
    It 'never applies anything that is retired' {
        $disabled | Where-Object { $cfg.Retired.Services -contains $_ } | Should -BeNullOrEmpty
        $registry | Where-Object { $cfg.Retired.Registry -contains "$($_.Path)|$($_.Name)" } | Should -BeNullOrEmpty
        @($cfg.Tasks) + $x.Tasks | Where-Object { $cfg.Retired.Tasks -contains $_ } | Should -BeNullOrEmpty
        @($cfg.TaskPatterns) + $x.TaskPatterns | Where-Object { $cfg.Retired.TaskPatterns -contains $_ } | Should -BeNullOrEmpty
        @($cfg.NicProperties.Keys) + @($x.NicProperties.Keys) | Where-Object { $cfg.Retired.NicProperties -contains $_ } | Should -BeNullOrEmpty
    }
    It 'has no entry in both the default and the Extended set' {
        $cfg.Appx | Where-Object { ($x.Appx + $x.AppxGameBar) -contains $_ } | Should -BeNullOrEmpty
        $cfg.Tasks | Where-Object { $x.Tasks -contains $_ } | Should -BeNullOrEmpty
        ($registry | ForEach-Object { "$($_.Path)|$($_.Name)" } | Group-Object | Where-Object Count -gt 1) | Should -BeNullOrEmpty
    }
    It 'keeps security updates, backups and parental controls running' {
        foreach ($s in 'edgeupdate', 'edgeupdatem', 'MicrosoftEdgeElevationService', 'InventorySvc', 'fhsvc', 'SDRSVC', 'wbengine', 'WpcMonSvc') { $disabled | Should -Not -Contain $s }
        @($cfg.Tasks) + $x.Tasks | Where-Object { $_ -match 'Appraiser|FamilySafety|\\PI\\|WindowsUpdate|Defender|Defrag' } | Should -BeNullOrEmpty
        @($cfg.TaskPatterns) + $x.TaskPatterns | Where-Object { 'MicrosoftEdgeUpdateTaskMachineCore' -like $_ } | Should -BeNullOrEmpty
    }
    It 'puts what costs a feature or isolation behind -Extended' {
        foreach ($s in 'WSearch', 'DPS', 'WerSvc', 'CDPSvc') { $cfg.Services | Should -Not -Contain $s; $x.Services | Should -Contain $s }
        foreach ($n in 'SvcHostSplitThresholdInKB', 'DisableFileSyncNGSC', 'LetAppsRunInBackground', 'SystemResponsiveness') {
            @($cfg.Registry | ForEach-Object { $_.Name }) | Should -Not -Contain $n
            @($x.Registry | ForEach-Object { $_.Name }) | Should -Contain $n
        }
        $cfg.NicProperties.Keys | Should -Not -Contain '*InterruptModeration'
    }
    It 'keeps apps that can hold your data, and Game Bar, out of the default list' {
        foreach ($a in 'Microsoft.MicrosoftStickyNotes', 'Microsoft.OutlookForWindows', 'Clipchamp.Clipchamp', 'Microsoft.WindowsCamera', 'Microsoft.XboxGamingOverlay', 'Microsoft.XboxIdentityProvider') { $cfg.Appx | Should -Not -Contain $a }
    }
    It 'every step script has -Extended and -Preview' {
        foreach ($s in 'All', 'Services', 'Tweaks', 'Tasks', 'Network', 'CS2', 'Apps') {
            $keys = (Get-Command (Join-Path $root "scripts\$s.ps1")).Parameters.Keys
            $keys | Should -Contain 'Extended'; $keys | Should -Contain 'Preview'
        }
    }
    It 'asks for the lowest telemetry level that works on Home and Pro' {
        ($cfg.Registry | Where-Object Name -eq 'AllowTelemetry').Value | Should -Be 1
    }
}

Describe 'Security model' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking }
    It 'Restore rejects registry paths CS-FPS-OS never writes' {
        InModuleScope CSFPSOS {
            $allow = Get-CsRestoreAllowList (Get-CsProfile)
            foreach ($path in 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run', 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager', 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Image File Execution Options\sethc.exe') {
                Test-CsRestoreRegistry ([pscustomobject]@{ Path = $path; Name = 'x'; Existed = $true; Kind = 'String'; Value = 'evil' }) $allow | Should -BeFalse -Because $path
            }
        }
    }
    It 'Restore rejects other values in a key CS-FPS-OS does write to' {
        InModuleScope CSFPSOS {
            $allow = Get-CsRestoreAllowList (Get-CsProfile)
            foreach ($e in @(
                    @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control'; Name = 'LsaBootCheck' }
                    @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'; Name = 'NoAutoUpdate' }
                    @{ Path = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'; Name = 'C:\Windows\System32\cmd.exe' }
                    @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_{12345678-1234-1234-1234-123456789abc}'; Name = 'NameServerList' })) {
                Test-CsRestoreRegistry ([pscustomobject]@{ Path = $e.Path; Name = $e.Name; Existed = $true; Kind = 'DWord'; Value = 1 }) $allow | Should -BeFalse -Because $e.Name
            }
        }
    }
    It 'Restore accepts its own settings' {
        InModuleScope CSFPSOS {
            $allow = Get-CsRestoreAllowList (Get-CsProfile)
            Test-CsRestoreRegistry ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control'; Name = 'SvcHostSplitThresholdInKB'; Existed = $false; Kind = $null; Value = $null }) $allow | Should -BeTrue
            Test-CsRestoreRegistry ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_{12345678-1234-1234-1234-123456789abc}'; Name = 'NetbiosOptions'; Existed = $true; Kind = 'DWord'; Value = 0 }) $allow | Should -BeTrue
        }
    }
    It 'adds no Defender exclusion unless asked' {
        InModuleScope CSFPSOS -Parameters @{ Library = "$TestDrive" } {
            param($Library)
            $game = Join-Path $Library 'steamapps\common\Counter-Strike Global Offensive'
            New-Item -ItemType Directory $game | Out-Null
            Mock Get-CsSteamLibraries { $Library }
            Mock Get-CsCs2Exe { }
            Mock Save-CsState { }
            Mock Get-MpPreference { [pscustomobject]@{ ExclusionPath = @() } }
            Mock Add-MpPreference { }
            Invoke-CsStep 'CS2' (New-CsState 'CS2') (Get-CsProfile) @{} | Out-Null
            Should -Invoke Add-MpPreference -Times 0 -Exactly
            Invoke-CsStep 'CS2' (New-CsState 'CS2') (Get-CsProfile) @{ DefenderExclusion = $true } | Out-Null
            Should -Invoke Add-MpPreference -Times 1 -Exactly -ParameterFilter { $ExclusionPath -eq $game }
        }
    }
    It 'locks the backup folder to Administrators and SYSTEM' {
        $code | Should -Match 'SetAccessRuleProtection\(\$true'
        $code | Should -Match 'Test-CsTrustedFile'
    }
    It 'matches names without depending on the user culture' {
        InModuleScope CSFPSOS {
            $old = [Threading.Thread]::CurrentThread.CurrentCulture
            try {
                [Threading.Thread]::CurrentThread.CurrentCulture = 'tr-TR'
                Test-CsMatch 'FACEIT' 'faceit' | Should -BeTrue
            } finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
        }
    }
}

Describe 'OneDrive' {
    BeforeAll {
        Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking
        Mock -ModuleName CSFPSOS Test-CsOneDriveBackup { $false }
        Mock -ModuleName CSFPSOS Get-CsStartupEntries { [pscustomobject]@{ Name = 'OneDrive'; Target = 'C:\x\OneDrive.exe'; Approved = 'HKCU:\Software\CsFpsOsPester'; Off = $false } }
        Mock -ModuleName CSFPSOS Get-WindowsOptionalFeature { }
        Mock -ModuleName CSFPSOS Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
        Mock -ModuleName CSFPSOS Get-ScheduledTask {
            [pscustomobject]@{ TaskPath = '\'; TaskName = 'OneDrive Reporting Task-S-1'; State = 'Ready' }
            [pscustomobject]@{ TaskPath = '\'; TaskName = 'MicrosoftEdgeUpdateTaskMachineCore'; State = 'Ready' }
            [pscustomobject]@{ TaskPath = '\Microsoft\Windows\Autochk\'; TaskName = 'Proxy'; State = 'Ready' }
        }
        function Get-Names([string]$Step, $Options) {
            InModuleScope CSFPSOS -Parameters @{ Step = $Step; Options = $Options } { param($Step, $Options) & "Step-$Step" (Get-CsProfile) $Options | ForEach-Object { $_.Entry.Name } }
        }
    }
    It 'keeps syncing by default: tasks, startup entry and policy stay' {
        Get-Names Tasks @{} | Should -Be @('Proxy')
        Get-Names Tweaks @{} | Should -Not -Contain 'DisableFileSyncNGSC'
    }
    It 'is switched off by -Extended' {
        Get-Names Tasks @{ Extended = $true } | Should -Be @('OneDrive Reporting Task-S-1', 'Proxy', 'OneDrive')
        Get-Names Tweaks @{ Extended = $true } | Should -Contain 'DisableFileSyncNGSC'
    }
    It 'stays when another account is signed in: its folders cannot be checked' {
        Mock -ModuleName CSFPSOS Get-CsUserMismatch { 'PC\player' }
        Get-Names Tasks @{ Extended = $true } | Should -Be @('Proxy')
    }

    It 'stays with -Extended -KeepOneDrive, and when Desktop or Documents are inside it' {
        Get-Names Tasks @{ Extended = $true; KeepOneDrive = $true } | Should -Be @('Proxy')
        Get-Names Tweaks @{ Extended = $true; KeepOneDrive = $true } | Should -Not -Contain 'DisableFileSyncNGSC'
        Mock -ModuleName CSFPSOS Test-CsOneDriveBackup { $true }
        Get-Names Tasks @{ Extended = $true } | Should -Be @('Proxy')
        Get-Names Tweaks @{ Extended = $true } | Should -Not -Contain 'DisableFileSyncNGSC'
    }
    It 'is a switch of every script it affects' {
        foreach ($s in 'All', 'Tweaks', 'Tasks', 'Apps') { (Get-Command (Join-Path $root "scripts\$s.ps1")).Parameters.Keys | Should -Contain 'KeepOneDrive' }
    }
}

Describe 'Applying changes' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking }
    BeforeEach {
        # Only an administrator may give a file to Administrators. RoundTrip.ps1 tests the real thing.
        Mock -ModuleName CSFPSOS Set-Acl { }
        InModuleScope CSFPSOS -Parameters @{ Dir = "$TestDrive" } {
            param($Dir)
            $script:BackupDir = $Dir
            Get-ChildItem $Dir -Filter 'backup-*' | Remove-Item
            function script:New-TestChange([string]$Name) {
                New-CsChange 'Registry' ([pscustomobject]@{ Path = 'HKCU:\Software\CsFpsOsPester'; Name = $Name; Existed = $false; Kind = $null; Value = $null }) $Name @{ Kind = 'DWord'; Value = 1 }
            }
        }
    }
    It 'treats a refused write as an error, whatever the preference of the caller is' {
        $old = $global:ErrorActionPreference
        try {
            $global:ErrorActionPreference = 'Continue'
            InModuleScope CSFPSOS {
                $ErrorActionPreference | Should -Be 'Stop'
                { Write-CsRegValue 'HKLM:\SECURITY\Policy' 'CsFpsOsPester' 'DWord' 1 } | Should -Throw
            }
        } finally { $global:ErrorActionPreference = $old }
    }
    It 'has every old value on the disk before the first change' {
        InModuleScope CSFPSOS {
            Mock Step-CS2 { New-TestChange 'a'; New-TestChange 'b' }
            $state = New-CsState 'CS2'
            $script:TestFile = $state.File
            Mock Write-CsRegValue { @((Read-CsBackup $script:TestFile).Registry).Count | Should -Be 2 }
            (Invoke-CsStep 'CS2' $state @{} @{}).Done | Should -Be 2
            Should -Invoke Write-CsRegValue -Times 2 -Exactly
        }
    }
    It 'counts a failed change, goes on, and keeps no backup entry for it' {
        InModuleScope CSFPSOS {
            Mock Step-CS2 { New-TestChange 'bad'; New-TestChange 'good' }
            Mock Write-CsRegValue { }
            Mock Write-CsRegValue { throw 'denied' } -ParameterFilter { $Name -eq 'bad' }
            $state = New-CsState 'CS2'
            $r = Invoke-CsStep 'CS2' $state @{} @{}
            $r.Done | Should -Be 1
            $r.Failed | Should -Be 1
            @((Read-CsBackup $state.File).Registry | ForEach-Object { $_.Name }) | Should -Be @('good')
        }
    }
    It 'goes on with the next step when one stops, and reports it' {
        InModuleScope CSFPSOS {
            Mock Test-CsAdmin { $true }
            Mock Initialize-CsBackupDir { }
            Mock Start-Transcript { }
            Mock Stop-Transcript { }
            Mock New-CsRestorePoint { }
            Mock Step-Network { throw 'broken driver' }
            Mock Step-CS2 { New-TestChange 'a' }
            Mock Write-CsRegValue { }
            $r = Invoke-CsRun -Steps Network, CS2
            @($r).Count | Should -Be 1
            $r.FailedSteps | Should -Be @('Network')
            $r.Changed | Should -Be 1
            Test-Path $r.Backup | Should -BeTrue
        }
    }
    It 'writes and reads back <Kind> without a difference' -ForEach @(
        @{ Kind = 'Binary'; Value = [byte[]](3, 0, 255) }, @{ Kind = 'Binary'; Value = [byte[]](7) }, @{ Kind = 'MultiString'; Value = [string[]]('one') }
        @{ Kind = 'String'; Value = "I$([char]0x0131) C:\a [b]" }, @{ Kind = 'ExpandString'; Value = '%TEMP%\x' }, @{ Kind = 'DWord'; Value = 4294967295 }, @{ Kind = 'QWord'; Value = 5000000000 }) {
        InModuleScope CSFPSOS -Parameters @{ Kind = $Kind; Value = $Value } {
            param($Kind, $Value)
            $key = 'HKCU:\Software\CsFpsOsPester'
            try {
                Write-CsRegValue $key 'v [1]' $Kind $Value
                $before = Get-CsRegState $key 'v [1]'
                $before.Kind | Should -Be $Kind
                Test-CsRegSame $before $Kind $Value | Should -BeTrue
                New-CsRegChange $key 'v [1]' $Kind $Value 'same' | Should -BeNullOrEmpty
                $state = New-CsState 'CS2'
                [void]$state.Registry.Add((New-CsRegChange $key 'v [1]' 'String' 'other' 'x').Entry)
                Save-CsState $state
                Write-CsRegValue $key 'v [1]' 'String' 'other'
                $entry = @((Read-CsBackup $state.File).Registry)[0]
                Restore-CsEntry 'Registry' $entry | Should -Be 'Done'
                Test-CsRegSame (Get-CsRegState $key 'v [1]') $Kind $Value | Should -BeTrue
            } finally { Remove-Item $key -Recurse -ErrorAction SilentlyContinue }
        }
    }
}

Describe 'Restore' {
    BeforeAll {
        Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking
        Mock -ModuleName CSFPSOS Test-CsAdmin { $true }
        Mock -ModuleName CSFPSOS Initialize-CsBackupDir { }
        Mock -ModuleName CSFPSOS Test-CsTrustedFile { $true }
        function New-Backup([string]$Name, [hashtable]$Lists) {
            $b = @{ Version = 2; Created = '2026-12-11T10:00:00'; Registry = @(); Services = @(); Tasks = @(); AppxRemoved = @() }
            foreach ($k in $Lists.Keys) { $b[$k] = $Lists[$k] }
            $b | ConvertTo-Json -Depth 6 | Set-Content (Join-Path $dir "backup-$Name.json") -Encoding UTF8
        }
        function Get-Left([string]$Name) { Get-Content (Join-Path $dir "backup-$Name.json") -Raw | ConvertFrom-Json }
    }
    BeforeEach {
        $dir = Join-Path $TestDrive ([guid]::NewGuid())
        New-Item -ItemType Directory $dir | Out-Null
        InModuleScope CSFPSOS -Parameters @{ Dir = "$dir" } { param($Dir) $script:BackupDir = $Dir }
        # Only an administrator may give a file to Administrators. RoundTrip.ps1 tests the real thing.
        Mock -ModuleName CSFPSOS Set-Acl { }
        Mock -ModuleName CSFPSOS Restore-CsEntry { 'Done' }
    }
    It 'accepts everything an older version could have written' {
        InModuleScope CSFPSOS -Parameters @{ Older = $older } {
            param($Older)
            $p = Get-CsProfile; $allow = Get-CsRestoreAllowList $p
            foreach ($n in $Older.Services) { Test-CsRestoreEntry 'Services' ([pscustomobject]@{ Name = $n; Start = 3; UserTemplate = $false; UserServiceFlags = $null }) $allow $p | Should -BeTrue -Because $n }
            foreach ($n in $Older.Registry) {
                $path, $name = $n -split '\|', 2
                Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = $path; Name = $name; Existed = $false; Kind = $null; Value = $null }) $allow $p | Should -BeTrue -Because $n
            }
            foreach ($n in $Older.Tasks) { $i = $n.LastIndexOf('\') + 1; Test-CsRestoreEntry 'Tasks' ([pscustomobject]@{ Path = $n.Substring(0, $i); Name = $n.Substring($i) }) $allow $p | Should -BeTrue -Because $n }
            foreach ($n in $Older.TaskPatterns) { Test-CsRestoreEntry 'Tasks' ([pscustomobject]@{ Path = '\'; Name = $n -replace '\*', 'Core' }) $allow $p | Should -BeTrue -Because $n }
            foreach ($n in $Older.NicProperties) { Test-CsRestoreEntry 'NicProps' ([pscustomobject]@{ Adapter = 'Ethernet'; Keyword = $n; Value = '1' }) $allow $p | Should -BeTrue -Because $n }
            foreach ($n in $Older.NicBindings) { Test-CsRestoreEntry 'NicBindings' ([pscustomobject]@{ Adapter = 'Ethernet'; ComponentID = $n }) $allow $p | Should -BeTrue -Because $n }
            $layers = [pscustomobject]@{ Path = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'; Name = 'D:\S\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe'; Existed = $false; Kind = $null; Value = $null }
            Test-CsRestoreEntry 'Registry' $layers $allow $p | Should -BeTrue
        }
    }
    It 'rejects services, tasks, adapter settings and unreadable entries it does not know' {
        InModuleScope CSFPSOS {
            $p = Get-CsProfile; $allow = Get-CsRestoreAllowList $p
            Test-CsRestoreEntry 'Services' ([pscustomobject]@{ Name = 'WinDefend'; Start = 4; UserTemplate = $false; UserServiceFlags = $null }) $allow $p | Should -BeFalse
            Test-CsRestoreEntry 'Services' ([pscustomobject]@{ Name = 'edgeupdate'; Start = 9; UserTemplate = $false; UserServiceFlags = $null }) $allow $p | Should -BeFalse
            Test-CsRestoreEntry 'Tasks' ([pscustomobject]@{ Path = '\'; Name = 'Evil' }) $allow $p | Should -BeFalse
            Test-CsRestoreEntry 'NicProps' ([pscustomobject]@{ Adapter = 'Ethernet'; Keyword = 'NetworkAddress'; Value = '1' }) $allow $p | Should -BeFalse
            Test-CsRestoreEntry 'Registry' 'text' $allow $p | Should -BeFalse
        }
    }
    It 'files a finished backup away' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'edgeupdate'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        $r = Invoke-CsRestore
        $r.Restored | Should -Be 1; $r.Left | Should -Be 0
        Test-Path (Join-Path $dir 'backup-20261211-100000.json') | Should -BeFalse
        Test-Path (Join-Path $dir 'restored\backup-20261211-100000.json') | Should -BeTrue
    }
    It 'keeps a backup with rejected entries, holding only those' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'edgeupdate'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }, @{ Name = 'NotOurs'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        $r = Invoke-CsRestore
        $r.Restored | Should -Be 0; $r.Left | Should -Be 1
        @((Get-Left '20261211-100000').Services | ForEach-Object { $_.Name }) | Should -Be @('NotOurs')
        @((Get-Content (Join-Path $dir 'restored\backup-20261211-100000.json') -Raw | ConvertFrom-Json).Services).Count | Should -Be 2
    }
    It 'keeps what failed and finishes it the next time' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'DiagTrack'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }, @{ Name = 'PcaSvc'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        Mock -ModuleName CSFPSOS Restore-CsEntry { throw 'denied' } -ParameterFilter { $Entry.Name -eq 'PcaSvc' }
        (Invoke-CsRestore).Left | Should -Be 1
        @((Get-Left '20261211-100000').Services | ForEach-Object { $_.Name }) | Should -Be @('PcaSvc')
        Mock -ModuleName CSFPSOS Restore-CsEntry { 'Done' } -ParameterFilter { $Entry.Name -eq 'PcaSvc' }
        (Invoke-CsRestore).Restored | Should -Be 1
        Test-Path (Join-Path $dir 'backup-20261211-100000.json') | Should -BeFalse
    }
    It 'drops a newer failed change once an older backup has put the original back' {
        $value = @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Existed = $true; Kind = 'DWord'; Value = 1 }
        New-Backup '20261211-100000' @{ Registry = @($value) }
        New-Backup '20261212-100000' @{ Registry = @($value + @{ Newer = 1 }) }
        Mock -ModuleName CSFPSOS Restore-CsEntry { throw 'denied' } -ParameterFilter { $null -ne $Entry.PSObject.Properties['Newer'] }
        $r = Invoke-CsRestore
        $r.Restored | Should -Be 2; $r.Left | Should -Be 0
    }
    It 'does not let one damaged backup stop the others' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'DiagTrack'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        Set-Content (Join-Path $dir 'backup-20261212-100000.json') '{ "Registry": [ { "Path": "HKLM'
        Set-Content (Join-Path $dir 'backup-20261213-100000.json') ''
        $r = Invoke-CsRestore
        $r.Restored | Should -Be 1; $r.Skipped | Should -Be 2
        Test-Path (Join-Path $dir 'backup-20261212-100000.json') | Should -BeTrue
    }
    It 'waits for an adapter that is not connected' {
        Mock -ModuleName CSFPSOS Get-NetAdapter { }
        InModuleScope CSFPSOS {
            $script:HwCache = @{}
            $entry = [pscustomobject]@{ Adapter = 'Ethernet 9'; Guid = '{12345678-1234-1234-1234-123456789abc}'; Keyword = '*EEE'; Value = '1' }
            Get-CsEntryAdapter $entry | Should -BeNullOrEmpty
        }
        New-Backup '20261211-100000' @{ NicProps = @(@{ Adapter = 'Ethernet 9'; Keyword = '*LsoV2IPv4'; Value = '1' }) }
        Mock -ModuleName CSFPSOS Restore-CsEntry { 'Waiting' }
        (Invoke-CsRestore).Left | Should -Be 1
        (Get-Left '20261211-100000').NicProps[0].Keyword | Should -Be '*LsoV2IPv4'
    }
    It '-Retired undoes only what is no longer applied' {
        New-Backup '20261211-100000' @{
            Services = @(@{ Name = 'edgeupdate'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }, @{ Name = 'DiagTrack'; Start = 2; UserTemplate = $false; UserServiceFlags = $null })
            Tasks = @(@{ Path = '\'; Name = 'MicrosoftEdgeUpdateTaskMachineUA' }, @{ Path = '\Microsoft\Windows\Autochk\'; Name = 'Proxy' })
            QosPolicies = @('CS-FPS-OS CS2')
        }
        $r = Invoke-CsRestore -Retired
        $r.Left | Should -Be 0; $r.Restored | Should -Be 0
        $left = Get-Left '20261211-100000'
        @($left.Services | ForEach-Object { $_.Name }) | Should -Be @('DiagTrack')
        @($left.Tasks | ForEach-Object { $_.Name }) | Should -Be @('Proxy')
        @($left.QosPolicies) | Should -Be @('CS-FPS-OS CS2')
        (Invoke-CsRestore).Restored | Should -Be 1
    }
}

Describe 'Detection and settings of your own' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking }
    It 'knows which CPUs need Game Bar: <Cpu>' -ForEach @(
        @{ Cpu = 'AMD Ryzen 9 7950X3D 16-Core Processor'; Dual = $true }, @{ Cpu = 'AMD Ryzen 9 9900X3D 12-Core Processor'; Dual = $true }
        @{ Cpu = 'AMD Ryzen 9 9955HX3D 16-Core Processor'; Dual = $true }, @{ Cpu = 'AMD Ryzen 9 9950X3D2 16-Core Processor'; Dual = $false }
        @{ Cpu = 'AMD Ryzen 7 9800X3D 8-Core Processor'; Dual = $false }, @{ Cpu = 'AMD Ryzen 9 9950X 16-Core Processor'; Dual = $false }, @{ Cpu = '13th Gen Intel(R) Core(TM) i9-13900K'; Dual = $false }) {
        InModuleScope CSFPSOS -Parameters @{ Cpu = $Cpu; Dual = $Dual } { param($Cpu, $Dual) Test-CsDualCcdX3D $Cpu | Should -Be $Dual }
    }
    It 'refuses to remove Game Bar on such a CPU, even with -Extended' {
        InModuleScope CSFPSOS {
            Mock Get-WindowsOptionalFeature { }
            Mock Get-CsCpuName { 'AMD Ryzen 9 7950X3D 16-Core Processor' }
            $script:HwCache = @{}
            Get-CsAppTargets (Get-CsProfile) @{ Extended = $true } | Should -Not -Contain 'Microsoft.XboxGamingOverlay'
            (Step-Tweaks (Get-CsProfile) @{ Extended = $true }).Entry | Where-Object { $_.PSObject.Properties['Name'] -and $_.Name -in 'AllowGameDVR', 'LetAppsRunInBackground' } | Should -BeNullOrEmpty
            Mock Get-CsCpuName { 'AMD Ryzen 7 9800X3D 8-Core Processor' }
            $script:HwCache = @{}
            Get-CsAppTargets (Get-CsProfile) @{ Extended = $true } | Should -Contain 'Microsoft.XboxGamingOverlay'
            Get-CsAppTargets (Get-CsProfile) @{} | Should -Not -Contain 'Microsoft.XboxGamingOverlay'
            $script:HwCache = @{}
        }
    }
    It 'keeps Wi-Fi when the adapters cannot be read' {
        InModuleScope CSFPSOS {
            $script:HwCache = @{ Laptop = $false }
            Mock Get-NetAdapter { throw 'WMI is broken' }
            Test-CsHardware 'Wifi' | Should -BeTrue
        }
    }
    It 'keeps a group when its check cannot run' {
        InModuleScope CSFPSOS {
            $script:HwCache = @{}
            Mock Get-CsDevices { throw 'WMI is broken' }
            Test-CsHardware 'Bluetooth' | Should -BeTrue
            $script:HwCache = @{}
        }
    }
    It 'finds printers while the Spooler is stopped' {
        InModuleScope CSFPSOS {
            $script:HwCache = @{}
            Mock Get-CsPrinterNames { 'Microsoft Print to PDF', 'HP LaserJet' }
            Test-CsHardware 'Printer' | Should -BeTrue
            $script:HwCache = @{}
            Mock Get-CsPrinterNames { 'Microsoft Print to PDF', 'Fax' }
            Test-CsHardware 'Printer' | Should -BeFalse
            $script:HwCache = @{}
        }
    }
    It 'adds a compatibility flag without losing yours' {
        InModuleScope CSFPSOS {
            Merge-CsLayer '' 'F' | Should -BeExactly '~ F'
            Merge-CsLayer '~ RUNASADMIN' 'F' | Should -BeExactly '~ RUNASADMIN F'
            Merge-CsLayer '~ RUNASADMIN F HIGHDPIAWARE' 'F' | Should -BeExactly '~ RUNASADMIN F HIGHDPIAWARE'
        }
    }
    It 'sets the GPU without losing your other graphics settings' {
        InModuleScope CSFPSOS {
            Merge-CsGpuSetting '' 'GpuPreference' '2' | Should -BeExactly 'GpuPreference=2;'
            Merge-CsGpuSetting 'GpuPreference=1;' 'GpuPreference' '2' | Should -BeExactly 'GpuPreference=2;'
            Merge-CsGpuSetting 'SwapEffectUpgradeEnable=1;GpuPreference=0;AutoHDREnable=2097;' 'GpuPreference' '2' | Should -BeExactly 'SwapEffectUpgradeEnable=1;AutoHDREnable=2097;GpuPreference=2;'
        }
    }
    It 'changes the Sticky Keys hotkey from <Now>: <Changed>' -ForEach @(@{ Now = '510'; Changed = $true }, @{ Now = '506'; Changed = $false }, @{ Now = '511'; Changed = $false }, @{ Now = '474'; Changed = $false }, @{ Now = $null; Changed = $true }) {
        InModuleScope CSFPSOS -Parameters @{ Now = $Now; Changed = $Changed } {
            param($Now, $Changed)
            Mock Get-WindowsOptionalFeature { }
            Mock Get-CsRegValue { }
            Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
            Mock Get-CsRegValue { $Now } -ParameterFilter { $Path -like '*\StickyKeys' }
            Mock Get-CsRegState { @{ Existed = $null -ne $Now; Kind = 'String'; Value = $Now } } -ParameterFilter { $Path -like '*\StickyKeys' }
            $hit = @(Step-Tweaks (Get-CsProfile) @{} | Where-Object { $_.Entry.Path -like '*\StickyKeys' })
            $hit.Count | Should -Be ([int]$Changed)
            if ($Changed) { $hit[0].New.Value | Should -Be '506' }
        }
    }
    It 'sets active hours only when you have not' {
        InModuleScope CSFPSOS {
            $p = Get-CsProfile
            Mock Get-CsRegValue { }
            Test-CsActiveHoursFree $p | Should -BeTrue
            Mock Get-CsRegValue { 14 } -ParameterFilter { $Path -like '*\UX\Settings' -and $Name -eq 'ActiveHoursStart' }
            Mock Get-CsRegValue { 4 } -ParameterFilter { $Path -like '*\UX\Settings' -and $Name -eq 'ActiveHoursEnd' }
            Test-CsActiveHoursFree $p | Should -BeFalse
        }
        ($cfg.ActiveHours | Where-Object Name -eq 'ActiveHoursEnd').Value + 24 - ($cfg.ActiveHours | Where-Object Name -eq 'ActiveHoursStart').Value | Should -BeLessOrEqual 18
    }
    It 'keeps the startup apps you name' {
        InModuleScope CSFPSOS {
            Mock Get-ScheduledTask { [pscustomobject]@{ TaskPath = '\'; TaskName = 'x'; State = 'Ready' } }
            Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
            Mock Get-CsStartupEntries { foreach ($n in 'Spotify', 'Notion', 'Other') { [pscustomobject]@{ Name = $n; Target = ''; Approved = 'HKCU:\Software\CsFpsOsPester'; Off = $n -eq 'Other' } } }
            @(Step-Tasks (Get-CsProfile) @{ KeepStartup = 'spotify, x1' } | ForEach-Object { $_.Entry.Name }) | Should -Be @('Notion')
        }
    }
    It 'tunes only adapter settings that exist and accept the value' {
        InModuleScope CSFPSOS {
            Mock Get-CsPhysicalAdapters { [pscustomobject]@{ Name = 'Ethernet'; InterfaceDescription = 'Intel'; InterfaceGuid = '{12345678-1234-1234-1234-123456789abc}'; NdisPhysicalMedium = 14; Status = 'Up' } }
            Mock Get-NetAdapterAdvancedProperty {
                foreach ($x in @('*EEE', '1', @('0', '1')), @('*LsoV2IPv4', '1', @('0', '1')), @('*InterruptModeration', '1', @('0', '1')), @('ULPMode', '1', @('1', '2')), @('*RSS', '1', @('0', '1'))) {
                    [pscustomobject]@{ RegistryKeyword = $x[0]; RegistryValue = @($x[1]); ValidRegistryValues = $x[2]; DisplayName = $x[0]; DisplayValue = 'On' }
                }
            }
            Mock Get-NetAdapterPowerManagement { throw 'not supported' }
            Mock Get-NetAdapterBinding { [pscustomobject]@{ ComponentID = 'ms_lltdio'; Enabled = $true; DisplayName = 'LLTD' }; [pscustomobject]@{ ComponentID = 'ms_tcpip'; Enabled = $true; DisplayName = 'IPv4' } }
            Mock Get-NetQosPolicy { }
            $plain = @(Step-Network (Get-CsProfile) @{})
            @($plain | Where-Object List -eq 'NicProps' | ForEach-Object { $_.Entry.Keyword }) | Should -Be @('*EEE')
            @($plain | Where-Object List -eq 'NicBindings' | ForEach-Object { $_.Entry.ComponentID }) | Should -Be @('ms_lltdio')
            @($plain | Where-Object List -eq 'QosPolicies').Count | Should -Be 0
            Should -Invoke Get-NetAdapterAdvancedProperty -Times 1 -Exactly
            $more = @(Step-Network (Get-CsProfile) @{ Extended = $true })
            @($more | Where-Object List -eq 'NicProps' | ForEach-Object { $_.Entry.Keyword }) | Should -Be @('*EEE', '*InterruptModeration')
            @($more | Where-Object List -eq 'QosPolicies').Count | Should -Be 1
        }
    }
}

Describe 'Audit' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking }
    It 'reads boot options in any language' {
        InModuleScope CSFPSOS {
            foreach ($yes in 'Yes', 'Evet', 'Ja', 'Oui', 'Tak', ([string][char]0x0414 + [char]0x0430), ([string][char]0x306F)) { Test-CsBootFlag "testsigning             $yes" 'testsigning' | Should -BeTrue -Because $yes }
            foreach ($no in 'No', "Hay$([char]0x0131)r", 'Nein', "N$([char]0xE3)o", 'Nej', 'Ei', ([string][char]0x041D + [char]0x0435 + [char]0x0442), ([string][char]0x3044)) { Test-CsBootFlag "testsigning             $no" 'testsigning' | Should -BeFalse -Because $no }
            Test-CsBootFlag "identifier   {current}`ndescription  Windows 11" 'testsigning' | Should -BeFalse
        }
    }
}

Describe 'Snapshot' {
    BeforeAll {
        Import-Module (Join-Path (Split-Path -Parent $PSScriptRoot) 'src\CSFPSOS.psm1') -Force -DisableNameChecking
        function New-Cpu([string]$Name, $Ticks, $Idle, $Dpc, $Isr, $Ints, $Dpcs) {
            [pscustomobject]@{ Name = $Name; Timestamp_Sys100NS = [uint64]$Ticks; PercentIdleTime = [uint64]$Idle; PercentDPCTime = [uint64]$Dpc; PercentInterruptTime = [uint64]$Isr; InterruptsPersec = [uint32]$Ints; DPCsQueuedPersec = [uint32]$Dpcs }
        }
        # Two CPUs over 5 seconds (50,000,000 ticks). CPU 1 starts its interrupt counter again from 0.
        $first = [pscustomobject]@{
            Cpu = @((New-Cpu '0' 1000 0 0 0 100 10), (New-Cpu '1' 1000 0 0 0 4294967290 10), (New-Cpu '_Total' 1000 0 0 0 0 0))
            System = [pscustomobject]@{ Timestamp_PerfTime = [uint64]0; Frequency_PerfTime = [uint64]10000000; ContextSwitchesPersec = [uint32]4294967200; Processes = [uint32]90; Threads = [uint32]900 }
            Process = @([pscustomobject]@{ Name = 'chrome'; IDProcess = 1; PercentProcessorTime = [uint64]0; Timestamp_Sys100NS = [uint64]1000 }, [pscustomobject]@{ Name = 'chrome#1'; IDProcess = 2; PercentProcessorTime = [uint64]0; Timestamp_Sys100NS = [uint64]1000 })
        }
        $second = [pscustomobject]@{
            Cpu = @((New-Cpu '0' 50001000 45000000 500000 0 1100 60), (New-Cpu '1' 50001000 40000000 1500000 250000 494 60), (New-Cpu '_Total' 50001000 0 0 0 0 0))
            System = [pscustomobject]@{ Timestamp_PerfTime = [uint64]50000000; Frequency_PerfTime = [uint64]10000000; ContextSwitchesPersec = [uint32]9904; Processes = [uint32]100; Threads = [uint32]1000 }
            Process = @([pscustomobject]@{ Name = 'chrome'; IDProcess = 1; PercentProcessorTime = [uint64]5000000; Timestamp_Sys100NS = [uint64]50001000 }, [pscustomobject]@{ Name = 'chrome#1'; IDProcess = 2; PercentProcessorTime = [uint64]5000000; Timestamp_Sys100NS = [uint64]50001000 })
        }
    }
    It 'turns two samples into numbers' {
        InModuleScope CSFPSOS -Parameters @{ First = $first; Second = $second } {
            param($First, $Second)
            $d = Measure-CsCounterDelta $First $Second
            [math]::Round($d.CpuBusyPct, 3) | Should -Be 15
            [math]::Round($d.DpcPct, 3) | Should -Be 2
            [math]::Round($d.DpcMaxCpuPct, 3) | Should -Be 3
            [math]::Round($d.IsrPct, 3) | Should -Be 0.25
            [math]::Round($d.InterruptsPerSec, 3) | Should -Be 300
            [math]::Round($d.DpcsPerSec, 3) | Should -Be 20
            [math]::Round($d.ContextSwitchesPerSec, 3) | Should -Be 2000
            $d.Processes | Should -Be 100
            [math]::Round($d.TopCpu['chrome'], 3) | Should -Be 10
        }
    }
    It 'reports a missing counter as missing, not as 0' {
        InModuleScope CSFPSOS {
            $none = [pscustomobject]@{ Cpu = $null; System = $null; Process = $null }
            $d = Measure-CsCounterDelta $none $none
            $d.CpuBusyPct | Should -BeNullOrEmpty
            $d.ContextSwitchesPerSec | Should -BeNullOrEmpty
        }
    }
    It 'does not show an old boot time as the new one' {
        InModuleScope CSFPSOS {
            $boot = Get-Date '2026-12-22 10:00'
            Select-CsBootMs @([pscustomobject]@{ Time = $boot.AddDays(-1); BootMs = '21400' }) $boot | Should -BeNullOrEmpty
            Select-CsBootMs @([pscustomobject]@{ Time = $boot.AddMinutes(2); BootMs = '18000' }, [pscustomobject]@{ Time = $boot.AddDays(-1); BootMs = '21400' }) $boot | Should -Be 18000
            Select-CsBootMs $null $boot | Should -BeNullOrEmpty
        }
    }
    It 'gives a range, and only from three boots on' {
        InModuleScope CSFPSOS {
            $r = Compare-CsBoots @(400, 404, 396, 402, 398) @(420, 424, 416, 422, 418)
            [math]::Round($r.Delta, 2) | Should -Be 5; [math]::Round($r.Low, 2) | Should -Be 3.79; [math]::Round($r.High, 2) | Should -Be 6.22; $r.Verdict | Should -Be 'higher'
            $r = Compare-CsBoots @(150, 165, 140) @(158, 150, 171)
            [math]::Round($r.Low, 2) | Should -Be -13.23; [math]::Round($r.High, 2) | Should -Be 27.93; $r.Verdict | Should -Be 'unclear'
            (Compare-CsBoots @(5, 5, 5) @(5, 5, 5)).Verdict | Should -Be 'unclear'
            Compare-CsBoots @(1, 2) @(1, 2) | Should -BeNullOrEmpty
        }
    }
    It 'refuses names that are not plain file names' {
        InModuleScope CSFPSOS { { Get-CsSnapshotFile '..\evil' } | Should -Throw }
    }
}

Describe 'Scripts parse' {
    It '<_> has no syntax errors' -ForEach @(Get-ChildItem (Split-Path -Parent $PSScriptRoot) | Where-Object Name -NotIn '.git', '.claude' | Get-ChildItem -Recurse -File -Include *.ps1, *.psm1 | ForEach-Object FullName) {
        $errs = $null
        [System.Management.Automation.Language.Parser]::ParseFile($_, [ref]$null, [ref]$errs) | Out-Null
        $errs | Should -BeNullOrEmpty
    }
}
