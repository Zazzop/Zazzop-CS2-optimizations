#requires -Version 5.1
<#
  Read-only: does this PC meet what FACEIT Anti-Cheat asks for, as far as that is published? Without administrator rights a few checks are skipped.
    FaceitCheck.ps1                               print the checks and the verdict
    FaceitCheck.ps1 -Json                         print the result as JSON instead
    FaceitCheck.ps1 -RequirementsFile my.psd1     use the requirements of an edited copy of modules\FACEIT\FACEIT.psd1
  Exit code 0: pass. 1: a requirement is not met. 2: the requirements file cannot be used. 3: incomplete, run it as administrator.
#>
[CmdletBinding()]
param([switch]$Json, [string]$RequirementsFile)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
try { $r = Get-CsFaceitReport -RequirementsFile $RequirementsFile }
catch {
    if (-not $RequirementsFile) { throw }
    [Console]::Error.WriteLine($_.Exception.Message)
    exit 2
}
if ($Json) { $r | ConvertTo-Json -Depth 4 } else { Show-CsFaceitReport $r }
exit @{ pass = 0; fail = 1; incomplete = 3 }[$r.Verdict]
