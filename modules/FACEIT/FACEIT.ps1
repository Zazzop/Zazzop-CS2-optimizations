# FACEIT readiness: compares this PC with modules\FACEIT\FACEIT.psd1. Read-only, and mostly possible without administrator
# rights. The engine runs it before and after every run and warns about whatever fails only afterwards.
# Nothing here reads translated text: registry values, WMI numbers, Windows API results and boot option names.

# The requirements this version has a check for.
$script:FaceitChecks = @('windows-version', 'windows-insider', 'uefi', 'secure-boot', 'tpm', 'tpm-ready', 'vbs', 'iommu', 'hvci', 'core-isolation-next', 'hypervisor', 'testsigning',
    'nointegritychecks', 'debug', 'dep', 'driver-signing', 'driver-blocklist', 'update-policy', 'update-recent', 'update-restart', 'antivirus', 'root-certificates')

# ---------------------------------------------------------------- the data
function Get-CsFaceitRequirement($C, [string]$Id) { $C.FACEIT.Requirements | Where-Object { $_.Id -eq $Id } | Select-Object -First 1 }

# What is wrong with the requirements of a FACEIT.psd1. Nothing: they can be used.
function Test-CsFaceitData($Data) {
    if ($Data -isnot [System.Collections.IDictionary]) { return 'the file holds no table' }
    $isDate = { param($Text) $d = [datetime]::MinValue; [datetime]::TryParseExact("$Text", 'yyyy-MM-dd', [Globalization.CultureInfo]::InvariantCulture, 'None', [ref]$d) }
    if (-not (& $isDate $Data['Reviewed'])) { 'Reviewed is not a date (yyyy-MM-dd)' }

    $w = $Data['Windows']
    if ($w -isnot [System.Collections.IDictionary]) { 'Windows is missing' }
    else {
        if ($w['MinBuild'] -isnot [int]) { 'Windows.MinBuild is not a number' }
        foreach ($k in 'EsuFrom', 'Windows11From') { if (-not (& $isDate $w[$k])) { "Windows.$k is not a date (yyyy-MM-dd)" } }
    }
    if (-not @($Data['WindowsSupport'] | Where-Object { $_ }).Count) { 'WindowsSupport is missing' }
    foreach ($row in @($Data['WindowsSupport'] | Where-Object { $_ })) {
        if ($row -isnot [System.Collections.IDictionary] -or $row['Build'] -isnot [int] -or -not $row['Version'] -or -not (& $isDate $row['HomePro']) -or -not (& $isDate $row['Enterprise'])) { 'WindowsSupport: a row needs Build, Version, HomePro and Enterprise' }
    }

    $seen = @{}
    foreach ($r in @($Data['Requirements'] | Where-Object { $_ })) {
        if ($r -isnot [System.Collections.IDictionary]) { 'Requirements: an entry is not a table'; continue }
        $id = "$($r['Id'])"
        if ($id -cnotmatch '^[a-z0-9]+(-[a-z0-9]+)*\z') { "Requirements: '$id' is not an id (lower case, digits, dashes)"; continue }
        if ($seen.ContainsKey($id)) { "$id is there twice" }
        $seen[$id] = $true
        foreach ($k in 'Title', 'How') { if ($r[$k] -isnot [string] -or -not $r[$k]) { "$id needs $k" } }
        if ($r['Level'] -cnotin 'required', 'rollout', 'recommended') { "${id}: Level is not required, rollout or recommended" }
        if ($r['Confirmed'] -isnot [bool]) { "${id}: Confirmed is not `$true or `$false" }
        if (-not (& $isDate $r['Reviewed'])) { "${id}: Reviewed is not a date (yyyy-MM-dd)" }
        if ("$($r['Source'])" -cnotmatch '^https://[a-z0-9.-]+/') { "${id}: Source is not a web address (https)" }
        if ($r.Contains('Services') -and -not @($r['Services'] | Where-Object { $_ }).Count) { "${id}: Services is empty" }
        if ($id -eq 'update-recent' -and $r['MaxDays'] -isnot [int]) { "${id}: MaxDays is not a number" }
    }
    foreach ($id in $script:FaceitChecks) { if (-not $seen.ContainsKey($id)) { "$id is missing" } }
}

# Reads a rules file from outside the project. Only data is read (no code runs), and its guard rules are not used.
function Import-CsFaceitRequirements([string]$Path) {
    $full = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Path)
    if (-not [IO.File]::Exists($full)) { throw "Rules file not found: $full" }
    $data = try { Import-PowerShellDataFile -LiteralPath $full } catch { throw "Not a rules file: $full ($(Get-CsErrorText $_))" }
    $problems = @(Test-CsFaceitData $data)
    if ($data.ContainsKey('Guard')) { $problems += @(Test-CsGuardData $data | ForEach-Object { "Guard: $_" }) }
    if ($problems.Count) { throw "This rules file cannot be used: $($problems -join '; ')" }
    $data
}

# One result. $Met: $true, $false, 'warn', or $null when it could not be read. The level in the data decides what "not met" means.
function New-CsRequirementCheck($C, [string]$Id, $Met, [string]$Detail, [string]$Name) {
    $r = Get-CsFaceitRequirement $C $Id
    $level = if ($r) { $r.Level } else { 'recommended' }
    if (-not $Name) { $Name = if ($r) { $r.Title } else { $Id } }
    $status = if ($null -eq $Met) { 'skip' } elseif ("$Met" -eq 'warn') { 'warn' } elseif ($Met) { 'ok' } elseif ($level -eq 'required') { 'fail' } else { 'warn' }
    New-CsCheck $Name $status $Detail | Add-Member -PassThru -NotePropertyMembers @{ Id = $Id; Level = $level }
}

# ---------------------------------------------------------------- reading the PC
function Initialize-CsPlatformApi {
    if ('ZazzopCs2.Platform' -as [type]) { return }
    Add-Type -TypeDefinition @'
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public static class Platform {
        [StructLayout(LayoutKind.Sequential)] struct CodeIntegrityInfo { public uint Length; public uint Options; }
        [StructLayout(LayoutKind.Sequential)] struct TbsInfo { public uint Struct, Tpm, Interface, Revision; }
        [DllImport("tbs.dll")] static extern uint Tbsi_GetDeviceInfo(uint size, out TbsInfo info);
        [DllImport("ntdll.dll")] static extern int NtQuerySystemInformation(int infoClass, ref CodeIntegrityInfo info, int length, out int returned);
        [DllImport("kernel32.dll", SetLastError = true)] static extern bool GetFirmwareType(out uint type);
        [DllImport("wscapi.dll")] static extern int WscGetSecurityProviderHealth(uint providers, out uint health);
        [DllImport("winmm.dll")] static extern uint waveOutGetNumDevs();
        // SystemCodeIntegrityInformation (103). -1: not readable.
        public static int CodeIntegrity() {
            var i = new CodeIntegrityInfo(); i.Length = (uint)Marshal.SizeOf(typeof(CodeIntegrityInfo)); int n;
            return NtQuerySystemInformation(103, ref i, (int)i.Length, out n) == 0 ? (int)(i.Options & 0x7FFFFFFF) : -1;
        }
        // 1 legacy BIOS, 2 UEFI, 0 unknown.
        public static int Firmware() { uint t; return GetFirmwareType(out t) ? (int)t : 0; }
        // 2 is TPM 2.0, 1 is TPM 1.2, 0: there is none (TBS_E_TPM_NOT_FOUND).
        public static int Tpm() {
            TbsInfo i; uint r = Tbsi_GetDeviceInfo((uint)Marshal.SizeOf(typeof(TbsInfo)), out i);
            return r == 0 ? (int)i.Tpm : r == 0x8028400F ? 0 : -1;
        }
        // 0 good, 1 not monitored, 2 poor, 3 snoozed. -1: the Security Center service does not answer.
        public static int Antivirus() { uint h; return WscGetSecurityProviderHealth(4, out h) == 0 ? (int)h : -1; }
        public static int PlaybackDevices() { return (int)waveOutGetNumDevs(); }
    }
}
'@
}

# $null when Windows does not say.
function Get-CsPlatformState([ValidateSet('CodeIntegrity', 'Firmware', 'Tpm', 'Antivirus', 'PlaybackDevices')][string]$What) {
    try {
        Initialize-CsPlatformApi
        $n = [ZazzopCs2.Platform]::$What()
        if ($n -lt 0 -or ($What -eq 'Firmware' -and $n -notin 1, 2)) { return $null }
        $n
    } catch { Write-Verbose "$What not read: $($_.Exception.Message)"; $null }
}

function Get-CsServiceStart([string]$Name) { Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Services\$Name" 'Start' }

# True when a boot option is present in "bcdedit /enum" and its value is not a "no". The option names are never
# translated, the values are (No, Hayir, Nein, Nyet...).
function Test-CsBootFlag([string]$BcdText, [string]$Flag) {
    $m = [regex]::Match($BcdText, "(?im)^$Flag\s+(\S+)")
    # Latin N..., Hay(ir), Off, Ei, and "no" in Cyrillic, Greek, Japanese, Chinese, Korean and Arabic.
    $m.Success -and -not (Test-CsMatch $m.Groups[1].Value '^(N|Hay|Off|Ei|\u041D|\u038C|\u039F|\u3044|\u5426|\uC544|\u0644)')
}

# ---------------------------------------------------------------- the checks
# What this Windows version means for security updates and FACEIT, which refuses PCs without recent updates.
#   https://support.faceit.com/hc/en-us/articles/23117181142556
# Windows 11 end dates come from modules\FACEIT\FACEIT.psd1 (Microsoft lifecycle pages).
function Get-CsWindowsSupport($C, [int]$Build, [string]$Edition, [datetime]$Today = (Get-Date)) {
    $w = $C.FACEIT.Windows; $id = 'windows-version'
    $date = { param($Text) [datetime]::ParseExact($Text, 'yyyy-MM-dd', [Globalization.CultureInfo]::InvariantCulture) }
    if ($Build -lt $w.MinBuild) { return New-CsRequirementCheck $C $id $false 'too old: FACEIT needs Windows 10 22H2 with ESU, or a supported Windows 11' }
    if ($Build -lt 22000) {
        if ($Today.Date -ge (& $date $w.Windows11From)) { return New-CsRequirementCheck $C $id $false 'Windows 10: FACEIT requires Windows 11 now' }
        if ($Today.Date -ge (& $date $w.EsuFrom)) { return New-CsRequirementCheck $C $id 'warn' 'Windows 10 22H2: FACEIT accepts it only with Extended Security Updates (ESU) turned on, and requires Windows 11 after October 2027' }
        return New-CsRequirementCheck $C $id 'warn' "Windows 10 22H2: from $($w.EsuFrom) FACEIT accepts it only with Extended Security Updates (ESU)"
    }
    $row = $C.FACEIT.WindowsSupport | Where-Object { $_.Build -eq $Build } | Select-Object -First 1
    if ($row -and (Test-CsMatch $Edition '^(IoT)?EnterpriseS')) { return New-CsRequirementCheck $C $id $true "$($row.Version) LTSC gets security updates longer than other editions" }
    $column = if (Test-CsMatch $Edition '^(Core|Professional)') { 'HomePro' }
              elseif (Test-CsMatch $Edition '^(IoT)?(Enterprise|Education)') { 'Enterprise' }
              else { $null }
    if (-not $row -or -not $column) { return New-CsRequirementCheck $C $id $null "no end date known for build $Build ($Edition)" }
    if ($Today.Date -gt (& $date $row[$column])) { New-CsRequirementCheck $C $id $false "$($row.Version) stopped getting security updates on $($row[$column]): update Windows, FACEIT refuses PCs without recent updates" }
    else { New-CsRequirementCheck $C $id $true "$($row.Version) gets security updates until $($row[$column])" }
}

# UEFI, Secure Boot and TPM. Without administrator rights Windows' own copy of the Secure Boot state is read.
function Get-CsFirmwareChecks($C, [bool]$Admin) {
    $firmware = Get-CsPlatformState 'Firmware'
    if ($null -eq $firmware) { New-CsRequirementCheck $C 'uefi' $null 'not readable' }
    elseif ($firmware -eq 2) { New-CsRequirementCheck $C 'uefi' $true 'Windows starts in UEFI mode' }
    else { New-CsRequirementCheck $C 'uefi' $false 'Windows starts in legacy (CSM) mode. The system disk has to be converted to GPT (mbr2gpt) before you switch to UEFI' }

    $on = $null
    if ($Admin) { try { $on = [bool](Confirm-SecureBootUEFI -ErrorAction Stop) } catch { Write-Verbose "Secure Boot: $($_.Exception.Message)" } }
    if ($null -eq $on) {
        $state = Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State' 'UEFISecureBootEnabled'
        if ($null -ne $state) { $on = $state -eq 1 } elseif ($firmware -eq 1) { $on = $false }
    }
    New-CsRequirementCheck $C 'secure-boot' $on $(if ($null -eq $on) { 'not readable' } elseif ($on) { 'on' } else { 'off: turn it on in the UEFI setup of your board' })
    # https://support.microsoft.com/help/5068202. Report only: Windows Update does this by itself.
    $servicing = 'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\Servicing'
    $cert = Get-CsRegValue $servicing 'UEFICA2023Status'
    $certError = Get-CsRegValue $servicing 'UEFICA2023Error'
    if ($cert -eq 'Updated') { New-CsCheck 'Secure Boot certificates' 'ok' '2023 version installed' }
    elseif ($cert) { New-CsCheck 'Secure Boot certificates' 'skip' "2023 version: $cert$(if ($certError) { ", error $certError" }). Windows Update installs them; FACEIT has not said that it checks this" }

    $tpm = Get-CsPlatformState 'Tpm'
    if ($null -eq $tpm) { New-CsRequirementCheck $C 'tpm' $null 'not readable' }
    elseif ($tpm -eq 0) { New-CsRequirementCheck $C 'tpm' $false 'not found: turn on fTPM (AMD) or PTT (Intel) in the UEFI setup of your board' }
    elseif ($tpm -eq 1) { New-CsRequirementCheck $C 'tpm' $false 'version 1.2, not 2.0' }
    else { New-CsRequirementCheck $C 'tpm' $true 'version 2.0' }
    if (-not $Admin) { New-CsRequirementCheck $C 'tpm-ready' $null 'needs administrator rights'; return }
    try {
        $t = Get-Tpm -ErrorAction Stop
        if ($t.TpmPresent -and $t.TpmReady) { New-CsRequirementCheck $C 'tpm-ready' $true 'ready' } else { New-CsRequirementCheck $C 'tpm-ready' $false 'not ready: run tpm.msc' }
    } catch { New-CsRequirementCheck $C 'tpm-ready' $null 'not readable' }
}

# Options Windows was started with, and with administrator rights the ones for the next start as well.
function Get-CsBootChecks($C, [bool]$Admin) {
    $now = "$(Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control' 'SystemStartOptions')"
    $ci = Get-CsPlatformState 'CodeIntegrity'
    $bcd = if ($Admin) { (Invoke-CsNative 'bcdedit' @('/enum', '{current}')) -join "`n" } else { '' }
    $known = $now -or $bcd
    $scope = if ($bcd) { '' } else { ' (this start; reading the setting for the next start needs administrator rights)' }

    $test = (Test-CsMatch $now '\bTESTSIGNING\b') -or ($null -ne $ci -and ($ci -band 2)) -or (Test-CsBootFlag $bcd 'testsigning')
    $noCheck = (Test-CsMatch $now 'DISABLE_INTEGRITY_CHECKS|NOINTEGRITYCHECKS') -or (Test-CsBootFlag $bcd 'nointegritychecks') -or (Test-CsMatch $bcd 'DISABLE_INTEGRITY_CHECKS')
    $debug = (Test-CsMatch $now '(^|[\s/])DEBUG(\s|=|$)') -or (Test-CsBootFlag $bcd 'debug')
    foreach ($x in @('testsigning', $test, 'FACEIT AC does not start with it. How to turn it off: https://support.faceit.com/hc/en-us/articles/360017243239'),
        @('nointegritychecks', $noCheck, 'drivers are loaded without a signature check'),
        @('debug', $debug, 'the kernel debugger is allowed')) {
        if ($x[1]) { New-CsRequirementCheck $C $x[0] $false "on: $($x[2])" }
        elseif (-not $known) { New-CsRequirementCheck $C $x[0] $null 'not readable' }
        else { New-CsRequirementCheck $C $x[0] $true "off$scope" }
    }

    $os = Get-CimInstance Win32_OperatingSystem -ErrorAction SilentlyContinue
    if ((Get-CsProp $os 'DataExecutionPrevention_SupportPolicy') -eq 0 -or (Test-CsMatch $now 'NOEXECUTE=ALWAYSOFF') -or (Test-CsMatch $bcd '(?m)^nx\s+AlwaysOff')) { New-CsRequirementCheck $C 'dep' $false 'AlwaysOff: FACEIT AC does not start without DEP' }
    elseif ((Get-CsProp $os 'DataExecutionPrevention_Available') -eq $false) { New-CsRequirementCheck $C 'dep' $false 'the processor does not offer it: turn on NX / Execute Disable in the UEFI setup of your board' }
    elseif (-not $known -and -not $os) { New-CsRequirementCheck $C 'dep' $null 'not readable' }
    else { New-CsRequirementCheck $C 'dep' $true "on$scope" }

    if ((Test-CsMatch $now 'HYPERVISORLAUNCHTYPE=OFF') -or (Test-CsMatch $bcd '(?m)^(hypervisorlaunchtype|vsmlaunchtype)\s+Off')) { New-CsRequirementCheck $C 'hypervisor' $false 'Off: VBS cannot run' }
    elseif (Test-CsMatch $bcd '(?m)^hypervisoriommupolicy\s+Disable') { New-CsRequirementCheck $C 'hypervisor' $false 'the hypervisor may not use the IOMMU (hypervisoriommupolicy Disable)' }
    elseif (-not $known) { New-CsRequirementCheck $C 'hypervisor' $null 'not readable' }
    else { New-CsRequirementCheck $C 'hypervisor' $true "not switched off$scope" }

    if ($null -eq $ci) { New-CsRequirementCheck $C 'driver-signing' $null 'not readable' }
    elseif (($ci -band 1) -and -not ($ci -band 2)) { New-CsRequirementCheck $C 'driver-signing' $true 'Windows loads only signed drivers' }
    else { New-CsRequirementCheck $C 'driver-signing' $false 'unsigned or test-signed drivers can load in this session. Restart Windows normally' }

    # Only there when a guide or a board tool set them. Not a FACEIT blocker, but slow.
    foreach ($flag in 'useplatformclock', 'useplatformtick', 'disabledynamictick') {
        if (Test-CsBootFlag $bcd $flag) { New-CsCheck "bcdedit $flag" 'warn' 'on (left by a tweak guide or a board tool). It can cost performance; FACEIT explains it: https://support.faceit.com/hc/en-us/articles/14605964372124' }
    }
}

# VBS, HVCI and IOMMU as they run now, and whether they would still run after a restart.
function Get-CsIsolationChecks($C) {
    $dg = Get-CimInstance -Namespace root\Microsoft\Windows\DeviceGuard -ClassName Win32_DeviceGuard -ErrorAction SilentlyContinue
    $ci = Get-CsPlatformState 'CodeIntegrity'
    $vbs = $dg -and $dg.VirtualizationBasedSecurityStatus -eq 2
    if ($dg) {
        New-CsRequirementCheck $C 'vbs' $vbs $(if ($vbs) { 'running' } else { 'not running: FACEIT requires VBS and IOMMU for more and more players, starting at high Elo' })
        if (@($dg.AvailableSecurityProperties) -contains 3) { New-CsRequirementCheck $C 'iommu' $true 'available to Windows' }
        else { New-CsRequirementCheck $C 'iommu' $false 'not available: turn on IOMMU (AMD) or VT-d (Intel) in the UEFI setup of your board. FACEIT requires it for more and more players' }
    } else { foreach ($id in 'vbs', 'iommu') { New-CsRequirementCheck $C $id $null 'not readable' } }
    $hvci = [bool](($dg -and @($dg.SecurityServicesRunning) -contains 2) -or ($null -ne $ci -and ($ci -band 0x400)))
    if (-not $dg -and $null -eq $ci) { New-CsRequirementCheck $C 'hvci' $null 'not readable' }
    else { New-CsRequirementCheck $C 'hvci' $hvci $(if ($hvci) { 'on' } else { 'off: some players must turn it on (Windows Security > Device security > Core isolation)' }) }

    # A change of these values shows in the running state only after a restart. Windows can run VBS in spite of a 0 (other
    # features need it), so this is a warning, not a failure.
    $key = 'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard'; $policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard'
    $lost = @(
        if ($vbs -and ((Get-CsRegValue $key 'EnableVirtualizationBasedSecurity') -eq 0 -or (Get-CsRegValue $policy 'EnableVirtualizationBasedSecurity') -eq 0)) { 'VBS' }
        if ($hvci -and ((Get-CsRegValue "$key\Scenarios\HypervisorEnforcedCodeIntegrity" 'Enabled') -eq 0 -or (Get-CsRegValue $policy 'HypervisorEnforcedCodeIntegrity') -eq 0)) { 'HVCI' }
    )
    if ($lost.Count) { New-CsRequirementCheck $C 'core-isolation-next' $false "$($lost -join ' and ') runs now although the registry says off: it may not run after the next restart" }
    else { New-CsRequirementCheck $C 'core-isolation-next' $true 'nothing in the registry switches off what runs now' }

    $list = Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Config' 'VulnerableDriverBlocklistEnable'
    if ($list -eq 0 -and -not $hvci) { New-CsRequirementCheck $C 'driver-blocklist' $false 'off: turn it on in Windows Security > Device security > Core isolation' }
    elseif ($hvci -or $list -eq 1 -or [Environment]::OSVersion.Version.Build -ge 22621) { New-CsRequirementCheck $C 'driver-blocklist' $true 'on' }   # the default since Windows 11 22H2
    else { New-CsRequirementCheck $C 'driver-blocklist' $null 'not set: this Windows version uses it only with Memory Integrity' }
}

# Date of the newest installed update. Definition updates of Defender are not in this list. The query takes seconds, so
# it is made once per session.
$script:LastUpdate = $null
function Get-CsLastUpdate {
    if ($script:LastUpdate) { return $script:LastUpdate }
    $dates = foreach ($q in @(Get-CimInstance Win32_QuickFixEngineering -ErrorAction Stop)) {
        $d = [datetime]::MinValue
        if ($q.InstalledOn -is [datetime]) { $q.InstalledOn }   # PowerShell has already converted it
        elseif ([datetime]::TryParseExact("$($q.InstalledOn)", 'M/d/yyyy', [Globalization.CultureInfo]::InvariantCulture, 'None', [ref]$d)) { $d }
    }
    $script:LastUpdate = $dates | Sort-Object -Descending | Select-Object -First 1
    $script:LastUpdate
}

function Get-CsUpdateChecks($C, [datetime]$Today = (Get-Date)) {
    $wu = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; $ux = 'HKLM:\SOFTWARE\Microsoft\WindowsUpdate\UX\Settings'
    $off = @(
        if ((Get-CsRegValue "$wu\AU" 'NoAutoUpdate') -eq 1) { 'NoAutoUpdate' }
        if ((Get-CsRegValue "$wu\AU" 'AUOptions') -eq 1) { 'AUOptions' }
        foreach ($n in 'DisableWindowsUpdateAccess', 'DoNotConnectToWindowsUpdateInternetLocations') { if ((Get-CsRegValue $wu $n) -eq 1) { $n } }
    )
    $until = $null
    $paused = [datetime]::MinValue
    foreach ($n in 'PauseUpdatesExpiryTime', 'PauseQualityUpdatesEndTime') {
        if ([datetime]::TryParse("$(Get-CsRegValue $ux $n)", [Globalization.CultureInfo]::InvariantCulture, 'AdjustToUniversal', [ref]$paused) -and $paused -gt $Today.ToUniversalTime()) { $until = $paused }
    }
    if ($off.Count) { New-CsRequirementCheck $C 'update-policy' $false "a policy switches Windows Update off ($($off -join ', '))" }
    elseif ($until) { New-CsRequirementCheck $C 'update-policy' 'warn' "updates are paused until $(Format-CsDate $until)" }
    elseif ((Get-CsRegValue "$wu\AU" 'UseWUServer') -eq 1) { New-CsRequirementCheck $C 'update-policy' 'warn' 'updates come from a server of your organisation' }
    else { New-CsRequirementCheck $C 'update-policy' $true 'automatic updates are not switched off' }

    try {
        $last = Get-CsLastUpdate
        $max = (Get-CsFaceitRequirement $C 'update-recent').MaxDays
        if (-not $last) { New-CsRequirementCheck $C 'update-recent' $null 'no date known' }
        else {
            $recent = ($Today.Date - $last.Date).TotalDays -le $max
            New-CsRequirementCheck $C 'update-recent' $recent "installed $(Format-CsDate $last)$(if (-not $recent) { ": more than $max days ago. Run Windows Update, FACEIT refuses PCs without security updates" })"
        }
    } catch { New-CsRequirementCheck $C 'update-recent' $null "not readable ($(Get-CsErrorText $_))" }
    if (Test-Path -LiteralPath 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\WindowsUpdate\Auto Update\RebootRequired') { New-CsRequirementCheck $C 'update-restart' $false 'an update waits for a restart' }
    else { New-CsRequirementCheck $C 'update-restart' $true 'none waiting' }
}

# Requirements with a Services list: every one of them must be able to start.
function Get-CsServiceChecks($C) {
    $names = @{ 0 = 'Boot'; 1 = 'System'; 2 = 'Automatic'; 3 = 'Manual' }
    foreach ($r in @($C.FACEIT.Requirements | Where-Object { $_.ContainsKey('Services') })) {
        $optional = $r.ContainsKey('Optional') -and $r.Optional
        foreach ($svc in $r.Services) {
            $start = Get-CsServiceStart $svc
            if ($null -eq $start) {
                if (-not $optional) { New-CsRequirementCheck $C $r.Id $false 'missing from this Windows' "Service $svc" }
                elseif ($svc -eq @($r.Services)[0]) { New-CsRequirementCheck $C $r.Id $null 'not installed' "Service $svc" }
            }
            elseif ([int]$start -eq 4) { New-CsRequirementCheck $C $r.Id $false 'Disabled: set it back to Manual' "Service $svc" }
            else { New-CsRequirementCheck $C $r.Id $true "$($names[[int]$start])" "Service $svc" }
        }
    }
}

function Get-CsFaceitChecks($C, [bool]$Admin) {
    $cv = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    $build = [int](Get-CsRegValue $cv 'CurrentBuildNumber'); $edition = "$(Get-CsRegValue $cv 'EditionID')"
    New-CsCheck 'Windows' 'ok' "build $build.$(Get-CsRegValue $cv 'UBR') ($(Get-CsRegValue $cv 'DisplayVersion'), $edition)"
    Get-CsWindowsSupport $C $build $edition
    $branch = Get-CsRegValue 'HKLM:\SOFTWARE\Microsoft\WindowsSelfHost\UI\Selection' 'UIBranch'
    if ($branch) { New-CsRequirementCheck $C 'windows-insider' $false "enrolled in '$branch': FACEIT does not support Insider builds" }
    else { New-CsRequirementCheck $C 'windows-insider' $true 'not enrolled' }

    # One group that cannot be read must not hide the others, and must not stop a run.
    foreach ($group in @{ Name = 'Firmware'; Run = { Get-CsFirmwareChecks $C $Admin } }, @{ Name = 'Boot settings'; Run = { Get-CsBootChecks $C $Admin } }, @{ Name = 'Core isolation'; Run = { Get-CsIsolationChecks $C } },
        @{ Name = 'Services'; Run = { Get-CsServiceChecks $C } }, @{ Name = 'Windows Update'; Run = { Get-CsUpdateChecks $C } }) {
        try { & $group.Run } catch {   # required: a group nobody could look at must not end in a "pass"
            New-CsCheck $group.Name 'skip' "could not be checked ($(Get-CsErrorText $_))" | Add-Member -PassThru -NotePropertyMembers @{ Id = ''; Level = 'required' }
        }
    }

    $av = Get-CsPlatformState 'Antivirus'
    if ($null -eq $av) { New-CsRequirementCheck $C 'antivirus' $null 'Windows Security Center does not answer' }
    elseif ($av -eq 0) { New-CsRequirementCheck $C 'antivirus' $true 'on and up to date' }
    else { New-CsRequirementCheck $C 'antivirus' $false 'off, snoozed or out of date: open Windows Security' }

    if ((Get-CsRegValue 'HKLM:\SOFTWARE\Policies\Microsoft\SystemCertificates\AuthRoot' 'DisableRootAutoUpdate') -eq 1) { New-CsRequirementCheck $C 'root-certificates' $false 'switched off by a policy: FACEIT AC can fail with "Error verifying digital signature"' }
    else { New-CsRequirementCheck $C 'root-certificates' $true 'automatic' }

    foreach ($r in $C.FACEIT.Requirements) {
        if ($script:FaceitChecks -notcontains $r.Id -and -not $r.ContainsKey('Services')) { New-CsRequirementCheck $C $r.Id $null "this version has no check for it. See $($r.Source)" }
    }
}

# fail: something required is not met. incomplete: not everything could be looked at. pass: neither.
function Get-CsFaceitVerdict($Checks, [bool]$Admin) {
    if (@($Checks | Where-Object { $_.Status -eq 'fail' }).Count) { return 'fail' }
    if (-not $Admin) { return 'incomplete' }
    $optional = 'faceit-service', 'steam-service'   # not installed is an answer
    if (@($Checks | Where-Object { $_.Status -eq 'skip' -and (Get-CsProp $_ 'Level') -eq 'required' -and $optional -notcontains $_.Id }).Count) { return 'incomplete' }
    'pass'
}

function Get-CsFaceitReport {
    <# FACEIT readiness of this PC as one object. Read-only. -RequirementsFile: use the requirements of this file (same format as modules\FACEIT\FACEIT.psd1). #>
    [CmdletBinding()] param([string]$RequirementsFile)
    $script:HwCache = @{}
    $c = Get-CsCatalog
    if ($RequirementsFile) {
        $file = Import-CsFaceitRequirements $RequirementsFile
        $c['FACEIT'] = @{ Reviewed = $file.Reviewed; Windows = $file.Windows; WindowsSupport = $file.WindowsSupport; Requirements = $file.Requirements }
    }
    $admin = [bool](Test-CsAdmin)
    $checks = @(Get-CsFaceitChecks $c $admin)
    [pscustomobject]@{
        Tool = $script:ToolName; ToolVersion = $c.Version; Created = Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm:ss'; Elevated = $admin
        RulesReviewed = $c.FACEIT.Reviewed; Checks = $checks; Verdict = Get-CsFaceitVerdict $checks $admin
    }
}

function Show-CsFaceitReport($Report) {
    <# Prints a report from Get-CsFaceitReport. #>
    Write-Step 'FACEIT readiness'
    foreach ($x in $Report.Checks) { Show-CsCheck $x }
    Write-Host "`n  $(Get-CsVerdictText $Report.Verdict)" -ForegroundColor $(if ($Report.Verdict -eq 'pass') { 'Green' } elseif ($Report.Verdict -eq 'fail') { 'Red' } else { 'Yellow' })
    Write-Host "  Rules last reviewed on $($Report, from published quotes of the FACEIT support articles: check support.faceit.com for changes.RulesReviewed). This project is not affiliated with FACEIT." -ForegroundColor DarkGray
}
