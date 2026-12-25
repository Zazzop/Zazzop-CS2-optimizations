# The four read-only reports behind scripts\Services.ps1.

function Get-CsDebloatReport {
    <# Rows of one report, optionally only some categories (kinds for apps and features). Read-only. #>
    [CmdletBinding()]
    param([ValidateSet('Services', 'Tasks', 'Apps', 'Features')][string]$Show = 'Services', [string[]]$Category, [hashtable]$Options = @{})
    $wanted = @($Category -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ })   # "powershell -File" passes "a,b" as one text
    $rows = @(switch ($Show) {
            'Services' { Get-CsServiceReport -Options $Options }
            'Tasks'    { Get-CsTaskReport -Options $Options }
            'Apps'     { Get-CsAppReport -Options $Options }
            'Features' { Get-CsWindowsFeatureReport }
        })
    $column = if ($Show -in 'Services', 'Tasks') { 'Category' } else { 'Kind' }
    $rows | Where-Object { -not $wanted.Count -or $wanted -contains $_.$column }
}

function Show-CsDebloatReport([string]$Show, [object[]]$Rows) {
    if (-not @($Rows).Count) { Write-Skip 'Nothing to show'; return }
    switch ($Show) {
        'Services' { Show-CsServiceReport $Rows }
        'Tasks'    { Show-CsTaskReport $Rows }
        'Apps'     { Show-CsAppReport $Rows }
        'Features' { Show-CsWindowsFeatureReport $Rows }
    }
}
