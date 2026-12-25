@{
    Name    = 'SafeCompetitive'
    Title   = 'Safe Competitive'
    Tier    = 'Safe'
    Summary = 'Recommended for most players. Everything except removed apps can be undone.'
    Steps   = @('Services', 'Privacy', 'Shell', 'Tasks', 'Startup', 'CPU', 'PowerPlan', 'GPU', 'Network', 'CS2', 'Apps')
    Options = @{}
    Costs   = @(
        'Startup apps are switched off, except game, voice, driver, peripheral, security, sync and backup software'
        'Game Bar recording and clips off'
        'No printer installed: printing, Print to PDF and scanning off. The same for Bluetooth and Wi-Fi without the hardware'
        'A printer, Bluetooth or Wi-Fi adapter you add later works only after Restore'
        'No Remote Desktop to this PC, no mobile hotspot, no network discovery or media streaming to a TV, unless in use'
        'Other PCs can no longer open shared folders or printers of this PC, unless it shares one now'
        'Search box, Task View button, Widgets and animations hidden'
        'Removed built-in apps come back only through Microsoft Store'
    )
    # What the user has to type to start it.
    Confirm = 'Y'
}
