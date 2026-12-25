# GPU settings, all opt-in. Option: the switch that asks for it. Needs / Active: Get-CsGpuState
# properties that must be true before it is set, and that say it is already on.
# HAGS: 2 = on, 1 = off, missing = Windows decides.
@{
    Settings = @(
        @{ Label = 'Hardware-accelerated GPU scheduling'; Option = 'Hags'; Needs = 'HagsSupported'; Active = 'HagsEnabled'; Reboot = $true
           Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers'; Name = 'HwSchMode'; Kind = 'DWord'; Value = 2 }
    )

    # Printed by Show-CsGpuGuidance, never written: the driver settings live in the vendor's own files, which have no
    # documented registry interface. Checked on 2026-12-25. Level: Recommended, Optional, Experimental.
    Guidance = @{
        NVIDIA = @(
            @{ Level = 'Recommended'; Title = 'NVIDIA Reflex: Enabled (CS2 > Settings > Video > Advanced)'
               Text = 'Reflex works inside the game. When it is on, it takes the place of Low Latency Mode in the driver, so that one can stay Off.'
               Source = 'https://www.nvidia.com/en-us/geforce/guides/system-latency-optimization-guide' }
            @{ Level = 'Recommended'; Title = 'With a G-SYNC display: G-SYNC + V-Sync + Reflex together'
               Text = 'Valve recommends all three together. The game then limits itself to slightly below the refresh rate: that is intended. No other fps limit is needed.'
               Source = 'https://help.steampowered.com/en/faqs/view/418E-7A04-B0DA-9032' }
            @{ Level = 'Optional'; Title = 'Without G-SYNC: V-Sync off, and an fps limit your PC always reaches'
               Text = 'V-Sync alone adds delay. A steady limit gives more even frametimes than a frame rate that jumps. Set it in the game (Maximum FPS In Game).'
               Source = 'https://help.steampowered.com/en/faqs/view/418E-7A04-B0DA-9032' }
            @{ Level = 'Optional'; Title = 'Shader Cache Size: 10 GB or more, when the drive has room'
               Text = 'NVIDIA Control Panel > Manage 3D settings. Too small a cache means compiling shaders again, which stutters. A new driver empties it: the first matches after an update can stutter.'
               Source = 'https://www.nvidia.com/content/Control-Panel-Help/vLatest/en-us/mergedProjects/nv3d/Manage_3D_Settings_(reference).htm' }
            @{ Level = 'Experimental'; Title = 'Power management mode: Prefer maximum performance, for cs2.exe only'
               Text = 'Only when the GPU clock drops while you play. It costs heat and power, on a laptop also performance. Never set it for all programs. Reflex "Enabled + Boost" does something similar inside the game.'
               Source = 'https://www.nvidia.com/content/Control-Panel-Help/vLatest/en-us/mergedProjects/nv3d/Manage_3D_Settings_(reference).htm' }
        )
        AMD = @(
            @{ Level = 'Recommended'; Title = 'AMD Anti-Lag 2.0: on (CS2 > Settings > Video > Advanced)'
               Text = 'Built into CS2 by Valve, unlike the old Anti-Lag+. It needs an RDNA GPU (RX 5000 or newer) and Adrenalin 24.6.1 or newer.'
               Source = 'https://www.amd.com/en/products/software/adrenalin/radeon-software-anti-lag.html' }
            @{ Level = 'Recommended'; Title = 'Never use the driver with the old Anti-Lag+ (Adrenalin 23.10.1)'
               Text = 'Anti-Lag+ changed code inside the game and got players VAC banned in October 2023. Valve reversed those bans and CS2 checks for such drivers at the start. Anti-Lag 2 is something else.'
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
               Text = 'Meant for DirectX 9 and 11 games without a mode of their own. CS2 has Reflex and Anti-Lag 2, but no trace of Xe Low Latency (XeLL).'
               Source = 'https://www.intel.com/content/www/us/en/products/docs/arc-discrete-graphics/software/arc-control.html' }
            @{ Level = 'Experimental'; Title = 'Low Latency Mode: On + Boost'
               Text = 'A player reported crashes in another game with an Arc B580; On alone was stable there.'
               Source = 'https://community.intel.com/t5/Intel-ARC-Graphics/Battlefield-lab-crash-with-low-latency-mode-quot-On-Boost-quot/m-p/1719567' }
        )
        All = @(
            @{ Level = 'Optional'; Title = 'Hardware-accelerated GPU scheduling: leave it as it is'
               Text = 'Microsoft does not expect users to notice a difference. The option -Hags turns it on, Restore puts it back.'
               Source = 'https://devblogs.microsoft.com/directx/hardware-accelerated-gpu-scheduling/' }
            @{ Level = 'Optional'; Title = 'Optimizations for windowed games: on, if you play windowed'
               Text = 'Settings > System > Display > Graphics. For DirectX 10 and 11 games in a window or fullscreen windowed. Fullscreen has the same thing already.'
               Source = 'https://devblogs.microsoft.com/directx/updates-in-graphics-and-gaming/' }
        )
    }

    # Folders a driver or Windows keeps compiled shaders in. Only measured, never emptied.
    ShaderCaches = @(
        @{ Name = 'NVIDIA DirectX'; Folder = '%LOCALAPPDATA%\NVIDIA\DXCache' }
        @{ Name = 'NVIDIA DirectX (per driver)'; Folder = '%USERPROFILE%\AppData\LocalLow\NVIDIA\PerDriverVersion\DXCache' }
        @{ Name = 'NVIDIA OpenGL and Vulkan'; Folder = '%LOCALAPPDATA%\NVIDIA\GLCache' }
        @{ Name = 'AMD DirectX 11'; Folder = '%LOCALAPPDATA%\AMD\DxCache' }
        @{ Name = 'AMD DirectX 12'; Folder = '%LOCALAPPDATA%\AMD\DxcCache' }
        @{ Name = 'AMD Vulkan'; Folder = '%LOCALAPPDATA%\AMD\VkCache' }
        @{ Name = 'Intel'; Folder = '%USERPROFILE%\AppData\LocalLow\Intel\ShaderCache' }
        @{ Name = 'Windows DirectX'; Folder = '%LOCALAPPDATA%\D3DSCache' }
    )
}
