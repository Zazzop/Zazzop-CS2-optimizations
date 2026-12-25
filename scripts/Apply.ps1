#requires -Version 5.1
<#
  Applies a profile, or single steps of it. Shows nothing beforehand: run Preview.ps1 with the same parameters first.
    Apply.ps1                                              Safe Competitive
    Apply.ps1 -Profile AggressiveCompetitive -KeepOneDrive
    Apply.ps1 -Profile SafeCompetitive -Steps Network,GPU  only these steps
  Exit code 1: a change failed. Exit code 2: a FACEIT check got worse.
#>
[CmdletBinding()]
param(
    [ValidateSet('SafeCompetitive', 'AggressiveCompetitive', 'ExtremeExperimental')][Alias('Profile')][string]$ProfileName = 'SafeCompetitive',
    [string[]]$Steps,
    [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$KeepOneDrive, [string[]]$KeepStartup, [string[]]$KeepService,
    [switch]$DefenderExclusion, [switch]$Hags, [switch]$QosDscp, [switch]$NoFullscreenOptimizations, [switch]$ResetTcp, [switch]$PreferWifi5GHz,
    [ValidateSet('Auto', 'LowLatency', 'MaxPerformance', 'Balanced', 'AmdX3D', 'IntelHybrid', 'None')][string]$PowerProfile, [switch]$PowerPlanOnLaptop, [switch]$ResetCpuTweaks,
    [switch]$Preview
)
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
$options = @{}
foreach ($k in $PSBoundParameters.Keys) { if ($k -notin 'ProfileName', 'Steps', 'Preview', 'Verbose') { $options[$k] = $PSBoundParameters[$k] } }
$names = @($Steps -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })   # "powershell -File" passes "a,b" as one text
$only = @{}; if ($PSBoundParameters.ContainsKey('Steps')) { $only['Steps'] = $names }
$r = Invoke-CsRun -Profile $ProfileName @only -Options $options -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
if ($r.FaceitWorse.Count) { exit 2 }
exit 0   # a program that ran in between may have left another exit code
