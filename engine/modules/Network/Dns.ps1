# DNS servers: measure, recommend, and change them on request. DNS turns names into addresses (logins, Steam, the web).
# It plays no part in a running match, so it cannot change the ping there.
Register-CsStep 'Dns' 95 'DNS servers (only with -Dns)'

# The address in its shortest form, or nothing when it is not exactly one IPv4 or IPv6 address. IPAddress.Parse alone
# accepts "1" and "010.0.0.1". -AsServer also refuses addresses that cannot be a DNS server.
function ConvertTo-CsDnsAddress([string]$Text, [switch]$AsServer) {
    $byte = '(25[0-5]|2[0-4][0-9]|1[0-9][0-9]|[1-9]?[0-9])'
    $ip = $null
    if ($Text -match "^$byte(\.$byte){3}\z") { $ip = [System.Net.IPAddress]::Parse($Text) }
    elseif ($Text -notmatch '^[0-9A-Fa-f:.]*:[0-9A-Fa-f:.]*(%[0-9]{1,6})?\z' -or -not [System.Net.IPAddress]::TryParse($Text, [ref]$ip)) { return }
    $family = if ($ip.AddressFamily -eq [System.Net.Sockets.AddressFamily]::InterNetworkV6) { 'IPv6' } else { 'IPv4' }
    if ($AsServer) {
        if ($family -eq 'IPv4') { $first = $ip.GetAddressBytes()[0]; if ($first -eq 0 -or $first -ge 224) { return } }
        elseif ($ip.IsIPv6Multicast -or $ip.IsIPv4MappedToIPv6 -or $ip.Equals([System.Net.IPAddress]::IPv6Any)) { return }
    }
    [pscustomobject]@{ Family = $family; Address = $ip.ToString() }
}

# "Automatic", a provider name, or addresses, as @{ Name; IPv4; IPv6 }. Throws on anything else.
function Resolve-CsDnsChoice($Choice, $Data) {
    $words = @($Choice | ForEach-Object { "$_" -split '[,;\s]+' } | Where-Object { $_ })
    if (-not $words.Count) { throw 'No DNS server given. Use Automatic, a provider name or IP addresses' }
    if ($words.Count -eq 1) {
        if ($words[0] -eq 'Automatic') { return @{ Name = 'Automatic'; IPv4 = @(); IPv6 = @() } }
        foreach ($p in $Data.Providers) { if ($p.Name -eq $words[0]) { return @{ Name = $p.Name; IPv4 = $p.IPv4; IPv6 = $p.IPv6 } } }
    }
    $r = @{ Name = 'Custom'; IPv4 = @(); IPv6 = @() }
    foreach ($w in $words) {
        $a = ConvertTo-CsDnsAddress $w -AsServer
        if (-not $a) { throw "'$w' is not a DNS server address. Use Automatic, $(@($Data.Providers | ForEach-Object { $_.Name }) -join ', '), or IPv4 and IPv6 addresses separated by commas" }
        if ($r[$a.Family] -notcontains $a.Address) { $r[$a.Family] += $a.Address }
    }
    if ($r.IPv4.Count -gt 4 -or $r.IPv6.Count -gt 4) { throw 'More than four DNS servers of one kind' }
    $r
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

function Step-Dns($C, $O) {
    Write-Step 'DNS servers'
    if (-not (Test-CsOption $O 'Dns')) { Write-Skip 'Nothing chosen: use -Dns Automatic, Cloudflare, Google, Quad9 or addresses'; return }
    $choice = Resolve-CsDnsChoice $O['Dns'] $C.Network.Dns
    if (Test-CsHardware 'Domain') { Write-Skip 'This PC belongs to a domain, which needs its own DNS servers: not changed'; return }

    $adapters = @(Get-CsPhysicalAdapters | Where-Object { "$($_.Status)" -eq 'Up' })
    if (-not $adapters.Count) { Write-Skip 'No connected physical network adapter' }
    foreach ($a in $adapters) {
        $guid = "$($a.InterfaceGuid)"
        # One half of a bridge, a team or a virtual switch carries no IP itself. And IPv6 can be off for the adapter or for Windows.
        $ip = @(Get-NetIPInterface -InterfaceIndex $a.ifIndex -ErrorAction SilentlyContinue | ForEach-Object { "$($_.AddressFamily)" })
        if (-not $ip.Count) { Write-Skip "$($a.Name): carries no IP itself, nothing to set"; continue }
        $now = Get-CsStaticDns $guid
        if (-not $now.Readable) { Write-Skip "$($a.Name): holds something that is not an address, left alone"; continue }
        if ($now.PerNetwork) { Write-Skip "$($a.Name): DNS is set for this network in Windows Settings, which wins over this. Change it there"; continue }
        $new = @{ IPv4 = $choice.IPv4; IPv6 = $choice.IPv6 }
        if ($choice.Name -ne 'Automatic') {
            # A family without new servers stays as it is.
            foreach ($f in 'IPv4', 'IPv6') { if ($ip -notcontains $f) { $new[$f] = @() } }
            if (-not $new.IPv4.Count) { $new.IPv4 = $now.IPv4 }
            if (-not $new.IPv6.Count) { $new.IPv6 = $now.IPv6 }
            if (-not $choice.IPv4.Count -or -not $choice.IPv6.Count) { Write-Skip "$($a.Name): only one of IPv4 and IPv6 was given, Windows keeps using the current servers of the other one too" }
        }
        if (Test-CsDnsSame $guid $new.IPv4 $new.IPv6) { Write-Skip "$($a.Name): already set"; continue }
        $entry = [pscustomobject]@{ Adapter = $a.Name; Guid = $guid; IPv4 = @($now.IPv4); IPv6 = @($now.IPv6) }
        New-CsChange 'NicDns' $entry "$($a.Name): $($choice.Name) DNS ($(Get-CsDnsText $new.IPv4 $new.IPv6)), was $(Get-CsDnsText $now.IPv4 $now.IPv6)" $new
    }
    Write-Host '  DNS affects lookups and logins, not the ping in a match.' -ForegroundColor DarkGray
}

function Clear-CsDnsCache {
    <# Empties the DNS cache of Windows. Harmless: the next lookups ask the server again. #>
    [CmdletBinding()] param()
    Clear-DnsClientCache -ErrorAction Stop
    Write-Ok 'DNS cache emptied'
}

# ---------------------------------------------------------------- benchmark
# A query for the IPv4 address of a name (RFC 1035), recursion wanted.
function New-CsDnsQuery([string]$Name, [int]$Id) {
    $b = New-Object System.Collections.Generic.List[byte]
    foreach ($x in ($Id -shr 8), ($Id -band 255), 1, 0, 0, 1, 0, 0, 0, 0, 0, 0) { $b.Add([byte]$x) }
    foreach ($label in $Name.Split('.')) {
        $t = [System.Text.Encoding]::ASCII.GetBytes($label)
        $b.Add([byte]$t.Length); $b.AddRange([byte[]]$t)
    }
    foreach ($x in 0, 0, 1, 0, 1) { $b.Add([byte]$x) }
    , $b.ToArray()
}

# True for an error-free answer to the query with this ID.
function Test-CsDnsReply([byte[]]$Bytes, [int]$Length, [int]$Id) {
    $Length -ge 12 -and ($Bytes[0] * 256 + $Bytes[1]) -eq $Id -and ($Bytes[2] -band 0x80) -ne 0 -and ($Bytes[3] -band 0x0F) -eq 0
}

# Milliseconds until the answer arrived, or nothing. Plain UDP, past the cache of Windows.
function Send-CsDnsQuery([string]$Server, [string]$Name, [int]$TimeoutMs = 1000, [int]$Port = 53) {
    $ip = [System.Net.IPAddress]::Parse($Server)
    $id = Get-Random -Minimum 1 -Maximum 65535
    $query = New-CsDnsQuery $Name $id
    $buffer = New-Object byte[] 4096
    $socket = New-Object System.Net.Sockets.Socket $ip.AddressFamily, ([System.Net.Sockets.SocketType]::Dgram), ([System.Net.Sockets.ProtocolType]::Udp)
    try {
        $socket.Connect($ip, $Port)
        $clock = [System.Diagnostics.Stopwatch]::StartNew()
        [void]$socket.Send($query)
        while ($clock.ElapsedMilliseconds -lt $TimeoutMs) {
            $socket.ReceiveTimeout = [math]::Max(1, $TimeoutMs - [int]$clock.ElapsedMilliseconds)
            $n = $socket.Receive($buffer)
            $ms = $clock.Elapsed.TotalMilliseconds
            if ($n -ge 2 -and ($buffer[0] * 256 + $buffer[1]) -eq $id) {
                if (Test-CsDnsReply $buffer $n $id) { return $ms }
                return
            }
        }
    } catch [System.Net.Sockets.SocketException] { Write-Verbose "$Server did not answer for ${Name}: $($_.Exception.Message)" }
    finally { $socket.Dispose() }
}

# The servers Windows uses now, on the interface with the default route, in its order.
function Get-CsCurrentDns {
    $path = Get-CsNetworkPath
    if (-not $path) { return }
    foreach ($e in @(Get-DnsClientServerAddress -InterfaceIndex $path.InterfaceIndex -ErrorAction SilentlyContinue)) {
        foreach ($s in @($e.ServerAddresses | Where-Object { $_ -and $_ -notlike 'fec0:*' })) { "$s" }   # fec0: placeholders without a server behind them
    }
}

function Get-CsDnsAdvice($Rows, $Data) {
    $tail = 'It changes lookups and logins, not the ping in a match.'
    $current = @($Rows | Where-Object { $_.Current })[0]
    $best = @($Rows | Where-Object { -not $_.Current -and $null -ne $_.MedianMs -and $_.FailPercent -le $Data.MaxFailPercent } | Sort-Object MedianMs)[0]
    if (-not $current) { return 'The DNS server of this PC could not be found, so there is nothing to compare with.' }
    if (-not $best) { return 'Keep the current DNS server: no other one answered reliably.' }
    if ($null -eq $current.MedianMs -or $current.FailPercent -gt $Data.MaxFailPercent) {
        return "$($current.Address) failed $($current.FailPercent) % of the queries. $($best.Name) ($($best.Address)) answered in $($best.MedianMs) ms. If this repeats, change to it. $tail"
    }
    $gain = $current.MedianMs - $best.MedianMs
    if ($gain -ge $Data.MinGainMs -and $gain -ge $current.MedianMs * $Data.MinGainPercent / 100) {
        return "$($best.Name) is clearly faster: $($best.MedianMs) ms instead of $($current.MedianMs) ms. $tail"
    }
    "Keep the current DNS server ($($current.MedianMs) ms). The best other one, $($best.Name), is not clearly faster ($($best.MedianMs) ms)."
}

function Test-CsDns {
    <#
      Asks the current and the public DNS servers for the names a CS2 player needs, in turns, over several rounds.
      Plain UDP; returns Servers (median, spread between the 10th and 90th percentile, failures) and Advice. Read-only.
    #>
    [CmdletBinding()] param([ValidateRange(1, 50)][int]$Rounds = 6, [ValidateRange(100, 5000)][int]$TimeoutMs = 1000, [switch]$CurrentOnly)
    $data = (Get-CsCatalog).Network.Dns
    $servers = @(Get-CsCurrentDns | Select-Object -Unique | ForEach-Object {
            $ip = $_; $known = @($data.Providers | Where-Object { @($_.IPv4) + $_.IPv6 -contains $ip })
            @{ Name = $(if ($known.Count) { $known[0].Name } else { 'Current' }); Address = $ip; Current = $true } })
    if (-not $CurrentOnly) {
        foreach ($p in $data.Providers) { if (@($servers | ForEach-Object { $_.Address }) -notcontains $p.IPv4[0]) { $servers += @{ Name = $p.Name; Address = $p.IPv4[0]; Current = $false } } }
    }
    foreach ($s in $servers) { $s.Times = New-Object System.Collections.ArrayList; $s.Sent = 0; $s.Silent = $false }
    # One query each that does not count: the first one also loads code and the caches of the servers.
    foreach ($s in $servers) { [void](Send-CsDnsQuery $s.Address $data.TestNames[0] $TimeoutMs) }
    for ($r = 0; $r -lt $Rounds; $r++) {
        foreach ($name in $data.TestNames) {
            foreach ($s in $servers) {
                if ($s.Silent) { continue }
                $s.Sent++
                $ms = Send-CsDnsQuery $s.Address $name $TimeoutMs
                if ($null -ne $ms) { [void]$s.Times.Add([double]$ms) }
                $s.Silent = $s.Sent -ge 5 -and -not $s.Times.Count
            }
        }
    }
    $rows = @(foreach ($s in $servers) {
            $t = @($s.Times); $median = $null; $spread = $null   # not $(if): an empty result becomes {} in JSON
            if ($t.Count) {
                $median = [math]::Round((Get-CsPercentile $t 50), 1)
                $spread = [math]::Round((Get-CsPercentile $t 90) - (Get-CsPercentile $t 10), 1)
            }
            [pscustomobject]@{
                Name = $s.Name; Address = $s.Address; Current = $s.Current; Queries = $s.Sent; Failed = $s.Sent - $t.Count
                FailPercent = [math]::Round(100 * ($s.Sent - $t.Count) / [math]::Max(1, $s.Sent), 1)
                MedianMs = $median; SpreadMs = $spread
            }
        })
    $advice = $null
    if (-not $CurrentOnly) { $advice = Get-CsDnsAdvice $rows $data }
    [pscustomobject]@{ Servers = $rows; Advice = $advice }
}

function Show-CsDnsTest($Result) {
    Write-Host ('  {0,-12} {1,-26} {2,9} {3,9} {4,8}' -f 'Server', 'Address', 'Median', 'Spread', 'Failed')
    foreach ($s in $Result.Servers) {
        $median = if ($null -ne $s.MedianMs) { '{0:N1} ms' -f $s.MedianMs } else { '-' }
        $spread = if ($null -ne $s.SpreadMs) { '{0:N1} ms' -f $s.SpreadMs } else { '-' }
        Write-Host ('  {0,-12} {1,-26} {2,9} {3,9} {4,8}{5}' -f $s.Name, $s.Address, $median, $spread, "$($s.Failed)/$($s.Queries)", $(if ($s.Current) { '  in use' })) -ForegroundColor $(if ($s.Current) { 'White' } else { 'DarkGray' })
    }
    if ($Result.Advice) { Write-Host "  $($Result.Advice)" }
}
