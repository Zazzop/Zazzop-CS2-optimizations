# Windows capabilities and optional features: read-only. None of them runs in the background, and adding one again needs a
# download from Windows Update, so nothing is removed here. Recall is the exception, see modules\Privacy.

function Get-CsWindowsFeatureReport {
    <# Installed optional features and capabilities with a note on the ones worth knowing. Capabilities need administrator rights. Read-only. #>
    [CmdletBinding()] param()
    $notes = (Get-CsCatalog).WindowsDebloat.FeatureNotes
    $note = { param($Name) $hit = @($notes | Where-Object { $Name -like $_.Match } | Select-Object -First 1); if ($hit.Count) { $hit[0] } else { @{ Advice = 'Leave'; Note = '' } } }
    # Through CIM, because the DISM cmdlets refuse to work without administrator rights. InstallState 1: enabled.
    $features = try { @(Get-CimInstance Win32_OptionalFeature -Filter 'InstallState = 1' -ErrorAction Stop) } catch { Write-Verbose "Features not read: $($_.Exception.Message)"; @() }
    foreach ($f in @($features | Sort-Object Name)) { $n = & $note $f.Name; [pscustomobject]@{ Name = $f.Name; Kind = 'Feature'; Advice = $n.Advice; Note = $n.Note } }
    if (-not (Test-CsAdmin)) { return }
    # LimitAccess: do not ask Windows Update.
    $capabilities = try { @(Get-WindowsCapability -Online -LimitAccess -ErrorAction Stop | Where-Object { "$($_.State)" -eq 'Installed' }) } catch { Write-Verbose "Capabilities not read: $($_.Exception.Message)"; @() }
    foreach ($x in @($capabilities | Sort-Object Name)) { $n = & $note $x.Name; [pscustomobject]@{ Name = $x.Name; Kind = 'Capability'; Advice = $n.Advice; Note = $n.Note } }
}

function Show-CsWindowsFeatureReport([object[]]$Rows) {
    Write-Step 'Installed Windows features and capabilities (report only)'
    foreach ($r in $Rows) { Write-Host ('    {0,-10} {1,-10} {2}{3}' -f $r.Advice, $r.Kind, $r.Name, $(if ($r.Note) { ": $($r.Note)" })) }
    if (-not (Test-CsAdmin)) { Write-Skip 'Capabilities are listed only with administrator rights' }
}
