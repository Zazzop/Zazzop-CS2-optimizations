# Privacy: telemetry, advertising ID, suggestions and AI data analysis.
Register-CsStep 'Privacy' 20 'Telemetry, advertising ID, suggestions and consumer content off'

function Step-Privacy($C, $O) {
    Write-Step 'Privacy: telemetry, ads, suggestions'
    New-CsRegChanges @(Get-CsTierItems $C.Privacy $O 'Registry')
    # DISM throws without admin rights (preview) and on editions without Recall.
    $feat = try { Get-WindowsOptionalFeature -Online -FeatureName 'Recall' -ErrorAction Stop } catch { $null }
    if ($feat -and $feat.State -eq 'Enabled') { New-CsChange 'Features' 'Recall' 'Recall off' $null }
}
