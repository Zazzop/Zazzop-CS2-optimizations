# Shell: Search box, Widgets, Game Bar recording, Edge in the background, mouse, Sticky Keys prompt, active hours, looks.
Register-CsStep 'Shell' 30 'Search box, Widgets, background apps, Game Bar recording, mouse, looks'

Register-CsChangeType 'Features' -Apply {
    param($Entry) Disable-WindowsOptionalFeature -Online -FeatureName $Entry -NoRestart -ErrorAction Stop | Out-Null
} -Restore {
    param($Entry) Enable-WindowsOptionalFeature -Online -FeatureName $Entry -NoRestart -ErrorAction Stop | Out-Null; 'Done'
} -Validate {
    param($Entry, $Catalog) $Catalog.FACEIT.Guard.AllowedFeatures -contains "$Entry"
} -Text { param($Entry) "Windows feature $Entry" } -View { 'enabled'; 'disabled' }

# True when active hours may be set: nobody has chosen any yet.
function Test-CsActiveHoursFree($Data) {
    foreach ($r in $Data.ActiveHours) {
        $cur = Get-CsRegValue $r.Path $r.Name
        if ($null -ne $cur -and $cur -ne $r.Value) { Write-Skip 'Active hours: already set by a policy, kept'; return $false }
    }
    # Where Settings keeps your own choice (8 to 17 is what Windows starts with). Only read, never written.
    $ux = 'HKLM:\SOFTWARE\Microsoft\WindowsUpdate\UX\Settings'
    $from = Get-CsRegValue $ux 'ActiveHoursStart'; $to = Get-CsRegValue $ux 'ActiveHoursEnd'
    if ($null -ne $from -and $null -ne $to -and -not ($from -eq 8 -and $to -eq 17)) {
        Write-Skip "Active hours: your own choice ($from to $to) is kept"
        return $false
    }
    $true
}

function Step-Shell($C, $O) {
    Write-Step 'Shell: Search box, Widgets, Game Bar recording, mouse, active hours, looks'
    $data = $C.WindowsDebloat
    $values = @(Get-CsTierItems $data $O 'Registry')
    if (Test-CsActiveHoursFree $data) { $values += $data.ActiveHours }
    if (Test-CsKeepOneDrive $O) {
        $n = $values.Count
        $values = @($values | Where-Object { $_.Path -notlike '*\Windows\OneDrive' })
        if ($values.Count -ne $n) { Write-Skip 'OneDrive sync: kept' }
    }
    New-CsRegChanges $values
}
