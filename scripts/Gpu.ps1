#requires -Version 5.1
<#
  Graphics report: GPUs, driver, PCIe link, Resizable BAR, display connection, shader caches, guidance. Read-only.
    Gpu.ps1 [-Json]
    Gpu.ps1 -Bottleneck [-Seconds 60] [-Json]   start it, go back to CS2 and play: says what limits the frame rate
#>
[CmdletBinding()]
param([switch]$Bottleneck, [ValidateRange(20, 600)][int]$Seconds = 60, [switch]$Json)
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($Bottleneck) {
    if (-not $Json) { Write-Host "  Measuring for $Seconds seconds. Go back to CS2 and play." }
    $r = Get-CsBottleneck -Seconds $Seconds
    if ($Json) { $r | ConvertTo-Json } else { Show-CsBottleneck $r }
}
elseif ($Json) { Get-CsGpuDetails | ConvertTo-Json -Depth 5 }
else { Show-CsGpuDetails }
