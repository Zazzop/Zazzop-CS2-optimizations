#requires -Version 5.1
<# GPU report (read-only). -Hags also turns on hardware-accelerated GPU scheduling if the GPU and driver support it (needs a reboot). #>
[CmdletBinding()]
param([switch]$Hags, [switch]$Preview)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
# Without an opt-in switch there is nothing to change, so no admin rights, backup or restore point.
if (-not ($Hags -or $Preview)) { Show-CsGpuReport; return }
$r = Invoke-CsRun -Steps Gpu -Options $PSBoundParameters -Preview:$Preview
if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
