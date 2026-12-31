# What Test-CsPrerequisites says about a PC. Changes nothing.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    function New-State([hashtable]$Change = @{}) {
        $s = @{ Build = 26200; Revision = 1; Release = '25H2'; Edition = 'Professional'; InstallationType = 'Client'; Architecture = 'AMD64'; Process64 = $true
            Admin = $true; OtherUser = $null; FreeGB = 100; RebootPending = $false; UpdateInstalling = $false; OnBattery = $false; Running = @(); Managed = $false }
        foreach ($k in $Change.Keys) { $s[$k] = $Change[$k] }
        [pscustomobject]$s
    }
}

Describe 'Prerequisites' {
    BeforeAll {
        Mock Get-CsWindowsSupport -ModuleName ZazzopCS2 {
            [pscustomobject]@{ Check = 'x'; Detail = 'x'; Status = $(if ($Build -eq 26200) { 'ok' } elseif ($Build -eq 22000) { 'fail' } else { 'skip' }) }
        }
    }
    It 'passes a normal gaming PC' { Test-CsPrerequisites -State (New-State) | Where-Object Status -ne 'ok' | Should -BeNullOrEmpty }
    It 'accepts LTSC' { (Test-CsPrerequisites -State (New-State @{ Edition = 'EnterpriseS' }) | Where-Object Id -EQ 'Edition').Status | Should -Be 'ok' }
    It 'says <Status> to <Name>' -ForEach @(
        @{ Name = 'Windows 10'; Change = @{ Build = 19045 }; Id = 'Windows'; Status = 'fail' }
        @{ Name = 'a Windows 11 without updates'; Change = @{ Build = 22000 }; Id = 'Windows'; Status = 'fail' }
        @{ Name = 'an unknown newer build'; Change = @{ Build = 29000 }; Id = 'Windows'; Status = 'warn' }
        @{ Name = 'Windows Server'; Change = @{ InstallationType = 'Server' }; Id = 'Edition'; Status = 'fail' }
        @{ Name = 'Server Core'; Change = @{ InstallationType = 'Server Core' }; Id = 'Edition'; Status = 'fail' }
        @{ Name = 'ARM64'; Change = @{ Architecture = 'ARM64' }; Id = 'Architecture'; Status = 'fail' }
        @{ Name = '32-bit PowerShell'; Change = @{ Process64 = $false }; Id = 'Process'; Status = 'fail' }
        @{ Name = 'missing rights'; Change = @{ Admin = $false }; Id = 'Admin'; Status = 'fail' }
        @{ Name = 'another account'; Change = @{ OtherUser = 'PC\child' }; Id = 'User'; Status = 'warn' }
        @{ Name = 'a full disk'; Change = @{ FreeGB = 0.4 }; Id = 'Disk'; Status = 'fail' }
        @{ Name = 'little space'; Change = @{ FreeGB = 3 }; Id = 'Disk'; Status = 'warn' }
        @{ Name = 'a running update'; Change = @{ UpdateInstalling = $true }; Id = 'Update'; Status = 'fail' }
        @{ Name = 'an unknown update state'; Change = @{ UpdateInstalling = $null }; Id = 'Update'; Status = 'skip' }
        @{ Name = 'a pending restart'; Change = @{ RebootPending = $true }; Id = 'Reboot'; Status = 'warn' }
        @{ Name = 'battery power'; Change = @{ OnBattery = $true }; Id = 'Power'; Status = 'warn' }
        @{ Name = 'a running game'; Change = @{ Running = @('cs2') }; Id = 'Games'; Status = 'fail' }
        @{ Name = 'a company PC'; Change = @{ Managed = $true }; Id = 'Managed'; Status = 'warn' }
    ) {
        $hit = @(Test-CsPrerequisites -State (New-State $Change) | Where-Object Id -EQ $Id)
        $hit.Count | Should -Be 1
        $hit[0].Status | Should -Be $Status
    }
    It 'sees CS2 and the FACEIT client, not the anti-cheat service' {
        Mock Get-Process -ModuleName ZazzopCS2 { 'cs2', 'FACEIT', 'faceitservice', 'steam', 'cs2helper' | ForEach-Object { [pscustomobject]@{ ProcessName = $_ } } }
        Get-CsRunningGames | Should -Be @('cs2', 'FACEIT')
    }
}
