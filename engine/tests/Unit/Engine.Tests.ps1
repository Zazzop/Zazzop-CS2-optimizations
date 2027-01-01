# Unit tests for the engine: what a step plans, preview, and the order of Restore. Run: Invoke-Pester .\tests
# The write path itself (backup before change, failed changes, damaged backups) is covered in Static.Tests.ps1.
# Every function that could change the PC is mocked in BeforeEach; files go to TestDrive only.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    function New-Entry([bool]$Existed, [string]$Kind, $Value) { [pscustomobject]@{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Existed = $Existed; Kind = $Kind; Value = $Value } }
}

Describe 'Engine' {
    BeforeEach {
        # Safety net: nothing below may reach the real system.
        foreach ($c in 'Write-CsRegValue', 'Remove-CsRegValue', 'Set-CsServiceStartValue', 'Set-Acl', 'Enable-ScheduledTask', 'Disable-ScheduledTask',
            'Set-NetAdapterAdvancedProperty', 'Set-NetAdapterPowerManagement', 'Enable-NetAdapterBinding', 'Remove-NetQosPolicy', 'Remove-MpPreference', 'Get-NetAdapter', 'Write-Host') {
            Mock $c -ModuleName ZazzopCS2 { }
        }
        $dir = Join-Path $TestDrive ([guid]::NewGuid())
        New-Item -ItemType Directory $dir | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ Dir = "$dir" } { param($Dir) $script:BackupDir = $Dir; $script:HwCache = @{} }
    }

    Context 'Planning a registry change' {
        BeforeAll {
            function Get-Plan([hashtable]$Now, [string]$Kind, $Value) {
                Mock Get-CsRegState -ModuleName ZazzopCS2 { $Now }.GetNewClosure()
                InModuleScope ZazzopCS2 -Parameters @{ K = $Kind; V = $Value } { param($K, $V) New-CsRegChange 'HKLM:\SOFTWARE\ZazzopCs2Test' 'Sample' $K $V 'text' }
            }
        }
        It 'records the old value and kind' {
            $c = Get-Plan @{ Existed = $true; Kind = 'DWord'; Value = 1 } 'DWord' 0
            $c.List | Should -Be 'Registry'
            $c.New.Value | Should -Be 0
            $c.Entry.Existed | Should -BeTrue
            $c.Entry.Kind | Should -Be 'DWord'
            $c.Entry.Value | Should -Be 1
        }
        It 'records that a value did not exist, so Restore removes it' {
            (Get-Plan @{ Existed = $false; Kind = $null; Value = $null } 'DWord' 0).Entry.Existed | Should -BeFalse
        }
        It 'plans nothing when the value is already set' {
            Get-Plan @{ Existed = $true; Kind = 'DWord'; Value = 1 } 'DWord' 1 | Should -BeNullOrEmpty
        }
        It 'treats 0xFFFFFFFF and the stored -1 as the same DWord' {
            Get-Plan @{ Existed = $true; Kind = 'DWord'; Value = -1 } 'DWord' 4294967295 | Should -BeNullOrEmpty
        }
        It 'plans a change when only the kind differs' {
            Get-Plan @{ Existed = $true; Kind = 'String'; Value = '1' } 'DWord' 1 | Should -Not -BeNullOrEmpty
        }
    }

    Context 'Planning a service change' {
        BeforeAll {
            function Get-Plan([hashtable]$Now, [bool]$UserTemplate) {
                $script:svcKey = $Now
                Mock Get-CsRegValue -ModuleName ZazzopCS2 { $script:svcKey[$Name] }
                InModuleScope ZazzopCS2 -Parameters @{ U = $UserTemplate } { param($U) New-CsServiceChange 'ZazzopCs2TestSvc' -UserTemplate:$U }
            }
        }
        It 'skips a service that is not installed' { Get-Plan @{} $false | Should -BeNullOrEmpty }
        It 'leaves an already disabled service alone' { Get-Plan @{ Start = 4 } $false | Should -BeNullOrEmpty }
        It 'records the old start type and UserServiceFlags' {
            $e = (Get-Plan @{ Start = 3; UserServiceFlags = 3 } $true).Entry
            $e.Name | Should -Be 'ZazzopCs2TestSvc'
            $e.Start | Should -Be 3
            $e.UserTemplate | Should -BeTrue
            $e.UserServiceFlags | Should -Be 3
        }
        It 'still changes a disabled template that Windows would copy at sign-in' { Get-Plan @{ Start = 4; UserServiceFlags = 3 } $true | Should -Not -BeNullOrEmpty }
    }

    Context 'Invoke-CsRun' {
        It 'refuses to apply without administrator rights' {
            Mock Test-CsAdmin -ModuleName ZazzopCS2 { $false }
            Mock Step-CS2 -ModuleName ZazzopCS2 { }
            { Invoke-CsRun -Steps CS2 } | Should -Throw '*Administrator*'
            Should -Invoke Step-CS2 -ModuleName ZazzopCS2 -Times 0 -Exactly
        }
        It 'changes and writes nothing in Preview' {
            InModuleScope ZazzopCS2 {
                Mock Get-CsUserMismatch { $null }
                Mock Step-CS2 { New-CsChange 'Registry' ([pscustomobject]@{ Path = 'HKLM:\SOFTWARE\ZazzopCs2Test'; Name = 'a'; Existed = $false; Kind = $null; Value = $null }) 'a' @{ Kind = 'DWord'; Value = 1 } }
                (Invoke-CsRun -Steps CS2 -Preview).Changed | Should -Be 1
            }
            Should -Invoke Write-CsRegValue -ModuleName ZazzopCS2 -Times 0 -Exactly
            @(Get-ChildItem $dir).Count | Should -Be 0
        }
    }

    Context 'Invoke-CsRestore' {
        BeforeEach {
            Mock Test-CsAdmin -ModuleName ZazzopCS2 { $true }
            Mock Get-CsUserMismatch -ModuleName ZazzopCS2 { $null }
            Mock Initialize-CsBackupDir -ModuleName ZazzopCS2 { }
            Mock Test-CsTrustedFile -ModuleName ZazzopCS2 { $true }
            Mock Get-CsRegState -ModuleName ZazzopCS2 { @{ Existed = $true; Kind = 'DWord'; Value = 99 } }
            $script:written = New-Object System.Collections.ArrayList
            Mock Write-CsRegValue -ModuleName ZazzopCS2 { [void]$script:written.Add($Value) }
            function New-Backup([string]$Day, $Registry, $Qos = @()) {
                @{ Tool = 'Zazzop CS2 Optimizations'; Version = 1; Created = "$Day"; Registry = @($Registry); Services = @(); QosPolicies = @($Qos) } | ConvertTo-Json -Depth 6 | Set-Content (Join-Path $dir "backup-$Day-000000.json") -Encoding UTF8
            }
        }
        It 'restores when there is exactly one backup (v1.1.0 regression)' {
            New-Backup '20260101' (New-Entry $true 'DWord' 1)
            (Invoke-CsRestore).Restored | Should -Be 1
            @($script:written) | Should -Be @(1)
        }
        It 'restores only the file given with -BackupFile' {
            New-Backup '20260101' (New-Entry $true 'DWord' 1)
            New-Backup '20260102' (New-Entry $true 'DWord' 2)
            (Invoke-CsRestore -BackupFile (Join-Path $dir 'backup-20260101-000000.json')).Restored | Should -Be 1
            @($script:written) | Should -Be @(1)
        }
        It 'restores several backups newest first, and each one in reverse' {
            New-Backup '20260102' @((New-Entry $true 'DWord' 21), (New-Entry $true 'DWord' 22))
            New-Backup '20260103' (New-Entry $true 'DWord' 3)
            New-Backup '20260101' (New-Entry $true 'DWord' 1)
            (Invoke-CsRestore).Restored | Should -Be 3
            @($script:written) | Should -Be @(3, 22, 21, 1)
        }
        It 'removes a value that did not exist before' {
            New-Backup '20260101' (New-Entry $false $null $null)
            [void](Invoke-CsRestore)
            Should -Invoke Remove-CsRegValue -ModuleName ZazzopCS2 -Times 1 -Exactly -ParameterFilter { $Name -eq 'AllowNewsAndInterests' }
            $script:written.Count | Should -Be 0
        }
        It 'does nothing when there is no backup' { (Invoke-CsRestore).Restored | Should -Be 0 }
        It 'skips a backup with an untrusted owner and leaves it in place' {
            New-Backup '20260101' (New-Entry $true 'DWord' 1)
            Mock Test-CsTrustedFile -ModuleName ZazzopCS2 { $false }
            (Invoke-CsRestore).Skipped | Should -Be 1
            $script:written.Count | Should -Be 0
            Join-Path $dir 'backup-20260101-000000.json' | Should -Exist
        }
        It 'removes only its own QoS policy' {
            Mock Get-NetQosPolicy -ModuleName ZazzopCS2 { 'policy' }
            New-Backup '20260101' @() @('Company VoIP', 'Zazzop-CS2')
            (Invoke-CsRestore).Left | Should -Be 1
            Should -Invoke Remove-NetQosPolicy -ModuleName ZazzopCS2 -Times 1 -Exactly
            Should -Invoke Remove-NetQosPolicy -ModuleName ZazzopCS2 -Times 1 -Exactly -ParameterFilter { "$Name" -eq 'Zazzop-CS2' }
        }
        It 'reports a service that is gone as gone, not as failed' {
            InModuleScope ZazzopCS2 { Restore-CsEntry 'Services' ([pscustomobject]@{ Name = 'ZazzopCs2NoSuchService'; Start = 3; UserTemplate = $false; UserServiceFlags = $null }) } | Should -Be 'Gone'
        }
    }
}

Describe 'Which steps run' {
    It 'an empty, unknown or foreign step never becomes the whole profile' {
        { Invoke-CsRun -Profile SafeCompetitive -Steps @() -Preview } | Should -Throw '*empty*'
        { Invoke-CsRun -Profile SafeCompetitive -Steps 'Netwrk', 'CPU' -Preview } | Should -Throw "*Unknown step 'Netwrk'*"
        InModuleScope ZazzopCS2 {
            Mock Get-CsRunProfile { @{ Name = 'SafeCompetitive'; Tier = 'Safe'; Steps = @('GPU') } }
            { Invoke-CsRun -Profile SafeCompetitive -Steps 'CPU' -Preview } | Should -Throw '*has no step CPU*'
        }
    }
    It 'a run without a change makes no restore point, one with a change makes one' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsAdmin { $true }; Mock Initialize-CsBackupDir { }; Mock Start-Transcript { }; Mock Stop-Transcript { }; Mock Get-CsFaceitChecks { }
            Mock New-CsRestorePoint { }; Mock Save-CsState { }; Mock Invoke-CsChange { }; Mock Get-CsBlockReason { }
            Mock Step-CPU { }; Mock Step-GPU { }
            [void](Invoke-CsRun -Steps CPU, GPU)
            Should -Invoke New-CsRestorePoint -Times 0 -Exactly
            Mock Step-CPU { New-CsChange 'Registry' ([pscustomobject]@{ Path = 'p'; Name = 'n' }) 'x' 1 }; Mock Step-GPU { New-CsChange 'Registry' ([pscustomobject]@{ Path = 'p'; Name = 'm' }) 'y' 1 }
            [void](Invoke-CsRun -Steps CPU, GPU)
            Should -Invoke New-CsRestorePoint -Times 1 -Exactly
        }
    }
    It 'takes a tier in any case' { InModuleScope ZazzopCS2 { Test-CsTier @{ Tier = 'extreme' } 'Aggressive' | Should -BeTrue; Get-CsTier @{ Tier = 'aggressive' } | Should -BeExactly 'Aggressive' } }
}
