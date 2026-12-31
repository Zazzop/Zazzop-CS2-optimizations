# The Network step: energy saving off, RSS on, discovery bindings and NetBIOS off. TCP settings do not matter for CS2 (UDP):
# the option ResetTcp only undoes what tweak guides did to them.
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
    @(Get-CsNicKeywords $Catalog.Network) -contains $Entry.Keyword -and "$($Entry.Value)" -match '^-?[0-9]{1,6}$'
} -Text { param($Entry) "$($Entry.Adapter): $($Entry.Keyword)" }

# "Allow the computer to turn off this device". Set-NetAdapterPowerManagement has no parameter for it: it goes through the object.
function Set-CsAdapterTurnOff([string]$Adapter, [string]$Value) {
    $pm = Get-NetAdapterPowerManagement -Name $Adapter -ErrorAction Stop
    $pm.AllowComputerToTurnOffDevice = $Value
    Set-NetAdapterPowerManagement -InputObject $pm -NoRestart -ErrorAction Stop
}

Register-CsChangeType 'NicPower' -Apply {
    param($Entry) Set-CsAdapterTurnOff $Entry.Adapter 'Disabled'
} -Restore {
    param($Entry)
    $adapter = Get-CsEntryAdapter $Entry
    if (-not $adapter) { return 'Waiting' }
    Set-CsAdapterTurnOff $adapter.Name 'Enabled'
    'Done'
} -Validate { $true } -Text { param($Entry) "$($Entry.Adapter): power saving" } -View { 'on'; 'off' }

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
} -Text { param($Entry) "$($Entry.Adapter): $($Entry.ComponentID)" } -View { 'on'; 'off' }

Register-CsChangeType 'QosPolicies' -Apply {
    param($Entry, $New) New-NetQosPolicy -Name $Entry -AppPathNameMatchCondition 'cs2.exe' -IPProtocolMatchCondition Both -DSCPAction $New -NetworkProfile All -ErrorAction Stop | Out-Null
} -Restore {
    param($Entry)
    if (Get-NetQosPolicy -Name $Entry -ErrorAction SilentlyContinue) { Remove-NetQosPolicy -Name $Entry -Confirm:$false -ErrorAction Stop }
    'Done'
} -Validate { param($Entry) "$Entry" -eq $script:QosName } -Text { param($Entry) "QoS policy $Entry" } -View { 'not set'; "DSCP $($args[1])" }

# Every keyword this tool may set, in any tier, option or older version.
function Get-CsNicKeywords($Data) {
    foreach ($x in Get-CsAllItems $Data 'NicProperties') { if ($x -is [hashtable]) { $x.Keys } else { $x } }
    foreach ($x in @(Get-CsAllItems $Data 'VendorProperties') + $Data.PreferWifi5GHz) { $x.Set.Keys }
    $Data.Offloads
}

# Keyword -> value for one adapter: the general list of the tier, then what is meant for this vendor and kind.
function Get-CsNicPlan($Nic, $C, $O) {
    $want = @{}
    foreach ($set in @(Get-CsTierItems $C.Network $O 'NicProperties')) { foreach ($kw in $set.Keys) { $want[$kw] = [string]$set[$kw] } }
    $special = @(Get-CsTierItems $C.Network $O 'VendorProperties')
    if (Test-CsOption $O 'PreferWifi5GHz') { $special += $C.Network.PreferWifi5GHz }
    foreach ($v in $special) {
        if ($v.Vendor -eq $Nic.Vendor -and $v.Kind -eq $Nic.Kind) { foreach ($kw in $v.Set.Keys) { $want[$kw] = [string]$v.Set[$kw] } }
    }
    if (Test-CsOption $O 'ResetTcp') {
        foreach ($p in $Nic.Properties) { if ($C.Network.Offloads -contains $p.Keyword -and $null -ne $p.Default) { $want[$p.Keyword] = $p.Default } }
    }
    $want
}

function Step-Network($C, $O) {
    Write-Step 'Network adapters'
    $bindings = @(Get-CsTierItems $C.Network $O 'NicBindings')
    # The Services step keeps LanmanServer in the same two cases. Without this binding nobody could reach the share.
    $keepShares = (Test-CsServiceInUse 'Shares') -or @(if (Test-CsOption $O 'KeepService') { $O['KeepService'] -split ',' | ForEach-Object { $_.Trim() } }) -contains 'LanmanServer'
    if ($keepShares) { $bindings = @($bindings | Where-Object { $_ -ne 'ms_server' }); Write-Skip 'File and printer sharing: kept, this PC shares a folder or printer, or you asked for it' }

    $adapters = @(Get-CsNetAdapters)
    if (-not $adapters.Count) { Write-Skip 'No physical network adapter found' }
    foreach ($a in $adapters) {
        Show-CsNetAdapter $a
        $want = Get-CsNicPlan $a $C $O

        # Advanced properties by keyword: only when present and the value is accepted.
        foreach ($p in $a.Properties) {
            if (-not $want.ContainsKey($p.Keyword)) { continue }
            $new = $want[$p.Keyword]
            if ($p.Value -eq $new -or $p.Value -notmatch '^-?[0-9]{1,6}$' -or $new -notmatch '^-?[0-9]{1,6}$' -or -not (Test-CsNicValue $p $new)) { continue }
            New-CsChange 'NicProps' ([pscustomobject]@{ Adapter = $a.Name; Guid = $a.Guid; Keyword = $p.Keyword; Value = $p.Value }) "$($p.Name) ($($p.Keyword)): $($p.Text) -> $new" $new
        }

        # Windows may switch the adapter off to save power.
        $pm = try { Get-NetAdapterPowerManagement -Name $a.Name -ErrorAction Stop } catch { $null }   # not available on every adapter
        if ($pm -and "$($pm.AllowComputerToTurnOffDevice)" -eq 'Enabled') {
            New-CsChange 'NicPower' ([pscustomobject]@{ Adapter = $a.Name; Guid = $a.Guid; Value = 'Enabled' }) 'Allow the computer to turn off this device: off' $null
        }

        foreach ($b in @(Get-NetAdapterBinding -Name $a.Name -ErrorAction SilentlyContinue)) {
            if ($b.Enabled -and $bindings -contains $b.ComponentID) {
                New-CsChange 'NicBindings' ([pscustomobject]@{ Adapter = $a.Name; Guid = $a.Guid; ComponentID = $b.ComponentID }) "binding off: $($b.DisplayName)" $null
            }
        }

        # NetBIOS over TCP/IP: legacy LAN name broadcasts. Kept on domain PCs.
        $nbt = "HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_$($a.Guid)"
        if ((Test-Path -LiteralPath $nbt) -and -not (Test-CsHardware 'Domain')) { New-CsRegChange $nbt 'NetbiosOptions' 'DWord' 2 'NetBIOS over TCP/IP: off' }
    }

    if (Test-CsOption $O 'ResetTcp') { Get-CsTcpRepairs $C.Network.Tcp }

    if (Test-CsOption $O 'QosDscp') {
        New-CsRegChanges $C.Network.Qos.Registry
        if (-not (Get-NetQosPolicy -Name $script:QosName -ErrorAction SilentlyContinue)) {
            New-CsChange 'QosPolicies' $script:QosName "QoS: cs2.exe traffic marked DSCP $($C.Network.Qos.Dscp)" $C.Network.Qos.Dscp
        }
    }
    Write-Host '  Adapter changes apply after a reboot (or after you disable/enable the adapter).' -ForegroundColor DarkGray
}
