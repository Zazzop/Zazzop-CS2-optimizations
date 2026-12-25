#requires -Version 5.1
<#
  Shows the power plans, the values of the active one, and which profile fits this CPU. Read-only without -Set.
    PowerPlan.ps1                                   show
    PowerPlan.ps1 -Set Auto -Preview                what the fitting profile would change
    PowerPlan.ps1 -Set LowLatency                   apply it, with backup (administrator rights needed)
    PowerPlan.ps1 -Set Auto -PowerPlanOnLaptop      the same on a laptop; only plugged-in values change
  Restore.ps1 brings the old plan back and deletes the plan of this tool.
  Exit code 1: a change failed. Exit code 2: a FACEIT check got worse.
#>
[CmdletBinding()]
param(
    [ValidateSet('Auto', 'LowLatency', 'MaxPerformance', 'Balanced', 'AmdX3D', 'IntelHybrid', 'WindowsBalanced')][string]$Set,
    [ValidateSet('Safe', 'Aggressive', 'Extreme')][string]$Tier = 'Safe',
    [switch]$PowerPlanOnLaptop,
    [switch]$Preview
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
$options = @{ Tier = $Tier; PowerPlanOnLaptop = [bool]$PowerPlanOnLaptop }
if (-not $Set) { Show-CsPowerReport -Options $options; return }
$options['PowerProfile'] = $Set
$r = Invoke-CsRun -Steps PowerPlan -Options $options -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
if ($r.FaceitWorse.Count) { exit 2 }
exit 0
