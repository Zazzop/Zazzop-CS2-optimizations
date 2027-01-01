# What has to be true before a profile is applied: the Windows of this PC, administrator rights, nothing running that gets in the way.

function New-CsPrerequisite([string]$Id, [string]$Check, [ValidateSet('ok', 'warn', 'fail', 'skip')][string]$Status, [string]$Detail) {
    [pscustomobject]@{ Id = $Id; Check = $Check; Status = $Status; Detail = $Detail }
}

# $null when the question cannot be answered.
function Test-CsUpdateInstalling {
    # https://learn.microsoft.com/windows/win32/api/wuapi/nf-wuapi-iupdateinstaller-get_isbusy
    try { [bool](New-Object -ComObject Microsoft.Update.Installer).IsBusy }
    catch { Write-Verbose "Windows Update state: $($_.Exception.Message)"; $null }
}

function Test-CsRebootPending {
    @('HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing\RebootPending',
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired' | Where-Object { Test-Path -LiteralPath $_ }).Count -gt 0
}

function Test-CsOnBattery {
    try {
        Add-Type -AssemblyName System.Windows.Forms
        "$([System.Windows.Forms.SystemInformation]::PowerStatus.PowerLineStatus)" -eq 'Offline'
    } catch { Write-Verbose "Power state: $($_.Exception.Message)"; $false }
}

# CS2 and the FACEIT client. Not the service of FACEIT Anti-Cheat: that one may run all the time.
function Get-CsRunningGames {
    @(Get-Process -ErrorAction SilentlyContinue | Where-Object { Test-CsMatch $_.ProcessName '^(cs2|FACEIT|faceitclient)$' } | ForEach-Object { $_.ProcessName } | Sort-Object -Unique)
}

function Get-CsPcState {
    <# The facts Test-CsPrerequisites judges. Read-only. #>
    [CmdletBinding()] param()
    $cv = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    [pscustomobject]@{
        Build            = [int](Get-CsRegValue $cv 'CurrentBuildNumber')
        Revision         = Get-CsRegValue $cv 'UBR'
        Release          = "$(Get-CsRegValue $cv 'DisplayVersion')"
        Edition          = "$(Get-CsRegValue $cv 'EditionID')"
        InstallationType = "$(Get-CsRegValue $cv 'InstallationType')"   # Client, Server or Server Core. Never translated
        # $env:PROCESSOR_ARCHITECTURE says AMD64 or x86 inside an emulated process. This is the one of Windows.
        Architecture     = "$(Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Environment' 'PROCESSOR_ARCHITECTURE')"
        Process64        = [Environment]::Is64BitProcess
        Admin            = [bool](Test-CsAdmin)
        OtherUser        = Get-CsUserMismatch
        FreeGB           = [math]::Round((New-Object System.IO.DriveInfo $env:SystemDrive).AvailableFreeSpace / 1GB, 1)
        RebootPending    = Test-CsRebootPending
        UpdateInstalling = Test-CsUpdateInstalling
        OnBattery        = Test-CsOnBattery
        Running          = @(Get-CsRunningGames)
        Managed          = [bool](Test-CsManaged)
    }
}

function Test-CsPrerequisites {
    <#
      Returns one object per check: Id, Check, Status, Detail. "fail" means: change nothing on this PC now.
      -State     facts from Get-CsPcState (default: this PC)
    #>
    [CmdletBinding()] param($State = (Get-CsPcState))
    $s = $State
    $name = "build $($s.Build)$(if ($s.Revision) { ".$($s.Revision)" }) $($s.Release) $($s.Edition)"

    if ($s.InstallationType -ne 'Client') { New-CsPrerequisite 'Edition' 'Windows edition' 'fail' "$name is Windows Server: this tool knows only the services and apps of Windows 11" }
    else { New-CsPrerequisite 'Edition' 'Windows edition' 'ok' $s.Edition }

    if ($s.Build -lt 22000) { New-CsPrerequisite 'Windows' 'Windows version' 'fail' "$name is not Windows 11. The services, tasks and settings here were only checked on Windows 11. Upgrade first: nothing was changed" }
    else {
        $support = Get-CsWindowsSupport (Get-CsCatalog) $s.Build $s.Edition
        if ($s.InstallationType -ne 'Client' -or $support.Status -eq 'ok') { New-CsPrerequisite 'Windows' 'Windows version' 'ok' $name }
        elseif ($support.Status -eq 'fail') { New-CsPrerequisite 'Windows' 'Windows version' 'fail' "$name $($support.Detail)" }
        else { New-CsPrerequisite 'Windows' 'Windows version' 'warn' "$name is unknown to this version ($($support.Detail)). Look for a newer release of this tool" }
    }

    # A kernel driver has to be built for ARM64 (https://learn.microsoft.com/windows/arm/apps-on-arm-x86-emulation), and
    # FACEIT lists no ARM64 anti-cheat.
    if ($s.Architecture -eq 'AMD64') { New-CsPrerequisite 'Architecture' 'Processor type' 'ok' '64-bit (x64)' }
    else { New-CsPrerequisite 'Architecture' 'Processor type' 'fail' "$($s.Architecture): x64 is required. FACEIT offers no anti-cheat for ARM64, and x64 drivers cannot be loaded there" }
    if (-not $s.Process64) { New-CsPrerequisite 'Process' 'PowerShell' 'fail' 'this is the 32-bit Windows PowerShell, which sees other registry keys. Use the 64-bit one' }

    if ($s.Admin) { New-CsPrerequisite 'Admin' 'Administrator rights' 'ok' 'yes' }
    else { New-CsPrerequisite 'Admin' 'Administrator rights' 'fail' 'missing' }

    if ($s.OtherUser) { New-CsPrerequisite 'User' 'Account' 'warn' "$($s.OtherUser) is signed in, but this runs as $([Environment]::UserName). Settings per user (mouse, Game Bar, startup apps, CS2) would go to the wrong account. Sign in as the one who plays and make it an administrator for the run" }
    else { New-CsPrerequisite 'User' 'Account' 'ok' 'the signed-in one' }

    if ($s.Managed) { New-CsPrerequisite 'Managed' 'Owner' 'warn' 'a company or school manages this PC. Ask its administrator first: the profile removes apps and changes policies that they may need or set again' }
    else { New-CsPrerequisite 'Managed' 'Owner' 'ok' 'not managed by an organisation' }

    if ($s.FreeGB -lt 1) { New-CsPrerequisite 'Disk' 'Free space' 'fail' "$($s.FreeGB) GB on $env:SystemDrive is not enough for a restore point and the backup" }
    elseif ($s.FreeGB -lt 5) { New-CsPrerequisite 'Disk' 'Free space' 'warn' "only $($s.FreeGB) GB on ${env:SystemDrive}: Windows may drop the restore point" }
    else { New-CsPrerequisite 'Disk' 'Free space' 'ok' "$($s.FreeGB) GB on $env:SystemDrive" }

    if ($s.UpdateInstalling) { New-CsPrerequisite 'Update' 'Windows Update' 'fail' 'installing right now. Wait until it is finished' }
    elseif ($null -eq $s.UpdateInstalling) { New-CsPrerequisite 'Update' 'Windows Update' 'skip' 'state unknown' }
    else { New-CsPrerequisite 'Update' 'Windows Update' 'ok' 'not installing anything' }
    if ($s.RebootPending) { New-CsPrerequisite 'Reboot' 'Restart' 'warn' 'Windows is waiting for a restart to finish an update. Better restart first' }
    else { New-CsPrerequisite 'Reboot' 'Restart' 'ok' 'none pending' }
    if ($s.OnBattery) { New-CsPrerequisite 'Power' 'Power' 'warn' 'running on battery: plug it in' }
    else { New-CsPrerequisite 'Power' 'Power' 'ok' 'plugged in' }
    if (@($s.Running).Count) { New-CsPrerequisite 'Games' 'Running games' 'fail' "close first: $($s.Running -join ', ')" }
    else { New-CsPrerequisite 'Games' 'Running games' 'ok' 'CS2 and the FACEIT client are closed' }
}
