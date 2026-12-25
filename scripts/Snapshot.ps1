#requires -Version 5.1

<#
.SYNOPSIS
  Records how Windows is configured and compares two records. Changes nothing. Not a backup: Restore does not use it.
.DESCRIPTION
  Records how Windows is configured, so that you can see later what changed: services and start types, scheduled tasks, startup
  apps, the registry values this tool knows, network adapter settings, DNS, power plan, installed apps, and as administrator
  also Windows features. Changes nothing. The file holds no computer or user name and no address.
    Snapshot.ps1 [-Name before]          save one (default name: date and time)
    Snapshot.ps1 -Compare before         what is different now
    Snapshot.ps1 -Compare before,after   what differs between two
    Snapshot.ps1 -List

  This is a record to read, not a backup. Restore.ps1 does not use it: it works from the backups that Apply.ps1 writes to
  %ProgramData%\Zazzop-CS2, a folder that only administrators can change.
#>
[CmdletBinding(DefaultParameterSetName = 'Save')]
param(
    [Parameter(ParameterSetName = 'Save')][string]$Name,
    [Parameter(ParameterSetName = 'Compare', Mandatory)][string[]]$Compare,
    [Parameter(ParameterSetName = 'List', Mandatory)][switch]$List
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($List) { Show-CsStateList }
elseif ($Compare) {
    $names = @($Compare -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })   # "powershell -File" passes "a,b" as one text
    if ($names.Count -lt 1 -or $names.Count -gt 2) { throw 'Give one name (compared with now) or two: before,after' }
    if ($names.Count -eq 2) { Compare-CsStateSnapshot -Before $names[0] -After $names[1] } else { Compare-CsStateSnapshot -Before $names[0] }
}
elseif ($Name) { [void](Save-CsStateSnapshot -Name $Name) }
else { [void](Save-CsStateSnapshot) }
