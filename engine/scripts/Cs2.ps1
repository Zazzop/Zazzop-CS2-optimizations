#requires -Version 5.1
<#
  Counter-Strike 2: what is installed, checks, config backups. Works without administrator rights.
    Cs2.ps1 [-Json]                 report and checks, read-only; names no Steam account
    Cs2.ps1 -LaunchOptions          shows and judges the launch options, prints the line to paste
    Cs2.ps1 -BackupConfig           copies the CS2 config files into a new folder
    Cs2.ps1 -ListBackups
    Cs2.ps1 -RestoreConfig <name>   puts a backup back, after a backup of the present state
    Cs2.ps1 -InstallTemplate        puts zazzop_competitive.cfg next to autoexec.cfg; replaces nothing
#>
[CmdletBinding(DefaultParameterSetName = 'Report')]
param(
    [Parameter(ParameterSetName = 'Report')][switch]$Json,
    [Parameter(ParameterSetName = 'Launch', Mandatory)][switch]$LaunchOptions,
    [Parameter(ParameterSetName = 'Backup', Mandatory)][switch]$BackupConfig,
    [Parameter(ParameterSetName = 'List', Mandatory)][switch]$ListBackups,
    [Parameter(ParameterSetName = 'Restore', Mandatory)][string]$RestoreConfig,
    [Parameter(ParameterSetName = 'Template', Mandatory)][switch]$InstallTemplate
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
if ($LaunchOptions) { Show-CsLaunchOptions }
elseif ($BackupConfig) { [void](Backup-CsCs2Config) }
elseif ($ListBackups) {
    $list = @(Get-CsCs2ConfigBackups)
    if ($list.Count) { $list | Format-Table -AutoSize | Out-Host } else { Write-Host '  No config backup yet: Cs2.ps1 -BackupConfig' }
}
elseif ($RestoreConfig) { Restore-CsCs2Config -Name $RestoreConfig }
elseif ($InstallTemplate) { Install-CsCs2Template }
elseif ($Json) { $info = Get-CsCs2Info; [pscustomobject]@{ Info = $info; Checks = @(Get-CsCs2Checks $info) } | ConvertTo-Json -Depth 6 }
else { Show-CsCs2Report }
