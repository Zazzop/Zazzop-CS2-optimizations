# Audit report tests. Run: Invoke-Pester .\tests
# Audit must stay read-only, work without admin rights and never put raw system text into the HTML.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $fixtures = Join-Path $root 'tests\fixtures'
    $backupBefore = Test-Path "$env:ProgramData\Zazzop-CS2"
    $data = Get-CsAuditData   # the only full collection: reading Plug and Play devices can take 20 s or more
    function Get-Output([scriptblock]$Run) { (& $Run 6>&1 | ForEach-Object { "$_" }) -join "`n" }
}

Describe 'Audit data' {
    It 'has every section' {
        foreach ($n in 'Tool', 'ToolVersion', 'SchemaVersion', 'Created', 'Elevated', 'OtherUser', 'System', 'Hardware', 'Gpus', 'GpuAdvice', 'Power', 'Displays', 'Startup', 'Network', 'Settings', 'Faceit', 'Verdict') {
            $data.PSObject.Properties.Name | Should -Contain $n
        }
        $data.System.Processes | Should -BeGreaterThan 0
        $data.System.TopProcesses.Count | Should -BeGreaterThan 0
        @($data.Hardware.PSObject.Properties).Count | Should -Be 8
        $data.Faceit.Count | Should -BeGreaterThan 3
    }
    It 'uses only the four known states' {
        foreach ($c in @($data.Faceit) + $data.Settings) { $c.Status | Should -BeIn 'ok', 'warn', 'fail', 'skip' }
    }
    It 'does not claim a pass without administrator rights' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsAdmin { $false }
            Mock Test-CsHardware { $false }; Mock Get-CsAuditGpus { }
            $d = Get-CsAuditData
            $d.Verdict | Should -Not -Be 'pass'
            @($d.Faceit | Where-Object Check -eq 'TPM ready').Status | Should -Be 'skip'
        }
    }
    It 'fails the verdict when a FACEIT check fails' {
        InModuleScope ZazzopCS2 {
            Mock Test-CsHardware { $false }; Mock Get-CsAuditGpus { }
            Mock Get-CsFaceitChecks { New-CsCheck 'Secure Boot' 'fail' 'off' }
            (Get-CsAuditData).Verdict | Should -Be 'fail'
        }
    }
    It 'contains no computer or user name field' {
        $json = $data | ConvertTo-Json -Depth 8
        $json | Should -Not -Match '"(Computer|ComputerName|User|UserName|MacAddress|SerialNumber)"'
    }
}

Describe 'Checks' {
    It 'Windows support: build <Build> <Edition> on <Today> is <Expected>' -ForEach @(
        @{ Build = 26100; Edition = 'Professional'; Today = '2026-10-13'; Expected = 'ok' }
        @{ Build = 26100; Edition = 'Professional'; Today = '2026-10-14'; Expected = 'fail' }
        @{ Build = 26100; Edition = 'CoreSingleLanguage'; Today = '2026-12-24'; Expected = 'fail' }
        @{ Build = 26100; Edition = 'Enterprise'; Today = '2026-12-24'; Expected = 'ok' }
        @{ Build = 26100; Edition = 'IoTEnterpriseS'; Today = '2026-12-24'; Expected = 'ok' }
        @{ Build = 26100; Edition = 'ServerDatacenter'; Today = '2026-12-24'; Expected = 'skip' }
        @{ Build = 19044; Edition = 'Professional'; Today = '2026-12-24'; Expected = 'fail' }
        @{ Build = 19045; Edition = 'Core'; Today = '2026-12-24'; Expected = 'warn' }
        @{ Build = 22631; Edition = 'Core'; Today = '2026-12-24'; Expected = 'fail' }
        @{ Build = 26200; Edition = 'Core'; Today = '2026-12-24'; Expected = 'ok' }
        @{ Build = 26300; Edition = 'Professional'; Today = '2026-12-24'; Expected = 'ok' }
        @{ Build = 28000; Edition = 'Core'; Today = '2026-12-24'; Expected = 'ok' }
        @{ Build = 99999; Edition = 'Core'; Today = '2026-12-24'; Expected = 'skip' }
    ) {
        InModuleScope ZazzopCS2 -Parameters $_ {
            (Get-CsWindowsSupport (Get-CsCatalog) $Build $Edition ([datetime]$Today)).Status | Should -Be $Expected
        }
    }
    It 'profile support dates are valid and Enterprise lasts longer' {
        InModuleScope ZazzopCS2 {
            foreach ($r in (Get-CsCatalog).FACEIT.WindowsSupport) {
                $r.HomePro | Should -Match '^\d{4}-\d\d-\d\d$'
                [datetime]$r.Enterprise | Should -BeGreaterThan ([datetime]$r.HomePro)
            }
        }
    }
    It 'refresh rate: <Hz> of <Max> Hz is <Expected>' -ForEach @(
        @{ Hz = 60; Max = 240; Expected = 'warn' }
        @{ Hz = 240; Max = 240; Expected = 'ok' }
        @{ Hz = 59; Max = 60; Expected = 'ok' }
        @{ Hz = 0; Max = 0; Expected = 'skip' }
    ) {
        InModuleScope ZazzopCS2 -Parameters $_ {
            $d = [pscustomobject]@{ Display = 1; Width = 1920; Height = 1080; RefreshHz = $Hz; MaxRefreshHz = $Max }
            (@(Get-CsSettingChecks @($d)) | Where-Object Check -like 'Display*').Status | Should -Be $Expected
        }
    }
    It 'dates do not follow the regional calendar' {
        InModuleScope ZazzopCS2 {
            $old = [Threading.Thread]::CurrentThread.CurrentCulture
            try {
                [Threading.Thread]::CurrentThread.CurrentCulture = 'th-TH'
                Format-CsDate ([datetime]::new(2026, 12, 24)) | Should -Be '2026-12-24'
            } finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
        }
    }
}

Describe 'Exports' {
    It 'HTML encodes every system-supplied text' {
        $evil = '<script>alert(1)</script>'
        $d = $data | ConvertTo-Json -Depth 8 | ConvertFrom-Json
        $d.System.TopProcesses[0].Name = $evil
        $d.Gpus = @([pscustomobject]@{ Name = $evil; Vendor = $evil; DriverVersion = $evil; DriverDate = $evil })
        $d.Network = @([pscustomobject]@{ Name = $evil; Description = $evil; Status = $evil; LinkSpeed = $evil; Settings = @([pscustomobject]@{ Keyword = $evil; Name = $evil; Value = $evil }) })
        $d.Faceit = @([pscustomobject]@{ Check = $evil; Status = $evil; Detail = $evil })
        $d.Startup = [pscustomobject]@{ Apps = @($evil); StoreApps = @($evil) }
        $d.Created = $evil; $d.ToolVersion = $evil; $d.Verdict = $evil
        $html = [IO.File]::ReadAllText((Export-CsAuditHtml $d (Join-Path $TestDrive 'evil.html')))
        $html | Should -Match '^<!DOCTYPE html>'
        $html.TrimEnd() | Should -Match '</html>$'
        $html | Should -Not -Match '<script'
        $html | Should -Match '&lt;script&gt;'
    }
    It 'HTML loads nothing from outside the file' {
        $html = [IO.File]::ReadAllText((Export-CsAuditHtml $data (Join-Path $TestDrive 'plain.html')))
        $html | Should -Not -Match 'src=|href=|url\(|@import'
    }
    It 'JSON survives a round trip' {
        $f = Export-CsAuditJson $data (Join-Path $TestDrive 'new folder\a.json')
        $back = InModuleScope ZazzopCS2 -Parameters @{ F = $f } { Import-CsAuditJson $F }
        $back.System.Processes | Should -Be $data.System.Processes
        @($back.Faceit).Count | Should -Be $data.Faceit.Count
        $back.SchemaVersion | Should -Be 1
    }
    It 'saves both files where asked' {
        Mock Get-CsAuditData { $data } -ModuleName ZazzopCS2
        Mock Show-CsAuditPrivate { } -ModuleName ZazzopCS2
        Get-CsAudit -Html -Json -OutputFolder (Join-Path $TestDrive 'out') 6>$null
        @(Get-ChildItem (Join-Path $TestDrive 'out') -Filter 'Zazzop-CS2-audit-*').Extension | Sort-Object | Should -Be '.html', '.json'
    }
    It 'refuses the backup folder' {
        { Get-CsAudit -Html -OutputFolder "$env:ProgramData\Zazzop-CS2" } | Should -Throw '*backups only*'
        { Export-CsAuditJson $data "$env:ProgramData\x\..\ZAZZOP-cs2\sub\a.json" } | Should -Throw '*backups only*'
    }
}

Describe 'Audit.ps1' {
    BeforeAll { $audit = Join-Path $root 'scripts\Audit.ps1' }
    It 'asks for a report file' {
        $f = @{ Before = Join-Path $fixtures 'audit-before.json'; After = Join-Path $fixtures 'audit-after.json' }
        Get-Output { & $audit -Compare $f.Before -With $f.After } | Should -Match 'Processes\s+150\s+60\s+-90'
        { & $audit -Compare 'before,after' } | Should -Throw '*Give a report file*'
        { & $audit -Compare 'before' } | Should -Throw '*cs2opt benchmark*'
        { & $audit -Compare $f.Before, $f.After } | Should -Throw '*-With*'
    }
}

Describe 'Compare' {
    It 'shows differences between two reports' {
        $out = Get-Output { Get-CsAudit -Compare (Join-Path $fixtures 'audit-before.json') -With (Join-Path $fixtures 'audit-after.json') }
        $out | Should -Match 'Processes\s+150\s+60\s+-90'
        $out | Should -Match 'Game Mode: warn -> ok'
        $out | Should -Match 'Secure Boot: not listed -> ok'
        $out | Should -Match 'Secure Boot, TPM, bcdedit: skip -> not listed'
        $out | Should -Match 'Only one report was made as administrator'
        $out | Should -Match "'after' report was made less than 5 minutes"
        $out | Should -Not -Match 'VBS:'
    }
    It 'rejects files that are not audit reports' {
        $f = Join-Path $TestDrive 'other.json'; '{"a":1}' | Set-Content $f
        { Get-CsAudit -Compare $f } | Should -Throw '*Not a Zazzop CS2 Optimizations audit report*'
        'not json' | Set-Content $f
        { Get-CsAudit -Compare $f } | Should -Throw '*Not a Zazzop CS2 Optimizations audit report*'
        { Get-CsAudit -Compare (Join-Path $TestDrive 'missing.json') } | Should -Throw '*not found*'
    }
}

Describe 'Defender exclusions as administrator' {
    It 'works with <Name>' -ForEach @(
        @{ Name = 'none'; Paths = $null; Text = '' }
        @{ Name = 'one'; Paths = 'C:\Games'; Text = 'skips 1 folder(s): C:\Games' }
        @{ Name = 'two'; Paths = @('C:\A', 'C:\B'); Text = 'skips 2 folder(s): C:\A, C:\B' }
    ) {
        Mock -ModuleName ZazzopCS2 Test-CsAdmin { $true }
        Mock -ModuleName ZazzopCS2 Get-CsUserMismatch { $null }
        InModuleScope ZazzopCS2 -Parameters @{ Paths = $Paths; Text = $Text } {
            Mock Get-MpPreference { [pscustomobject]@{ ExclusionPath = $Paths } }
            $out = (Show-CsAuditPrivate 6>&1 | ForEach-Object { "$_" }) -join "`n"
            if ($Text) { $out | Should -BeLike "*$Text*" } else { $out | Should -BeNullOrEmpty }
        }
    }
}

Describe 'Read-only' {
    It 'calls no command that changes the system' {
        $asts = @('src\Audit\Audit.ps1', 'modules\FACEIT\FACEIT.ps1', 'src\Validation\Health.ps1' | ForEach-Object { [Management.Automation.Language.Parser]::ParseFile((Join-Path $root $_), [ref]$null, [ref]$null) })
        $text = @($asts | ForEach-Object { $_.Extent.Text }) -join "`n"
        $names = $asts | ForEach-Object { $_.FindAll({ $args[0] -is [Management.Automation.Language.CommandAst] }, $true) } | ForEach-Object { $_.GetCommandName() } | Where-Object { $_ } | Sort-Object -Unique
        $own = @($asts | ForEach-Object { $_.FindAll({ $args[0] -is [Management.Automation.Language.FunctionDefinitionAst] }, $true).Name })
        $names | Where-Object { $own -notcontains $_ } | Where-Object { $_ -match '^(Set|New|Remove|Disable|Enable|Clear|Stop|Start|Restart|Add|Out|Move|Copy|Rename|Invoke|Register|Unregister|Install|Uninstall|Save|Initialize)-' -and $_ -notin 'New-Object', 'Add-Type', 'Add-Member', 'Invoke-CsNative' } | Should -BeNullOrEmpty
        # The report file is written in one place only.
        ([regex]::Matches($text, '\[(System\.)?IO\.(File|Directory)\]::(Write|Append|Create|Delete|Move|Copy)\w*')).Count | Should -Be 2
        # The one program it starts is bcdedit, and only to read.
        ([regex]::Matches($text, "Invoke-CsNative '(\w+)'") | ForEach-Object { $_.Groups[1].Value }) | Should -Be 'bcdedit'
        ([regex]::Matches($text, "(?<=Invoke-CsNative )'bcdedit'\W*/(\w+)") | ForEach-Object { $_.Groups[1].Value } | Sort-Object -Unique) | Should -Be 'enum'
    }
    It 'leaves the backup folder as it was' {
        # $backupBefore was taken before BeforeAll collected the real report.
        Test-Path "$env:ProgramData\Zazzop-CS2" | Should -Be $backupBefore
    }
}

Describe 'Checks that cs2opt.exe leaves to the engine' {
    It 'finds background recording unless captures are off altogether' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { if ($Name -eq 'HistoricalCaptureEnabled') { 1 } }
            (Get-CsCaptureCheck).Status | Should -Be 'warn'
            Mock Get-CsRegValue { if ($Name -eq 'HistoricalCaptureEnabled') { 1 } elseif ($Name -eq 'AppCaptureEnabled') { 0 } }
            (Get-CsCaptureCheck).Status | Should -Be 'ok'
        }
    }
    It 'warns when the headset runs in call quality' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsAudioDevice { [pscustomobject]@{ SampleRate = 16000; Bits = 16; Channels = 1; EnhancementsOff = $true } }
            @(Get-CsAudioCheck | ForEach-Object Status) | Should -Be @('warn', 'ok')
            Mock Get-CsAudioDevice { }
            (Get-CsAudioCheck).Status | Should -Be 'skip'
        }
    }
    It 'tells message-signaled and shared line-based interrupts apart' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsDevices { 'GPU', 'NIC', 'SMB' | ForEach-Object { [pscustomobject]@{ InstanceId = "PCI\$_"; FriendlyName = "My $_"; Class = @{ GPU = 'Display'; NIC = 'Net'; SMB = 'System' }[$_] } } }
            Mock Get-CimInstance {
                foreach ($r in @('GPU', 4294967270), @('GPU', 4294967271), @('NIC', 16), @('SMB', 16)) {
                    [pscustomobject]@{ Antecedent = [pscustomobject]@{ CimClass = [pscustomobject]@{ CimClassName = 'Win32_IRQResource' }; IRQNumber = [uint32]$r[1] }; Dependent = [pscustomobject]@{ DeviceID = "PCI\$($r[0])" } }
                }
            }
            $d = @(Get-CsInterruptDevices)
            ($d | Where-Object Name -EQ 'My GPU').Mode | Should -Be 'MSI'
            ($d | Where-Object Name -EQ 'My GPU').Count | Should -Be 2
            ($d | Where-Object Name -EQ 'My GPU').SharedWith | Should -Be 0
            ($d | Where-Object Name -EQ 'My NIC').Mode | Should -Be 'Line'
            ($d | Where-Object Name -EQ 'My NIC').SharedWith | Should -Be 1
        }
    }
    It 'judges the interrupts of graphics cards and network adapters only' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsInterruptDevices {
                foreach ($d in @('GPU', 'Display', 'MSI', 0), @('NIC', 'Net', 'Line', 1), @('SMB', 'System', 'Line', 1)) { [pscustomobject]@{ InstanceId = $d[0]; Name = $d[0]; Class = $d[1]; Mode = $d[2]; Count = 1; SharedWith = $d[3] } }
            }
            Mock Get-CsMsiRequest { 0 }
            $r = @(Get-CsInterruptChecks)
            $r.Status | Should -Be @('ok', 'warn')
            $r[1].Detail | Should -Match 'shared with 1 other.*has MSI turned off'
            Mock Get-CsInterruptDevices { throw 'no answer' }
            (Get-CsInterruptChecks).Status | Should -Be 'skip'
        }
    }
    It 'warns about processor idle states that somebody turned off' {
        InModuleScope ZazzopCS2 {
            (Get-CsPowerCheck ([pscustomobject]@{ Values = @([pscustomobject]@{ Setting = 'IDLEDISABLE'; PluggedIn = 1 }) })).Status | Should -Be 'warn'
            (Get-CsPowerCheck ([pscustomobject]@{ Values = @([pscustomobject]@{ Setting = 'IDLEDISABLE'; PluggedIn = 0 }) })).Status | Should -Be 'ok'
            (Get-CsPowerCheck $null).Status | Should -Be 'skip'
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
    It 'has advice with a level and a source for AMD and Intel, and none for NVIDIA' {
        InModuleScope ZazzopCS2 {
            $c = Get-CsCatalog
            $all = @(Get-CsGpuAdvice $c @([pscustomobject]@{ Vendor = 'AMD' }, [pscustomobject]@{ Vendor = 'Intel' }, [pscustomobject]@{ Vendor = 'AMD' }))
            $all.Count | Should -Be (@($c.GPU.Advice.AMD).Count + @($c.GPU.Advice.Intel).Count)
            foreach ($x in $all) { $x.Level | Should -BeIn 'Recommended', 'Optional', 'Experimental'; $x.Source | Should -Match '^https://'; $x.Text | Should -Not -BeNullOrEmpty }
            Get-CsGpuAdvice $c @([pscustomobject]@{ Vendor = 'NVIDIA' }) | Should -BeNullOrEmpty
        }
    }
}
