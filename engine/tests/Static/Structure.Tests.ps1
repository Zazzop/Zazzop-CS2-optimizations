# How the repo fits together: catalog, profiles, steps, change types, file encoding.
# Everything is discovered, not counted, so a new module or step is covered automatically.

BeforeDiscovery {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    $files = @(Get-ChildItem $root | Where-Object Name -NotIn '.git', '.claude', 'dist' | Get-ChildItem -Recurse -File -Include *.ps1, *.psm1, *.psd1 |
        ForEach-Object { @{ File = $_.FullName.Substring($root.Length + 1); Full = $_.FullName } }) +
        @(Get-ChildItem $root -File | Where-Object Extension -In '.ps1', '.psd1' | ForEach-Object { @{ File = $_.Name; Full = $_.FullName } })
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $steps = @(Get-CsSteps | ForEach-Object { @{ Name = $_.Name; Direct = $_.Direct } })
    $profiles = @(Get-CsRunProfile | ForEach-Object { @{ Name = $_.Name; Data = $_ } })
}

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    $catalog = Get-CsCatalog
    function Get-Entries($Node) {
        if ($Node -is [System.Collections.IDictionary]) {
            if ($Node.Contains('Path') -and $Node.Contains('Name')) { $Node } else { foreach ($v in @($Node.Values)) { Get-Entries $v } }
        } elseif ($Node -is [array]) { foreach ($v in $Node) { Get-Entries $v } }
    }
    $registry = @(Get-Entries $catalog)
    function Get-Ast([string]$Path) { [System.Management.Automation.Language.Parser]::ParseFile($Path, [ref]$null, [ref]$null) }
}

Describe 'Functions' {
    It 'defines every function name once' {
        $names = foreach ($f in Get-ChildItem (Join-Path $root 'src'), (Join-Path $root 'modules') -Recurse -Filter *.ps1) {
            (Get-Ast $f.FullName).FindAll({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] }, $false) | ForEach-Object { $_.Name }
        }
        $names | Group-Object | Where-Object Count -gt 1 | ForEach-Object Name | Should -BeNullOrEmpty
    }
}

Describe 'Catalog' {
    It 'has complete registry entries with a known kind and hive' {
        $registry.Count | Should -BeGreaterThan 50
        foreach ($r in $registry) {
            $why = "$($r.Path)\$($r.Name)"
            foreach ($k in 'Path', 'Name', 'Kind', 'Value') { $r.ContainsKey($k) | Should -BeTrue -Because "$why needs $k" }
            $r.Kind | Should -BeIn @('String', 'ExpandString', 'Binary', 'DWord', 'QWord', 'MultiString') -Because $why
            $r.Path | Should -Match '^HK(LM|CU):\\' -Because $why
        }
    }
    It 'names every registry value once' {
        $registry | Group-Object { "$($_.Path)|$($_.Name)" } | Where-Object Count -gt 1 | ForEach-Object Name | Should -BeNullOrEmpty
    }
    It 'has only registry entries that Restore can undo' {
        InModuleScope ZazzopCS2 -Parameters @{ R = $registry } {
            param($R)
            $c = Get-CsCatalog
            foreach ($e in $R) { Test-CsRestoreEntry 'Registry' ([pscustomobject]@{ Path = $e.Path; Name = $e.Name; Existed = $true; Kind = $e.Kind; Value = $e.Value }) $c | Should -BeTrue -Because $e.Path }
        }
    }
    It 'has complete service groups with a known hardware check' {
        InModuleScope ZazzopCS2 {
            foreach ($g in Get-CsAllItems (Get-CsCatalog).Services 'Groups') {
                foreach ($k in 'Name', 'Detect', 'Services', 'UserServices') { $g.ContainsKey($k) | Should -BeTrue -Because "group '$($g.Name)' needs $k" }
                $g.Detect | Should -BeIn @('Printer', 'Bluetooth', 'Wifi', 'Laptop', 'Touch', 'Hdd', 'DualCcdX3D', 'Domain')
            }
        }
    }
    It 'uses digit strings for adapter values (Restore accepts nothing else)' {
        InModuleScope ZazzopCS2 {
            foreach ($set in Get-CsAllItems (Get-CsCatalog).Network 'NicProperties') {
                if ($set -isnot [hashtable]) { continue }
                foreach ($k in $set.Keys) { $set[$k] | Should -BeOfType [string] -Because $k; $set[$k] | Should -Match '^\d{1,6}$' -Because $k }
            }
        }
    }
}

Describe 'Profiles' {
    It 'has one profile per tier, mildest first' {
        @(Get-CsRunProfile | ForEach-Object Tier) | Should -Be @('Safe', 'Aggressive', 'Extreme')
    }
    It '<Name> is complete and names only steps that exist' -ForEach $profiles {
        foreach ($k in 'Name', 'Title', 'Tier', 'Summary', 'Steps', 'Options', 'Costs', 'Confirm') { $Data.ContainsKey($k) | Should -BeTrue -Because $k }
        $known = @(Get-CsSteps | ForEach-Object Name)
        foreach ($s in $Data.Steps) { $known | Should -Contain $s }
        Join-Path $root "profiles\$Name\profile.psd1" | Should -Exist
    }
}

Describe 'Steps and change types' {
    It 'has a function for step <Name>' -ForEach $steps {
        InModuleScope ZazzopCS2 -Parameters @{ F = $(if ($Direct) { "Invoke-Cs$Name" } else { "Step-$Name" }) } { param($F) Get-Command $F -CommandType Function | Should -Not -BeNullOrEmpty }
    }
    It 'runs Apps last: it cannot be undone' { @(Get-CsSteps)[-1].Name | Should -Be 'Apps' }
    It 'has all four handlers for every change type' {
        InModuleScope ZazzopCS2 {
            foreach ($t in $script:ChangeTypes.Keys) { foreach ($h in 'Apply', 'Restore', 'Validate', 'Text') { $script:ChangeTypes[$t][$h] | Should -BeOfType [scriptblock] -Because "$t $h" } }
        }
    }
}

Describe 'Source hygiene' {
    It '<File> has no syntax errors' -ForEach $files {
        $errs = $null
        [void][System.Management.Automation.Language.Parser]::ParseFile($Full, [ref]$null, [ref]$errs)
        $errs | Should -BeNullOrEmpty
    }
    It '<File> is ASCII or UTF-8 with BOM (Windows PowerShell 5.1 misreads anything else)' -ForEach $files {
        $b = [System.IO.File]::ReadAllBytes($Full)
        $bom = $b.Length -ge 3 -and $b[0] -eq 0xEF -and $b[1] -eq 0xBB -and $b[2] -eq 0xBF
        ($bom -or -not ($b -gt 127)) | Should -BeTrue
    }
    It '<File> has no statement starting with a parameter' -ForEach $files {
        # "if (...) { ... } -ForegroundColor X" parses, but runs "-ForegroundColor" as a command.
        $stray = (Get-Ast $Full).FindAll({ param($n) $n -is [System.Management.Automation.Language.CommandAst] -and $n.Extent.Text.StartsWith('-') }, $true)
        @($stray | ForEach-Object { "line $($_.Extent.StartLineNumber): $($_.Extent.Text)" }) | Should -BeNullOrEmpty
    }
    It '<File> calls Windows commands only with parameters they have' -ForEach $files {
        # Set-NetAdapterPowerManagement was called with a parameter that does not exist: that failed on every PC, never in a test.
        $wrong = foreach ($c in (Get-Ast $Full).FindAll({ param($n) $n -is [System.Management.Automation.Language.CommandAst] }, $true)) {
            $name = $c.GetCommandName()
            if ($name -notmatch '^[A-Z][a-z]+-(Net|Scheduled|Appx|MpPref|Cim|Windows|Computer|Pnp|Physical|Partition|Item|Acl|Service)') { continue }
            $command = Get-Command $name -ErrorAction SilentlyContinue
            if (-not $command -or -not $command.Parameters) { continue }
            foreach ($p in $c.CommandElements | Where-Object { $_ -is [System.Management.Automation.Language.CommandParameterAst] }) {
                $known = @($command.Parameters.Values | Where-Object { $_.Name -like "$($p.ParameterName)*" -or $_.Aliases -contains $p.ParameterName })
                if (-not $known.Count) { "line $($p.Extent.StartLineNumber): $name -$($p.ParameterName)" }
            }
        }
        $wrong | Should -BeNullOrEmpty
    }
}

Describe 'Documents' {
    It 'has no dead link between documents' {
        $docs = @(Get-ChildItem $root -Filter *.md) + @(Get-ChildItem (Join-Path $root 'docs') -Filter *.md)
        $anchors = @{}
        foreach ($d in $docs) {
            $anchors[$d.FullName] = @([regex]::Matches([IO.File]::ReadAllText($d.FullName), '(?m)^#+ (.+?)\r?$') | ForEach-Object { ($_.Groups[1].Value.ToLowerInvariant() -replace '[^\w\- ]', '') -replace ' ', '-' })
        }
        $dead = foreach ($d in $docs) {
            foreach ($m in [regex]::Matches([IO.File]::ReadAllText($d.FullName), '\]\((?!https?:)([^)\s#]*)(?:#([^)\s]+))?\)')) {
                $target = if ($m.Groups[1].Value) { [IO.Path]::GetFullPath((Join-Path $d.DirectoryName $m.Groups[1].Value)) } else { $d.FullName }
                if (-not (Test-Path -LiteralPath $target) -or ($m.Groups[2].Success -and $anchors[$target] -notcontains $m.Groups[2].Value)) { "$($d.Name): $($m.Value)" }
            }
        }
        $dead | Should -BeNullOrEmpty
    }
}
