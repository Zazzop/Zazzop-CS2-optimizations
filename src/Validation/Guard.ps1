# The FACEIT guard has a veto over every change of every module. Its rules are data: modules\FACEIT\FACEIT.psd1,
# so they can be updated without touching code. The engine asks it before a change is even listed in the backup.
# It fails closed: a change it cannot judge is blocked.

# Returns why a change is not allowed, or nothing when it is.
function Get-CsBlockReason($Change, $Catalog) {
    $g = $Catalog.FACEIT.Guard
    $e = $Change.Entry
    try {
        switch ($Change.List) {
            'Services' {
                if ($g.ProtectedServices -contains $e.Name) { return "$($e.Name) is a protected service" }
                foreach ($p in $g.ProtectedServicePatterns) { if (Test-CsMatch $e.Name $p) { return "$($e.Name) belongs to FACEIT, Steam or a protected component" } }
            }
            'Registry' {
                $full = "$($e.Path)\$($e.Name)"
                foreach ($p in $g.ForbiddenRegistry) { if (Test-CsMatch $full $p) { return "$full is security, boot or anti-cheat configuration" } }
            }
            'Tasks' {
                $full = "$($e.Path)$($e.Name)"
                foreach ($p in $g.ForbiddenTasks) { if (Test-CsMatch $full $p) { return "$full is a protected task" } }
            }
            'Features' {
                if ($g.AllowedFeatures -notcontains "$e") { return "Windows feature $e is not on the allowed list" }
            }
        }
        if ($g.BlockedTypes -contains $Change.List) { return "changes of type $($Change.List) are not allowed" }
    } catch { return "the guard could not check it ($(Get-CsErrorText $_))" }
}

# True for apps that are never removed, whatever a list says.
function Test-CsAppProtected([string]$Name, $Catalog) {
    @($Catalog.FACEIT.Guard.ProtectedApps | Where-Object { $Name -like $_ }).Count -gt 0
}
