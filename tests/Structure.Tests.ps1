# Checks how the repo fits together: profile data, menu, step scripts and file encoding.
# Everything is discovered, not counted, so a new step or menu entry is covered automatically.

BeforeDiscovery {
    $root = Split-Path -Parent $PSScriptRoot
    # Skip .git and .claude (agent worktrees hold other copies of the code).
    $files = @(Get-ChildItem $root | Where-Object Name -NotIn '.git', '.claude' | Get-ChildItem -Recurse -File | Where-Object Extension -In '.ps1', '.psm1', '.psd1' |
        ForEach-Object { @{ File = $_.FullName.Substring($root.Length + 1); Full = $_.FullName } })
    $stepScripts = @(Get-ChildItem (Join-Path $root 'scripts') -Filter *.ps1 | Where-Object BaseName -NotIn 'Audit', 'Restore' |
        ForEach-Object { @{ File = $_.Name; Full = $_.FullName } })
}

BeforeAll {
    $root = Split-Path -Parent $PSScriptRoot
    $cfg = Import-PowerShellDataFile (Join-Path $root 'src\profile.psd1')
    $registry = @($cfg.Registry) + $cfg.ActiveHours + $cfg.Extended.Registry + $cfg.Gpu.Settings
    Import-Module (Join-Path $root 'src\CSFPSOS.psm1') -Force -DisableNameChecking
    function Get-Ast([string]$Path) { [System.Management.Automation.Language.Parser]::ParseFile($Path, [ref]$null, [ref]$null) }
}

Describe 'Profile data' {
    It 'has complete registry entries with a known kind and hive' {
        foreach ($r in $registry) {
            $why = "$($r.Path)\$($r.Name)"
            foreach ($k in 'Path', 'Name', 'Kind', 'Value') { $r.ContainsKey($k) | Should -BeTrue -Because "$why needs $k" }
            $r.Kind | Should -BeIn @('String', 'ExpandString', 'Binary', 'DWord', 'QWord', 'MultiString') -Because $why
            $r.Path | Should -Match '^HK(LM|CU):\\' -Because $why
        }
    }
    It 'has no duplicate registry values' {
        $registry | Group-Object { "$($_.Path)|$($_.Name)" } | Where-Object Count -gt 1 | Should -BeNullOrEmpty
    }
    It 'has complete service groups' {
        foreach ($g in @($cfg.Groups) + $cfg.Extended.Groups) {
            foreach ($k in 'Name', 'Detect', 'Services', 'UserServices') { $g.ContainsKey($k) | Should -BeTrue -Because "group '$($g.Name)' needs $k" }
        }
    }
    It 'uses digit strings for adapter values (Restore accepts nothing else)' {
        foreach ($set in $cfg.NicProperties, $cfg.Extended.NicProperties) {
            foreach ($k in $set.Keys) {
                $set[$k] | Should -BeOfType [string] -Because $k
                $set[$k] | Should -Match '^\d{1,6}$' -Because $k
            }
        }
    }
    It 'has only registry entries that Restore can undo' {
        InModuleScope CSFPSOS -Parameters @{ R = $registry } {
            param($R)
            $allow = Get-CsRestoreAllowList (Get-CsProfile)
            foreach ($e in $R) {
                Test-CsRestoreRegistry ([pscustomobject]@{ Path = $e.Path; Name = $e.Name; Existed = $true; Kind = $e.Kind; Value = $e.Value }) $allow | Should -BeTrue -Because $e.Path
            }
        }
    }
}

Describe 'Menu' {
    BeforeAll {
        $ast = Get-Ast (Join-Path $root 'CS-FPS-OS.ps1')
        $assign = $ast.Find({ param($n) $n -is [System.Management.Automation.Language.AssignmentStatementAst] -and $n.Left.Extent.Text -eq '$menu' }, $true)
        $menu = @($assign.Right.Expression.SafeGetValue())
    }
    It 'points every entry at a script that exists' {
        $menu.Count | Should -BeGreaterThan 0
        foreach ($m in $menu) { Join-Path $root "scripts\$($m.Script).ps1" | Should -Exist }
    }
    It 'has a unique key per entry, and leaves Q for Quit and E for Extended' {
        $keys = @($menu | ForEach-Object { $_.Key })
        ($keys | Group-Object | Where-Object Count -gt 1) | Should -BeNullOrEmpty
        $keys | Should -Not -Contain 'Q'
        $keys | Should -Not -Contain 'E'
    }
    It 'asks for confirmation before every entry that changes something' {
        foreach ($m in $menu) {
            $isPreview = $m.ContainsKey('Args') -and $m.Args.ContainsKey('Preview') -and $m.Args.Preview
            if ($m.Script -ne 'Audit' -and -not $isPreview) { $m.ContainsKey('Confirm') | Should -BeTrue -Because "[$($m.Key)] $($m.Script)" }
        }
    }
}

Describe 'Steps' {
    It '<File> has a -Preview switch and passes it on' -ForEach $stepScripts {
        $ast = Get-Ast $Full
        $p = $ast.ParamBlock.Parameters | Where-Object { $_.Name.VariablePath.UserPath -eq 'Preview' }
        $p | Should -Not -BeNullOrEmpty
        $p.StaticType | Should -Be ([switch])
        $ast.Extent.Text | Should -Match 'Invoke-CsRun\b.*-Preview:\$Preview'
    }
    It 'has a function for every step, accepted by Invoke-CsRun, with Apps last' {
        InModuleScope CSFPSOS {
            foreach ($s in $script:AllSteps) { Get-Command $(if ($s -eq 'Apps') { 'Invoke-CsApps' } else { "Step-$s" }) -CommandType Function -ErrorAction SilentlyContinue | Should -Not -BeNullOrEmpty -Because "Step-$s" }
            $set = (Get-Command Invoke-CsRun).Parameters['Steps'].Attributes | Where-Object { $_ -is [System.Management.Automation.ValidateSetAttribute] }
            @($set.ValidValues | Sort-Object) | Should -Be @($script:AllSteps | Sort-Object)
            $script:AllSteps[-1] | Should -Be 'Apps'
        }
    }
}

Describe 'Source hygiene' {
    It '<File> is ASCII or UTF-8 with BOM (Windows PowerShell 5.1 misreads anything else)' -ForEach $files {
        $b = [System.IO.File]::ReadAllBytes($Full)
        $bom = $b.Length -ge 3 -and $b[0] -eq 0xEF -and $b[1] -eq 0xBB -and $b[2] -eq 0xBF
        ($bom -or -not ($b -gt 127)) | Should -BeTrue
    }
    It '<File> has no statement starting with a parameter (v1.1.0 menu regression)' -ForEach $files {
        # "if (...) { ... } -ForegroundColor X" parses, but runs "-ForegroundColor" as a command.
        $stray = (Get-Ast $Full).FindAll({ param($n) $n -is [System.Management.Automation.Language.CommandAst] -and $n.Extent.Text.StartsWith('-') }, $true)
        @($stray | ForEach-Object { "line $($_.Extent.StartLineNumber): $($_.Extent.Text)" }) | Should -BeNullOrEmpty
    }
    It 'ships no .bat or .cmd file' {
        Get-ChildItem $root | Where-Object Name -NotIn '.git', '.claude' | Get-ChildItem -Recurse -File | Where-Object Extension -In '.bat', '.cmd' | Should -BeNullOrEmpty
    }
}
