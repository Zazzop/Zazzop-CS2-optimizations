# The calls of cs2opt.exe: what a request may do, and that its answer can be read whatever Windows prints in between.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    function New-Request([hashtable]$Data) { $Data | ConvertTo-Json -Depth 6 | ConvertFrom-Json }
}

Describe 'Change view' {
    It 'names target, old and new value of <Case>' -ForEach @(
        @{ Case = 'a new registry value'; List = 'Registry'; Entry = @{ Path = 'HKCU:\A'; Name = 'B'; Existed = $false; Kind = $null; Value = $null }; New = @{ Kind = 'DWord'; Value = 1 }; Want = 'HKCU:\A\B', 'not set', '1' }
        @{ Case = 'a changed registry value'; List = 'Registry'; Entry = @{ Path = 'HKCU:\A'; Name = 'B'; Existed = $true; Kind = 'String'; Value = '6' }; New = @{ Kind = 'String'; Value = '0' }; Want = 'HKCU:\A\B', '6', '0' }
        @{ Case = 'a service'; List = 'Services'; Entry = @{ Name = 'Fax'; Start = 3; Delayed = $false; UserTemplate = $false; UserServiceFlags = $null }; New = $null; Want = 'service Fax', 'manual', 'disabled' }
        @{ Case = 'a delayed service'; List = 'Services'; Entry = @{ Name = 'MapsBroker'; Start = 2; Delayed = $true; UserTemplate = $false; UserServiceFlags = $null }; New = $null; Want = 'service MapsBroker', 'automatic (delayed)', 'disabled' }
        @{ Case = 'a task'; List = 'Tasks'; Entry = @{ Path = '\X\'; Name = 'Y' }; New = $null; Want = 'task \X\Y', 'enabled', 'disabled' }
        @{ Case = 'a network setting'; List = 'NicProps'; Entry = @{ Adapter = 'Ethernet'; Guid = '{1}'; Keyword = '*EEE'; Value = '1' }; New = '0'; Want = 'Ethernet: *EEE', '1', '0' }
        @{ Case = 'adapter power saving'; List = 'NicPower'; Entry = @{ Adapter = 'Ethernet'; Guid = '{1}'; Value = 'Enabled' }; New = $null; Want = 'Ethernet: power saving', 'on', 'off' }
        @{ Case = 'the active power plan'; List = 'PowerActive'; Entry = @{ Previous = 'a' }; New = 'b'; Want = 'active power plan', 'a', 'b' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ List = $List; Entry = [pscustomobject]$Entry; New = $New; Want = $Want } {
            param($List, $Entry, $New, $Want)
            $v = Get-CsChangeView (New-CsChange $List $Entry 'text' $New -Note 'why')
            $v.Target, $v.From, $v.To | Should -Be $Want
            $v.Note | Should -Be 'why'
        }
    }
    It 'a change nobody can describe still has a target and does not stop the run' {
        InModuleScope ZazzopCS2 { (Get-CsChangeView (New-CsChange 'Registry' ([pscustomobject]@{ Odd = 1 }) 'text' 1)).Target | Should -Not -BeNullOrEmpty }
    }
}

Describe 'Requests' {
    It 'refuses a call it does not know' { { Invoke-CsBridge (New-Request @{ call = 'Invoke-Expression' }) } | Should -Throw '*Unknown call*' }
    It 'restores only a backup of the backup folder, by name: <File>' -ForEach @(
        @{ File = '..\evil.json' }, @{ File = 'C:\Users\Public\backup-20260101-000000.json' }, @{ File = 'backup-20260101-000000.json\..\x.json' }, @{ File = '' }, @{ File = "backup-20260101-000000.json`n" }
    ) {
        Mock Invoke-CsRestore -ModuleName ZazzopCS2 { }
        { Invoke-CsBridge (New-Request @{ call = 'restore'; file = $File; backupDir = "$TestDrive" }) } | Should -Throw '*Not the name of a backup*'
        Should -Invoke Invoke-CsRestore -ModuleName ZazzopCS2 -Times 0 -Exactly
    }
    It 'a run without the word preview is a preview' {
        Mock Test-CsPrerequisites -ModuleName ZazzopCS2 { }
        Mock Invoke-CsRun -ModuleName ZazzopCS2 { [pscustomobject]@{ Preview = [bool]$Preview; Steps = $Steps; Options = $Options } }
        $r = (Invoke-CsBridge (New-Request @{ call = 'run'; profile = 'SafeCompetitive'; steps = @('CPU'); options = @{ KeepPrinter = $true } })).Run
        $r.Preview | Should -BeTrue
        $r.Steps | Should -Be 'CPU'
        $r.Options.KeepPrinter | Should -BeTrue
    }
    It 'a PC that is refused is not changed, and a preview says so before' {
        Mock Test-CsPrerequisites -ModuleName ZazzopCS2 { [pscustomobject]@{ Id = 'Games'; Check = 'Running games'; Status = 'fail'; Detail = 'close first: cs2' }; [pscustomobject]@{ Id = 'Admin'; Check = 'Administrator rights'; Status = 'fail'; Detail = 'missing' } }
        Mock Invoke-CsRun -ModuleName ZazzopCS2 { 'ran' }
        Mock Write-Host -ModuleName ZazzopCS2 { }
        $r = Invoke-CsBridge (New-Request @{ call = 'run'; profile = 'SafeCompetitive'; preview = $false; ignore = @('Games', 'Admin') })
        $r.Run | Should -BeNullOrEmpty
        $r.Refused.Id | Should -Be 'Admin' -Because 'administrator rights cannot be ignored'
        $r = Invoke-CsBridge (New-Request @{ call = 'run'; profile = 'SafeCompetitive'; preview = $true })
        $r.Run | Should -Be 'ran'
        $r.Refused.Id | Should -Be 'Games'
    }
    It 'every open backup is checked, and an older run does not speak for a newer one' {
        $dir = Join-Path $TestDrive 'backups'; [void](New-Item -ItemType Directory $dir)
        $entry = @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Existed = $true; Kind = 'DWord'; Value = 1 }
        foreach ($day in 1, 2) { @{ Tool = 'Zazzop CS2 Optimizations'; Registry = @($entry, @{ Path = 'HKLM:\SOFTWARE\Evil'; Name = 'x'; Existed = $true; Kind = 'DWord'; Value = 1 }) } | ConvertTo-Json -Depth 5 | Set-Content (Join-Path $dir "backup-2026010$day-000000.json") }
        'broken' | Set-Content (Join-Path $dir 'backup-20260103-000000.json')
        Mock Test-CsTrustedFile -ModuleName ZazzopCS2 { $true }
        Mock Test-CsReverted -ModuleName ZazzopCS2 { $false }
        $r = @((Invoke-CsBridge (New-Request @{ call = 'backups'; backupDir = $dir })).Backups)
        $r.Count | Should -Be 3
        $r[0].Ok | Should -BeFalse
        $new = $r[1].Entries | Where-Object Index -eq 0; $old = $r[2].Entries | Where-Object Index -eq 0
        $new.Live | Should -Be 'applied'
        $old.Live | Should -Be 'unknown'
        $old.Detail | Should -Match 'newer run'
        ($r[1].Entries | Where-Object Index -eq 1).Ok | Should -BeFalse -Because 'Restore would refuse it'
    }
    AfterAll { InModuleScope ZazzopCS2 { $script:BackupDir = Join-Path $env:ProgramData 'Zazzop-CS2'; $script:StopFile = '' } }
}

Describe 'Stopping a run' {
    It 'makes no further change, keeps the backup of the ones made and still compares FACEIT' {
        InModuleScope ZazzopCS2 -Parameters @{ File = (Join-Path $TestDrive 'stop') } {
            param($File)
            $script:StopFile = $File
            Mock Test-CsAdmin { $true }; Mock Initialize-CsBackupDir { }; Mock Start-Transcript { }; Mock Stop-Transcript { }; Mock Get-CsFaceitChecks { }; Mock Get-CsUserMismatch { }
            Mock Confirm-CsRestorePoint { }; Mock Get-CsBlockReason { }; Mock Write-Host { }
            $script:saved = 0; Mock Save-CsState { $script:saved = @($State.Registry).Count }
            Mock Invoke-CsChange { [void](New-Item $script:StopFile -Force) }
            Mock Step-CPU { foreach ($n in 'a', 'b', 'c') { New-CsChange 'Registry' ([pscustomobject]@{ Path = 'p'; Name = $n }) $n 1 } }
            Mock Step-GPU { }
            $r = Invoke-CsRun -Steps CPU, GPU
            $script:StopFile = ''
            $r.Stopped | Should -BeTrue
            $r.Changed | Should -Be 1
            $script:saved | Should -Be 1
            Should -Invoke Step-GPU -Times 0 -Exactly
            Should -Invoke Get-CsFaceitChecks -Times 2 -Exactly
        }
    }
}

Describe 'The process cs2opt.exe starts' {
    It 'answers in one marked line, also for an error and with characters outside the code page' {
        $ps = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
        $text = [string][char]0x0130 + [char]0x015F + [char]0x011F + [char]0x4E2D + '"\'
        $request = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes((@{ call = $text; id = 'abc' } | ConvertTo-Json -Compress)))
        $out = @(& $ps -NoProfile -NonInteractive -ExecutionPolicy Bypass -File (Join-Path $root 'src\Bridge.ps1') -Request $request)
        $LASTEXITCODE | Should -Be 0
        $line = @($out | Where-Object { $_ -like 'cs2opt-answer:abc:*' })
        $line.Count | Should -Be 1
        $answer = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($line[0].Substring(18))) | ConvertFrom-Json
        $answer.ok | Should -BeFalse
        $answer.error | Should -Be "Unknown call '$text'"
    }
}
