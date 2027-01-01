# CPU: looks for scheduler, timer and memory tweaks that other tools left behind. Changes nothing by default, because
# no such tweak has shown a benefit for CS2 on Windows 11. -ResetCpuTweaks puts the Windows defaults back.
Register-CsStep 'CPU' 60 'Check of CPU scheduling settings'

# The values of CPU.psd1 that are not at their Windows default, with what is there now.
function Get-CsCpuTweaks {
    [CmdletBinding()] param($Catalog = (Get-CsCatalog))
    foreach ($d in $Catalog.CPU.Defaults) {
        $now = Get-CsRegValue $d.Path $d.Name
        if ($null -eq $now) { continue }   # Windows uses its default
        if ($now -isnot [int]) { continue }   # not a DWORD: Windows ignores it
        if ($now -eq $d.Value -or ($d.ContainsKey('SameAs') -and $d.SameAs -contains $now)) { continue }
        [pscustomobject]@{ Name = $d.Name; Value = [BitConverter]::ToUInt32([BitConverter]::GetBytes($now), 0); Default = $d.Value; Why = $d.Why; Item = $d }
    }
}

function Step-CPU($C, $O) {
    Write-Step 'CPU'
    $found = @(Get-CsCpuTweaks $C)
    if (-not $found.Count) { Write-Skip 'scheduler, timer and memory settings are at the Windows defaults: nothing to do'; return }
    $reset = Test-CsOption $O 'ResetCpuTweaks'
    foreach ($t in $found) {
        if ($reset) { New-CsRegChange $t.Item.Path $t.Name $t.Item.Kind $t.Default "$($t.Name): $($t.Value) -> $($t.Default) (Windows default)" }
        else { Write-Skip "$($t.Name) = $($t.Value), Windows default $($t.Default): $($t.Why)" }
    }
    if (-not $reset) { Write-Skip 'set by another tool or by you, left as they are (-ResetCpuTweaks puts the defaults back)' }
}
