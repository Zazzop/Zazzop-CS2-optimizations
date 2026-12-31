@{
    # Startup entries (Run keys and Startup folders) that stay enabled. Everything else is switched off the same way Task Manager
    # does it (StartupApproved), so it is reversible. Regular expressions, matched at the start of a word in the name or the path.
    StartupKeep = @(
        # Games, anti-cheat, voice
        'steam', 'faceit', 'discord', 'teamspeak', 'ts3', 'mumble', 'krisp', 'vanguard', 'vgtray', 'riot vanguard', 'esea(?!r)', 'easyanticheat', 'battleye'
        # Graphics and audio drivers, audio interfaces
        'nvidia', 'nvcontainer', 'nvbroadcast', 'broadcast', 'amd', 'radeon', 'intel(?!lij)', 'igfx', 'realtek', 'rtk', 'audio', 'nahimic', 'sonic', 'voicemeeter', 'voicemod', 'vb-?audio'
        'wave(?!browser)', 'maxxaudio', 'dolby', 'dts', 'poly', 'plantronics', 'jabra', 'sennheiser', 'epos', 'beyerdynamic', 'audeze', 'astro', 'turtle'
        'creative(?! cloud)', 'fiio', 'focusrite', 'goxlr', 'beacn', 'rode', 'shure', 'presonus', 'motu', 'equalizerapo', 'peace', 'hpaudio'
        # Mice, keyboards, pads, tablets, touchpads
        'logi(?!n)', 'lghub', 'razer', 'steelseries', 'zowie', 'hyperx', 'wooting', 'corsair', 'icue', 'glorious', 'pulsar', 'vaxee', 'lamzu', 'endgame', 'finalmouse', 'roccat'
        'bloody', 'a4tech', 'redragon', 'ducky', 'cooler ?master', 'wacom', 'huion', 'xp-?pen', 'opentabletdriver', 'synaptics', 'syntp', 'elan', 'etd', 'alps', 'apoint', 'ctfmon', 'ds4windows', 'dualsense', 'rewasd', '8bitdo'
        # Fans, lights, sensors, overclocking
        'nzxt', 'lian ?li', 'l-connect', 'thermaltake', 'aquasuite', 'signalrgb', 'openrgb', 'fan ?control', 'argus', 'speedfan', 'afterburner', 'rtss', 'rivatuner', 'hwinfo', 'throttlestop'
        # PC makers: fans, power limits, brightness keys
        'armoury', 'asus', 'rog', 'msi', 'dragon', 'gigabyte', 'aorus', 'lenovo', 'vantage', 'legion', 'thinkpad', 'tpkmap', 'dell', 'alienware', 'omen', 'acer', 'predator', 'nitrosense', 'clevo', 'controlcenter'
        # Security, VPN, passwords
        'defender', 'securityhealth', 'bitdefender', 'kaspersky', 'avast', 'avg', 'eset', 'egui', 'norton', 'malwarebytes', 'mcafee', 'sophos', 'webroot', 'trend', 'avira', 'f-secure', 'panda', 'comodo'
        '360safe', '360tray', 'huorong', 'hipstray', 'qqpctray', 'g data', 'drweb', 'spideragent', 'zonealarm', 'totalav', 'k7', 'emsisoft', 'ahnlab', 'quick heal', 'adguard'
        'nordvpn', 'protonvpn', 'windscribe', 'mullvad', 'expressvpn', 'surfshark', 'private internet access', 'pia-client', 'cloudflare', 'wireguard', 'openvpn', 'tailscale', 'zerotier', 'cisco', 'forti', 'cyberghost', 'hamachi', 'radmin', 'globalprotect'
        'bitwarden', '1password', 'keepass', 'dashlane', 'lastpass', 'yubi'
        # Security updates of browsers
        'googleupdate', 'edgeupdate', 'braveupdate'
        # Backups and file sync (they would stop without a word), and software people depend on to use the PC at all
        'acronis', 'macrium', 'veeam', 'backblaze', 'dropbox', 'googledrivefs', 'google drive', 'nextcloud', 'synology', 'nvda', 'jaws', 'freedom scientific', 'zoomtext', 'supernova', 'talon', 'tobii'
        # Streaming
        'obs', 'streamlabs', 'elgato', 'streamdeck'
    )
}
