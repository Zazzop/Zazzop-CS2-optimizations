#requires -Version 5.1
<#
  Read-only report: process count, RAM, hardware, graphics, displays, startup apps, network adapters, FACEIT readiness.
    Audit.ps1                                          print it
    Audit.ps1 -Html -Json [-OutputFolder <folder>]     also save report files (default: Desktop)
    Audit.ps1 -Compare before.json [-With after.json]  compare a saved report with this PC now, or with a second report
    Audit.ps1 -Save before                             measure the background load for a minute and store it (reboot and wait 5 minutes first)
    Audit.ps1 -Compare before,after                    print two of those measurements side by side
#>
[CmdletBinding(DefaultParameterSetName = 'Report')]
param(
    [Parameter(ParameterSetName = 'Report')][switch]$Html,
    [Parameter(ParameterSetName = 'Report')][switch]$Json,
    [Parameter(ParameterSetName = 'Report')][string]$OutputFolder,
    [Parameter(ParameterSetName = 'Compare', Mandatory)][string[]]$Compare,
    [Parameter(ParameterSetName = 'Compare')][string]$With,
    [Parameter(ParameterSetName = 'Save', Mandatory)][string]$Save,
    [Parameter(ParameterSetName = 'Save')][int]$Windows = 12,
    [Parameter(ParameterSetName = 'Save')][int]$Seconds = 5
)
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($Save) { Save-CsSnapshot -Name $Save -Windows $Windows -Seconds $Seconds }
elseif ($Compare -like '*.json') {
    # A report file. Names of measurements have no dot, so the two cannot be mixed up.
    if ($Compare.Count -ne 1) { throw 'Give the second report with -With: -Compare before.json -With after.json' }
    $PSBoundParameters['Compare'] = $Compare[0]
    Get-CsAudit @PSBoundParameters
}
elseif ($Compare) {
    $names = @($Compare -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })   # "powershell -File" passes "a,b" as one text
    if ($With -or $names.Count -ne 2) { throw 'Give two names (-Compare before,after) or a report file (-Compare before.json)' }
    Compare-CsSnapshot -Before $names[0] -After $names[1]
}
else { Get-CsAudit @PSBoundParameters }
