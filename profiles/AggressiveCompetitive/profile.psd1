@{
    Name    = 'AggressiveCompetitive'
    Title   = 'Aggressive Competitive'
    Tier    = 'Aggressive'
    Summary = 'For a PC that is only used to play. Safe Competitive, plus changes that each cost a Windows feature.'
    Steps   = @('Services', 'Privacy', 'Shell', 'Tasks', 'Startup', 'CPU', 'PowerPlan', 'GPU', 'Network', 'CS2', 'Apps')
    Options = @{}
    Costs   = @(
        'Search indexing off: searching in Start, Explorer and Outlook gets slower or misses files'
        'Crash reports off: crashes are harder to explain'
        'Connected devices and clipboard history off: no Night light, Phone Link or Win+V history'
        'Store apps cannot run in the background: no notifications from them, no push notifications'
        'Apps removed for good: OneDrive, Xbox Game Bar, Outlook, Sticky Notes, Camera, Clipchamp, To Do, Phone Link and more'
        'Location off: no Find my device, no automatic time zone'
        'AutoPlay off: no window when a USB drive is connected'
        'Recall removed, its saved snapshots are deleted'
        'Settings sync and Windows Backup off'
        'Xbox app and Game Bar removed: no sign-in to Xbox app games'
        'Streaming, social and PC maker offer apps removed'
        'Programs can start slower the first time (SysMain off on SSDs with 16 GB RAM or more)'
        'Media Player and Clock removed; no "now playing" panel for media keys'
        'Smart card readers you add later do not work until Restore'
        'WSL files not shown in Explorer; Store apps cannot use the AI models of Windows'
        'Desktop PCs: own power plan "Zazzop CS2", somewhat more power use'
        'Intel Wi-Fi keeps all antennas on: slightly more battery use on a laptop'
    )
    Confirm = 'YES'
}
