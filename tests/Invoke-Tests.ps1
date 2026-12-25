#requires -Version 7.0
<# Runs all Pester tests and PSScriptAnalyzer. Read-only for this PC. tests\Integration is not included: it changes Windows and runs in CI only.
   -Path: only these test files or folders. Exit code 1 on any failure or finding. #>
[CmdletBinding()] param([string[]]$Path, [switch]$NoAnalyzer)
Import-Module Pester -MinimumVersion 5.5
$root = Split-Path -Parent $PSScriptRoot
$c = New-PesterConfiguration
$c.Run.Path = if ($Path) { $Path } else { @('Unit', 'Compatibility', 'Restore', 'Static' | ForEach-Object { Join-Path $PSScriptRoot $_ } | Where-Object { Get-ChildItem $_ -Filter *.Tests.ps1 -ErrorAction SilentlyContinue }) }
$c.Run.PassThru = $true
$c.Output.Verbosity = if ($env:CI) { 'Detailed' } else { 'Normal' }
$c.TestResult.Enabled = [bool]$env:CI
$c.TestResult.OutputPath = Join-Path $root 'test-results.xml'
$r = Invoke-Pester -Configuration $c
$bad = $r.Result -ne 'Passed'
if (-not $NoAnalyzer) {
    $found = @(foreach ($p in 'src', 'modules', 'scripts', 'tools', 'tests\ci', 'tests\Integration') { Invoke-ScriptAnalyzer -Path (Join-Path $root $p) -Recurse -Settings (Join-Path $root 'PSScriptAnalyzerSettings.psd1') }
        foreach ($f in Get-ChildItem $root -Filter *.ps1 -File) { Invoke-ScriptAnalyzer -Path $f.FullName -Settings (Join-Path $root 'PSScriptAnalyzerSettings.psd1') })
    $found | Format-Table RuleName, Severity, ScriptName, Line, Message -AutoSize | Out-String -Width 220 | Write-Host
    Write-Host "PSScriptAnalyzer: $($found.Count) finding(s)"
    if ($found.Count) { $bad = $true }
}
if ($bad) { exit 1 }
