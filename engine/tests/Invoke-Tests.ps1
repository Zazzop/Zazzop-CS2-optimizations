#requires -Version 7.0
<# Runs all Pester tests and PSScriptAnalyzer. Read-only for this PC. tests\Integration is not included: it changes Windows and runs in CI only.
   Every test file runs in its own process, several at a time. -Path: only these test files or folders, with commas in between.
   -Serial: one after the other in this process. Exit code 1 on any failure or finding. #>
[CmdletBinding()] param([string[]]$Path, [switch]$NoAnalyzer, [switch]$Serial)
Import-Module Pester -MinimumVersion 5.5
$root = Split-Path -Parent $PSScriptRoot
$from = @($Path -split ',' | Where-Object { $_ })
if (-not $from.Count) { $from = @('Unit', 'Compatibility', 'Restore', 'Static' | ForEach-Object { Join-Path $PSScriptRoot $_ }) }
$files = @(Get-ChildItem -Path $from -Filter *.Tests.ps1 -Recurse -ErrorAction Stop | Sort-Object Length -Descending)
if (-not $files.Count) { throw 'No test files found' }
$bad = $false
if ($files.Count -gt 1 -and -not $Serial) {
    $self = $PSCommandPath; $exe = (Get-Process -Id $PID).Path
    $results = @($files | ForEach-Object -ThrottleLimit ([math]::Clamp([int]([Environment]::ProcessorCount / 2), 2, 8)) -Parallel {
            $text = & $using:exe -NoProfile -File $using:self -Path $_.FullName -NoAnalyzer 2>&1 | Out-String -Width 220
            [pscustomobject]@{ Name = $_.Name; Failed = $LASTEXITCODE -ne 0; Text = $text }
        })
    foreach ($r in $results | Sort-Object Name) {
        $sum = [regex]::Match($r.Text, 'Tests Passed: .*').Value
        Write-Host "$(if ($r.Failed) { '[-]' } else { '[+]' }) $($r.Name)  $sum"
        if ($r.Failed) { $bad = $true; Write-Host $r.Text }
    }
    $passed = 0; foreach ($r in $results) { $passed += [int][regex]::Match($r.Text, 'Tests Passed: (\d+)').Groups[1].Value }
    Write-Host "$passed tests passed in $($results.Count) files, $(@($results | Where-Object Failed).Count) file(s) with failures"
} else {
    $c = New-PesterConfiguration
    $c.Run.Path = @($files.FullName)
    $c.Run.PassThru = $true
    $c.Output.Verbosity = if ($env:CI) { 'Detailed' } else { 'Normal' }
    $bad = (Invoke-Pester -Configuration $c).Result -ne 'Passed'
}
if (-not $NoAnalyzer) {
    $settings = Join-Path $root 'PSScriptAnalyzerSettings.psd1'
    $found = @(foreach ($p in 'src', 'modules', 'scripts', 'tools', 'tests\ci', 'tests\Integration') { Invoke-ScriptAnalyzer -Path (Join-Path $root $p) -Recurse -Settings $settings }
        foreach ($f in Get-ChildItem $root -Filter *.ps1 -File) { Invoke-ScriptAnalyzer -Path $f.FullName -Settings $settings })
    $found | Format-Table RuleName, Severity, ScriptName, Line, Message -AutoSize | Out-String -Width 220 | Write-Host
    Write-Host "PSScriptAnalyzer: $($found.Count) finding(s)"
    if ($found.Count) { $bad = $true }
}
if ($bad) { exit 1 }
