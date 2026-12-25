#requires -Version 5.1
<#
  Read-only hardware report: processor layout, graphics, displays, memory speed, storage, network, and the power profile that fits.
    Hardware.ps1               print it
    Hardware.ps1 -Interrupts   also list how the GPU and network adapters interrupt the CPU
#>
[CmdletBinding()]
param([switch]$Interrupts)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
Show-CsHardwareReport
if ($Interrupts) { Show-CsInterruptReport }
