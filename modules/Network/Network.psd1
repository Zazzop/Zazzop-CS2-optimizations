@{
    Safe = @{
        # Network adapter advanced properties, by standard / vendor registry keyword, so they work
        # whatever the driver language. A keyword is set only if the adapter has it and accepts the value.
        NicProperties = @{
            # Energy saving that can drop the link (Intel suggests EEE off as a mitigation for the I225-V) or add wake-up time
            '*EEE' = '0'; 'EEE' = '0'; 'AdvancedEEE' = '0'; 'EEELinkAdvertisement' = '0'; 'EnableGreenEthernet' = '0'
            'GigaLite' = '0'; 'PowerSavingMode' = '0'; 'AutoDisableGigabit' = '0'; 'ULPMode' = '0'
            'SipsEnabled' = '0'; 'ReduceSpeedOnPowerDown' = '0'; '*SelectiveSuspend' = '0'
            # Spread receive work over cores (the Windows default)
            '*RSS' = '1'
        }
        # Protocol bindings turned off on physical adapters: link-layer discovery and SMB server.
        NicBindings = @('ms_lltdio', 'ms_rspndr', 'ms_lldp', 'ms_server')
    }
    Aggressive = @{ }
    Extreme = @{
        # Microseconds at best, and more CPU time while something downloads.
        NicProperties = @{ '*InterruptModeration' = '0' }
    }
    Retired = @{}
    # Opt-in (-QosDscp). DSCP 46 (Expedited Forwarding) on cs2.exe traffic. It helps only where your own router
    # prioritises it. Default Wi-Fi mapping puts 46 in the Video queue, not Voice (RFC 8325).
    Qos = @{
        Dscp = 46
        Registry = @(
            # Non-domain PCs ignore QoS policies unless this is set.
            @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\QoS'; Name = 'Do not use NLA'; Kind = 'String'; Value = '1' }
        )
    }
}
