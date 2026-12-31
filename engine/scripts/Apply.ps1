#requires -Version 5.1
<#
  Applies a profile, or single steps of it. Shows nothing beforehand: run Preview.ps1 with the same parameters first.
    Apply.ps1                                              Safe Competitive
    Apply.ps1 -Profile AggressiveCompetitive -KeepOneDrive
    Apply.ps1 -Profile SafeCompetitive -Steps Network,GPU  only these steps
  -Ignore Edition,Windows,Architecture,Disk,Update,Games  goes on although this check refuses the PC. For test machines.
  Exit code 3: this PC or this window is refused. Exit code 1: a change failed. Exit code 2: a FACEIT check got worse.
#>
[CmdletBinding()]
param(
    [ValidateSet('SafeCompetitive', 'AggressiveCompetitive', 'ExtremeExperimental')][Alias('Profile')][string]$ProfileName = 'SafeCompetitive',
    [string[]]$Steps,
    [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$KeepOneDrive, [string[]]$KeepStartup, [string[]]$KeepService,
    [switch]$DefenderExclusion, [switch]$Hags, [switch]$QosDscp, [switch]$NoFullscreenOptimizations, [switch]$ResetTcp, [switch]$PreferWifi5GHz,
    [ValidateSet('Auto', 'LowLatency', 'MaxPerformance', 'Balanced', 'AmdX3D', 'IntelHybrid', 'WindowsBalanced', 'None')][string]$PowerProfile, [switch]$PowerPlanOnLaptop, [switch]$ResetCpuTweaks,
    [string[]]$Ignore,
    [switch]$Preview
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if (-not $Preview) {
    $skip = @($Ignore -split ',' | ForEach-Object { $_.Trim() })
    $refused = @(Test-CsPrerequisites | Where-Object { $_.Status -eq 'fail' -and ($skip -notcontains $_.Id -or $_.Id -in 'Process', 'Admin') })
    if ($refused.Count) { Write-Host '  Nothing was changed:' -ForegroundColor Yellow; foreach ($c in $refused) { Show-CsCheck $c }; exit 3 }
}
$options = @{}
foreach ($k in $PSBoundParameters.Keys) { if ($k -notin 'ProfileName', 'Steps', 'Preview', 'Ignore', 'Verbose') { $options[$k] = $PSBoundParameters[$k] } }
$names = @($Steps -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })   # "powershell -File" passes "a,b" as one text
$only = @{}; if ($PSBoundParameters.ContainsKey('Steps')) { $only['Steps'] = $names }
$r = Invoke-CsRun -Profile $ProfileName @only -Options $options -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
if ($r.FaceitWorse.Count) { exit 2 }
exit 0   # a program that ran in between may have left another exit code
