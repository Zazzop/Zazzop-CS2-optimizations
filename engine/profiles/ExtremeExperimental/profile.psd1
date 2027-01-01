@{
    Name    = 'ExtremeExperimental'
    Title   = 'Extreme Experimental'
    Tier    = 'Extreme'
    Summary = 'Aggressive Competitive, plus changes nobody has shown to help CS2. For testing with your own benchmarks.'
    Steps   = @('Services', 'Privacy', 'Shell', 'Tasks', 'Startup', 'CPU', 'PowerPlan', 'GPU', 'Network', 'CS2', 'Apps')
    Options = @{}
    Costs   = @(
        'Everything that Aggressive Competitive costs'
        'Windows troubleshooters and the boot time record stop working'
        'Services share processes again: fewer processes in Task Manager, less isolation between them, no FPS'
        'Desktop PCs without E-cores: the CPU never clocks down, so more heat and power'
        'Photos and Paint removed for good'
        'Store apps get no live connection while closed'
        'Network interrupt moderation off: more CPU time during downloads'
    )
    Confirm = 'EXTREME'
}
