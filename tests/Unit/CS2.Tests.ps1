# CS2: Steam files, launch options, checks, config backup, template. A made-up Steam folder on Pester's TestDrive;
# the registry, processes and the real Steam are mocked.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $cfg = Get-CsCatalog

    # Two accounts, two libraries (one on a drive that is not there), CS2 in the first.
    function New-TestSteam([string]$Dir, [string]$Launch = '-high +fps_max 400') {
        $steam = Join-Path $Dir 'Steam'
        $game = Join-Path $steam 'steamapps\common\Counter-Strike Global Offensive\game'
        foreach ($d in "$game\bin\win64", "$game\csgo\cfg", "$steam\userdata\111\730\local\cfg", "$steam\userdata\111\config", "$steam\userdata\222\730\local\cfg", "$steam\userdata\222\config", "$steam\userdata\0", "$steam\userdata\ac") { New-Item -ItemType Directory -Force $d | Out-Null }
        [IO.File]::WriteAllText("$game\bin\win64\cs2.exe", '')
        [IO.File]::WriteAllText("$game\csgo\cfg\autoexec.cfg", 'bind x y')
        [IO.File]::WriteAllText("$game\csgo\cfg\gamemode_competitive.cfg", 'valve')
        [IO.File]::WriteAllText("$steam\steamapps\libraryfolders.vdf", "`"libraryfolders`"`n{`n`"0`"`n{`n`"path`"`t`"$($steam.Replace('\', '\\'))`"`n`"apps`"`n{`n`"730`"`t`"1`"`n}`n}`n`"1`"`n{`n`"path`"`t`"Q:\\Gone\\SteamLibrary`"`n}`n}")
        [IO.File]::WriteAllText("$steam\steamapps\appmanifest_730.acf", "`"AppState`"`n{`n`"appid`"`t`"730`"`n`"StateFlags`"`t`"4`"`n`"buildid`"`t`"123`"`n`"LastOwner`"`t`"76561190000000000`"`n}")
        foreach ($id in '111', '222') {
            [IO.File]::WriteAllText("$steam\userdata\$id\730\local\cfg\cs2_user_keys_0_slot0.vcfg", "keys of $id")
            [IO.File]::WriteAllText("$steam\userdata\$id\730\local\cfg\cs2_machine_convars.vcfg", '"config" { "convars" { "FPS_MAX" "300" } }')
            [IO.File]::WriteAllText("$steam\userdata\$id\config\localconfig.vdf", "`"UserLocalConfigStore`" { `"friends`" { `"PersonaName`" `"SecretName$id`" } `"Software`" { `"Valve`" { `"Steam`" { `"Apps`" { `"730`" { `"LaunchOptions`" `"$Launch`" } } } } } }")
        }
        [IO.File]::WriteAllText("$steam\userdata\111\730\local\cfg\cs2_video.txt", '"video.cfg" { "Version" "15" "setting.fullscreen" "1" "setting.coop_fullscreen" "0" "setting.nowindowborder" "1" "setting.defaultres" "1280" "setting.defaultresheight" "960" "setting.refreshrate_numerator" "239760" "setting.refreshrate_denominator" "1000" "setting.mat_vsync" "0" "setting.r_low_latency" "2" }')
        (Get-Item "$steam\userdata\222\config\localconfig.vdf").LastWriteTimeUtc = (Get-Date).AddDays(-9)
        InModuleScope ZazzopCS2 -Parameters @{ Steam = $steam; Dir = $Dir } {
            param($Steam, $Dir)
            $script:TestSteam = $Steam
            $script:TestActive = 0
            $script:UserDir = Join-Path $Dir 'user'
            Mock Get-CsSteamPath { $script:TestSteam }
            Mock Get-CsRegValue { if ($Name -eq 'ActiveUser') { $script:TestActive } }
            Mock Get-Process { }
            Mock Write-Host { }
        }
        $steam
    }
}

Describe 'Reading Valve text files' {
    It 'reads nested blocks, escapes and any case of a key' {
        InModuleScope ZazzopCS2 {
            $t = ConvertFrom-CsVdf "`"Root`"`r`n{`r`n`t`"Path`"`t`t`"D:\\Steam\\Games`"`r`n`t`"Say`"`t`"a \`"b\`" {c}`"`r`n`t`"In`" { `"Empty`" `"`" }`r`n}"
            Get-CsVdfValue $t 'ROOT', 'path' | Should -BeExactly 'D:\Steam\Games'
            Get-CsVdfValue $t 'root', 'say' | Should -BeExactly 'a "b" {c}'
            Get-CsVdfValue $t 'root', 'in', 'empty' | Should -BeExactly ''
            Get-CsVdfValue $t 'root', 'path', 'deeper' | Should -BeNullOrEmpty
        }
    }
    It 'survives <Case>' -ForEach @(
        @{ Case = 'a cut off file'; Text = '"a" { "b" "1" "c" { "d" "2"' }
        @{ Case = 'extra braces'; Text = '} } "a" { "b" "1" "c" { "d" "2" } } }' }
        @{ Case = 'comments and conditions'; Text = "// note `"x`" {`n`"a`" { `"b`" `"1`" [`$WIN32] // end }`n `"c`" { `"d`" `"2`" } }" }
        @{ Case = 'words without quotes'; Text = 'a { b 1 c { d 2 } }' }
        @{ Case = 'a lone quote at the end'; Text = '"a" { "b" "1" "c" { "d" "2" } } "' }
        @{ Case = 'two blocks with one name'; Text = '"a" { "b" "1" } "A" { "b" "9" "c" { "d" "2" } }' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ T = $Text } {
            param($T)
            $t = ConvertFrom-CsVdf $T
            Get-CsVdfValue $t 'a', 'b' | Should -Be '1'
            Get-CsVdfValue $t 'a', 'c', 'd' | Should -Be '2'
        }
    }
    It 'returns an empty table for <Case>' -ForEach @(@{ Case = 'nothing'; Text = $null }, @{ Case = 'garbage'; Text = '}}}{"' }) {
        InModuleScope ZazzopCS2 -Parameters @{ T = $Text } { param($T) Get-CsVdfValue (ConvertFrom-CsVdf $T) 'a' | Should -BeNullOrEmpty }
    }
    It 'finds keys on a Turkish Windows too' {
        InModuleScope ZazzopCS2 {
            $old = [Threading.Thread]::CurrentThread.CurrentCulture
            try {
                [Threading.Thread]::CurrentThread.CurrentCulture = 'tr-TR'
                Get-CsVdfValue (ConvertFrom-CsVdf '"INSTALLDIR" "x"') 'installdir' | Should -Be 'x'
            } finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
        }
    }
    It 'reads libraries of old and new Steam versions' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsSteamPath { 'C:\Steam' }
            Mock Read-CsVdf { ConvertFrom-CsVdf '"LibraryFolders" { "TimeNextStatsReport" "1" "1" "D:\\Games" "2" { "path" "c:/steam/" } }' }
            @(Get-CsSteamLibraries) | Should -Be @('C:\Steam', 'D:\Games')
            Mock Get-CsSteamPath { }
            @(Get-CsSteamLibraries).Count | Should -Be 0
        }
    }
}

Describe 'What is installed' {
    It 'finds the game, its state, the disconnected library and the account used last' {
        $steam = New-TestSteam "$TestDrive\a"
        $i = InModuleScope ZazzopCS2 { Get-CsCs2Info }
        $i.InstallState | Should -Be 'installed'
        $i.BuildId | Should -Be '123'
        $i.HasAutoexec | Should -BeTrue
        @($i.Libraries | ForEach-Object Connected) | Should -Be @($true, $false)
        @($i.Accounts).Count | Should -Be 2
        $i.Accounts[0].Video.DisplayMode | Should -Be 'fullscreen'
        $i.Accounts[0].Video.RefreshHz | Should -Be 240
        $i.Accounts[0].FpsMax | Should -Be '300'
        InModuleScope ZazzopCS2 { Get-CsCs2Exe } | Should -Be "$steam\steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe"
    }
    It 'puts the signed-in account first, also with a number above 2147483647' {
        New-TestSteam "$TestDrive\b" | Out-Null
        InModuleScope ZazzopCS2 {
            $script:TestActive = 222
            (Get-CsSteamAccounts)[0].Id | Should -Be '222'
            Rename-Item (Join-Path $script:TestSteam 'userdata\222') '4294967295'
            $script:TestActive = -1
            (Get-CsSteamAccounts)[0].Id | Should -Be '4294967295'
        }
    }
    It 'names no account, no ID and no secret of the launch options' {
        New-TestSteam "$TestDrive\c" '-novid +password hunter2 +connect 1.2.3.4:27015 -steamid 76561198000000001x +fps_max 400' | Out-Null
        $text = InModuleScope ZazzopCS2 { Mock Get-CsAudioDevice { }; $i = Get-CsCs2Info; @{ I = $i; C = @(Get-CsCs2Checks $i) } | ConvertTo-Json -Depth 8 }
        foreach ($secret in 'SecretName', '"111"', 'userdata', '7656119', 'hunter2', '1\.2\.3\.4') { $text | Should -Not -Match $secret }
        $text | Should -Match '400'
    }
    It 'says "<Expected>" for StateFlags <Flags>' -ForEach @(
        @{ Flags = '4'; Expected = 'installed' }
        @{ Flags = '6'; Expected = 'installed, an update*' }
        @{ Flags = '1026'; Expected = 'not completely*' }
        @{ Flags = $null; Expected = 'unknown' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ F = $Flags; E = $Expected } { param($F, $E) ConvertTo-CsInstallState $F | Should -BeLike $E }
    }
    It 'reads the display mode: <Expected>' -ForEach @(
        @{ Text = '"v" { "setting.fullscreen" "1" "setting.coop_fullscreen" "0" }'; Expected = 'fullscreen' }
        @{ Text = '"v" { "setting.fullscreen" "0" "setting.nowindowborder" "1" }'; Expected = 'fullscreen windowed' }
        @{ Text = '"v" { "setting.fullscreen" "0" "setting.nowindowborder" "0" }'; Expected = 'windowed' }
        @{ Text = '"v" { "Version" "15" }'; Expected = 'unknown' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ T = $Text; E = $Expected } { param($T, $E) (ConvertFrom-CsVideoConfig $T).DisplayMode | Should -Be $E }
    }
    It 'works without Steam' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { }
            Mock Get-CsAudioDevice { }
            Mock Write-Host { }
            (Get-CsCs2Info).SteamFound | Should -BeFalse
            { Show-CsCs2Report } | Should -Not -Throw
            { Show-CsLaunchOptions } | Should -Not -Throw
        }
    }
}

Describe 'Launch options' {
    It 'splits names and values' {
        InModuleScope ZazzopCS2 {
            $o = @(Split-CsLaunchOptions '-HIGH +fps_max 400 +cl_interp -1 -w 1280 "+exec" autoexec.cfg')
            @($o.Name) | Should -Be @('-high', '+fps_max', '+cl_interp', '-w', '+exec')
            @($o.Value) | Should -Be @('', '400', '-1', '1280', 'autoexec.cfg')
            @(Split-CsLaunchOptions '').Count | Should -Be 0
        }
    }
    It 'judges known options and does not judge unknown ones' {
        InModuleScope ZazzopCS2 {
            $r = @(Get-CsLaunchOptionChecks (Get-CsCatalog) @(Split-CsLaunchOptions '-high -tickrate 128 -nojoy -console -mystery'))
            @($r.Status) | Should -Be @('warn', 'warn', 'skip', 'ok', 'skip')
        }
    }
    It 'suggests a line without the bad ones and keeps the rest in order' {
        InModuleScope ZazzopCS2 {
            Get-CsCleanLaunchOptions (Get-CsCatalog) @(Split-CsLaunchOptions '-high -console -tickrate 128 -mystery +fps_max 0') | Should -Be '-console -mystery +fps_max 0'
            Get-CsCleanLaunchOptions (Get-CsCatalog) @(Split-CsLaunchOptions '-high') | Should -Be ''
        }
    }
    It 'never recommends a harmful or obsolete option anywhere in the data' {
        @($cfg.CS2.LaunchOptions | Group-Object { $_.Name } | Where-Object Count -gt 1) | Should -BeNullOrEmpty
        foreach ($o in $cfg.CS2.LaunchOptions) {
            $o.Status | Should -BeIn @('harmful', 'obsolete', 'unproven', 'fine')
            $o.Name | Should -MatchExactly '^[+-][a-z0-9_]+$'
            $o.Why | Should -Not -BeNullOrEmpty
        }
    }
}

Describe 'Checks' {
    It 'reports programs with an overlay once' {
        InModuleScope ZazzopCS2 {
            Mock Get-Process { foreach ($n in 'Discord', 'Discord', 'GameOverlayUI', 'gameoverlayui64', 'explorer') { [pscustomobject]@{ Name = $n } } }
            @(Get-CsOverlayChecks (Get-CsCatalog) | ForEach-Object Check) | Should -Be @('Steam overlay', 'Discord')
            Mock Get-Process { }
            (Get-CsOverlayChecks (Get-CsCatalog)).Status | Should -Be 'ok'
        }
    }
    It 'finds background recording unless captures are off altogether' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsRegValue { if ($Name -eq 'HistoricalCaptureEnabled') { 1 } }
            (Get-CsCaptureCheck).Status | Should -Be 'warn'
            Mock Get-CsRegValue { if ($Name -eq 'HistoricalCaptureEnabled') { 1 } elseif ($Name -eq 'AppCaptureEnabled') { 0 } }
            (Get-CsCaptureCheck).Status | Should -Be 'ok'
        }
    }
    It 'warns about windowed mode, a low refresh rate and Reflex off' {
        InModuleScope ZazzopCS2 {
            $video = [pscustomobject]@{ DisplayMode = 'fullscreen'; RefreshHz = 60; VSync = $false; LowLatency = 0 }
            $screen = [pscustomobject]@{ MaxRefreshHz = 240 }
            @(Get-CsCs2VideoChecks ([pscustomobject]@{ Video = $video }) $screen | Where-Object Status -eq 'warn').Count | Should -Be 2
            $video.DisplayMode = 'windowed'; $video.LowLatency = 1
            @(Get-CsCs2VideoChecks ([pscustomobject]@{ Video = $video }) $screen | Where-Object Status -eq 'warn' | ForEach-Object Check) | Should -Be @('Display mode')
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
}

Describe 'Config backup' {
    It 'copies only the config files of the user, for every account' {
        New-TestSteam "$TestDrive\d" | Out-Null
        InModuleScope ZazzopCS2 {
            $name = Backup-CsCs2Config
            $dir = Join-Path $script:UserDir "cs2-config\$name"
            @(Get-ChildItem $dir -Recurse -File | ForEach-Object { "$($_.Directory.Name)\$($_.Name)" } | Sort-Object) | Should -Be @(
                'account-111\cs2_machine_convars.vcfg', 'account-111\cs2_user_keys_0_slot0.vcfg', 'account-111\cs2_video.txt'
                'account-222\cs2_machine_convars.vcfg', 'account-222\cs2_user_keys_0_slot0.vcfg', 'game\autoexec.cfg')
        }
    }
    It 'copies and restores subfolders, but nothing through a link' {
        $steam = New-TestSteam "$TestDrive\sub"
        $cfg = "$steam\steamapps\common\Counter-Strike Global Offensive\game\csgo\cfg"
        $away = "$TestDrive\sub-away"
        New-Item -ItemType Directory -Force "$cfg\practice\nades", $away | Out-Null
        [IO.File]::WriteAllText("$cfg\practice\nades\smoke.cfg", 'old'); [IO.File]::WriteAllText("$away\outside.cfg", 'x')
        New-Item -ItemType Junction -Path "$cfg\linked" -Target $away | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ Cfg = $cfg; Away = $away } {
            param($Cfg, $Away)
            $name = Backup-CsCs2Config
            $dir = Join-Path $script:UserDir "cs2-config\$name\game"
            [IO.File]::Exists("$dir\practice\nades\smoke.cfg") | Should -BeTrue
            [IO.Directory]::Exists("$dir\linked") | Should -BeFalse
            [IO.Directory]::Delete("$Cfg\practice", $true)
            Restore-CsCs2Config $name
            [IO.File]::ReadAllText("$Cfg\practice\nades\smoke.cfg") | Should -Be 'old'
            # The folder became a link after the backup: nothing is written to where it leads.
            [IO.Directory]::Delete("$Cfg\practice", $true); New-Item -ItemType Junction -Path "$Cfg\practice" -Target $Away | Out-Null
            Restore-CsCs2Config $name
            [IO.Directory]::Exists("$Away\nades") | Should -BeFalse
        }
    }
    It 'never reuses a folder, also in the same second, and lists them' {
        New-TestSteam "$TestDrive\e" | Out-Null
        InModuleScope ZazzopCS2 {
            Mock Get-Date { '20260102-030405' } -ParameterFilter { $Format -eq 'yyyyMMdd-HHmmss' }
            Backup-CsCs2Config | Should -Be '20260102-030405'
            Backup-CsCs2Config | Should -Be '20260102-030405-2'
            $l = @(Get-CsCs2ConfigBackups)
            $l.Count | Should -Be 2
            $l[0].Files | Should -Be 6
            $l[0].Created.Year | Should -Be 2026
        }
    }
    It 'leaves no half backup behind' {
        $steam = New-TestSteam "$TestDrive\f"
        $lock = [IO.File]::Open("$steam\userdata\222\730\local\cfg\cs2_user_keys_0_slot0.vcfg", 'Open', 'Read', 'None')
        try {
            InModuleScope ZazzopCS2 {
                { Backup-CsCs2Config } | Should -Throw
                @(Get-ChildItem (Join-Path $script:UserDir 'cs2-config') -ErrorAction SilentlyContinue).Count | Should -Be 0
            }
        } finally { $lock.Dispose() }
    }
    It 'puts the old files back after a backup of the present state, and leaves other files alone' {
        $steam = New-TestSteam "$TestDrive\g"
        $keys = "$steam\userdata\111\730\local\cfg\cs2_user_keys_0_slot0.vcfg"
        InModuleScope ZazzopCS2 -Parameters @{ Keys = $keys } {
            param($Keys)
            $first = Backup-CsCs2Config
            [IO.File]::WriteAllText($Keys, 'changed')
            (Get-Item $Keys).IsReadOnly = $true
            $new = Join-Path (Split-Path $Keys) 'new.cfg'
            [IO.File]::WriteAllText($new, 'later')
            Restore-CsCs2Config -Name $first
            [IO.File]::ReadAllText($Keys) | Should -Be 'keys of 111'
            [IO.File]::ReadAllText($new) | Should -Be 'later'
            $l = @(Get-CsCs2ConfigBackups)
            $l.Count | Should -Be 2
            $other = @($l | Where-Object Name -ne $first)[0].Name
            [IO.File]::ReadAllText((Join-Path $script:UserDir "cs2-config\$other\account-111\cs2_user_keys_0_slot0.vcfg")) | Should -Be 'changed'
        }
    }
    It 'writes only plain config files into folders that exist, whatever a backup contains' {
        $steam = New-TestSteam "$TestDrive\h"
        InModuleScope ZazzopCS2 -Parameters @{ Steam = $steam } {
            param($Steam)
            $name = Backup-CsCs2Config
            $dir = Join-Path $script:UserDir "cs2-config\$name"
            foreach ($d in 'account-999', 'evil') { New-Item -ItemType Directory "$dir\$d" | Out-Null; [IO.File]::WriteAllText("$dir\$d\x.cfg", 'x') }
            [IO.File]::WriteAllText("$dir\game\run.exe", 'x')
            [IO.File]::WriteAllText("$dir\game\gamemode_competitive.cfg", 'x')
            Restore-CsCs2Config -Name $name
            Test-Path "$Steam\userdata\999" | Should -BeFalse
            $game = Get-CsCs2CfgDir
            Test-Path "$game\run.exe" | Should -BeFalse
            [IO.File]::ReadAllText("$game\gamemode_competitive.cfg") | Should -Be 'valve'
        }
    }
    It 'refuses a name that is not in the list: <Name>' -ForEach @(@{ Name = '..\..' }, @{ Name = '20260101-000000' }, @{ Name = 'C:\Windows' }) {
        New-TestSteam "$TestDrive\i" | Out-Null
        InModuleScope ZazzopCS2 -Parameters @{ N = $Name } { param($N) { Restore-CsCs2Config -Name $N } | Should -Throw '*no config backup*' }
    }
    It 'refuses to work while CS2 is running' {
        New-TestSteam "$TestDrive\j" | Out-Null
        InModuleScope ZazzopCS2 {
            Mock Get-Process { [pscustomobject]@{ Name = 'cs2' } } -ParameterFilter { $Name -eq 'cs2' }
            { Backup-CsCs2Config } | Should -Throw '*CS2 is running*'
            { Restore-CsCs2Config -Name 'x' } | Should -Throw '*CS2 is running*'
        }
    }
}

Describe 'Config template' {
    It 'is installed as its own file and never replaces one' {
        New-TestSteam "$TestDrive\k" | Out-Null
        InModuleScope ZazzopCS2 {
            $dir = Get-CsCs2CfgDir
            Install-CsCs2Template
            [IO.File]::ReadAllText("$dir\autoexec.cfg") | Should -Be 'bind x y'
            [IO.File]::ReadAllText("$dir\zazzop_competitive.cfg") | Should -Match 'rate 786432'
            [IO.File]::WriteAllText("$dir\zazzop_competitive.cfg", 'mine')
            Install-CsCs2Template
            [IO.File]::ReadAllText("$dir\zazzop_competitive.cfg") | Should -Be 'mine'
        }
    }
    It 'fails with a clear message without CS2' {
        InModuleScope ZazzopCS2 { Mock Get-CsCs2Exe { }; { Install-CsCs2Template } | Should -Throw '*CS2 was not found*' }
    }
    It 'holds only comments and checked variables with a number: no bind, alias or command' {
        $names = @(foreach ($line in Get-Content (Join-Path $root 'modules\CS2\zazzop_competitive.cfg')) {
                if ($line -match '^(?:// )?([a-z][a-z0-9_]*) (-?\d+(?:\.\d+)?)$') { $Matches[1] }
                else { $line | Should -Match '^(//.*)?$' }
            })
        $names.Count | Should -BeGreaterThan 10
        foreach ($n in $names) { $cfg.CS2.TemplateCvars | Should -Contain $n }
        foreach ($n in $cfg.CS2.TemplateCvars) { $names | Should -Contain $n }
    }
}

Describe 'CS2 step' {
    BeforeAll {
        function Get-Plan([string]$Current, [hashtable]$Options = @{}) {
            InModuleScope ZazzopCS2 -Parameters @{ Cur = $Current; O = $Options } {
                param($Cur, $O)
                Mock Get-CsCs2Exe { 'D:\g\cs2.exe' }
                Mock Get-CsRegValue { if ($Path -like '*UserGpuPreferences') { $Cur } }
                Mock Get-CsRegState { @{ Existed = $false; Kind = $null; Value = $null } }
                Mock Write-Host { }
                @(Step-CS2 (Get-CsCatalog) $O)
            }
        }
    }
    It 'asks for the fast GPU and keeps other settings of the game' {
        $c = Get-Plan 'SwapEffectUpgradeEnable=1;GpuPreference=1;'
        $c.Count | Should -Be 1
        $c[0].New.Value | Should -Be 'SwapEffectUpgradeEnable=1;GpuPreference=2;'
    }
    It 'keeps a GPU the user has named' {
        Get-Plan 'SpecificAdapter=10de&1fb9&22c017aa;GpuPreference=1073741824;' | Should -BeNullOrEmpty
    }
    It 'turns fullscreen optimizations off only when asked' {
        (Get-Plan '' @{ NoFullscreenOptimizations = $true }).Count | Should -Be 2
        (Get-Plan '').Count | Should -Be 1
    }
}
