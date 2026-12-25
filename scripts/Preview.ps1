#requires -Version 5.1
<# Shows every change Apply.ps1 would make with the same parameters. Changes nothing, works without administrator rights. #>
[CmdletBinding()]
param(
    [ValidateSet('SafeCompetitive', 'AggressiveCompetitive', 'ExtremeExperimental')][Alias('Profile')][string]$ProfileName = 'SafeCompetitive',
    [string[]]$Steps,
    [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$KeepOneDrive, [string[]]$KeepStartup, [string[]]$KeepService,
    [switch]$DefenderExclusion, [switch]$Hags, [switch]$QosDscp, [switch]$NoFullscreenOptimizations, [switch]$ResetTcp, [switch]$PreferWifi5GHz,
    [ValidateSet('Auto', 'LowLatency', 'MaxPerformance', 'Balanced', 'AmdX3D', 'IntelHybrid', 'WindowsBalanced', 'None')][string]$PowerProfile, [switch]$PowerPlanOnLaptop, [switch]$ResetCpuTweaks
)
& (Join-Path $PSScriptRoot 'Apply.ps1') @PSBoundParameters -Preview
exit $LASTEXITCODE
