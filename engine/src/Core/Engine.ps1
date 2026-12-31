# Runs steps: read the PC, ask the guard, save the old values, change, verify FACEIT readiness.

# One line of the run report. $View: Target, From, To and Note (Get-CsChangeView). Permanent: Restore does not bring it back.
function New-CsResultItem([string]$Step, [string]$Text, [ValidateSet('Planned', 'Done', 'Failed', 'Blocked')][string]$Status, [string]$Detail, $View, [switch]$Permanent) {
    if (-not $View) { $View = @{ Target = $Text; From = ''; To = ''; Note = '' } }
    [pscustomobject]@{ Step = $Step; Text = $Text; Status = $Status; Detail = $Detail; Target = $View.Target; From = $View.From; To = $View.To; Note = $View.Note; Permanent = [bool]$Permanent }
}

function New-CsChangeItem([string]$Step, $Change, [string]$Status, [string]$Detail) {
    New-CsResultItem $Step $Change.Text $Status $Detail (Get-CsChangeView $Change) -Permanent:([bool]$Change.LosesData)
}

# The app window asks a run to stop by creating a file. A run stops only between two changes: killing the process
# would leave one half done and skip the FACEIT comparison at the end.
function Test-CsStopRequested { [bool]$script:StopFile -and [System.IO.File]::Exists($script:StopFile) }

# Runs one step: list the changes, drop what the guard refuses, save the old values, then change. Returns the result items.
function Invoke-CsStep([string]$Step, $State, $Catalog, $Options) {
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    $planned = @(& "Step-$Step" $Catalog $Options | Where-Object { $_ })
    $readTime = $clock.Elapsed.TotalSeconds
    $items = New-Object System.Collections.ArrayList
    $changes = New-Object System.Collections.ArrayList
    foreach ($c in $planned) {
        $why = Get-CsBlockReason $c $Catalog
        if ($why) {
            [void]$items.Add((New-CsChangeItem $Step $c 'Blocked' $why))
            Write-Bad "blocked by the FACEIT guard: $($c.Text) ($why)"
        } else { [void]$changes.Add($c) }
    }
    if ($script:Preview) {
        foreach ($c in $changes) { Write-Ok $c.Text; [void]$items.Add((New-CsChangeItem $Step $c 'Planned' '')) }
        Write-Host "  $($changes.Count) change(s) planned" -ForegroundColor White
    } else {
        if ($changes.Count) {
            Confirm-CsRestorePoint
            foreach ($c in $changes) { [void]$State.($c.List).Add($c.Entry) }
            Save-CsState $State   # on the disk before the first change
        }
        $done = 0; $failed = 0; $stopped = 0
        foreach ($c in $changes) {
            if (Test-CsStopRequested) { $State.($c.List).Remove($c.Entry); $stopped++; continue }
            try {
                Invoke-CsChange $c | Out-Null
                $done++
                [void]$items.Add((New-CsChangeItem $Step $c 'Done' ''))
                if (-not $c.Quiet) { Write-Ok $c.Text }
            } catch {
                $failed++
                $State.($c.List).Remove($c.Entry)   # not changed, so nothing to undo
                [void]$items.Add((New-CsChangeItem $Step $c 'Failed' (Get-CsErrorText $_)))
                Write-Bad "failed: $($c.Text) ($(Get-CsErrorText $_))"
            }
        }
        if ($failed -or $stopped) {
            if (@($script:ChangeTypes.Keys | Where-Object { $State.$_.Count }).Count -or $State.AppxRemoved.Count) { Save-CsState $State }
            else { Remove-Item -LiteralPath $State.File -Force }   # nothing at all was changed in this run
        }
        Write-Ok "$done change(s) made$(if ($failed) { ", $failed failed" })$(if ($stopped) { ", $stopped not made: stopped" })"
    }
    Write-CsDuration $Step $clock.Elapsed.TotalSeconds $readTime
    $items
}

function New-CsRestorePoint([string]$Text) {
    Write-Step 'Restore point'
    $key = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore'
    try {
        $recent = @(Get-ComputerRestorePoint -ErrorAction SilentlyContinue | Where-Object {
                $_.Description -like "$($script:ToolName)*" -and [System.Management.ManagementDateTimeConverter]::ToDateTime($_.CreationTime) -gt (Get-Date).AddMinutes(-60) })
        if ($recent.Count) { Write-Skip 'This tool made one less than an hour ago: that one is kept, no second one'; return }
        $wasOn = (Get-CsRegValue $key 'RPSessionInterval') -eq 1
        Enable-ComputerRestore -Drive "$env:SystemDrive\" -ErrorAction Stop
        if (-not $wasOn) { Write-Host "  System Protection for $env:SystemDrive was off. It is on now, and stays on." -ForegroundColor White }
        # Windows makes at most one restore point a day unless this is 0. Put back right after.
        $old = Get-CsRegState $key 'SystemRestorePointCreationFrequency'
        try {
            Write-CsRegValue $key 'SystemRestorePointCreationFrequency' 'DWord' 0
            Checkpoint-Computer -Description $Text -RestorePointType MODIFY_SETTINGS -ErrorAction Stop
        } finally {
            if ($old.Existed) { Write-CsRegValue $key 'SystemRestorePointCreationFrequency' $old.Kind $old.Value }
            else { Remove-CsRegValue $key 'SystemRestorePointCreationFrequency' }
        }
        Write-Ok 'Restore point created'
    } catch { Write-Bad "No restore point: $(Get-CsErrorText $_). The JSON backup still covers every change." }
}

# Right before the first change of a run, and only then: a run that finds nothing to do leaves no trace.
function Confirm-CsRestorePoint {
    if ($script:Preview -or -not $script:RestorePointText) { return }
    $text = $script:RestorePointText
    $script:RestorePointText = ''
    New-CsRestorePoint $text
}

# FACEIT checks with a worse status than before the run: ok -> warn counts too, because VBS, IOMMU and HVCI only warn.
function Compare-CsFaceitChecks($Before, $After) {
    $rank = @{ ok = 0; warn = 1; fail = 2 }
    $was = @{}
    foreach ($c in @($Before | Where-Object { $_ })) { $was[$c.Check] = $c.Status }
    foreach ($c in @($After | Where-Object { $_ -and $rank.ContainsKey("$($_.Status)") })) {
        $old = $was[$c.Check]
        if ($null -eq $old -or -not $rank.ContainsKey("$old")) { if ($c.Status -eq 'fail') { $c } }   # was unknown: only a clear failure counts
        elseif ($rank[$c.Status] -gt $rank[$old]) { $c }
    }
}

function Invoke-CsRun {
    <#
      Runs a profile, or single steps, with one backup file, restore point, log and report.
      -Profile  SafeCompetitive, AggressiveCompetitive or ExtremeExperimental: sets the steps and the tier.
      -Steps    only these steps (see Get-CsSteps). With -Profile: only these steps of the profile.
      -Options  Tier plus the switches of the steps, for example KeepPrinter, KeepBluetooth, KeepWifi, KeepOneDrive,
                KeepStartup, DefenderExclusion, Hags. They win over the options of the profile.
      -Preview  read-only; prints what would change and writes nothing.
      Returns one object: Changed, Failed, Blocked, Stopped, FailedSteps, Items, Backup, Log, FaceitBefore, FaceitAfter, FaceitWorse.
    #>
    [CmdletBinding()]
    param([Alias('Profile')][string]$ProfileName, [string[]]$Steps, [hashtable]$Options = @{}, [switch]$Preview)

    $opt = @{}
    $wanted = @($Steps | Where-Object { $_ })
    # An empty list is not "everything": that would include the removal of apps.
    if ($PSBoundParameters.ContainsKey('Steps') -and -not $wanted.Count) { throw 'Nothing to run: the list of steps is empty.' }
    foreach ($s in $wanted) { if (-not $script:Steps.ContainsKey($s)) { throw "Unknown step '$s'. There are: $((Get-CsSteps | ForEach-Object { $_.Name }) -join ', ')" } }
    if ($ProfileName) {
        $def = Get-CsRunProfile $ProfileName
        if ($def.ContainsKey('Options')) { foreach ($k in $def.Options.Keys) { $opt[$k] = $def.Options[$k] } }
        $opt['Tier'] = $def.Tier
        $foreign = @($wanted | Where-Object { $def.Steps -notcontains $_ })
        if ($foreign.Count) { throw "The profile $ProfileName has no step $($foreign -join ', '). It has: $($def.Steps -join ', ')" }
        if (-not $wanted.Count) { $wanted = @($def.Steps) }
    }
    foreach ($k in $Options.Keys) { if ($k -ne 'Tier' -or -not $ProfileName) { $opt[$k] = $Options[$k] } }
    if ($script:Tiers -notcontains (Get-CsTier $opt)) { throw "Unknown tier '$(Get-CsTier $opt)'. Use $($script:Tiers -join ', ')." }
    foreach ($s in $wanted) { if (-not $script:Steps.ContainsKey($s)) { throw "Unknown step '$s'. There are: $((Get-CsSteps | ForEach-Object { $_.Name }) -join ', ')" } }
    if (-not $wanted.Count) { throw 'Nothing to run: give -Profile or -Steps.' }

    $script:Preview = [bool]$Preview
    $script:HwCache = @{}
    $result = [pscustomobject]@{
        Profile = $ProfileName; Tier = Get-CsTier $opt; Preview = [bool]$Preview; Started = (Get-Date).ToString('s'); Changed = 0; Failed = 0; Blocked = 0; Stopped = $false
        FailedSteps = @(); Items = @(); Backup = $null; Log = $null; FaceitBefore = @(); FaceitAfter = @(); FaceitWorse = @()
    }
    $log = $null
    try {
        if (-not $Preview -and -not (Test-CsAdmin)) { throw 'Administrator rights are required (Preview works without them).' }
        $catalog = Get-CsCatalog
        Assert-CsGuard $catalog
        $ordered = @(Get-CsSteps | Where-Object { $wanted -contains $_.Name })
        if ($Preview) { Write-Host "`n  PREVIEW: nothing will be changed." -ForegroundColor Magenta }
        Write-Host "  Profile: $(if ($ProfileName) { $ProfileName } else { 'single steps' }), tier: $(Get-CsTier $opt)" -ForegroundColor White

        $other = Get-CsUserMismatch
        if ($other) {
            Write-Bad "Signed-in user is $other, but this runs as $([Environment]::UserDomainName)\$([Environment]::UserName)."
            Write-Bad 'Per-user settings (mouse, Game Bar, startup apps, CS2) go to the admin account. Run it from the gaming account.'
        }

        if (-not $Preview) {
            $result.FaceitBefore = @(Get-CsFaceitChecks $catalog $true)
            $broken = @($result.FaceitBefore | Where-Object { $_.Status -eq 'fail' })
            if ($broken.Count) {
                Write-Bad 'FACEIT requirements this PC does not meet yet. This tool does not cause or fix them:'
                foreach ($c in $broken) { Show-CsCheck $c }
            }
            Initialize-CsBackupDir
            $log = Join-Path $script:BackupDir ("log-{0}.txt" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
            Start-Transcript -Path $log -Force | Out-Null
            $result.Log = $log
            $script:RestorePointText = "$($script:ToolName): $(if ($ProfileName) { $ProfileName } else { $wanted -join ', ' })"
        }
        $state = New-CsState @($ordered | ForEach-Object { $_.Name }) $ProfileName (Get-CsTier $opt)
        $items = New-Object System.Collections.ArrayList
        foreach ($s in $ordered) {
            if (Test-CsStopRequested) { $result.Stopped = $true; Write-Bad "Stopped on request before the step $($s.Name)."; break }
            try {
                $r = @(if ($s.Direct) { & "Invoke-Cs$($s.Name)" $state $catalog $opt } else { Invoke-CsStep $s.Name $state $catalog $opt })
                foreach ($i in $r) { [void]$items.Add($i) }
            } catch {
                $result.FailedSteps += $s.Name
                Write-Bad "Step $($s.Name) stopped: $(Get-CsErrorText $_). What it had changed is in the backup. Going on with the next step."
            }
        }
        if (Test-CsStopRequested) { $result.Stopped = $true }
        $result.Items = @($items)
        $result.Changed = @($items | Where-Object { $_.Status -in 'Done', 'Planned' }).Count
        $result.Failed = @($items | Where-Object { $_.Status -eq 'Failed' }).Count
        $result.Blocked = @($items | Where-Object { $_.Status -eq 'Blocked' }).Count
        if (-not $Preview -and (Test-Path -LiteralPath $state.File)) { $result.Backup = $state.File }

        if (-not $Preview) {
            $script:HwCache = @{}
            $result.FaceitAfter = @(Get-CsFaceitChecks $catalog $true)
            $result.FaceitWorse = @(Compare-CsFaceitChecks $result.FaceitBefore $result.FaceitAfter)
        }

        Write-Step 'Done'
        if ($result.Failed -or $result.FailedSteps.Count) {
            Write-Bad "$($result.Failed) change(s) failed$(if ($result.FailedSteps.Count) { ", steps that stopped early: $($result.FailedSteps -join ', ')" }). See the [!] lines above."
        }
        if ($result.Blocked) { Write-Bad "$($result.Blocked) change(s) were blocked by the FACEIT guard and not made." }
        if ($Preview) { Write-Host "  Preview finished: $($result.Changed) change(s) planned. Nothing was changed." -ForegroundColor Magenta
            if ($result.Changed) { Write-Host "  Before the first change Apply makes a restore point. If System Protection for $env:SystemDrive is off, that turns it on for good." }
        }
        else {
            if ($result.FaceitWorse.Count) {
                Write-Bad 'These FACEIT checks are worse than before this run. Run scripts\Restore.ps1:'
                foreach ($c in $result.FaceitWorse) { Show-CsCheck $c }
            } else { Write-Ok 'FACEIT checks: nothing got worse' }
            Write-Host "  Backup: $(if ($result.Backup) { $result.Backup } else { 'none, nothing had to be changed' })"
            Write-Host "  Log:    $log"
            Write-Host '  Restart Windows, then run scripts\HealthCheck.ps1.' -ForegroundColor Green
        }
    } finally {
        if ($log) { Stop-Transcript | Out-Null }
        $script:RestorePointText = ''
        $script:Preview = $false
    }
    $result
}
