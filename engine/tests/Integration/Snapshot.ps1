# What the round trip compares: reads the PC and returns it as one table. Contains only functions, and none that writes.
# Needs the ZazzopCS2 module.

function Get-Value([string]$Path, [string]$Name) {
    $key = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
    if ($key -and $key.GetValueNames() -contains $Name) { "$($key.GetValueKind($Name)):$(@($key.GetValue($Name, $null, 'DoNotExpandEnvironmentNames')) -join ',')" } else { 'absent' }
}

function Get-TierServices($Catalog, [string]$Tier) {
    $o = @{ Tier = $Tier }
    foreach ($s in @(Get-CsTierItems $Catalog.Services $o 'Services')) { $s }
    foreach ($s in @(Get-CsTierItems $Catalog.Services $o 'UserServices')) { $s }
    foreach ($g in @(Get-CsTierItems $Catalog.Services $o 'Groups')) { $g.Services; $g.UserServices }
}

function Get-AllServices($Catalog) {
    @(@(Get-CsAllItems $Catalog.Services 'Services') + @(Get-CsAllItems $Catalog.Services 'UserServices') +
        @(Get-CsAllItems $Catalog.Services 'Groups' | ForEach-Object { $_.Services; $_.UserServices }) | Where-Object { $_ } | Select-Object -Unique)
}

# Registry values, as "path|name", under these keys (a tier, or Retired) of the module files.
function Get-TierValues($Catalog, [string[]]$Tiers) {
    foreach ($data in @($Catalog.Values | Where-Object { $_ -is [hashtable] })) {
        foreach ($t in $Tiers) { if ($data.ContainsKey($t)) { Get-CsCatalogRegistry $data[$t] } }
    }
}

function Get-Snapshot($Catalog, [string]$Cs2) {
    $snap = @{}
    foreach ($id in @(Get-CsCatalogRegistry $Catalog | Select-Object -Unique)) {
        $path, $name = $id -split '\|', 2
        $snap["reg|$id"] = Get-Value $path $name
    }
    foreach ($key in 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers', 'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences') { $snap["reg|$key|cs2"] = Get-Value $key $Cs2 }
    foreach ($hive in 'HKCU:', 'HKLM:') {
        foreach ($sub in 'Run', 'Run32', 'StartupFolder') {
            $key = "$hive\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\$sub"
            $item = Get-Item -LiteralPath $key -ErrorAction SilentlyContinue
            if ($item) { foreach ($n in $item.GetValueNames()) { $snap["reg|$key|$n"] = Get-Value $key $n } }
        }
    }
    $services = 'HKLM:\SYSTEM\CurrentControlSet\Services'
    foreach ($s in Get-AllServices $Catalog) {
        $key = Get-Item -LiteralPath "$services\$s" -ErrorAction SilentlyContinue
        $snap["svc|$s"] = if ($key) { "$($key.GetValue('Start'))/$($key.GetValue('UserServiceFlags'))" } else { 'absent' }
    }
    # Every other service: only whether it is disabled. Windows itself switches some between Manual and Automatic.
    # The copies per user (name_1a2b3) come and go.
    foreach ($key in @(Get-ChildItem -LiteralPath $services -ErrorAction SilentlyContinue)) {
        $n = $key.PSChildName
        if ($n -match '_[0-9a-f]{4,}$' -or $snap.ContainsKey("svc|$n") -or $null -eq $key.GetValue('Start')) { continue }
        $snap["other|$n"] = [string]($key.GetValue('Start') -eq 4)
    }
    foreach ($t in @(Get-ScheduledTask)) { $snap["task|$($t.TaskPath)$($t.TaskName)"] = [string]($t.State -ne 'Disabled') }
    $snap['qos|Zazzop-CS2'] = [string][bool](Get-NetQosPolicy -Name 'Zazzop-CS2' -ErrorAction SilentlyContinue)
    $snap['defender|exclusions'] = try { @((Get-MpPreference -ErrorAction Stop).ExclusionPath | Where-Object { $_ } | Sort-Object) -join '; ' } catch { 'not available' }
    # Power: the active plan, which plans exist, and every value that is set in one of them.
    $power = 'HKLM:\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes'
    $snap['power|active'] = Get-Value $power 'ActivePowerScheme'
    foreach ($plan in @(Get-ChildItem -LiteralPath $power -ErrorAction SilentlyContinue)) {
        $snap["power|plan $($plan.PSChildName)"] = 'exists'
        foreach ($k in @(Get-ChildItem -LiteralPath $plan.PSPath -Recurse -ErrorAction SilentlyContinue)) {
            foreach ($n in 'ACSettingIndex', 'DCSettingIndex') {
                if ($null -ne $k.GetValue($n)) { $snap["power|$($plan.PSChildName)|$(@($k.Name -split '\\')[-2, -1] -join '\')|$n"] = "$($k.GetValue($n))" }
            }
        }
    }
    $snap
}

# Tasks and services that Windows itself adds or removes in the meantime do not count.
function Compare-Snapshot($A, $B) {
    @(@($A.Keys) + @($B.Keys | Where-Object { $_ -notlike 'task|*' -and $_ -notlike 'other|*' }) | Sort-Object -Unique | Where-Object {
            $old = if ($A.ContainsKey($_)) { $A[$_] } else { 'absent' }
            $new = if ($B.ContainsKey($_)) { $B[$_] } else { 'absent' }
            $old -ne $new -and -not ($_ -like 'other|*' -and $new -eq 'absent')
        })
}
