#requires -Version 5.1
<#
  The menu. Reading works without administrator rights; it asks for them when a change needs them.
    right-click > Run with PowerShell, or: powershell -ExecutionPolicy Bypass -File Zazzop-CS2-optimizations.ps1
  -Open 9.4 presses these keys first.
#>
[CmdletBinding()] param([ValidatePattern('^[0-9.]*$')][string]$Open)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
$ErrorActionPreference = 'Stop'
if ($PSVersionTable.PSEdition -eq 'Core') {
    Write-Host '  This needs Windows PowerShell 5.1, not PowerShell 7: powershell -ExecutionPolicy Bypass -File Zazzop-CS2-optimizations.ps1' -ForegroundColor Yellow
    exit 3
}
try {
    Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot 'src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
    Show-CsMenu -MenuScript $PSCommandPath -Open $Open
    exit 0
} catch {
    Write-Host "`n  The menu stopped: $($_.Exception.Message)" -ForegroundColor Red
    Write-Host '  If files are missing, extract the whole ZIP or download it again.'
    if (-not [Console]::IsInputRedirected) { [void](Read-Host '  Press Enter to close') }
    exit 1
}
