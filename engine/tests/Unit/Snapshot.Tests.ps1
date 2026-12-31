# State of the configuration: what is recorded, and what must never be in it. The Go tests cover files and comparison.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
}

Describe 'Privacy' {
    It 'hides SIDs, the profile folder, account and computer name' {
        InModuleScope ZazzopCS2 {
            $keep = $env:USERNAME, $env:COMPUTERNAME, $env:USERPROFILE
            try {
                $env:USERNAME = 'Ilker.I'; $env:COMPUTERNAME = 'GAMING-PC'; $env:USERPROFILE = 'C:\Users\Ilker.I'
                Hide-CsPersonal 'OneDrive Task-S-1-5-21-111-222-333-1001' | Should -Be 'OneDrive Task-<SID>'
                Hide-CsPersonal 'c:\users\ilker.i\x.exe on gaming-pc by ILKER.I' | Should -Be '%USERPROFILE%\x.exe on <name> by <name>'
                Hide-CsPersonal 'GAMING-PCX' | Should -Be 'GAMING-PCX'
                $env:USERNAME = 'a'; Hide-CsPersonal 'a task' | Should -Be 'a task'   # too short to be told from text
            } finally { $env:USERNAME, $env:COMPUTERNAME, $env:USERPROFILE = $keep }
        }
    }
    It 'names a public DNS server and hides any other' {
        InModuleScope ZazzopCS2 {
            ConvertTo-CsDnsText '' | Should -Be 'automatic'
            ConvertTo-CsDnsText '1.1.1.1,1.0.0.1' | Should -Be 'Cloudflare'
            ConvertTo-CsDnsText '192.168.1.53 8.8.8.8' | Should -Be 'custom + Google'
        }
    }
    It 'records no address and does not read the hidden driver values (Wi-Fi keys, serial numbers)' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsPhysicalAdapters { [pscustomobject]@{ Name = 'Ethernet'; InterfaceDescription = 'Card'; InterfaceGuid = '{1}' } }
            Mock Get-NetAdapterAdvancedProperty { @(@('*EEE', '0'), @('NetworkAddress', '001122334455'), @('Peer', '00-11-22-33-44-55'), @('Server', '10.1.2.3')) | ForEach-Object { [pscustomobject]@{ RegistryKeyword = $_[0]; RegistryValue = @($_[1]) } } }
            Mock Get-NetAdapterBinding { [pscustomobject]@{ ComponentID = 'ms_server'; Enabled = $true } }
            $s = [ordered]@{}; Get-CsStateAdapters $s
            $s['Card: *EEE'] | Should -Be '0'; $s['Card: NetworkAddress'] | Should -Be 'set'; $s['Card: Peer'] | Should -Be '<address>'; $s['Card: Server'] | Should -Be '<address>'; $s['Card: binding ms_server'] | Should -Be 'on'
            Should -Invoke Get-NetAdapterAdvancedProperty -Times 1 -Exactly -ParameterFilter { -not $AllProperties }
        }
    }
}

Describe 'Collecting' {
    It 'reads power settings from a translated powercfg by GUID and position' {
        InModuleScope ZazzopCS2 {
            $text = @(
                'GUID du mode : 381b4222-f694-41f0-9685-ff5bb260df2e  (Utilisation normale)'
                '  GUID du sous-groupe : 54533251-82be-4824-96c1-47b60b740d00  (Processeur)'
                '    GUID du parametre : 893dee8e-2bef-41e0-89c6-b55d0929964c  (Etat minimal)'
                '      Minimum : 0x00000000', '      Maximum : 0x00000064', '      Increment : 0x00000001', '      Unite : %'
                '    Courant alternatif : 0x00000005', '    Courant continu : 0x0000000a', ''
                '    GUID du parametre : BE337238-0D82-4146-A960-4F3749D470C7  (Boost)'
                '      Index : 000', '      Nom : Desactive'
                '    Courant alternatif : 0x00000002', '    Courant continu : 0xffffffff')
            $r = ConvertFrom-CsPowerCfg $text '54533251-82be-4824-96c1-47b60b740d00'
            $r.Count | Should -Be 2
            $r['893dee8e-2bef-41e0-89c6-b55d0929964c'] | Should -Be '5 10'
            $r['be337238-0d82-4146-a960-4f3749d470c7'] | Should -Be '2 4294967295'
            (ConvertFrom-CsPowerCfg @() 'x').Count | Should -Be 0
        }
    }
    It 'keeps two things with the same name' {
        InModuleScope ZazzopCS2 { $s = [ordered]@{}; Add-CsStateValue $s 'Task-S-1-5-21-1-2' 'on'; Add-CsStateValue $s 'Task-S-1-5-21-3-4' 'off'; $s['Task-<SID>'] | Should -Be 'on'; $s['Task-<SID> (#2)'] | Should -Be 'off' }
    }
    It 'records a running task as enabled, like one that waits' {
        InModuleScope ZazzopCS2 {
            Mock Get-ScheduledTask { 'Ready', 'Running', 'Disabled' | ForEach-Object { [pscustomobject]@{ TaskPath = '\'; TaskName = $_; State = $_ } } }
            $s = [ordered]@{}; Get-CsStateTasks $s
            $s['\Ready'] | Should -Be 'enabled'; $s['\Running'] | Should -Be 'enabled'; $s['\Disabled'] | Should -Be 'disabled'
        }
    }
    It 'reads this PC without personal data, and says which section is missing' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsStateTasks { throw 'no access' }; Mock Get-CsStateFeatures { throw 'needs administrator rights' }
            Mock Get-CsStateApps { param($Section) Add-CsStateValue $Section 'App' 'installed' }
            $json = Get-CsState | ConvertTo-Json -Depth 5
            $json | Should -Not -Match 'S-1-5-'
            $json | Should -Not -Match ([regex]::Escape($env:USERPROFILE.Replace('\', '\\')))
            $d = $json | ConvertFrom-Json
            $d.Sections.Tasks | Should -BeNullOrEmpty; $d.Missing.Tasks | Should -Be 'no access'
            $d.Sections.Services.Winmgmt | Should -Match '^(Automatic|Manual|Disabled)'
            $d.Sections.Services.PSObject.Properties['disk'] | Should -BeNullOrEmpty   # a driver, not a service
            @($d.Sections.Registry.PSObject.Properties).Count | Should -Be @(Get-CsCatalogRegistry (Get-CsCatalog) | Sort-Object -Unique).Count
        }
    }
}

Describe 'Read-only' {
    It '<_> calls no command that changes Windows' -ForEach 'State.ps1', 'PcChecks.ps1' {
        $ast = [Management.Automation.Language.Parser]::ParseFile((Join-Path $root "src\Audit\$_"), [ref]$null, [ref]$null)
        $names = $ast.FindAll({ $args[0] -is [Management.Automation.Language.CommandAst] }, $true) | ForEach-Object { $_.GetCommandName() } | Where-Object { $_ -and $_ -notlike '*-Cs*' } | Sort-Object -Unique
        $names | Where-Object { $_ -match '^(Set|New|Remove|Disable|Enable|Clear|Stop|Start|Restart|Move|Copy|Rename|Register|Unregister|Install|Uninstall|Save|Checkpoint)-' -and $_ -ne 'New-Object' } | Should -BeNullOrEmpty
    }
}
