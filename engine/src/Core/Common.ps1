# Output and small helpers.

function Write-Step([string]$Text) { Write-Host "`n== $Text" -ForegroundColor Cyan }

function Write-Ok([string]$Text)   { if ($script:Preview) { Write-Host "  [~] would: $Text" -ForegroundColor Magenta } else { Write-Host "  [+] $Text" -ForegroundColor Green } }

function Write-Skip([string]$Text) { Write-Host "  [-] $Text" -ForegroundColor DarkGray }

function Write-Bad([string]$Text)  { Write-Host "  [!] $Text" -ForegroundColor Yellow }

# The message of the error itself, without PowerShell's "Exception calling ..." around it.
function Get-CsErrorText($ErrorItem) { $ErrorItem.Exception.GetBaseException().Message.Trim().Split("`n")[0].Trim() }

# Case-insensitive match that does not depend on the user's culture. With -match, a Turkish
# (tr-TR) system lowercases "FACEIT" to a word with a dotless i and the pattern "faceit" never matches.
function Test-CsMatch([string]$Text, [string]$Pattern) {
    [regex]::IsMatch($Text, $Pattern, [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant')
}

function Test-CsAdmin {
    ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
        [Security.Principal.WindowsBuiltInRole]::Administrator)
}

# Windows PowerShell 5.1 turns redirected stderr of a program into a terminating error under 'Stop'.
function Invoke-CsNative([string]$File, [string[]]$Arguments) {
    $ErrorActionPreference = 'Continue'
    & $File @Arguments 2>$null
}

# HKCU tweaks land in the profile of the account that runs the script. When a standard user
# elevates with someone else's admin password, that is the wrong profile.
function Get-CsUserMismatch {
    try {
        $sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $shell = Get-CimInstance Win32_Process -Filter "Name='explorer.exe' AND SessionId=$([Diagnostics.Process]::GetCurrentProcess().SessionId)" -ErrorAction Stop | Select-Object -First 1
        if (-not $shell) { return $null }
        $owner = Invoke-CimMethod -InputObject $shell -MethodName GetOwnerSid -ErrorAction Stop
        if ($owner.Sid -and $owner.Sid -ne $sid) {
            $o = Invoke-CimMethod -InputObject $shell -MethodName GetOwner -ErrorAction Stop
            return "$($o.Domain)\$($o.User)"
        }
    } catch { Write-Verbose "User check skipped: $($_.Exception.Message)" }
    $null
}

# Nothing when it does not exist. Any other error is passed on, so that it is not mistaken for "gone".
function Get-CsIfExists([scriptblock]$Get) {
    try { & $Get } catch { if ($_.CategoryInfo.Category -ne 'ObjectNotFound') { throw } }
}

function Write-CsDuration([string]$What, [double]$Total, [double]$Read) {
    $detail = if ($Read) { ' (reading {0:N1} s)' -f $Read } else { '' }
    Write-Host ("  time: {0} {1:N1} s{2}" -f $What, $Total, $detail) -ForegroundColor DarkGray
}

# Starts a program and waits at most two minutes for it.
function Start-CsAndWait([string]$File, [string]$Arguments) {
    $proc = Start-Process -FilePath $File -ArgumentList $Arguments -PassThru -WindowStyle Hidden -ErrorAction Stop
    if (-not $proc.WaitForExit(120000)) { Write-Bad "$(Split-Path $File -Leaf) is still busy after 2 minutes: going on without it" }
}

# Middle value, or nothing without values.
function Get-CsMedian([double[]]$Values) {
    $v = @($Values | Sort-Object)
    if (-not $v.Count) { return $null }
    $half = [int][math]::Floor($v.Count / 2)
    if ($v.Count % 2) { $v[$half] } else { ($v[$half - 1] + $v[$half]) / 2 }
}
