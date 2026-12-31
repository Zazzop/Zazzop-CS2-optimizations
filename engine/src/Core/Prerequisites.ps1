# What has to be true before anything is installed: the PC, the files of this folder, administrator rights.
# Install.ps1 loads this file alone to check the other files before it runs them, so Get-CsReleaseFiles and
# Test-CsReleaseFiles must not call anything outside this file.

# ---------------------------------------------------------------- the files of this folder
# Files that Windows PowerShell runs or reads as settings. Nothing outside these places is ever touched: somebody may
# have extracted the ZIP straight into Downloads.
function Get-CsReleaseFiles([string]$Root) {
    foreach ($name in 'Install.bat', 'Install.ps1', 'Zazzop-CS2-optimizations.ps1', 'VERSION') {
        $path = [System.IO.Path]::Combine($Root, $name)
        if ([System.IO.File]::Exists($path)) { Get-Item -LiteralPath $path }
    }
    foreach ($name in 'src', 'modules', 'profiles', 'scripts') {
        $path = [System.IO.Path]::Combine($Root, $name)
        if ([System.IO.Directory]::Exists($path)) { Get-ChildItem -LiteralPath $path -Recurse -File }
    }
}

function Test-CsReleaseFiles([string]$Root) {
    <# Compares the folder with SHA256SUMS.txt of a release. Finds damaged and half-extracted downloads and later edits.
       It cannot prove who made the files: compare the hash of the ZIP with the one on the release page for that. #>
    $Root = [System.IO.Path]::GetFullPath($Root).TrimEnd('\')
    $result = [pscustomobject]@{ HasList = $false; Checked = 0; Modified = @(); Missing = @(); Added = @(); Ok = $true }
    $list = [System.IO.Path]::Combine($Root, 'SHA256SUMS.txt')
    if (-not [System.IO.File]::Exists($list)) { return $result }
    $result.HasList = $true
    $known = New-Object 'System.Collections.Generic.HashSet[string]' ([StringComparer]::OrdinalIgnoreCase)
    foreach ($line in [System.IO.File]::ReadAllLines($list)) {
        if (-not $line.Trim()) { continue }
        $m = [regex]::Match($line, '^([0-9a-fA-F]{64}) [ *](.+)$')
        if (-not $m.Success) { $result.Modified += 'SHA256SUMS.txt'; continue }
        $name = $m.Groups[2].Value.Trim() -replace '/', '\'
        $path = [System.IO.Path]::GetFullPath([System.IO.Path]::Combine($Root, $name))
        if (-not $path.StartsWith("$Root\", [StringComparison]::OrdinalIgnoreCase)) { $result.Modified += $name; continue }
        [void]$known.Add($path)
        $result.Checked++
        if (-not [System.IO.File]::Exists($path)) { $result.Missing += $name }
        elseif ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $m.Groups[1].Value) { $result.Modified += $name }
    }
    if (-not $result.Checked) { $result.Modified += 'SHA256SUMS.txt' }
    # Every script under src and modules is loaded, so one that was added counts as much as one that was changed.
    $result.Added = @(Get-CsReleaseFiles $Root | Where-Object { -not $known.Contains($_.FullName) } | ForEach-Object { $_.FullName.Substring($Root.Length + 1) })
    $result.Modified = @($result.Modified | Select-Object -Unique)
    $result.Ok = -not ($result.Modified.Count + $result.Missing.Count + $result.Added.Count)
    $result
}

# Files from the internet carry a mark that makes Windows ask or refuse. Removes it from this project's files only.
function Unblock-CsReleaseFiles([string]$Root) {
    $n = 0
    foreach ($f in @(Get-CsReleaseFiles $Root)) {
        if (-not (Get-Item -LiteralPath $f.FullName -Stream 'Zone.Identifier' -ErrorAction SilentlyContinue)) { continue }
        Unblock-File -LiteralPath $f.FullName -ErrorAction Stop
        $n++
    }
    $n
}

# ---------------------------------------------------------------- the PC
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
      Returns one object per check: Id, Check, Status, Detail. "fail" means: do not install on this PC now.
      -State     facts from Get-CsPcState (default: this PC)
      -ReadOnly  for a preview: rights, running games and updates do not matter
    #>
    [CmdletBinding()] param($State = (Get-CsPcState), [switch]$ReadOnly)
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
    if (-not $s.Process64) { New-CsPrerequisite 'Process' 'PowerShell' 'fail' 'this is the 32-bit Windows PowerShell, which sees other registry keys. Start Install.bat instead' }

    if ($s.Admin) { New-CsPrerequisite 'Admin' 'Administrator rights' 'ok' 'yes' }
    elseif ($ReadOnly) { New-CsPrerequisite 'Admin' 'Administrator rights' 'skip' 'no: a preview works without them, but cannot see everything' }
    else { New-CsPrerequisite 'Admin' 'Administrator rights' 'fail' 'missing' }

    if ($s.OtherUser) { New-CsPrerequisite 'User' 'Account' 'warn' "$($s.OtherUser) is signed in, but this runs as $([Environment]::UserName). Settings per user (mouse, Game Bar, startup apps, CS2) would go to the wrong account. Sign in as the one who plays and make it an administrator for the installation" }
    else { New-CsPrerequisite 'User' 'Account' 'ok' 'the signed-in one' }

    if ($s.Managed) { New-CsPrerequisite 'Managed' 'Owner' 'warn' 'a company or school manages this PC. Ask its administrator first: the profile removes apps and changes policies that they may need or set again' }
    else { New-CsPrerequisite 'Managed' 'Owner' 'ok' 'not managed by an organisation' }

    if ($s.FreeGB -lt 1) { New-CsPrerequisite 'Disk' 'Free space' 'fail' "$($s.FreeGB) GB on $env:SystemDrive is not enough for a restore point and the backup" }
    elseif ($s.FreeGB -lt 5) { New-CsPrerequisite 'Disk' 'Free space' 'warn' "only $($s.FreeGB) GB on ${env:SystemDrive}: Windows may drop the restore point" }
    else { New-CsPrerequisite 'Disk' 'Free space' 'ok' "$($s.FreeGB) GB on $env:SystemDrive" }

    if ($ReadOnly) { return }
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

# One line each for the installer and the menu.
function Get-CsPcSummary {
    [CmdletBinding()] param()
    $gpu = @(Get-CsGpus | Sort-Object { if ($_.IsDiscrete) { 0 } else { 1 } })
    $ram = try { [math]::Round((Get-CimInstance Win32_ComputerSystem -ErrorAction Stop).TotalPhysicalMemory / 1GB) } catch { 0 }
    [pscustomobject]@{
        Cpu    = Get-CsCpuName
        Gpu    = @($gpu | ForEach-Object { $_.Name })
        RamGB  = $ram
        Laptop = Test-CsHardware 'Laptop'
        X3D    = Test-CsHardware 'DualCcdX3D'
        Cs2    = Get-CsCs2Exe
    }
}

# ---------------------------------------------------------------- starting scripts
function Get-CsPowerShellExe { "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" }

# Parameters as PowerShell text: -Name 'value' -List 'a','b' -Switch
function ConvertTo-CsParameterText([hashtable]$Parameters) {
    $parts = foreach ($k in @($Parameters.Keys | Sort-Object)) {
        $v = $Parameters[$k]
        if ($v -is [bool] -or $v -is [switch]) { if ($v) { "-$k" }; continue }
        $quoted = @($v | ForEach-Object { "'" + [System.Management.Automation.Language.CodeGeneration]::EscapeSingleQuotedStringContent("$_") + "'" })
        if ($quoted.Count) { "-$k $($quoted -join ',')" }
    }
    @($parts) -join ' '
}

# Arguments for an elevated powershell.exe. The path is text in single quotes, so spaces, &, ( ), !, % and quotes in
# folder names are harmless. The window stays open, also when the script cannot be loaded.
function Get-CsElevatedArguments([string]$Script, [hashtable]$Parameters = @{}) {
    $path = [System.Management.Automation.Language.CodeGeneration]::EscapeSingleQuotedStringContent($Script)
    $code = "try { & '$path' $(ConvertTo-CsParameterText $Parameters) } catch { Write-Host `$_ -ForegroundColor Red; `$global:LASTEXITCODE = 1 }; " +
        "`$code = `$LASTEXITCODE; [void](Read-Host 'Press Enter to close this window'); exit `$code"
    '-NoProfile -ExecutionPolicy Bypass -Command "' + ($code -replace '"', '\"') + '"'
}

# Opens the script in a new administrator window. Returns $false when the user says no to Windows' question.
function Start-CsElevated([string]$Script, [hashtable]$Parameters = @{}) {
    # A mapped drive does not exist in the administrator's session.
    $drive = [System.IO.Path]::GetPathRoot($Script)
    if ($drive -match '^[A-Za-z]:' -and (New-Object System.IO.DriveInfo $drive).DriveType -eq 'Network') { throw "$drive is a network drive: copy the folder to a disk of this PC first" }
    try { Start-Process -FilePath (Get-CsPowerShellExe) -ArgumentList (Get-CsElevatedArguments $Script $Parameters) -Verb RunAs -ErrorAction Stop }
    catch { Write-Verbose "Elevation: $($_.Exception.Message)"; return $false }
    $true
}

# Arguments for "powershell.exe -File". A list becomes "a,b": the scripts split it.
function Get-CsScriptArguments([string]$Script, [hashtable]$Parameters = @{}) {
    $text = "-NoProfile -ExecutionPolicy Bypass -File `"$Script`""
    foreach ($k in @($Parameters.Keys | Sort-Object)) {
        $v = $Parameters[$k]
        if ($v -is [bool] -or $v -is [switch]) { if ($v) { $text += " -$k" } }
        else { $text += " -$k `"$(@($v) -join ',')`"" }
    }
    $text
}

# Runs a script in its own process in this window, so that it cannot disturb the menu. Returns the exit code.
function Invoke-CsScript([string]$Script, [hashtable]$Parameters = @{}) {
    $p = Start-Process -FilePath (Get-CsPowerShellExe) -ArgumentList (Get-CsScriptArguments $Script $Parameters) -NoNewWindow -PassThru
    [void]$p.Handle   # without this, ExitCode stays empty
    $p.WaitForExit()
    $p.ExitCode
}
