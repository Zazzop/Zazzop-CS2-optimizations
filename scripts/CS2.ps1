#requires -Version 5.1
<# cs2.exe: high-performance GPU (for PCs with two GPUs). -Extended adds fullscreen optimizations off.
   -DefenderExclusion also excludes the CS2 folder from Defender (security trade-off, see README). #>
[CmdletBinding()]
param([switch]$Extended, [switch]$DefenderExclusion, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = Invoke-CsRun -Steps CS2 -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
