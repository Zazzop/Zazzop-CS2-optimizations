#requires -Version 5.1
# Zazzop CS2 Optimizations: loads the engine and the modules. See docs/ARCHITECTURE.md.
#  * A step only reads the PC and returns the changes it wants. The engine checks every change against the FACEIT
#    guard, writes the old values to a backup, and only then changes anything.
#  * An error is counted and shown, never swallowed. One failing change, step or backup does not stop the others.

Set-StrictMode -Version 2
# Without this, a refused write is a "non-terminating" error on a normal PC (the default there is Continue): catch
# never runs and the change counts as done. Cmdlets that live in other script modules (network, tasks,
# Defender) do not see this variable, so those calls also pass -ErrorAction themselves.
$ErrorActionPreference = 'Stop'

# A 32-bit PowerShell sees other registry keys: backups would hold wrong values, and Restore would write to the wrong place.
if ([Environment]::Is64BitOperatingSystem -and -not [Environment]::Is64BitProcess) { throw 'This is the 32-bit Windows PowerShell. Use the 64-bit one (not "x86").' }

$script:ToolName    = 'Zazzop CS2 Optimizations'
$script:RepoRoot    = Split-Path -Parent $PSScriptRoot
$script:BackupDir   = Join-Path $env:ProgramData 'Zazzop-CS2'
$script:UserDir     = Join-Path $env:LOCALAPPDATA 'Zazzop-CS2'
$script:Preview     = $false
$script:StopFile    = ''
$script:RestorePointText = ''
$script:HwCache     = @{}
$script:Tiers       = @('Safe', 'Aggressive', 'Extreme')
$script:ChangeTypes = [ordered]@{}
$script:Steps       = @{}
$script:Restorables = New-Object System.Collections.ArrayList
$script:SidAdmins   = New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-32-544'
$script:SidSystem   = New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-18'

# Core first: the modules register their steps and kinds of changes with it. Order inside a folder does not matter.
foreach ($folder in 'src\Core', 'src\Detection', 'src\Validation', 'src\Backup', 'src\Restore', 'src\Audit', 'src\UI', 'modules') {
    $dir = Join-Path $script:RepoRoot $folder
    if (-not (Test-Path -LiteralPath $dir)) { throw "$folder is missing: download the project again." }
    foreach ($file in @(Get-ChildItem -LiteralPath $dir -Recurse -File -Filter '*.ps1' | Sort-Object FullName)) { . $file.FullName }
}

Export-ModuleMember -Function *-Cs*
