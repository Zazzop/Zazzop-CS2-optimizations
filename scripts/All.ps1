#requires -Version 5.1
<# Runs every step: Services, Tweaks, Tasks, Network, CS2, Gpu (report only unless -Hags), then Apps. -Preview shows the whole plan without changing anything.
   -Extended adds the unproven or feature-costing changes (see README "Default and Extended"). -KeepStartup 'Spotify,Notion' keeps those startup apps.
   Exit code 1 means that a change failed. #>
[CmdletBinding()]
param([switch]$Extended, [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$KeepOneDrive, [string[]]$KeepStartup, [switch]$DefenderExclusion, [switch]$Hags, [switch]$SkipApps, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$steps = @('Services', 'Tweaks', 'Tasks', 'Network', 'CS2', 'Gpu')
if (-not $SkipApps) { $steps += 'Apps' }
$r = Invoke-CsRun -Steps $steps -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
