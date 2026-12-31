# DNS servers. "cs2opt network dns" tests and changes them. What is left here undoes the changes that earlier versions of
# the engine made: the change type NicDns, which Restore needs for their backups.

# The address in its shortest form, or nothing when it is not exactly one IPv4 or IPv6 address. IPAddress.Parse alone
# accepts "1" and "010.0.0.1".
function ConvertTo-CsDnsAddress([string]$Text) {
    $byte = '(25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])'
    $ip = $null
    if ($Text -match "^$byte(\.$byte){3}\z") { $ip = [System.Net.IPAddress]::Parse($Text) }
    elseif ($Text -notmatch '^[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*(%[0-9]{1,6})?\z' -or -not [System.Net.IPAddress]::TryParse($Text, [ref]$ip)) { return }
    $family = if ($ip.AddressFamily -eq [System.Net.Sockets.AddressFamily]::InterNetworkV6) { 'IPv6' } else { 'IPv4' }
    [pscustomobject]@{ Family = $family; Address = $ip.ToString() }
}

# The servers entered by hand on an interface. Empty lists mean automatic (from the router). Read from the registry:
# Get-DnsClientServerAddress does not tell the two apart.
function Get-CsStaticDns([string]$Guid) {
    $r = @{ IPv4 = @(); IPv6 = @(); Readable = $true; PerNetwork = $false }
    foreach ($f in @{ Family = 'IPv4'; Service = 'Tcpip' }, @{ Family = 'IPv6'; Service = 'Tcpip6' }) {
        $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($f.Service)\Parameters\Interfaces\$Guid"
        foreach ($w in @("$(Get-CsRegValue $key 'NameServer')" -split '[,\s\x00]+' | Where-Object { $_ })) {
            $a = ConvertTo-CsDnsAddress $w
            if ($a -and $a.Family -eq $f.Family) { $r[$f.Family] += $a.Address } else { $r.Readable = $false }
        }
        # Windows 11 Settings can store servers for one Wi-Fi network; they win over the ones of the adapter.
        if ("$(Get-CsRegValue $key 'ProfileNameServer')") { $r.PerNetwork = $true }
    }
    $r
}

function Test-CsDnsSame($Guid, $IPv4, $IPv6) {
    $now = Get-CsStaticDns $Guid
    ($now.IPv4 -join ',') -eq (@($IPv4) -join ',') -and ($now.IPv6 -join ',') -eq (@($IPv6) -join ',')
}

# Sets both families of one adapter to exactly these lists. An empty list means automatic.
function Set-CsDnsServers($Adapter, [string[]]$IPv4, [string[]]$IPv6) {
    $guid = "$($Adapter.InterfaceGuid)"
    $v4 = @($IPv4 | Where-Object { $_ }); $v6 = @($IPv6 | Where-Object { $_ })
    if (Test-CsDnsSame $guid $v4 $v6) { return }
    $now = Get-CsStaticDns $guid
    # The cmdlet can only reset both families together; it sets only the families it gets addresses for.
    if (($now.IPv4.Count -and -not $v4.Count) -or ($now.IPv6.Count -and -not $v6.Count)) {
        Set-DnsClientServerAddress -InterfaceIndex $Adapter.ifIndex -ResetServerAddresses -ErrorAction Stop
    }
    # One call per family: with both in one call Windows pads the registry value with NUL characters.
    foreach ($list in $v4, $v6) { if ($list.Count) { Set-DnsClientServerAddress -InterfaceIndex $Adapter.ifIndex -ServerAddresses $list -ErrorAction Stop } }
    for ($i = 0; $i -lt 10; $i++) {
        if (Test-CsDnsSame $guid $v4 $v6) { return }
        Start-Sleep -Milliseconds 200
    }
    $got = Get-CsStaticDns $guid
    throw "Windows did not take over the DNS servers (it has $(Get-CsDnsText $got.IPv4 $got.IPv6))"
}

# Entry: what was entered by hand before, per family. The name starts with Nic so that Restore keeps adapters apart by GUID.
Register-CsChangeType 'NicDns' -Apply {
    param($Entry, $New)
    $adapter = Get-NetAdapter -ErrorAction Stop | Where-Object { "$($_.InterfaceGuid)" -eq $Entry.Guid } | Select-Object -First 1
    if (-not $adapter) { throw 'the adapter is gone' }
    try { Set-CsDnsServers $adapter $New.IPv4 $New.IPv6 }
    catch { $why = $_; Set-CsDnsServers $adapter $Entry.IPv4 $Entry.IPv6; throw $why }
} -Restore {
    param($Entry)
    $adapter = Get-CsEntryAdapter $Entry
    if (-not $adapter) { return 'Waiting' }
    Set-CsDnsServers $adapter $Entry.IPv4 $Entry.IPv6
    'Done'
} -Validate {
    param($Entry)
    if ($Entry.Guid -notmatch '^\{[0-9A-Fa-f-]{36}\}\z') { return $false }
    foreach ($family in 'IPv4', 'IPv6') {
        $list = @($Entry.$family | Where-Object { $null -ne $_ })
        if ($list.Count -gt 16) { return $false }
        foreach ($x in $list) { $a = ConvertTo-CsDnsAddress "$x"; if (-not $a -or $a.Family -ne $family) { return $false } }
    }
    $true
} -Text { param($Entry) "$($Entry.Adapter): DNS servers" } -View { param($Entry, $New) Get-CsDnsText $Entry.IPv4 $Entry.IPv6; Get-CsDnsText $New.IPv4 $New.IPv6 }

function Get-CsDnsText($IPv4, $IPv6) {
    "IPv4 $(if (@($IPv4).Count) { @($IPv4) -join ', ' } else { 'automatic' }); IPv6 $(if (@($IPv6).Count) { @($IPv6) -join ', ' } else { 'automatic' })"
}
