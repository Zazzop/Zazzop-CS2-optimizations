# CS2: finds the game, assigns the fast GPU. Compatibility flags and Defender exclusions are opt-in.
Register-CsStep 'CS2' 100 'High-performance GPU for cs2.exe (for PCs with two GPUs)'

$script:LayersKey  = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'
$script:GpuPrefKey = 'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences'

Register-CsRestorable { param($Entry) $script:LayersKey, $script:GpuPrefKey -contains $Entry.Path -and $Entry.Name -like '*\cs2.exe' }

# Only ever adds an exclusion the user asked for, and Restore only ever removes one, which makes Defender stricter.
Register-CsChangeType 'Defender' -Apply {
    param($Entry) Add-MpPreference -ExclusionPath $Entry.Value -ErrorAction Stop
} -Restore {
    param($Entry)
    try { [void](Get-MpPreference -ErrorAction Stop) } catch { return 'Waiting' }
    Remove-MpPreference -ExclusionPath $Entry.Value -ErrorAction Stop
    'Done'
} -Validate { param($Entry) $Entry.Type -eq 'Path' } -Text { param($Entry) "Defender exclusion $($Entry.Value)" } -View { 'not set'; 'excluded' }

# AppCompatFlags\Layers is a list of flags: "~ RUNASADMIN DISABLEDXMAXIMIZEDWINDOWEDMODE". Adds one, keeps the rest.
function Merge-CsLayer([string]$Current, [string]$Flag) {
    $text = $Current.Trim()
    if (-not $text) { return "~ $Flag" }
    if (($text -split '\s+') -contains $Flag) { return $Current }
    "$text $Flag"
}

# UserGpuPreferences is a list of settings: "SwapEffectUpgradeEnable=1;GpuPreference=0;". Sets one, keeps the rest.
function Merge-CsGpuSetting([string]$Current, [string]$Name, [string]$Value) {
    $parts = @($Current -split ';' | ForEach-Object { $_.Trim() } | Where-Object { $_ -and $_ -notlike "$Name=*" }) + "$Name=$Value"
    ($parts -join ';') + ';'
}

function Step-CS2($C, $O) {
    Write-Step 'CS2 executable'
    $cs2 = Get-CsCs2Exe
    if ($cs2) {
        $current = "$(Get-CsRegValue $script:GpuPrefKey $cs2)"
        # Windows 11 24H2 lets the user name one GPU for a game. That is a clearer choice than "the fast one".
        if (Test-CsMatch $current 'SpecificAdapter=[^;]') { Write-Skip 'You chose a GPU for cs2.exe in Windows: kept' }
        else {
            $gpu = Merge-CsGpuSetting $current 'GpuPreference' '2'
            New-CsRegChange $script:GpuPrefKey $cs2 'String' $gpu "high-performance GPU (matters only on a PC with two GPUs): $cs2"
        }
        if (Test-CsOption $O 'NoFullscreenOptimizations') {
            $layers = Merge-CsLayer "$(Get-CsRegValue $script:LayersKey $cs2)" 'DISABLEDXMAXIMIZEDWINDOWEDMODE'
            New-CsRegChange $script:LayersKey $cs2 'String' $layers "fullscreen optimizations off (no measured gain in CS2): $cs2"
        }
    } else { Write-Skip 'cs2.exe not found (install CS2 and run this step again)' }

    # Opt-in only: an exclusion on a user-writable folder (Steam libraries are) is a place where
    # malware can hide from Defender. The gain is limited to load times.
    if (-not (Test-CsOption $O 'DefenderExclusion')) {
        Write-Skip 'Defender exclusion: off by default (use -DefenderExclusion; malware could hide there)'
        return
    }
    Write-Step 'Defender exclusions (Defender stays on)'
    try { $pref = Get-MpPreference -ErrorAction Stop }
    catch { Write-Skip "Defender not available (another antivirus?): $(Get-CsErrorText $_)"; return }
    foreach ($lib in Get-CsSteamLibraries) {
        $x = [System.IO.Path]::Combine($lib, 'steamapps\common\Counter-Strike Global Offensive')
        if (-not [System.IO.Directory]::Exists($x) -or @($pref.ExclusionPath) -contains $x) { continue }
        New-CsChange 'Defender' ([pscustomobject]@{ Type = 'Path'; Value = $x }) "exclude $x" $null
    }
}
