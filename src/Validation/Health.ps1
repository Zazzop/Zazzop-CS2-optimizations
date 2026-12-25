# Health check for after a run and a restart: does everything still work that must work, and did Windows undo something?
# Read-only. Works without administrator rights; what cannot be read then is skipped. Its lists are data: Health in
# modules\FACEIT\FACEIT.psd1.

# Connected devices with a problem, as objects with Id and Code. The configuration manager API answers at once; the same
# question to WMI takes up to a minute.
function Get-CsProblemDevices {
    if (-not ('ZazzopCs2.DeviceTree' -as [type])) {
        Add-Type -TypeDefinition @'
using System.Collections.Generic;
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public static class DeviceTree {
        const uint Present = 0x100, HasProblem = 0x400;
        [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Get_Device_ID_List_SizeW(out int length, string filter, uint flags);
        [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Get_Device_ID_ListW(string filter, char[] buffer, int length, uint flags);
        [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Locate_DevNodeW(out uint node, string id, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_DevNode_Status(out uint status, out uint problem, uint node, uint flags);
        // "code|instance ID" of every connected device with a problem, or null when the list cannot be read.
        public static List<string> Problems() {
            int n; if (CM_Get_Device_ID_List_SizeW(out n, null, Present) != 0) return null;
            var buffer = new char[n]; if (CM_Get_Device_ID_ListW(null, buffer, n, Present) != 0) return null;
            var found = new List<string>();
            foreach (var id in new string(buffer).Split('\0')) {
                uint node, status, problem;
                if (id.Length == 0 || CM_Locate_DevNodeW(out node, id, 0) != 0 || CM_Get_DevNode_Status(out status, out problem, node, 0) != 0) continue;
                if ((status & HasProblem) != 0) found.Add(problem + "|" + id);
            }
            return found;
        }
    }
}
'@
    }
    $list = [ZazzopCs2.DeviceTree]::Problems()
    if ($null -eq $list) { throw 'Windows does not list its devices' }
    foreach ($x in $list) { $code, $id = $x -split '\|', 2; [pscustomobject]@{ Id = $id; Code = [int]$code } }
}

# "Net PCI\VEN_8086&DEV_15F3": enough to find it, without a serial number or a name somebody gave the device.
function Get-CsDeviceLabel([string]$Id) {
    $class = Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Enum\$Id" 'Class'
    $short = [regex]::Replace((($Id -split '\\')[0..1] -join '\'), '&(SUBSYS|REV|MI|COL)_.*$', '', $script:RxOptions)
    "$class $short".Trim()
}

function Get-CsServiceHealth($C) {
    $bad = @(foreach ($name in $C.FACEIT.Health.RunningServices) {
            $s = Get-Service -Name $name -ErrorAction SilentlyContinue
            if (-not $s) { "$name (missing)" } elseif ("$($s.Status)" -ne 'Running') { "$name ($($s.Status))" }
        })
    if ($bad.Count) { New-CsCheck 'Essential services' 'fail' "not running: $($bad -join ', ')" } else { New-CsCheck 'Essential services' 'ok' "all $(@($C.FACEIT.Health.RunningServices).Count) running" }
}

# True when a cable or Wi-Fi connection with a gateway is up.
function Test-CsNetworkUp {
    @([System.Net.NetworkInformation.NetworkInterface]::GetAllNetworkInterfaces() | Where-Object {
            "$($_.OperationalStatus)" -eq 'Up' -and "$($_.NetworkInterfaceType)" -notin 'Loopback', 'Tunnel' -and $_.GetIPProperties().GatewayAddresses.Count }).Count -gt 0
}

# The name Windows itself looks up to find out whether it is online.
function Test-CsNameLookup([string]$Name = 'dns.msftncsi.com') {
    $task = [System.Net.Dns]::GetHostAddressesAsync($Name)
    try { $task.Wait(8000) -and $task.Result.Count -gt 0 } catch { $false }
}

function Get-CsNetworkHealth {
    if (-not (Test-CsNetworkUp)) { New-CsCheck 'Network' 'fail' 'no connection with a gateway'; New-CsCheck 'DNS' 'skip' 'no network'; return }
    New-CsCheck 'Network' 'ok' 'connected'
    if (Test-CsNameLookup) { New-CsCheck 'DNS' 'ok' 'names are resolved' } else { New-CsCheck 'DNS' 'fail' 'names are not resolved: check the DNS server of the adapter' }
}

function Get-CsDeviceHealth {
    $count = Get-CsPlatformState 'PlaybackDevices'
    if ($null -eq $count) { New-CsCheck 'Audio' 'skip' 'not readable' }
    elseif ($count) { New-CsCheck 'Audio' 'ok' "$count playback device(s)" }
    else { New-CsCheck 'Audio' 'fail' 'no active playback device' }

    $gpus = @(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue | Where-Object { Test-CsMatch "$($_.PNPDeviceID)" '^PCI\\' })
    $bad = @($gpus | Where-Object { $_.ConfigManagerErrorCode -notin 0, 22 })   # 22: switched off by the user, for example the graphics inside the CPU
    if (-not $gpus.Count) { New-CsCheck 'Graphics driver' 'warn' 'no graphics card found' }
    elseif ($bad.Count) { New-CsCheck 'Graphics driver' 'fail' "$(($bad | ForEach-Object { "$($_.Name): error $($_.ConfigManagerErrorCode)" }) -join ', '). Install the driver again" }
    elseif (-not @($gpus | Where-Object { $_.ConfigManagerErrorCode -eq 0 }).Count) { New-CsCheck 'Graphics driver' 'fail' 'every graphics card is switched off' }
    else { New-CsCheck 'Graphics driver' 'ok' 'no error' }

    try {
        # 22 switched off by the user, 45 not connected.
        $problems = @(Get-CsProblemDevices | Where-Object { $_.Code -notin 22, 45 })
        if (-not $problems.Count) { New-CsCheck 'Devices' 'ok' 'no device reports a problem' }
        else {
            $names = @($problems | Select-Object -First 6 | ForEach-Object { "$(Get-CsDeviceLabel $_.Id) (code $($_.Code))" })
            New-CsCheck 'Devices' 'warn' "$($problems.Count) with a problem: $($names -join ', '). See Device Manager"
        }
    } catch { New-CsCheck 'Devices' 'skip' "not readable ($(Get-CsErrorText $_))" }
}

# Asks the Windows Update agent for its list of update services. That works only when the service can start.
function Test-CsUpdateAgent {
    $manager = New-Object -ComObject Microsoft.Update.ServiceManager
    $manager.Services.Count -gt 0
}

function Get-CsWindowsHealth($C) {
    try {
        if (Test-CsUpdateAgent) { New-CsCheck 'Windows Update agent' 'ok' 'answers' } else { New-CsCheck 'Windows Update agent' 'fail' 'knows no update service' }
    } catch { New-CsCheck 'Windows Update agent' 'fail' "does not answer ($(Get-CsErrorText $_))" }

    $cbs = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Component Based Servicing'
    if ((Test-Path -LiteralPath "$cbs\RebootPending") -or (Test-Path -LiteralPath "$cbs\RebootInProgress")) { New-CsCheck 'Component store' 'warn' 'Windows waits for a restart to finish an update or a feature change' }
    else { New-CsCheck 'Component store' 'ok' 'no restart pending' }

    $free = [math]::Round((New-Object System.IO.DriveInfo $env:SystemDrive).AvailableFreeSpace / 1GB, 1)
    $min = $C.FACEIT.Health.MinFreeGB
    New-CsCheck 'Free space' $(if ($free -lt $min) { 'warn' } else { 'ok' }) "$(Format-CsNumber $free) GB on the Windows drive$(if ($free -lt $min) { ": less than $min GB, updates may fail" })"
    New-CsCheck 'System files' 'skip' 'not checked here. If something does not work: "DISM /Online /Cleanup-Image /RestoreHealth", then "sfc /scannow" (administrator)'
}

function Format-CsNumber([double]$Value) { $Value.ToString('0.#', [Globalization.CultureInfo]::InvariantCulture) }

# Errors that matter for a gaming PC since the last start. Only counts and event numbers: event texts can hold names.
function Get-CsEventHealth($C, [datetime]$Since) {
    foreach ($e in $C.FACEIT.Health.Events) {
        $found = @()
        try { $found = @(Get-WinEvent -FilterHashtable @{ LogName = 'System'; ProviderName = $e.Provider; Level = $e.Levels; StartTime = $Since } -MaxEvents 200 -ErrorAction Stop) }
        catch {
            # No such event is the good answer, and it comes as an error.
            if ($_.FullyQualifiedErrorId -notlike 'NoMatchingEventsFound*' -and $_.FullyQualifiedErrorId -notlike 'NoMatchingProvidersFound*') { New-CsCheck "Events: $($e.Provider)" 'skip' 'not readable'; continue }
        }
        if ($found.Count) {
            $ids = @($found | Group-Object Id | Sort-Object Count -Descending | Select-Object -First 4 | ForEach-Object { "$($_.Name) x$($_.Count)" })
            New-CsCheck "Events: $($e.Provider)" 'warn' "$($found.Count) since the last start (event $($ids -join ', ')): $($e.Meaning)"
        } else { New-CsCheck "Events: $($e.Provider)" 'ok' 'none since the last start' }
    }
}

# ---------------------------------------------------------------- backups and drift
# True when the setting has its old value again, $false when the change is still there, $null when it cannot be compared.
function Test-CsReverted([string]$List, $Entry) {
    switch ($List) {
        'Registry' {
            $now = Get-CsRegState $Entry.Path $Entry.Name
            if ($Entry.Existed) { return Test-CsRegSame $now $Entry.Kind $Entry.Value }
            return -not $now.Existed
        }
        'TcpRegistry' { return Test-CsRegSame (Get-CsRegState $Entry.Path $Entry.Name) $Entry.Kind $Entry.Value }   # this change deleted it
        'NicDns' { if (Get-Command Test-CsDnsSame -ErrorAction SilentlyContinue) { return Test-CsDnsSame "$($Entry.Guid)" $Entry.IPv4 $Entry.IPv6 } }
        'Services' {
            $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($Entry.Name)"
            $start = Get-CsRegValue $key 'Start'
            if ($null -eq $start) { return $null }
            return $start -ne 4 -or ($Entry.UserTemplate -and (Get-CsRegValue $key 'UserServiceFlags') -ne 0)
        }
        'Tasks' {
            $task = Get-CsIfExists { Get-ScheduledTask -TaskPath $Entry.Path -TaskName $Entry.Name -ErrorAction Stop }
            if (-not $task) { return $null }
            return "$($task.State)" -ne 'Disabled'
        }
        'NicProps' {
            $adapter = Get-CsEntryAdapter $Entry
            if (-not $adapter) { return $null }
            $prop = Get-CsIfExists { Get-NetAdapterAdvancedProperty -Name $adapter.Name -RegistryKeyword $Entry.Keyword -ErrorAction Stop } | Select-Object -First 1
            if (-not $prop) { return $null }
            return "$(@($prop.RegistryValue)[0])" -eq "$($Entry.Value)"
        }
    }
    $null
}

# What this tool changed and something else has put back since, usually a feature update. Reads the open backups: the
# newest entry of every setting counts. Returns Reverted (texts), Compared and NotCompared (numbers).
function Get-CsDrift([object[]]$Backups, $Catalog) {
    $me = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $seen = @{}; $reverted = New-Object System.Collections.ArrayList; $compared = 0; $other = 0
    foreach ($b in $Backups) {   # newest first
        $foreign = $b.PSObject.Properties['User'] -and "$($b.User)" -ne $me
        foreach ($list in $script:ChangeTypes.Keys) {
            $entries = @(Get-CsBackupEntries $b $list); [array]::Reverse($entries)
            foreach ($e in $entries) {
                $key = "$list|$(Get-CsEntryKey $list $e)"
                if ($seen.ContainsKey($key)) { continue }
                $seen[$key] = $true
                if (-not (Test-CsRestoreEntry $list $e $Catalog)) { continue }
                $back = $null
                if (-not ($foreign -and $list -eq 'Registry' -and "$($e.Path)" -like 'HKCU:*')) {
                    try { $back = Test-CsReverted $list $e } catch { Write-Verbose "$key not compared: $($_.Exception.Message)" }
                }
                if ($null -eq $back) { $other++ } else { $compared++; if ($back) { [void]$reverted.Add((Get-CsEntryText $list $e)) } }
            }
        }
    }
    [pscustomobject]@{ Reverted = @($reverted); Compared = $compared; NotCompared = $other }
}

# Checks about the backups, and the drift they show.
function Get-CsBackupHealth($C, [datetime]$Boot) {
    if (-not (Test-Path -LiteralPath $script:BackupDir)) { return New-CsCheck 'Backups' 'ok' 'none: nothing has been changed on this PC' }
    try { $files = @(Get-ChildItem -LiteralPath $script:BackupDir -Filter 'backup-*.json' -ErrorAction Stop | Where-Object { $_.Extension -eq '.json' } | Sort-Object Name -Descending) }
    catch { return New-CsCheck 'Backups' 'skip' 'the backup folder can only be read by an administrator' }
    if (-not $files.Count) { return New-CsCheck 'Backups' 'ok' 'no open backup: everything has been restored' }

    $good = New-Object System.Collections.ArrayList; $bad = @()
    foreach ($f in $files) {
        try {
            if (-not (Test-CsTrustedFile $f.FullName)) { throw 'other people can change it' }
            [void]$good.Add((Read-CsBackup $f.FullName))
        } catch { $bad += "$($f.Name): $(Get-CsErrorText $_)" }
    }
    if ($bad.Count) { New-CsCheck 'Backups' 'fail' "$($bad.Count) of $($files.Count) cannot be used by Restore: $($bad -join '; ')" }
    else { New-CsCheck 'Backups' 'ok' "$($files.Count) run(s) can be undone with Restore" }
    if (-not $good.Count) { return }

    $created = [datetime]::MinValue
    if ([datetime]::TryParse("$(Format-CsDate (Get-CsProp $good[0] 'Created') 's')", [Globalization.CultureInfo]::InvariantCulture, 'None', [ref]$created) -and $created -gt $Boot) {
        New-CsCheck 'Restart' 'warn' 'Windows has not been restarted since the last run: some changes are not active yet, so run this again afterwards'
    }
    $drift = Get-CsDrift $good.ToArray() $C
    $rest = if ($drift.NotCompared) { ", $($drift.NotCompared) could not be compared" } else { '' }
    if ($drift.Reverted.Count) {
        $first = @($drift.Reverted | Select-Object -First 8) -join ', '
        New-CsCheck 'Changes put back by Windows' 'warn' "$($drift.Reverted.Count) of $($drift.Compared): $first$(if ($drift.Reverted.Count -gt 8) { ' ...' }). Run Preview to see what a new run would change$rest"
    } else { New-CsCheck 'Changes put back by Windows' 'ok' "none of $($drift.Compared)$rest" }
}

function Get-CsHealth {
    <# Health of this PC as one object: FACEIT checks, then everything else. Verdict: healthy or problems. Read-only. #>
    [CmdletBinding()] param()
    $script:HwCache = @{}
    $c = Get-CsCatalog
    $admin = [bool](Test-CsAdmin)
    $boot = try { (Get-CimInstance Win32_OperatingSystem -ErrorAction Stop).LastBootUpTime } catch { (Get-Date).AddDays(-1) }
    $faceit = @(Get-CsFaceitChecks $c $admin)
    $system = @(foreach ($group in @{ Name = 'Essential services'; Run = { Get-CsServiceHealth $c } }, @{ Name = 'Network'; Run = { Get-CsNetworkHealth } }, @{ Name = 'Devices'; Run = { Get-CsDeviceHealth } },
                @{ Name = 'Windows'; Run = { Get-CsWindowsHealth $c } }, @{ Name = 'Events'; Run = { Get-CsEventHealth $c $boot } }, @{ Name = 'Backups'; Run = { Get-CsBackupHealth $c $boot } }) {
            try { & $group.Run } catch { New-CsCheck $group.Name 'warn' "could not be checked ($(Get-CsErrorText $_))" }
        })
    [pscustomobject]@{
        Tool = $script:ToolName; ToolVersion = $c.Version; Created = Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm:ss'; Elevated = $admin
        LastBoot = Format-CsDate $boot 'yyyy-MM-dd HH:mm:ss'; Faceit = $faceit; System = $system
        Verdict = $(if (@(@($faceit) + $system | Where-Object { $_.Status -eq 'fail' }).Count) { 'problems' } else { 'healthy' })
    }
}

function Show-CsHealth($Report) {
    <# Prints a report from Get-CsHealth. #>
    Write-Step 'FACEIT readiness'
    foreach ($x in $Report.Faceit) { Show-CsCheck $x }
    Write-Step "System (started $($Report.LastBoot))"
    foreach ($x in $Report.System) { Show-CsCheck $x }
    $all = @($Report.Faceit) + $Report.System
    $fail = @($all | Where-Object { $_.Status -eq 'fail' }).Count; $warn = @($all | Where-Object { $_.Status -eq 'warn' }).Count
    if ($fail) { Write-Host "`n  $fail problem(s), $warn warning(s). If they came with a run of this tool: scripts\Restore.ps1" -ForegroundColor Red }
    else { Write-Host "`n  No problem found, $warn warning(s)." -ForegroundColor Green }
    if (-not $Report.Elevated) { Write-Host '  Not everything can be read without administrator rights.' -ForegroundColor DarkGray }
}
