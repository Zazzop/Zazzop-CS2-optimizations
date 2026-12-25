# Audit: a read-only report of what runs on this PC and whether FACEIT will accept it.
#  * Get-CsAuditData collects, Show-CsAudit prints, Export-CsAudit* write a report file, Compare-CsAudit compares two.
#  * Nothing here changes a setting. The only write is the report file the user asked for.
#  * Reports are made to be shared: they hold no computer, user or domain name, address or serial number.

$script:AuditSchema = 1

function Get-CsProp($Object, [string]$Name) {
    if ($null -ne $Object -and $Object.PSObject.Properties[$Name]) { $Object.$Name } else { $null }
}

# Always Gregorian with ASCII digits, whatever the Windows region (th-TH and ar-SA use other calendars).
function Format-CsDate($Date, [string]$Format = 'yyyy-MM-dd') {
    if ($Date -is [datetime]) { $Date.ToString($Format, [Globalization.CultureInfo]::InvariantCulture) } else { "$Date" }
}

function New-CsCheck([string]$Check, [ValidateSet('ok', 'warn', 'fail', 'skip')][string]$Status, [string]$Detail) {
    [pscustomobject]@{ Check = $Check; Status = $Status; Detail = $Detail }
}

# ---------------------------------------------------------------- collect
function Get-CsAuditGpus {
    $list = if (Get-Command Get-CsGpus -ErrorAction SilentlyContinue) { @(Get-CsGpus) }
            else { @(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue | Where-Object { "$($_.PNPDeviceID)" -like 'PCI\VEN_*' }) }
    foreach ($g in $list) {
        if (-not $g) { continue }
        [pscustomobject]@{
            Name          = "$(Get-CsProp $g 'Name')"
            Vendor        = "$(Get-CsProp $g 'Vendor')"
            DriverVersion = "$(Get-CsProp $g 'DriverVersion')"
            DriverDate    = Format-CsDate (Get-CsProp $g 'DriverDate')
        }
    }
}

# Win32_VideoController.MaxRefreshRate is the maximum over all resolutions, so it can report 75 Hz for a
# 60 Hz panel. EnumDisplaySettings lists every mode, so only the current resolution is compared.
function Get-CsDisplays {
    if (-not ('ZazzopCs2.Display' -as [type])) {
        Add-Type -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public static class Display {
        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        struct DEVMODE {
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string DeviceName;
            public ushort SpecVersion, DriverVersion, Size, DriverExtra;
            public uint Fields;
            public int PositionX, PositionY;
            public uint Orientation, FixedOutput;
            public short Color, Duplex, YResolution, TTOption, Collate;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string FormName;
            public ushort LogPixels;
            public uint BitsPerPel, Width, Height, Flags, Frequency;
            public uint ICMMethod, ICMIntent, MediaType, DitherType, Reserved1, Reserved2, PanningWidth, PanningHeight;
        }
        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        struct DISPLAY_DEVICE {
            public int Size;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string Name;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string Text;
            public int State;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string Id;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string Key;
        }
        [DllImport("user32.dll", CharSet = CharSet.Unicode)]
        static extern bool EnumDisplayDevices(string device, uint index, ref DISPLAY_DEVICE info, uint flags);
        [DllImport("user32.dll", CharSet = CharSet.Unicode)]
        static extern bool EnumDisplaySettings(string device, int mode, ref DEVMODE info);

        // One row per active display: width, height, current Hz, highest Hz at that resolution.
        public static List<int[]> Read() {
            var rows = new List<int[]>();
            var d = new DISPLAY_DEVICE(); d.Size = Marshal.SizeOf(typeof(DISPLAY_DEVICE));
            for (uint i = 0; EnumDisplayDevices(null, i, ref d, 0); i++) {
                if ((d.State & 1) == 0) continue;                        // not attached to the desktop
                var cur = new DEVMODE(); cur.Size = (ushort)Marshal.SizeOf(typeof(DEVMODE));
                if (!EnumDisplaySettings(d.Name, -1, ref cur)) continue; // -1: current settings
                uint max = cur.Frequency;
                var m = new DEVMODE(); m.Size = cur.Size;
                for (int n = 0; EnumDisplaySettings(d.Name, n, ref m); n++)
                    if (m.Width == cur.Width && m.Height == cur.Height && (m.Flags & 2) == 0 && m.Frequency > max) max = m.Frequency;
                rows.Add(new int[] { (int)cur.Width, (int)cur.Height, (int)cur.Frequency, (int)max });
            }
            return rows;
        }
    }
}
'@
    }
    $i = 0
    foreach ($r in [ZazzopCs2.Display]::Read()) {
        $i++
        [pscustomobject]@{ Display = $i; Width = $r[0]; Height = $r[1]; RefreshHz = $r[2]; MaxRefreshHz = $r[3] }
    }
}

# Startup tasks of Store apps. Only listed: Microsoft does not document this key, so this tool does not write to it.
# State 2 is "enabled" (StartupTaskState).
function Get-CsStoreStartup {
    $root = 'HKCU:\Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppModel\SystemAppData'
    if (-not (Test-Path -LiteralPath $root)) { return }
    foreach ($app in @(Get-ChildItem -LiteralPath $root -ErrorAction SilentlyContinue)) {
        foreach ($task in @(Get-ChildItem -LiteralPath $app.PSPath -ErrorAction SilentlyContinue)) {
            if ($task.GetValue('State', $null) -is [int] -and $task.GetValue('State') -eq 2) { "$($app.PSChildName -replace '_[^_]+$', '') ($($task.PSChildName))" }
        }
    }
}

# What this Windows version means for security updates and FACEIT, which refuses PCs without recent updates.
#   https://support.faceit.com/hc/en-us/articles/23117181142556
# Windows 11 end dates come from modules\FACEIT\FACEIT.psd1 (Microsoft lifecycle pages).
function Get-CsWindowsSupport($C, [int]$Build, [string]$Edition, [datetime]$Today = (Get-Date)) {
    $name = 'Windows support'
    if ($Build -lt 19045) { return New-CsCheck $name 'fail' 'too old: FACEIT needs Windows 10 22H2 with ESU, or a supported Windows 11' }
    if ($Build -lt 22000) { return New-CsCheck $name 'warn' 'Windows 10 22H2: FACEIT accepts it only with Extended Security Updates (ESU) turned on, and requires Windows 11 from October 2027' }
    $row = $C.FACEIT.WindowsSupport | Where-Object { $_.Build -eq $Build } | Select-Object -First 1
    if ($row -and (Test-CsMatch $Edition '^(IoT)?EnterpriseS')) { return New-CsCheck $name 'ok' "$($row.Version) LTSC gets security updates longer than other editions" }
    $column = if (Test-CsMatch $Edition '^(Core|Professional)') { 'HomePro' }
              elseif (Test-CsMatch $Edition '^(IoT)?(Enterprise|Education)') { 'Enterprise' }
              else { $null }
    if (-not $row -or -not $column) { return New-CsCheck $name 'skip' "no end date known for build $Build ($Edition)" }
    $end = [datetime]::ParseExact($row[$column], 'yyyy-MM-dd', [Globalization.CultureInfo]::InvariantCulture)
    if ($Today.Date -gt $end) { New-CsCheck $name 'fail' "$($row.Version) stopped getting security updates on $($row[$column]): update Windows, FACEIT refuses PCs without recent updates" }
    else { New-CsCheck $name 'ok' "$($row.Version) gets security updates until $($row[$column])" }
}

# True when a boot option is present in "bcdedit /enum" and its value is not a "no". The option names are never
# translated, the values are (No, Hayir, Nein, Nyet...).
function Test-CsBootFlag([string]$BcdText, [string]$Flag) {
    $m = [regex]::Match($BcdText, "(?im)^$Flag\s+(\S+)")
    # Latin N..., Hay(ir), Off, Ei, and "no" in Cyrillic, Greek, Japanese, Chinese, Korean and Arabic.
    $m.Success -and -not (Test-CsMatch $m.Groups[1].Value '^(N|Hay|Off|Ei|\u041D|\u038C|\u039F|\u3044|\u5426|\uC544|\u0644)')
}

# Secure Boot, TPM and boot settings. Needs administrator rights.
function Get-CsBootChecks {
    try { if (Confirm-SecureBootUEFI -ErrorAction Stop) { New-CsCheck 'Secure Boot' 'ok' 'on' } else { New-CsCheck 'Secure Boot' 'fail' 'off' } }
    catch { New-CsCheck 'Secure Boot' 'fail' 'unsupported (Legacy/CSM boot?)' }
    # https://support.microsoft.com/help/5068202. Report only: Windows Update does this by itself.
    $servicing = 'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\Servicing'
    $cert = Get-CsRegValue $servicing 'UEFICA2023Status'
    $certError = Get-CsRegValue $servicing 'UEFICA2023Error'
    if ($cert -eq 'Updated') { New-CsCheck 'Secure Boot certificates' 'ok' '2023 version installed' }
    elseif ($cert) { New-CsCheck 'Secure Boot certificates' 'skip' "2023 version: $cert$(if ($certError) { ", error $certError" }). Windows Update installs them; FACEIT has not said that it checks this" }
    try {
        $tpm = Get-Tpm -ErrorAction Stop
        if ($tpm.TpmPresent -and $tpm.TpmReady) { New-CsCheck 'TPM' 'ok' 'ready' } else { New-CsCheck 'TPM' 'fail' 'not ready' }
    } catch { New-CsCheck 'TPM' 'warn' 'state unknown' }

    $bcd = (Invoke-CsNative 'bcdedit' @('/enum', '{current}')) -join "`n"
    if (-not $bcd) { return New-CsCheck 'Boot settings' 'warn' 'bcdedit returned nothing' }
    $bad = @(
        foreach ($flag in 'testsigning', 'nointegritychecks', 'debug') {
            if (Test-CsBootFlag $bcd $flag) { New-CsCheck "bcdedit $flag" 'fail' 'on: FACEIT will refuse to start' }
        }
        if ($bcd -match '(?im)^nx\s+AlwaysOff') { New-CsCheck 'DEP (nx)' 'fail' 'AlwaysOff: FACEIT will refuse to start' }
        if ($bcd -match '(?im)^hypervisorlaunchtype\s+Off') { New-CsCheck 'hypervisorlaunchtype' 'fail' 'Off: VBS cannot run' }
    )
    if ($bad.Count) { $bad } else { New-CsCheck 'Boot settings' 'ok' 'no blocked bcdedit flag' }
    # Only there when a guide or a board tool set them. Not a FACEIT blocker, but slow.
    foreach ($flag in 'useplatformclock', 'useplatformtick', 'disabledynamictick') {
        if (Test-CsBootFlag $bcd $flag) { New-CsCheck "bcdedit $flag" 'warn' 'on (left by a tweak guide or a board tool). It can cost performance; FACEIT explains it: https://support.faceit.com/hc/en-us/articles/14605964372124' }
    }
}

function Get-CsFaceitChecks($C, [bool]$Admin) {
    $cv = Get-Item 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    $build = [int]$cv.GetValue('CurrentBuildNumber')
    New-CsCheck 'Windows' 'ok' "build $build.$($cv.GetValue('UBR')) ($($cv.GetValue('DisplayVersion')), $($cv.GetValue('EditionID')))"
    Get-CsWindowsSupport $C $build "$($cv.GetValue('EditionID'))"
    $branch = Get-CsRegValue 'HKLM:\SOFTWARE\Microsoft\WindowsSelfHost\UI\Selection' 'UIBranch'
    if ($branch) { New-CsCheck 'Windows Insider' 'fail' "enrolled in '$branch': FACEIT does not support Insider builds" }

    if ($Admin) { Get-CsBootChecks }
    else { New-CsCheck 'Secure Boot, TPM, bcdedit' 'skip' 'not elevated: these checks need administrator rights' }

    $dg = Get-CimInstance -Namespace root\Microsoft\Windows\DeviceGuard -ClassName Win32_DeviceGuard -ErrorAction SilentlyContinue
    if ($dg) {
        if ($dg.VirtualizationBasedSecurityStatus -eq 2) { New-CsCheck 'VBS' 'ok' 'running' } else { New-CsCheck 'VBS' 'warn' 'not running: FACEIT requires VBS and IOMMU for more and more players, starting at high Elo' }
        if (@($dg.SecurityServicesRunning) -contains 2) { New-CsCheck 'Memory Integrity (HVCI)' 'ok' 'on' } else { New-CsCheck 'Memory Integrity (HVCI)' 'warn' 'off: turn it on for security. FACEIT may ask for it' }
    }
    foreach ($svc in 'FACEIT', 'wuauserv', 'CryptSvc', 'W32Time', 'Winmgmt', 'BFE') {
        $s = Get-Service -Name $svc -ErrorAction SilentlyContinue
        if (-not $s) { if ($svc -eq 'FACEIT') { New-CsCheck 'FACEIT AC' 'skip' 'not installed' }; continue }
        if ($s.StartType -eq 'Disabled') { New-CsCheck "Service $svc" 'fail' 'Disabled: set it back to Manual' }
        else { New-CsCheck "Service $svc" 'ok' "$($s.StartType)" }
    }
}

# Only one of the two dies has V-Cache. Windows must run CS2 on that one, which needs all of these.
function Get-CsX3dChecks {
    if (@(Get-AppxPackage -Name 'Microsoft.XboxGamingOverlay' -ErrorAction SilentlyContinue).Count) { New-CsCheck 'X3D: Xbox Game Bar' 'ok' 'installed' }
    else { New-CsCheck 'X3D: Xbox Game Bar' 'warn' 'missing: install it from Microsoft Store (9NZKPSTSNW4P)' }
    $driver = try { @(Get-CsDevices | Where-Object { Test-CsMatch $_.FriendlyName '3D V-Cache' }).Count } catch { 0 }
    if ($driver) { New-CsCheck 'X3D: AMD 3D V-Cache driver' 'ok' 'present' } else { New-CsCheck 'X3D: AMD 3D V-Cache driver' 'warn' 'not found: install the AMD chipset driver' }
    $plan = Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes' 'ActivePowerScheme'
    if ($plan -eq '381b4222-f694-41f0-9685-ff5bb260df2e') { New-CsCheck 'X3D: power plan' 'ok' 'Balanced' }
    else { New-CsCheck 'X3D: power plan' 'warn' 'not Balanced. A High performance plan can keep Windows from parking the other die' }
}

function Get-CsSettingChecks($Displays) {
    foreach ($d in $Displays) {
        $name = "Display $($d.Display) refresh rate"; $mode = "$($d.Width)x$($d.Height) at $($d.RefreshHz) Hz"
        if ($d.RefreshHz -le 1) { New-CsCheck $name 'skip' 'not reported by the driver' }
        elseif ($d.MaxRefreshHz -gt $d.RefreshHz + 1) { New-CsCheck $name 'warn' "$mode, but $($d.MaxRefreshHz) Hz is available: Settings > System > Display > Advanced display" }
        else { New-CsCheck $name 'ok' "$mode (highest available)" }
    }
    # No value means the Windows default, which is on.
    if ((Get-CsRegValue 'HKCU:\Software\Microsoft\GameBar' 'AutoGameModeEnabled') -eq 0) { New-CsCheck 'Game Mode' 'warn' 'off: Settings > Gaming > Game Mode' }
    else { New-CsCheck 'Game Mode' 'ok' 'on' }
    if (Test-CsHardware 'DualCcdX3D') { Get-CsX3dChecks }

    try {
        if ((Get-MpPreference -ErrorAction Stop).ScanOnlyIfIdleEnabled) { New-CsCheck 'Defender scheduled scans' 'ok' 'wait until the PC is idle' }
        else { New-CsCheck 'Defender scheduled scans' 'warn' 'may start while you play. Default is only when idle: Set-MpPreference -ScanOnlyIfIdleEnabled $true' }
    } catch { New-CsCheck 'Defender scheduled scans' 'skip' 'settings not readable (another antivirus?)' }

    if (-not (Test-Path $script:BackupDir)) { New-CsCheck 'Backups' 'ok' 'none: no step has been applied' }
    else {
        try {
            $n = @(Get-ChildItem $script:BackupDir -Filter 'backup-*.json' -ErrorAction Stop).Count
            New-CsCheck 'Backups' 'ok' "$n run(s) can be undone with Restore"
        } catch { New-CsCheck 'Backups' 'skip' 'the backup folder can only be read by an administrator' }
    }
}

function Get-CsAuditData {
    <# Collects the whole report into one object. Read-only; works without administrator rights. #>
    [CmdletBinding()] param()
    $script:HwCache = @{}
    $c = Get-CsCatalog
    $admin = [bool](Test-CsAdmin)
    $os = Get-CimInstance Win32_OperatingSystem
    $procs = @(Get-Process)
    $startup = try { @(Get-CsStartupEntries | Where-Object { -not $_.Off } | ForEach-Object { $_.Name }) } catch { Write-Verbose "Startup apps not read: $($_.Exception.Message)"; @() }
    $adapters = try { @(Get-CsPhysicalAdapters) } catch { Write-Verbose "Adapters not read: $($_.Exception.Message)"; @() }
    $displays = @(try { Get-CsDisplays } catch { Write-Verbose "Displays not read: $($_.Exception.Message)" })
    $faceit = @(Get-CsFaceitChecks $c $admin)
    $keys = @(Get-CsAllItems $c.Network 'NicProperties' | ForEach-Object { $_.Keys })

    $hardware = [ordered]@{}
    foreach ($k in 'Printer', 'Bluetooth', 'Wifi', 'Laptop', 'Touch', 'XboxPad', 'Hdd', 'SmartCard', 'DualCcdX3D', 'Domain') { $hardware[$k] = [bool](Test-CsHardware $k) }

    [pscustomobject]@{
        Tool          = $script:ToolName
        ToolVersion   = $c.Version
        SchemaVersion = $script:AuditSchema
        Created       = Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm:ss'
        Elevated      = $admin
        OtherUser     = [bool](Get-CsUserMismatch)
        System        = [pscustomobject]@{
            Processes       = $procs.Count
            Svchost         = @($procs | Where-Object Name -eq 'svchost').Count
            RunningServices = @(Get-Service -ErrorAction SilentlyContinue | Where-Object Status -eq 'Running').Count
            RamUsedGB       = [math]::Round(($os.TotalVisibleMemorySize - $os.FreePhysicalMemory) / 1MB, 2)
            RamTotalGB      = [math]::Round($os.TotalVisibleMemorySize / 1MB, 2)
            UptimeMinutes   = [int][math]::Floor(($os.LocalDateTime - $os.LastBootUpTime).TotalMinutes)
            TopProcesses    = @($procs | Sort-Object WorkingSet64 -Descending | Select-Object -First 12 | ForEach-Object {
                [pscustomobject]@{ Name = $_.Name; MB = [int][math]::Round($_.WorkingSet64 / 1MB) } })
        }
        Hardware      = [pscustomobject]$hardware
        Gpus          = @(Get-CsAuditGpus)
        Displays      = $displays
        Startup       = [pscustomobject]@{ Apps = @($startup); StoreApps = @(Get-CsStoreStartup) }
        Network       = @(foreach ($a in $adapters) {
            [pscustomobject]@{
                Name = $a.Name; Description = $a.InterfaceDescription; Status = "$($a.Status)"; LinkSpeed = "$($a.LinkSpeed)"
                Settings = @(Get-NetAdapterAdvancedProperty -Name $a.Name -ErrorAction SilentlyContinue | Where-Object { $keys -contains $_.RegistryKeyword } | ForEach-Object {
                    [pscustomobject]@{ Keyword = $_.RegistryKeyword; Name = $_.DisplayName; Value = "$($_.DisplayValue)" } })
            }
        })
        Settings      = @(Get-CsSettingChecks $displays)
        Faceit        = $faceit
        Verdict       = $(if (@($faceit | Where-Object Status -eq 'fail').Count) { 'fail' } elseif (-not $admin) { 'incomplete' } else { 'pass' })
    }
}

function Get-CsVerdictText([string]$Verdict) {
    switch ($Verdict) {
        'pass'  { 'FACEIT checks passed.' }
        'fail'  { 'Fix the failed items before queueing on FACEIT.' }
        default { 'No blocking problem found, but some checks were skipped. Run Audit as administrator for the full answer.' }
    }
}

# ---------------------------------------------------------------- show
function Show-CsCheck($Check) {
    $text = "$($Check.Check): $($Check.Detail)"
    switch ($Check.Status) {
        'ok'    { Write-Host "  [+] $text" -ForegroundColor Green }
        'skip'  { Write-Skip $text }
        'fail'  { Write-Host "  [X] $text" -ForegroundColor Red }
        default { Write-Bad $text }
    }
}

function Show-CsAudit($Data) {
    <# Prints a report from Get-CsAuditData to the console. #>
    $s = $Data.System
    Write-Step 'System'
    Write-Host "  Processes: $($s.Processes)   svchost: $($s.Svchost)   running services: $($s.RunningServices)"
    Write-Host "  RAM in use: $($s.RamUsedGB) GB of $($s.RamTotalGB) GB"
    Write-Host '  Largest processes:'
    foreach ($x in $s.TopProcesses) { Write-Host ('    {0,-32} {1,7:N0} MB' -f $x.Name, $x.MB) }
    if ($Data.OtherUser) { Write-Bad 'The signed-in user is a different account than this window: per-user settings would go to this one.' }

    Write-Step 'Hardware detected (decides which service groups stay on)'
    foreach ($h in $Data.Hardware.PSObject.Properties) { Write-Host ('  {0,-10} {1}' -f $h.Name, $(if ($h.Value) { 'yes' } else { 'no' })) }

    Write-Step 'Graphics'
    if (-not @($Data.Gpus).Count) { Write-Skip 'no graphics card found' }
    foreach ($g in $Data.Gpus) { Write-Host "  $($g.Name) - driver $($g.DriverVersion) ($($g.DriverDate))" }

    Write-Step 'Starts at sign-in'
    Write-Host "  Apps ($(@($Data.Startup.Apps).Count)): $($Data.Startup.Apps -join ', ')"
    if (@($Data.Startup.StoreApps).Count) {
        Write-Host "  Store apps ($(@($Data.Startup.StoreApps).Count)): $($Data.Startup.StoreApps -join ', ')"
        Write-Host '    This tool only lists these. Switch them off in Settings > Apps > Startup.' -ForegroundColor DarkGray
    }

    Write-Step 'Network adapters'
    foreach ($a in $Data.Network) {
        Write-Host "  $($a.Name) - $($a.Description) [$($a.Status), $($a.LinkSpeed)]"
        foreach ($x in $a.Settings) { Write-Host ('    {0,-38} {1}' -f $x.Name, $x.Value) -ForegroundColor DarkGray }
    }

    Write-Step 'Settings'
    foreach ($c in $Data.Settings) { Show-CsCheck $c }
    Write-Step 'FACEIT readiness'
    foreach ($c in $Data.Faceit) { Show-CsCheck $c }
    Write-Host "`n  $(Get-CsVerdictText $Data.Verdict)" -ForegroundColor $(if ($Data.Verdict -eq 'pass') { 'Green' } else { 'Yellow' })
}

# Paths and account names can identify a person, so these are printed but never part of the data or a report file.
function Show-CsAuditPrivate {
    $other = Get-CsUserMismatch
    if ($other) { Write-Bad "Signed-in user is $other; this window runs as another account." }
    if (-not (Test-CsAdmin)) { return }
    $ex = try { @((Get-MpPreference -ErrorAction Stop).ExclusionPath | Where-Object { $_ }) } catch { @() }
    if ($ex.Count) { Write-Host "  Defender skips $($ex.Count) folder(s): $($ex -join ', ')" }
}

# ---------------------------------------------------------------- export
function Resolve-CsReportPath([string]$Path) {
    $full = [IO.Path]::GetFullPath($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path))
    # Restore trusts this folder. Reports never go there.
    if ("$full\".StartsWith("$script:BackupDir\", [StringComparison]::OrdinalIgnoreCase)) { throw "Reports cannot be saved in $script:BackupDir (backups only). Choose another folder." }
    $full
}

function Write-CsReport([string]$Path, [string]$Text) {
    $full = Resolve-CsReportPath $Path
    [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($full))
    [IO.File]::WriteAllText($full, $Text, (New-Object Text.UTF8Encoding $false))
    $full
}

function Export-CsAuditJson {
    <# Writes the report as JSON (UTF-8) and returns the full path. Property names are stable within one SchemaVersion. #>
    [CmdletBinding()] param([Parameter(Mandatory)]$Data, [Parameter(Mandatory)][string]$Path)
    Write-CsReport $Path ($Data | ConvertTo-Json -Depth 8)
}

function ConvertTo-CsHtml($Value) { [System.Net.WebUtility]::HtmlEncode("$Value") }

function ConvertTo-CsHtmlTable([string[]]$Head, [object[]]$Rows) {
    if (-not $Rows.Count) { return '<p class="dim">None found.</p>' }
    $h = ($Head | ForEach-Object { "<th scope=""col"">$(ConvertTo-CsHtml $_)</th>" }) -join ''
    $b = foreach ($r in $Rows) { '<tr>' + ((@($r) | ForEach-Object { "<td>$(ConvertTo-CsHtml $_)</td>" }) -join '') + '</tr>' }
    "<div class=""scroll""><table><thead><tr>$h</tr></thead><tbody>$($b -join "`n")</tbody></table></div>"
}

function ConvertTo-CsHtmlChecks($Checks) {
    $b = foreach ($c in $Checks) {
        $st = if ($c.Status -in 'ok', 'warn', 'fail', 'skip') { $c.Status } else { 'skip' }
        "<li><span class=""tag $st"">$($st.ToUpperInvariant())</span><b>$(ConvertTo-CsHtml $c.Check)</b><span>$(ConvertTo-CsHtml $c.Detail)</span></li>"
    }
    "<ul class=""checks"">$($b -join "`n")</ul>"
}

function Export-CsAuditHtml {
    <# Writes the report as one self-contained HTML file (no scripts, no outside fonts or images) and returns the full path. #>
    [CmdletBinding()] param([Parameter(Mandatory)]$Data, [Parameter(Mandatory)][string]$Path)
    $s = $Data.System
    $tiles = foreach ($t in @(@('Processes', $s.Processes), @('svchost.exe', $s.Svchost), @('Running services', $s.RunningServices), @('RAM in use', "$($s.RamUsedGB) / $($s.RamTotalGB) GB"))) {
        "<div><strong>$(ConvertTo-CsHtml $t[1])</strong><span>$(ConvertTo-CsHtml $t[0])</span></div>"
    }
    $verdict = if ($Data.Verdict -in 'pass', 'fail') { $Data.Verdict } else { 'incomplete' }
    $procs = @($s.TopProcesses | ForEach-Object { , @($_.Name, "$($_.MB) MB") })
    $hw = @($Data.Hardware.PSObject.Properties | ForEach-Object { , @($_.Name, $(if ($_.Value) { 'yes' } else { 'no' })) })
    $gpus = @($Data.Gpus | ForEach-Object { , @($_.Name, $_.DriverVersion, $_.DriverDate) })
    $startup = @(foreach ($n in $Data.Startup.Apps) { , @($n, 'App') }) + @(foreach ($n in $Data.Startup.StoreApps) { , @($n, 'Store app') })
    $nics = foreach ($a in $Data.Network) {
        "<h3>$(ConvertTo-CsHtml $a.Name)</h3><p class=""dim"">$(ConvertTo-CsHtml "$($a.Description) - $($a.Status), $($a.LinkSpeed)")</p>"
        $rows = @($a.Settings | ForEach-Object { , @($_.Name, $_.Value) })
        if ($rows.Count) { ConvertTo-CsHtmlTable @('Setting', 'Value') $rows }
    }
    if (-not $nics) { $nics = '<p class="dim">None found.</p>' }
    $other = if ($Data.OtherUser) { '<p class="verdict incomplete">The signed-in user is a different account than the one that made this report.</p>' } else { '' }

    Write-CsReport $Path @"
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Zazzop CS2 audit</title>
<style>
:root{--bg:#0b0d10;--card:#14171c;--line:#2a2e35;--text:#e4e4e4;--dim:#a0a5ad;--amber:#ffb400;--ok:#39ff88;--warn:#ffb400;--fail:#ff6b5e}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--text);font:15px/1.5 "Segoe UI",sans-serif}
main,header{max-width:960px;margin:0 auto;padding:24px 16px}
header{border-bottom:4px solid var(--amber)}
h1{margin:0;color:var(--amber);font:700 34px Consolas,monospace}
h2{margin:32px 0 10px;color:var(--amber);font-size:18px}
h3{margin:16px 0 0;font-size:15px}
p{margin:4px 0 10px}
.dim{color:var(--dim)}
.verdict{margin:0 0 16px;padding:12px 16px;background:var(--card);border-left:4px solid var(--warn);font-weight:600}
.verdict.pass{border-color:var(--ok)}.verdict.fail{border-color:var(--fail)}
.tiles{display:grid;grid-template-columns:repeat(auto-fit,minmax(180px,1fr));gap:12px}
.tiles div{background:var(--card);border:1px solid var(--line);padding:14px 16px}
.tiles strong{display:block;font:700 24px Consolas,monospace}
.tiles span{color:var(--dim)}
.cols{display:grid;grid-template-columns:repeat(auto-fit,minmax(300px,1fr));gap:0 32px}
.scroll{overflow-x:auto}
table{width:100%;border-collapse:collapse}
th,td{padding:6px 12px 6px 0;border-bottom:1px solid var(--line);text-align:left}
th{color:var(--dim);font-weight:600}
.checks{margin:0;padding:0;list-style:none}
.checks li{display:flex;flex-wrap:wrap;gap:4px 12px;padding:7px 0;border-bottom:1px solid var(--line)}
.checks b{min-width:200px}
.tag{width:46px;font:700 13px/22px Consolas,monospace}
.ok{color:var(--ok)}.warn{color:var(--warn)}.fail{color:var(--fail)}.skip{color:var(--dim)}
@media print{:root{--bg:#fff;--card:#fff;--line:#ccc;--text:#111;--dim:#555;--amber:#8a5a00;--ok:#0a7a3a;--warn:#8a5a00;--fail:#b3261e}h2,h3{break-after:avoid}li,tr{break-inside:avoid}}
</style>
</head>
<body>
<header>
<h1>ZAZZOP CS2 OPTIMIZATIONS</h1>
<p class="dim">Audit report, $(ConvertTo-CsHtml $Data.Created), version $(ConvertTo-CsHtml $Data.ToolVersion)</p>
</header>
<main>
<p class="verdict $verdict">$(ConvertTo-CsHtml (Get-CsVerdictText $Data.Verdict))</p>
$other
<div class="tiles">$($tiles -join "`n")</div>
<h2>FACEIT readiness</h2>
$(ConvertTo-CsHtmlChecks $Data.Faceit)
<h2>Settings</h2>
$(ConvertTo-CsHtmlChecks $Data.Settings)
<div class="cols">
<section><h2>Largest processes</h2>
$(ConvertTo-CsHtmlTable @('Process', 'RAM') $procs)</section>
<section><h2>Hardware detected</h2>
$(ConvertTo-CsHtmlTable @('Hardware', 'Found') $hw)</section>
</div>
<h2>Graphics</h2>
$(ConvertTo-CsHtmlTable @('Graphics card', 'Driver', 'Driver date') $gpus)
<h2>Starts at sign-in</h2>
$(ConvertTo-CsHtmlTable @('Name', 'Type') $startup)
<h2>Network adapters</h2>
$($nics -join "`n")
</main>
</body>
</html>
"@
}

# ---------------------------------------------------------------- compare
function Import-CsAuditJson([string]$Path) {
    $full = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path)
    if (-not [IO.File]::Exists($full)) { throw "Report not found: $full" }
    $d = try { [IO.File]::ReadAllText($full) | ConvertFrom-Json } catch { $null }
    if ((Get-CsProp $d 'Tool') -ne $script:ToolName) { throw "Not a $script:ToolName audit report (JSON): $full" }
    if ((Get-CsProp $d 'SchemaVersion') -ne $script:AuditSchema) { throw "This report was written by another version of $script:ToolName and cannot be compared: $full" }
    $d
}

function Compare-CsAudit($Before, $After) {
    <# Prints what changed between two reports (objects from Get-CsAuditData or JSON). Background load only, not FPS. #>
    Write-Step 'Before / after (background load, not FPS)'
    Write-Host ('  {0,-18} {1,10} {2,10} {3,10}' -f '', 'before', 'after', 'change')
    foreach ($row in @(@('Processes', 'Processes'), @('svchost.exe', 'Svchost'), @('Running services', 'RunningServices'), @('RAM in use (GB)', 'RamUsedGB'))) {
        $b = [double]$Before.System.($row[1]); $a = [double]$After.System.($row[1]); $d = [math]::Round($a - $b, 2)
        $color = if ($d -lt 0) { 'Green' } elseif ($d -gt 0) { 'Yellow' } else { 'Gray' }
        Write-Host ('  {0,-18} {1,10} {2,10} {3,10}' -f $row[0], "$b", "$a", $(if ($d -gt 0) { "+$d" } else { "$d" })) -ForegroundColor $color
    }

    Write-Step 'Checks that changed'
    $old = @{}; $changed = 0
    foreach ($c in @($Before.Faceit) + @($Before.Settings)) { $old[$c.Check] = $c.Status }
    foreach ($c in @($After.Faceit) + @($After.Settings)) {
        $was = if ($old.ContainsKey($c.Check)) { $old[$c.Check] } else { 'not listed' }
        $old.Remove($c.Check)
        if ($was -eq $c.Status) { continue }
        $changed++
        Show-CsCheck ([pscustomobject]@{ Check = $c.Check; Status = $c.Status; Detail = "$was -> $($c.Status) ($($c.Detail))" })
    }
    foreach ($k in @($old.Keys | Sort-Object)) { $changed++; Write-Skip "${k}: $($old[$k]) -> not listed" }
    if (-not $changed) { Write-Skip 'none' }

    if ($Before.Elevated -ne $After.Elevated) { Write-Bad 'Only one report was made as administrator, so the FACEIT checks differ for that reason too.' }
    foreach ($r in @(@('before', $Before), @('after', $After))) {
        if ($r[1].System.UptimeMinutes -lt 5) { Write-Bad "The '$($r[0])' report was made less than 5 minutes after start-up: Windows was still loading." }
    }
    Write-Host '  For a fair comparison, close your apps and wait about 5 minutes after start-up both times.' -ForegroundColor DarkGray
}

# ---------------------------------------------------------------- entry point
function Get-CsAudit {
    <#
      Read-only report. Without parameters it prints to the console.
      -Html / -Json: also save a report file. -OutputFolder: where (default: Desktop, or TEMP if there is none).
      -Compare <before.json>: compare with the PC as it is now, or with -With <after.json>.
    #>
    [CmdletBinding(DefaultParameterSetName = 'Report')]
    param(
        [Parameter(ParameterSetName = 'Report')][switch]$Html,
        [Parameter(ParameterSetName = 'Report')][switch]$Json,
        [Parameter(ParameterSetName = 'Report')][string]$OutputFolder,
        [Parameter(ParameterSetName = 'Compare', Mandatory)][string]$Compare,
        [Parameter(ParameterSetName = 'Compare')][string]$With
    )
    if ($PSCmdlet.ParameterSetName -eq 'Compare') {
        $before = Import-CsAuditJson $Compare
        $after = if ($With) { Import-CsAuditJson $With } else { Get-CsAuditData }
        Compare-CsAudit $before $after
        return
    }
    if ($OutputFolder) {
        if (-not ($Html -or $Json)) { throw '-OutputFolder needs -Html, -Json or both.' }
        [void](Resolve-CsReportPath $OutputFolder)   # fail before the slow part
    }

    $data = Get-CsAuditData
    Show-CsAudit $data
    Show-CsAuditPrivate
    if (-not ($Html -or $Json)) { return }
    if (-not $OutputFolder) {
        $OutputFolder = [Environment]::GetFolderPath('Desktop')
        if (-not $OutputFolder -or -not (Test-Path $OutputFolder)) { $OutputFolder = $env:TEMP }
    }
    $base = Join-Path $OutputFolder "Zazzop-CS2-audit-$(Format-CsDate (Get-Date) 'yyyyMMdd-HHmmss')"
    Write-Step 'Report saved'
    if ($Html) { Write-Host "  $(Export-CsAuditHtml $data "$base.html")" }
    if ($Json) { Write-Host "  $(Export-CsAuditJson $data "$base.json")" }
}
