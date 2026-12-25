# CS2 facts, all read-only guidance. Nothing in this file is written to the PC.
# "Build" is the CS2 version the facts were compared with, from the public dump of the game's console variables and
# strings: https://github.com/SteamTracking/GameTracking-CS2 (DumpSource2/convars.txt, commands.txt, game/bin/win64).
@{
    Build = '2000955 (2026-12-16)'

    # Status: harmful (remove it), obsolete (cannot do anything any more), unproven (no documented effect), fine.
    # An option that is not listed is reported as unknown, never as wrong.
    LaunchOptions = @(
        @{ Name = '-insecure'; Status = 'harmful'; Why = 'starts CS2 without VAC: you cannot join secure servers, FACEIT or Premier' }
        @{ Name = '-allow_third_party_software'; Status = 'harmful'; Why = 'lets other programs load into the game. FACEIT AC adds it by itself when it starts CS2 (https://support.faceit.com/hc/en-us/articles/360015781379); by hand it is only for a test' }
        @{ Name = '-high'; Status = 'harmful'; Why = 'meant to raise the process priority. Threads for input, audio and drivers can then be starved. Not documented for CS2' }
        @{ Name = '-threads'; Status = 'harmful'; Why = 'meant to fix the number of worker threads. A number from a guide fits another CPU, and no source shows a benefit in CS2' }
        @{ Name = '-tickrate'; Status = 'obsolete'; Why = 'the server decides the tick rate; CS2 runs at 64 ticks with sub-tick (https://developer.valvesoftware.com/wiki/Command_line_options_(Source_2))' }
        @{ Name = '-d3d9ex'; Status = 'obsolete'; Why = 'a DirectX 9 option. CS2 only has DirectX 11 and Vulkan' }
        @{ Name = '-disable_d3d9ex'; Status = 'obsolete'; Why = 'a DirectX 9 option. CS2 only has DirectX 11 and Vulkan' }
        @{ Name = '-nod3d9ex'; Status = 'obsolete'; Why = 'a DirectX 9 option. CS2 only has DirectX 11 and Vulkan' }
        @{ Name = '-dxlevel'; Status = 'obsolete'; Why = 'a DirectX 9 option. CS2 only has DirectX 11 and Vulkan' }
        @{ Name = '+mat_queue_mode'; Status = 'obsolete'; Why = 'this variable does not exist in CS2' }
        @{ Name = '+cl_updaterate'; Status = 'obsolete'; Why = 'this variable does not exist in CS2' }
        @{ Name = '+cl_cmdrate'; Status = 'obsolete'; Why = 'this variable does not exist in CS2' }
        @{ Name = '+cl_forcepreload'; Status = 'obsolete'; Why = 'this variable does not exist in CS2' }
        @{ Name = '+m_rawinput'; Status = 'obsolete'; Why = 'this variable does not exist in CS2' }
        @{ Name = '+cl_interp'; Status = 'obsolete'; Why = 'only shows a value in CS2. The setting for a bad connection is "Buffering to smooth over packet loss" in the game menu' }
        @{ Name = '+cl_interp_ratio'; Status = 'obsolete'; Why = 'cl_net_buffer_ticks controls it, and the game says not to change it directly' }
        @{ Name = '-nojoy'; Status = 'unproven'; Why = 'CS2 has no joy_enable any more, and no source shows an effect' }
        @{ Name = '-softparticlesdefaultoff'; Status = 'unproven'; Why = 'a CS:GO option; no source shows an effect in CS2' }
        @{ Name = '-limitvsconst'; Status = 'unproven'; Why = 'a CS:GO option; no source shows an effect in CS2' }
        @{ Name = '-forcenovsync'; Status = 'unproven'; Why = 'a CS:GO option. Use V-Sync in the video settings' }
        @{ Name = '-noreflex'; Status = 'unproven'; Why = 'use NVIDIA Reflex in the video settings; most players should keep it on' }
        @{ Name = '-r_emulate_gl'; Status = 'unproven'; Why = 'a CS:GO option; no source shows an effect in CS2' }
        @{ Name = '-novid'; Status = 'fine'; Why = 'was for the intro video; harmless' }
        @{ Name = '-console'; Status = 'fine'; Why = 'opens the console at the start' }
        @{ Name = '-vulkan'; Status = 'fine'; Why = 'uses Vulkan instead of DirectX 11. DirectX 11 is the default on Windows: use Vulkan only to test a graphics problem' }
        @{ Name = '-dx11'; Status = 'fine'; Why = 'the default' }
        @{ Name = '-refresh'; Status = 'fine'; Why = 'the refresh rate is better set in the video settings and in Windows' }
        @{ Name = '-freq'; Status = 'fine'; Why = 'the refresh rate is better set in the video settings and in Windows' }
        @{ Name = '-refreshrate'; Status = 'fine'; Why = 'the refresh rate is better set in the video settings and in Windows' }
        @{ Name = '-fullscreen'; Status = 'fine'; Why = 'overrides the video settings at every start' }
        @{ Name = '-w'; Status = 'fine'; Why = 'overrides the video settings at every start' }
        @{ Name = '-h'; Status = 'fine'; Why = 'overrides the video settings at every start' }
        @{ Name = '-language'; Status = 'fine'; Why = 'language of the game' }
        @{ Name = '+fps_max'; Status = 'fine'; Why = 'overrides "Maximum FPS In Game" at every start' }
        @{ Name = '+exec'; Status = 'fine'; Why = 'runs a config at the start. The engine runs autoexec.cfg by itself' }
    )

    # Programs that draw over the game or record it. Names of processes, without .exe. Kind: overlay or recorder.
    Overlays = @(
        @{ Process = 'GameOverlayUI'; Name = 'Steam overlay'; Off = 'Steam > Settings > In Game, or the properties of CS2' }
        @{ Process = 'gameoverlayui64'; Name = 'Steam overlay'; Off = 'Steam > Settings > In Game, or the properties of CS2' }
        @{ Process = 'Discord'; Name = 'Discord'; Off = 'User Settings > Game Overlay (voice chat can stay on)' }
        @{ Process = 'NVIDIA Overlay'; Name = 'NVIDIA App overlay'; Off = 'NVIDIA App > Settings > NVIDIA Overlay; Instant Replay records all the time' }
        @{ Process = 'NVIDIA Share'; Name = 'GeForce Experience overlay'; Off = 'GeForce Experience > Settings > In-Game Overlay; Instant Replay records all the time' }
        @{ Process = 'RadeonSoftware'; Name = 'AMD Software'; Off = 'Settings > Preferences > In-Game Overlay, and Record & Stream > Instant Replay' }
        @{ Process = 'GameBar'; Name = 'Xbox Game Bar'; Off = 'Settings > Gaming > Game Bar. Keep the app itself on a Ryzen 9 X3D' }
        @{ Process = 'RTSS'; Name = 'RivaTuner Statistics Server'; Off = 'needs -allow_third_party_software to show in CS2; close it when you do not measure' }
        @{ Process = 'Overwolf'; Name = 'Overwolf'; Off = 'close it, or its CS2 apps' }
        @{ Process = 'Medal'; Name = 'Medal'; Off = 'records all the time: Settings > Clips' }
        @{ Process = 'obs64'; Name = 'OBS Studio'; Off = 'a hardware encoder and Game or Display Capture cost GPU time' }
    )

    # Files Valve ships in game\csgo\cfg: they are not the user's and Steam brings them back.
    ShippedConfigs = @('gamemode_*', 'machine_convars_default*', 'user_keys_default*', 'user_keys_dev_default*', 'server.cfg', 'server_default.cfg', 'perftest.cfg')

    # Every variable zazzop_competitive.cfg may name, also in its commented part. All of them exist in the build above, are
    # saved by the game itself (flag "archive") and are neither cheat nor developer variables.
    TemplateCvars = @(
        'rate', 'con_enable', 'cl_hud_telemetry_frametime_show', 'cl_hud_telemetry_ping_show', 'cl_hud_telemetry_net_misdelivery_show'
        'snd_menumusic_volume', 'snd_roundstart_volume', 'snd_roundaction_volume', 'snd_roundend_volume', 'snd_mvp_volume', 'snd_mapobjective_volume'
        'snd_deathcamera_volume', 'fps_max', 'fps_max_ui', 'cl_net_buffer_ticks', 'mm_dedicated_search_maxping', 'cl_radar_always_centered', 'snd_mute_losefocus'
    )
}
