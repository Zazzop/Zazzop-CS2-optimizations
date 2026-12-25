# Network adapters: energy saving off, RSS on, discovery bindings and NetBIOS off. TCP settings do not matter for CS2 (UDP).
Register-CsStep 'Network' 90 'Network adapter power saving and discovery protocols off'

$script:QosName = 'Zazzop-CS2'

Register-CsRestorable {
    param($Entry)
    $Entry.Name -eq 'NetbiosOptions' -and $Entry.Path -match '^HKLM:\\SYSTEM\\CurrentControlSet\\Services\\NetBT\\Parameters\\Interfaces\\Tcpip_\{[0-9A-Fa-f-]{36}\}$'
}

Register-CsChangeType 'NicProps' -Apply {
    param($Entry, $New) Set-NetAdapterAdvancedProperty -Name $Entry.Adapter -RegistryKeyword $Entry.Keyword -RegistryValue $New -NoRestart -ErrorAction Stop
} -Restore {
    param($Entry)
    $adapter = Get-CsEntryAdapter $Entry
    if (-not $adapter) { return 'Waiting' }
    $prop = Get-CsIfExists { Get-NetAdapterAdvancedProperty -Name $adapter.Name -RegistryKeyword $Entry.Keyword -ErrorAction Stop } | Select-Object -First 1
    if (-not $prop) { return 'Gone' }   # another driver, without this setting
    if ("$(@($prop.RegistryValue)[0])" -ne "$($Entry.Value)") {
        Set-NetAdapterAdvancedProperty -Name $adapter.Name -RegistryKeyword $Entry.Keyword -RegistryValue "$($Entry.Value)" -NoRestart -ErrorAction Stop
    }
    'Done'
} -Validate {
    param($Entry, $Catalog)
    @(Get-CsAllItems $Catalog.Network 'NicProperties' | ForEach-Object { if ($_ -is [hashtable]) { $_.Keys } else { $_ } }) -contains $Entry.Keyword -and "$($Entry.Value)" -match '^-?\d{1,6}$'
} -Text { param($Entry) "$($Entry.Adapter): $($Entry.Keyword)" }

Register-CsChangeType 'NicPower' -Apply {
    param($Entry) Set-NetAdapterPowerManagement -Name $Entry.Adapter -AllowComputerToTurnOffDevice Disabled -NoRestart -ErrorAction Stop
} -Restore {
    param($Entry)
    $adapter = Get-CsEntryAdapter $Entry
    if (-not $adapter) { return 'Waiting' }
    Set-NetAdapterPowerManagement -Name $adapter.Name -AllowComputerToTurnOffDevice Enabled -NoRestart -ErrorAction Stop
    'Done'
} -Validate { $true } -Text { param($Entry) "$($Entry.Adapter): power saving" }

Register-CsChangeType 'NicBindings' -Apply {
    param($Entry) Disable-NetAdapterBinding -Name $Entry.Adapter -ComponentID $Entry.ComponentID -ErrorAction Stop
} -Restore {
    param($Entry)
    $adapter = Get-CsEntryAdapter $Entry
    if (-not $adapter) { return 'Waiting' }
    Enable-NetAdapterBinding -Name $adapter.Name -ComponentID $Entry.ComponentID -ErrorAction Stop
    'Done'
} -Validate {
    param($Entry, $Catalog) @(Get-CsAllItems $Catalog.Network 'NicBindings') -contains $Entry.ComponentID
} -Text { param($Entry) "$($Entry.Adapter): $($Entry.ComponentID)" }

Register-CsChangeType 'QosPolicies' -Apply {
    param($Entry, $New) New-NetQosPolicy -Name $Entry -AppPathNameMatchCondition 'cs2.exe' -IPProtocolMatchCondition Both -DSCPAction $New -NetworkProfile All -ErrorAction Stop | Out-Null
} -Restore {
    param($Entry)
    if (Get-NetQosPolicy -Name $Entry -ErrorAction SilentlyContinue) { Remove-NetQosPolicy -Name $Entry -Confirm:$false -ErrorAction Stop }
    'Done'
} -Validate { param($Entry) "$Entry" -eq $script:QosName } -Text { param($Entry) "QoS policy $Entry" }

function Step-Network($C, $O) {
    Write-Step 'Network adapters'
    $want = @{}
    foreach ($set in @(Get-CsTierItems $C.Network $O 'NicProperties')) { foreach ($kw in $set.Keys) { $want[$kw] = [string]$set[$kw] } }
    $bindings = @(Get-CsTierItems $C.Network $O 'NicBindings')

    $adapters = @(Get-CsPhysicalAdapters)
    if (-not $adapters.Count) { Write-Skip 'No physical network adapter found' }
    foreach ($a in $adapters) {
        $kind = if (Test-CsWireless $a) { 'wireless' } else { 'wired' }
        Write-Host "  $($a.Name) - $($a.InterfaceDescription) ($kind)" -ForegroundColor White
        $id = "$($a.InterfaceGuid)"

        # Advanced properties by keyword: only when present and the value is accepted.
        foreach ($prop in @(Get-NetAdapterAdvancedProperty -Name $a.Name -ErrorAction SilentlyContinue)) {
            $kw = "$($prop.RegistryKeyword)"
            if (-not $want.ContainsKey($kw)) { continue }
            $cur = "$(@($prop.RegistryValue)[0])"
            if ($cur -eq $want[$kw] -or $cur -notmatch '^-?\d{1,6}$') { continue }
            $valid = @($prop.ValidRegistryValues | Where-Object { $null -ne $_ })
            if ($valid.Count -and $valid -notcontains $want[$kw]) { continue }
            New-CsChange 'NicProps' ([pscustomobject]@{ Adapter = $a.Name; Guid = $id; Keyword = $kw; Value = $cur }) "$($prop.DisplayName): $($prop.DisplayValue) -> $($want[$kw])" $want[$kw]
        }

        # Windows may switch the adapter off to save power.
        $pm = try { Get-NetAdapterPowerManagement -Name $a.Name -ErrorAction Stop } catch { $null }   # not available on every adapter
        if ($pm -and "$($pm.AllowComputerToTurnOffDevice)" -eq 'Enabled') {
            New-CsChange 'NicPower' ([pscustomobject]@{ Adapter = $a.Name; Guid = $id; Value = 'Enabled' }) 'Allow the computer to turn off this device: off' $null
        }

        foreach ($b in @(Get-NetAdapterBinding -Name $a.Name -ErrorAction SilentlyContinue)) {
            if ($b.Enabled -and $bindings -contains $b.ComponentID) {
                New-CsChange 'NicBindings' ([pscustomobject]@{ Adapter = $a.Name; Guid = $id; ComponentID = $b.ComponentID }) "binding off: $($b.DisplayName)" $null
            }
        }

        # NetBIOS over TCP/IP: legacy LAN name broadcasts. Kept on domain PCs.
        $nbt = "HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_$id"
        if ((Test-Path -LiteralPath $nbt) -and -not (Test-CsHardware 'Domain')) { New-CsRegChange $nbt 'NetbiosOptions' 'DWord' 2 'NetBIOS over TCP/IP: off' }
    }

    if (Test-CsOption $O 'QosDscp') {
        New-CsRegChanges $C.Network.Qos.Registry
        if (-not (Get-NetQosPolicy -Name $script:QosName -ErrorAction SilentlyContinue)) {
            New-CsChange 'QosPolicies' $script:QosName "QoS: cs2.exe traffic marked DSCP $($C.Network.Qos.Dscp)" $C.Network.Qos.Dscp
        }
    }
    Write-Host '  Adapter changes apply after a reboot (or after you disable/enable the adapter).' -ForegroundColor DarkGray
}
