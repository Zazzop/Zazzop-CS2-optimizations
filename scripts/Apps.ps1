#requires -Version 5.1
<# Removes about 30 built-in apps for all users. NOT undone by Restore.
   -Extended also uninstalls OneDrive, Xbox Game Bar (not on dual-CCD X3D CPUs) and apps that can hold your own data. #>
[CmdletBinding()]
param([switch]$Extended, [switch]$KeepOneDrive, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = Invoke-CsRun -Steps Apps -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
