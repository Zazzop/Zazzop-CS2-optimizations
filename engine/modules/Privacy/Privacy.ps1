# Privacy: telemetry, advertising ID, suggestions, sync and AI features.
Register-CsStep 'Privacy' 20 'Telemetry, advertising ID, suggestions and consumer content off'

function Step-Privacy($C, $O) {
    Write-Step 'Privacy: telemetry, ads, suggestions'
    New-CsRegChanges @(Get-CsTierItems $C.Privacy $O 'Registry')
    if (-not (Test-CsTier $O 'Aggressive')) { return }   # switching Recall off deletes its snapshots
    # DISM throws without admin rights (preview) and on editions without Recall.
    $feat = try { Get-WindowsOptionalFeature -Online -FeatureName 'Recall' -ErrorAction Stop } catch { $null }
    if ($feat -and $feat.State -eq 'Enabled') { New-CsChange 'Features' 'Recall' 'Recall off (deletes its snapshots)' $null -LosesData }
}
