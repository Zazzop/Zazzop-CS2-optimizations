# State of the configuration: a readable record, to see what changed between two points in time. "cs2opt windows snapshot"
# stores and compares it.
#  * Read-only, and only for people. Restore never uses it: Restore works with the backups in ProgramData, which only
#    administrators can write to. A file in the user's own folder must not decide what is written to the system.
#  * No computer or user name, SID, MAC or IP address in it.
#  * A section that cannot be read is null with a reason. It is never reported as empty.

$script:ProcessorPowerGroup = '54533251-82be-4824-96c1-47b60b740d00'
$script:DnsNames = @{
    '1.1.1.1' = 'Cloudflare'; '1.0.0.1' = 'Cloudflare'; '2606:4700:4700::1111' = 'Cloudflare'; '2606:4700:4700::1001' = 'Cloudflare'
    '8.8.8.8' = 'Google'; '8.8.4.4' = 'Google'; '2001:4860:4860::8888' = 'Google'; '2001:4860:4860::8844' = 'Google'
    '9.9.9.9' = 'Quad9'; '149.112.112.112' = 'Quad9'; '2620:fe::fe' = 'Quad9'; '2620:fe::9' = 'Quad9'
    '208.67.222.222' = 'OpenDNS'; '208.67.220.220' = 'OpenDNS'; '2620:119:35::35' = 'OpenDNS'; '2620:119:53::53' = 'OpenDNS'
    '94.140.14.14' = 'AdGuard'; '94.140.15.15' = 'AdGuard'; '2a10:50c0::ad1:ff' = 'AdGuard'; '2a10:50c0::ad2:ff' = 'AdGuard'
}

# Account and computer names can be part of paths, task names and error messages.
function Hide-CsPersonal([string]$Text) {
    $flags = [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant'
    $t = [regex]::Replace($Text, 'S-1-\d+(-\d+)+', '<SID>', $flags)
    if ($env:USERPROFILE) { $t = [regex]::Replace($t, [regex]::Escape($env:USERPROFILE), '%USERPROFILE%', $flags) }
    foreach ($name in $env:USERNAME, $env:COMPUTERNAME) {
        if ("$name".Length -ge 3) { $t = [regex]::Replace($t, "(?<![\w])$([regex]::Escape($name))(?![\w])", '<name>', $flags) }
    }
    $t
}

# Adds one line to a section. Two things with the same name both stay visible.
function Add-CsStateValue($Section, [string]$Key, [string]$Value) {
    $k = Hide-CsPersonal $Key
    if (-not $k) { return }
    $n = 1; $free = $k
    while ($Section.Contains($free)) { $n++; $free = "$k (#$n)" }
    $Section[$free] = Hide-CsPersonal $Value
}

# From the registry: the start type is a number there, and drivers and the copies per signed-in user can be told apart by Type.
function Get-CsStateServices($Section) {
    $names = @{ 0 = 'Boot'; 1 = 'System'; 2 = 'Automatic'; 3 = 'Manual'; 4 = 'Disabled' }
    foreach ($key in Get-ChildItem -LiteralPath 'HKLM:\SYSTEM\CurrentControlSet\Services' -ErrorAction SilentlyContinue | Sort-Object PSChildName) {
        $type = $key.GetValue('Type'); $start = $key.GetValue('Start')
        if ($type -isnot [int] -or $start -isnot [int] -or -not ($type -band 0x30) -or ($type -band 0x80)) { continue }
        $text = if ($names.ContainsKey($start)) { $names[$start] } else { "$start" }
        if ($start -eq 2 -and $key.GetValue('DelayedAutostart') -eq 1) { $text += ' (delayed)' }
        if ($type -band 0x40) { $text += $(if ($key.GetValue('UserServiceFlags') -eq 0) { ', per user: off' } else { ', per user: on' }) }
        Add-CsStateValue $Section $key.PSChildName $text
    }
}

# Ready and Running are both "enabled": which one it is changes from minute to minute.
function Get-CsStateTasks($Section) {
    $all = @(Get-ScheduledTask -ErrorAction Stop | Sort-Object TaskPath, TaskName)
    if (-not $all.Count) { throw 'Windows returned no scheduled tasks' }
    foreach ($t in $all) { Add-CsStateValue $Section "$($t.TaskPath)$($t.TaskName)" $(if ("$($t.State)" -eq 'Disabled') { 'disabled' } else { 'enabled' }) }
}

function Get-CsStateStartup($Section) {
    foreach ($e in @(Get-CsStartupEntries | Sort-Object Name)) {
        Add-CsStateValue $Section "$($e.Name) ($(if ("$($e.Approved)" -like 'HKCU:*') { 'this user' } else { 'all users' }))" $(if ($e.Off) { 'off' } else { 'on' })
    }
}

function Get-CsStateRegistry($Section, $Catalog) {
    foreach ($id in @(Get-CsCatalogRegistry $Catalog | Sort-Object -Unique)) {
        $path, $name = $id -split '\|', 2
        $s = Get-CsRegState $path $name
        Add-CsStateValue $Section "$path\$name" $(if ($s.Existed) { Get-CsRegText $s.Kind $s.Value } else { 'not set' })
    }
}

# Without -AllProperties: that also lists what the driver keeps for itself, such as Wi-Fi keys and serial numbers.
# NetworkAddress is a MAC address set by hand: only whether there is one.
function Get-CsStateAdapters($Section) {
    foreach ($a in @(Get-CsPhysicalAdapters | Sort-Object InterfaceDescription)) {
        $who = "$($a.InterfaceDescription)"
        foreach ($p in @(Get-NetAdapterAdvancedProperty -Name $a.Name -ErrorAction SilentlyContinue | Where-Object { $_.RegistryKeyword } | Sort-Object RegistryKeyword)) {
            $value = "$(@($p.RegistryValue) -join ',')"
            if ("$($p.RegistryKeyword)" -like '*NetworkAddress*') { $value = if ($value) { 'set' } else { 'not set' } }
            Add-CsStateValue $Section "${who}: $($p.RegistryKeyword)" (Hide-CsAddress $value)
        }
        foreach ($b in @(Get-NetAdapterBinding -Name $a.Name -ErrorAction SilentlyContinue | Sort-Object ComponentID)) { Add-CsStateValue $Section "${who}: binding $($b.ComponentID)" $(if ($b.Enabled) { 'on' } else { 'off' }) }
    }
}

function Hide-CsAddress([string]$Text) {
    $t = $Text -replace '\b(?:[0-9A-Fa-f]{2}[:-]){5}[0-9A-Fa-f]{2}\b', '<address>' -replace '\b[0-9A-Fa-f]{12}\b', '<address>'
    $t -replace '\b\d{1,3}(?:\.\d{1,3}){3}\b', '<address>'
}

# NameServer is what was set by hand. Servers that came from the router are in another value.
function ConvertTo-CsDnsText([string]$NameServer) {
    $list = @($NameServer -split '[,\s]+' | Where-Object { $_ })
    if (-not $list.Count) { return 'automatic' }
    @($list | ForEach-Object { if ($script:DnsNames.ContainsKey($_)) { $script:DnsNames[$_] } else { 'custom' } } | Select-Object -Unique) -join ' + '
}

function Get-CsStateDns($Section) {
    foreach ($a in @(Get-CsPhysicalAdapters | Sort-Object InterfaceDescription)) {
        foreach ($ip in @(@('IPv4', 'Tcpip'), @('IPv6', 'Tcpip6'))) {
            $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($ip[1])\Parameters\Interfaces\$($a.InterfaceGuid)"
            Add-CsStateValue $Section "$($a.InterfaceDescription): $($ip[0])" (ConvertTo-CsDnsText "$(Get-CsRegValue $key 'NameServer')")
        }
    }
}

# powercfg translates its texts, but not the GUIDs and hexadecimal numbers. The last two numbers of a setting are the values
# on mains and on battery; the ones before them are its limits. Returns "<setting GUID>" -> "ac dc".
function ConvertFrom-CsPowerCfg([string[]]$Lines, [string]$Group) {
    $out = [ordered]@{}; $current = $null; $numbers = @()
    foreach ($line in @($Lines) + '00000000-0000-0000-0000-000000000000') {
        $guid = [regex]::Match($line, '[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}')
        if ($guid.Success) {
            if ($current -and $numbers.Count -ge 2) { $out[$current] = "$($numbers[-2]) $($numbers[-1])" }
            $current = $guid.Value.ToLowerInvariant(); $numbers = @()
            if ($current -eq $Group) { $current = $null }
        } else {
            $hex = [regex]::Match($line, '0x([0-9a-fA-F]{8})\s*$')
            if ($hex.Success) { $numbers += [Convert]::ToUInt32($hex.Groups[1].Value, 16) }
        }
    }
    $out
}

function Get-CsStatePower($Section) {
    $plan = "$(Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes' 'ActivePowerScheme')"
    if (-not $plan) { throw 'Windows names no active power plan' }
    Add-CsStateValue $Section 'active plan' $plan
    $lines = @(Invoke-CsNative (Join-Path $env:SystemRoot 'System32\powercfg.exe') @('/qh', $plan, $script:ProcessorPowerGroup))
    $settings = ConvertFrom-CsPowerCfg $lines $script:ProcessorPowerGroup
    foreach ($k in $settings.Keys) { $ac, $dc = $settings[$k] -split ' '; Add-CsStateValue $Section "processor $k" "$ac on mains, $dc on battery" }
}

# Without versions: Store apps update themselves, and that would hide what matters.
function Get-CsStateApps($Section) {
    foreach ($n in @(Get-AppxPackage -ErrorAction Stop | Where-Object { -not $_.IsFramework } | ForEach-Object { $_.Name } | Sort-Object -Unique)) { Add-CsStateValue $Section $n 'installed' }
}

function Get-CsStateFeatures($Section) {
    if (-not (Test-CsAdmin)) { throw 'needs administrator rights' }
    foreach ($f in @(Get-WindowsOptionalFeature -Online -ErrorAction Stop | Sort-Object FeatureName)) { Add-CsStateValue $Section $f.FeatureName "$($f.State)" }
}

function Get-CsState {
    <# The configuration as it is now: named sections of "what -> value". Read-only. #>
    [CmdletBinding()] param()
    $script:HwCache = @{}
    $catalog = Get-CsCatalog
    $sections = [ordered]@{}; $missing = [ordered]@{}
    foreach ($s in 'Services', 'Tasks', 'Startup', 'Registry', 'Adapters', 'Dns', 'Power', 'Apps', 'Features') {
        $values = [ordered]@{}
        try {
            & "Get-CsState$s" $values $catalog
            $sections[$s] = [pscustomobject]$values
        } catch { $sections[$s] = $null; $missing[$s] = Hide-CsPersonal (Get-CsErrorText $_) }
    }
    $cv = Get-Item 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion'
    [pscustomobject]@{
        ToolVersion = $catalog.Version; Created = Format-CsDate (Get-Date) 'yyyy-MM-dd HH:mm:ss'
        Windows = "$($cv.GetValue('CurrentBuildNumber')).$($cv.GetValue('UBR'))"; Sections = [pscustomobject]$sections; Missing = [pscustomobject]$missing
    }
}
