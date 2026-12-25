# Questions to the user. Everything that asks goes through Read-CsLine.

# $null when there is nobody to answer (input redirected and used up): callers treat that as "no" or "leave".
function Read-CsLine([string]$Text) {
    try {
        if ([Console]::IsInputRedirected) {
            Write-Host "${Text}: " -NoNewline
            $line = [Console]::In.ReadLine()
            Write-Host "$line"
        } else { $line = Read-Host $Text }
    } catch { Write-Verbose "No input: $($_.Exception.Message)"; return $null }
    if ($null -eq $line) { return $null }
    $line.Trim()
}

# Upper and lower case do not matter, in any Windows language (Turkish has two kinds of i).
function Test-CsWord([string]$Answer, [string]$Word) { [string]::Equals("$Answer".Trim(), $Word, [StringComparison]::OrdinalIgnoreCase) }

function Confirm-CsWord([string]$Question, [string]$Word = 'Y') { Test-CsWord (Read-CsLine "  $Question Type $Word to go on, anything else stops") $Word }

function Confirm-CsYes([string]$Question) { $a = Read-CsLine "  $Question [y/N]"; (Test-CsWord $a 'y') -or (Test-CsWord $a 'yes') }

function Show-CsProfileCosts($RunProfile) {
    Write-Host "`n  $($RunProfile.Title)" -ForegroundColor White
    Write-Host "  $($RunProfile.Summary)"
    if (-not @($RunProfile.Costs).Count) { Write-Host '  Costs: nothing you are likely to notice' -ForegroundColor DarkGray; return }
    Write-Host '  Costs:'
    foreach ($c in $RunProfile.Costs) { Write-Host "    - $c" -ForegroundColor Yellow }
}

# Returns the profile, or nothing when the user leaves. Enter takes the first one, which is the mildest.
function Read-CsProfile {
    $all = @(Get-CsRunProfile)
    Write-Host ''
    for ($i = 0; $i -lt $all.Count; $i++) { Write-Host "  [$($i + 1)] $($all[$i].Title)$(if (-not $i) { ' (recommended)' })" }
    Write-Host '  [0] Back'
    for ($try = 0; $try -lt 5; $try++) {
        $a = Read-CsLine '  Profile [1]'
        if ($null -eq $a -or $a -eq '0') { return }
        if ($a -eq '') { $a = '1' }
        if ($a -match '^[0-9]$' -and [int]$a -le $all.Count) { return $all[[int]$a - 1] }
        Write-Bad "Type a number from 0 to $($all.Count)"
    }
}
