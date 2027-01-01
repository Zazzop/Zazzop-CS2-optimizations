# Backup and Restore when things go wrong: crashes, tampering, newer versions, other accounts, clock changes.
# Files go to TestDrive only. Every function that could change the PC is mocked.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $me = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    function New-Value([string]$Name = 'AllowNewsAndInterests', $Value = 1) { @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = $Name; Existed = $true; Kind = 'DWord'; Value = $Value } }
    function New-Service([string]$Name = 'DiagTrack', [int]$Start = 2) { @{ Name = $Name; Start = $Start; UserTemplate = $false; UserServiceFlags = $null } }
    function New-Backup([string]$Name, [hashtable]$Content) {
        $b = @{ Tool = 'Zazzop CS2 Optimizations'; Version = 1; Created = '2026-12-11T10:00:00'; Computer = $env:COMPUTERNAME; User = $me; Steps = @('CS2'); Registry = @(); Services = @(); Tasks = @(); AppxRemoved = @() }
        foreach ($k in $Content.Keys) { $b[$k] = $Content[$k] }
        $b | ConvertTo-Json -Depth 6 | Set-Content (Join-Path $dir "backup-$Name.json") -Encoding UTF8
    }
    function Get-Backup([string]$Name) { Get-Content (Join-Path $dir "backup-$Name.json") -Raw | ConvertFrom-Json }
    function Get-Output([scriptblock]$Run) { (& $Run 6>&1 | ForEach-Object { "$_" }) -join "`n" }
}

Describe 'Restore' {
    BeforeEach {
        $dir = Join-Path $TestDrive ([guid]::NewGuid())
        New-Item -ItemType Directory $dir | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$dir" } { param($Dir) $script:BackupDir = $Dir; $script:HwCache = @{} }
        foreach ($c in 'Write-CsRegValue', 'Remove-CsRegValue', 'Set-CsServiceStartValue', 'Set-Acl', 'Enable-ScheduledTask', 'Disable-ScheduledTask', 'Set-NetAdapterAdvancedProperty', 'Get-NetAdapter', 'Initialize-CsBackupDir') { Mock $c -ModuleName ZazzopCS2 { } }
        Mock -ModuleName ZazzopCS2 Test-CsAdmin { $true }
        Mock -ModuleName ZazzopCS2 Get-CsUserMismatch { $null }
        Mock -ModuleName ZazzopCS2 Test-CsTrustedFile { $true }
        $script:restored = New-Object System.Collections.ArrayList
        Mock -ModuleName ZazzopCS2 Restore-CsEntry { [void]$script:restored.Add("$List $($Entry.Name)=$(if ($List -eq 'Registry') { $Entry.Value } else { $Entry.Start })"); 'Done' }
    }

    Context 'A backup of a newer version' {
        It 'keeps lists it does not know, and restores the rest' {
            New-Backup '20261211-100000' @{ Registry = @(New-Value); FirewallRules = @(@{ Name = 'x' }, @{ Name = 'y' }) }
            $r = Invoke-CsRestore 6>$null
            $r.Left | Should -Be 2; $r.Restored | Should -Be 0
            @($r.Open | ForEach-Object { "$($_.List) $($_.Why)" }) | Should -Be @('FirewallRules Unknown', 'FirewallRules Unknown')
            $rest = Get-Backup '20261211-100000'
            @($rest.FirewallRules).Count | Should -Be 2
            @($rest.Registry).Count | Should -Be 0
            $script:restored | Should -Be @('Registry AllowNewsAndInterests=1')
        }
        It 'keeps them through a second Restore too' {
            New-Backup '20261211-100000' @{ FirewallRules = @(@{ Name = 'x' }) }
            [void](Invoke-CsRestore 6>$null); $r = Invoke-CsRestore 6>$null
            $r.Left | Should -Be 1
            @((Get-Backup '20261211-100000').FirewallRules)[0].Name | Should -Be 'x'
        }
        It 'does not mistake other information for a list' {
            New-Backup '20261211-100000' @{ Registry = @(New-Value); Comment = 'text'; EmptyList = @(); Info = @{ A = 1 } }
            (Invoke-CsRestore 6>$null).Restored | Should -Be 1
        }
    }

    Context 'Order' {
        It 'undoes the kinds of changes backwards and each list backwards' {
            New-Backup '20261211-100000' @{ Registry = @((New-Value 'AllowNewsAndInterests' 1), (New-Value 'AllowNewsAndInterests' 2)); Services = @(New-Service) }
            [void](Invoke-CsRestore 6>$null)
            $script:restored | Should -Be @('Services DiagTrack=2', 'Registry AllowNewsAndInterests=2', 'Registry AllowNewsAndInterests=1')
        }
        It 'warns when only an older run is undone and a newer one changed the same setting' {
            New-Backup '20261211-100000' @{ Registry = @(New-Value); Services = @(New-Service) }
            New-Backup '20261212-100000' @{ Registry = @(New-Value 'AllowNewsAndInterests' 5) }
            Get-Output { Invoke-CsRestore -BackupFile (Join-Path $dir 'backup-20261211-100000.json') } | Should -Match '1 setting\(s\) of this run were changed again'
        }
        It 'does not warn when the newest run is undone' {
            New-Backup '20261211-100000' @{ Registry = @(New-Value) }
            New-Backup '20261212-100000' @{ Registry = @(New-Value 'AllowNewsAndInterests' 5) }
            Get-Output { Invoke-CsRestore -BackupFile (Join-Path $dir 'backup-20261212-100000.json') } | Should -Not -Match 'changed again'
        }
        It 'a newer run cannot bring back the value in between after an older run alone was undone' {
            New-Backup '20261211-100000' @{ Registry = @(New-Value); Services = @(New-Service) }
            New-Backup '20261212-100000' @{ Registry = @((New-Value 'AllowNewsAndInterests' 5), (New-Value 'HideRecommendedSection' 7)); FirewallRules = @(@{ Name = 'x' }) }
            New-Backup '20261213-100000' @{ Registry = @(New-Value 'AllowNewsAndInterests' 6) }
            (Invoke-CsRestore -BackupFile (Join-Path $dir 'backup-20261211-100000.json') 6>$null).Restored | Should -Be 1
            @((Get-Backup '20261212-100000').Registry | ForEach-Object Name) | Should -Be @('HideRecommendedSection')
            @((Get-Backup '20261212-100000').FirewallRules).Count | Should -Be 1 -Because 'what this version does not know stays'
            Join-Path $dir 'backup-20261213-100000.json' | Should -Not -Exist -Because 'nothing of it is left to undo'
            @((Get-Content (Join-Path $dir 'restored\backup-20261213-100000.json') -Raw | ConvertFrom-Json).Registry).Count | Should -Be 1 -Because 'the full copy is kept'
        }
    }

    Context 'Crash and partial failure' {
        It 'files the original away before it shortens the open backup' {
            New-Backup '20261211-100000' @{ Services = @((New-Service 'DiagTrack'), (New-Service 'NotOurs')) }
            Mock -ModuleName ZazzopCS2 Write-CsBackupFile { throw 'power cut' }
            $r = Invoke-CsRestore 6>$null
            $r.Skipped | Should -Be 1
            $r.Problems | Should -Match 'power cut'
            @((Get-Backup '20261211-100000').Services).Count | Should -Be 2
            @((Get-Content (Join-Path $dir 'restored\backup-20261211-100000.json') -Raw | ConvertFrom-Json).Services).Count | Should -Be 2
            Join-Path $dir 'restored\backup-20261211-100000.json.tmp' | Should -Not -Exist
        }
        It 'finishes when it is run again after a crash in the middle' {
            New-Backup '20261211-100000' @{ Services = @(New-Service) }
            Mock -ModuleName ZazzopCS2 Complete-CsBackup { throw 'crash' }
            (Invoke-CsRestore 6>$null).Restored | Should -Be 0
            Mock -ModuleName ZazzopCS2 Complete-CsBackup { }
            (Invoke-CsRestore 6>$null).Restored | Should -Be 1
            $script:restored.Count | Should -Be 2
        }
        It 'replaces a leftover temporary file and leaves none behind' {
            $file = Join-Path $dir 'backup-20261211-100000.json'
            Set-Content "$file.tmp" 'half a file'
            InModuleScope ZazzopCS2 -Parameters @{ F = $file } { param($F) Write-CsBackupFile $F @{ Tool = 'a' }; Write-CsBackupFile $F @{ Tool = 'b' } }
            (Get-Content $file -Raw | ConvertFrom-Json).Tool | Should -Be 'b'
            "$file.tmp" | Should -Not -Exist
        }
    }

    Context 'Other accounts and PCs' {
        It 'leaves per-user values of another account in the backup and restores the rest' {
            New-Backup '20261211-100000' @{ User = 'S-1-5-21-1-2-3-1001'; Services = @(New-Service)
                Registry = @((New-Value), @{ Path = 'HKCU:\Software\Microsoft\GameBar'; Name = 'AutoGameModeEnabled'; Existed = $true; Kind = 'DWord'; Value = 0 }) }
            (Invoke-CsRestore 6>$null).Left | Should -Be 1
            $script:restored.Count | Should -Be 2
            @((Get-Backup '20261211-100000').Registry | ForEach-Object Name) | Should -Be @('AutoGameModeEnabled')
        }
        It 'says so when the backup comes from another PC' {
            New-Backup '20261211-100000' @{ Computer = 'SOMEWHERE-ELSE'; Services = @(New-Service) }
            Get-Output { Invoke-CsRestore } | Should -Match 'SOMEWHERE-ELSE'
        }
    }

    Context 'Tampering' {
        It 'does not write: <Name>' -ForEach @(
            @{ Name = 'an unknown registry value'; Content = @{ Registry = @(@{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run'; Name = 'evil'; Existed = $true; Kind = 'String'; Value = 'evil.exe' }) } }
            @{ Name = 'a protected service'; Content = @{ Services = @(@{ Name = 'WinDefend'; Start = 4; UserTemplate = $false; UserServiceFlags = $null }) } }
            @{ Name = 'an unknown kind of value'; Content = @{ Registry = @(@{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Existed = $true; Kind = 'Link'; Value = 1 }) } }
            @{ Name = 'entries that are no objects'; Content = @{ Services = @('WinDefend', 5) } }
        ) {
            New-Backup '20261211-100000' $Content
            $r = Invoke-CsRestore 6>$null
            $r.Restored | Should -Be 0; $r.Left | Should -BeGreaterThan 0
            $script:restored.Count | Should -Be 0
        }
    }
}

Describe 'Trust in backup files' {
    BeforeAll {
        function New-Acl([string[]]$Rules) {
            $acl = New-Object System.Security.AccessControl.FileSecurity
            $acl.SetAccessRuleProtection($true, $false)
            foreach ($r in $Rules) {
                $sid, $rights = $r -split '=', 2
                $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule((New-Object Security.Principal.SecurityIdentifier $sid), $rights, 'Allow')))
            }
            , $acl
        }
        function Test-Locked($Acl) { InModuleScope ZazzopCS2 -Parameters @{ A = $Acl } { param($A) Test-CsAclLocked $A } }
    }
    It 'accepts files only administrators can change, also when others may read them' {
        Test-Locked (New-Acl 'S-1-5-32-544=FullControl', 'S-1-5-18=FullControl') | Should -BeTrue
        Test-Locked (New-Acl 'S-1-5-32-544=FullControl', 'S-1-5-32-545=ReadAndExecute') | Should -BeTrue
    }
    It 'refuses a file somebody else can change: <_>' -ForEach 'S-1-5-32-545=Modify', 'S-1-1-0=Write', 'S-1-5-11=Delete', 'S-1-5-21-1-2-3-1001=FullControl', 'S-1-5-32-545=ChangePermissions', 'S-1-5-32-545=TakeOwnership' {
        Test-Locked (New-Acl 'S-1-5-32-544=FullControl', $_) | Should -BeFalse
    }
    It 'refuses a file in a normal user folder' {
        $f = Join-Path $TestDrive 'backup-20260101-000000.json'; Set-Content $f '{}'
        InModuleScope ZazzopCS2 -Parameters @{ F = $f } { param($F) Test-CsTrustedFile $F | Should -BeFalse }
    }
    It 'refuses a backup folder that is a link or was made by somebody else, before it changes its permissions' {
        $target = Join-Path $TestDrive 'target'; $link = Join-Path $TestDrive 'link'
        New-Item -ItemType Directory $target | Out-Null
        New-Item -ItemType Junction -Path $link -Target $target | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ Link = $link; Target = $target } {
            param($Link, $Target)
            Mock Set-Acl { }
            $script:BackupDir = $Link
            { Initialize-CsBackupDir } | Should -Throw '*link to another folder*'
            $script:BackupDir = $Target
            Mock Test-CsTrustedOwner { $false }
            { Initialize-CsBackupDir } | Should -Throw '*not made by an administrator*'
            Should -Invoke Set-Acl -Times 0 -Exactly
            Mock Test-CsTrustedOwner { $true }
            Initialize-CsBackupDir
            Should -Invoke Set-Acl -Times 1 -Exactly
        }
    }
}

Describe 'Names of backups' {
    BeforeEach {
        $dir = Join-Path $TestDrive ([guid]::NewGuid())
        New-Item -ItemType Directory (Join-Path $dir 'restored') | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$dir" } { param($Dir) $script:BackupDir = $Dir }
        function Get-Name([string]$Now) { InModuleScope ZazzopCS2 -Parameters @{ N = [datetime]$Now } { param($N) Get-CsBackupName $N } }
    }
    It 'uses the time' { Get-Name '2026-12-11T10:00:00' | Should -Be 'backup-20261211-100000.json' }
    It 'sorts after every other backup, also after the clock was set back' {
        Set-Content (Join-Path $dir 'backup-20261211-100000.json') '{}'
        Get-Name '2026-12-11T10:00:00' | Should -Be 'backup-20261211-100001.json'
        Get-Name '2026-12-11T09:00:00' | Should -Be 'backup-20261211-100001.json'
        Set-Content (Join-Path $dir 'restored\backup-20261211-235959.json') '{}'
        Get-Name '2026-12-11T09:00:00' | Should -Be 'backup-20261212-000000.json'
        Get-Name '2026-12-13T09:00:00' | Should -Be 'backup-20261213-090000.json'
    }
    It 'does not follow the regional calendar' {
        $old = [Threading.Thread]::CurrentThread.CurrentCulture
        try { [Threading.Thread]::CurrentThread.CurrentCulture = 'th-TH'; Get-Name '2026-12-11T10:00:00' | Should -Be 'backup-20261211-100000.json' }
        finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
    }
}

# Made with the code of v1.0.0: every registry value, service, task and adapter setting that version could change, and one
# entry of every other kind. When this fails, somebody with an old backup can no longer undo it. Put the removed name into
# Retired of its module, do not change the file.
Describe 'A backup of version 1.0.0' {
    BeforeAll {
        $text = [IO.File]::ReadAllText((Join-Path $root 'tests\fixtures\backup-v1.0.0.json')).Replace('S-1-5-21-1-2-3-1001', $me)
        $old = $text | ConvertFrom-Json
    }
    It 'has an entry of every kind of change' {
        InModuleScope ZazzopCS2 -Parameters @{ Old = $old } {
            param($Old)
            foreach ($t in $script:ChangeTypes.Keys) { @($Old.$t).Count | Should -BeGreaterThan 0 -Because $t }
            Get-CsUnknownLists $Old | Should -BeNullOrEmpty
        }
    }
    It 'is restored completely, and to the right values' {
        $dir = Join-Path $TestDrive ([guid]::NewGuid())
        New-Item -ItemType Directory $dir | Out-Null
        [IO.File]::WriteAllText((Join-Path $dir 'backup-20261225-120000.json'), $text)
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$dir"; Old = $old } {
            param($Dir, $Old)
            $script:BackupDir = $Dir
            Mock Test-CsAdmin { $true }; Mock Get-CsUserMismatch { }; Mock Initialize-CsBackupDir { }; Mock Test-CsTrustedFile { $true }; Mock Write-CsBackupFile { }; Mock Write-Host { }
            # A made-up PC on which every setting is still the way the old run left it.
            $script:pc = @{}; $script:done = New-Object System.Collections.ArrayList
            Mock Get-CsRegState { $k = "$Path|$Name"; if ($script:pc.ContainsKey($k)) { $script:pc[$k] } else { @{ Existed = $true; Kind = 'DWord'; Value = 4 } } }
            Mock Get-CsRegValue { (Get-CsRegState $Path $Name).Value }
            Mock Write-CsRegValue { $script:pc["$Path|$Name"] = @{ Existed = $true; Kind = $Kind; Value = $Value } }
            Mock Remove-CsRegValue { $script:pc["$Path|$Name"] = @{ Existed = $false; Kind = $null; Value = $null } }
            Mock Test-Path { $p = "$Path$LiteralPath"; $p -like 'HKLM:*' -or [IO.File]::Exists($p) -or [IO.Directory]::Exists($p) }
            Mock Get-ScheduledTask { [pscustomobject]@{ State = 'Disabled' } }
            Mock Enable-ScheduledTask { [void]$script:done.Add("task $TaskPath$TaskName") }
            Mock Get-MpPreference { [pscustomobject]@{} }; Mock Remove-MpPreference { [void]$script:done.Add("defender $ExclusionPath") }
            Mock Get-CsEntryAdapter { [pscustomobject]@{ Name = 'LAN'; ifIndex = 7; InterfaceGuid = '{12345678-1234-1234-1234-123456789ABC}' } }
            Mock Set-CsDnsServers { [void]$script:done.Add("dns $IPv4") }
            Mock Get-NetAdapterAdvancedProperty { [pscustomobject]@{ RegistryValue = @('0') } }
            Mock Set-NetAdapterAdvancedProperty { [void]$script:done.Add("nic $RegistryKeyword=$RegistryValue") }
            Mock Set-CsAdapterTurnOff { [void]$script:done.Add("nicpower $Value") }
            Mock Enable-NetAdapterBinding { [void]$script:done.Add("binding $ComponentID") }
            Mock Get-NetQosPolicy { [pscustomobject]@{} }; Mock Remove-NetQosPolicy { [void]$script:done.Add("qos $Name") }
            Mock Get-CsTcpSettings { [pscustomobject]@{ AutoTuning = 'x'; CongestionProvider = 'x'; ReceiveSideScaling = 'x'; ReceiveSegmentCoalescing = 'x'; TaskOffload = 'x' } }; Mock Set-CsTcpValue { [void]$script:done.Add("tcp $Name=$Value") }
            Mock Test-CsPowerPlan { $true }; Mock Get-CsActivePowerPlan { 'ours' }; Mock Set-CsActivePowerPlan { [void]$script:done.Add("active $Plan") }
            Mock Get-CsPowerValue { 999 }; Mock Set-CsPowerValue { [void]$script:done.Add("power $Setting=$Value") }; Mock Remove-CsPowerPlan { [void]$script:done.Add("delete $Plan") }
            Mock Enable-WindowsOptionalFeature { [void]$script:done.Add("feature $FeatureName") }

            $r = Invoke-CsRestore
            @($r.Open | ForEach-Object { "$($_.List) $($_.Text): $($_.Why)" }) | Should -BeNullOrEmpty
            $r.Problems | Should -BeNullOrEmpty
            $r.Left | Should -Be 0; $r.Skipped | Should -Be 0; $r.Restored | Should -Be 1

            foreach ($e in $Old.Registry) {
                $now = $script:pc["$($e.Path)|$($e.Name)"]
                $now.Existed | Should -Be $e.Existed -Because $e.Name; $now.Kind | Should -Be $e.Kind -Because $e.Name; "$($now.Value)" | Should -Be "$($e.Value)" -Because $e.Name
            }
            foreach ($e in $Old.Services) {
                $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($e.Name)"
                $script:pc["$key|Start"].Value | Should -Be $e.Start -Because $e.Name
                if ($e.UserTemplate) { $script:pc["$key|UserServiceFlags"].Value | Should -Be $e.UserServiceFlags -Because $e.Name }
            }
            foreach ($e in $Old.TcpRegistry) { $script:pc["$($e.Path)|$($e.Name)"].Value | Should -Be $e.Value -Because $e.Name }
            $want = @($Old.Tasks | ForEach-Object { "task $($_.Path)$($_.Name)" }) + @($Old.NicProps | ForEach-Object { "nic $($_.Keyword)=$($_.Value)" }) +
                @($Old.NicBindings | ForEach-Object { "binding $($_.ComponentID)" }) + @($Old.TcpSettings | ForEach-Object { "tcp $($_.Name)=$($_.Value)" }) +
                @($Old.PowerValues | ForEach-Object { "power $($_.Setting)=$($_.Ac)" }) + @($Old.Features | ForEach-Object { "feature $_" }) +
                "defender $($Old.Defender[0].Value)", 'dns 192.168.1.10', 'nicpower Enabled', "qos $($Old.QosPolicies[0])", "active $($Old.PowerActive[0].Previous)", "delete $($Old.PowerPlans[0].Plan)"
            Compare-Object $want @($script:done) | ForEach-Object { "$($_.SideIndicator) $($_.InputObject)" } | Should -BeNullOrEmpty
        }
    }
}
