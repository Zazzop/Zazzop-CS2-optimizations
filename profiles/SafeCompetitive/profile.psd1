@{
    Name    = 'SafeCompetitive'
    Title   = 'Safe Competitive'
    Tier    = 'Safe'
    Summary = 'Recommended for most players. Reversible, no feature you are likely to miss.'
    Steps   = @('Services', 'Privacy', 'Shell', 'Tasks', 'Startup', 'CPU', 'PowerPlan', 'GPU', 'Network', 'CS2', 'Apps')
    Options = @{}
    Costs   = @(
        'Other PCs can no longer open shared folders or printers of this PC'
        'Removed built-in apps come back only through Microsoft Store'
    )
    # What the user has to type to start it.
    Confirm = 'Y'
}
