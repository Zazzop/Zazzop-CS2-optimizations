#requires -Version 5.1
<#
  Read-only report: process count, RAM, hardware, graphics, displays, startup apps, network adapters, FACEIT readiness.
    Audit.ps1                                          print it
    Audit.ps1 -Html -Json [-OutputFolder <folder>]     also save report files (default: Desktop)
    Audit.ps1 -Compare before.json [-With after.json]  compare a saved report with this PC now, or with a second report
  To measure the background load or CS2 use the app: cs2opt benchmark.
#>
[CmdletBinding(DefaultParameterSetName = 'Report')]
param(
    [Parameter(ParameterSetName = 'Report')][switch]$Html,
    [Parameter(ParameterSetName = 'Report')][switch]$Json,
    [Parameter(ParameterSetName = 'Report')][string]$OutputFolder,
    [Parameter(ParameterSetName = 'Compare', Mandatory)][string[]]$Compare,
    [Parameter(ParameterSetName = 'Compare')][string]$With
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($Compare) {
    if (-not ($Compare -like '*.json')) { throw 'Give a report file: -Compare before.json. Measurements are compared by the app: cs2opt benchmark compare' }
    if ($Compare.Count -ne 1) { throw 'Give the second report with -With: -Compare before.json -With after.json' }
    $PSBoundParameters['Compare'] = $Compare[0]
}
Get-CsAudit @PSBoundParameters
