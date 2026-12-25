# State snapshots: what is recorded, what must never be in the file, and the comparison.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    InModuleScope ZazzopCS2 -Parameters @{ Dir = "$TestDrive\user" } { param($Dir) $script:UserDir = $Dir }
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
    It 'saves a real snapshot without personal data, and says which section is missing' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsStateTasks { throw 'no access' }; Mock Get-CsStateFeatures { throw 'needs administrator rights' }
            Mock Get-CsStateApps { param($Section) Add-CsStateValue $Section 'App' 'installed' }
            $json = [IO.File]::ReadAllText((Save-CsStateSnapshot -Name 'real' 6>$null))
            $json | Should -Not -Match 'S-1-5-'
            $json | Should -Not -Match ([regex]::Escape($env:USERPROFILE.Replace('\', '\\')))
            $d = Read-CsStateSnapshot 'real'
            $d.Sections.Tasks | Should -BeNullOrEmpty; $d.Missing.Tasks | Should -Be 'no access'
            $d.Sections.Services.Winmgmt | Should -Match '^(Automatic|Manual|Disabled)'
            $d.Sections.Services.PSObject.Properties['disk'] | Should -BeNullOrEmpty   # a driver, not a service
            @($d.Sections.Registry.PSObject.Properties).Count | Should -Be @(Get-CsCatalogRegistry (Get-CsCatalog) | Sort-Object -Unique).Count
            { Save-CsStateSnapshot -Name 'real' 6>$null } | Should -Throw '*already a snapshot*'
        }
    }
}

Describe 'Comparison' {
    BeforeAll {
        function New-State([hashtable]$Sections) {
            $s = [ordered]@{}
            foreach ($k in $Sections.Keys) { $s[$k] = if ($null -eq $Sections[$k]) { $null } else { [pscustomobject]$Sections[$k] } }
            [pscustomobject]@{ Sections = [pscustomobject]$s }
        }
        function Get-Difference($A, $B) { InModuleScope ZazzopCS2 -Parameters @{ A = $A; B = $B } { param($A, $B) @(Get-CsStateDifference $A $B) } }
    }
    It 'finds changed, new and removed values, and only those' {
        $d = @(Get-Difference (New-State @{ Services = @{ A = 'Manual'; B = 'Automatic'; C = 'Manual' } }) (New-State @{ Services = @{ A = 'Disabled'; B = 'Automatic'; D = 'Manual' } }))
        $d.Count | Should -Be 3
        ($d | Where-Object Key -EQ 'A').After | Should -Be 'Disabled'; ($d | Where-Object Key -EQ 'D').Before | Should -Be 'not there'; ($d | Where-Object Key -EQ 'C').After | Should -Be 'not there'
    }
    It 'does not report a section as removed because it could not be read' {
        $d = @(Get-Difference (New-State @{ Features = @{ X = 'Enabled'; Y = 'Disabled' } }) (New-State @{ Features = $null }))
        $d.Count | Should -Be 1; $d[0].Key | Should -BeNullOrEmpty
    }
    It 'refuses files that are not state snapshots' {
        InModuleScope ZazzopCS2 {
            [void][IO.Directory]::CreateDirectory((Get-CsStateDir)); '{"a":1}' | Set-Content (Get-CsStateFile 'foreign')
            { Read-CsStateSnapshot 'foreign' } | Should -Throw '*Not a state snapshot*'
            { Read-CsStateSnapshot 'missing' } | Should -Throw "*No state snapshot 'missing'*"
            { Read-CsStateSnapshot '..\x' } | Should -Throw '*not a usable name*'
        }
    }
    It 'compares with the PC now when only one name is given' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsState { [pscustomobject]@{ Schema = 1; Tool = $script:ToolName; ToolVersion = '1'; Name = $Name; Created = 'x'; Windows = '1.1'; Sections = [pscustomobject]@{ Startup = [pscustomobject]@{ App = $script:Now } }; Missing = [pscustomobject]@{} } }
            $script:Now = 'on'; [void](Save-CsStateSnapshot -Name 'then' 6>$null)
            $script:Now = 'off'
            (Compare-CsStateSnapshot -Before 'then' 6>&1 | ForEach-Object { "$_" }) -join "`n" | Should -Match 'App: on -> off'
            $script:Now = 'on'
            (Compare-CsStateSnapshot -Before 'then' 6>&1 | ForEach-Object { "$_" }) -join "`n" | Should -Match 'No difference'
        }
    }
}

Describe 'Read-only' {
    It '<_> calls no command that changes Windows' -ForEach 'State.ps1', 'Load.ps1', 'Frames.ps1', 'Report.ps1' {
        $ast = [Management.Automation.Language.Parser]::ParseFile((Join-Path $root "modules\Benchmark\$_"), [ref]$null, [ref]$null)
        $names = $ast.FindAll({ $args[0] -is [Management.Automation.Language.CommandAst] }, $true) | ForEach-Object { $_.GetCommandName() } | Where-Object { $_ -and $_ -notlike '*-Cs*' } | Sort-Object -Unique
        $names | Where-Object { $_ -match '^(Set|New|Remove|Disable|Enable|Clear|Stop|Start|Restart|Move|Copy|Rename|Register|Unregister|Install|Uninstall|Save|Checkpoint)-' -and $_ -notin 'New-Object', 'New-Item', 'Set-Content', 'Start-Sleep' } | Should -BeNullOrEmpty
    }
    It 'is not something Restore reads' {
        Select-String -Path (Join-Path $root 'src\Restore\*.ps1'), (Join-Path $root 'src\Backup\*.ps1') -Pattern 'StateSnapshot|CsState(Dir|File)\b' | Should -BeNullOrEmpty
    }
}
