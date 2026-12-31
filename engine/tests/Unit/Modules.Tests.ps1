# Unit tests of the modules, backup, restore and load measurement. Every function that could change the PC is mocked.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $catalog = Get-CsCatalog
    $code = (Get-ChildItem (Join-Path $root 'src') -Recurse -File -Include *.ps1, *.psm1 | ForEach-Object { Get-Content $_.FullName -Raw }) -join "`n"
}

Describe 'Security model' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking }
    It 'Restore rejects registry paths Zazzop CS2 Optimizations never writes' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            foreach ($path in 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run', 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager', 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Image File Execution Options\sethc.exe') {
                Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = $path; Name = 'x'; Existed = $true; Kind = 'String'; Value = 'evil' }) $c | Should -BeFalse -Because $path
            }
        }
    }
    It 'Restore rejects other values in a key Zazzop CS2 Optimizations does write to' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            foreach ($e in @(
                    @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control'; Name = 'LsaBootCheck' }
                    @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU'; Name = 'NoAutoUpdate' }
                    @{ Path = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'; Name = 'C:\Windows\System32\cmd.exe' }
                    @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_{12345678-1234-1234-1234-123456789abc}'; Name = 'NameServerList' })) {
                Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = $e.Path; Name = $e.Name; Existed = $true; Kind = 'DWord'; Value = 1 }) $c | Should -BeFalse -Because $e.Name
            }
        }
    }
    It 'Restore accepts its own settings' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control'; Name = 'SvcHostSplitThresholdInKB'; Existed = $false; Kind = $null; Value = $null }) $c | Should -BeTrue
            Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_{12345678-1234-1234-1234-123456789abc}'; Name = 'NetbiosOptions'; Existed = $true; Kind = 'DWord'; Value = 0 }) $c | Should -BeTrue
        }
    }
    It 'adds no Defender exclusion unless asked' {
        InModuleScope ZazzopCS2 -Parameters @{ Library = "$TestDrive" } {
            param($Library)
            $game = Join-Path $Library 'steamapps\common\Counter-Strike Global Offensive'
            New-Item -ItemType Directory $game | Out-Null
            Mock Get-CsSteamLibraries { $Library }
            Mock Get-CsCs2Exe { }
            Mock Save-CsState { }
            Mock Get-MpPreference { [pscustomobject]@{ ExclusionPath = @() } }
            Mock Add-MpPreference { }
            Invoke-CsStep 'CS2' (New-CsState 'CS2') (Get-CsCatalog) @{} | Out-Null
            Should -Invoke Add-MpPreference -Times 0 -Exactly
            Invoke-CsStep 'CS2' (New-CsState 'CS2') (Get-CsCatalog) @{ DefenderExclusion = $true } | Out-Null
            Should -Invoke Add-MpPreference -Times 1 -Exactly -ParameterFilter { $ExclusionPath -eq $game }
        }
    }
    It 'locks the backup folder to Administrators and SYSTEM' {
        $code | Should -Match 'SetAccessRuleProtection\(\$true'
        $code | Should -Match 'Test-CsTrustedFile'
    }
    It 'matches names without depending on the user culture' {
        InModuleScope ZazzopCS2 {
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
        Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
        Mock -ModuleName ZazzopCS2 Test-CsOneDriveBackup { $false }
        Mock -ModuleName ZazzopCS2 Get-CsStartupEntries { [pscustomobject]@{ Name = 'OneDrive'; Target = 'C:\x\OneDrive.exe'; Approved = 'HKCU:\Software\ZazzopCs2Pester'; Off = $false } }
        Mock -ModuleName ZazzopCS2 Get-WindowsOptionalFeature { }
        Mock -ModuleName ZazzopCS2 Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
        Mock -ModuleName ZazzopCS2 Get-ScheduledTask {
            [pscustomobject]@{ TaskPath = '\'; TaskName = 'OneDrive Reporting Task-S-1'; State = 'Ready' }
            [pscustomobject]@{ TaskPath = '\'; TaskName = 'MicrosoftEdgeUpdateTaskMachineCore'; State = 'Ready' }
            [pscustomobject]@{ TaskPath = '\Microsoft\Windows\Autochk\'; TaskName = 'Proxy'; State = 'Ready' }
        }
        function Get-Names([string]$Step, $Options) {
            InModuleScope ZazzopCS2 -Parameters @{ Step = $Step; Options = $Options } { param($Step, $Options) & "Step-$Step" (Get-CsCatalog) $Options | ForEach-Object { $_.Entry.Name } }
        }
    }
    It 'keeps syncing by default: tasks, startup entry and policy stay' {
        Get-Names Tasks @{} | Should -Be @('Proxy')
        Get-Names Shell @{} | Should -Not -Contain 'DisableFileSyncNGSC'
    }
    It 'is switched off by Aggressive' {
        Get-Names Tasks @{ Tier = 'Aggressive' } | Should -Be @('OneDrive Reporting Task-S-1', 'Proxy')
        Get-Names Startup @{ Tier = 'Aggressive' } | Should -Be @('OneDrive')
        Get-Names Startup @{} | Should -BeNullOrEmpty
        Get-Names Shell @{ Tier = 'Aggressive' } | Should -Contain 'DisableFileSyncNGSC'
    }
    It 'stays when another account is signed in: its folders cannot be checked' {
        Mock -ModuleName ZazzopCS2 Get-CsUserMismatch { 'PC\player' }
        Get-Names Tasks @{ Tier = 'Aggressive' } | Should -Be @('Proxy')
    }

    It 'stays with Aggressive -KeepOneDrive, and when Desktop or Documents are inside it' {
        Get-Names Tasks @{ Tier = 'Aggressive'; KeepOneDrive = $true } | Should -Be @('Proxy')
        Get-Names Shell @{ Tier = 'Aggressive'; KeepOneDrive = $true } | Should -Not -Contain 'DisableFileSyncNGSC'
        Mock -ModuleName ZazzopCS2 Test-CsOneDriveBackup { $true }
        Get-Names Tasks @{ Tier = 'Aggressive' } | Should -Be @('Proxy')
        Get-Names Shell @{ Tier = 'Aggressive' } | Should -Not -Contain 'DisableFileSyncNGSC'
    }
}

Describe 'Applying changes' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking }
    BeforeEach {
        # Only an administrator may give a file to Administrators. RoundTrip.ps1 tests the real thing.
        Mock -ModuleName ZazzopCS2 Set-Acl { }
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$TestDrive" } {
            param($Dir)
            $script:BackupDir = $Dir
            Get-ChildItem $Dir -Filter 'backup-*' | Remove-Item
            function script:New-TestChange([string]$Name) {
                New-CsChange 'Registry' ([pscustomobject]@{ Path = 'HKCU:\Software\ZazzopCs2Pester'; Name = $Name; Existed = $false; Kind = $null; Value = $null }) $Name @{ Kind = 'DWord'; Value = 1 }
            }
        }
    }
    It 'treats a refused write as an error, whatever the preference of the caller is' {
        $old = $global:ErrorActionPreference
        try {
            $global:ErrorActionPreference = 'Continue'
            InModuleScope ZazzopCS2 {
                $ErrorActionPreference | Should -Be 'Stop'
                { Write-CsRegValue 'HKLM:\SECURITY\Policy' 'ZazzopCs2Pester' 'DWord' 1 } | Should -Throw
            }
        } finally { $global:ErrorActionPreference = $old }
    }
    It 'has every old value on the disk before the first change' {
        InModuleScope ZazzopCS2 {
            Mock Step-CS2 { New-TestChange 'a'; New-TestChange 'b' }
            $state = New-CsState 'CS2'
            $script:TestFile = $state.File
            Mock Write-CsRegValue { @((Read-CsBackup $script:TestFile).Registry).Count | Should -Be 2 }
            (Invoke-CsStep 'CS2' $state (Get-CsCatalog) @{} | Where-Object Status -eq 'Done').Count | Should -Be 2
            Should -Invoke Write-CsRegValue -Times 2 -Exactly
        }
    }
    It 'counts a failed change, goes on, and keeps no backup entry for it' {
        InModuleScope ZazzopCS2 {
            Mock Step-CS2 { New-TestChange 'bad'; New-TestChange 'good' }
            Mock Write-CsRegValue { }
            Mock Write-CsRegValue { throw 'denied' } -ParameterFilter { $Name -eq 'bad' }
            $state = New-CsState 'CS2'
            $r = @(Invoke-CsStep 'CS2' $state (Get-CsCatalog) @{})
            @($r | ForEach-Object Status) | Should -Be @('Failed', 'Done')
            @((Read-CsBackup $state.File).Registry | ForEach-Object { $_.Name }) | Should -Be @('good')
        }
    }
    It 'goes on with the next step when one stops, and reports it' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsAdmin { $true }
            Mock Initialize-CsBackupDir { }
            Mock Start-Transcript { }
            Mock Stop-Transcript { }
            Mock New-CsRestorePoint { }
            Mock Get-CsFaceitChecks { }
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
        InModuleScope ZazzopCS2 -Parameters @{ Kind = $Kind; Value = $Value } {
            param($Kind, $Value)
            $key = 'HKCU:\Software\ZazzopCs2Pester'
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
        Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
        Mock -ModuleName ZazzopCS2 Test-CsAdmin { $true }
        Mock -ModuleName ZazzopCS2 Initialize-CsBackupDir { }
        Mock -ModuleName ZazzopCS2 Test-CsTrustedFile { $true }
        function New-Backup([string]$Name, [hashtable]$Lists) {
            $b = @{ Tool = 'Zazzop CS2 Optimizations'; Version = 1; Created = '2026-12-11T10:00:00'; Registry = @(); Services = @(); Tasks = @(); AppxRemoved = @() }
            foreach ($k in $Lists.Keys) { $b[$k] = $Lists[$k] }
            $b | ConvertTo-Json -Depth 6 | Set-Content (Join-Path $dir "backup-$Name.json") -Encoding UTF8
        }
        function Get-Left([string]$Name) { Get-Content (Join-Path $dir "backup-$Name.json") -Raw | ConvertFrom-Json }
    }
    BeforeEach {
        $dir = Join-Path $TestDrive ([guid]::NewGuid())
        New-Item -ItemType Directory $dir | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$dir" } { param($Dir) $script:BackupDir = $Dir }
        # Only an administrator may give a file to Administrators. RoundTrip.ps1 tests the real thing.
        Mock -ModuleName ZazzopCS2 Set-Acl { }
        Mock -ModuleName ZazzopCS2 Restore-CsEntry { 'Done' }
    }
    It 'rejects services, tasks, adapter settings and unreadable entries it does not know' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            Test-CsRestoreEntry 'Services' ([pscustomobject]@{ Name = 'WinDefend'; Start = 4; UserTemplate = $false; UserServiceFlags = $null }) $c | Should -BeFalse
            Test-CsRestoreEntry 'Services' ([pscustomobject]@{ Name = 'DiagTrack'; Start = 9; UserTemplate = $false; UserServiceFlags = $null }) $c | Should -BeFalse
            Test-CsRestoreEntry 'Tasks' ([pscustomobject]@{ Path = '\'; Name = 'Evil' }) $c | Should -BeFalse
            Test-CsRestoreEntry 'NicProps' ([pscustomobject]@{ Adapter = 'Ethernet'; Keyword = 'NetworkAddress'; Value = '1' }) $c | Should -BeFalse
            Test-CsRestoreEntry 'Registry' 'text' $c | Should -BeFalse
        }
    }
    It 'files a finished backup away' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'DiagTrack'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        $r = Invoke-CsRestore
        $r.Restored | Should -Be 1; $r.Left | Should -Be 0
        Test-Path (Join-Path $dir 'backup-20261211-100000.json') | Should -BeFalse
        Test-Path (Join-Path $dir 'restored\backup-20261211-100000.json') | Should -BeTrue
    }
    It 'keeps a backup with rejected entries, holding only those' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'DiagTrack'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }, @{ Name = 'NotOurs'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        $r = Invoke-CsRestore
        $r.Restored | Should -Be 0; $r.Left | Should -Be 1
        @((Get-Left '20261211-100000').Services | ForEach-Object { $_.Name }) | Should -Be @('NotOurs')
        @((Get-Content (Join-Path $dir 'restored\backup-20261211-100000.json') -Raw | ConvertFrom-Json).Services).Count | Should -Be 2
    }
    It 'keeps what failed and finishes it the next time' {
        New-Backup '20261211-100000' @{ Services = @(@{ Name = 'DiagTrack'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }, @{ Name = 'PcaSvc'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }) }
        Mock -ModuleName ZazzopCS2 Restore-CsEntry { throw 'denied' } -ParameterFilter { $Entry.Name -eq 'PcaSvc' }
        (Invoke-CsRestore).Left | Should -Be 1
        @((Get-Left '20261211-100000').Services | ForEach-Object { $_.Name }) | Should -Be @('PcaSvc')
        Mock -ModuleName ZazzopCS2 Restore-CsEntry { 'Done' } -ParameterFilter { $Entry.Name -eq 'PcaSvc' }
        (Invoke-CsRestore).Restored | Should -Be 1
        Test-Path (Join-Path $dir 'backup-20261211-100000.json') | Should -BeFalse
    }
    It 'drops a newer failed change once an older backup has put the original back' {
        $value = @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Existed = $true; Kind = 'DWord'; Value = 1 }
        New-Backup '20261211-100000' @{ Registry = @($value) }
        New-Backup '20261212-100000' @{ Registry = @($value + @{ Newer = 1 }) }
        Mock -ModuleName ZazzopCS2 Restore-CsEntry { throw 'denied' } -ParameterFilter { $null -ne $Entry.PSObject.Properties['Newer'] }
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
        Mock -ModuleName ZazzopCS2 Get-NetAdapter { }
        InModuleScope ZazzopCS2 {
            $script:HwCache = @{}
            $entry = [pscustomobject]@{ Adapter = 'Ethernet 9'; Guid = '{12345678-1234-1234-1234-123456789abc}'; Keyword = '*EEE'; Value = '1' }
            Get-CsEntryAdapter $entry | Should -BeNullOrEmpty
        }
        New-Backup '20261211-100000' @{ NicProps = @(@{ Adapter = 'Ethernet 9'; Keyword = '*EEE'; Value = '1' }) }
        Mock -ModuleName ZazzopCS2 Restore-CsEntry { 'Waiting' }
        (Invoke-CsRestore).Left | Should -Be 1
        (Get-Left '20261211-100000').NicProps[0].Keyword | Should -Be '*EEE'
    }
}

Describe 'Detection and settings of your own' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking }
    It 'knows which CPUs need Game Bar: <Cpu>' -ForEach @(
        @{ Cpu = 'AMD Ryzen 9 7950X3D 16-Core Processor'; Dual = $true }, @{ Cpu = 'AMD Ryzen 9 9900X3D 12-Core Processor'; Dual = $true }
        @{ Cpu = 'AMD Ryzen 9 9955HX3D 16-Core Processor'; Dual = $true }, @{ Cpu = 'AMD Ryzen 9 9950X3D2 16-Core Processor'; Dual = $false }
        @{ Cpu = 'AMD Ryzen 7 9800X3D 8-Core Processor'; Dual = $false }, @{ Cpu = 'AMD Ryzen 9 9950X 16-Core Processor'; Dual = $false }, @{ Cpu = '13th Gen Intel(R) Core(TM) i9-13900K'; Dual = $false }) {
        InModuleScope ZazzopCS2 -Parameters @{ Cpu = $Cpu; Dual = $Dual } { param($Cpu, $Dual) Test-CsDualCcdX3D $Cpu | Should -Be $Dual }
    }
    It 'refuses to remove Game Bar on such a CPU, even with Aggressive' {
        InModuleScope ZazzopCS2 {
            Mock Get-WindowsOptionalFeature { }
            Mock Get-CsCpuName { 'AMD Ryzen 9 7950X3D 16-Core Processor' }
            $script:HwCache = @{}
            Get-CsAppTargets (Get-CsCatalog).WindowsDebloat @{ Tier = 'Aggressive' } | Should -Not -Contain 'Microsoft.XboxGamingOverlay'
            (Step-Shell (Get-CsCatalog) @{ Tier = 'Aggressive' }).Entry | Where-Object { $_.PSObject.Properties['Name'] -and $_.Name -in 'AllowGameDVR', 'LetAppsRunInBackground' } | Should -BeNullOrEmpty
            Mock Get-CsCpuName { 'AMD Ryzen 7 9800X3D 8-Core Processor' }
            $script:HwCache = @{}
            Get-CsAppTargets (Get-CsCatalog).WindowsDebloat @{ Tier = 'Aggressive' } | Should -Contain 'Microsoft.XboxGamingOverlay'
            Get-CsAppTargets (Get-CsCatalog).WindowsDebloat @{} | Should -Not -Contain 'Microsoft.XboxGamingOverlay'
            $script:HwCache = @{}
        }
    }
    It 'keeps Wi-Fi when the adapters cannot be read' {
        InModuleScope ZazzopCS2 {
            $script:HwCache = @{ Laptop = $false }
            Mock Get-NetAdapter { throw 'WMI is broken' }
            Test-CsHardware 'Wifi' | Should -BeTrue
        }
    }
    It 'keeps a group when its check cannot run' {
        InModuleScope ZazzopCS2 {
            $script:HwCache = @{}
            Mock Get-CsDevices { throw 'WMI is broken' }
            Test-CsHardware 'Bluetooth' | Should -BeTrue
            $script:HwCache = @{}
        }
    }
    It 'finds printers while the Spooler is stopped' {
        InModuleScope ZazzopCS2 {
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
        InModuleScope ZazzopCS2 {
            Merge-CsLayer '' 'F' | Should -BeExactly '~ F'
            Merge-CsLayer '~ RUNASADMIN' 'F' | Should -BeExactly '~ RUNASADMIN F'
            Merge-CsLayer '~ RUNASADMIN F HIGHDPIAWARE' 'F' | Should -BeExactly '~ RUNASADMIN F HIGHDPIAWARE'
        }
    }
    It 'sets the GPU without losing your other graphics settings' {
        InModuleScope ZazzopCS2 {
            Merge-CsGpuSetting '' 'GpuPreference' '2' | Should -BeExactly 'GpuPreference=2;'
            Merge-CsGpuSetting 'GpuPreference=1;' 'GpuPreference' '2' | Should -BeExactly 'GpuPreference=2;'
            Merge-CsGpuSetting 'SwapEffectUpgradeEnable=1;GpuPreference=0;AutoHDREnable=2097;' 'GpuPreference' '2' | Should -BeExactly 'SwapEffectUpgradeEnable=1;AutoHDREnable=2097;GpuPreference=2;'
        }
    }
    It 'changes the Sticky Keys hotkey from <Now>: <Changed>' -ForEach @(@{ Now = '510'; Changed = $true }, @{ Now = '506'; Changed = $false }, @{ Now = '511'; Changed = $false }, @{ Now = '474'; Changed = $false }, @{ Now = $null; Changed = $true }) {
        InModuleScope ZazzopCS2 -Parameters @{ Now = $Now; Changed = $Changed } {
            param($Now, $Changed)
            Mock Get-WindowsOptionalFeature { }
            Mock Get-CsRegValue { }
            Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
            Mock Get-CsRegValue { $Now } -ParameterFilter { $Path -like '*\StickyKeys' }
            Mock Get-CsRegState { @{ Existed = $null -ne $Now; Kind = 'String'; Value = $Now } } -ParameterFilter { $Path -like '*\StickyKeys' }
            $hit = @(Step-Shell (Get-CsCatalog) @{} | Where-Object { $_.Entry.Path -like '*\StickyKeys' })
            $hit.Count | Should -Be ([int]$Changed)
            if ($Changed) { $hit[0].New.Value | Should -Be '506' }
        }
    }
    It 'sets active hours only when you have not' {
        InModuleScope ZazzopCS2 {
            $p = Get-CsCatalog
            Mock Get-CsRegValue { }
            Test-CsActiveHoursFree $p.WindowsDebloat | Should -BeTrue
            Mock Get-CsRegValue { 14 } -ParameterFilter { $Path -like '*\UX\Settings' -and $Name -eq 'ActiveHoursStart' }
            Mock Get-CsRegValue { 4 } -ParameterFilter { $Path -like '*\UX\Settings' -and $Name -eq 'ActiveHoursEnd' }
            Test-CsActiveHoursFree $p.WindowsDebloat | Should -BeFalse
        }
        ($catalog.WindowsDebloat.ActiveHours | Where-Object Name -eq 'ActiveHoursEnd').Value + 24 - ($catalog.WindowsDebloat.ActiveHours | Where-Object Name -eq 'ActiveHoursStart').Value | Should -BeLessOrEqual 18
    }
    It 'keeps the startup apps you name' {
        InModuleScope ZazzopCS2 {
            Mock Get-ScheduledTask { [pscustomobject]@{ TaskPath = '\'; TaskName = 'x'; State = 'Ready' } }
            Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
            Mock Get-CsStartupEntries { foreach ($n in 'Spotify', 'Notion', 'Other') { [pscustomobject]@{ Name = $n; Target = ''; Approved = 'HKCU:\Software\ZazzopCs2Pester'; Off = $n -eq 'Other' } } }
            @(Step-Startup (Get-CsCatalog) @{ KeepStartup = 'spotify, x1' } | ForEach-Object { $_.Entry.Name }) | Should -Be @('Notion')
        }
    }
    It 'tunes only adapter settings that exist and accept the value' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsPhysicalAdapters { [pscustomobject]@{ Name = 'Ethernet'; InterfaceDescription = 'Intel'; InterfaceGuid = '{12345678-1234-1234-1234-123456789abc}'; NdisPhysicalMedium = 14; Status = 'Up' } }
            Mock Get-NetAdapterAdvancedProperty {
                foreach ($x in @('*EEE', '1', @('0', '1')), @('*LsoV2IPv4', '1', @('0', '1')), @('*InterruptModeration', '1', @('0', '1')), @('ULPMode', '1', @('1', '2')), @('*RSS', '1', @('0', '1'))) {
                    [pscustomobject]@{ RegistryKeyword = $x[0]; RegistryValue = @($x[1]); ValidRegistryValues = $x[2]; DisplayName = $x[0]; DisplayValue = 'On' }
                }
            }
            Mock Get-NetAdapterPowerManagement { throw 'not supported' }
            Mock Get-NetAdapterBinding { [pscustomobject]@{ ComponentID = 'ms_lltdio'; Enabled = $true; DisplayName = 'LLTD' }; [pscustomobject]@{ ComponentID = 'ms_tcpip'; Enabled = $true; DisplayName = 'IPv4' } }
            Mock Get-NetQosPolicy { }
            $plain = @(Step-Network (Get-CsCatalog) @{})
            @($plain | Where-Object List -eq 'NicProps' | ForEach-Object { $_.Entry.Keyword }) | Should -Be @('*EEE')
            @($plain | Where-Object List -eq 'NicBindings' | ForEach-Object { $_.Entry.ComponentID }) | Should -Be @('ms_lltdio')
            @($plain | Where-Object List -eq 'QosPolicies').Count | Should -Be 0
            Should -Invoke Get-NetAdapterAdvancedProperty -Times 1 -Exactly
            $more = @(Step-Network (Get-CsCatalog) @{ Tier = 'Extreme'; QosDscp = $true })
            @($more | Where-Object List -eq 'NicProps' | ForEach-Object { $_.Entry.Keyword }) | Should -Be @('*EEE', '*InterruptModeration')
            @($more | Where-Object List -eq 'QosPolicies').Count | Should -Be 1
        }
    }
}

Describe 'Audit' {
    BeforeAll { Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking }
    It 'reads boot options in any language' {
        InModuleScope ZazzopCS2 {
            foreach ($yes in 'Yes', 'Evet', 'Ja', 'Oui', 'Tak', ([string][char]0x0414 + [char]0x0430), ([string][char]0x306F)) { Test-CsBootFlag "testsigning             $yes" 'testsigning' | Should -BeTrue -Because $yes }
            foreach ($no in 'No', "Hay$([char]0x0131)r", 'Nein', "N$([char]0xE3)o", 'Nej', 'Ei', ([string][char]0x041D + [char]0x0435 + [char]0x0442), ([string][char]0x3044)) { Test-CsBootFlag "testsigning             $no" 'testsigning' | Should -BeFalse -Because $no }
            Test-CsBootFlag "identifier   {current}`ndescription  Windows 11" 'testsigning' | Should -BeFalse
        }
    }
}

Describe 'Snapshot' {
    BeforeAll {
        Import-Module (Join-Path (Split-Path -Parent (Split-Path -Parent $PSScriptRoot)) 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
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
        InModuleScope ZazzopCS2 -Parameters @{ First = $first; Second = $second } {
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
        InModuleScope ZazzopCS2 {
            $none = [pscustomobject]@{ Cpu = $null; System = $null; Process = $null }
            $d = Measure-CsCounterDelta $none $none
            $d.CpuBusyPct | Should -BeNullOrEmpty
            $d.ContextSwitchesPerSec | Should -BeNullOrEmpty
        }
    }
    It 'does not show an old boot time as the new one' {
        InModuleScope ZazzopCS2 {
            $boot = Get-Date '2026-12-22 10:00'
            Select-CsBootMs @([pscustomobject]@{ Time = $boot.AddDays(-1); BootMs = '21400' }) $boot | Should -BeNullOrEmpty
            Select-CsBootMs @([pscustomobject]@{ Time = $boot.AddMinutes(2); BootMs = '18000' }, [pscustomobject]@{ Time = $boot.AddDays(-1); BootMs = '21400' }) $boot | Should -Be 18000
            Select-CsBootMs $null $boot | Should -BeNullOrEmpty
        }
    }
    It 'gives a range, and only from three boots on' {
        InModuleScope ZazzopCS2 {
            $r = Compare-CsBoots @(400, 404, 396, 402, 398) @(420, 424, 416, 422, 418)
            [math]::Round($r.Delta, 2) | Should -Be 5; [math]::Round($r.Low, 2) | Should -Be 3.79; [math]::Round($r.High, 2) | Should -Be 6.22; $r.Verdict | Should -Be 'higher'
            $r = Compare-CsBoots @(150, 165, 140) @(158, 150, 171)
            [math]::Round($r.Low, 2) | Should -Be -13.23; [math]::Round($r.High, 2) | Should -Be 27.93; $r.Verdict | Should -Be 'unclear'
            (Compare-CsBoots @(5, 5, 5) @(5, 5, 5)).Verdict | Should -Be 'unclear'
            Compare-CsBoots @(1, 2) @(1, 2) | Should -BeNullOrEmpty
        }
    }
    It 'refuses names that are not plain file names' {
        InModuleScope ZazzopCS2 { { Get-CsSnapshotFile '..\evil' } | Should -Throw }
    }
}
