# Network

CS2 sends match traffic over UDP, a few small packets per tick. What helps is a link that does not drop, sleep or queue.
No setting in this module makes the distance to the server shorter, so none of them promises a lower ping.

| Part | Command | Changes something |
|---|---|---|
| Connection test | `scripts\NetworkTest.ps1` | no |
| Adapter settings | step `Network` of every profile | yes, Restore undoes it |
| TCP report | part of `NetworkTest.ps1` | no |
| TCP repair | step `Network` with the option `ResetTcp` | yes, only when asked, Restore undoes it |
| DNS | `scripts\Dns.ps1` | only with `-Set` |

## Adapter settings

Settings are chosen by registry keyword, not by their translated name. A keyword is set only when the adapter has it and
its driver lists the value as valid. "Driver" means the default differs between drivers. Values take effect after a reboot.

### Every profile (Safe)

| Setting (keyword) | Set to | Default | Reason | Source |
|---|---|---|---|---|
| Energy Efficient Ethernet (`*EEE`, `EEE`, Realtek `AdvancedEEE`, Intel `EEELinkAdvertisement`) | off | on [1] | the link sleeps between packets. Intel names turning it off as the mitigation for slow or unstable I225-V links | [1] [2] |
| Realtek `EnableGreenEthernet`, `GigaLite`, `PowerSavingMode`, `AutoDisableGigabit`; ASIX `GreenEthernet` | off | driver | power saving on a running link | driver text only, see limits |
| Intel `ULPMode`, `SipsEnabled`, `ReduceSpeedOnPowerDown` | off | driver | the same | driver text only, see limits |
| Selective suspend (`*SelectiveSuspend`) | off | driver, often on for USB adapters | Windows may suspend an idle adapter | [3] |
| Idle power down (`*IdleRestriction`) | 1, only when nobody uses the PC | 0, at any time | the same, for newer drivers | [1] |
| "Allow the computer to turn off this device" | off | on | the same | [3] |
| Receive side scaling (`*RSS`) | on | on | repairs a tweak guide's "off" | [4] |
| Intel Wi-Fi: U-APSD (`uAPSDSupport`) | off | off | Intel: can lower receive throughput with some access points | [5] |
| LLDP and link-layer topology discovery | unbound | bound | not needed to play; less background traffic | - |
| File and printer sharing (`ms_server`) | unbound, unless this PC shares a folder or printer | bound | other PCs can no longer open shares **on this PC**. Opening shares elsewhere still works | - |
| NetBIOS over TCP/IP | off, not on domain PCs | from DHCP | old name broadcasts | - |

### Aggressive

| Setting | Set to | Default | Reason | Source |
|---|---|---|---|---|
| Intel Wi-Fi: MIMO power save (`MIMOPowerSaveMode`) | 3, No SMPS | 0, Auto | all antennas stay on. Costs a laptop some battery | [5] |

### Extreme

| Setting | Set to | Default | Reason | Source |
|---|---|---|---|---|
| Interrupt moderation (`*InterruptModeration`) | off | on | the adapter normally collects packets before it interrupts the CPU. Off saves microseconds at best and costs CPU time while something downloads, which can cost frames. Microsoft calls it a trade-off, and says that such tuning does not shorten the time a packet travels | [4] [6] |

### Only when asked

| Option | Does | Remark |
|---|---|---|
| `PreferWifi5GHz` | Intel Wi-Fi prefers 5 GHz (`RoamingPreferredBandType` = 2, default 0) | less interference, less range. Useful when the PC keeps choosing 2.4 GHz near the router [5] |
| `QosDscp` | marks cs2.exe traffic with DSCP 46 | only a label. It helps only when **your own router** sorts by it; providers usually ignore or remove it. Wi-Fi puts 46 into the Video queue by default ([RFC 8325](https://www.rfc-editor.org/rfc/rfc8325)). Never a guaranteed priority |
| `ResetTcp` | puts TCP settings and turned-off offloads back to their defaults | see below |

### Checked, and left alone

| Setting | Why |
|---|---|
| Checksum offload, large send offload, flow control | Microsoft recommends static offloads also for low latency [4]. The test reports the ones somebody turned off |
| RSS queues | a match is one UDP flow to one server, and one flow stays in one queue. More queues than the driver chose bring nothing |
| Receive and transmit buffers | larger ones help servers that receive a lot [4]. No evidence for a few hundred small packets a second. A value below the driver default is reported |
| Wake on magic packet or pattern | has no effect while the PC runs, and some people need it |
| Transmit power, roaming aggressiveness, throughput booster | Intel's defaults (highest, medium, off) are what its page recommends [5]. Other values are reported. Throughput booster takes air time away from everybody else |
| Packet coalescing (Wi-Fi) | groups broadcast and multicast packets only [5], not the game's |
| Other vendors' Wi-Fi keywords | no public documentation of their numbers was found |
| Realtek, MediaTek, Killer services and "gaming" apps | belong to the Startup and Services modules. The test only names the vendor |

### What the adapter report warns about

- 100 Mbit/s on a gigabit adapter: a damaged or old cable in most cases. A 2.5 Gbit adapter at 1 Gbit/s is normal.
- Half duplex. A fixed speed is mentioned, because gigabit is meant to be negotiated.
- A driver older than four years (a limit of this tool, not an official one).
- Intel I225 and I226 with Energy Efficient Ethernet on. Intel published the advice for the I225-V [2]; [press reports](https://www.tomshardware.com/news/intel-patches-stuttering-ethernet-issues-but-its-just-a-workaround-for-now)
  describe the same for the I226-V. The test does not claim that your adapter has the problem.

## TCP/IP

Match traffic is UDP, so these settings do **not** change the ping in CS2. They matter for downloads, Steam and the web, and tweak
guides often leave them worse than before. The test compares them with the Windows defaults. The option `ResetTcp` repairs them.

| Setting | Windows default | Tweak guides | Effect of the tweak |
|---|---|---|---|
| Receive window auto-tuning | Normal [4] | disabled | downloads are limited to a small window |
| Congestion provider | CUBIC | CTCP, DCTCP, BBR2 | DCTCP is for data centers. BBR2 is not the default |
| RSS, RSC, task offload | enabled | disabled | more CPU work |
| `TcpAckFrequency`, `TCPNoDelay`, `TcpDelAckTicks` | not present | 1, 1, 0 | affects small TCP packets only. Microsoft does not recommend changing the first without careful study [7] |
| `NetworkThrottlingIndex` | 10 | 0xFFFFFFFF | allows more than 10 packets per millisecond while audio plays, 10,000 a second. CS2 needs a few hundred [8] |
| `DisableTaskOffload`, `EnablePMTUDiscovery`, `EnablePMTUBHDetect`, `GlobalMaxTcpWindowSize`, `TcpWindowSize`, `SackOpts`, `CongestionAlgorithm`, `TcpMaxDataRetransmissions`, `DefaultTTL` | not present | various | from Windows 2000 and XP guides. Microsoft lists `TcpWindowSize` as ignored [4] |
| ECN, timestamps | differs between versions | disabled | only shown |
| `NonBestEffortLimit` (QoS) | not present | 0 | frees nothing: a reservation exists only when a program asks for it. Only shown |

`ResetTcp` puts Windows and driver defaults back; Restore brings the previous values back. A value set by a group policy is not touched.

## DNS

DNS turns a name into an address when you log in, open Steam or load a page. A running match does not use it, so it **cannot change the ping**.

- `Dns.ps1 -Test` asks the current servers and Cloudflare, Google and Quad9 for six names over six rounds, in turns, with plain UDP queries
  that skip the Windows cache. Median, spread (10th to 90th percentile) and failures are shown. Most answers come out of the server's
  cache, as in daily use, so the median is mainly the distance to it.
- Another server is recommended only when it is at least 10 ms **and** 30 % faster, or when the current one fails more than 5 % of the queries.
- `-Set` changes connected physical adapters only, never a VPN. The servers entered before are saved per adapter, IPv4 and IPv6
  separately, "automatic" included. Not changed: PCs in a domain, and networks with their own servers in Windows Settings.
- With only IPv4 addresses, Windows may still ask the IPv6 server of the router. The providers bring both.
- Your provider or company may run names that public servers do not know. Quad9 blocks known malicious names.
- A provider that redirects port 53 answers in place of every server; the test cannot see that. Encrypted DNS (DoH) is not measured and not configured.

Addresses: [Cloudflare](https://developers.cloudflare.com/1.1.1.1/ip-addresses/), [Google](https://developers.google.com/speed/public-dns/docs/using), [Quad9](https://quad9.net/service/service-addresses-and-features/).

## Reading the connection test

`NetworkTest.ps1` sends 120 pings to each target over about 25 seconds, then checks DNS, route and MTU. Close downloads first.

| Number | Meaning |
|---|---|
| Median | half of the pings were faster |
| P95, P99 | 95 % and 99 % were faster. The distance to the median is what you feel as spikes |
| Jitter | mean absolute difference between one ping and the next one. A lost ping breaks the chain. This is not the smoothed value of RFC 3550 |
| Lost | no answer within one second. One lost ping of 120 is not reported |
| Path MTU | largest packet that arrives in one piece. 1500 is normal, 1492 with PPPoE. Valve's network code sends up to 1300 bytes plus headers [9]. "Not known" means that large pings disappear without a message, usually in a firewall |
| Route | hops that show `*` or a high time in the middle are normal: routers answer pings last. Only a rise that stays until the end counts |

| Router | Internet targets | Likely place |
|---|---|---|
| bad | bad | Wi-Fi, cable, or the router |
| good | all bad | the line or the provider. Repeat in the evening and show the numbers |
| good | one bad | that target. Not your problem |
| no answer | good | the router ignores pings |

A result counts as bad above 0.5 % loss (at least two pings), 5 ms at the router (P95), or a jitter of 2 ms (router) and 5 ms (internet).
These limits were chosen for this tool. They are not a standard.

`-Steam` pings the nearest relays of Valve's network, from the public list
[`ISteamApps/GetSDRConfig`](https://api.steampowered.com/ISteamApps/GetSDRConfig/v1/?appid=730). It is off by default because it contacts a web
service. A ping to a relay is not the ping in a match, and FACEIT servers are not on the list: use `-Target <address>` for them.

`-Monitor 30 -Csv ping.csv` writes one line per ping for 30 minutes, to compare with the moment a match stuttered.

### Latency under load (bufferbloat)

When a line is full, packets wait in the queue of the router or modem, and the ping rises. `-WhileLoading` measures idle, asks you to
start a big download yourself, then measures again. The added median latency gets a grade, on the scale of the
[Waveform test](https://www.waveform.com/tools/bufferbloat):

| Added latency | below 5 ms | below 30 | below 60 | below 200 | below 400 | more |
|---|---|---|---|---|---|---|
| Grade | A+ | A | B | C | D | F |

The grade counts only when the download used the whole line; the test shows how many Mbit/s it saw and gives no grade below 5.
To test the other direction, upload something.

The fix is in the router: SQM with CAKE or fq_codel, set to the measured speed of the line and lowered until the latency stays down
([bufferbloat.net guide](https://www.bufferbloat.net/projects/bloat/wiki/What_can_I_do_about_Bufferbloat/)). Without such a router, limit the download speed in Steam or wait
with downloads. Nothing in Windows can empty a queue in the router.

This tool does not download anything itself. Cloudflare's measurement endpoints ask for a
[token on every request](https://developers.cloudflare.com/network-quality/reference/measurement-endpoints/), and no terms were found that allow a third-party tool to use them without one.

## Myths

| Claim | What is true |
|---|---|
| "Disable Nagle for lower ping" | Nagle is a part of TCP. CS2 match traffic is UDP |
| "NetworkThrottlingIndex off removes lag" | the limit is far above what the game sends, and applies only while multimedia plays |
| "Windows keeps 20 % of your bandwidth" | only when a program reserves it. Nothing does |
| "Public DNS lowers the ping" | DNS ends before the match starts |
| "Disable auto-tuning" | makes downloads slower. Match traffic does not use it |
| "Disable all offloads" | moves work to the CPU. Useful only as a test when a driver is broken |
| "Set MTU to a magic number" | the right value is the measured one, and Windows finds it by itself |
| "More RSS queues, bigger buffers" | for servers with many connections |
| "DSCP 46 gives the game priority" | only in a router that you set up for it |

## Limits

- The Realtek, ASIX and older Intel power-saving keywords have no public documentation. They come from the drivers, where their names say what
  they do. The step sets them only when the driver lists 0 as valid.
- The Intel Wi-Fi numbers were compared with one driver (AX201, 24.80).
- Wi-Fi signal and channel are not shown: since Windows 11 24H2, reading them needs the location permission.
- With a VPN or a Hyper-V external switch, the default route belongs to a virtual adapter. The test measures it, the DNS step does not change it.

## Sources

1. [Microsoft: power management keywords](https://learn.microsoft.com/windows-hardware/drivers/network/standardized-inf-keywords-for-power-management)
2. [Intel: I225-V speed problem](https://www.intel.com/content/www/us/en/support/articles/000093989/ethernet-products.html)
3. [Microsoft: NDIS selective suspend](https://learn.microsoft.com/windows-hardware/drivers/network/ndis-selective-suspend)
4. [Microsoft: network adapter performance tuning](https://learn.microsoft.com/windows-server/networking/technologies/network-subsystem/net-sub-performance-tuning-nics)
5. [Intel: advanced Wi-Fi settings](https://www.intel.com/content/www/us/en/support/articles/000005585/wireless/legacy-intel-wireless-products.html)
6. [Microsoft: interrupt moderation](https://learn.microsoft.com/windows-hardware/drivers/network/interrupt-moderation)
7. [Microsoft: TcpAckFrequency](https://learn.microsoft.com/troubleshoot/windows-server/networking/registry-entry-control-tcp-acknowledgment-behavior)
8. [TIBCO, quoting Microsoft KB948066, which is no longer online](https://support.tibco.com/external/article/90880/rvd-udp-inbound-packet-lossdelay-due-to.html)
9. [Valve: GameNetworkingSockets source](https://github.com/ValveSoftware/GameNetworkingSockets/blob/master/src/steamnetworkingsockets/steamnetworkingsockets_internal.h)
