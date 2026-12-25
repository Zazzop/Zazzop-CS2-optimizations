#requires -Version 5.1
#requires -RunAsAdministrator
<# Undoes every CS-FPS-OS run (newest first). Backups are checked before use. Removed apps are not reinstalled.
   -Retired undoes only what older versions changed and this version no longer does.
   Exit code 1 means that something could not be restored yet; it stays in its backup. #>
[CmdletBinding()]
param([string]$BackupFile, [switch]$Retired)
Import-Module (Join-Path $PSScriptRoot '..\src\CSFPSOS.psm1') -Force -DisableNameChecking
$r = if ($BackupFile) { Invoke-CsRestore -BackupFile $BackupFile -Retired:$Retired } else { Invoke-CsRestore -Retired:$Retired }
if ($r.Left -or $r.Skipped) { exit 1 }
