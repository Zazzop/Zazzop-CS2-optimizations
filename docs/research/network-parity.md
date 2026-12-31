# Network: PowerShell engine and Go command

> **Done on 2026-12-31:** `Diagnostics.ps1`, `scripts/NetworkTest.ps1`, `scripts/Dns.ps1` and the step `Dns` are removed. All change types stay for old backups, `NicDns` too, and so do the step `Network` and its options `ResetTcp`, `QosDscp` and `PreferWifi5GHz`. Dropped: the load test with your own download, and ping, route and MTU over IPv6. The rest of this page is the comparison from before.

Which command replaces which part of the engine, so the PowerShell duplicates can be removed. Compared on 2026-12-31:
`engine/modules/Network/*.ps1`, `engine/scripts/NetworkTest.ps1` and `engine/scripts/Dns.ps1` against `internal/netx`.

**Same** = the Go command does at least the same. **Differs** = replaced on purpose by something else, see the note.
**Gap** = only the engine can do it.

## Measuring (Diagnostics.ps1, scripts/NetworkTest.ps1)

| Engine | Go command | State | Note |
|---|---|---|---|
| `Measure-CsLatency`, `Get-CsLatencyStats`, `Send-CsPing` | `network ping` | Same | Median, p95, p99, jitter, loss. Gateway, 1.1.1.1 and Valve relays |
| `NetworkTest.ps1 -Target` | `network ping --targets` | Same | Also for `plot`, `monitor`, `mtu` |
| `NetworkTest.ps1 -Steam`, `Get-CsSteamRelays` | `network servers`, `network ping --pop` | Same | All locations, sorted, compared with the last run |
| `NetworkTest.ps1 -Monitor -Csv`, `Start-CsNetworkMonitor` | `network monitor`, `network plot --csv` | Differs | `monitor` stores spikes with their time and place in the history. The list of every ping is `plot --csv` |
| `Get-CsRoute` | `network route` | Same | Also loss per hop (`--pathping`) |
| `Test-CsMtuSize`, `Get-CsPathMtu` | `network mtu` | Same | Also tests a 1328 byte UDP packet, for networks that drop large pings |
| `NetworkTest.ps1 -WhileLoading`, `Get-CsBufferbloat`, `Get-CsBufferbloatGrade`, `Get-CsTraffic` | `network bufferbloat` | Differs | Makes the load itself and refuses a grade when the line was not loaded. The engine waits for a download the user starts |
| `Get-CsNetworkPath` | part of `network analyze` | Same | IPv4 only, see gaps |
| `Get-CsNetworkFindings`, `Show-CsNetworkTest` | `network analyze`, findings of `monitor` and `mtu` | Same | |

## DNS (Dns.ps1, scripts/Dns.ps1)

| Engine | Go command | State | Note |
|---|---|---|---|
| `Test-CsDns`, `Send-CsDnsQuery`, `Get-CsCurrentDns` | `network dns test` | Same | Also measures names that are not in the cache of the server |
| `Get-CsDnsAdvice` | `network dns test`, field `advice` | Same | Same limits: 10 ms and 30 % faster, or the current server fails more than 5 % |
| `Dns.ps1 -Set <provider>` | `network dns set --provider` | Differs | Changes one adapter, not every connected one. IPv6 only with `--ipv6` |
| `Dns.ps1 -Set <addresses>` | `network dns set --servers` | Same | |
| `Dns.ps1 -Set Automatic` | `network dns set --provider auto` | Same | |
| `Dns.ps1 -FlushCache` | `network reset --dns` | Same | |
| Domain PC and per-network DNS are left alone | `network dns set` | Same | Go also warns before a private server that is not the router is dropped |

## TCP (Tcp.ps1, option `ResetTcp`)

| Engine | Go command | State | Note |
|---|---|---|---|
| `Get-CsTcpSettings`, `Get-CsTcpLeftovers`, `Get-CsTcpChecks` | `network tcp` | Same | |
| `Get-CsTcpRepairs`, `Set-CsTcpValue`, types `TcpSettings`, `TcpRegistry` | `network tcp reset` | Same | Only values that differ from the default |
| `NetworkThrottlingIndex` back to 10 | `network tcp reset` | Same | `windows tweaks defaults` covers the same value |
| Offloads and flow control back to the driver default | `network nic tune --repair` | Same | Includes `*RSS` |

## Adapters (Adapters.ps1, Network.ps1)

| Engine | Go command | State | Note |
|---|---|---|---|
| `Get-CsNetAdapters`, `Get-CsNicProperties`, `Show-CsNetAdapter` | `network nic` | Same | Value, driver default and evidence class for every keyword |
| `Get-CsNicChecks`: half duplex, slow link, fixed speed, I225/I226 with EEE, offloads off, old driver | `network analyze` | Same | |
| `Watched` keywords (buffers, jumbo, roaming) | `network nic` | Differs | Shown next to the driver default, no separate message |
| Energy-Efficient Ethernet, selective suspend, "turn off this device" | `network nic tune` | Same | Measured before and after the change |
| Vendor power saving (Green Ethernet, Giga Lite, ULP and others) | `network nic tune --vendor-power-saving` | Differs | On by default in the engine. No vendor documents a gain, so it is opt-in here |
| Interrupt moderation off (tier Extreme) | `network nic tune --experimental-interrupt-moderation` | Same | |
| RSS on | `network nic tune --repair` | Differs | Back to the driver default instead of always 1 |

## Gaps

| Only in the engine | Why it is not in Go | Before removing it |
|---|---|---|
| Bindings `ms_lltdio`, `ms_rspndr`, `ms_lldp`, `ms_server` and NetBIOS off | Debloat, no effect on the game | Keep the engine step |
| `-QosDscp`: DSCP 46 for cs2.exe | Helps only when the own router uses the mark, and only for the upload | Decide whether to keep it as an experiment |
| `-PreferWifi5GHz` (`RoamingPreferredBandType`) | The tool cannot know which band is better. `network analyze` reports a 2.4 GHz connection | Keep the engine option |
| Intel Wi-Fi `uAPSDSupport`, `MIMOPowerSaveMode` | No measurement shows a gain, and the development PC has no active Wi-Fi link to test with | Keep the engine step |
| `*IdleRestriction` = 1 | Only matters while nobody uses the PC | Can be dropped |
| Load test with the user's own download | `network bufferbloat` makes its own load. It does not work where Cloudflare's test server is blocked, except with `--endpoint` | Can be dropped |
| Ping, route and MTU over IPv6 | Valve publishes no IPv6 relays, so IPv6 says nothing about the match | Can be dropped, except for lines without IPv4 |

## Removing the PowerShell parts

- The engine can also be used alone (docs/ARCHITECTURE.md). Without these scripts it no longer tests the connection by itself.
- `scripts/NetworkTest.ps1` and `scripts/Dns.ps1` are started only by the engine menu (`src/UI/MenuData.ps1`). `Diagnostics.ps1`
  can go with them, except `Get-CsNetworkPath` and `Get-CsPercentile`, if a part that stays still uses them.
- The option `ResetTcp` is a parameter of `Install.ps1`, `scripts/Apply.ps1` and `scripts/Preview.ps1`, and an entry in the menu.
- `Dns.ps1`, `Tcp.ps1` and `Network.ps1` must keep their change types (`NicDns`, `TcpSettings`, `TcpRegistry`, `NicProps`,
  `NicPower`): the engine restores its own backups with them, `cs2opt rollback` does not. `src/Validation/Health.ps1` also calls
  `Test-CsDnsSame`.
- `Network.ps1` stays for the gaps above. Remove `NicProperties` from `Network.psd1` only when every profile that runs the
  engine step also runs `network nic tune`.
