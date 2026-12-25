#requires -Version 5.1
<#
  DNS servers. They matter for lookups and logins, not for the ping in a match.
    Dns.ps1 -Test                           compare the current servers with Cloudflare, Google and Quad9 (read-only)
    Dns.ps1 -Set Cloudflare -Preview        show what would change
    Dns.ps1 -Set Cloudflare                 also Google, Quad9, or addresses: -Set 192.168.1.10,fd00::10
    Dns.ps1 -Set Automatic                  back to the servers of the router
    Dns.ps1 -FlushCache                     empty the DNS cache of Windows
  -Set needs administrator rights and writes a backup: scripts\Restore.ps1 puts the old servers back.
#>
[CmdletBinding(DefaultParameterSetName = 'Test')]
param(
    [Parameter(ParameterSetName = 'Test')][switch]$Test,
    [Parameter(ParameterSetName = 'Test')][ValidateRange(1, 50)][int]$Rounds = 6,
    [Parameter(ParameterSetName = 'Test')][switch]$Json,
    [Parameter(ParameterSetName = 'Set', Mandatory)][string[]]$Set,
    [Parameter(ParameterSetName = 'Set')][switch]$Preview,
    [Parameter(ParameterSetName = 'Flush', Mandatory)][switch]$FlushCache
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
$ErrorActionPreference = 'Stop'   # a refused parameter has to end in exit code 1
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($FlushCache) { Clear-CsDnsCache; return }
if ($Set) {
    $r = Invoke-CsRun -Steps Dns -Options @{ Dns = $Set } -Preview:$Preview
    if ($r.Failed -or $r.FailedSteps.Count) { exit 1 }
    if ($r.FaceitWorse.Count) { exit 2 }
    return
}
if (-not $Json -and -not $Test) { Write-Host '  No action given: running the test. Nothing is changed.' }
$r = Test-CsDns -Rounds $Rounds
if ($Json) { ConvertTo-Json -InputObject $r -Depth 4 } else { Show-CsDnsTest $r }
