#requires -Version 5.1
# CS-FPS-OS engine.
#  * Each step first reads the PC and lists its changes, writes the old values of all of them to a JSON
#    backup, and only then changes anything. So a crash halfway never loses an original value.
#    Invoke-CsRestore puts them back. App removal is the only change that is not undone.
#  * Preview mode stops after the list and prints it.
#  * Backups live in an Administrators/SYSTEM-only folder and are validated against the profile
#    before Restore applies them, so a planted backup cannot be used to write arbitrary settings.
#  * An error is counted and shown, never swallowed. One failing change, step or backup does not stop the others.
#  * Power plans are deliberately never touched.

Set-StrictMode -Version 2
# Without this, a refused write is a "non-terminating" error on a normal PC (the default there is Continue): catch
# never runs and the change counts as done. Cmdlets that live in other script modules (network, tasks,
# Defender) do not see this variable, so those calls also pass -ErrorAction themselves.
$ErrorActionPreference = 'Stop'

$script:BackupDir   = Join-Path $env:ProgramData 'CS-FPS-OS'
$script:AllSteps    = @('Services', 'Tweaks', 'Tasks', 'Network', 'CS2', 'Gpu', 'Apps')
$script:BackupLists = @('Registry', 'Services', 'Tasks', 'Defender', 'NicProps', 'NicPower', 'NicBindings', 'QosPolicies', 'Features')
$script:RegKinds    = @('String', 'ExpandString', 'Binary', 'DWord', 'QWord', 'MultiString')
$script:Preview     = $false
$script:HwCache     = @{}
$script:QosName     = 'CS-FPS-OS CS2'
$script:LayersKey   = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'
$script:GpuPrefKey  = 'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences'
$script:SidAdmins   = New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-32-544'
$script:SidSystem   = New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-18'

. (Join-Path $PSScriptRoot 'CSFPSOS.Audit.ps1')
. (Join-Path $PSScriptRoot 'CSFPSOS.Snapshot.ps1')
. (Join-Path $PSScriptRoot 'CSFPSOS.Gpu.ps1')

function Get-CsProfile { Import-PowerShellDataFile (Join-Path $PSScriptRoot 'profile.psd1') }

function Write-Step([string]$Text) { Write-Host "`n== $Text" -ForegroundColor Cyan }
function Write-Ok([string]$Text)   { if ($script:Preview) { Write-Host "  [~] would: $Text" -ForegroundColor Magenta } else { Write-Host "  [+] $Text" -ForegroundColor Green } }
function Write-Skip([string]$Text) { Write-Host "  [-] $Text" -ForegroundColor DarkGray }
function Write-Bad([string]$Text)  { Write-Host "  [!] $Text" -ForegroundColor Yellow }

# The message of the error itself, without PowerShell's "Exception calling ..." around it.
function Get-CsErrorText($ErrorItem) { $ErrorItem.Exception.GetBaseException().Message.Trim().Split("`n")[0].Trim() }

# Case-insensitive match that does not depend on the user's culture. With -match, a Turkish
# (tr-TR) system lowercases "FACEIT" to "faceıt" and the pattern "faceit" never matches.
function Test-CsMatch([string]$Text, [string]$Pattern) {
    [regex]::IsMatch($Text, $Pattern, [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant')
}

function Test-CsAdmin {
    ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole(
        [Security.Principal.WindowsBuiltInRole]::Administrator)
}

# Windows PowerShell 5.1 turns redirected stderr of a program into a terminating error under 'Stop'.
function Invoke-CsNative([string]$File, [string[]]$Arguments) {
    $ErrorActionPreference = 'Continue'
    & $File @Arguments 2>$null
}

# HKCU tweaks land in the profile of the account that runs the script. When a standard user
# elevates with someone else's admin password, that is the wrong profile.
function Get-CsUserMismatch {
    try {
        $sid = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
        $shell = Get-CimInstance Win32_Process -Filter "Name='explorer.exe'" -ErrorAction Stop | Select-Object -First 1
        if (-not $shell) { return $null }
        $owner = Invoke-CimMethod -InputObject $shell -MethodName GetOwnerSid -ErrorAction Stop
        if ($owner.Sid -and $owner.Sid -ne $sid) {
            $o = Invoke-CimMethod -InputObject $shell -MethodName GetOwner -ErrorAction Stop
            return "$($o.Domain)\$($o.User)"
        }
    } catch { Write-Verbose "User check skipped: $($_.Exception.Message)" }
    $null
}

# ---------------------------------------------------------------- registry (every failure throws)
function Get-CsRegValue([string]$Path, [string]$Name) {
    if (-not (Test-Path -LiteralPath $Path)) { return $null }
    (Get-Item -LiteralPath $Path).GetValue($Name, $null)
}

function Get-CsRegState([string]$Path, [string]$Name) {
    $state = @{ Existed = $false; Kind = $null; Value = $null }
    if (Test-Path -LiteralPath $Path) {
        $key = Get-Item -LiteralPath $Path
        if ($key.GetValueNames() -contains $Name) {
            $state.Existed = $true
            $state.Kind = $key.GetValueKind($Name).ToString()
            $value = $key.GetValue($Name, $null, 'DoNotExpandEnvironmentNames')
            if ($value -is [byte[]]) { $value = [int[]]$value }   # plain numbers in the JSON
            $state.Value = $value
        }
    }
    $state
}

# "Registry value $Name of kind $Kind and content $Value" as one comparable text.
function Get-CsRegText([string]$Kind, $Value) {
    if ($Kind -eq 'DWord' -and $null -ne $Value) { $Value = ConvertTo-CsDWord $Value }
    "${Kind}:$(@($Value) -join ',')"
}

function Test-CsRegSame($State, [string]$Kind, $Value) {
    $State.Existed -and (Get-CsRegText $State.Kind $State.Value) -ceq (Get-CsRegText $Kind $Value)
}

function ConvertTo-CsDWord($Value) {
    $n = [long]$Value
    if ($n -gt [int]::MaxValue) { $n -= 4294967296 }   # 0xFFFFFFFF and -1 are the same DWORD
    [int]$n
}

function Open-CsRegKey([string]$Path, [switch]$Create) {
    $hive, $sub = $Path -split ':\\', 2
    $root = switch ($hive) {
        'HKLM' { [Microsoft.Win32.Registry]::LocalMachine }
        'HKCU' { [Microsoft.Win32.Registry]::CurrentUser }
        default { throw "Unsupported registry path: $Path" }
    }
    $key = $root.OpenSubKey($sub, $true)
    if (-not $key -and $Create) { $key = $root.CreateSubKey($sub) }
    $key
}

function Write-CsRegValue([string]$Path, [string]$Name, [string]$Kind, $Value) {
    $items = @(@($Value) | Where-Object { $null -ne $_ })
    if ($Kind -eq 'Binary') { $data = [byte[]]$items }
    elseif ($Kind -eq 'MultiString') { $data = [string[]]$items }
    elseif ($Kind -eq 'DWord') { $data = ConvertTo-CsDWord $Value }
    elseif ($Kind -eq 'QWord') { $data = [long]$Value }
    else { $data = [string]$Value }
    $key = Open-CsRegKey $Path -Create
    try { $key.SetValue($Name, $data, [Microsoft.Win32.RegistryValueKind]$Kind) } finally { $key.Dispose() }
}

function Remove-CsRegValue([string]$Path, [string]$Name) {
    $key = Open-CsRegKey $Path
    if (-not $key) { return }
    try { $key.DeleteValue($Name, $false) } finally { $key.Dispose() }
}

# ---------------------------------------------------------------- backup storage (hardened)
function Initialize-CsBackupDir {
    if (-not (Test-Path $script:BackupDir)) { New-Item -ItemType Directory -Path $script:BackupDir | Out-Null }
    # ProgramData lets every user create files in subfolders. Lock ours to Administrators + SYSTEM,
    # without inheritance, so a non-admin cannot plant a backup for Restore to apply.
    $acl = New-Object System.Security.AccessControl.DirectorySecurity
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($sid in $script:SidAdmins, $script:SidSystem) {
        $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule($sid, 'FullControl', 'ContainerInherit, ObjectInherit', 'None', 'Allow')))
    }
    $acl.SetOwner($script:SidAdmins)
    Set-Acl -Path $script:BackupDir -AclObject $acl
}

function Test-CsTrustedFile([string]$Path) {
    $owner = (Get-Acl -LiteralPath $Path).GetOwner([System.Security.Principal.SecurityIdentifier])
    $owner -eq $script:SidAdmins -or $owner -eq $script:SidSystem
}

function New-CsState([string[]]$Steps) {
    $file = Join-Path $script:BackupDir ("backup-{0}.json" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
    while ([System.IO.File]::Exists($file)) {   # two runs in one second: never overwrite a backup
        Start-Sleep -Milliseconds 300
        $file = Join-Path $script:BackupDir ("backup-{0}.json" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
    }
    [pscustomobject]@{
        File        = $file
        Version     = 3
        Created     = (Get-Date).ToString('s')
        Computer    = $env:COMPUTERNAME
        User        = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value   # whose HKCU values these are
        Steps       = $Steps
        Registry    = New-Object System.Collections.ArrayList
        Services    = New-Object System.Collections.ArrayList
        Tasks       = New-Object System.Collections.ArrayList
        Defender    = New-Object System.Collections.ArrayList
        NicProps    = New-Object System.Collections.ArrayList
        NicBindings = New-Object System.Collections.ArrayList
        NicPower    = New-Object System.Collections.ArrayList
        QosPolicies = New-Object System.Collections.ArrayList
        Features    = New-Object System.Collections.ArrayList
        AppxRemoved = New-Object System.Collections.ArrayList
    }
}

# Writes a new file next to the old one, flushes it to the disk and swaps the two. A power cut leaves
# either the old or the new backup, never half of one.
function Write-CsBackupFile([string]$Path, $Content) {
    $tmp = "$Path.tmp"
    $utf8 = New-Object System.Text.UTF8Encoding $true
    [byte[]]$bytes = $utf8.GetPreamble() + $utf8.GetBytes(($Content | ConvertTo-Json -Depth 6))
    $stream = [System.IO.File]::Open($tmp, [System.IO.FileMode]::Create, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
    try { $stream.Write($bytes, 0, $bytes.Length); $stream.Flush($true) } finally { $stream.Dispose() }
    $acl = Get-Acl -LiteralPath $tmp
    $acl.SetOwner($script:SidAdmins)
    Set-Acl -LiteralPath $tmp -AclObject $acl
    if (Test-Path -LiteralPath $Path) { [System.IO.File]::Replace($tmp, $Path, [NullString]::Value) }
    else { [System.IO.File]::Move($tmp, $Path) }
}

function Save-CsState($State) {
    if ($script:Preview) { return }
    Write-CsBackupFile $State.File $State
}

# ---------------------------------------------------------------- hardware detection (cached per run)
function Get-CsSteamLibraries {
    $roots = @()
    $steam = Get-CsRegValue 'HKCU:\Software\Valve\Steam' 'SteamPath'
    if (-not $steam) { $steam = Get-CsRegValue 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam' 'InstallPath' }
    if ($steam) {
        $steam = $steam -replace '/', '\'
        $roots += $steam
        $vdf = Join-Path $steam 'steamapps\libraryfolders.vdf'
        if (Test-Path -LiteralPath $vdf) {
            foreach ($m in [regex]::Matches((Get-Content -LiteralPath $vdf -Raw -Encoding UTF8), '"path"\s+"([^"]+)"')) {
                $roots += ($m.Groups[1].Value -replace '\\\\', '\')
            }
        }
    }
    $roots | Select-Object -Unique
}

function Get-CsCs2Exe {
    foreach ($lib in Get-CsSteamLibraries) {
        # Combine, not Join-Path: Join-Path throws when the drive of an old library is not connected.
        $exe = [System.IO.Path]::Combine($lib, 'steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe')
        if ([System.IO.File]::Exists($exe)) { return $exe }
    }
    $null
}

function Get-CsPhysicalAdapters {
    @(Get-NetAdapter -Physical -ErrorAction Stop | Where-Object { $_.Status -ne 'Disabled' })
}

function Test-CsWireless($Adapter) {
    $Adapter.NdisPhysicalMedium -in 1, 8, 9 -or (Test-CsMatch $Adapter.InterfaceDescription 'Wi-?Fi|Wireless|WLAN|802\.11|WWAN|Mobile Broadband')
}

function Test-CsTouch {
    if (-not ('CsFpsOs.User32' -as [type])) {
        Add-Type -Namespace CsFpsOs -Name User32 -MemberDefinition '[DllImport("user32.dll")] public static extern int GetSystemMetrics(int nIndex);'
    }
    # SM_DIGITIZER (94): integrated/external touch (0x01, 0x02) or pen (0x04, 0x08).
    ([CsFpsOs.User32]::GetSystemMetrics(94) -band 0x0F) -ne 0
}

# One slow listing of all connected devices, shared by every test that needs it.
function Get-CsDevices {
    if (-not $script:HwCache.ContainsKey('_Devices')) {
        $script:HwCache['_Devices'] = @(Get-PnpDevice -PresentOnly -ErrorAction Stop | Select-Object InstanceId, FriendlyName, Class)
    }
    $script:HwCache['_Devices']
}

# From the registry, not Get-Printer: that needs the Spooler, the very service this decides about.
function Get-CsPrinterNames {
    foreach ($key in 'HKLM:\SYSTEM\CurrentControlSet\Control\Print\Printers', 'HKCU:\Printers\Connections') {
        if (Test-Path -LiteralPath $key) { Get-ChildItem -LiteralPath $key | ForEach-Object { $_.PSChildName } }
    }
}

# Ryzen 9 X3D = two dies, V-Cache on one. The X3D2 models have it on both and need no help from Windows.
function Test-CsDualCcdX3D([string]$CpuName) { Test-CsMatch $CpuName 'Ryzen 9 \d{4}H?X3D(?!2)' }

function Get-CsCpuName { "$(Get-CsRegValue 'HKLM:\HARDWARE\DESCRIPTION\System\CentralProcessor\0' 'ProcessorNameString')".Trim() }

function Test-CsHardware([string]$Kind) {
    if ($script:HwCache.ContainsKey($Kind)) { return $script:HwCache[$Kind] }
    try {
        $r = switch ($Kind) {
            'Printer'    { @(Get-CsPrinterNames | Where-Object { -not (Test-CsMatch $_ 'PDF|XPS|OneNote|Fax') }).Count -gt 0 }
            'Bluetooth'  { @(Get-CsDevices | Where-Object { $_.Class -eq 'Bluetooth' -or $_.InstanceId -match '^(BTHENUM|BTHLE|BTHLEDEVICE)\\' }).Count -gt 0 }
            'Laptop'     { @(Get-CimInstance Win32_Battery -ErrorAction Stop).Count -gt 0 }
            'Wifi'       { (Test-CsHardware 'Laptop') -or @(Get-CsPhysicalAdapters | Where-Object { Test-CsWireless $_ }).Count -gt 0 }
            'Touch'      { Test-CsTouch }
            'XboxPad'    { @(Get-CsDevices | Where-Object { Test-CsMatch $_.FriendlyName 'Xbox' }).Count -gt 0 }
            'SmartCard'  { @(Get-CsDevices | Where-Object { $_.Class -in 'SmartCardReader', 'SmartCard' -and $_.InstanceId -notmatch '^(ROOT|SWD)\\' }).Count -gt 0 }
            'Hdd'        {
                $n = (Get-Partition -DriveLetter $env:SystemDrive[0] -ErrorAction Stop).DiskNumber
                @(Get-PhysicalDisk -ErrorAction Stop | Where-Object { $_.DeviceId -eq "$n" -and $_.MediaType -eq 'HDD' }).Count -gt 0
            }
            'Domain'     { [bool](Get-CimInstance Win32_ComputerSystem -ErrorAction Stop).PartOfDomain }
            'DualCcdX3D' { Test-CsDualCcdX3D (Get-CsCpuName) }
            default      { $true }
        }
    } catch {
        Write-Skip "Could not check '$Kind' ($(Get-CsErrorText $_)): treated as present, so nothing it needs is turned off"
        $r = $true
    }
    $script:HwCache[$Kind] = [bool]$r
    [bool]$r
}

# ---------------------------------------------------------------- options
function Test-CsOption($O, [string]$Name) { [bool]($O.ContainsKey($Name) -and $O[$Name]) }

# Desktop, Documents or Pictures inside the OneDrive folder: uninstalling OneDrive would leave the user with
# files that exist only online.
function Test-CsOneDriveBackup {
    if (-not $env:OneDrive) { return $false }
    foreach ($folder in 'Desktop', 'MyDocuments', 'MyPictures') {
        $path = [Environment]::GetFolderPath($folder)
        if ($path -and $path.StartsWith($env:OneDrive, [StringComparison]::OrdinalIgnoreCase)) { return $true }
    }
    $false
}

# When another account is signed in, its folders cannot be checked from here, so OneDrive stays.
function Test-CsKeepOneDrive($O) { -not (Test-CsOption $O 'Extended') -or (Test-CsOption $O 'KeepOneDrive') -or (Test-CsOneDriveBackup) -or [bool](Get-CsUserMismatch) }

# ---------------------------------------------------------------- changes: what a step wants to do
# List   the backup list the old value belongs to
# Entry  what goes into that list: enough to put the old value back
# New    the value to write, for the lists that need one
function New-CsChange([string]$List, $Entry, [string]$Text, $New, [switch]$Quiet) {
    [pscustomobject]@{ List = $List; Entry = $Entry; Text = $Text; New = $New; Quiet = [bool]$Quiet }
}

# Returns nothing when the value is already right.
function New-CsRegChange([string]$Path, [string]$Name, [string]$Kind, $Value, [string]$Text, [switch]$Quiet) {
    $old = Get-CsRegState $Path $Name
    if (Test-CsRegSame $old $Kind $Value) { return }
    if ($old.Existed -and $script:RegKinds -notcontains $old.Kind) { Write-Skip "$Name has an unusual type ($($old.Kind)) that could not be put back: left alone"; return }
    $entry = [pscustomobject]@{ Path = $Path; Name = $Name; Existed = $old.Existed; Kind = $old.Kind; Value = $old.Value }
    New-CsChange 'Registry' $entry $Text @{ Kind = $Kind; Value = $Value } -Quiet:$Quiet
}

function New-CsServiceChange([string]$Name, [switch]$UserTemplate) {
    $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$Name"
    $start = Get-CsRegValue $key 'Start'
    if ($null -eq $start) { return }   # not installed
    $flags = Get-CsRegValue $key 'UserServiceFlags'
    if ($start -eq 4 -and (-not $UserTemplate -or $flags -eq 0)) { return }
    $entry = [pscustomobject]@{ Name = $Name; Start = $start; UserTemplate = [bool]$UserTemplate; UserServiceFlags = $flags }
    New-CsChange 'Services' $entry "disable service $Name" $null -Quiet
}

# A few service keys (DPS, TrkWks, WdiServiceHost, WdiSystemHost) are read-only even for administrators.
# The service manager may still accept the change.
function Set-CsServiceStartValue([string]$Name, [int]$Start) {
    $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$Name"
    try { Write-CsRegValue $key 'Start' 'DWord' $Start }
    catch {
        $mode = @{ 2 = 'auto'; 3 = 'demand'; 4 = 'disabled' }[$Start]
        if (-not $mode) { throw }
        & sc.exe config $Name start= $mode | Out-Null
        if ((Get-CsRegValue $key 'Start') -ne $Start) { throw }
    }
}

# Makes one change. Either all of it happens or it throws and the PC is as before.
function Invoke-CsChange($Change) {
    $e = $Change.Entry
    switch ($Change.List) {
        'Registry'    { Write-CsRegValue $e.Path $e.Name $Change.New.Kind $Change.New.Value }
        'Services'    {
            Set-CsServiceStartValue $e.Name 4
            if ($e.UserTemplate) {
                try { Write-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Services\$($e.Name)" 'UserServiceFlags' 'DWord' 0 }
                catch { Set-CsServiceStartValue $e.Name ([int]$e.Start); throw }
            }
        }
        'Tasks'       { Disable-ScheduledTask -TaskPath $e.Path -TaskName $e.Name -ErrorAction Stop }
        'Defender'    { Add-MpPreference -ExclusionPath $e.Value -ErrorAction Stop }
        'NicProps'    { Set-NetAdapterAdvancedProperty -Name $e.Adapter -RegistryKeyword $e.Keyword -RegistryValue $Change.New -NoRestart -ErrorAction Stop }
        'NicPower'    { Set-NetAdapterPowerManagement -Name $e.Adapter -AllowComputerToTurnOffDevice Disabled -NoRestart -ErrorAction Stop }
        'NicBindings' { Disable-NetAdapterBinding -Name $e.Adapter -ComponentID $e.ComponentID -ErrorAction Stop }
        'QosPolicies' { New-NetQosPolicy -Name $e -AppPathNameMatchCondition 'cs2.exe' -IPProtocolMatchCondition Both -DSCPAction $Change.New -NetworkProfile All -ErrorAction Stop }
        'Features'    { Disable-WindowsOptionalFeature -Online -FeatureName $e -NoRestart -ErrorAction Stop }
        default       { throw "Unknown change type: $($Change.List)" }
    }
}

# Runs one step: list the changes, save the old values, then change. Returns @{ Done; Failed }.
function Invoke-CsStep([string]$Step, $State, $P, $O) {
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    $changes = @(& "Step-$Step" $P $O)
    $readTime = $clock.Elapsed.TotalSeconds
    $done = 0; $failed = 0
    if ($script:Preview) {
        foreach ($c in $changes) { Write-Ok $c.Text }
        $done = $changes.Count
        Write-Host "  $done change(s) planned" -ForegroundColor White
    } else {
        if ($changes.Count) {
            foreach ($c in $changes) { [void]$State.($c.List).Add($c.Entry) }
            Save-CsState $State   # on the disk before the first change
        }
        foreach ($c in $changes) {
            try {
                Invoke-CsChange $c | Out-Null
                $done++
                if (-not $c.Quiet) { Write-Ok $c.Text }
            } catch {
                $failed++
                $State.($c.List).Remove($c.Entry)   # not changed, so nothing to undo
                Write-Bad "failed: $($c.Text) ($(Get-CsErrorText $_))"
            }
        }
        if ($failed) {
            if (@($script:BackupLists | Where-Object { $State.$_.Count }).Count) { Save-CsState $State }
            else { Remove-Item -LiteralPath $State.File -Force }   # nothing at all was changed in this run
        }
        Write-Ok "$done change(s) made$(if ($failed) { ", $failed failed" })"
    }
    Write-CsDuration $Step $clock.Elapsed.TotalSeconds $readTime
    @{ Done = $done; Failed = $failed }
}

function Write-CsDuration([string]$What, [double]$Total, [double]$Read) {
    $detail = if ($Read) { ' (reading {0:N1} s)' -f $Read } else { '' }
    Write-Host ("  time: {0} {1:N1} s{2}" -f $What, $Total, $detail) -ForegroundColor DarkGray
}

# ---------------------------------------------------------------- steps: read-only, each returns its changes
function Step-Services($P, $O) {
    Write-Step 'Services'
    $svc = @($P.Services); $user = @($P.UserServices); $groups = @($P.Groups)
    if (Test-CsOption $O 'Extended') { $svc += $P.Extended.Services; $user += $P.Extended.UserServices; $groups += $P.Extended.Groups }
    foreach ($g in $groups) {
        if ((Test-CsOption $O "Keep$($g.Detect)") -or (Test-CsHardware $g.Detect)) { Write-Skip "$($g.Name): needed on this PC, kept"; continue }
        $svc += $g.Services; $user += $g.UserServices
        Write-Host "  [*] $($g.Name): not needed on this PC" -ForegroundColor White
    }
    $changes = @(
        foreach ($s in $svc)  { if ($P.Protected -notcontains $s) { New-CsServiceChange $s } }
        foreach ($s in $user) { if ($P.Protected -notcontains $s) { New-CsServiceChange $s -UserTemplate } }
    )
    $running = @(Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'Running' } | ForEach-Object { $_.Name })
    $active = 0
    foreach ($c in $changes) {
        $n = $c.Entry.Name
        if ($running -contains $n -or @($running -like "${n}_*").Count) { $active++ }
    }
    Write-Host "  $($changes.Count) services to disable. $active of them are running now; the others only start on demand. Active after a reboot." -ForegroundColor White
    $changes
}

# True when active hours may be set: nobody has chosen any yet.
function Test-CsActiveHoursFree($P) {
    foreach ($r in $P.ActiveHours) {
        $cur = Get-CsRegValue $r.Path $r.Name
        if ($null -ne $cur -and $cur -ne $r.Value) { Write-Skip 'Active hours: already set by a policy, kept'; return $false }
    }
    # Where Settings keeps your own choice (8 to 17 is what Windows starts with). Only read, never written.
    $ux = 'HKLM:\SOFTWARE\Microsoft\WindowsUpdate\UX\Settings'
    $from = Get-CsRegValue $ux 'ActiveHoursStart'; $to = Get-CsRegValue $ux 'ActiveHoursEnd'
    if ($null -ne $from -and $null -ne $to -and -not ($from -eq 8 -and $to -eq 17)) {
        Write-Skip "Active hours: your own choice ($from to $to) is kept"
        return $false
    }
    $true
}

function Step-Tweaks($P, $O) {
    Write-Step 'System tweaks: telemetry, suggestions, Search box, Widgets, Game Bar recording, mouse, active hours, looks'
    $values = @($P.Registry)
    if (Test-CsOption $O 'Extended') { $values += $P.Extended.Registry }
    if (Test-CsActiveHoursFree $P) { $values += $P.ActiveHours }
    $keepOneDrive = Test-CsKeepOneDrive $O
    foreach ($r in $values) {
        if ($r.ContainsKey('KeepOnX3D') -and (Test-CsHardware 'DualCcdX3D')) { Write-Skip "$($r.Name): not changed on a dual-CCD X3D CPU"; continue }
        if ($keepOneDrive -and $r.Path -like '*\Windows\OneDrive') { Write-Skip 'OneDrive sync: kept'; continue }
        if ($r.ContainsKey('OnlyIf')) {
            $cur = Get-CsRegValue $r.Path $r.Name
            if ($null -ne $cur -and $r.OnlyIf -notcontains $cur) { Write-Skip "$($r.Path)\$($r.Name) = ${cur}: your own setting, kept"; continue }
        }
        New-CsRegChange $r.Path $r.Name $r.Kind $r.Value "$($r.Path)\$($r.Name) = $($r.Value)" -Quiet
    }
    # DISM throws without admin rights (preview) and on editions without Recall.
    $feat = try { Get-WindowsOptionalFeature -Online -FeatureName 'Recall' -ErrorAction Stop } catch { $null }
    if ($feat -and $feat.State -eq 'Enabled') { New-CsChange 'Features' 'Recall' 'Recall off' $null }
}

# $Names are full task paths, $Patterns match task names in the root folder.
function Get-CsTaskTargets([string[]]$Names, [string[]]$Patterns) {
    $all = @(Get-ScheduledTask -ErrorAction SilentlyContinue)
    if (-not $all.Count) { throw 'Windows returned no scheduled tasks' }
    foreach ($t in $all) {
        $tn = $t.TaskName
        if ($Names -contains "$($t.TaskPath)$tn" -or ($t.TaskPath -eq '\' -and @($Patterns | Where-Object { $_ -and $tn -like $_ }).Count)) { $t }
    }
}

function Get-CsRunKeys {
    @(
        @{ Run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'; Approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run' }
        @{ Run = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run'; Approved = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run' }
        @{ Run = 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run'; Approved = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32' }
    )
}

function Get-CsStartupFolders {
    @(
        @{ Folder = [Environment]::GetFolderPath('Startup'); Approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder' }
        @{ Folder = [Environment]::GetFolderPath('CommonStartup'); Approved = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder' }
    )
}

# Everything that starts at sign-in from the Run keys and the Startup folders, and the value that switches it
# on and off (the same one Task Manager uses: an odd first byte means off).
function Get-CsStartupEntries {
    $found = @(
        foreach ($r in Get-CsRunKeys) {
            if (-not (Test-Path -LiteralPath $r.Run)) { continue }
            $key = Get-Item -LiteralPath $r.Run
            foreach ($name in $key.GetValueNames()) {
                if ($name) { @{ Name = $name; Target = "$($key.GetValue($name))"; Approved = $r.Approved } }
            }
        }
        foreach ($f in Get-CsStartupFolders) {
            if (-not $f.Folder -or -not (Test-Path -LiteralPath $f.Folder)) { continue }
            foreach ($file in @(Get-ChildItem -LiteralPath $f.Folder -File | Where-Object { $_.Name -ne 'desktop.ini' })) {
                @{ Name = $file.Name; Target = Get-CsShortcutTarget $file.FullName; Approved = $f.Approved }
            }
        }
    )
    foreach ($e in $found) {
        $flag = @(Get-CsRegValue $e.Approved $e.Name)
        $off = $flag.Count -gt 0 -and $flag[0] -is [byte] -and ($flag[0] -band 1) -eq 1
        [pscustomobject]@{ Name = $e.Name; Target = $e.Target; Approved = $e.Approved; Off = $off }
    }
}

function Get-CsShortcutTarget([string]$Path) {
    if ($Path -notlike '*.lnk') { return '' }
    try { "$((New-Object -ComObject WScript.Shell).CreateShortcut($Path).TargetPath)" }
    catch { Write-Verbose "Shortcut $Path : $($_.Exception.Message)"; '' }
}

function Step-Tasks($P, $O) {
    $keepOneDrive = Test-CsKeepOneDrive $O
    Write-Step 'Scheduled tasks'
    $names = @($P.Tasks); $patterns = @($P.TaskPatterns)
    if (Test-CsOption $O 'Extended') { $names += $P.Extended.Tasks; $patterns += $P.Extended.TaskPatterns }
    if ($keepOneDrive) { $patterns = @($patterns | Where-Object { $_ -notlike 'OneDrive*' }) }
    foreach ($t in Get-CsTaskTargets $names $patterns) {
        if ($t.State -eq 'Disabled') { continue }
        New-CsChange 'Tasks' ([pscustomobject]@{ Path = $t.TaskPath; Name = $t.TaskName }) "disable task $($t.TaskPath)$($t.TaskName)" $null
    }

    Write-Step 'Startup apps (kept: game, voice, drivers, peripherals, security/VPN, OEM tools)'
    $keep = '\b(?:' + $P.StartupKeep + $(if ($keepOneDrive) { '|onedrive' }) + ')'   # word start only: "rog" must not match "Program Files"
    $mine = @(if (Test-CsOption $O 'KeepStartup') { $O['KeepStartup'] -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ } })
    $off = [byte[]](3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
    foreach ($e in Get-CsStartupEntries) {
        if ($e.Off) { continue }
        $text = "$($e.Name) $($e.Target)"
        if ((Test-CsMatch $text $keep) -or @($mine | Where-Object { Test-CsMatch $text ([regex]::Escape($_)) }).Count) { Write-Skip "kept: $($e.Name)"; continue }
        New-CsRegChange $e.Approved $e.Name 'Binary' $off "startup off: $($e.Name)"
    }
}

function Step-Network($P, $O) {
    Write-Step 'Network adapters'
    $extended = Test-CsOption $O 'Extended'
    $want = @{}
    foreach ($kw in $P.NicProperties.Keys) { $want[$kw] = [string]$P.NicProperties[$kw] }
    if ($extended) { foreach ($kw in $P.Extended.NicProperties.Keys) { $want[$kw] = [string]$P.Extended.NicProperties[$kw] } }

    $adapters = @(Get-CsPhysicalAdapters)
    if (-not $adapters.Count) { Write-Skip 'No physical network adapter found' }
    foreach ($a in $adapters) {
        $kind = if (Test-CsWireless $a) { 'wireless' } else { 'wired' }
        Write-Host "  $($a.Name) - $($a.InterfaceDescription) ($kind)" -ForegroundColor White
        $id = "$($a.InterfaceGuid)"

        # Advanced properties by keyword: only when present and the value is accepted.
        foreach ($prop in @(Get-NetAdapterAdvancedProperty -Name $a.Name -ErrorAction SilentlyContinue)) {
            $kw = "$($prop.RegistryKeyword)"
            if (-not $want.ContainsKey($kw)) { continue }
            $cur = "$(@($prop.RegistryValue)[0])"
            if ($cur -eq $want[$kw] -or $cur -notmatch '^-?\d{1,6}$') { continue }
            $valid = @($prop.ValidRegistryValues | Where-Object { $null -ne $_ })
            if ($valid.Count -and $valid -notcontains $want[$kw]) { continue }
            New-CsChange 'NicProps' ([pscustomobject]@{ Adapter = $a.Name; Guid = $id; Keyword = $kw; Value = $cur }) "$($prop.DisplayName): $($prop.DisplayValue) -> $($want[$kw])" $want[$kw]
        }

        # Windows may switch the adapter off to save power.
        $pm = try { Get-NetAdapterPowerManagement -Name $a.Name -ErrorAction Stop } catch { $null }   # not available on every adapter
        if ($pm -and "$($pm.AllowComputerToTurnOffDevice)" -eq 'Enabled') {
            New-CsChange 'NicPower' ([pscustomobject]@{ Adapter = $a.Name; Guid = $id; Value = 'Enabled' }) 'Allow the computer to turn off this device: off' $null
        }

        foreach ($b in @(Get-NetAdapterBinding -Name $a.Name -ErrorAction SilentlyContinue)) {
            if ($b.Enabled -and $P.NicBindings -contains $b.ComponentID) {
                New-CsChange 'NicBindings' ([pscustomobject]@{ Adapter = $a.Name; Guid = $id; ComponentID = $b.ComponentID }) "binding off: $($b.DisplayName)" $null
            }
        }

        # NetBIOS over TCP/IP: legacy LAN name broadcasts. Kept on domain PCs.
        $nbt = "HKLM:\SYSTEM\CurrentControlSet\Services\NetBT\Parameters\Interfaces\Tcpip_$id"
        if ((Test-Path -LiteralPath $nbt) -and -not (Test-CsHardware 'Domain')) { New-CsRegChange $nbt 'NetbiosOptions' 'DWord' 2 'NetBIOS over TCP/IP: off' }
    }

    if ($extended) {
        # Non-domain PCs ignore QoS policies unless "Do not use NLA" is set.
        New-CsRegChange 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\QoS' 'Do not use NLA' 'String' '1' 'QoS policies apply on every network'
        if (-not (Get-NetQosPolicy -Name $script:QosName -ErrorAction SilentlyContinue)) {
            New-CsChange 'QosPolicies' $script:QosName "QoS: cs2.exe traffic marked DSCP $($P.QosDscp)" $P.QosDscp
        }
    }
    Write-Host '  Adapter changes apply after a reboot (or after you disable/enable the adapter).' -ForegroundColor DarkGray
}

# AppCompatFlags\Layers is a list of flags: "~ RUNASADMIN DISABLEDXMAXIMIZEDWINDOWEDMODE". Adds one, keeps the rest.
function Merge-CsLayer([string]$Current, [string]$Flag) {
    $text = $Current.Trim()
    if (-not $text) { return "~ $Flag" }
    if (($text -split '\s+') -contains $Flag) { return $Current }
    "$text $Flag"
}

# UserGpuPreferences is a list of settings: "SwapEffectUpgradeEnable=1;GpuPreference=0;". Sets one, keeps the rest.
function Merge-CsGpuSetting([string]$Current, [string]$Name, [string]$Value) {
    $parts = @($Current -split ';' | ForEach-Object { $_.Trim() } | Where-Object { $_ -and $_ -notlike "$Name=*" }) + "$Name=$Value"
    ($parts -join ';') + ';'
}

function Step-CS2($P, $O) {
    Write-Step 'CS2 executable'
    $cs2 = Get-CsCs2Exe
    if ($cs2) {
        $gpu = Merge-CsGpuSetting "$(Get-CsRegValue $script:GpuPrefKey $cs2)" 'GpuPreference' '2'
        New-CsRegChange $script:GpuPrefKey $cs2 'String' $gpu "high-performance GPU (matters only on a PC with two GPUs): $cs2"
        if (Test-CsOption $O 'Extended') {
            $layers = Merge-CsLayer "$(Get-CsRegValue $script:LayersKey $cs2)" 'DISABLEDXMAXIMIZEDWINDOWEDMODE'
            New-CsRegChange $script:LayersKey $cs2 'String' $layers "fullscreen optimizations off (no measured gain in CS2): $cs2"
        }
    } else { Write-Skip 'cs2.exe not found (install CS2 and run this step again)' }

    # Opt-in only: an exclusion on a user-writable folder (Steam libraries are) is a place where
    # malware can hide from Defender. The gain is limited to load times.
    if (-not (Test-CsOption $O 'DefenderExclusion')) {
        Write-Skip 'Defender exclusion: off by default (use -DefenderExclusion, see README "Security")'
        return
    }
    Write-Step 'Defender exclusions (Defender stays on)'
    try { $pref = Get-MpPreference -ErrorAction Stop }
    catch { Write-Skip "Defender not available (another antivirus?): $(Get-CsErrorText $_)"; return }
    foreach ($lib in Get-CsSteamLibraries) {
        $x = [System.IO.Path]::Combine($lib, 'steamapps\common\Counter-Strike Global Offensive')
        if (-not [System.IO.Directory]::Exists($x) -or @($pref.ExclusionPath) -contains $x) { continue }
        New-CsChange 'Defender' ([pscustomobject]@{ Type = 'Path'; Value = $x }) "exclude $x" $null
    }
}

# ---------------------------------------------------------------- apps: the one step that cannot be undone
# Starts a program and waits at most two minutes for it.
function Start-CsAndWait([string]$File, [string]$Arguments) {
    $proc = Start-Process -FilePath $File -ArgumentList $Arguments -PassThru -WindowStyle Hidden -ErrorAction Stop
    if (-not $proc.WaitForExit(120000)) { Write-Bad "$(Split-Path $File -Leaf) is still busy after 2 minutes: going on without it" }
}

function Uninstall-CsOneDrive {
    $exe = @("$env:LOCALAPPDATA\Microsoft\OneDrive\OneDrive.exe", "$env:ProgramFiles\Microsoft OneDrive\OneDrive.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
    $running = @(Get-Process OneDrive -ErrorAction SilentlyContinue)
    if (-not $exe -and -not $running.Count) { Write-Skip 'not installed'; return }
    if ($script:Preview) { Write-Ok 'uninstall OneDrive'; return }
    # /shutdown finishes what it is writing, unlike killing it. Never start the copy in LOCALAPPDATA:
    # every program of the user can replace that file, and this process has administrator rights.
    $machineWide = "$env:ProgramFiles\Microsoft OneDrive\OneDrive.exe"
    if ($running.Count -and (Test-Path -LiteralPath $machineWide)) {
        Start-CsAndWait $machineWide '/shutdown'
        Start-Sleep -Seconds 3
    }
    Get-Process OneDrive -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    # From the installed package, not from PATH: that leads to a folder the user can write to.
    $package = Get-AppxPackage Microsoft.DesktopAppInstaller -ErrorAction SilentlyContinue | Select-Object -Last 1
    $winget = if ($package) { Join-Path $package.InstallLocation 'winget.exe' }
    if ($winget -and (Test-Path -LiteralPath $winget)) { Start-CsAndWait $winget 'uninstall --id Microsoft.OneDrive -e --silent --disable-interactivity --accept-source-agreements' }
    $setup = @("$env:SystemRoot\System32\OneDriveSetup.exe", "$env:SystemRoot\SysWOW64\OneDriveSetup.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
    if ($setup) { Start-CsAndWait $setup '/uninstall' }
    if ($exe -and (Test-Path $exe)) { throw 'OneDrive is still installed: remove it in Settings > Apps' }
    Write-Ok 'OneDrive uninstalled'
}

function Get-CsAppTargets($P, $O) {
    $P.Appx
    if (-not (Test-CsOption $O 'Extended')) { return }
    $P.Extended.Appx
    if (Test-CsHardware 'DualCcdX3D') { Write-Skip 'Xbox Game Bar: kept. Windows uses it on this CPU to run games on the V-Cache cores' }
    else { $P.Extended.AppxGameBar }
}

function Invoke-CsApps($State, $P, $O) {
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    $result = @{ Done = 0; Failed = 0 }
    if (Test-CsOption $O 'Extended') {
        Write-Step 'OneDrive (files that are already on this PC stay in the OneDrive folder)'
        if (Test-CsKeepOneDrive $O) {
            Write-Skip $(if (Test-CsOneDriveBackup) { 'kept: your Desktop, Documents or Pictures are inside it. Stop the backup in the OneDrive settings first' } else { 'kept' })
        } else {
            try { Uninstall-CsOneDrive } catch { $result.Failed++; Write-Bad "OneDrive: $(Get-CsErrorText $_)" }
        }
    }

    Write-Step 'Built-in apps (not restorable; reinstall from Microsoft Store)'
    # Both cmdlets throw terminating errors without admin rights (preview): fall back to the current user.
    $installed = try { @(Get-AppxPackage -AllUsers -ErrorAction Stop) } catch { @(Get-AppxPackage -ErrorAction SilentlyContinue) }
    $prov = try { @(Get-AppxProvisionedPackage -Online -ErrorAction Stop) } catch { @() }
    foreach ($name in @(Get-CsAppTargets $P $O)) {
        if (@($P.AppxKeep | Where-Object { $name -like $_ }).Count) { continue }
        $pkgs = @($installed | Where-Object { $_.Name -eq $name }); $pps = @($prov | Where-Object { $_.DisplayName -eq $name })
        if (-not ($pkgs.Count + $pps.Count)) { continue }
        if ($script:Preview) { Write-Ok "remove $name"; $result.Done++; continue }
        $hit = $false
        foreach ($pkg in $pkgs) {
            try { Remove-AppxPackage -Package $pkg.PackageFullName -AllUsers -ErrorAction Stop; $hit = $true }
            catch {
                try { Remove-AppxPackage -Package $pkg.PackageFullName -ErrorAction Stop; $hit = $true }
                catch { $result.Failed++; Write-Bad "$name : $(Get-CsErrorText $_)" }
            }
        }
        foreach ($pp in $pps) {
            try { Remove-AppxProvisionedPackage -Online -PackageName $pp.PackageName -ErrorAction Stop | Out-Null; $hit = $true }
            catch { $result.Failed++; Write-Bad "$name (copy for new users): $(Get-CsErrorText $_)" }
        }
        if ($hit) { [void]$State.AppxRemoved.Add($name); $result.Done++; Write-Ok "removed $name" }
    }
    if ($State.AppxRemoved.Count) { Save-CsState $State }
    Write-CsDuration 'Apps' $clock.Elapsed.TotalSeconds 0
    $result
}

# ---------------------------------------------------------------- run
# One restore point per session of use: the one made before the first step is the one worth going back to.
function New-CsRestorePoint([string]$Text) {
    Write-Step 'Restore point'
    $key = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\SystemRestore'
    try {
        $recent = @(Get-ComputerRestorePoint -ErrorAction SilentlyContinue | Where-Object {
                $_.Description -like 'CS-FPS-OS*' -and [System.Management.ManagementDateTimeConverter]::ToDateTime($_.CreationTime) -gt (Get-Date).AddMinutes(-60) })
        if ($recent.Count) { Write-Skip 'CS-FPS-OS made one less than an hour ago: that one is kept, no second one'; return }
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

function Invoke-CsRun {
    <#
      Runs one or more steps with a single backup file, restore point and log.
      Steps: Services, Tweaks, Tasks, Network, CS2, Gpu, Apps (Apps always runs last: it cannot be undone).
      Options: Extended, KeepPrinter, KeepBluetooth, KeepWifi, KeepOneDrive, KeepStartup, DefenderExclusion, Hags.
      -Preview: read-only; prints what would change and writes nothing.
      Returns one object: Changed, Failed (single changes), FailedSteps, Backup.
    #>
    [CmdletBinding()]
    param(
        [Parameter(Mandatory)][ValidateSet('Services', 'Tweaks', 'Tasks', 'Network', 'CS2', 'Gpu', 'Apps')][string[]]$Steps,
        [hashtable]$Options = @{},
        [switch]$Preview
    )
    $script:Preview = [bool]$Preview
    $script:HwCache = @{}
    $result = [pscustomobject]@{ Changed = 0; Failed = 0; FailedSteps = @(); Backup = $null }
    $log = $null
    try {
        if (-not $Preview -and -not (Test-CsAdmin)) { throw 'Administrator rights are required (Preview works without them).' }
        $p = Get-CsProfile
        $ordered = @($script:AllSteps | Where-Object { $Steps -contains $_ })
        if ($Preview) { Write-Host "`n  PREVIEW: nothing will be changed." -ForegroundColor Magenta }
        Write-Host "  Set: $(if (Test-CsOption $Options 'Extended') { 'Default + Extended' } else { 'Default' })" -ForegroundColor White

        $other = Get-CsUserMismatch
        if ($other) {
            Write-Bad "Signed-in user is $other, but this runs as $([Environment]::UserDomainName)\$([Environment]::UserName)."
            Write-Bad 'Per-user settings (mouse, Game Bar, startup apps, CS2) go to the admin account. Run it from the gaming account.'
        }

        if (-not $Preview) {
            Initialize-CsBackupDir
            $log = Join-Path $script:BackupDir ("log-{0}.txt" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
            Start-Transcript -Path $log -Force | Out-Null
            New-CsRestorePoint "CS-FPS-OS: $($ordered -join ', ')"
        }
        $state = New-CsState $ordered
        foreach ($s in $ordered) {
            try {
                $r = if ($s -eq 'Apps') { Invoke-CsApps $state $p $Options } else { Invoke-CsStep $s $state $p $Options }
                $result.Changed += $r.Done; $result.Failed += $r.Failed
            } catch {
                $result.FailedSteps += $s
                Write-Bad "Step $s stopped: $(Get-CsErrorText $_). What it had changed is in the backup. Going on with the next step."
            }
        }
        if (-not $Preview -and (Test-Path -LiteralPath $state.File)) { $result.Backup = $state.File }

        Write-Step 'Done'
        if ($result.Failed -or $result.FailedSteps.Count) {
            Write-Bad "$($result.Failed) change(s) failed$(if ($result.FailedSteps.Count) { ", steps that stopped early: $($result.FailedSteps -join ', ')" }). See the [!] lines above."
        }
        if ($Preview) { Write-Host "  Preview finished: $($result.Changed) change(s) planned. Run the same step without Preview to apply it." -ForegroundColor Magenta }
        else {
            Write-Host "  Backup: $(if ($result.Backup) { $result.Backup } else { 'none, nothing had to be changed' })"
            Write-Host "  Log:    $log"
            Show-CsRetiredHint $p
            Write-Host '  Reboot, then run Audit to see the process count and FACEIT readiness.' -ForegroundColor Green
        }
    } finally {
        if ($log) { Stop-Transcript | Out-Null }
        $script:Preview = $false
    }
    $result
}

# ---------------------------------------------------------------- restore (validated)
# Everything this version or an older one could have written. Being next to an allowed value is not enough.
function Get-CsRestoreAllowList($P) {
    $x = $P.Extended; $old = $P.Retired
    @{
        Values        = @(@($P.Registry) + $P.ActiveHours + $x.Registry + $P.Gpu.Settings | ForEach-Object { "$($_.Path)|$($_.Name)" }) + $old.Registry +
                        'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\QoS|Do not use NLA'
        StartupKeys   = @(Get-CsRunKeys | ForEach-Object { $_.Approved }) + @(Get-CsStartupFolders | ForEach-Object { $_.Approved })
        Cs2Keys       = @($script:LayersKey, $script:GpuPrefKey)
        NetBios       = $true
        Services      = @($P.Services) + $P.UserServices + $x.Services + $x.UserServices + $old.Services +
                        @(@($P.Groups) + $x.Groups | ForEach-Object { $_.Services; $_.UserServices })
        Tasks         = @($P.Tasks) + $x.Tasks + $old.Tasks
        TaskPatterns  = @($P.TaskPatterns) + $x.TaskPatterns + $old.TaskPatterns
        NicProperties = @($P.NicProperties.Keys) + @($x.NicProperties.Keys) + $old.NicProperties
        Lists         = $script:BackupLists
    }
}

# Only what older versions changed and this one no longer does.
function Get-CsRetiredAllowList($P) {
    @{
        Values = @($P.Retired.Registry); StartupKeys = @(); Cs2Keys = @(); NetBios = $false
        Services = @($P.Retired.Services); Tasks = @($P.Retired.Tasks); TaskPatterns = @($P.Retired.TaskPatterns)
        NicProperties = @($P.Retired.NicProperties); Lists = @('Registry', 'Services', 'Tasks', 'NicProps')
    }
}

function Test-CsRestoreRegistry($Entry, $Allow) {
    $nbt = '^HKLM:\\SYSTEM\\CurrentControlSet\\Services\\NetBT\\Parameters\\Interfaces\\Tcpip_\{[0-9A-Fa-f-]{36}\}$'
    ($Allow.Values -contains "$($Entry.Path)|$($Entry.Name)" -or $Allow.StartupKeys -contains $Entry.Path -or
        ($Allow.Cs2Keys -contains $Entry.Path -and $Entry.Name -like '*\cs2.exe') -or
        ($Allow.NetBios -and $Entry.Path -match $nbt -and $Entry.Name -eq 'NetbiosOptions')) -and
        (-not $Entry.Existed -or $script:RegKinds -contains $Entry.Kind)
}

function Test-CsRestoreEntry([string]$List, $Entry, $Allow, $P) {
    if ($Allow.Lists -notcontains $List) { return $false }
    try {
        switch ($List) {
            'Registry'    { return [bool](Test-CsRestoreRegistry $Entry $Allow) }
            'Services'    { return $Allow.Services -contains $Entry.Name -and ($null -eq $Entry.Start -or [int]$Entry.Start -in 0..4) }
            'Tasks'       {
                if ($Allow.Tasks -contains "$($Entry.Path)$($Entry.Name)") { return $true }
                return $Entry.Path -eq '\' -and @($Allow.TaskPatterns | Where-Object { $_ -and $Entry.Name -like $_ }).Count -gt 0
            }
            # Removing an exclusion only ever makes Defender stricter, so no allow-list is needed.
            'Defender'    { return $Entry.Type -in 'Path', 'Process' }
            'NicProps'    { return $Allow.NicProperties -contains $Entry.Keyword -and "$($Entry.Value)" -match '^-?\d{1,6}$' }
            'NicPower'    { return $true }
            'NicBindings' { return $P.NicBindings -contains $Entry.ComponentID }
            'QosPolicies' { return $Entry -eq $script:QosName }
            'Features'    { return $Entry -eq 'Recall' }
        }
    } catch { Write-Verbose "Unreadable entry in ${List}: $($_.Exception.Message)" }
    $false
}

function Get-CsEntryText([string]$List, $Entry) {
    switch ($List) {
        'Registry'    { return "$($Entry.Path)\$($Entry.Name)" }
        'Services'    { return "service $($Entry.Name)" }
        'Tasks'       { return "task $($Entry.Path)$($Entry.Name)" }
        'NicProps'    { return "$($Entry.Adapter): $($Entry.Keyword)" }
        'NicPower'    { return "$($Entry.Adapter): power saving" }
        'NicBindings' { return "$($Entry.Adapter): $($Entry.ComponentID)" }
        'Defender'    { return "Defender exclusion $($Entry.Value)" }
    }
    "$List $Entry"
}

# The adapter an entry belongs to, by GUID: another adapter may have the same name by now.
function Get-CsEntryAdapter($Entry) {
    if (-not $script:HwCache.ContainsKey('_Adapters')) { $script:HwCache['_Adapters'] = @(Get-NetAdapter -ErrorAction SilentlyContinue) }
    $guid = if ($Entry.PSObject.Properties['Guid']) { "$($Entry.Guid)" } else { '' }
    $script:HwCache['_Adapters'] | Where-Object { if ($guid) { "$($_.InterfaceGuid)" -eq $guid } else { $_.Name -eq $Entry.Adapter } } | Select-Object -First 1
}

# Nothing when it does not exist. Any other error is passed on, so that it is not mistaken for "gone".
function Get-CsIfExists([scriptblock]$Get) {
    try { & $Get } catch { if ($_.CategoryInfo.Category -ne 'ObjectNotFound') { throw } }
}

# Puts one entry back. Returns Done, Gone (it no longer exists on this PC, nothing to restore) or
# Waiting (its adapter is not connected, or Defender is not answering). Throws when it could not be done.
function Restore-CsEntry([string]$List, $Entry) {
    if ($List -like 'Nic*') {
        $adapter = Get-CsEntryAdapter $Entry
        if (-not $adapter) { return 'Waiting' }
    }
    switch ($List) {
        'Registry' {
            $now = Get-CsRegState $Entry.Path $Entry.Name
            if (-not $Entry.Existed) {
                if ($now.Existed) { Remove-CsRegValue $Entry.Path $Entry.Name }
            } elseif (-not (Test-CsRegSame $now $Entry.Kind $Entry.Value)) {
                Write-CsRegValue $Entry.Path $Entry.Name $Entry.Kind $Entry.Value
            }
        }
        'Services' {
            $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($Entry.Name)"
            if (-not (Test-Path -LiteralPath $key)) { return 'Gone' }
            if ($null -ne $Entry.Start -and (Get-CsRegValue $key 'Start') -ne [int]$Entry.Start) { Set-CsServiceStartValue $Entry.Name ([int]$Entry.Start) }
            if ($Entry.UserTemplate) {
                if ($null -eq $Entry.UserServiceFlags) { Remove-CsRegValue $key 'UserServiceFlags' }
                elseif ((Get-CsRegValue $key 'UserServiceFlags') -ne [int]$Entry.UserServiceFlags) { Write-CsRegValue $key 'UserServiceFlags' 'DWord' ([int]$Entry.UserServiceFlags) }
            }
        }
        'Tasks' {
            $task = Get-CsIfExists { Get-ScheduledTask -TaskPath $Entry.Path -TaskName $Entry.Name -ErrorAction Stop }
            if (-not $task) { return 'Gone' }
            if ($task.State -eq 'Disabled') { Enable-ScheduledTask -TaskPath $Entry.Path -TaskName $Entry.Name -ErrorAction Stop | Out-Null }
        }
        'Defender' {
            try { [void](Get-MpPreference -ErrorAction Stop) } catch { return 'Waiting' }
            if ($Entry.Type -eq 'Path') { Remove-MpPreference -ExclusionPath $Entry.Value -ErrorAction Stop }
            else { Remove-MpPreference -ExclusionProcess $Entry.Value -ErrorAction Stop }
        }
        'NicProps' {
            $prop = Get-CsIfExists { Get-NetAdapterAdvancedProperty -Name $adapter.Name -RegistryKeyword $Entry.Keyword -ErrorAction Stop } | Select-Object -First 1
            if (-not $prop) { return 'Gone' }   # another driver, without this setting
            if ("$(@($prop.RegistryValue)[0])" -ne "$($Entry.Value)") {
                Set-NetAdapterAdvancedProperty -Name $adapter.Name -RegistryKeyword $Entry.Keyword -RegistryValue "$($Entry.Value)" -NoRestart -ErrorAction Stop
            }
        }
        'NicPower' { Set-NetAdapterPowerManagement -Name $adapter.Name -AllowComputerToTurnOffDevice Enabled -NoRestart -ErrorAction Stop }
        'NicBindings' { Enable-NetAdapterBinding -Name $adapter.Name -ComponentID $Entry.ComponentID -ErrorAction Stop }
        'QosPolicies' { if (Get-NetQosPolicy -Name $Entry -ErrorAction SilentlyContinue) { Remove-NetQosPolicy -Name $Entry -Confirm:$false -ErrorAction Stop } }
        'Features' { Enable-WindowsOptionalFeature -Online -FeatureName $Entry -NoRestart -ErrorAction Stop | Out-Null }
    }
    'Done'
}

function Read-CsBackup([string]$File) {
    $s = Get-Content -LiteralPath $File -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($null -eq $s -or -not $s.PSObject.Properties['Registry'] -or -not $s.PSObject.Properties['Services']) { throw 'this is not a CS-FPS-OS backup' }
    $s
}

# The first version had no network lists, so a missing list is normal.
function Get-CsBackupEntries($Backup, [string]$List) {
    if ($Backup.PSObject.Properties[$List]) { $Backup.$List | Where-Object { $null -ne $_ } }
}

# Restores one backup. Returns the entries that could not be restored and the ones that were.
function Restore-CsBackup([string]$File, $Backup, $Allow, $P, $Only) {
    Write-Step "Restoring $(Split-Path $File -Leaf) ($(if ($Backup.PSObject.Properties['Created']) { $Backup.Created }))"
    $left = New-Object System.Collections.ArrayList
    $done = New-Object System.Collections.ArrayList
    # HKCU here is the account that runs this. The values of another account would end up in the wrong profile.
    $user = if ($Backup.PSObject.Properties['User']) { "$($Backup.User)" } else { '' }
    $foreign = $user -and $user -ne [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $foreignCount = 0
    foreach ($list in $script:BackupLists) {
        # Reverse order, so a value set twice ends at its first (original) state.
        $entries = @(Get-CsBackupEntries $Backup $list); [array]::Reverse($entries)
        $n = 0; $gone = 0
        foreach ($e in $entries) {
            $text = Get-CsEntryText $list $e
            $item = [pscustomobject]@{ List = $list; Entry = $e; Text = $text; Key = $text; Why = '' }
            # Two adapters can have had the same name at different times.
            if ($list -like 'Nic*' -and $e.PSObject.Properties['Guid']) { $item.Key = "$text $($e.Guid)" }
            if ($Only -and -not (Test-CsRestoreEntry $list $e $Only $P)) { $item.Why = 'Kept' }
            elseif (-not (Test-CsRestoreEntry $list $e $Allow $P)) { $item.Why = 'Rejected'; Write-Bad "rejected (not a CS-FPS-OS setting): $text" }
            elseif ($foreign -and $list -eq 'Registry' -and $e.Path -like 'HKCU:*') { $item.Why = 'OtherUser'; $foreignCount++ }
            else {
                try {
                    $how = Restore-CsEntry $list $e
                    if ($how -eq 'Waiting') { $item.Why = 'Waiting'; Write-Bad "not possible now (is the adapter connected, is Defender on?): $text" }
                    elseif ($how -eq 'Gone') { $gone++ }
                    else { $n++ }
                } catch { $item.Why = 'Failed'; Write-Bad "failed: $text ($(Get-CsErrorText $_))" }
            }
            if ($item.Why) { [void]$left.Add($item); continue }
            # The original value of this setting is back, so a later change to it that failed above no longer matters.
            foreach ($x in @($left | Where-Object { $_.List -eq $list -and $_.Key -eq $item.Key })) { $left.Remove($x) }
            [void]$done.Add("$list|$($item.Key)")
        }
        if ($n -or $gone) { Write-Ok "${list}: $n restored$(if ($gone) { ", $gone no longer exist on this PC" })" }
    }
    if ($foreignCount) {
        $name = try { (New-Object Security.Principal.SecurityIdentifier $user).Translate([Security.Principal.NTAccount]).Value } catch { $user }
        Write-Bad "$foreignCount per-user settings belong to $name and stay in the backup. Run Restore from that account to undo them."
    }
    if (-not $Only) {
        $apps = @(Get-CsBackupEntries $Backup 'AppxRemoved')
        if ($apps.Count) { Write-Bad ('Removed apps are not restored. Reinstall the ones you want from Microsoft Store: ' + ($apps -join ', ')) }
        # The very first version also switched the power plan and hibernation. Nothing here touches those any more.
        if ($Backup.PSObject.Properties['PowerPlan'] -and $Backup.PowerPlan) { Write-Bad "This old backup is from a version that also changed the power plan. Your plan was $($Backup.PowerPlan): pick it again in the Windows power settings." }
        if ($Backup.PSObject.Properties['Hibernate'] -and $Backup.Hibernate) { Write-Bad 'It also switched hibernation off, and Restore does not switch it on again: the README has the command.' }
    }
    [pscustomobject]@{ File = $File; Backup = $Backup; Left = $left; Done = $done }
}

# Files a finished backup away. An unfinished one stays in place with only the entries that are left;
# the full original goes to .\restored either way.
function Complete-CsBackup($Result, $Left) {
    $dir = Join-Path $script:BackupDir 'restored'
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
    $copy = Join-Path $dir (Split-Path $Result.File -Leaf)
    if ($copy -eq $Result.File) { return }   # somebody restored a filed backup by hand: keep it
    if (-not (Test-Path -LiteralPath $copy)) { Copy-Item -LiteralPath $Result.File -Destination $copy }
    if (-not $Left.Count) { Remove-Item -LiteralPath $Result.File -Force; return }
    foreach ($list in $script:BackupLists) {
        if (-not $Result.Backup.PSObject.Properties[$list]) { continue }
        $items = New-Object System.Collections.ArrayList
        foreach ($l in $Left) { if ($l.List -eq $list) { $items.Insert(0, $l.Entry) } }   # back to the original order
        $Result.Backup.$list = $items
    }
    Write-CsBackupFile $Result.File $Result.Backup
}

function Get-CsBackupFiles {
    @(Get-ChildItem $script:BackupDir -Filter 'backup-*.json' -ErrorAction SilentlyContinue | Where-Object { $_.Extension -eq '.json' } | Sort-Object Name -Descending)
}

function Invoke-CsRestore {
    <#
      Undoes every CS-FPS-OS run, newest first, then moves the finished backups to .\restored.
      -Retired undoes only what older versions changed and this one no longer does.
      Returns one object: Restored (finished backups), Left (entries still to do), Skipped (unreadable files).
    #>
    [CmdletBinding()]
    param([string]$BackupFile, [switch]$Retired)
    $result = [pscustomobject]@{ Restored = 0; Left = 0; Skipped = 0 }
    if (-not (Test-CsAdmin)) { throw 'Administrator rights are required.' }
    if (-not (Test-Path $script:BackupDir)) { Write-Skip "Nothing to restore (no $script:BackupDir)"; return $result }
    Initialize-CsBackupDir
    $script:HwCache = @{}
    # @() must wrap the whole "if": it unrolls a single file, and .Count on that throws in strict mode.
    $files = @(if ($BackupFile) { Get-Item -LiteralPath $BackupFile } else { Get-CsBackupFiles })
    if (-not $files.Count) { Write-Skip "Nothing to restore (no backups in $script:BackupDir)"; return $result }
    $other = Get-CsUserMismatch
    if ($other) { Write-Bad "Signed-in user is $other, but this runs as $([Environment]::UserDomainName)\$([Environment]::UserName). Per-user settings from backups of version 1.1.0 and older go to the account that runs this." }
    $p = Get-CsProfile
    $allow = Get-CsRestoreAllowList $p
    $only = if ($Retired) { Get-CsRetiredAllowList $p } else { $null }

    $runs = @(foreach ($f in $files) {
            try {
                if (-not (Test-CsTrustedFile $f.FullName)) { throw 'not owned by Administrators or SYSTEM' }
                Restore-CsBackup $f.FullName (Read-CsBackup $f.FullName) $allow $p $only
            } catch {
                $result.Skipped++
                Write-Bad "Skipped $($f.Name): $(Get-CsErrorText $_). The other backups are still restored."
            }
        })

    # Filed away only now, so a crash in between just means running Restore again.
    for ($i = 0; $i -lt $runs.Count; $i++) {
        # What an older backup has put back after this one failed is at its original value: nothing left to do.
        $later = @(for ($k = $i + 1; $k -lt $runs.Count; $k++) { $runs[$k].Done })
        $left = @($runs[$i].Left | Where-Object { $_.Why -eq 'Kept' -or $later -notcontains "$($_.List)|$($_.Key)" })
        try { Complete-CsBackup $runs[$i] $left } catch { $result.Skipped++; Write-Bad "$(Split-Path $runs[$i].File -Leaf) could not be updated: $(Get-CsErrorText $_)"; continue }
        $open = @($left | Where-Object { $_.Why -ne 'Kept' })
        if ($open.Count) {
            $result.Left += $open.Count
            Write-Bad "$(Split-Path $runs[$i].File -Leaf): $($open.Count) entries are left and stay in the backup. Run Restore again after a reboot."
            if (@($open | Where-Object { $_.Why -eq 'Rejected' }).Count) { Write-Bad 'Rejected entries were not written by CS-FPS-OS: the file may have been edited, or a newer version made it.' }
            if (@($open | Where-Object { $_.Why -eq 'Waiting' }).Count) { Write-Bad 'If you no longer have that adapter, you can delete the backup file.' }
        } elseif (-not $left.Count) { $result.Restored++ }
    }
    if ($Retired) { Write-Host "`n  Settings that this version no longer uses are back. Everything else stays as it was." -ForegroundColor Green }
    else { Write-Host "`n  Restored $($result.Restored) of $($files.Count) run(s). Reboot to finish." -ForegroundColor Green }
    $result
}

# Tells people who used an older version that some of its changes are no longer recommended.
function Show-CsRetiredHint($P) {
    $only = Get-CsRetiredAllowList $P
    $n = 0
    foreach ($f in Get-CsBackupFiles) {
        try {
            $b = Read-CsBackup $f.FullName
            foreach ($list in $only.Lists) {
                foreach ($e in @(Get-CsBackupEntries $b $list)) { if (Test-CsRestoreEntry $list $e $only $P) { $n++ } }
            }
        } catch { Write-Verbose "$($f.Name): $($_.Exception.Message)" }
    }
    if ($n) { Write-Bad "$n change(s) from an older version are no longer recommended (for example: Edge and WebView2 updates off). Undo only those with scripts\Restore.ps1 -Retired, or [R] in the menu." }
}

Export-ModuleMember -Function Get-CsProfile, Test-CsAdmin, Test-CsHardware, Invoke-CsRun, Invoke-CsRestore,
    Get-CsAudit, Get-CsAuditData, Show-CsAudit, Export-CsAuditHtml, Export-CsAuditJson, Compare-CsAudit, Save-CsSnapshot, Compare-CsSnapshot,
    Get-CsGpus, Get-CsGpuState, Show-CsGpuReport, Get-CsCs2Exe, Get-CsSteamLibraries
