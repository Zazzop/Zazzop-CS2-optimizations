# Hardware detection, cached per run. A check that cannot run counts as "present", so nothing it needs is turned off.

function Get-CsPhysicalAdapters {
    @(Get-NetAdapter -Physical -ErrorAction Stop | Where-Object { $_.Status -ne 'Disabled' })
}

function Test-CsWireless($Adapter) {
    $Adapter.NdisPhysicalMedium -in 1, 8, 9 -or (Test-CsMatch $Adapter.InterfaceDescription 'Wi-?Fi|Wireless|WLAN|802\.11|WWAN|Mobile Broadband')
}

function Test-CsTouch {
    if (-not ('ZazzopCs2.User32' -as [type])) {
        Add-Type -Namespace ZazzopCs2 -Name User32 -MemberDefinition '[DllImport("user32.dll")] public static extern int GetSystemMetrics(int nIndex);'
    }
    # SM_DIGITIZER (94): integrated/external touch (0x01, 0x02) or pen (0x04, 0x08).
    ([ZazzopCs2.User32]::GetSystemMetrics(94) -band 0x0F) -ne 0
}

# One slow listing of all connected devices, shared by every test that needs it. Get-PnpDevice returns the same list, slower.
function Get-CsDevices {
    if (-not $script:HwCache.ContainsKey('_Devices')) {
        $script:HwCache['_Devices'] = @(Get-CimInstance Win32_PnPEntity -Property DeviceID, Name, PNPClass, Present -ErrorAction Stop | Where-Object { $_.Present } |
                ForEach-Object { [pscustomobject]@{ InstanceId = $_.DeviceID; FriendlyName = $_.Name; Class = $_.PNPClass } })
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

# True when a company or school manages this PC: joined to a domain, or enrolled in device management such as Intune.
# Windows makes an enrollment key for a private Microsoft account too, but without a provider.
function Test-CsManaged {
    if (Test-CsHardware 'Domain') { return $true }
    foreach ($key in @(Get-ChildItem -LiteralPath 'HKLM:\SOFTWARE\Microsoft\Enrollments' -ErrorAction SilentlyContinue)) {
        if ($key.GetValue('EnrollmentState') -eq 1 -and "$($key.GetValue('ProviderID'))") { return $true }
    }
    $false
}

# HDD, SSD, SCM or Unspecified: the disk Windows is on.
function Get-CsSystemDiskKind {
    $n = (Get-Partition -DriveLetter $env:SystemDrive[0] -ErrorAction Stop).DiskNumber
    "$(Get-PhysicalDisk -ErrorAction Stop | Where-Object { $_.DeviceId -eq "$n" } | Select-Object -First 1 -ExpandProperty MediaType)"
}

function Test-CsHardware([string]$Kind) {
    if ($script:HwCache.ContainsKey($Kind)) { return $script:HwCache[$Kind] }
    try {
        $r = switch ($Kind) {
            # Shared printers belong to a user. Those of another account cannot be seen from here: then the group stays.
            'Printer'    { [bool](Get-CsUserMismatch) -or @(Get-CsPrinterNames | Where-Object { -not (Test-CsMatch $_ 'PDF|XPS|OneNote|Fax') }).Count -gt 0 }
            'Bluetooth'  { @(Get-CsDevices | Where-Object { $_.Class -eq 'Bluetooth' -or $_.InstanceId -match '^(BTHENUM|BTHLE|BTHLEDEVICE)\\' }).Count -gt 0 }
            'Laptop'     { @(Get-CimInstance Win32_Battery -ErrorAction Stop).Count -gt 0 }
            'Wifi'       { (Test-CsHardware 'Laptop') -or @(Get-CsPhysicalAdapters | Where-Object { Test-CsWireless $_ }).Count -gt 0 }
            'Touch'      { Test-CsTouch }
            'Hdd'        {
                (Get-CsSystemDiskKind) -notin 'SSD', 'SCM'   # unknown (RAID, virtual machine) counts as a hard disk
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

# The adapter an entry belongs to, by GUID: another adapter may have the same name by now.
function Get-CsEntryAdapter($Entry) {
    if (-not $script:HwCache.ContainsKey('_Adapters')) { $script:HwCache['_Adapters'] = @(Get-NetAdapter -ErrorAction SilentlyContinue) }
    $guid = if ($Entry.PSObject.Properties['Guid']) { "$($Entry.Guid)" } else { '' }
    $script:HwCache['_Adapters'] | Where-Object { if ($guid) { "$($_.InterfaceGuid)" -eq $guid } else { $_.Name -eq $Entry.Adapter } } | Select-Object -First 1
}
