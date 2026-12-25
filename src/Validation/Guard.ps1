# The FACEIT guard has a veto over every change of every module. Its rules are data: modules\FACEIT\FACEIT.psd1,
# so they can be updated without touching code. The engine asks it before a change is even listed in the backup.
# It fails closed: a change it cannot judge is blocked, and so is every change when the rules themselves are damaged.

$script:GuardChecked  = $null   # the rules that were checked last, and what is wrong with them
$script:GuardProblems = @()
$script:GuardRegex    = @{}
$script:RxOptions     = [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant'

# True when the text matches one of the patterns. -Wildcard: they are names with "*" and must match as a whole.
# Never -match here: on a Turkish Windows it treats I and i as different letters, even inside [A-Z] and [^x].
function Test-CsAnyMatch([string]$Text, [string[]]$Patterns, [switch]$Wildcard) {
    if (-not $Patterns) { return $false }
    $key = "$Wildcard $($Patterns -join "`n")"
    if (-not $script:GuardRegex.ContainsKey($key)) {
        $parts = foreach ($p in $Patterns) { if ($Wildcard) { '\A' + [regex]::Escape($p).Replace('\*', '.*') + '\z' } else { "(?:$p)" } }
        $script:GuardRegex[$key] = [regex]::new(($parts -join '|'), $script:RxOptions)
    }
    $script:GuardRegex[$key].IsMatch($Text)
}

# All texts inside a value, whatever shape it has: strings, numbers, lists, tables and objects.
function Get-CsGuardTexts($Value, [int]$Depth = 0) {
    if ($null -eq $Value) { return }
    if ($Depth -gt 6) { throw 'nested too deeply' }
    if ($Value -is [string] -or $Value -is [ValueType]) { return "$Value" }
    if ($Value -is [System.Collections.IDictionary]) { foreach ($k in @($Value.Keys)) { "$k"; Get-CsGuardTexts $Value[$k] ($Depth + 1) }; return }
    if ($Value -is [System.Collections.IEnumerable]) { foreach ($v in $Value) { Get-CsGuardTexts $v ($Depth + 1) }; return }
    if ($Value -is [System.Management.Automation.PSCustomObject]) { foreach ($p in $Value.PSObject.Properties) { $p.Name; Get-CsGuardTexts $p.Value ($Depth + 1) }; return }
    "$Value"
}

# Registry path in the one form that can be judged: HKLM:\SOFTWARE\..., HKLM:\SYSTEM\CurrentControlSet\... or HKCU:\...
# Windows itself also accepts doubled or trailing backslashes, and ControlSet001 is the same key as CurrentControlSet.
# A path that uses such a second spelling has no honest reason to exist here, so it is refused instead of translated.
function Test-CsPlainRegistryPath([string]$Path) {
    (Test-CsMatch $Path '^(HKLM:\\SOFTWARE|HKLM:\\SYSTEM\\CurrentControlSet|HKCU:)(\\[^\\]+)+\z') -and
    -not (Test-CsMatch $Path '[^\x20-\x7E]|[/*?]') -and
    -not @($Path -split '\\' | Where-Object { $_ -ne $_.Trim() -or $_ -in '.', '..' }).Count
}

# Judges a service by its name alone.
function Get-CsServiceNameReason([string]$Name, $Guard) {
    if (-not $Name.Trim()) { return 'the service has no name' }
    if ($Name -ne $Name.Trim() -or (Test-CsMatch $Name '[^\x20-\x7E]|[\\/*?"<>|]')) { return "'$Name' is not a plain service name" }
    foreach ($n in @($Name, ($Name -replace '_[0-9A-Fa-f]{4,}\z', '') | Select-Object -Unique)) {   # WpnUserService_1a2b3 is a copy of WpnUserService
        if ($Guard.ProtectedServices -contains $n) { return "$Name is a protected service" }
        if (Test-CsAnyMatch $n $Guard.ProtectedServicePatterns) { return "$Name belongs to FACEIT, Steam or a protected component" }
    }
    if (Test-CsAnyMatch $Name $Guard.ProtectedDrivers -Wildcard) { return "$Name is a protected driver" }
}

# What FACEIT and Steam need to start, read from this PC.
function Get-CsAntiCheatDependencies {
    if (-not $script:HwCache.ContainsKey('_AntiCheatNeeds')) {
        $script:HwCache['_AntiCheatNeeds'] = @(foreach ($n in 'FACEITService', 'FACEIT', 'Steam Client Service') {
                Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Services\$n" 'DependOnService' | ForEach-Object { $_ } | Where-Object { $_ } })
    }
    $script:HwCache['_AntiCheatNeeds']
}

# Name rules, then what this PC says about it: a driver is never disabled, and neither is anything FACEIT depends on.
function Get-CsServiceReason([string]$Name, $Guard) {
    $why = Get-CsServiceNameReason $Name $Guard
    if ($why) { return $why }
    $type = Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Services\$Name" 'Type'
    if ($null -ne $type -and ([int]$type -band 0x0F)) { return "$Name is a driver, not a service" }
    if (@(Get-CsAntiCheatDependencies) -contains $Name) { return "FACEIT or Steam depends on $Name" }
}

# -NameOnly: without looking at this PC.
function Get-CsRegistryReason($Entry, $Guard, [switch]$NameOnly) {
    $path = "$($Entry.Path)"; $name = $Entry.Name
    if ($null -eq $name -or (Test-CsMatch "$name" '[\x00-\x1F]')) { return 'the registry value has no plain name' }
    if (-not (Test-CsPlainRegistryPath $path)) { return "$path is not a plain path below HKLM:\SOFTWARE, HKLM:\SYSTEM\CurrentControlSet or HKCU:" }
    $full = [regex]::Replace("$path\$name", '\\WOW6432Node(?=\\)', '', $script:RxOptions)
    if (Test-CsAnyMatch $full $Guard.ForbiddenRegistry) { return "$full is security, boot or anti-cheat configuration" }
    if (Test-CsAnyMatch $full $Guard.ForbiddenPower) { return "$full is a power setting that is never changed" }
    # A service key: the same rules as for a change of type Services, and nothing else about the service may change.
    $m = [regex]::Match($path, '^HKLM:\\SYSTEM\\CurrentControlSet\\Services(\\([^\\]+)(\\.+)?)?\z', $script:RxOptions)
    if ($m.Success) {
        $service = $m.Groups[2].Value; $below = $m.Groups[3].Value
        $why = Get-CsServiceNameReason $service $Guard
        # Tcpip, NetBT and others are drivers with ordinary settings below them. Only the service itself is protected there.
        if ($why -and -not ($below -and $why.EndsWith('is a protected driver'))) { return $why }
        if (-not $below) {
            if ($name -notin 'Start', 'DelayedAutostart', 'UserServiceFlags') { return "$name of service $service is never changed" }
            if (-not $NameOnly) { return Get-CsServiceReason $service $Guard }
        } elseif (Test-CsMatch "$below\" '^\\(Security|TriggerInfo)\\') { return "$full decides who may start the service, and when" }
    }
}

function Get-CsTaskReason($Entry, $Guard) {
    $full = "$($Entry.Path)$($Entry.Name)"
    # Disable-ScheduledTask accepts wildcards: "*" would be every task in the folder.
    if (-not (Test-CsMatch $full '^(\\[^\\/*?\[\]\x00-\x1F]+)+\z')) { return "'$full' is not the plain path of one task" }
    if (Test-CsAnyMatch $full $Guard.ForbiddenTasks) { return "$full is a protected task" }
}

# The name in a feature or capability entry, which is the name itself or an object that holds it.
function Get-CsEntryName($Entry) { if ($Entry -is [string]) { $Entry } elseif ($Entry.PSObject.Properties['Name']) { "$($Entry.Name)" } else { '' } }

# The rules of one type. Nothing: no objection.
function Get-CsRuleReason([string]$Type, $Entry, $New, $Guard, [switch]$NameOnly) {
    switch ($Type) {
        'Services'     { if ($NameOnly) { Get-CsServiceNameReason "$($Entry.Name)" $Guard } else { Get-CsServiceReason "$($Entry.Name)" $Guard } }
        { $_ -in 'Registry', 'TcpRegistry' } { Get-CsRegistryReason $Entry $Guard -NameOnly:$NameOnly }
        'Tasks'        { Get-CsTaskReason $Entry $Guard }
        'Features'     { if ($Guard.AllowedFeatures -notcontains (Get-CsEntryName $Entry)) { "Windows feature $(Get-CsEntryName $Entry) is not on the allowed list" } }
        'Capabilities' {
            $name = Get-CsEntryName $Entry
            if ($Guard.AllowedCapabilities -notcontains ($name -split '~')[0]) { "Windows capability $name is not on the allowed list" }
        }
        'NicProps'     {
            if (-not "$($Entry.Keyword)") { 'the adapter setting has no keyword' }
            elseif ("$($Entry.Adapter)" -match '[*?]') { 'an adapter name with a wildcard would be every adapter' }
            elseif (Test-CsAnyMatch "$($Entry.Keyword)" $Guard.ForbiddenNicKeywords) { "$($Entry.Keyword) says what this adapter is" }
        }
        'NicPower'     { if ("$($Entry.Adapter)" -match '[*?]') { 'an adapter name with a wildcard would be every adapter' } }
        'NicBindings'  {
            $id = "$($Entry.ComponentID)"
            if ("$($Entry.Adapter)" -match '[*?]' -or -not (Test-CsMatch $id '^[\w.-]+\z')) { return 'the adapter or the component is not a plain name' }
            if (-not (Test-CsMatch $id '^ms_')) { return "$id is not part of Windows (a VPN or antivirus?)" }
            if (Test-CsAnyMatch $id $Guard.ForbiddenNicBindings) { return "$id carries the internet connection or the firewall" }
        }
        'QosPolicies'  { if ($Guard.AllowedQosPolicies -notcontains "$Entry") { "QoS policy $Entry is not one of this tool" } }
        'Defender'     {
            $value = "$($Entry.Value)"
            if ("$($Entry.Type)" -ne 'Path') { return "Defender: only a folder may be excluded, not '$($Entry.Type)'" }
            if ($value -match '[/*?%]|\\\.{1,2}(\\|\z)' -or -not (Test-CsAnyMatch $value $Guard.AllowedExclusions)) { return "Defender must keep scanning $value" }
        }
        'NicDns'       {
            if ("$($Entry.Adapter)" -match '[*?]') { return 'an adapter name with a wildcard would be every adapter' }
            if ($null -eq $New) { return 'it does not say which name servers' }
            foreach ($t in @(Get-CsGuardTexts $New.IPv4) + @(Get-CsGuardTexts $New.IPv6)) {
                $ip = $null
                if (-not (Test-CsMatch $t '^[0-9a-f:.]+(%[0-9]+)?\z') -or -not [System.Net.IPAddress]::TryParse($t, [ref]$ip)) { return "'$t' is not an address" }
                if ($ip.IsIPv6Multicast -or $ip.Equals([System.Net.IPAddress]::IPv6Any) -or ($ip.GetAddressBytes().Count -eq 4 -and ($ip.GetAddressBytes()[0] -eq 0 -or $ip.GetAddressBytes()[0] -ge 224))) { return "$t cannot be a name server" }
            }
        }
        { $_ -in 'PowerPlans', 'PowerValues', 'PowerActive' } {
            if ($Type -eq 'PowerActive') { if (-not (Test-CsMatch "$New" '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}\z')) { return 'it does not say which power plan' } }
            elseif ($Guard.WritablePowerPlans -notcontains "$($Entry.Plan)") { return "power plan $($Entry.Plan) does not belong to this tool" }
            $forbidden = @($Guard.ForbiddenPower -replace '-', '')   # GUIDs come with and without dashes and braces
            foreach ($t in @(Get-CsGuardTexts $Entry) + @(Get-CsGuardTexts $New)) {
                if (Test-CsAnyMatch ($t -replace '[-{}()]', '') $forbidden) { return "power setting $t is never changed (processor idle states and cores stay on)" }
            }
        }
    }
}

# The user may enter any name server, but a provider this project offers by name must be a known one: whoever answers DNS
# decides where Steam, FACEIT and Windows Update connect to.
function Get-CsDnsProviderReason($Catalog, $Guard) {
    $dns = if ($Catalog.ContainsKey('Network') -and $Catalog.Network.ContainsKey('Dns')) { $Catalog.Network.Dns } else { return }
    foreach ($p in @($dns.Providers | Where-Object { $_ })) {
        foreach ($t in @($p.IPv4) + @($p.IPv6)) { if ($t -and $Guard.AllowedDns -notcontains $t) { return "$t ($($p.Name)) in modules\Network\Network.psd1 is not a known name server" } }
    }
}

# Returns why a change is not allowed, or nothing when it is.
function Get-CsBlockReason($Change, $Catalog) {
    try {
        $problems = @(Get-CsGuardProblems $Catalog)
        if ($problems.Count) { return "the rules in modules\FACEIT\FACEIT.psd1 are damaged ($($problems[0]))" }
        $g = $Catalog.FACEIT.Guard
        if ($null -eq $Change -or $null -eq $Change.Entry -or -not "$($Change.List)") { return 'the change does not say what it changes' }
        if ($g.BlockedTypes -contains $Change.List) { return "changes of type $($Change.List) are not allowed" }
        if ($g.AllowedTypes -notcontains $Change.List) { return "the guard does not know changes of type $($Change.List)" }
        if ($Change.List -eq 'NicDns') { $why = Get-CsDnsProviderReason $Catalog $g; if ($why) { return $why } }
        return Get-CsRuleReason $Change.List $Change.Entry $Change.New $g | Select-Object -First 1
    } catch { return "the guard could not check it ($(Get-CsErrorText $_))" }
}

# True for apps that are never removed, whatever a list says. With damaged rules that is every app.
function Test-CsAppProtected([string]$Name, $Catalog) {
    if (@(Get-CsGuardProblems $Catalog).Count) { return $true }
    Test-CsAppProtectedRule $Name $Catalog.FACEIT.Guard
}

function Test-CsAppProtectedRule([string]$Name, $Guard) {
    if (-not $Name.Trim() -or $Name -match '[*?\[\]]') { return $true }   # a wildcard would remove many apps
    Test-CsAnyMatch $Name $Guard.ProtectedApps -Wildcard
}

# ---------------------------------------------------------------- the rules themselves
# An edited or half-saved FACEIT.psd1 must not switch the protection off without anybody noticing. These samples are in
# code on purpose: rules that let one of them through are not used at all. Adding rules never fails here.
$script:GuardSamples = @{
    Services     = @('FACEIT', 'FACEITService', 'Steam Client Service', 'WinDefend', 'WdNisSvc', 'SecurityHealthService', 'wscsvc', 'mpssvc', 'BFE', 'wuauserv', 'UsoSvc', 'WaaSMedicSvc',
        'TrustedInstaller', 'BITS', 'CryptSvc', 'KeyIso', 'W32Time', 'TBS', 'HvHost', 'Winmgmt', 'RpcSs', 'DcomLaunch', 'PlugPlay', 'EventLog', 'ProfSvc', 'SamSs', 'Schedule', 'Power',
        'Dhcp', 'Dnscache', 'nsi', 'NlaSvc', 'Audiosrv', 'AudioEndpointBuilder', 'WpnUserService_1a2b3', 'WdFilter', 'WdBoot', 'Tcpip', 'disk', 'stornvme', 'Ntfs', 'kbdclass', 'mouclass', 'Tpm', 'hvservice', 'CI')
    Registry     = @(
        'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard|EnableVirtualizationBasedSecurity'
        'HKLM:\SYSTEM\CurrentControlSet\Control\DeviceGuard\Scenarios\HypervisorEnforcedCodeIntegrity|Enabled'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeviceGuard|HypervisorEnforcedCodeIntegrity'
        'HKLM:\SYSTEM\CurrentControlSet\Control\CI\Config|VulnerableDriverBlocklistEnable'
        'HKLM:\SYSTEM\CurrentControlSet\Control\SecureBoot\State|UEFISecureBootEnabled'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Lsa|RunAsPPL'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\kernel|MitigationOptions'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management|FeatureSettingsOverride'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager|BootExecute'
        'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Image File Execution Options\cs2.exe\PerfOptions|CpuPriorityClass'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows Defender|DisableAntiSpyware'
        'HKLM:\SOFTWARE\Microsoft\Windows Defender\Features|TamperProtection'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate\AU|NoAutoUpdate'
        'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate|WUServer'
        'HKLM:\SOFTWARE\Policies\Microsoft\SystemCertificates\AuthRoot|DisableRootAutoUpdate'
        'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\System|EnableLUA'
        'HKLM:\SYSTEM\CurrentControlSet\Services\FACEIT|Start'
        'HKLM:\SYSTEM\CurrentControlSet\Services\WinDefend|Start'
        'HKLM:\SYSTEM\CurrentControlSet\Services\stornvme\Parameters|DmaRemappingCompatible'
        'HKLM:\SYSTEM\CurrentControlSet\Control\Power\PowerSettings\54533251-82be-4824-96c1-47b60b740d00\5d76a2ca-e8c0-402f-a133-2158492d58ad|Attributes')
    Tasks        = @('\Microsoft\Windows\Windows Defender\Windows Defender Scheduled Scan', '\Microsoft\Windows\WindowsUpdate\Scheduled Start', '\Microsoft\Windows\UpdateOrchestrator\Schedule Scan',
        '\Microsoft\Windows\PI\Secure-Boot-Update', '\Microsoft\Windows\Time Synchronization\SynchronizeTime', '\Microsoft\Windows\CertificateServicesClient\SystemTask', '\FACEIT Update')
    Features     = @('Microsoft-Hyper-V-Hypervisor', 'VirtualMachinePlatform', 'Windows-Defender-Default-Definitions', 'NetFx4-AdvSrvs')
    Capabilities = @('Microsoft.Windows.Sense.Client~~~~', 'Microsoft.Windows.Wifi.Client.Realtek~~~~0.0.1.0', 'Language.Basic~~~en-US~0.0.1.0')
    NicProps     = @('NetworkAddress')
    NicBindings  = @('ms_tcpip', 'ms_wfplwf_upper')
    QosPolicies  = @('Company VoIP')
    Defender     = @('C:\', 'C:\Windows', 'C:\Program Files (x86)\Steam')
    NicDns       = @('0.0.0.0', '224.0.0.1', 'example.org')
    TcpRegistry  = @('HKLM:\SYSTEM\CurrentControlSet\Control\CI\Config|VulnerableDriverBlocklistEnable', 'HKLM:\SYSTEM\CurrentControlSet\Services\WinDefend|Start')
    PowerPlans   = @('381b4222-f694-41f0-9685-ff5bb260df2e', '8c5e7fda-e8bf-4a96-9a85-a6e23a8c635c')
    PowerValues  = @('5d76a2ca-e8c0-402f-a133-2158492d58ad', '9943e905-9a30-4ec1-9b99-44dd3b76f7a2')
    Apps         = @('Microsoft.WindowsStore', 'Microsoft.SecHealthUI', 'Microsoft.VCLibs.140.00', 'Microsoft.UI.Xaml.2.8', 'Microsoft.DesktopAppInstaller')
}

function New-CsGuardSample([string]$Type, [string]$Text) {
    switch ($Type) {
        'Services'     { [pscustomobject]@{ Name = $Text } }
        { $_ -in 'Registry', 'TcpRegistry' } { $path, $name = $Text -split '\|', 2; [pscustomobject]@{ Path = $path; Name = $name } }
        'Tasks'        { [pscustomobject]@{ Path = ''; Name = $Text } }
        'NicProps'     { [pscustomobject]@{ Adapter = 'Ethernet'; Keyword = $Text } }
        'NicBindings'  { [pscustomobject]@{ Adapter = 'Ethernet'; ComponentID = $Text } }
        'Defender'     { [pscustomobject]@{ Type = 'Path'; Value = $Text } }
        'PowerPlans'   { [pscustomobject]@{ Plan = $Text } }
        'PowerValues'  { [pscustomobject]@{ Plan = 'f68def3d-5921-4cc4-a535-9e824b43e1b1'; Setting = $Text } }
        default        { $Text }
    }
}

# What is wrong with a set of guard rules. Nothing: they can be used.
function Test-CsGuardData($Faceit) {
    if ($Faceit -isnot [System.Collections.IDictionary] -or -not $Faceit.Contains('Guard') -or $Faceit['Guard'] -isnot [System.Collections.IDictionary]) { return 'Guard is missing' }
    $g = $Faceit['Guard']; $bad = $false
    $lists = @('AllowedTypes', 'BlockedTypes', 'ProtectedServices', 'ProtectedServicePatterns', 'ProtectedDrivers', 'ForbiddenRegistry', 'ForbiddenTasks', 'AllowedFeatures', 'AllowedCapabilities',
        'ForbiddenNicKeywords', 'ForbiddenNicBindings', 'AllowedQosPolicies', 'AllowedExclusions', 'AllowedDns', 'WritablePowerPlans', 'ForbiddenPower', 'ProtectedApps')
    foreach ($k in $lists) {
        if (-not $g.Contains($k) -or $null -eq $g[$k]) { "$k is missing"; $bad = $true; continue }
        if (-not @($g[$k]).Count -and $k -notin 'BlockedTypes', 'AllowedFeatures', 'AllowedCapabilities', 'AllowedExclusions', 'AllowedDns', 'AllowedQosPolicies') { "$k is empty"; $bad = $true }
        if (@($g[$k] | Where-Object { $_ -isnot [string] -or -not $_.Trim() }).Count) { "$k holds something that is not a text"; $bad = $true }
    }
    if ($bad) { return }
    foreach ($k in 'ProtectedServicePatterns', 'ForbiddenRegistry', 'ForbiddenTasks', 'ForbiddenNicKeywords', 'ForbiddenNicBindings', 'AllowedExclusions', 'ForbiddenPower') {
        foreach ($p in $g[$k]) { try { [void][regex]::new($p) } catch { "$k holds a pattern that cannot be read: $p"; $bad = $true } }
    }
    if ($bad) { return }
    foreach ($type in @($script:GuardSamples.Keys | Sort-Object)) {
        foreach ($text in $script:GuardSamples[$type]) {
            $stopped = if ($type -eq 'Apps') { Test-CsAppProtectedRule $text $g }
                       elseif ($type -eq 'NicDns') { [bool](Get-CsRuleReason $type ([pscustomobject]@{ Adapter = 'Ethernet' }) @{ IPv4 = @($text); IPv6 = @() } $g) }
                       else { [bool](Get-CsRuleReason $type (New-CsGuardSample $type $text) $null $g -NameOnly) }
            if (-not $stopped) { "the rules no longer protect $type $text" }
        }
    }
}

# Test-CsGuardData for the catalog in use, once per loaded set of rules.
function Get-CsGuardProblems($Catalog) {
    $faceit = if ($Catalog -is [System.Collections.IDictionary] -and $Catalog.Contains('FACEIT')) { $Catalog['FACEIT'] } else { $null }
    if ($null -eq $faceit) { return 'modules\FACEIT\FACEIT.psd1 is not loaded' }
    if (-not [object]::ReferenceEquals($script:GuardChecked, $faceit)) {
        $script:GuardProblems = @(try { Test-CsGuardData $faceit } catch { "they cannot be checked: $(Get-CsErrorText $_)" })
        $script:GuardChecked = $faceit
    }
    $script:GuardProblems
}

function Assert-CsGuard($Catalog) {
    <# Throws when the guard rules are damaged. Called before a run, so that it stops at the start and not change by change. #>
    $problems = @(Get-CsGuardProblems $Catalog)
    if ($problems.Count) { throw "The FACEIT guard rules (modules\FACEIT\FACEIT.psd1) are damaged, so nothing may run: $($problems -join '; '). Download the project again." }
}
