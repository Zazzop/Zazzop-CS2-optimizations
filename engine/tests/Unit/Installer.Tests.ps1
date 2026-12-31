# Installer, menu and release checks. Nothing here starts a script of the project or changes the PC.

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    function New-State([hashtable]$Change = @{}) {
        $s = @{ Build = 26200; Revision = 1; Release = '25H2'; Edition = 'Professional'; InstallationType = 'Client'; Architecture = 'AMD64'; Process64 = $true
            Admin = $true; OtherUser = $null; FreeGB = 100; RebootPending = $false; UpdateInstalling = $false; OnBattery = $false; Running = @(); Managed = $false }
        foreach ($k in $Change.Keys) { $s[$k] = $Change[$k] }
        [pscustomobject]$s
    }
    function New-Item2([string]$Kind, [hashtable]$Arguments = @{}, [string]$Script = '') { New-CsMenuItem '1' 'x' $Kind $Script $Arguments }
}

Describe 'Entry scripts' {
    It '<_> calls only commands it can see (the module exports nothing but *-Cs*)' -ForEach 'Install.ps1', 'Zazzop-CS2-optimizations.ps1' {
        $ast = [System.Management.Automation.Language.Parser]::ParseFile((Join-Path $root $_), [ref]$null, [ref]$null)
        $own = @($ast.FindAll({ param($n) $n -is [System.Management.Automation.Language.FunctionDefinitionAst] }, $true) | ForEach-Object Name)
        $ours = @((Get-Module ZazzopCS2).ExportedFunctions.Keys)
        $names = @($ast.FindAll({ param($n) $n -is [System.Management.Automation.Language.CommandAst] }, $true) | ForEach-Object { $_.GetCommandName() } | Where-Object { $_ } | Select-Object -Unique)
        # Export-CsRunReport is optional: the script asks Get-Command first.
        $names | Where-Object { $own -notcontains $_ -and $ours -notcontains $_ -and $_ -ne 'Export-CsRunReport' -and -not (Get-Command $_ -CommandType Cmdlet, Alias -ErrorAction SilentlyContinue) } | Should -BeNullOrEmpty
    }
}

Describe 'Prerequisites' {
    BeforeAll {
        Mock Get-CsWindowsSupport -ModuleName ZazzopCS2 {
            [pscustomobject]@{ Check = 'x'; Detail = 'x'; Status = $(if ($Build -eq 26200) { 'ok' } elseif ($Build -eq 22000) { 'fail' } else { 'skip' }) }
        }
    }
    It 'passes a normal gaming PC' { Test-CsPrerequisites -State (New-State) | Where-Object Status -ne 'ok' | Should -BeNullOrEmpty }
    It 'accepts LTSC' { (Test-CsPrerequisites -State (New-State @{ Edition = 'EnterpriseS' }) | Where-Object Id -EQ 'Edition').Status | Should -Be 'ok' }
    It 'says <Status> to <Name>' -ForEach @(
        @{ Name = 'Windows 10'; Change = @{ Build = 19045 }; Id = 'Windows'; Status = 'fail' }
        @{ Name = 'a Windows 11 without updates'; Change = @{ Build = 22000 }; Id = 'Windows'; Status = 'fail' }
        @{ Name = 'an unknown newer build'; Change = @{ Build = 29000 }; Id = 'Windows'; Status = 'warn' }
        @{ Name = 'Windows Server'; Change = @{ InstallationType = 'Server' }; Id = 'Edition'; Status = 'fail' }
        @{ Name = 'Server Core'; Change = @{ InstallationType = 'Server Core' }; Id = 'Edition'; Status = 'fail' }
        @{ Name = 'ARM64'; Change = @{ Architecture = 'ARM64' }; Id = 'Architecture'; Status = 'fail' }
        @{ Name = '32-bit PowerShell'; Change = @{ Process64 = $false }; Id = 'Process'; Status = 'fail' }
        @{ Name = 'missing rights'; Change = @{ Admin = $false }; Id = 'Admin'; Status = 'fail' }
        @{ Name = 'another account'; Change = @{ OtherUser = 'PC\child' }; Id = 'User'; Status = 'warn' }
        @{ Name = 'a full disk'; Change = @{ FreeGB = 0.4 }; Id = 'Disk'; Status = 'fail' }
        @{ Name = 'little space'; Change = @{ FreeGB = 3 }; Id = 'Disk'; Status = 'warn' }
        @{ Name = 'a running update'; Change = @{ UpdateInstalling = $true }; Id = 'Update'; Status = 'fail' }
        @{ Name = 'an unknown update state'; Change = @{ UpdateInstalling = $null }; Id = 'Update'; Status = 'skip' }
        @{ Name = 'a pending restart'; Change = @{ RebootPending = $true }; Id = 'Reboot'; Status = 'warn' }
        @{ Name = 'battery power'; Change = @{ OnBattery = $true }; Id = 'Power'; Status = 'warn' }
        @{ Name = 'a running game'; Change = @{ Running = @('cs2') }; Id = 'Games'; Status = 'fail' }
        @{ Name = 'a company PC'; Change = @{ Managed = $true }; Id = 'Managed'; Status = 'warn' }
    ) {
        $hit = @(Test-CsPrerequisites -State (New-State $Change) | Where-Object Id -EQ $Id)
        $hit.Count | Should -Be 1
        $hit[0].Status | Should -Be $Status
    }
    It 'does not need rights or closed games for a preview' {
        $c = Test-CsPrerequisites -State (New-State @{ Admin = $false; Running = @('cs2'); UpdateInstalling = $true }) -ReadOnly
        $c | Where-Object Status -EQ 'fail' | Should -BeNullOrEmpty
    }
    It 'sees CS2 and the FACEIT client, not the anti-cheat service' {
        Mock Get-Process -ModuleName ZazzopCS2 { 'cs2', 'FACEIT', 'faceitservice', 'steam', 'cs2helper' | ForEach-Object { [pscustomobject]@{ ProcessName = $_ } } }
        Get-CsRunningGames | Should -Be @('cs2', 'FACEIT')
    }
}

Describe 'Files of a release' {
    BeforeEach {
        $dir = Join-Path $TestDrive "r & (1) $([guid]::NewGuid().ToString('N').Substring(0, 6))"
        foreach ($d in 'src\Core', 'modules\CPU') { [void][System.IO.Directory]::CreateDirectory("$dir\$d") }
        foreach ($f in 'VERSION', 'README.md', 'src\Core\a.ps1', 'modules\CPU\b.psd1') { [System.IO.File]::WriteAllText("$dir\$f", $f) }
        function Write-List([string[]]$Extra = @()) {
            $lines = foreach ($f in 'VERSION', 'README.md', 'src/Core/a.ps1', 'modules/CPU/b.psd1') { "$((Get-FileHash -LiteralPath "$dir\$f").Hash.ToLowerInvariant())  $f" }
            [System.IO.File]::WriteAllText("$dir\SHA256SUMS.txt", ((@($lines) + $Extra) -join "`n") + "`n")
        }
    }
    It 'says when there is no list' { $r = Test-CsReleaseFiles $dir; $r.HasList | Should -BeFalse; $r.Ok | Should -BeTrue }
    It 'accepts an unchanged folder' { Write-List; $r = Test-CsReleaseFiles $dir; $r.Ok | Should -BeTrue; $r.Checked | Should -Be 4 }
    It 'finds changed, missing and added files' {
        Write-List
        [System.IO.File]::WriteAllText("$dir\src\Core\a.ps1", 'evil')
        [System.IO.File]::Delete("$dir\README.md")
        [System.IO.File]::WriteAllText("$dir\modules\CPU\new.ps1", 'x')
        $r = Test-CsReleaseFiles $dir
        $r.Ok | Should -BeFalse
        $r.Modified | Should -Be 'src\Core\a.ps1'
        $r.Missing | Should -Be 'README.md'
        $r.Added | Should -Be 'modules\CPU\new.ps1'
    }
    It 'ignores other files next to it, for example in Downloads' {
        Write-List; [System.IO.File]::WriteAllText("$dir\holiday.jpg", 'x')
        (Test-CsReleaseFiles $dir).Ok | Should -BeTrue
    }
    It 'rejects a list that is <Name>' -ForEach @(@{ Name = 'empty'; Text = '' }, @{ Name = 'damaged'; Text = 'not a hash' }, @{ Name = 'pointing outside'; Text = ('0' * 64) + '  ../../secret.txt' }) {
        [System.IO.File]::WriteAllText("$dir\SHA256SUMS.txt", $Text)
        (Test-CsReleaseFiles $dir).Ok | Should -BeFalse
    }
    It 'works before the module is loaded' {
        Write-List
        $code = ". '$(Join-Path $root 'src\Core\Prerequisites.ps1')'; (Test-CsReleaseFiles '$dir').Ok"
        $p = [powershell]::Create(); try { [void]$p.AddScript($code); $p.Invoke() | Should -BeTrue; $p.HadErrors | Should -BeFalse } finally { $p.Dispose() }
    }
    It 'unblocks only files of the project' {
        foreach ($f in 'VERSION', 'src\Core\a.ps1', 'README.md') { Set-Content -LiteralPath "$dir\$f" -Stream 'Zone.Identifier' -Value "[ZoneTransfer]`r`nZoneId=3" }
        Unblock-CsReleaseFiles $dir | Should -Be 2
        Get-Item -LiteralPath "$dir\src\Core\a.ps1" -Stream 'Zone.Identifier' -ErrorAction SilentlyContinue | Should -BeNullOrEmpty
        Get-Item -LiteralPath "$dir\README.md" -Stream 'Zone.Identifier' | Should -Not -BeNullOrEmpty
    }
}

Describe 'Starting scripts' {
    It 'keeps the path <Path> in one piece for the administrator window' -ForEach @(
        @{ Path = 'C:\a b\Install.ps1' }, @{ Path = "C:\it's & me (1) 100% !x!\Install.ps1" }, @{ Path = "C:\$([char]0x131)$([char]0x15F) $([char]0x2019)q\[1]\Install.ps1" }
    ) {
        $text = Get-CsElevatedArguments $Path @{ Profile = 'SafeCompetitive'; KeepStartup = @('a b', 'c'); Hags = $true; SkipApps = $false }
        $code = $text.Substring($text.IndexOf('-Command "') + 10).TrimEnd('"')
        $errs = $null
        $ast = [System.Management.Automation.Language.Parser]::ParseInput($code, [ref]$null, [ref]$errs)
        $errs | Should -BeNullOrEmpty
        $call = $ast.Find({ param($n) $n -is [System.Management.Automation.Language.CommandAst] }, $true)
        $call.CommandElements[0].Value | Should -Be $Path
        $call.CommandElements.Extent.Text | Should -Contain '-Hags'
        $call.CommandElements.Extent.Text | Should -Contain "'a b','c'"
        $call.CommandElements.Extent.Text | Should -Not -Contain '-SkipApps'
    }
    It 'does not let a value become code' { ConvertTo-CsParameterText @{ Dns = "1'; calc; '" } | Should -Be "-Dns '1''; calc; '''" }
    It 'passes lists to -File as one text' { Get-CsScriptArguments 'C:\a b\x.ps1' @{ Steps = @('GPU', 'CPU'); Hags = $true } | Should -BeLike '*-File "C:\a b\x.ps1" -Hags -Steps "GPU,CPU"' }
    It 'returns $false when the user refuses the rights' {
        Mock Start-Process -ModuleName ZazzopCS2 { throw 'The operation was canceled by the user' }
        Start-CsElevated "$env:SystemDrive\x.ps1" | Should -BeFalse
        Should -Invoke Start-Process -ModuleName ZazzopCS2 -Times 1 -Exactly -ParameterFilter { $Verb -eq 'RunAs' }
    }
}

Describe 'Menu' {
    BeforeAll {
        $menu = @(Get-CsMenu)
        $status = [pscustomobject]@{ Windows = '26300.10251'; Cpu = 'AMD Ryzen 9 9950X3D 16-Core Processor'; Gpu = 'NVIDIA GeForce RTX 5070 Ti Laptop GPU'; Admin = $true; Backups = '12' }
        $everything = @($menu) + @($menu | ForEach-Object { $_.Items })
    }
    It 'has the sixteen entries in the agreed order' {
        $menu.Key | Should -Be @(1..16 | ForEach-Object { "$_" })
        $menu.Title | Should -Be @('System Audit', 'Hardware Detection', 'Preview All Optimizations', 'Apply Safe Competitive Profile', 'Apply Aggressive Competitive Profile',
            'Extreme Experimental Profile', 'Windows Debloat', 'CPU Optimization', 'GPU Optimization', 'Network Optimization', 'Power Plan Manager', 'CS2 Optimization',
            'FACEIT Compatibility Check', 'Benchmark', 'Restore / Rollback', 'System Health Check')
    }
    It 'fits a classic 80x25 console, in ASCII' {
        foreach ($page in @(@{ T = ''; I = $menu }) + @($menu | Where-Object { $_.Items } | ForEach-Object { @{ T = $_.Title; I = $_.Items } })) {
            $lines = @(InModuleScope ZazzopCS2 -Parameters @{ P = $page; S = $status } { param($P, $S) Format-CsMenuPage $P.I '10.20.30-beta' $S $P.T })
            $lines.Count | Should -BeLessOrEqual 23   # an empty line and the question follow
            foreach ($l in $lines) { $l.Length | Should -BeLessOrEqual 79 -Because $l; $l | Should -Not -Match '[^\x20-\x7E]' }
        }
    }
    It 'keeps the end of the status line when names are long' {
        $status.Cpu = 'X' * 90; $status.Gpu = 'Y' * 90
        Format-CsMenuStatus $status | Should -BeLike '*| admin: yes | backups: 12'
        (Format-CsMenuStatus $status).Length | Should -BeLessOrEqual 79
    }
    It 'shortens names' {
        Get-CsShortName 'Intel(R) Core(TM) i7-10750H CPU @ 2.60GHz' | Should -Be 'i7-10750H'
        Get-CsShortName 'AMD Ryzen 7 9800X3D 8-Core Processor' | Should -Be 'Ryzen 7 9800X3D'
        Get-CsShortName 'NVIDIA GeForce RTX 5070 Ti' | Should -Be 'RTX 5070 Ti'
    }
    It 'asks for rights for everything that changes, and only for that' {
        foreach ($i in $everything) { if ($i.Kind -in 'Apply', 'Install', 'Restore') { $i.Admin | Should -Be 'Yes' -Because $i.Title } elseif ($i.Kind -ne 'Change') { $i.Admin | Should -BeIn 'No', 'Better' -Because $i.Title } }
    }
    It 'names only steps that exist, and unique keys on every page' {
        $known = @(Get-CsSteps | ForEach-Object Name)
        foreach ($i in $everything) { foreach ($s in @($i.Arguments['Steps'] | Where-Object { $_ })) { $known | Should -Contain $s } }
        foreach ($m in $menu | Where-Object { $_.Items }) { @($m.Items.Key | Group-Object | Where-Object Count -gt 1).Count | Should -Be 0 }
    }
    It 'explains a script that is not there instead of failing' {
        (Resolve-CsMenuAction (New-Item2 'Script' @{} 'NoSuch.ps1') '' '').Problem | Should -BeLike 'scripts\NoSuch.ps1 is missing*'
    }
    It 'explains a parameter the script does not have' {
        (Resolve-CsMenuAction (New-Item2 'Apply' @{ NoSuchSwitch = $true }) 'Apply' 'SafeCompetitive').Problem | Should -BeLike '*does not know -NoSuchSwitch*'
    }
    It 'knows aliases of parameters' {
        $a = Resolve-CsMenuAction (New-Item2 'Apply' @{ Steps = @('GPU') }) 'Preview' 'SafeCompetitive'
        $a.Problem | Should -Be ''
        $a.Parameters.Profile | Should -Be 'SafeCompetitive'
        $a.Path | Should -BeLike '*scripts\Preview.ps1'
    }

    Context 'Applying an area' {
        BeforeEach {
            $script:ran = New-Object System.Collections.ArrayList
            $script:answers = New-Object System.Collections.Queue
            Mock Write-Host -ModuleName ZazzopCS2 { }
            Mock Read-CsLine -ModuleName ZazzopCS2 { if ($script:answers.Count) { $script:answers.Dequeue() } }
            Mock Invoke-CsScript -ModuleName ZazzopCS2 { [void]$script:ran.Add((Split-Path $Script -Leaf)); 0 }
            Mock Test-CsPrerequisites -ModuleName ZazzopCS2 { }
            $item = New-Item2 'Apply' @{ Steps = @('GPU') }
        }
        It 'previews, then applies after the right word' {
            foreach ($a in '3', 'extreme') { $script:answers.Enqueue($a) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuApply $I }
            @($script:ran) | Should -Be @('Preview.ps1', 'Apply.ps1')
        }
        It 'changes nothing after the answer "<Answer>"' -ForEach @(@{ Answer = 'y' }, @{ Answer = '' }, @{ Answer = 'EXTREME!' }) {
            foreach ($a in '3', $Answer) { $script:answers.Enqueue($a) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuApply $I }
            @($script:ran) | Should -Be @('Preview.ps1')
        }
        It 'does nothing without an answer' {
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuApply $I }
            $script:ran.Count | Should -Be 0
        }
        It 'does nothing when the PC is refused' {
            Mock Test-CsPrerequisites -ModuleName ZazzopCS2 { [pscustomobject]@{ Id = 'Games'; Check = 'x'; Status = 'fail'; Detail = 'x' } }
            foreach ($a in '1', 'y') { $script:answers.Enqueue($a) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuApply $I }
            $script:ran.Count | Should -Be 0
        }
        It 'does not apply when the preview failed' {
            Mock Invoke-CsScript -ModuleName ZazzopCS2 { [void]$script:ran.Add((Split-Path $Script -Leaf)); 1 }
            foreach ($a in '1', 'y') { $script:answers.Enqueue($a) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuApply $I }
            @($script:ran) | Should -Be @('Preview.ps1')
        }
        It 'asks before it opens an administrator window, and stays when the answer is no' {
            Mock Test-CsAdmin -ModuleName ZazzopCS2 { $false }
            Mock Start-CsElevated -ModuleName ZazzopCS2 { $true }
            $item.Admin = 'Yes'
            $script:answers.Enqueue('n')
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuItem $I '9.3' 'C:\menu.ps1' } | Should -BeNullOrEmpty
            Should -Invoke Start-CsElevated -ModuleName ZazzopCS2 -Times 0 -Exactly
            $script:answers.Enqueue('y')
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuItem $I '9.3' 'C:\menu.ps1' } | Should -Be 'Leave'
            Should -Invoke Start-CsElevated -ModuleName ZazzopCS2 -Times 1 -Exactly -ParameterFilter { $Parameters.Open -eq '9.3' }
            $script:ran.Count | Should -Be 0
        }
    }

    It 'previews a script that changes something, and runs it only after YES' {
        $script:ran = New-Object System.Collections.ArrayList
        Mock Write-Host -ModuleName ZazzopCS2 { }
        Mock Read-CsLine -ModuleName ZazzopCS2 { $script:answer }
        Mock Invoke-CsScript -ModuleName ZazzopCS2 { [void]$script:ran.Add([bool]$Parameters['Preview']); 0 }
        $item = New-Item2 'Change' @{ Steps = @('GPU') } 'Apply.ps1'
        $script:answer = 'y'
        InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuChange $I }
        @($script:ran) | Should -Be @($true)
        $script:answer = 'YES'
        InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuChange $I }
        @($script:ran) | Should -Be @($true, $true, $false)
    }

    Context 'Restore' {
        BeforeEach {
            $dir = Join-Path $TestDrive ([guid]::NewGuid()); [void][System.IO.Directory]::CreateDirectory($dir)
            InModuleScope ZazzopCS2 -Parameters @{ D = $dir } { param($D) $script:BackupDir = $D }
            @{ Tool = 'Zazzop CS2 Optimizations'; Version = 1; Created = '2026-01-01T10:00:00'; Steps = @('GPU'); Registry = @(@{ Path = 'a'; Name = 'b' }); AppxRemoved = @('x') } | ConvertTo-Json -Depth 5 | Set-Content "$dir\backup-20260101-100000.json"
            @{ Tool = 'Zazzop CS2 Optimizations'; Version = 1; Profile = 'SafeCompetitive'; Created = '2026-01-02T10:00:00'; Steps = @('GPU'); Registry = @() } | ConvertTo-Json -Depth 5 | Set-Content "$dir\backup-20260102-100000.json"
            Set-Content "$dir\backup-20260103-100000.json" '{ "broken'
            $script:answers = New-Object System.Collections.Queue; $script:called = $null
            Mock Write-Host -ModuleName ZazzopCS2 { }
            Mock Read-CsLine -ModuleName ZazzopCS2 { if ($script:answers.Count) { $script:answers.Dequeue() } }
            Mock Invoke-CsScript -ModuleName ZazzopCS2 { $script:called = $Parameters; 0 }
            $item = New-Item2 'Restore' @{} 'Restore.ps1'
        }
        It 'lists date, profile and number of changes, newest first' {
            $l = @(Get-CsBackupList)
            $l.Count | Should -Be 3
            $l[0].Readable | Should -BeFalse
            $l[1].Profile | Should -Be 'SafeCompetitive'
            $l[2].Created | Should -Be '2026-01-01 10:00:00'
            $l[2].Profile | Should -Be 'steps: GPU'
            $l[2].Changes | Should -Be 1
            $l[2].Apps | Should -Be 1
        }
        It 'undoes all after YES' {
            foreach ($a in 'a', 'yes') { $script:answers.Enqueue($a) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuRestore $I }
            $script:called.Count | Should -Be 0
            Should -Invoke Invoke-CsScript -ModuleName ZazzopCS2 -Times 1 -Exactly
        }
        It 'undoes one' {
            foreach ($a in '2', 'YES') { $script:answers.Enqueue($a) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuRestore $I }
            $script:called.BackupFile | Should -BeLike '*backup-20260102-100000.json'
        }
        It 'does nothing for <Name>' -ForEach @(@{ Name = 'a wrong word'; A = '2', 'y' }, @{ Name = 'an unreadable file'; A = '1', 'YES' }, @{ Name = 'back'; A = , '0' }, @{ Name = 'a number that is not there'; A = '7', 'YES' }) {
            foreach ($x in $A) { $script:answers.Enqueue($x) }
            InModuleScope ZazzopCS2 -Parameters @{ I = $item } { param($I) Invoke-CsMenuRestore $I }
            Should -Invoke Invoke-CsScript -ModuleName ZazzopCS2 -Times 0 -Exactly
        }
    }
}

Describe 'Plan' {
    BeforeAll {
        $plan = [pscustomobject]@{ Profile = 'SafeCompetitive'; Tier = 'Safe'; Started = 'now'; Items = @(
                [pscustomobject]@{ Step = 'Services'; Text = 'disable A'; Status = 'Planned'; Detail = '' }
                [pscustomobject]@{ Step = 'Apps'; Text = 'remove B'; Status = 'Planned'; Detail = '' }
                [pscustomobject]@{ Step = 'Services'; Text = 'disable C'; Status = 'Blocked'; Detail = 'protected' }) }
    }
    It 'groups by step, in the order they run' {
        $g = @(Get-CsPlanGroups $plan)
        $g.Step | Should -Be @('Services', 'Apps')
        $g[0].Planned.Count | Should -Be 1
        $g[0].Blocked.Count | Should -Be 1
        $g[1].Undoable | Should -BeFalse
    }
    It 'saves everything, also what was blocked' {
        $f = Export-CsPlanText $plan -Path (Join-Path $TestDrive 'plan.txt')
        $t = Get-Content -LiteralPath $f -Raw
        foreach ($x in 'disable A', 'remove B', 'BLOCKED by the FACEIT guard: disable C (protected)') { $t | Should -BeLike "*$x*" }
    }
}
