#requires -Version 5.1
<#
.SYNOPSIS
    CS-FPS-OS menu. Each choice runs one script from .\scripts.
.DESCRIPTION
    Right-click > Run with PowerShell, or:
        powershell -ExecutionPolicy Bypass -File .\CS-FPS-OS.ps1
    The menu asks for administrator rights once, then stays open until you quit.
    Every script in .\scripts can also be run on its own (see README).
#>

$ErrorActionPreference = 'Continue'
$scripts = Join-Path $PSScriptRoot 'scripts'

# Downloaded ZIPs carry the "from the internet" mark; unblock so child scripts load.
Get-ChildItem $PSScriptRoot -Recurse -Include *.ps1, *.psm1, *.psd1 -ErrorAction SilentlyContinue | Unblock-File -ErrorAction SilentlyContinue

$isAdmin = ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
    [Security.Principal.WindowsBuiltInRole]::Administrator)
# Windows PowerShell 5.1 is required: AppX cmdlets are unreliable in PowerShell 7.
if (-not $isAdmin -or $PSVersionTable.PSEdition -eq 'Core') {
    $ps = "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe"
    $arg = "-NoProfile -ExecutionPolicy Bypass -File `"$PSCommandPath`""
    if ($isAdmin) { & $ps -NoProfile -ExecutionPolicy Bypass -File $PSCommandPath }
    else {
        try { Start-Process $ps -ArgumentList $arg -Verb RunAs -ErrorAction Stop }
        catch { Write-Host 'Administrator rights are required. Accept the UAC prompt to continue.' -ForegroundColor Red; Start-Sleep 3 }
    }
    exit
}
Set-ExecutionPolicy -Scope Process -ExecutionPolicy Bypass -Force

$menu = @(
    @{ Key = '1'; Script = 'Audit';    Text = 'Audit         process count, RAM, hardware, GPU, displays, startup, network, FACEIT readiness (read-only)' }
    @{ Key = 'H'; Script = 'Audit';    Text = 'Audit report  same, and saves it to the Desktop as HTML + JSON'; Args = @{ Html = $true; Json = $true } }
    @{ Key = 'S'; Script = 'Audit';    Text = 'Snapshot      measure the background load, before and after (read-only, 1 minute)'; Ask = 'Snapshot' }
    @{ Key = 'P'; Script = 'All';      Text = 'Preview ALL   show every change Apply ALL would make (changes nothing)'; Args = @{ Preview = $true }; Extended = $true }
    @{ Key = '2'; Script = 'All';      Text = 'Apply ALL     every step below (3-8)'; Confirm = $true; Extended = $true }
    @{ Key = '3'; Script = 'Services'; Text = 'Services      disable services a CS2 PC does not need (hardware-aware)'; Confirm = $true; Extended = $true }
    @{ Key = '4'; Script = 'Tweaks';   Text = 'Tweaks        telemetry, suggestions, Widgets, Game Bar recording, mouse, Sticky Keys prompt, looks'; Confirm = $true; Extended = $true }
    @{ Key = '5'; Script = 'Tasks';    Text = 'Tasks         scheduled tasks + startup apps' ; Confirm = $true; Extended = $true }
    @{ Key = '6'; Script = 'Network';  Text = 'Network       adapter power saving off, NetBIOS/discovery/file sharing off'; Confirm = $true; Extended = $true }
    @{ Key = '7'; Script = 'CS2';      Text = 'CS2           high-performance GPU (for PCs with two GPUs)'; Confirm = $true; Extended = $true }
    @{ Key = 'G'; Script = 'GPU';      Text = 'GPU           turn on hardware-accelerated GPU scheduling if supported (optional, reboot)'; Confirm = $true; Args = @{ Hags = $true } }
    @{ Key = '8'; Script = 'Apps';     Text = 'Apps          remove ~30 built-in apps (NOT undoable)'; Confirm = $true; Hard = $true; Extended = $true }
    @{ Key = '9'; Script = 'Restore';  Text = 'Restore       undo everything CS-FPS-OS changed (except removed apps)'; Confirm = $true }
    @{ Key = 'R'; Script = 'Restore';  Text = 'Restore old   undo only what older versions changed and this one no longer does'; Confirm = $true; Args = @{ Retired = $true } }
)

# What [E] switches on, and what it costs. Same words as the README.
$extendedCosts = @(
    'Search indexing off:      searching in Start, Explorer and Outlook gets slower or misses files'
    'svchost grouping:         fewer processes in Task Manager, less isolation between services, no FPS'
    'Crash reports, diagnostics off: troubleshooters stop working, crashes are harder to explain'
    'Connected devices, clipboard:   no Night light, Phone Link, Win+V history'
    'Smart card, SysMain, background Store apps off (no notifications from Store apps)'
    'Network:                  interrupt moderation off, DSCP 46 for cs2.exe'
    'CS2:                      fullscreen optimizations off'
    'Apps (NOT undoable):      OneDrive, Xbox Game Bar, Outlook, Sticky Notes, Camera, Clipchamp, To Do, Phone Link...'
)
$script:extended = $false

function Show-Menu {
    Clear-Host
    Write-Host ''
    Write-Host '   ____ ____        _____ ____  ____         ___  ____  ' -ForegroundColor DarkYellow
    Write-Host '  / ___/ ___|      |  ___|  _ \/ ___|       / _ \/ ___| ' -ForegroundColor DarkYellow
    Write-Host ' | |   \___ \ _____| |_  | |_) \___ \ _____| | | \___ \ ' -ForegroundColor Yellow
    Write-Host ' | |___ ___) |_____|  _| |  __/ ___) |_____| |_| |___) |' -ForegroundColor Yellow
    Write-Host '  \____|____/      |_|   |_|   |____/       \___/|____/ ' -ForegroundColor White
    Write-Host '        CS2 + FACEIT only Windows. Nothing else runs.' -ForegroundColor DarkGray
    Write-Host ''
    foreach ($m in $menu) {
        $color = if ($m.Script -eq 'Restore') { 'Cyan' } elseif ($m.ContainsKey('Hard')) { 'Yellow' } else { 'Gray' }
        Write-Host "  [$($m.Key)] $($m.Text)" -ForegroundColor $color
    }
    if ($script:extended) { Write-Host '  [E] Extended set: ON   (steps 2-8 and Preview also make the unproven or feature-costing changes)' -ForegroundColor Yellow }
    else { Write-Host '  [E] Extended set: off  (switch on for more changes that are unproven or cost a feature)' -ForegroundColor Gray }
    Write-Host '  [Q] Quit'
    Write-Host ''
    Write-Host '  Never touched: TPM, Secure Boot, VBS/HVCI, bcdedit, Windows Update, Defender, power plan.' -ForegroundColor DarkGray
    if ($script:otherUser) { Write-Host "`n  [!] Signed in as $script:otherUser but running as ${env:USERNAME}: per-user settings will go to this admin account." -ForegroundColor Yellow }
}

# Warn once if a different (admin) account was used to elevate: HKCU settings would miss the gamer.
$script:otherUser = $null
try {
    $shell = Get-CimInstance Win32_Process -Filter "Name='explorer.exe'" | Select-Object -First 1
    if ($shell -and (Invoke-CimMethod -InputObject $shell -MethodName GetOwnerSid).Sid -ne [Security.Principal.WindowsIdentity]::GetCurrent().User.Value) {
        $o = Invoke-CimMethod -InputObject $shell -MethodName GetOwner; $script:otherUser = "$($o.Domain)\$($o.User)"
    }
} catch { Write-Verbose $_.Exception.Message }

while ($true) {
    Show-Menu
    $choice = (Read-Host "`n  Choice").Trim().ToUpperInvariant()
    if ($choice -eq 'Q') { break }
    if ($choice -eq 'E') {
        if ($script:extended) { $script:extended = $false; continue }
        Write-Host "`n  The Extended set has no measured FPS gain in CS2. It costs you:" -ForegroundColor Yellow
        foreach ($line in $extendedCosts) { Write-Host "    - $line" }
        $script:extended = (Read-Host "`n  Switch it on? Type Y") -eq 'Y'
        continue
    }
    $item = $menu | Where-Object { $_.Key -eq $choice }
    if (-not $item) { continue }

    if ($item.ContainsKey('Confirm')) {
        $word = if ($item.ContainsKey('Hard') -or $item.Script -eq 'All') { 'YES' } else { 'Y' }
        if ($item.Script -eq 'All') {
            Write-Host "`n  Disables services, scheduled tasks and startup apps, removes ~30 built-in apps, turns off network power saving." -ForegroundColor Yellow
            Write-Host '  Everything except app removal is undone by [9] Restore.' -ForegroundColor Yellow
        }
        if ($script:extended -and $item.ContainsKey('Extended')) { Write-Host "`n  Extended set: ON" -ForegroundColor Yellow }
        if ($script:otherUser -and $item.Script -ne 'Restore') { Write-Host "`n  [!] You are signed in as $script:otherUser. Per-user settings would go to $env:USERNAME instead." -ForegroundColor Yellow }
        if ((Read-Host "`n  Run '$($item.Script)'? Type $word to continue") -ne $word) { continue }
    }

    $runArgs = @{}
    if ($item.ContainsKey('Args')) { foreach ($k in $item.Args.Keys) { $runArgs[$k] = $item.Args[$k] } }
    if ($script:extended -and $item.ContainsKey('Extended')) { $runArgs['Extended'] = $true }
    if ($item.ContainsKey('Ask')) {
        Write-Host "`n  For a fair number: reboot, wait 5 minutes, close everything. Take 'before', apply, reboot, take 'after'."
        $name = (Read-Host '  Name of this snapshot (before / after), or C to compare before and after').Trim()
        if (-not $name) { continue }
        if ($name -eq 'C') { $runArgs['Compare'] = 'before', 'after' } else { $runArgs['Save'] = $name }
    }
    try { & (Join-Path $scripts "$($item.Script).ps1") @runArgs }
    catch { Write-Host "  [!] $($_.Exception.Message)" -ForegroundColor Red }
    Write-Host ''
    Read-Host '  Press Enter to return to the menu' | Out-Null
}
