#requires -Version 5.1
<# Disables telemetry scheduled tasks and startup apps from the Run keys and Startup folders (keeps game, voice, drivers, peripherals, security/VPN and OEM tools).
   -KeepStartup 'Spotify,Notion' keeps more. -Extended adds the crash report, device census and OneDrive tasks. #>
[CmdletBinding()]
param([switch]$Extended, [switch]$KeepOneDrive, [string[]]$KeepStartup, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = Invoke-CsRun -Steps Tasks -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
