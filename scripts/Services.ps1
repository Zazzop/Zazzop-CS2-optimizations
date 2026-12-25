#requires -Version 5.1
<# Disables services a CS2 PC does not need. Printer / Bluetooth / Wi-Fi / laptop / touch / Xbox pad / domain groups stay on when this PC needs them.
   -Extended adds Search indexing, SysMain, crash reports, diagnostics, clipboard history, Night light / Phone Link and smart cards. -Preview shows the plan without changing anything. #>
[CmdletBinding()]
param([switch]$Extended, [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = Invoke-CsRun -Steps Services -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
