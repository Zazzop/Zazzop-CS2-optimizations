#requires -Version 5.1
<#
  Run this after a run and a restart. Read-only: FACEIT readiness, services, network, audio, graphics, devices, Windows Update,
  errors since the last start, backups, and which changes something else has put back. Without administrator rights some checks are skipped.
    HealthCheck.ps1           print the result
    HealthCheck.ps1 -Json     print it as JSON instead
  Exit code 0: healthy (there can be warnings). 1: problems.
#>
[CmdletBinding()]
param([switch]$Json)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
$r = Get-CsHealth
if ($Json) { $r | ConvertTo-Json -Depth 4 } else { Show-CsHealth $r }
if ($r.Verdict -ne 'healthy') { exit 1 }
