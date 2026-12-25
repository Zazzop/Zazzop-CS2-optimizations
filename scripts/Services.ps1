#requires -Version 5.1
<#
  Read-only report: what this PC has, how it is classified, and what each profile would do with it.
    Services.ps1                              services by category, with the reason and who depends on them
    Services.ps1 -Show Tasks                  scheduled tasks
    Services.ps1 -Show Apps                   Store and built-in apps (all users only with administrator rights)
    Services.ps1 -Show Features               optional Windows features; capabilities need administrator rights
    Services.ps1 -Category Unknown,Optional   only these categories (kinds for apps and features)
    Services.ps1 -Json                        the same as JSON, for scripts
  The -Keep switches are those of Apply.ps1: give the same ones to see the same decisions.
#>
[CmdletBinding()]
param(
    [ValidateSet('Services', 'Tasks', 'Apps', 'Features')][string]$Show = 'Services',
    [string[]]$Category,
    [switch]$Json,
    [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$KeepOneDrive, [string[]]$KeepService
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
$options = @{}
foreach ($k in $PSBoundParameters.Keys) { if ($k -like 'Keep*') { $options[$k] = $PSBoundParameters[$k] } }
$rows = @(Get-CsDebloatReport -Show $Show -Category $Category -Options $options)
if ($Json) { ConvertTo-Json -InputObject $rows -Depth 4 } else { Show-CsDebloatReport -Show $Show -Rows $rows }
