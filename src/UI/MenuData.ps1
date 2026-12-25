# The menu as data. The console menu (Menu.ps1) draws it; another front end can use the same list.
#   Key     what the user types
#   Kind    Script   runs Script with Arguments. It only reads
#           Install  runs Install.ps1 with Arguments, which checks, previews and asks by itself
#           Preview  scripts\Preview.ps1 with Arguments, after a question for the profile
#           Apply    scripts\Preview.ps1, then costs and the confirmation word, then scripts\Apply.ps1 with the same Arguments
#           Change   runs Script with Arguments, after its own -Preview (if it has one), the cost and the confirmation
#           Menu     opens Items
#           Restore  opens the list of backups
#   Admin   Yes: cannot work without administrator rights. Better: works, but shows less. No: does not need them
#   Cost    what it costs besides the costs of the profile
function New-CsMenuItem([string]$Key, [string]$Title, [string]$Kind, [string]$Script = '', [hashtable]$Arguments = @{}, [string]$Admin = 'No', [string]$Cost = '', [object[]]$Items = @()) {
    [pscustomobject]@{ Key = $Key; Title = $Title; Kind = $Kind; Script = $Script; Arguments = $Arguments; Admin = $Admin; Cost = $Cost; Items = $Items }
}

# The entries every area has: look, preview, apply. $Extra follows, numbered on.
function New-CsAreaMenu([string]$Key, [string]$Title, [string]$LookTitle, [string]$LookScript, [string[]]$Steps, [object[]]$Extra = @()) {
    $area = @{ Steps = $Steps }
    $items = @(
        New-CsMenuItem '1' $LookTitle 'Script' $LookScript
        New-CsMenuItem '2' 'Preview the changes of this area' 'Preview' '' $area
        New-CsMenuItem '3' 'Apply the changes of this area' 'Apply' '' $area 'Yes'
    )
    $n = 4
    foreach ($x in $Extra) { $x.Key = "$n"; $n++; $items += $x }
    New-CsMenuItem $Key $Title 'Menu' -Items $items
}

function Get-CsMenu {
    <# The main menu, top to bottom. #>
    [CmdletBinding()] param()
    New-CsMenuItem '1' 'System Audit' 'Script' 'Audit.ps1' -Admin 'Better'
    New-CsMenuItem '2' 'Hardware Detection' 'Script' 'Hardware.ps1'
    New-CsMenuItem '3' 'Preview All Optimizations' 'Preview'
    New-CsMenuItem '4' 'Apply Safe Competitive Profile' 'Install' '' @{ Profile = 'SafeCompetitive' } 'Yes'
    New-CsMenuItem '5' 'Apply Aggressive Competitive Profile' 'Install' '' @{ Profile = 'AggressiveCompetitive' } 'Yes'
    New-CsMenuItem '6' 'Extreme Experimental Profile' 'Install' '' @{ Profile = 'ExtremeExperimental' } 'Yes'
    New-CsAreaMenu '7' 'Windows Debloat' 'Analyse services' 'Services.ps1' @('Services', 'Privacy', 'Shell', 'Tasks', 'Startup') @(
        New-CsMenuItem '' 'Analyse scheduled tasks' 'Script' 'Services.ps1' @{ Show = 'Tasks' }
        New-CsMenuItem '' 'Analyse installed apps' 'Script' 'Services.ps1' @{ Show = 'Apps' } 'Better'
        New-CsMenuItem '' 'Preview the removal of built-in apps' 'Preview' '' @{ Steps = @('Apps') }
        New-CsMenuItem '' 'Remove built-in apps (cannot be undone)' 'Apply' '' @{ Steps = @('Apps') } 'Yes' 'Removed apps are gone for good: only Microsoft Store brings them back'
    )
    New-CsAreaMenu '8' 'CPU Optimization' 'Analyse the processor' 'Hardware.ps1' @('CPU')
    New-CsAreaMenu '9' 'GPU Optimization' 'Analyse the graphics card and driver' 'Gpu.ps1' @('GPU') @(
        New-CsMenuItem '' 'Find out what limits the frame rate (start, then play)' 'Script' 'Gpu.ps1' @{ Bottleneck = $true }
        New-CsMenuItem '' 'Turn on GPU scheduling (HAGS)' 'Apply' '' @{ Steps = @('GPU'); Hags = $true } 'Yes' 'Can help or hurt, depending on the card and driver: measure it with Benchmark'
    )
    New-CsAreaMenu '10' 'Network Optimization' 'Test the connection' 'NetworkTest.ps1' @('Network') @(
        New-CsMenuItem '' 'Compare DNS servers' 'Script' 'Dns.ps1' @{ Test = $true }
        New-CsMenuItem '' 'Use the DNS servers of Cloudflare' 'Change' 'Dns.ps1' @{ Set = 'Cloudflare' } 'Yes' 'Cloudflare sees which names you look up, instead of your provider. No effect on the ping in a match'
        New-CsMenuItem '' 'Use the DNS servers of your router again' 'Change' 'Dns.ps1' @{ Set = 'Automatic' } 'Yes'
        New-CsMenuItem '' 'Mark CS2 traffic for your router (QoS)' 'Apply' '' @{ Steps = @('Network'); QosDscp = $true } 'Yes' 'Does nothing unless your own router gives marked traffic priority'
        New-CsMenuItem '' 'Set the TCP settings back to the Windows defaults' 'Apply' '' @{ Steps = @('Network'); ResetTcp = $true } 'Yes' 'Undoes TCP tweaks of other tools. CS2 itself uses UDP'
    )
    New-CsAreaMenu '11' 'Power Plan Manager' 'Show the power plans' 'PowerPlan.ps1' @('PowerPlan') @(
        New-CsMenuItem '' 'Use the low latency plan' 'Apply' '' @{ Steps = @('PowerPlan'); PowerProfile = 'LowLatency'; PowerPlanOnLaptop = $true } 'Yes' 'More power use and heat than Balanced. On a laptop it replaces the tuning of the maker while plugged in'
        New-CsMenuItem '' 'Use the maximum performance plan' 'Apply' '' @{ Steps = @('PowerPlan'); PowerProfile = 'MaxPerformance'; PowerPlanOnLaptop = $true } 'Yes' 'The most power use and heat; may lower the boost clock when cooling is weak'
        New-CsMenuItem '' 'Use the Balanced plan of Windows' 'Apply' '' @{ Steps = @('PowerPlan'); PowerProfile = 'WindowsBalanced'; PowerPlanOnLaptop = $true } 'Yes'
    )
    New-CsAreaMenu '12' 'CS2 Optimization' 'Analyse the CS2 installation' 'Cs2.ps1' @('CS2') @(
        New-CsMenuItem '' 'Check the launch options' 'Script' 'Cs2.ps1' @{ LaunchOptions = $true }
        New-CsMenuItem '' 'Back up the CS2 config files' 'Script' 'Cs2.ps1' @{ BackupConfig = $true }
        New-CsMenuItem '' 'Copy the config template next to autoexec.cfg' 'Change' 'Cs2.ps1' @{ InstallTemplate = $true } 'No' 'Adds one file and replaces none. CS2 uses it only when you load it'
        New-CsMenuItem '' 'Turn fullscreen optimizations off for CS2' 'Apply' '' @{ Steps = @('CS2'); NoFullscreenOptimizations = $true } 'Yes' 'No gain was measured in CS2'
        New-CsMenuItem '' 'Exclude the CS2 folder from Defender scans' 'Apply' '' @{ Steps = @('CS2'); DefenderExclusion = $true } 'Yes' 'Malware could hide in that folder. It can only shorten loading times'
    )
    New-CsMenuItem '13' 'FACEIT Compatibility Check' 'Script' 'FaceitCheck.ps1' -Admin 'Better'
    New-CsMenuItem '14' 'Benchmark' 'Menu' -Items @(
        New-CsMenuItem '1' 'Show the measurements and how to measure CS2' 'Script' 'Benchmark.ps1' @{ List = $true }
        New-CsMenuItem '2' 'Measure the background load now, as "before"' 'Script' 'Benchmark.ps1' @{ Save = 'before' }
        New-CsMenuItem '3' 'Measure the background load now, as "after"' 'Script' 'Benchmark.ps1' @{ Save = 'after' }
        New-CsMenuItem '4' 'Compare "before" and "after"' 'Script' 'Benchmark.ps1' @{ Compare = @('before', 'after') }
    )
    New-CsMenuItem '15' 'Restore / Rollback' 'Restore' 'Restore.ps1' -Admin 'Yes'
    New-CsMenuItem '16' 'System Health Check' 'Script' 'HealthCheck.ps1' -Admin 'Better'
}

# The backups of this tool, newest first, for a list to choose from. Needs administrator rights.
function Get-CsBackupList {
    [CmdletBinding()] param()
    foreach ($f in Get-CsBackupFiles) {
        $item = [pscustomobject]@{ File = $f.FullName; Name = $f.Name; Created = ''; Profile = ''; Changes = 0; Apps = 0; Readable = $false }
        try {
            $b = Read-CsBackup $f.FullName
            $item.Created = (Format-CsDate (Get-CsProp $b 'Created') 'yyyy-MM-dd HH:mm:ss') -replace 'T', ' '   # PowerShell 7 reads it as a date
            $steps = @(Get-CsProp $b 'Steps' | Where-Object { $_ })
            $name = "$(Get-CsProp $b 'Profile')"
            $item.Profile = if ($name) { $name } elseif ($steps.Count) { "steps: $($steps -join ', ')" } else { 'unknown' }
            foreach ($type in $script:ChangeTypes.Keys) { $item.Changes += @(Get-CsBackupEntries $b $type).Count }
            $item.Apps = @(Get-CsBackupEntries $b 'AppxRemoved').Count
            $item.Readable = $true
        } catch { $item.Profile = "unreadable: $(Get-CsErrorText $_)" }
        $item
    }
}
