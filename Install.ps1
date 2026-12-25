#requires -Version 5.1
<#
  Checks this PC, shows every change, asks, and applies a profile. Start it with Install.bat.
    Install.ps1                                          asks for everything
    Install.ps1 -Preview -Profile AggressiveCompetitive  shows the checks and the changes, changes nothing
    Install.ps1 -Profile SafeCompetitive -AcceptChanges  unattended, from an administrator window. Never restarts the PC
  -SkipApps keeps the built-in apps. -SkipSteps leaves out steps, for example Network,Startup.
  -Ignore goes on although a check refuses this PC: Edition, Windows, Architecture, Disk, Update, Games. For test machines only.
  Exit codes: 0 done, 1 a change failed or an error, 2 a FACEIT check got worse, 3 this PC or this window is
  refused, 4 stopped by you, 5 files of this folder are missing or changed, 9 goes on in the administrator window.
#>
[CmdletBinding()]
param(
    [ValidateSet('SafeCompetitive', 'AggressiveCompetitive', 'ExtremeExperimental')][Alias('Profile')][string]$ProfileName,
    [switch]$AcceptChanges, [switch]$Preview, [switch]$SkipApps, [string[]]$SkipSteps, [string[]]$Ignore,
    [switch]$KeepPrinter, [switch]$KeepBluetooth, [switch]$KeepWifi, [switch]$KeepOneDrive, [string[]]$KeepStartup, [string[]]$KeepService,
    [switch]$DefenderExclusion, [switch]$Hags, [switch]$QosDscp, [switch]$NoFullscreenOptimizations,
    [ValidateSet('Auto', 'LowLatency', 'MaxPerformance', 'Balanced', 'AmdX3D', 'IntelHybrid', 'WindowsBalanced', 'None')][string]$PowerProfile,
    [switch]$PowerPlanOnLaptop, [switch]$ResetCpuTweaks, [switch]$ResetTcp, [switch]$PreferWifi5GHz,
    [switch]$Elevated   # set by the script itself: this is the second try, do not ask for administrator rights again
)
if ($PSVersionTable.PSEdition -ne 'Core' -and ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
    # Not from Documents: every program of the user can put a module there, and here it would run as administrator.
    $env:PSModulePath = "$PSHOME\Modules;$([Environment]::GetFolderPath('ProgramFiles'))\WindowsPowerShell\Modules"
}
$ErrorActionPreference = 'Stop'
$stages = 14
function Write-Stage([int]$Number, [string]$Title) { Write-Host ("`n[{0,2}/{1}] {2}" -f $Number, $stages, $Title) -ForegroundColor Cyan }
function Write-Note([string]$Text) { Write-Host "  [!] $Text" -ForegroundColor Yellow }   # the module exports only *-Cs*
function Write-Bye([string]$Text, [string]$Color = 'Yellow') { Write-Host "`n  $Text" -ForegroundColor $Color }

if ($PSVersionTable.PSEdition -eq 'Core') { Write-Bye 'This needs Windows PowerShell 5.1, not PowerShell 7. Start Install.bat.'; exit 3 }
if ($AcceptChanges -and $Preview) { Write-Bye '-AcceptChanges and -Preview contradict each other.'; exit 3 }
$ask = -not ($AcceptChanges -or $Preview)

try {
    # The files are checked before any other script of this folder runs.
    $files = & { . (Join-Path $PSScriptRoot 'src\Core\Prerequisites.ps1'); Test-CsReleaseFiles $PSScriptRoot }
    if ($files.HasList -and $files.Ok) { Write-Host "  Files: all $($files.Checked) match SHA256SUMS.txt" -ForegroundColor Green }
    elseif (-not $files.HasList) { Write-Host '  Files: no SHA256SUMS.txt here (a git checkout, not a release), so they were not compared' -ForegroundColor DarkGray }
    else {
        Write-Bye 'This folder is not the release as it was published:' 'Red'
        foreach ($k in 'Missing', 'Modified', 'Added') { foreach ($f in $files.$k) { Write-Host ("    {0,-9} {1}" -f $k.ToLowerInvariant(), $f) -ForegroundColor Yellow } }
        Write-Host '  Damaged or half-extracted? Download the ZIP again. Go on only if you made these changes yourself.'
        if (-not $ask -or (Read-Host '  Type CHANGED to go on, anything else stops').Trim() -ne 'CHANGED') { exit 5 }
    }

    Import-Module ([WildcardPattern]::Escape((Join-Path $PSScriptRoot 'src\ZazzopCS2.psm1'))) -Force -DisableNameChecking
    $names = { param($List) @($List -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ }) }   # "powershell -File" passes "a,b" as one text
    $skip = @(& $names $SkipSteps); if ($SkipApps) { $skip += 'Apps' }
    $ignored = @(& $names $Ignore)
    $known = @(Get-CsSteps | ForEach-Object { $_.Name })
    foreach ($s in $skip) { if ($known -notcontains $s) { throw "Unknown step '$s' in -SkipSteps. There are: $($known -join ', ')" } }
    $may = 'Edition', 'Windows', 'Architecture', 'Disk', 'Update', 'Games'
    foreach ($i in $ignored) { if ($may -notcontains $i) { throw "'$i' cannot be ignored. Only: $($may -join ', ')" } }
    if (-not $Preview) { [void](Unblock-CsReleaseFiles $PSScriptRoot) }

    $version = (Get-Content -LiteralPath (Join-Path $PSScriptRoot 'VERSION') -TotalCount 1).Trim()
    Write-Host "`n  ZAZZOP CS2 OPTIMIZATIONS $version" -ForegroundColor White
    Write-Host '  Nothing is changed before you have seen the list and confirmed it. Restore undoes everything except removed apps and deleted Recall snapshots.'
    if ($Preview) { Write-Host '  PREVIEW: nothing will be changed.' -ForegroundColor Magenta }

    $checks = @(Test-CsPrerequisites -ReadOnly:$Preview)
    foreach ($c in $checks) { if ($c.Status -eq 'fail' -and $ignored -contains $c.Id) { $c.Status = 'warn'; $c.Detail += ' (ignored: -Ignore)' } }
    $byId = { param([string[]]$Ids) @($checks | Where-Object { $Ids -contains $_.Id }) }
    # A preview shows what is wrong and goes on: it changes nothing.
    $refuse = { param($List) @($List | Where-Object { $_.Status -eq 'fail' }).Count -and -not $Preview }

    Write-Stage 1 'Windows'
    $part = & $byId 'Edition', 'Windows', 'Architecture', 'Process'
    foreach ($c in $part) { Show-CsCheck $c }
    if (& $refuse $part) { Write-Bye 'This PC is not supported. Nothing was changed.'; exit 3 }

    Write-Stage 2 'Administrator rights'
    Show-CsCheck (& $byId 'Admin')[0]
    if (& $refuse (& $byId 'Admin')) {
        if ($Elevated) { Write-Bye 'Windows started this window without administrator rights. Sign in with an administrator account and try again.'; exit 3 }
        if (-not $ask) { Write-Bye 'Unattended use needs a window that already has administrator rights.'; exit 3 }
        Write-Host '  Windows will ask for permission now. The installation goes on in a new window.'
        $again = @{ Elevated = $true }
        foreach ($k in $PSBoundParameters.Keys) { $again[$k] = $PSBoundParameters[$k] }
        if (Start-CsElevated $PSCommandPath $again) { exit 9 }
        Write-Bye 'No permission, so nothing was changed.'; exit 4
    }

    Write-Stage 3 'Account'
    $user = (& $byId 'User')[0]
    Show-CsCheck $user
    if ($user.Status -eq 'warn' -and $ask -and -not (Confirm-CsYes 'Go on with the account of this window?')) { Write-Bye 'Stopped. Nothing was changed.'; exit 4 }

    Write-Stage 4 'Hardware'
    $pc = Get-CsPcSummary
    Write-Host "  CPU:  $($pc.Cpu)$(if ($pc.X3D) { ' (V-Cache on one of two dies: the parts of Windows it needs are kept)' })"
    Write-Host "  GPU:  $(if ($pc.Gpu.Count) { $pc.Gpu -join ', ' } else { 'none found' })"
    Write-Host "  RAM:  $($pc.RamGB) GB, $(if ($pc.Laptop) { 'laptop' } else { 'desktop' })"
    Write-Host "  CS2:  $(if ($pc.Cs2) { $pc.Cs2 } else { 'not found: its settings are skipped' })"

    Write-Stage 5 'State of this PC'
    $ids = 'Disk', 'Update', 'Reboot', 'Power', 'Games'
    for ($try = 0; ; $try++) {
        $part = & $byId $ids
        foreach ($c in $part) { Show-CsCheck $c }
        if (-not (& $refuse $part)) { break }
        if (-not $ask -or $try -ge 9) { Write-Bye 'Stopped by the checks above. Nothing was changed.'; exit 3 }
        $a = Read-CsLine '  Fix that, then press Enter to check again (0 stops)'
        if ($null -eq $a -or $a -eq '0') { Write-Bye 'Stopped. Nothing was changed.'; exit 4 }
        $checks = @(Test-CsPrerequisites)
        foreach ($c in $checks) { if ($c.Status -eq 'fail' -and $ignored -contains $c.Id) { $c.Status = 'warn' } }
    }
    if ($ask -and @($part | Where-Object { $_.Status -eq 'warn' }).Count -and -not (Confirm-CsYes 'Go on with these warnings?')) { Write-Bye 'Stopped. Nothing was changed.'; exit 4 }

    Write-Stage 6 'FACEIT requirements'
    $before = Get-CsAuditData
    foreach ($c in $before.Faceit) { Show-CsCheck $c }
    Write-Host "  $(Get-CsVerdictText $before.Verdict)" -ForegroundColor White
    if ($before.Verdict -eq 'fail') {
        Write-Host '  This tool cannot fix these: they are set in the BIOS or in Windows, see docs\. It does not make them worse either.'
        if ($ask -and -not (Confirm-CsYes 'Go on without them?')) { Write-Bye 'Stopped. Nothing was changed.'; exit 4 }
    }

    Write-Stage 7 'Profile'
    if ($ProfileName -or -not $ask) { $choice = Get-CsRunProfile $(if ($ProfileName) { $ProfileName } else { 'SafeCompetitive' }) }
    else {
        foreach ($p in Get-CsRunProfile) { Show-CsProfileCosts $p }
        $choice = Read-CsProfile
        if (-not $choice) { Write-Bye 'Stopped. Nothing was changed.'; exit 4 }
    }
    Show-CsProfileCosts $choice
    $steps = @($choice.Steps | Where-Object { $skip -notcontains $_ })
    if ($skip.Count) { Write-Host "  Left out: $($skip -join ', ')" -ForegroundColor DarkGray }

    Write-Stage 8 'Audit before the installation'
    Write-Host "  Processes: $($before.System.Processes)   running services: $($before.System.RunningServices)   RAM in use: $($before.System.RamUsedGB) of $($before.System.RamTotalGB) GB   startup apps: $(@($before.Startup.Apps).Count)"
    if (-not $Preview) {
        $saved = Join-Path $env:LOCALAPPDATA "Zazzop-CS2\before-$(Format-CsDate (Get-Date) 'yyyyMMdd-HHmmss').json"
        try { $saved = Export-CsAuditJson -Data $before -Path $saved; Write-Host "  Saved: $saved" }
        catch { $saved = $null; Write-Note "Not saved: $(Get-CsErrorText $_)" }
    }

    Write-Stage 9 'Preview of all changes'
    $options = @{}
    foreach ($k in $PSBoundParameters.Keys) {
        if ($k -notin 'ProfileName', 'AcceptChanges', 'Preview', 'SkipApps', 'SkipSteps', 'Ignore', 'Elevated', 'Verbose') { $options[$k] = $PSBoundParameters[$k] }
    }
    $plan = Invoke-CsRun -ProfileName $choice.Name -Steps $steps -Options $options -Preview
    Show-CsPlanSummary $plan
    if ($plan.FailedSteps.Count) { Write-Note "Could not be read: $($plan.FailedSteps -join ', '). These steps may stop early" }
    if ($Preview) { Write-Bye 'Preview finished. Nothing was changed.' 'Green'; exit $(if ($plan.FailedSteps.Count) { 1 } else { 0 }) }
    if (-not $plan.Changed) { Write-Bye 'Everything is already set. There is nothing to do.' 'Green'; exit 0 }
    if ($ask -and (Confirm-CsYes 'Save this list as a text file?')) {
        try { Write-Host "  Saved: $(Export-CsPlanText $plan)" } catch { Write-Note "Not saved: $(Get-CsErrorText $_)" }
    }

    Write-Stage 10 'Your confirmation'
    $apps = @($plan.Items | Where-Object { $_.Step -eq 'Apps' -and $_.Status -eq 'Planned' })
    if ($apps.Count -and $ask) {
        Write-Note "$($apps.Count) app(s) would be removed for good. Restore cannot bring them back, only Microsoft Store can:"
        foreach ($a in $apps) { Write-Host "      $($a.Text)" }
        if (-not (Confirm-CsYes 'Remove these apps? No keeps them and goes on')) { $steps = @($steps | Where-Object { $_ -ne 'Apps' }); $apps = @() }
    }
    $count = @($plan.Items | Where-Object { $_.Status -eq 'Planned' -and $steps -contains $_.Step }).Count
    if (-not $count) { Write-Bye 'Nothing is left to do. Nothing was changed.' 'Green'; exit 0 }
    Write-Host "  $count change(s), profile $($choice.Title). A restore point and a backup are made first."
    if ($ask -and -not (Confirm-CsWord 'Make these changes now?' $choice.Confirm)) { Write-Bye 'Stopped. Nothing was changed.'; exit 4 }
    if ($AcceptChanges) { Write-Host '  Accepted with -AcceptChanges.' }

    Write-Stage 11 'Making the changes'
    $run = Invoke-CsRun -ProfileName $choice.Name -Steps $steps -Options $options

    Write-Stage 12 'Report'
    Write-Host "  $($run.Changed) done, $($run.Failed) failed, $($run.Blocked) blocked by the FACEIT guard"
    if (Get-Command Export-CsRunReport -ErrorAction SilentlyContinue) {
        try { foreach ($f in @(Export-CsRunReport $run)) { if ($f -is [string]) { Write-Host "  $f" } else { foreach ($x in $f.PSObject.Properties) { Write-Host "  $($x.Value)" } } } } catch { Write-Note "No report file: $(Get-CsErrorText $_)" }
    }
    if ($run.Log) { Write-Host "  $($run.Log)" }
    if ($run.Backup) { Write-Host "  $($run.Backup)" }

    Write-Stage 13 'Check after the installation'
    # The same list again, quietly: what is still in it did not stick.
    $again = @($steps | Where-Object { $_ -ne 'Apps' })
    $rest = if ($again.Count) { Invoke-CsRun -ProfileName $choice.Name -Steps $again -Options $options -Preview 6>$null } else { [pscustomobject]@{ Items = @() } }
    $open = @($rest.Items | Where-Object { $_.Status -eq 'Planned' })
    if ($open.Count) { Write-Note "$($open.Count) setting(s) are not as wanted:"; foreach ($i in $open) { Write-Host "      $($i.Text)" } }
    else { Write-Host '  [+] Every setting reads back as wanted' -ForegroundColor Green }
    if ($run.FaceitWorse.Count) {
        Write-Note 'FACEIT checks that are worse than before. Undo this run with scripts\Restore.ps1:'
        foreach ($c in $run.FaceitWorse) { Show-CsCheck $c }
    } else { Write-Host '  [+] No FACEIT check got worse' -ForegroundColor Green }

    Write-Stage 14 'Restart'
    Write-Host '  Most changes work only after a restart. Afterwards:'
    Write-Host '    1. Open Zazzop-CS2-optimizations.ps1 (or this installer) and run [16] System Health Check, or scripts\HealthCheck.ps1'
    if ($saved) { Write-Host "    2. To compare with before: scripts\Audit.ps1 -Compare `"$saved`"" }
    Write-Host '  To undo everything: scripts\Restore.ps1 as administrator, or [15] in the menu.'
    if ($ask -and (Confirm-CsYes 'Save your work first. Restart Windows now?')) { Restart-Computer }
    if ($run.Failed -or $run.FailedSteps.Count) { exit 1 }
    if ($run.FaceitWorse.Count) { exit 2 }
    exit 0
} catch {
    Write-Bye "Stopped by an error: $($_.Exception.Message)" 'Red'
    Write-Host "  $($_.InvocationInfo.PositionMessage)" -ForegroundColor DarkGray
    Write-Host '  If changes were already made, they are in the backup: scripts\Restore.ps1 undoes them.'
    exit 1
}
