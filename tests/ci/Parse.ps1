#requires -Version 5.1
<# Parses every script with Windows PowerShell 5.1, which rejects syntax that PowerShell 7 accepts. Exit code 1 on any error. #>
[CmdletBinding()]
param()
if ($PSVersionTable.PSEdition -eq 'Core') { throw 'Run this with Windows PowerShell 5.1 (powershell.exe).' }
$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
$files = @(Get-ChildItem $root | Where-Object { $_.Name -notin '.git', '.claude' } | Get-ChildItem -Recurse -File | Where-Object { $_.Extension -in '.ps1', '.psm1', '.psd1' })
$bad = 0
foreach ($f in $files) {
    $errs = $null
    [void][System.Management.Automation.Language.Parser]::ParseFile($f.FullName, [ref]$null, [ref]$errs)
    foreach ($e in $errs) { $bad++; Write-Host "$($f.FullName):$($e.Extent.StartLineNumber): $($e.Message)" -ForegroundColor Red }
}
Write-Host "$($files.Count) files parsed, $bad errors"
if ($bad -or -not $files.Count) { exit 1 }
