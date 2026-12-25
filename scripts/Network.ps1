#requires -Version 5.1
<# Network adapters: energy saving off, RSS on, discovery bindings, file sharing and NetBIOS off.
   -Extended adds interrupt moderation off and DSCP 46 for cs2.exe. #>
[CmdletBinding()]
param([switch]$Extended, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = Invoke-CsRun -Steps Network -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
