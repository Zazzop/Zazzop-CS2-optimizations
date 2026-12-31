# Which built-in apps are removed: the list of the tier, minus what the guard, Windows or another app needs.

# True when an app is one of the names or wildcards.
function Test-CsAppListed([string]$Name, [string[]]$Patterns) { @($Patterns | Where-Object { $_ -and $Name -like $_ }).Count -gt 0 }

function Get-CsAppTargets($Data, $O) {
    Get-CsTierItems $Data $O 'Appx'
    Get-CsTierItems $Data $O 'AppxOem'
    $xbox = @(Get-CsTierItems $Data $O 'AppxXbox')
    if ($xbox.Count) {
        if (-not (Test-CsTier $O 'Aggressive') -and (Test-CsServiceInUse 'XboxGames')) { Write-Skip 'Xbox app: kept, games are installed with it' }
        else { $xbox }
    }
    $gameBar = @(Get-CsTierItems $Data $O 'AppxGameBar')
    if (-not $gameBar.Count) { return }
    if (Test-CsHardware 'DualCcdX3D') { Write-Skip 'Xbox Game Bar: kept. Windows uses it on this CPU to run games on the V-Cache cores' }
    else { $gameBar }
}

# A property that older or simulated package objects may not have.
function Get-CsProperty($Object, [string]$Name) { if ($Object.PSObject.Properties[$Name]) { $Object.$Name } }

# Why Windows does not let go of this package, or nothing. Frameworks are shared code of other apps.
function Get-CsPackageLock($Package) {
    if (Get-CsProperty $Package 'IsFramework') { return 'a framework other apps are built on' }
    if (Get-CsProperty $Package 'NonRemovable') { return 'part of Windows (not removable)' }
    if ("$(Get-CsProperty $Package 'SignatureKind')" -eq 'System') { return 'part of Windows (signed as system app)' }
}

# Which apps need which: name -> names of the installed apps that depend on it.
function Get-CsAppDependents([object[]]$Installed) {
    $map = @{}
    foreach ($p in @($Installed | Where-Object { $_ })) {
        foreach ($d in @(Get-CsProperty $p 'Dependencies')) {
            $needed = if ($d) { "$(Get-CsProperty $d 'Name')" }
            if (-not $needed -or $needed -eq $p.Name) { continue }   # its own language and scale packages are listed too
            if (-not $map.ContainsKey($needed)) { $map[$needed] = @{} }
            $map[$needed][$p.Name] = $true
        }
    }
    $map
}

# One object per app that a list names and this PC has. Action: Remove, Keep (Why says what for) or Blocked (guard).
# $Installed: Get-AppxPackage. $Provisioned: Get-AppxProvisionedPackage, the copies for new users.
function Get-CsAppPlan($C, $O, [object[]]$Installed, [object[]]$Provisioned, [hashtable]$Dependents = (Get-CsAppDependents $Installed)) {
    $targets = @(Get-CsAppTargets $C.WindowsDebloat $O)
    $installedNames = @($Installed | Where-Object { $_ } | ForEach-Object { $_.Name }); $provisionedNames = @($Provisioned | Where-Object { $_ } | ForEach-Object { $_.DisplayName })
    $plan = @(foreach ($name in @($installedNames + $provisionedNames | Sort-Object -Unique)) {
            if (-not (Test-CsAppListed $name $targets)) { continue }
            $pkgs = @($Installed | Where-Object { $_ -and $_.Name -eq $name })
            $action = 'Remove'; $why = ''
            $lock = @($pkgs | ForEach-Object { Get-CsPackageLock $_ } | Select-Object -First 1)
            if (Test-CsAppProtected $name $C) { $action = 'Blocked'; $why = 'protected app' }
            elseif ($lock.Count) { $action = 'Keep'; $why = $lock[0] }
            [pscustomobject]@{ Name = $name; Action = $action; Why = $why; Packages = $pkgs; Provisioned = @($Provisioned | Where-Object { $_ -and $_.DisplayName -eq $name }) }
        })
    # An app that stays may depend on one that goes, and that one on the next: repeat until nothing changes.
    do {
        $changed = $false
        $going = @($plan | Where-Object { $_.Action -eq 'Remove' } | ForEach-Object { $_.Name })
        foreach ($p in @($plan | Where-Object { $_.Action -eq 'Remove' -and $Dependents.ContainsKey($_.Name) })) {
            $users = @($Dependents[$p.Name].Keys | Where-Object { $going -notcontains $_ } | Sort-Object)
            if ($users.Count) { $p.Action = 'Keep'; $p.Why = "$($users -join ', ') depends on it and stays"; $changed = $true }
        }
    } while ($changed)
    $plan
}

# Both cmdlets throw terminating errors without admin rights (preview): fall back to the current user.
function Get-CsInstalledApps { try { @(Get-AppxPackage -AllUsers -ErrorAction Stop) } catch { @(Get-AppxPackage -ErrorAction SilentlyContinue) } }
function Get-CsProvisionedApps { try { @(Get-AppxProvisionedPackage -Online -ErrorAction Stop) } catch { @() } }

# What an app on one of the lists is, or nothing.
function Get-CsAppReason([string]$Name, $Data) {
    $kinds = [ordered]@{
        AppxGameBar = 'overlay and recording of Windows, not needed to play'
        AppxXbox    = 'Xbox app and its sign-in, only games from the Xbox app need it'
        AppxOem     = 'an offer or a tool that came with the PC'
        Appx        = 'an extra that came with Windows, back any time from Microsoft Store'
    }
    foreach ($k in $kinds.Keys) { if (Test-CsAppListed $Name @(Get-CsAllItems $Data $k)) { return $kinds[$k] } }
}

function Get-CsAppReport {
    <# One object per installed app: kind, what each profile would do and why. Read-only. #>
    [CmdletBinding()] param([hashtable]$Options = @{})
    $catalog = Get-CsCatalog
    $installed = @(Get-CsInstalledApps); $provisioned = @(Get-CsProvisionedApps)
    $dependents = Get-CsAppDependents $installed
    $plans = @{}
    foreach ($t in $script:Tiers) {
        $plans[$t] = @{}
        foreach ($p in @(Get-CsAppPlan $catalog (Get-CsTierOptions $Options $t) $installed $provisioned $dependents 6>$null)) { $plans[$t][$p.Name] = $p }
    }
    foreach ($g in @($installed | Group-Object Name | Sort-Object Name)) {
        $lock = @($g.Group | ForEach-Object { Get-CsPackageLock $_ } | Select-Object -First 1)
        $row = [ordered]@{ Name = $g.Name; Kind = $(if (Get-CsProperty $g.Group[0] 'IsFramework') { 'Framework' } elseif ($lock.Count) { 'System' } elseif (Test-CsAppProtected $g.Name $catalog) { 'Protected' } else { 'App' }) }
        $why = ''
        foreach ($t in $script:Tiers) {
            $p = if ($plans[$t].ContainsKey($g.Name)) { $plans[$t][$g.Name] }
            $row[$t] = if ($p -and $p.Action -eq 'Remove') { 'Remove' } else { 'Keep' }
            if ($p -and $p.Why) { $why = $p.Why }
        }
        $known = Get-CsAppReason $g.Name $catalog.WindowsDebloat
        $row['Why'] = if ($why) { $why } elseif ($lock.Count) { $lock[0] } elseif ($row.Kind -eq 'Protected') { 'Windows or a game needs it: never removed' } elseif ($known) { $known } else { 'not on a list of this tool: never touched' }
        [pscustomobject]$row
    }
}

function Show-CsAppReport([object[]]$Rows) {
    Write-Step 'Apps (S A E: what Safe, Aggressive and Extreme do. x = remove, . = keep)'
    foreach ($g in @($Rows | Where-Object { $_.Kind -ne 'Framework' } | Group-Object Kind | Sort-Object Name)) {
        Write-Host "`n  $($g.Name) ($($g.Count))" -ForegroundColor Cyan
        foreach ($r in $g.Group) {
            $marks = @(foreach ($t in $script:Tiers) { if ($r.$t -eq 'Remove') { 'x' } else { '.' } }) -join ' '
            Write-Host "    $marks  $($r.Name)$(if ($r.Why) { ": $($r.Why)" })"
        }
    }
    Write-Host "`n  Frameworks (always kept): $(@($Rows | Where-Object { $_.Kind -eq 'Framework' }).Count)"
}
