#requires -Version 5.1
<# Registry tweaks: telemetry, suggestions, Search box, Widgets, Recall, Game Bar recording, Game Mode, mouse acceleration, Sticky Keys prompt, active hours, looks.
   -Extended adds svchost grouping, crash reports off, background Store apps off, OneDrive sync off and SystemResponsiveness. #>
[CmdletBinding()]
param([switch]$Extended, [switch]$KeepOneDrive, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = Invoke-CsRun -Steps Tweaks -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
