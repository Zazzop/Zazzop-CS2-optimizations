# Connection test: latency, jitter, loss, route, path MTU, DNS and latency under load. Read-only. How to read it: docs\NETWORK.md.

# ---------------------------------------------------------------- numbers
# Linear interpolation between the two nearest samples.
function Get-CsPercentile([double[]]$Values, [double]$Percent) {
    $v = @($Values | Sort-Object)
    if (-not $v.Count) { return $null }
    $pos = ($v.Count - 1) * $Percent / 100
    $low = [int][math]::Floor($pos); $high = [int][math]::Ceiling($pos)
    $v[$low] + ($v[$high] - $v[$low]) * ($pos - $low)
}

# Samples in the order they were taken, $null for a lost one. Jitter is the mean absolute difference between consecutive
# samples; a lost one breaks the chain, so no difference is taken across it.
function Get-CsLatencyStats([object[]]$Samples) {
    $all = @($Samples)
    $ok = @($all | Where-Object { $null -ne $_ } | ForEach-Object { [double]$_ })
    $steps = @(for ($i = 1; $i -lt $all.Count; $i++) { if ($null -ne $all[$i] -and $null -ne $all[$i - 1]) { [math]::Abs($all[$i] - $all[$i - 1]) } })
    $burst = 0; $run = 0
    foreach ($s in $all) { if ($null -eq $s) { $run++; if ($run -gt $burst) { $burst = $run } } else { $run = 0 } }
    $r = [pscustomobject]@{
        Sent = $all.Count; Lost = $all.Count - $ok.Count; LossPercent = [math]::Round(100 * ($all.Count - $ok.Count) / [math]::Max(1, $all.Count), 2); LongestLoss = $burst
        MinMs = $null; P50Ms = $null; P95Ms = $null; P99Ms = $null; MaxMs = $null; JitterMs = $null
    }
    if ($ok.Count) {
        $m = $ok | Measure-Object -Minimum -Maximum
        $r.MinMs = [math]::Round($m.Minimum, 1); $r.MaxMs = [math]::Round($m.Maximum, 1)
        $r.P50Ms = [math]::Round((Get-CsPercentile $ok 50), 1)
        $r.P95Ms = [math]::Round((Get-CsPercentile $ok 95), 1)
        $r.P99Ms = [math]::Round((Get-CsPercentile $ok 99), 1)
    }
    if ($steps.Count) { $r.JitterMs = [math]::Round(($steps | Measure-Object -Average).Average, 2) }
    $r
}

function Get-CsBufferbloatGrade([double]$AddedMs, $Grades) {
    foreach ($g in $Grades) { if ($AddedMs -lt $g.Below) { return $g.Grade } }
    'F'
}

# ---------------------------------------------------------------- the network
# The interface and gateway of the default route: the one with the lowest metric, IPv4 first.
function Get-CsNetworkPath {
    foreach ($prefix in '0.0.0.0/0', '::/0') {
        $route = @(Get-NetRoute -DestinationPrefix $prefix -ErrorAction SilentlyContinue | Sort-Object { [long]$_.RouteMetric + [long]$_.InterfaceMetric })[0]
        if (-not $route) { continue }
        $hop = "$($route.NextHop)"
        return [pscustomobject]@{
            InterfaceIndex = [int]$route.ifIndex; Interface = "$($route.InterfaceAlias)"; Family = $(if ($prefix -eq '::/0') { 'IPv6' } else { 'IPv4' })
            Gateway = $(if ($hop -in '0.0.0.0', '::', '') { $null } else { $hop })   # a VPN or mobile link has none
        }
    }
}

# Round trip in ms, or nothing. Windows reports whole milliseconds, so the time is taken here, unless this PC was busy
# in between and the two do not match.
function Send-CsPing($Ping, [string]$Address, [int]$TimeoutMs = 1000) {
    try {
        $clock = [System.Diagnostics.Stopwatch]::StartNew()
        $reply = $Ping.Send($Address, $TimeoutMs)
        $ms = $clock.Elapsed.TotalMilliseconds
        if ($reply.Status -ne [System.Net.NetworkInformation.IPStatus]::Success) { return }
        if ($ms - $reply.RoundtripTime -gt 2) { [double]$reply.RoundtripTime } else { $ms }
    } catch [System.Net.NetworkInformation.PingException] { Write-Verbose "${Address}: $($_.Exception.Message)" }
}

# Pings all targets in turns. $Targets: Name, Address. One that never answers in the first 5 rounds is left out after that,
# because it would only slow down the others. $OnSample gets target, ms.
function Measure-CsLatency([object[]]$Targets, [int]$Rounds, [int]$IntervalMs, [scriptblock]$OnSample) {
    $ping = New-Object System.Net.NetworkInformation.Ping
    $set = @(foreach ($t in $Targets) { [pscustomobject]@{ Name = $t.Name; Address = $t.Address; Samples = New-Object System.Collections.ArrayList; Answered = $false } })
    try {
        foreach ($t in $set) { [void](Send-CsPing $ping $t.Address) }   # resolves the neighbour and loads code; not counted
        for ($i = 0; $i -lt $Rounds; $i++) {
            $clock = [System.Diagnostics.Stopwatch]::StartNew()
            foreach ($t in $set) {
                if ($i -ge 5 -and -not $t.Answered) { continue }
                $ms = Send-CsPing $ping $t.Address
                if ($null -ne $ms) { $t.Answered = $true }
                [void]$t.Samples.Add($ms)
                if ($OnSample) { & $OnSample $t $ms }
            }
            $rest = $IntervalMs - $clock.ElapsedMilliseconds
            if ($rest -gt 0 -and $i -lt $Rounds - 1) { Start-Sleep -Milliseconds $rest }
        }
    } finally { $ping.Dispose() }
    foreach ($t in $set) {
        $s = Get-CsLatencyStats @($t.Samples)
        $s | Add-Member -NotePropertyName Name -NotePropertyValue $t.Name
        $s | Add-Member -NotePropertyName Address -NotePropertyValue $t.Address
        $s | Add-Member -NotePropertyName Answers -NotePropertyValue $t.Answered
        $s
    }
}

# Traceroute: all distances at once to find the hops, then one timed ping for each hop that answered.
function Get-CsRoute([string]$Address, [int]$MaxHops = 24, [int]$TimeoutMs = 1000) {
    $data = New-Object byte[] 32
    $probes = @(foreach ($ttl in 1..$MaxHops) {
            $p = New-Object System.Net.NetworkInformation.Ping
            [pscustomobject]@{ Ttl = $ttl; Ping = $p; Task = $p.SendPingAsync($Address, $TimeoutMs, $data, (New-Object System.Net.NetworkInformation.PingOptions $ttl, $true)) }
        })
    try {
        try { [void][System.Threading.Tasks.Task]::WaitAll([System.Threading.Tasks.Task[]]@($probes | ForEach-Object { $_.Task }), $TimeoutMs + 3000) }
        catch { Write-Verbose "Some probes failed: $(Get-CsErrorText $_)" }
        foreach ($p in $probes) {
            $reply = if ($p.Task.Status -eq 'RanToCompletion') { $p.Task.Result }
            $status = if ($reply) { "$($reply.Status)" } else { 'Failed' }
            $hop = [pscustomobject]@{ Hop = $p.Ttl; Address = $null; Ms = $null; Target = $status -eq 'Success' }
            if ($status -in 'Success', 'TtlExpired', 'TimeExceeded') {
                $hop.Address = "$($reply.Address)"
                $clock = [System.Diagnostics.Stopwatch]::StartNew()
                $again = $p.Ping.Send($Address, $TimeoutMs, $data, (New-Object System.Net.NetworkInformation.PingOptions $p.Ttl, $true))
                if ("$($again.Status)" -eq $status) { $hop.Ms = [math]::Round($clock.Elapsed.TotalMilliseconds, 1) }
            }
            $hop
            if ($hop.Target) { break }
        }
    } catch [System.Net.NetworkInformation.PingException] { Write-Verbose "Route stopped: $(Get-CsErrorText $_)" }
    finally { foreach ($p in $probes) { $p.Ping.Dispose() } }
}

# What happens to a packet of this size (IPv4, headers included) that may not be split: Success, PacketTooBig (a router or
# this PC says so) or Silent.
function Test-CsMtuSize($Ping, [string]$Address, [int]$Mtu) {
    $options = New-Object System.Net.NetworkInformation.PingOptions 64, $true
    $data = New-Object byte[] ($Mtu - 28)   # 20 bytes IP and 8 bytes ICMP header
    for ($try = 0; $try -lt 2; $try++) {
        try { $status = "$($Ping.Send($Address, 800, $data, $options).Status)" } catch [System.Net.NetworkInformation.PingException] { return 'Silent' }
        if ($status -in 'Success', 'PacketTooBig') { return $status }
    }
    'Silent'
}

# Largest IPv4 packet that gets through in one piece, up to 1500, or nothing when the target answers no large pings at all.
# Reported: a router named the limit. Without that, a firewall that only drops large pings looks the same.
function Get-CsPathMtu([string]$Address) {
    $ping = New-Object System.Net.NetworkInformation.Ping
    try {
        $first = Test-CsMtuSize $ping $Address 1500
        if ($first -eq 'Success') { return [pscustomobject]@{ Bytes = 1500; Reported = $true } }
        $reported = $first -eq 'PacketTooBig'
        $good = 1000; $bad = 1500
        if ((Test-CsMtuSize $ping $Address $good) -ne 'Success') { return $null }
        while ($bad - $good -gt 1) {
            $mid = [int][math]::Floor(($good + $bad) / 2)
            $status = Test-CsMtuSize $ping $Address $mid
            if ($status -eq 'Success') { $good = $mid } else { $bad = $mid; if ($status -eq 'PacketTooBig') { $reported = $true } }
        }
        [pscustomobject]@{ Bytes = $good; Reported = $reported }
    } finally { $ping.Dispose() }
}

# Bytes the interface has received and sent since it came up.
function Get-CsTraffic([int]$InterfaceIndex, [string]$Family = 'IPv4') {
    foreach ($n in [System.Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces()) {
        try {
            $p = $n.GetIPProperties()
            $i = if ($Family -eq 'IPv6') { $p.GetIPv6Properties() } else { $p.GetIPv4Properties() }
            if ($i.Index -eq $InterfaceIndex) { $s = $n.GetIPStatistics(); return [pscustomobject]@{ Received = $s.BytesReceived; Sent = $s.BytesSent; Time = [datetime]::UtcNow } }
        } catch [System.Net.NetworkInformation.NetworkInformationException] { Write-Verbose "$($n.Name) does not use $Family" }
    }
}

# Valve's relays that answer fastest from here. The list is public; the request holds nothing but the app ID of CS2.
function Get-CsSteamRelays([int]$Nearest = 5) {
    $url = (Get-CsCatalog).Network.Diagnostics.RelayConfig
    [System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor [System.Net.SecurityProtocolType]::Tls12
    $config = Invoke-RestMethod -Uri $url -UseBasicParsing -TimeoutSec 10 -ErrorAction Stop
    $probes = @(foreach ($pop in $config.pops.PSObject.Properties) {
            $relay = @(Get-CsProp $pop.Value 'relays')[0]
            $ip = ConvertTo-CsDnsAddress "$(Get-CsProp $relay 'ipv4')" -AsServer   # the reply is input: only a plain address is pinged
            if (-not $ip) { continue }
            $p = New-Object System.Net.NetworkInformation.Ping
            [pscustomobject]@{ Code = $pop.Name; Place = "$(Get-CsProp $pop.Value 'desc')"; Address = $ip.Address; Ping = $p; Task = $p.SendPingAsync($ip.Address, 1000) }
        })
    if (-not $probes.Count) { throw 'the relay list has no addresses' }
    try {
        try { [void][System.Threading.Tasks.Task]::WaitAll([System.Threading.Tasks.Task[]]@($probes | ForEach-Object { $_.Task }), 5000) }
        catch { Write-Verbose "Some relays failed: $(Get-CsErrorText $_)" }
        $near = @($probes | Where-Object { $_.Task.Status -eq 'RanToCompletion' -and "$($_.Task.Result.Status)" -eq 'Success' } | Sort-Object { $_.Task.Result.RoundtripTime } | Select-Object -First $Nearest)
        if ($near.Count) { Measure-CsLatency @($near | ForEach-Object { @{ Name = $_.Place; Address = $_.Address } }) 10 100 }
    } finally { foreach ($p in $probes) { $p.Ping.Dispose() } }
}

# ---------------------------------------------------------------- the test
function Test-CsNetwork {
    <#
      Measures the connection and returns one object; Show-CsNetworkTest prints it. Changes nothing. About 40 seconds.
      -Target        more addresses to ping (names are resolved once)
      -Steam         also ping the nearest Valve relays (asks Valve's public API for the list)
      -WhileLoading  measure a second time while YOU download something big: latency under load (bufferbloat)
      -WaitForLoad   runs before the second measurement; the default asks for Enter
    #>
    [CmdletBinding()]
    param(
        [ValidateRange(10, 5000)][int]$Rounds = 120, [ValidateRange(50, 10000)][int]$IntervalMs = 200,
        [string[]]$Target, [switch]$Steam, [switch]$WhileLoading,
        [scriptblock]$WaitForLoad = { Read-Host '  Start a big download now (for example a game in Steam), wait until it runs at full speed, then press Enter' | Out-Null }
    )
    $data = (Get-CsCatalog).Network
    $limits = $data.Diagnostics.Limits
    $r = [pscustomobject]@{
        Created = Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm:ss'; Path = $null; Adapters = @(); Tcp = @(); Latency = @(); Loaded = @(); Bufferbloat = $null
        Relays = @(); Dns = $null; Route = @(); PathMtu = $null; Findings = @()
    }
    $r.Path = Get-CsNetworkPath
    # A part that fails is reported, the others still run. Nothing is printed here: -Json must stay clean.
    $problems = @()
    try { $r.Adapters = @(Get-CsNetAdapters | Select-Object -Property * -ExcludeProperty Properties, Guid) } catch { $problems += New-CsCheck 'Adapters' 'skip' "not read ($(Get-CsErrorText $_))" }
    $r.Tcp = @(Get-CsTcpChecks)
    if (-not $r.Path) {
        $r.Findings = @(New-CsCheck 'Connection' 'fail' 'there is no route to the internet: no cable, no Wi-Fi, or no address from the router')
        return $r
    }

    $public = @(if ($r.Path.Family -eq 'IPv6') { $data.Diagnostics.TargetsV6 } else { $data.Diagnostics.TargetsV4 })
    foreach ($t in @($Target | Where-Object { $_ })) {
        $ip = ConvertTo-CsDnsAddress $t
        if (-not $ip) {
            try { $ip = [pscustomobject]@{ Address = "$(@([System.Net.Dns]::GetHostAddresses($t))[0])" } }
            catch [System.Net.Sockets.SocketException] { throw "The target '$t' was not found" }
        }
        $public += @{ Name = $t; Address = $ip.Address }
    }
    $targets = @(if ($r.Path.Gateway) { @{ Name = 'Router'; Address = $r.Path.Gateway } }) + $public
    $r.Latency = @(Measure-CsLatency $targets $Rounds $IntervalMs)

    $r.Dns = Test-CsDns -Rounds 3 -CurrentOnly
    $far = @($r.Latency | Where-Object { $_.Name -ne 'Router' -and $_.Answers })
    if ($far.Count) {
        $r.Route = @(Get-CsRoute $far[0].Address)
        if ($r.Path.Family -eq 'IPv4') { $r.PathMtu = Get-CsPathMtu $far[0].Address }
    }
    if ($Steam) { try { $r.Relays = @(Get-CsSteamRelays) } catch { $problems += New-CsCheck 'Valve relays' 'skip' "not measured ($(Get-CsErrorText $_))" } }

    if ($WhileLoading) {
        & $WaitForLoad
        $before = Get-CsTraffic $r.Path.InterfaceIndex $r.Path.Family
        $r.Loaded = @(Measure-CsLatency $targets $Rounds $IntervalMs)
        $after = Get-CsTraffic $r.Path.InterfaceIndex $r.Path.Family
        $r.Bufferbloat = Get-CsBufferbloat $r.Latency $r.Loaded $before $after $data.Diagnostics
    }
    $r.Findings = @(Get-CsNetworkFindings $r $limits) + $problems
    $r
}

# Added latency = median under load minus idle median, for the public target where it grew most.
function Get-CsBufferbloat($Idle, $Loaded, $Before, $After, $Data) {
    $r = [pscustomobject]@{ DownMbps = 0; UpMbps = 0; AddedMs = $null; Grade = $null; Target = $null; Note = '' }
    if ($Before -and $After) {
        $seconds = [math]::Max(0.001, ($After.Time - $Before.Time).TotalSeconds)
        $r.DownMbps = [math]::Round(($After.Received - $Before.Received) * 8 / 1e6 / $seconds, 1)
        $r.UpMbps = [math]::Round(($After.Sent - $Before.Sent) * 8 / 1e6 / $seconds, 1)
    }
    if ([math]::Max($r.DownMbps, $r.UpMbps) -lt $Data.Limits.MinLoadMbps) {
        $r.Note = "no real load during the measurement ($($r.DownMbps) Mbit/s down, $($r.UpMbps) up), so there is no grade. Start the download first"
        return $r
    }
    foreach ($l in @($Loaded | Where-Object { $_.Name -ne 'Router' -and $null -ne $_.P50Ms })) {
        $i = @($Idle | Where-Object { $_.Address -eq $l.Address -and $null -ne $_.P50Ms })[0]
        if (-not $i) { continue }
        $added = [math]::Max(0, $l.P50Ms - $i.P50Ms)
        if ($null -eq $r.AddedMs -or $added -gt $r.AddedMs) { $r.AddedMs = [math]::Round($added, 1); $r.Target = $l.Name }
    }
    if ($null -eq $r.AddedMs) { $r.Note = 'no public target answered while the line was busy' }
    else {
        $r.Grade = Get-CsBufferbloatGrade $r.AddedMs $Data.Grades
        $r.Note = 'counts only if the download used the whole line: compare its speed with your contract'
    }
    $r
}

function Get-CsNetworkFindings($Result, $Limits) {
    $router = @($Result.Latency | Where-Object { $_.Name -eq 'Router' })[0]
    $far = @($Result.Latency | Where-Object { $_.Name -ne 'Router' })
    $alive = @($far | Where-Object { $_.Answers })
    $localBad = $false
    if (-not $router) { New-CsCheck 'Router' 'skip' 'this connection has no gateway to ping (VPN or mobile link)' }
    elseif (-not $router.Answers) { New-CsCheck 'Router' 'skip' 'does not answer ping. Many routers are set up like that; it says nothing about the link' }
    elseif (($router.LossPercent -gt $Limits.LossPercent -and $router.Lost -ge $Limits.LostPings) -or $router.P95Ms -gt $Limits.GatewayP95Ms -or $router.JitterMs -gt $Limits.GatewayJitterMs) {
        $localBad = $true
        New-CsCheck 'Router' 'warn' "the way to your own router is not clean: $($router.LossPercent) % lost, 95th percentile $($router.P95Ms) ms, jitter $($router.JitterMs) ms. On Wi-Fi use a cable; on a cable try another cable and port. Some routers also just answer ping late"
    } else { New-CsCheck 'Router' 'ok' "no problem between this PC and the router (median $($router.P50Ms) ms, jitter $($router.JitterMs) ms)" }

    if ($far.Count -and -not $alive.Count) { New-CsCheck 'Internet' 'fail' 'none of the public targets answered: no internet, or ping is blocked on the way' }
    if ($alive.Count) {
        # One target with loss is usually that target, or the way to it. All of them: the line.
        $loss = @($alive | Where-Object { $_.LossPercent -gt $Limits.LossPercent -and $_.Lost -ge $Limits.LostPings })
        $where = if ($localBad) { 'the local link above is the first thing to fix' } elseif ($router -and $router.Answers) { 'the local link looks fine, so it comes from the line or the provider. Repeat at another time of day, then show the provider the numbers' } else { 'the router could not be checked' }
        if ($loss.Count -eq $alive.Count) { New-CsCheck 'Packet loss' 'warn' "$(@($loss | ForEach-Object { "$($_.Name) $($_.LossPercent) %" }) -join ', '): $where" }
        elseif ($loss.Count) { New-CsCheck 'Packet loss' 'skip' "only to $($loss[0].Name) ($($loss[0].LossPercent) %): that target or the way to it, not your line" }
        else { New-CsCheck 'Packet loss' 'ok' "$(($alive | Measure-Object Lost -Sum).Sum) of $(($alive | Measure-Object Sent -Sum).Sum) lost" }
        $jumpy = @($alive | Where-Object { $_.JitterMs -gt $Limits.JitterMs })
        if ($jumpy.Count -eq $alive.Count) { New-CsCheck 'Jitter' 'warn' "$(@($jumpy | ForEach-Object { "$($_.Name) $($_.JitterMs) ms" }) -join ', '): $where. Another device that downloads has the same effect" }
        else { New-CsCheck 'Jitter' 'ok' "$(($alive | Measure-Object JitterMs -Minimum).Minimum) ms" }
    }
    $mtu = $Result.PathMtu
    if ($mtu -and $mtu.Bytes -ge $Limits.MinMtu) { New-CsCheck 'Path MTU' 'ok' "$($mtu.Bytes) bytes$(if ($mtu.Bytes -lt 1500) { ' (below 1500 is normal with PPPoE, DS-Lite or a VPN)' })" }
    elseif ($mtu -and $mtu.Reported) { New-CsCheck 'Path MTU' 'warn' "$($mtu.Bytes) bytes: smaller than the largest packet of Valve's network code ($($Limits.MinMtu)). A VPN or tunnel is the usual reason" }
    elseif ($mtu) { New-CsCheck 'Path MTU' 'skip' "not known: pings above $($mtu.Bytes) bytes vanish without a message, which is usually a firewall that drops large pings" }
    $dns = if ($Result.Dns) { @($Result.Dns.Servers | Where-Object { $_.Current })[0] }
    if ($dns -and $null -eq $dns.MedianMs) { New-CsCheck 'DNS' 'warn' "$($dns.Address) did not answer. Run scripts\Dns.ps1 -Test" }
    elseif ($dns) { New-CsCheck 'DNS' $(if ($dns.Failed) { 'warn' } else { 'ok' }) "$($dns.Address): median $($dns.MedianMs) ms, $($dns.Failed) of $($dns.Queries) failed" }
    $b = $Result.Bufferbloat
    if ($b -and $b.Grade) {
        $detail = "grade $($b.Grade): $($b.AddedMs) ms more under load ($($b.DownMbps) Mbit/s down, $($b.UpMbps) up; $($b.Note))"
        if ($b.Grade -in 'A+', 'A') { New-CsCheck 'Bufferbloat' 'ok' $detail }
        else { New-CsCheck 'Bufferbloat' 'warn' "$detail. The queue is in the router or modem: turn on SQM (CAKE or fq_codel) there, or limit the download. No setting in Windows fixes it" }
    } elseif ($b) { New-CsCheck 'Bufferbloat' 'skip' $b.Note }
}

function Show-CsLatency($Rows) {
    Write-Host ('  {0,-28} {1,6} {2,8} {3,8} {4,8} {5,8} {6,8}' -f 'Target', 'Lost', 'Median', 'P95', 'P99', 'Max', 'Jitter')
    foreach ($t in $Rows) {
        if (-not $t.Answers) { Write-Host ('  {0,-28} no answer' -f $t.Name) -ForegroundColor DarkGray; continue }
        Write-Host ('  {0,-28} {1,4} % {2,8:N1} {3,8:N1} {4,8:N1} {5,8:N1} {6,8:N2}' -f $t.Name, $t.LossPercent, $t.P50Ms, $t.P95Ms, $t.P99Ms, $t.MaxMs, $t.JitterMs)
    }
}

function Show-CsNetworkTest($Result) {
    Write-Step 'Network adapters'
    foreach ($a in $Result.Adapters) { Show-CsNetAdapter $a }
    Write-Step 'TCP/IP settings (downloads and web, not the ping in a match)'
    foreach ($c in $Result.Tcp) { Show-CsCheck $c }
    if ($Result.Latency.Count) {
        Write-Step 'Latency when idle (ms)'
        Show-CsLatency $Result.Latency
    }
    if ($Result.Loaded.Count) { Write-Step 'Latency while loading (ms)'; Show-CsLatency $Result.Loaded }
    if ($Result.Relays.Count) { Write-Step 'Nearest Valve relays (ms). FACEIT uses its own servers'; Show-CsLatency $Result.Relays }
    if ($Result.Route.Count) {
        Write-Step 'Route'
        foreach ($h in $Result.Route) { Write-Host ('  {0,3}  {1,-40} {2}' -f $h.Hop, $(if ($h.Address) { $h.Address } else { '*' }), $(if ($null -ne $h.Ms) { "$($h.Ms) ms" })) -ForegroundColor DarkGray }
    }
    Write-Step 'Result'
    foreach ($c in $Result.Findings) { Show-CsCheck $c }
}

function Start-CsNetworkMonitor {
    <#
      Pings the router and the public targets for some minutes and writes every sample to a new CSV file (time, target,
      address, ms, lost). Stop earlier with Ctrl+C: what was measured stays in the file. Returns the statistics.
    #>
    [CmdletBinding()] param([Parameter(Mandatory)][ValidateRange(0.05, 1440)][double]$Minutes, [Parameter(Mandatory)][string]$Path, [ValidateRange(100, 60000)][int]$IntervalMs = 1000)
    $file = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path)
    if (Test-Path -LiteralPath $file) { throw "$file exists already: choose another name" }
    $net = Get-CsNetworkPath   # not $path: that is the parameter
    if (-not $net) { throw 'There is no route to the internet' }
    $data = (Get-CsCatalog).Network.Diagnostics
    $targets = @(if ($net.Gateway) { @{ Name = 'Router'; Address = $net.Gateway } }) + @(if ($net.Family -eq 'IPv6') { $data.TargetsV6 } else { $data.TargetsV4 })
    $culture = [Globalization.CultureInfo]::InvariantCulture
    $writer = New-Object System.IO.StreamWriter $file, $false, (New-Object System.Text.UTF8Encoding $false)
    $writer.AutoFlush = $true
    try {
        $writer.WriteLine('Time,Target,Address,Ms,Lost')
        $write = {
            param($Item, $Ms)
            $lost = $null -eq $Ms
            $writer.WriteLine((@((Get-Date).ToString('yyyy-MM-ddTHH:mm:ss.fff', $culture), $Item.Name, $Item.Address, $(if (-not $lost) { ([double]$Ms).ToString('0.0', $culture) }), [int]$lost) -join ','))
        }.GetNewClosure()
        Measure-CsLatency $targets ([math]::Max(1, [int][math]::Ceiling($Minutes * 60000 / $IntervalMs))) $IntervalMs $write
    } finally { $writer.Dispose() }
}
