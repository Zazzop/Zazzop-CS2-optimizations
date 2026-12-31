#requires -Version 5.1
<#
  Started by cs2opt.exe, not by hand: use the files in .\scripts for that.
  -Request: Base64 (UTF-16) of a JSON object with "call", "id" and what the call needs, see src\Core\Bridge.ps1.
  The answer is the last line: "cs2opt-answer:<id>:" and Base64 (UTF-8) of {"ok":true,"result":...} or {"ok":false,"error":"..."}.
  Base64, because this output passes through the code page of the console, and because status text of the engine or of a
  Windows program can never be mistaken for a part of the answer.
#>
[CmdletBinding()]
param([Parameter(Mandatory)][string]$Request)
# Not from Documents: every program of the user can put a module there, and here it could run as administrator.
# PowerShell 7 as parent process would pass on its own module folders too, and those modules do not load here.
$env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$utf8 = New-Object System.Text.UTF8Encoding $false
try { [Console]::OutputEncoding = $utf8 } catch { Write-Verbose 'No console: only the status text can look wrong, the answer is ASCII' }

$id = ''
try {
    $r = [System.Text.Encoding]::Unicode.GetString([Convert]::FromBase64String($Request)) | ConvertFrom-Json
    $id = "$($r.id)"
    Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot 'ZazzopCS2.psm1'))) -Force -DisableNameChecking
    $answer = @{ ok = $true; result = (Invoke-CsBridge $r) }
} catch {
    $answer = @{ ok = $false; error = $_.Exception.GetBaseException().Message; at = "$($_.InvocationInfo.ScriptName | Split-Path -Leaf -ErrorAction SilentlyContinue):$($_.InvocationInfo.ScriptLineNumber)" }
}
$json = $answer | ConvertTo-Json -Depth 12 -Compress
[Console]::Out.WriteLine("`ncs2opt-answer:${id}:" + [Convert]::ToBase64String($utf8.GetBytes($json)))
[Console]::Out.Flush()
exit 0   # a program that ran in between may have left another exit code
