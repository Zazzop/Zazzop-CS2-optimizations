# CS2: Steam's text files and libraries, and the CS2 step. The registry and the real Steam are mocked.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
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
