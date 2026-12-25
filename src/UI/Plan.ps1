# What a preview found, as a short table and as a text file.

function Get-CsPlanGroups($Plan) {
    foreach ($s in Get-CsSteps) {
        $mine = @($Plan.Items | Where-Object { $_.Step -eq $s.Name })
        if (-not $mine.Count) { continue }
        [pscustomobject]@{
            Step = $s.Name; Title = $s.Title; Undoable = -not $s.Direct
            Planned = @($mine | Where-Object { $_.Status -eq 'Planned' }); Blocked = @($mine | Where-Object { $_.Status -eq 'Blocked' })
        }
    }
}

function Show-CsPlanSummary($Plan) {
    Write-Host "`n  Changes by step" -ForegroundColor White
    foreach ($g in @(Get-CsPlanGroups $Plan)) {
        Write-Host ('  {0,4}  {1,-10} {2}{3}' -f $g.Planned.Count, $g.Step, $g.Title, $(if ($g.Blocked.Count) { ", $($g.Blocked.Count) blocked by the FACEIT guard" }))
    }
    Write-Host ('  {0,4}  in total' -f @($Plan.Items | Where-Object { $_.Status -eq 'Planned' }).Count)
}

# Writes the list to the desktop (or the temporary folder) and returns the path.
function Export-CsPlanText {
    [CmdletBinding()] param([Parameter(Mandatory)]$Plan, [string]$Path)
    if (-not $Path) {
        $dir = [Environment]::GetFolderPath('Desktop')
        if (-not $dir -or -not [System.IO.Directory]::Exists($dir)) { $dir = [System.IO.Path]::GetTempPath() }
        $Path = Join-Path $dir "Zazzop-CS2-preview-$(Format-CsDate (Get-Date) 'yyyyMMdd-HHmmss').txt"
    }
    $lines = @(
        "$script:ToolName $((Get-CsCatalog).Version): planned changes, nothing was changed"
        "Profile: $($Plan.Profile), tier: $($Plan.Tier), $($Plan.Started)"
        foreach ($g in @(Get-CsPlanGroups $Plan)) {
            ''; "$($g.Step): $($g.Title)"
            foreach ($i in $g.Planned) { "  $($i.Text)" }
            foreach ($i in $g.Blocked) { "  BLOCKED by the FACEIT guard: $($i.Text) ($($i.Detail))" }
        }
    )
    Write-CsReport $Path ($lines -join "`r`n")
}
