# The FACEIT checks: what they say about a given PC. Everything they read is mocked, and they never write.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $rules = Join-Path $root 'modules\FACEIT\FACEIT.psd1'
    # A PC that meets everything. A test changes one thing with -Registry ("path|name" = value), -State, -Dg or -Bcd.
    function Get-Checks([hashtable]$Registry = @{}, [hashtable]$State = @{}, [hashtable]$Dg = @{}, [string]$Bcd = '', [bool]$Admin = $true, $Catalog) {
        $script:reg = @{
            'HKLM:\SYSTEM\CurrentControlSet\Control|SystemStartOptions'                       = ' NOEXECUTE=OPTIN  HYPERVISORLAUNCHTYPE=AUTO  FVEBOOT=2666496  NOVGA'
            'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion|CurrentBuildNumber'           = '26200'
            'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion|EditionID'                    = 'Professional'
            'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State|UEFISecureBootEnabled'   = 1
        }
        foreach ($s in 'wuauserv', 'UsoSvc', 'BITS', 'WaaSMedicSvc', 'TrustedInstaller', 'CryptSvc', 'W32Time', 'Winmgmt', 'BFE', 'mpssvc', 'wscsvc') { $script:reg["HKLM:\SYSTEM\CurrentControlSet\Services\$s|Start"] = 3 }
        foreach ($k in $Registry.Keys) { $script:reg[$k] = $Registry[$k] }
        $script:state = @{ CodeIntegrity = 0x401; Firmware = 2; Tpm = 2; Antivirus = 0; PlaybackDevices = 1 }
        foreach ($k in $State.Keys) { $script:state[$k] = $State[$k] }
        $script:dgState = @{ VirtualizationBasedSecurityStatus = 2; AvailableSecurityProperties = @(1, 2, 3); SecurityServicesRunning = @(2) }
        foreach ($k in $Dg.Keys) { $script:dgState[$k] = $Dg[$k] }
        $script:bcd = "identifier              {current}`nnx                      OptIn`n$Bcd"
        Mock -ModuleName ZazzopCS2 Get-CsRegValue { $script:reg["$Path|$Name"] }
        Mock -ModuleName ZazzopCS2 Get-CsPlatformState { $script:state[$What] }
        Mock -ModuleName ZazzopCS2 Get-CimInstance { [pscustomobject]$script:dgState } -ParameterFilter { $ClassName -eq 'Win32_DeviceGuard' }
        Mock -ModuleName ZazzopCS2 Get-CimInstance { [pscustomobject]@{ DataExecutionPrevention_SupportPolicy = 2; DataExecutionPrevention_Available = $true } } -ParameterFilter { $ClassName -eq 'Win32_OperatingSystem' }
        Mock -ModuleName ZazzopCS2 Get-CsLastUpdate { (Get-Date).AddDays(-5) }
        Mock -ModuleName ZazzopCS2 Confirm-SecureBootUEFI { $script:reg['HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State|UEFISecureBootEnabled'] -eq 1 }
        Mock -ModuleName ZazzopCS2 Get-Tpm { [pscustomobject]@{ TpmPresent = $true; TpmReady = $true } }
        Mock -ModuleName ZazzopCS2 Invoke-CsNative { $script:bcd -split "`n" }
        Mock -ModuleName ZazzopCS2 Test-Path { $false } -ParameterFilter { "$LiteralPath" -like '*RebootRequired' }
        InModuleScope ZazzopCS2 -Parameters @{ A = $Admin; C = $Catalog } {
            param($A, $C)
            if (-not $C) { $C = Get-CsCatalog }
            $checks = @(Get-CsFaceitChecks $C $A)
            [pscustomobject]@{ Checks = $checks; Verdict = Get-CsFaceitVerdict $checks $A; Bad = @($checks | Where-Object { $_.Status -in 'fail', 'warn' } | ForEach-Object { "$($_.Id) $($_.Status)" }) }
        }
    }
    function Get-Rules([scriptblock]$Change) {
        $text = Get-Content $rules -Raw
        $file = Join-Path $TestDrive "$([guid]::NewGuid()).psd1"
        Set-Content $file (& $Change $text)
        $file
    }
}

Describe 'FACEIT checks' {
    It 'passes a PC that meets everything' {
        $r = Get-Checks
        $r.Bad | Should -BeNullOrEmpty
        $r.Verdict | Should -Be 'pass'
    }
    It 'finds the same without administrator rights, but does not call it a pass' {
        $r = Get-Checks -Admin $false
        $r.Bad | Should -BeNullOrEmpty
        $r.Verdict | Should -Be 'incomplete'
        @($r.Checks | Where-Object Status -eq 'skip' | ForEach-Object Id) | Should -Be @('tpm-ready', 'faceit-service', 'steam-service')
        Should -Invoke Invoke-CsNative -ModuleName ZazzopCS2 -Times 0 -Exactly
        Should -Invoke Get-Tpm -ModuleName ZazzopCS2 -Times 0 -Exactly
    }
    It '<Id>: <Status> when <Why>' -ForEach @(
        @{ Why = 'Secure Boot is off'; Id = 'secure-boot'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State|UEFISecureBootEnabled' = 0 } } }
        @{ Why = 'Windows starts in legacy mode'; Id = 'uefi'; Status = 'fail'; With = @{ State = @{ Firmware = 1 } } }
        @{ Why = 'there is no TPM'; Id = 'tpm'; Status = 'fail'; With = @{ State = @{ Tpm = 0 } } }
        @{ Why = 'the TPM is version 1.2'; Id = 'tpm'; Status = 'fail'; With = @{ State = @{ Tpm = 1 } } }
        @{ Why = 'VBS does not run'; Id = 'vbs'; Status = 'warn'; With = @{ Dg = @{ VirtualizationBasedSecurityStatus = 1 } } }
        @{ Why = 'there is no DMA protection'; Id = 'iommu'; Status = 'warn'; With = @{ Dg = @{ AvailableSecurityProperties = @(1, 2) } } }
        @{ Why = 'Memory Integrity is off'; Id = 'hvci'; Status = 'warn'; With = @{ Dg = @{ SecurityServicesRunning = @(0) }; State = @{ CodeIntegrity = 1 } } }
        @{ Why = 'a step switched VBS off for the next start'; Id = 'core-isolation-next'; Status = 'warn'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity' = 0 } } }
        @{ Why = 'a policy switched HVCI off for the next start'; Id = 'core-isolation-next'; Status = 'warn'; With = @{ Registry = @{ 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard|HypervisorEnforcedCodeIntegrity' = 0 } } }
        @{ Why = 'testsigning is set for the next start'; Id = 'testsigning'; Status = 'fail'; With = @{ Bcd = 'testsigning             Yes' } }
        @{ Why = 'testsigning is set, in Turkish'; Id = 'testsigning'; Status = 'fail'; With = @{ Bcd = 'testsigning             Evet' } }
        @{ Why = 'nointegritychecks is set'; Id = 'nointegritychecks'; Status = 'fail'; With = @{ Bcd = 'nointegritychecks       Yes' } }
        @{ Why = 'integrity checks are off through loadoptions'; Id = 'nointegritychecks'; Status = 'fail'; With = @{ Bcd = 'loadoptions             DISABLE_INTEGRITY_CHECKS' } }
        @{ Why = 'debug is set'; Id = 'debug'; Status = 'fail'; With = @{ Bcd = 'debug                   Yes' } }
        @{ Why = 'DEP is off for the next start'; Id = 'dep'; Status = 'fail'; With = @{ Bcd = 'nx                      AlwaysOff' } }
        @{ Why = 'the hypervisor is off for the next start'; Id = 'hypervisor'; Status = 'fail'; With = @{ Bcd = 'hypervisorlaunchtype    Off' } }
        @{ Why = 'the secure kernel is off for the next start'; Id = 'hypervisor'; Status = 'fail'; With = @{ Bcd = 'vsmlaunchtype           Off' } }
        @{ Why = 'the hypervisor may not use the IOMMU'; Id = 'hypervisor'; Status = 'fail'; With = @{ Bcd = 'hypervisoriommupolicy   Disable' } }
        @{ Why = 'Windows was started without signature enforcement'; Id = 'driver-signing'; Status = 'fail'; With = @{ State = @{ CodeIntegrity = 0 } } }
        @{ Why = 'the blocklist is off and HVCI too'; Id = 'driver-blocklist'; Status = 'warn'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Config|VulnerableDriverBlocklistEnable' = 0 }; Dg = @{ SecurityServicesRunning = @(0) }; State = @{ CodeIntegrity = 1 } } }
        @{ Why = 'Windows Update is disabled'; Id = 'update-services'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\wuauserv|Start' = 4 } } }
        @{ Why = 'an update service is missing'; Id = 'update-services'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\UsoSvc|Start' = $null } } }
        @{ Why = 'a policy stops updates'; Id = 'update-policy'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU|NoAutoUpdate' = 1 } } }
        @{ Why = 'updates are paused'; Id = 'update-policy'; Status = 'warn'; With = @{ Registry = @{ 'HKLM:\SOFTWARE\Microsoft\WindowsUpdate\UX\Settings|PauseUpdatesExpiryTime' = '2099-01-01T00:00:00Z' } } }
        @{ Why = 'no antivirus is on'; Id = 'antivirus'; Status = 'warn'; With = @{ State = @{ Antivirus = 2 } } }
        @{ Why = 'the FACEIT service is disabled'; Id = 'faceit-service'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\FACEITService|Start' = 4 } } }
        @{ Why = 'the FACEIT driver is disabled'; Id = 'faceit-service'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\FACEITService|Start' = 3; 'HKLM:\SYSTEM\CurrentControlSet\Services\FACEIT|Start' = 4 } } }
        @{ Why = 'the Steam service is disabled'; Id = 'steam-service'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\Steam Client Service|Start' = 4 } } }
        @{ Why = 'the clock service is disabled'; Id = 'system-services'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\W32Time|Start' = 4 } } }
        @{ Why = 'root certificates are not updated'; Id = 'root-certificates'; Status = 'warn'; With = @{ Registry = @{ 'HKLM:\SOFTWARE\Policies\Microsoft\SystemCertificates\AuthRoot|DisableRootAutoUpdate' = 1 } } }
        @{ Why = 'the PC gets Insider builds'; Id = 'windows-insider'; Status = 'fail'; With = @{ Registry = @{ 'HKLM:\SOFTWARE\Microsoft\WindowsSelfHost\UI\Selection|UIBranch' = 'Dev' } } }
    ) {
        $r = Get-Checks @With
        $r.Bad | Should -Contain "$Id $Status"
        if ($Status -eq 'fail') { $r.Verdict | Should -Be 'fail' }
        # Nothing else may complain: a wrong message sends people into their UEFI for nothing.
        @($r.Bad | Where-Object { $_ -notlike "$Id *" -and -not ($Id -eq 'driver-blocklist' -and $_ -like 'hvci *') }) | Should -BeNullOrEmpty
    }
    It 'sees testsigning of this start without administrator rights: <_>' -ForEach ' NOEXECUTE=OPTIN  TESTSIGNING', 'TESTSIGNING  NOVGA' {
        (Get-Checks -Admin $false -Registry @{ 'HKLM:\SYSTEM\CurrentControlSet\Control|SystemStartOptions' = $_ }).Bad | Should -Contain 'testsigning fail'
    }
    It 'sees the debugger, but not a word that only contains it' {
        (Get-Checks -Admin $false -Registry @{ 'HKLM:\SYSTEM\CurrentControlSet\Control|SystemStartOptions' = ' NOEXECUTE=OPTIN  DEBUG  DEBUGPORT=NET' }).Bad | Should -Be @('debug fail')
        (Get-Checks -Admin $false -Registry @{ 'HKLM:\SYSTEM\CurrentControlSet\Control|SystemStartOptions' = ' NOEXECUTE=OPTIN  NODEBUG' }).Bad | Should -BeNullOrEmpty
    }
    It 'skips what Windows does not say, and calls that incomplete' {
        $r = Get-Checks -State @{ Tpm = $null; CodeIntegrity = $null; Firmware = $null; Antivirus = $null }
        $r.Bad | Should -BeNullOrEmpty
        $r.Verdict | Should -Be 'incomplete'
    }
    It 'warns about old updates' {
        Mock -ModuleName ZazzopCS2 Get-CsLastUpdate { [datetime]'2026-01-10' }
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            @(Get-CsUpdateChecks $c ([datetime]'2026-02-10') | Where-Object Id -eq 'update-recent').Status | Should -Be 'ok'
            @(Get-CsUpdateChecks $c ([datetime]'2026-06-10') | Where-Object Id -eq 'update-recent').Status | Should -Be 'warn'
        }
    }
    It 'a group that cannot be read does not hide the others' {
        Mock -ModuleName ZazzopCS2 Get-CsFirmwareChecks { throw 'broken' }
        $r = Get-Checks
        @($r.Checks | Where-Object Check -eq 'Firmware').Status | Should -Be 'skip'
        $r.Verdict | Should -Be 'incomplete'
        @($r.Checks | Where-Object Id -eq 'vbs').Status | Should -Be 'ok'
    }
    It 'Windows 10: warns until FACEIT needs Windows 11, then fails' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            (Get-CsWindowsSupport $c 19045 'Professional' ([datetime]'2027-10-31')).Status | Should -Be 'warn'
            (Get-CsWindowsSupport $c 19045 'Professional' ([datetime]'2027-11-02')).Status | Should -Be 'fail'
        }
    }
    It 'the comparison after a run catches what a step broke' {
        $before = (Get-Checks).Checks
        $after = (Get-Checks -Registry @{ 'HKLM:\SYSTEM\CurrentControlSet\Services\CryptSvc|Start' = 4 } -Bcd 'testsigning  Yes').Checks
        InModuleScope ZazzopCS2 -Parameters @{ B = $before; A = $after } { param($B, $A) @(Compare-CsFaceitChecks $B $A | ForEach-Object Check | Sort-Object) | Should -Be @('bcdedit testsigning', 'Service CryptSvc') }
    }
    It 'gives every check its own name, so that before and after can be matched' {
        (Get-Checks).Checks | Group-Object Check | Where-Object Count -gt 1 | ForEach-Object Name | Should -BeNullOrEmpty
    }
    It 'reads the real PC without an error' {
        InModuleScope ZazzopCS2 {
            foreach ($what in 'CodeIntegrity', 'Firmware') { Get-CsPlatformState $what | Should -Not -BeNullOrEmpty -Because $what }
            { Get-CsPlatformState 'Tpm'; Get-CsPlatformState 'Antivirus'; Get-CsPlatformState 'PlaybackDevices' } | Should -Not -Throw
        }
    }
}

Describe 'FACEIT.psd1' {
    It 'is complete' { InModuleScope ZazzopCS2 { $c = Get-CsCatalog; Test-CsFaceitData $c.FACEIT | Should -BeNullOrEmpty; Test-CsGuardData $c.FACEIT | Should -BeNullOrEmpty } }
    It 'marks as confirmed only what a FACEIT article says' {
        InModuleScope ZazzopCS2 { foreach ($r in (Get-CsCatalog).FACEIT.Requirements | Where-Object Confirmed) { $r.Source | Should -Match '^https://support\.faceit\.com/' -Because $r.Id } }
    }
    It 'a changed level changes the result, without a change of code' {
        $file = Get-Rules { param($t) $t -replace "(Id = 'iommu'.*Level = )'rollout'", '$1''required''' }
        $catalog = InModuleScope ZazzopCS2 -Parameters @{ F = $file } { param($F) $c = Get-CsCatalog; $c['FACEIT'] = Import-CsFaceitRequirements $F; $c }
        (Get-Checks -Dg @{ AvailableSecurityProperties = @(1) } -Catalog $catalog).Bad | Should -Be @('iommu fail')
    }
    It 'shows a requirement it has no check for' {
        $catalog = InModuleScope ZazzopCS2 { $c = Get-CsCatalog; $c.FACEIT.Requirements += @{ Id = 'new-thing'; Title = 'New thing'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'; How = 'x'; Source = 'https://support.faceit.com/x' }; $c }
        $r = Get-Checks -Catalog $catalog
        @($r.Checks | Where-Object Id -eq 'new-thing').Status | Should -Be 'skip'
        $r.Verdict | Should -Be 'incomplete'
    }
    It 'refuses a rules file with <Name>' -ForEach @(
        @{ Name = 'a misspelled level'; Change = { param($t) $t -replace "(Id = 'tpm'.*Level = )'required'", '$1''must''' }; Text = '*tpm: Level*' }
        @{ Name = 'a missing requirement'; Change = { param($t) $t -replace "Id = 'secure-boot'", "Id = 'something-else'" }; Text = '*secure-boot is missing*' }
        @{ Name = 'a wrong date'; Change = { param($t) $t -replace "(?m)^    Reviewed = '2026-12-25'", "    Reviewed = '25.12.2026'" }; Text = '*Reviewed is not a date*' }
        @{ Name = 'an unsafe source'; Change = { param($t) $t -replace 'https://support.faceit.com/hc/en-us/articles/4407006362002', 'javascript:x' }; Text = '*Source*' }
        @{ Name = 'a guard with holes'; Change = { param($t) $t -replace "'WinDefend', ", '' }; Text = '*Guard:*WinDefend*' }
        @{ Name = 'code in it'; Change = { param($t) $t -replace "Reviewed = '2026-12-25'", 'Reviewed = (Get-Date)' }; Text = '*Not a rules file*' }
        @{ Name = 'something else in it'; Change = { "@{ A = 1 }" }; Text = '*cannot be used*' }
    ) {
        $file = Get-Rules $Change
        InModuleScope ZazzopCS2 -Parameters @{ F = $file; T = $Text } { param($F, $T) { Import-CsFaceitRequirements $F } | Should -Throw $T }
    }
}

Describe 'Health' {
    It 'compares a <List> entry with the PC: <Name>' -ForEach @(
        @{ List = 'Registry'; Name = 'old value is back'; Entry = @{ Path = 'p'; Name = 'n'; Existed = $true; Kind = 'DWord'; Value = 1 }; Now = 1; Expected = $true }
        @{ List = 'Registry'; Name = 'new value still there'; Entry = @{ Path = 'p'; Name = 'n'; Existed = $true; Kind = 'DWord'; Value = 1 }; Now = 0; Expected = $false }
        @{ List = 'Registry'; Name = 'value is gone again'; Entry = @{ Path = 'p'; Name = 'n'; Existed = $false; Kind = $null; Value = $null }; Now = $null; Expected = $true }
        @{ List = 'Services'; Name = 'start type is back'; Entry = @{ Name = 's'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }; Now = 2; Expected = $true }
        @{ List = 'Services'; Name = 'still disabled'; Entry = @{ Name = 's'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }; Now = 4; Expected = $false }
        @{ List = 'Services'; Name = 'not installed'; Entry = @{ Name = 's'; Start = 2; UserTemplate = $false; UserServiceFlags = $null }; Now = $null; Expected = $null }
        @{ List = 'PowerScheme'; Name = 'no comparison for this type'; Entry = @{ Name = 's' }; Now = 1; Expected = $null }
    ) {
        InModuleScope ZazzopCS2 -Parameters $_ {
            $value = $Now
            Mock Get-CsRegValue { $value }
            Mock Get-CsRegState { @{ Existed = $null -ne $value; Kind = 'DWord'; Value = $value } }
            Test-CsReverted $List ([pscustomobject]$Entry) | Should -Be $Expected
        }
    }
    It 'counts only the newest entry of a setting, and nothing that is not ours' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegState { @{ Existed = $true; Kind = 'DWord'; Value = 7 } }
            $entry = { param($V, $N = 'AllowNewsAndInterests') [pscustomobject]@{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = $N; Existed = $true; Kind = 'DWord'; Value = $V } }
            $newer = [pscustomobject]@{ Registry = @((& $entry 5)) }; $older = [pscustomobject]@{ Registry = @((& $entry 7), (& $entry 7 'NotOurs')) }
            $d = Get-CsDrift @($newer, $older) (Get-CsCatalog)
            $d.Compared | Should -Be 1; $d.Reverted.Count | Should -Be 0
            (Get-CsDrift @($older) (Get-CsCatalog)).Reverted | Should -Be @('HKLM:\SOFTWARE\Policies\Microsoft\Dsh\AllowNewsAndInterests')
        }
    }
    It 'reports an unreadable backup as a problem' {
        $dir = Join-Path $TestDrive 'b'; New-Item -ItemType Directory $dir | Out-Null
        Set-Content (Join-Path $dir 'backup-20260101-000000.json') '{ "Registry": ['
        InModuleScope ZazzopCS2 -Parameters @{ D = "$dir" } {
            param($D)
            $script:BackupDir = $D
            Mock Test-CsTrustedFile { $true }
            @(Get-CsBackupHealth (Get-CsCatalog) (Get-Date))[0].Status | Should -Be 'fail'
        }
    }
    It 'says when Windows has not been restarted since the run' {
        $dir = Join-Path $TestDrive 'c'; New-Item -ItemType Directory $dir | Out-Null
        @{ Tool = 'Zazzop CS2 Optimizations'; Created = '2026-12-11T10:00:00'; Registry = @() } | ConvertTo-Json | Set-Content (Join-Path $dir 'backup-20261211-100000.json')
        InModuleScope ZazzopCS2 -Parameters @{ D = "$dir" } {
            param($D)
            $script:BackupDir = $D
            Mock Test-CsTrustedFile { $true }
            @(Get-CsBackupHealth (Get-CsCatalog) ([datetime]'2026-12-11T09:00:00') | ForEach-Object Check) | Should -Contain 'Restart'
            @(Get-CsBackupHealth (Get-CsCatalog) ([datetime]'2026-12-11T11:00:00') | ForEach-Object Check) | Should -Not -Contain 'Restart'
        }
    }
    It 'fails on a stopped service, no network, no sound and a broken graphics driver' {
        InModuleScope ZazzopCS2 {
            Mock Get-Service { [pscustomobject]@{ Status = $(if ($Name -eq 'Audiosrv') { 'Stopped' } else { 'Running' }) } }
            (Get-CsServiceHealth (Get-CsCatalog)).Detail | Should -Be 'not running: Audiosrv (Stopped)'
            Mock Test-CsNetworkUp { $false }; Mock Test-CsNameLookup { $true }
            @(Get-CsNetworkHealth | ForEach-Object Status) | Should -Be @('fail', 'skip')
            Mock Test-CsNetworkUp { $true }; Mock Test-CsNameLookup { $false }
            @(Get-CsNetworkHealth | ForEach-Object Status) | Should -Be @('ok', 'fail')
            Mock Get-CsPlatformState { 0 }
            Mock Get-CimInstance { [pscustomobject]@{ PNPDeviceID = 'PCI\VEN_10DE&DEV_1'; Name = 'GPU'; ConfigManagerErrorCode = 43 } }
            Mock Get-CsProblemDevices { [pscustomobject]@{ Id = 'USB\VID_1&PID_2\SERIAL123'; Code = 10 }, [pscustomobject]@{ Id = 'PCI\X\1'; Code = 22 } }
            $d = @(Get-CsDeviceHealth)
            @($d | ForEach-Object Status) | Should -Be @('fail', 'fail', 'warn')
            $d[2].Detail | Should -Match '^1 with a problem'
            $d[2].Detail | Should -Not -Match 'SERIAL123'
        }
    }
    It 'counts events, and takes "no events" as good in any language' {
        InModuleScope ZazzopCS2 {
            Mock Get-WinEvent {
                if ($FilterHashtable.ProviderName -eq 'disk') { return 1..3 | ForEach-Object { [pscustomobject]@{ Id = 153 } } }
                Write-Error -Message 'Kein Ereignis' -ErrorId 'NoMatchingEventsFound' -ErrorAction Stop
            }
            $e = @(Get-CsEventHealth (Get-CsCatalog) (Get-Date))
            @($e | Where-Object Status -ne 'ok' | ForEach-Object Check) | Should -Be @('Events: disk')
            @($e | Where-Object Status -eq 'warn')[0].Detail | Should -Match '^3 since the last start \(event 153 x3\)'
        }
    }
    It 'lists devices of the real PC without an error' { InModuleScope ZazzopCS2 { { Get-CsProblemDevices } | Should -Not -Throw } }
}

Describe 'Scripts' {
    BeforeAll {
        function Invoke-Script([string]$Name, [string[]]$Arguments) {
            $out = & (Get-Process -Id $PID).Path -NoProfile -File (Join-Path $root "scripts\$Name") @Arguments 2>$null
            [pscustomobject]@{ Code = $LASTEXITCODE; Out = $out -join "`n" }
        }
    }
    It 'FaceitCheck -Json prints only JSON, and the exit code fits the verdict' {
        $r = Invoke-Script 'FaceitCheck.ps1' '-Json'
        $r.Code | Should -Be @{ pass = 0; fail = 1; incomplete = 3 }[($r.Out | ConvertFrom-Json).Verdict]
        $r.Out | Should -Not -Match ([regex]::Escape($env:COMPUTERNAME))
    }
    It 'FaceitCheck says 2 for a rules file it cannot use' { (Invoke-Script 'FaceitCheck.ps1' '-RequirementsFile', (Join-Path $TestDrive 'none.psd1')).Code | Should -Be 2 }
}
