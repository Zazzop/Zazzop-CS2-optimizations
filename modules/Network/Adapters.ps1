# Physical network adapters: who made them, how they are connected, what they can be set to, and what looks wrong. Read-only.

# "PCI\VEN_8086&DEV_15F3..." or "USB\VID_0B95&PID_1790..." as bus, vendor and device ID.
function ConvertFrom-CsNicId([string]$PnpId, $Data) {
    $r = [pscustomobject]@{ Bus = ''; VendorId = ''; DeviceId = ''; Vendor = 'Unknown' }
    $m = [regex]::Match($PnpId, '^(PCI|USB)\\(?:VEN|VID)_([0-9A-F]{4})&(?:DEV|PID)_([0-9A-F]{4})', 'IgnoreCase, CultureInvariant')
    if (-not $m.Success) { return $r }
    $r.Bus = $m.Groups[1].Value.ToUpperInvariant()
    $r.VendorId = $m.Groups[2].Value.ToUpperInvariant()
    $r.DeviceId = $m.Groups[3].Value.ToUpperInvariant()
    $known = if ($r.Bus -eq 'USB') { $Data.UsbVendors } else { $Data.PciVendors }
    if ($known.ContainsKey($r.VendorId)) { $r.Vendor = $known[$r.VendorId] }
    $r
}

# Fastest speed in Mbit/s that *SpeedDuplex offers, or 0. Numbers above 10 are the speed itself.
# https://learn.microsoft.com/windows-hardware/drivers/network/enumeration-keywords
function Get-CsNicMaxSpeed($Property) {
    if (-not $Property) { return 0 }
    $table = @{ 1 = 10; 2 = 10; 3 = 100; 4 = 100; 5 = 1000; 6 = 1000; 7 = 10000; 8 = 20000; 9 = 40000; 10 = 100000 }
    $best = 0
    foreach ($v in @($Property.Valid)) {
        if ("$v" -notmatch '^[0-9]{1,6}$') { continue }
        $n = [int]$v
        $speed = if ($table.ContainsKey($n)) { $table[$n] } elseif ($n -ge 1000) { $n } else { 0 }
        if ($speed -gt $best) { $best = $speed }
    }
    $best
}

function Get-CsNicProperties([string]$Name) {
    foreach ($p in @(Get-NetAdapterAdvancedProperty -Name $Name -ErrorAction SilentlyContinue)) {
        $default = Get-CsProp $p 'DefaultRegistryValue'
        [pscustomobject]@{
            Keyword = "$($p.RegistryKeyword)"; Name = "$($p.DisplayName)"; Text = "$($p.DisplayValue)"
            Value = "$(@($p.RegistryValue)[0])"; Default = $(if ($null -ne $default) { "$(@($default)[0])" })
            Valid = @($p.ValidRegistryValues | Where-Object { $null -ne $_ } | ForEach-Object { "$_" })
            Min = Get-CsProp $p 'NumericParameterMinValue'; Max = Get-CsProp $p 'NumericParameterMaxValue'
        }
    }
}

# Does the driver say it takes this value? Without a list or a range the driver decides when it is set.
function Test-CsNicValue($Property, [string]$Value) {
    if (@($Property.Valid).Count) { return @($Property.Valid) -contains $Value }
    if ("$($Property.Min)" -match '^-?[0-9]+$' -and "$($Property.Max)" -match '^-?[0-9]+$') { return [long]$Value -ge [long]$Property.Min -and [long]$Value -le [long]$Property.Max }
    $true
}

function Get-CsNetAdapters {
    <#
      Physical network adapters that are not disabled: vendor, kind, driver, link, advanced properties by registry keyword,
      and Checks with everything that looks wrong. Read-only.
    #>
    [CmdletBinding()] param()
    $data = (Get-CsCatalog).Network
    foreach ($a in @(Get-CsPhysicalAdapters)) {
        $id = ConvertFrom-CsNicId "$(Get-CsProp $a 'PnPDeviceID')" $data
        $medium = Get-CsProp $a 'NdisPhysicalMedium'
        $props = @(Get-CsNicProperties $a.Name)
        $speed = Get-CsProp $a 'Speed'
        $date = "$(Get-CsProp $a 'DriverDate')"
        $nic = [pscustomobject]@{
            Name = $a.Name; Description = $a.InterfaceDescription; Guid = "$($a.InterfaceGuid)"
            Vendor = $id.Vendor; Bus = $id.Bus; VendorId = $id.VendorId; DeviceId = $id.DeviceId
            # A brand on chips of several vendors, so only the name tells.
            Killer = $id.Vendor -eq 'Killer' -or (Test-CsMatch $a.InterfaceDescription '\bKiller\b')
            Kind = $(if ($medium -eq 8) { 'Mobile' } elseif ($medium -eq 10) { 'Bluetooth' } elseif (Test-CsWireless $a) { 'Wi-Fi' } else { 'Ethernet' })
            Connected = "$($a.Status)" -eq 'Up'
            # An unknown speed is reported as a huge number.
            LinkMbps = $(if ("$($a.Status)" -eq 'Up' -and $speed -and [double]$speed -lt 1e13) { [math]::Round([double]$speed / 1e6) } else { 0 })
            MaxMbps = Get-CsNicMaxSpeed ($props | Where-Object { $_.Keyword -eq '*SpeedDuplex' } | Select-Object -First 1)
            FullDuplex = Get-CsProp $a 'FullDuplex'
            DriverVersion = "$(Get-CsProp $a 'DriverVersion')"; DriverProvider = "$(Get-CsProp $a 'DriverProvider')"
            DriverDate = $(if ($date -match '^[0-9]{4}-[0-9]{2}-[0-9]{2}') { $date.Substring(0, 10) } else { '' })
            Properties = $props; Checks = @()
        }
        $nic.Checks = @(Get-CsNicChecks $nic $data)
        $nic
    }
}

function Get-CsNicChecks($Nic, $Data, [datetime]$Today = (Get-Date)) {
    $value = @{}
    foreach ($p in $Nic.Properties) { $value[$p.Keyword] = $p }
    if ($Nic.Kind -eq 'Ethernet' -and $Nic.Connected) {
        if ($Nic.FullDuplex -eq $false) {
            New-CsCheck $Nic.Name 'warn' 'the link runs at half duplex: packets collide and get lost. Set speed and duplex to automatic on both ends, then try another cable'
        }
        if ($Nic.LinkMbps -and $Nic.LinkMbps -lt 1000 -and $Nic.MaxMbps -ge 1000) {
            New-CsCheck $Nic.Name 'warn' "the link runs at $($Nic.LinkMbps) Mbit/s, the adapter can do $($Nic.MaxMbps). Usually a damaged or old cable (gigabit needs all four wire pairs), sometimes a slow port on the other end"
        } elseif ($Nic.LinkMbps -and $Nic.LinkMbps -lt $Nic.MaxMbps) {
            New-CsCheck $Nic.Name 'skip' "the link runs at $($Nic.LinkMbps) Mbit/s, the adapter can do $($Nic.MaxMbps): normal when the router or switch has slower ports, and no difference for CS2"
        }
        if ($value.ContainsKey('*SpeedDuplex') -and $value['*SpeedDuplex'].Value -notin '0', '') {
            New-CsCheck $Nic.Name 'skip' "speed is fixed by hand ($($value['*SpeedDuplex'].Text)), not automatic. If the link drops or runs slowly, set it back to automatic"
        }
    }
    if ($Nic.DriverProvider -eq 'Microsoft') {
        New-CsCheck $Nic.Name 'skip' 'uses the driver that comes with Windows. The one from the PC or board maker may offer more settings'
    } elseif ($Nic.DriverDate) {
        $date = [datetime]::ParseExact($Nic.DriverDate, 'yyyy-MM-dd', [Globalization.CultureInfo]::InvariantCulture)
        if ($date.AddYears($Data.DriverMaxAgeYears) -lt $Today) { New-CsCheck $Nic.Name 'warn' "the driver is from $($Nic.DriverDate). Look for a newer one at the PC or board maker" }
    }
    foreach ($n in $Data.DeviceNotes) {
        if ($Nic.Bus -ne 'PCI' -or $Nic.VendorId -ne $n.VendorId -or $n.DeviceIds -notcontains $Nic.DeviceId) { continue }
        if (@($n.Keywords | Where-Object { $value.ContainsKey($_) -and $value[$_].Value -ne '0' }).Count) { New-CsCheck $Nic.Name 'warn' $n.Note }
    }
    foreach ($k in $Data.Offloads) {
        if (-not $value.ContainsKey($k)) { continue }
        $p = $value[$k]
        if ($null -eq $p.Default -or $p.Value -eq $p.Default) { continue }
        if ($p.Value -eq '0') { New-CsCheck $Nic.Name 'warn' "$($p.Name) ($k) was turned off. The driver default is $($p.Default). -ResetTcp puts it back" }
        else { New-CsCheck $Nic.Name 'skip' "$($p.Name) ($k) is $($p.Value), the driver default is $($p.Default)" }
    }
    foreach ($k in $Data.Watched) {
        if ($value.ContainsKey($k) -and $null -ne $value[$k].Default -and $value[$k].Value -ne $value[$k].Default) {
            New-CsCheck $Nic.Name 'skip' "$($value[$k].Name) ($k) is $($value[$k].Value), the driver default is $($value[$k].Default). This tool does not change it"
        }
    }
}

function Show-CsNetAdapter($Nic) {
    $link = if ($Nic.LinkMbps) { "$($Nic.LinkMbps) Mbit/s" } else { 'not connected' }
    $driver = "driver $($Nic.DriverVersion)$(if ($Nic.DriverDate) { " of $($Nic.DriverDate)" })"
    Write-Host "  $($Nic.Name) - $($Nic.Description)" -ForegroundColor White
    Write-Host "    $($Nic.Vendor) $($Nic.Kind)$(if ($Nic.Bus) { ", $($Nic.Bus)" }), $link, $driver" -ForegroundColor DarkGray
    foreach ($c in $Nic.Checks) { Show-CsCheck $c }
}
