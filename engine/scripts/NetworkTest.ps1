#requires -Version 5.1
<#
  Measures the connection: latency, jitter, packet loss, DNS, route, path MTU. Changes nothing. How to read it: docs\NETWORK.md.
    NetworkTest.ps1                                  about 40 seconds
    NetworkTest.ps1 -WhileLoading                    also measure while you download something big (bufferbloat)
    NetworkTest.ps1 -Steam                           also ping the nearest Valve relays (asks Valve's public API for the list)
    NetworkTest.ps1 -Target 203.0.113.5              one more address to ping, for example your FACEIT server
    NetworkTest.ps1 -Json                            print JSON only. It holds local addresses: look at it before you share it
    NetworkTest.ps1 -Monitor 30 -Csv ping.csv        log every ping for 30 minutes to a new file
#>
[CmdletBinding(DefaultParameterSetName = 'Test')]
param(
    [Parameter(ParameterSetName = 'Test')][ValidateRange(10, 5000)][int]$Rounds = 120,
    [Parameter(ParameterSetName = 'Test')][string[]]$Target,
    [Parameter(ParameterSetName = 'Test')][switch]$Steam,
    [Parameter(ParameterSetName = 'Test')][switch]$WhileLoading,
    [Parameter(ParameterSetName = 'Monitor', Mandatory)][ValidateRange(0.05, 1440)][double]$Monitor,
    [Parameter(ParameterSetName = 'Monitor', Mandatory)][string]$Csv,
    [switch]$Json
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
$ErrorActionPreference = 'Stop'   # a refused parameter has to end in exit code 1
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($Monitor) {
    if (-not $Json) { Write-Host "  Measuring for $Monitor minute(s). Stop with Ctrl+C; the file keeps what was measured." }
    $r = @(Start-CsNetworkMonitor -Minutes $Monitor -Path $Csv)
    if ($Json) { ConvertTo-Json -InputObject $r -Depth 4 } else { Show-CsLatency $r; Write-Host "  Written to $Csv" }
    return
}
$names = @($Target -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })   # "powershell -File" passes "a,b" as one text
if (-not $Json) { Write-Host '  Measuring, about 40 seconds. For a fair result close downloads and streams first.' }
$r = Test-CsNetwork -Rounds $Rounds -Target $names -Steam:$Steam -WhileLoading:$WhileLoading
if ($Json) { ConvertTo-Json -InputObject $r -Depth 6 } else { Show-CsNetworkTest $r }
