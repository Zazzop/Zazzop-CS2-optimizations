#requires -Version 5.1
<#
  Graphics report: GPUs, driver, PCIe link, Resizable BAR, display connection, shader caches, guidance. Read-only.
    Gpu.ps1 [-Json]
    Gpu.ps1 -Bottleneck [-Seconds 60] [-Json]   start it, go back to CS2 and play: says what limits the frame rate
#>
[CmdletBinding()]
param([switch]$Bottleneck, [ValidateRange(20, 600)][int]$Seconds = 60, [switch]$Json)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($Bottleneck) {
    if (-not $Json) { Write-Host "  Measuring for $Seconds seconds. Go back to CS2 and play." }
    $r = Get-CsBottleneck -Seconds $Seconds
    if ($Json) { $r | ConvertTo-Json } else { Show-CsBottleneck $r }
}
elseif ($Json) { Get-CsGpuDetails | ConvertTo-Json -Depth 5 }
else { Show-CsGpuDetails }
