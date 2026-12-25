#requires -Version 5.1
#requires -RunAsAdministrator
<# Undoes every run of this tool, newest first, or only the run of -BackupFile. Backups are checked before use.
   Removed apps are not reinstalled. Exit code 1: something could not be restored yet; it stays in its backup. #>
[CmdletBinding()]
param([string]$BackupFile)
Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot '..\src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
$r = if ($BackupFile) { Invoke-CsRestore -BackupFile $BackupFile } else { Invoke-CsRestore }
if ($r.Left -or $r.Skipped) { exit 1 }
