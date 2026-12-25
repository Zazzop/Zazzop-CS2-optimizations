# Every entry with its reason, default and source: docs\NETWORK.md.
@{
    Safe = @{
        # Network adapter advanced properties, by standard / vendor registry keyword, so they work
        # whatever the driver language. A keyword is set only if the adapter has it and accepts the value.
        # Standard keywords start with *: https://learn.microsoft.com/windows-hardware/drivers/network/standardized-inf-keywords-for-network-devices
        NicProperties = @{
            # Energy Efficient Ethernet. Intel names turning it off as the mitigation for the I225-V:
            # https://www.intel.com/content/www/us/en/support/articles/000093989/ethernet-products.html
            '*EEE' = '0'; 'EEE' = '0'
            # Realtek: energy saving on the running link
            'AdvancedEEE' = '0'; 'EnableGreenEthernet' = '0'; 'GigaLite' = '0'; 'PowerSavingMode' = '0'; 'AutoDisableGigabit' = '0'
            # Intel: the same
            'EEELinkAdvertisement' = '0'; 'ULPMode' = '0'; 'SipsEnabled' = '0'; 'ReduceSpeedOnPowerDown' = '0'
            # ASIX USB adapters
            'GreenEthernet' = '0'
            # Suspends an idle adapter, mostly USB: https://learn.microsoft.com/windows-hardware/drivers/network/ndis-selective-suspend
            '*SelectiveSuspend' = '0'
            # Newer drivers (NetAdapterCx): power down only while nobody uses the PC. 0, the default, allows it at any time.
            # https://learn.microsoft.com/windows-hardware/drivers/network/standardized-inf-keywords-for-power-management
            '*IdleRestriction' = '1'
            # Spread receive work over cores (the Windows default)
            '*RSS' = '1'
        }
        # Keywords whose numbers mean something only for one vendor and one kind of adapter.
        # Intel Wi-Fi: https://www.intel.com/content/www/us/en/support/articles/000005585/wireless/legacy-intel-wireless-products.html
        VendorProperties = @(
            # U-APSD: power saving that Intel says can lower receive throughput with some access points. Off is Intel's default.
            @{ Vendor = 'Intel'; Kind = 'Wi-Fi'; Set = @{ 'uAPSDSupport' = '0' } }
        )
        # Protocol bindings turned off on physical adapters: link-layer discovery and SMB server.
        NicBindings = @('ms_lltdio', 'ms_rspndr', 'ms_lldp', 'ms_server')
    }
    Aggressive = @{
        VendorProperties = @(
            # MIMO power save: "No SMPS" keeps every antenna on. Costs a laptop some battery. Default 0 (Auto).
            @{ Vendor = 'Intel'; Kind = 'Wi-Fi'; Set = @{ 'MIMOPowerSaveMode' = '3' } }
        )
    }
    Extreme = @{
        # Microseconds at best, and more CPU time while something downloads:
        # https://learn.microsoft.com/windows-server/networking/technologies/network-subsystem/net-sub-performance-tuning-nics
        NicProperties = @{ '*InterruptModeration' = '0' }
    }
    Retired = @{}

    # Opt-in (-PreferWifi5GHz). 5 GHz has less interference but less range, so this tool cannot know which one is better.
    PreferWifi5GHz = @{ Vendor = 'Intel'; Kind = 'Wi-Fi'; Set = @{ 'RoamingPreferredBandType' = '2' } }

    # Work the adapter takes over from the CPU. Stays at the driver default. Reported when somebody turned it off;
    # -ResetTcp puts the driver default back.
    Offloads = @(
        '*IPChecksumOffloadIPv4', '*TCPChecksumOffloadIPv4', '*TCPChecksumOffloadIPv6', '*UDPChecksumOffloadIPv4', '*UDPChecksumOffloadIPv6'
        '*TCPUDPChecksumOffloadIPv4', '*TCPUDPChecksumOffloadIPv6', '*LsoV1IPv4', '*LsoV2IPv4', '*LsoV2IPv6', '*FlowControl'
    )
    # Only reported when they differ from the driver default.
    Watched = @('*ReceiveBuffers', '*TransmitBuffers', '*NumRssQueues', '*JumboPacket', 'IbssTxPower', 'RoamAggressiveness', 'ThroughputBoosterEnabled')

    # PCI and USB vendor IDs of network adapters.
    PciVendors = @{
        '8086' = 'Intel'; '10EC' = 'Realtek'; '1969' = 'Qualcomm Atheros'; '1A56' = 'Killer'; '11AB' = 'Marvell'; '1D6A' = 'Marvell Aquantia'
        '14C3' = 'MediaTek'; '168C' = 'Qualcomm Atheros'; '17CB' = 'Qualcomm'; '14E4' = 'Broadcom'
    }
    UsbVendors = @{ '0BDA' = 'Realtek'; '0B95' = 'ASIX'; '0E8D' = 'MediaTek'; '2357' = 'TP-Link'; '8086' = 'Intel' }

    # Notes about certain chips. IDs: https://github.com/torvalds/linux/blob/master/drivers/net/ethernet/intel/igc/igc_hw.h
    DeviceNotes = @(
        @{
            VendorId = '8086'; DeviceIds = @('15F2', '15F3', '125B', '125C'); Keywords = @('*EEE', 'EEELinkAdvertisement')
            Note = 'Intel I225/I226 with Energy Efficient Ethernet on. Intel suggests turning it off when this chip gets slow or drops the link (published for the I225-V). The Network step does that'
        }
    )
    DriverMaxAgeYears = 4

    # What tweak guides change, with the Windows default. Reported; put back only with -ResetTcp.
    Tcp = @{
        Settings = @(
            @{ Name = 'AutoTuning'; Default = 'Normal'; Allowed = @('Disabled', 'HighlyRestricted', 'Restricted', 'Normal', 'Experimental'); Why = 'anything lower limits the speed of downloads' }
            @{ Name = 'CongestionProvider'; Default = 'CUBIC'; Allowed = @('CTCP', 'DCTCP', 'CUBIC', 'BBR2', 'Default'); Why = 'decides how fast TCP sends; CS2 match traffic is UDP' }
            @{ Name = 'ReceiveSideScaling'; Default = 'Enabled'; Allowed = @('Enabled', 'Disabled'); Why = 'off puts all receive work on one core' }
            @{ Name = 'ReceiveSegmentCoalescing'; Default = 'Enabled'; Allowed = @('Enabled', 'Disabled'); Why = 'off costs CPU time during downloads' }
            @{ Name = 'TaskOffload'; Default = 'Enabled'; Allowed = @('Enabled', 'Disabled'); Why = 'off moves checksum work back to the CPU' }
        )
        # Windows has none of these by default, so "default" means deleting them.
        # Per interface: https://learn.microsoft.com/troubleshoot/windows-server/networking/registry-entry-control-tcp-acknowledgment-behavior
        InterfaceNames = @('TcpAckFrequency', 'TCPNoDelay', 'TcpDelAckTicks')
        GlobalNames = @(
            'TcpAckFrequency', 'TCPNoDelay', 'TcpDelAckTicks', 'DisableTaskOffload', 'EnablePMTUDiscovery', 'EnablePMTUBHDetect'
            'GlobalMaxTcpWindowSize', 'TcpWindowSize', 'SackOpts', 'CongestionAlgorithm', 'TcpMaxDataRetransmissions', 'DefaultTTL'
        )
        # Microsoft KB948066 (gone from the web; quoted by https://support.tibco.com/external/article/90880/rvd-udp-inbound-packet-lossdelay-due-to.html)
        Throttling = @{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; Name = 'NetworkThrottlingIndex'; Kind = 'DWord'; Value = 10; Text = 'NetworkThrottlingIndex: back to 10, the Windows default' }
    }

    # Opt-in (-QosDscp). DSCP 46 (Expedited Forwarding) on cs2.exe traffic. It helps only where your own router
    # prioritises it. Default Wi-Fi mapping puts 46 in the Video queue, not Voice (RFC 8325).
    Qos = @{
        Dscp = 46
        Registry = @(
            # Non-domain PCs ignore QoS policies unless this is set.
            @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\QoS'; Name = 'Do not use NLA'; Kind = 'String'; Value = '1' }
        )
    }

    Dns = @{
        # https://developers.cloudflare.com/1.1.1.1/ip-addresses/
        # https://developers.google.com/speed/public-dns/docs/using
        # https://quad9.net/service/service-addresses-and-features/
        Providers = @(
            @{ Name = 'Cloudflare'; IPv4 = @('1.1.1.1', '1.0.0.1'); IPv6 = @('2606:4700:4700::1111', '2606:4700:4700::1001') }
            @{ Name = 'Google'; IPv4 = @('8.8.8.8', '8.8.4.4'); IPv6 = @('2001:4860:4860::8888', '2001:4860:4860::8844') }
            @{ Name = 'Quad9'; IPv4 = @('9.9.9.9', '149.112.112.112'); IPv6 = @('2620:fe::fe', '2620:fe::9') }
        )
        # What a CS2 player looks up.
        TestNames = @('api.steampowered.com', 'steamcommunity.com', 'store.steampowered.com', 'www.faceit.com', 'api.faceit.com', 'www.microsoft.com')
        # Another server is recommended only when its median is better by both gains, or when the current one fails more often than this.
        MinGainMs = 10
        MinGainPercent = 30
        MaxFailPercent = 5
    }

    Diagnostics = @{
        TargetsV4 = @(@{ Name = 'Cloudflare'; Address = '1.1.1.1' }, @{ Name = 'Google'; Address = '8.8.8.8' })
        TargetsV6 = @(@{ Name = 'Cloudflare'; Address = '2606:4700:4700::1111' }, @{ Name = 'Google'; Address = '2001:4860:4860::8888' })
        # From here on something is reported. Chosen for this tool, not a standard. MinMtu: the largest packet of Valve's
        # network library is 1300 bytes plus 28 bytes of IP and UDP headers:
        # https://github.com/ValveSoftware/GameNetworkingSockets/blob/master/src/steamnetworkingsockets/steamnetworkingsockets_internal.h
        Limits = @{ LossPercent = 0.5; LostPings = 2; GatewayP95Ms = 5; GatewayJitterMs = 2; JitterMs = 5; MinLoadMbps = 5; MinMtu = 1328 }
        # Added latency under load in ms. The scale of the Waveform bufferbloat test: https://www.waveform.com/tools/bufferbloat
        Grades = @(@{ Below = 5; Grade = 'A+' }, @{ Below = 30; Grade = 'A' }, @{ Below = 60; Grade = 'B' }, @{ Below = 200; Grade = 'C' }, @{ Below = 400; Grade = 'D' })
        # Valve's public list of relays (Steam Datagram Relay), no key needed.
        RelayConfig = 'https://api.steampowered.com/ISteamApps/GetSDRConfig/v1/?appid=730'
    }
}
