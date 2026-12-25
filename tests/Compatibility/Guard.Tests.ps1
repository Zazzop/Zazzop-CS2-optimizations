# FACEIT safety. These tests stop anyone from adding a change that FACEIT, Steam or Windows itself depends on.
# They do not read the guard's own rules for what must be protected: a rule removed by mistake has to fail here.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $code = (Get-ChildItem $root | Where-Object Name -NotIn '.git', '.claude', 'dist', 'tests', 'docs' | Get-ChildItem -Recurse -File -Include *.ps1, *.psm1 | ForEach-Object { Get-Content $_.FullName -Raw }) -join "`n"
    $code += (Get-ChildItem $root -File | Where-Object Extension -In '.ps1', '.bat' | ForEach-Object { Get-Content $_.FullName -Raw }) -join "`n"
    function Get-Reason([string]$List, $Entry) {
        InModuleScope ZazzopCS2 -Parameters @{ List = $List; Entry = $Entry } { param($List, $Entry) Get-CsBlockReason (New-CsChange $List $Entry 'x' $null) (Get-CsCatalog) }
    }
}

Describe 'Guard' {
    It 'refuses to disable <_>' -ForEach 'FACEIT', 'FACEITService', 'Steam Client Service', 'wuauserv', 'UsoSvc', 'WaaSMedicSvc', 'TrustedInstaller', 'BITS', 'CryptSvc', 'W32Time', 'Winmgmt',
        'BFE', 'mpssvc', 'TBS', 'HvHost', 'SecurityHealthService', 'wscsvc', 'WinDefend', 'WdNisSvc', 'TextInputManagementService', 'Audiosrv', 'AudioEndpointBuilder', 'Dhcp', 'Dnscache', 'NlaSvc', 'RasMan', 'PlugPlay', 'Power' {
        Get-Reason 'Services' ([pscustomobject]@{ Name = $_; Start = 3 }) | Should -Not -BeNullOrEmpty
    }
    It 'refuses to write <_>' -ForEach @(
        'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity|Enabled'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard|HypervisorEnforcedCodeIntegrity'
        'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Config|VulnerableDriverBlocklistEnable'
        'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State|UEFISecureBootEnabled'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows Defender|DisableAntiSpyware'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows Defender\Real-Time Protection|DisableRealtimeMonitoring'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU|NoAutoUpdate'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management|FeatureSettingsOverride'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\kernel|MitigationOptions'
        'HKLM:\SYSTEM\CurrentControlSet\Services\FACEIT|Start'
        'HKLM:\SYSTEM\CurrentControlSet\Services\WinDefend|Start') {
        $path, $name = $_ -split '\|', 2
        Get-Reason 'Registry' ([pscustomobject]@{ Path = $path; Name = $name; Existed = $false; Kind = $null; Value = $null }) | Should -Not -BeNullOrEmpty
    }
    It 'refuses to disable task <_>' -ForEach '\Microsoft\Windows\Windows Defender\|Windows Defender Scheduled Scan', '\Microsoft\Windows\WindowsUpdate\|Scheduled Start', '\Microsoft\Windows\UpdateOrchestrator\|Schedule Scan', '\Microsoft\Windows\PI\|Secure-Boot-Update', '\|FACEIT Update' {
        $path, $name = $_ -split '\|', 2
        Get-Reason 'Tasks' ([pscustomobject]@{ Path = $path; Name = $name }) | Should -Not -BeNullOrEmpty
    }
    It 'matches in a Turkish Windows too' {
        $old = [Threading.Thread]::CurrentThread.CurrentCulture
        try { [Threading.Thread]::CurrentThread.CurrentCulture = 'tr-TR'; Get-Reason 'Services' ([pscustomobject]@{ Name = 'faceitclient'; Start = 3 }) | Should -Not -BeNullOrEmpty }
        finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
    }
    It 'blocks what it cannot check' { Get-Reason 'Services' $null | Should -Not -BeNullOrEmpty }
    It 'never removes <_>' -ForEach 'Microsoft.VCLibs.140.00', 'Microsoft.UI.Xaml.2.8', 'Microsoft.DesktopAppInstaller', 'Microsoft.WindowsStore', 'Microsoft.SecHealthUI', 'Microsoft.HEVCVideoExtension' {
        InModuleScope ZazzopCS2 -Parameters @{ N = $_ } { param($N) Test-CsAppProtected $N (Get-CsCatalog) | Should -BeTrue }
    }
    It 'stops a blocked change before it reaches the backup or the PC' {
        InModuleScope ZazzopCS2 {
            Mock Write-Host { }
            Mock Write-CsRegValue { }
            Mock Save-CsState { }
            Mock Step-CS2 { New-CsChange 'Services' ([pscustomobject]@{ Name = 'FACEIT'; Start = 3; UserTemplate = $false; UserServiceFlags = $null }) 'disable service FACEIT' $null }
            $state = New-CsState 'CS2'
            $r = @(Invoke-CsStep 'CS2' $state (Get-CsCatalog) @{})
            $r[0].Status | Should -Be 'Blocked'
            $state.Services.Count | Should -Be 0
            Should -Invoke Write-CsRegValue -Times 0 -Exactly
        }
    }
}

Describe 'No module asks for something the guard forbids' {
    It 'services, tasks, registry values and apps of every tier' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog; $s = $c.Services
            $names = @(Get-CsAllItems $s 'Services') + @(Get-CsAllItems $s 'UserServices') + @(Get-CsAllItems $s 'Groups' | ForEach-Object { $_.Services; $_.UserServices })
            foreach ($n in $names) { Get-CsBlockReason (New-CsChange 'Services' ([pscustomobject]@{ Name = $n }) 'x' $null) $c | Should -BeNullOrEmpty }
            foreach ($t in Get-CsAllItems $c.ScheduledTasks 'Tasks') { Get-CsBlockReason (New-CsChange 'Tasks' ([pscustomobject]@{ Path = $t; Name = '' }) 'x' $null) $c | Should -BeNullOrEmpty }
            foreach ($r in Get-CsCatalogRegistry $c) { $p, $n = $r -split '\|', 2; Get-CsBlockReason (New-CsChange 'Registry' ([pscustomobject]@{ Path = $p; Name = $n }) 'x' $null) $c | Should -BeNullOrEmpty }
            foreach ($a in @(Get-CsAllItems $c.WindowsDebloat 'Appx') + @(Get-CsAllItems $c.WindowsDebloat 'AppxGameBar')) { Test-CsAppProtected $a $c | Should -BeFalse -Because $a }
        }
    }
    It 'no code writes boot settings, mitigations or driver blocklists, or runs something it downloaded' {
        # The samples the guard must stop name such settings on purpose. They are data for its self-test and are never applied.
        $samples = [regex]::Match($code, '(?ms)^\$script:GuardSamples = @\{.*?^\}')
        $samples.Success | Should -BeTrue
        $code = $code.Remove($samples.Index, $samples.Length)
        foreach ($bad in 'bcdedit\W*/(set|deletevalue|debug|import)', 'Set-ProcessMitigation', 'Set-MpPreference\s+-Disable', 'DisableAntiSpyware', 'Invoke-Expression', '\biex\b', 'DownloadString', 'DownloadFile', '-EncodedCommand') {
            [regex]::Match($code, $bad).Value | Should -BeNullOrEmpty
        }
    }
}
