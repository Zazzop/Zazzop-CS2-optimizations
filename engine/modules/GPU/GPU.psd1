# GPU settings, all opt-in. Option: the switch that asks for it. Needs / Active: Get-CsGpuState
# properties that must be true before it is set, and that say it is already on.
# HAGS: 2 = on, 1 = off, missing = Windows decides.
@{
    Settings = @(
        @{ Label = 'Hardware-accelerated GPU scheduling'; Option = 'Hags'; Needs = 'HagsSupported'; Active = 'HagsEnabled'; Reboot = $true
           Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers'; Name = 'HwSchMode'; Kind = 'DWord'; Value = 2 }
    )

    # Shown by "cs2opt windows audit" when the maker is in the PC, never written: the driver settings live in the maker's own
    # files, which have no documented registry interface. Checked on 2026-12-31, except the two
    # pages of amd.com: they did not answer. Level: Recommended, Optional, Experimental.
    # NVIDIA is missing on purpose: cs2opt gpu nvidia-profile.
    Advice = @{
        AMD = @(
            @{ Level = 'Recommended'; Title = 'AMD Anti-Lag 2: on (CS2 > Settings > Video > Advanced)'
               Text = 'Built into CS2 by Valve, unlike the old Anti-Lag+. It needs an RDNA GPU (RX 5000 or newer) and Adrenalin 24.6.1 or newer. One test measured a few percent more average FPS without it: compare both.'
               Source = 'https://www.tomshardware.com/pc-components/gpu-drivers/amd-anti-lag-2-sees-production-launch-with-latest-drivers-fsr-31-also-arrives-for-more-games' }
            @{ Level = 'Recommended'; Title = 'Never use the driver with the old Anti-Lag+ (Adrenalin 23.10.1)'
               Text = 'Anti-Lag+ changed code inside the game and got players VAC banned in October 2023. CS2 checks for such drivers at the start. Anti-Lag 2 is something else.'
               Source = 'https://www.tomshardware.com/news/counter-strike-2-check-amd-drivers-anti-lag-plus-prevent-bans' }
            @{ Level = 'Recommended'; Title = 'With a FreeSync display: FreeSync on'
               Text = 'In AMD Software, display settings. Above the refresh rate it has no effect, so an fps limit a little below it keeps it working. Restart CS2 after the change.'
               Source = 'https://help.steampowered.com/en/faqs/view/418E-7A04-B0DA-9032' }
            @{ Level = 'Optional'; Title = 'Shader cache: do not reset it without a reason'
               Text = 'A reset only helps when the cache is damaged. The next matches then stutter until it is filled again.'
               Source = 'https://www.amd.com/en/resources/support-articles/faqs/DH3-012.html' }
            @{ Level = 'Experimental'; Title = 'HYPR-RX'
               Text = 'One switch for several driver features in every game at once. For CS2, use what the game offers itself.'
               Source = 'https://www.amd.com/en/products/software/adrenalin/radeon-software-anti-lag.html' }
        )
        Intel = @(
            @{ Level = 'Recommended'; Title = 'A current driver from Intel, on a laptop first the one of its maker'
               Text = 'Intel fixes and speeds up games through the driver.'
               Source = 'https://www.intel.com/content/www/us/en/download-center/home.html' }
            @{ Level = 'Optional'; Title = 'Low Latency Mode of the driver: try On (Intel Graphics Software > Graphics)'
               Text = 'Intel lists it for older DirectX 9 and 11 games. Some players report stutter with it: measure, and turn it off again when it does not help.'
               Source = 'https://www.intel.com/content/www/us/en/products/details/discrete-gpus/arc/software/graphics-software.html' }
            @{ Level = 'Experimental'; Title = 'Low Latency Mode: On + Boost'
               Text = 'A player reported crashes in another game with an Arc B580; On alone was stable there.'
               Source = 'https://community.intel.com/t5/Intel-Arc-Discrete-Graphics/Battlefield-lab-crash-with-low-latency-mode-quot-On-Boost-quot/td-p/1717977' }
        )
    }
}
