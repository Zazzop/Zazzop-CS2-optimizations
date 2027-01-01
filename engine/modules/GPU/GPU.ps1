# GPU step. The default run only reports.
#  * Every change is opt-in (-Hags) and undone by Restore.
#  * GPUs are recognised by PCI vendor ID, so the Windows language and driver names do not matter.
#  * Drivers are never installed, removed or reconfigured.

Register-CsStep 'GPU' 80 'GPU report; hardware-accelerated GPU scheduling is opt-in'

$script:GpuVendors = @{ '10DE' = 'NVIDIA'; '1002' = 'AMD'; '8086' = 'Intel' }

# Integrated or discrete, best effort: $true, $false, or $null when the name does not tell.
function Test-CsGpuDiscrete([string]$Vendor, [string]$Name) {
    switch ($Vendor) {
        'NVIDIA' { return $true }
        'AMD' {
            if (Test-CsMatch $Name 'Vega \d+ Graphics|Radeon(\(TM\))? Graphics|\b\d{3}M\b') { return $false }
            if (Test-CsMatch $Name '\bRX\b|Radeon VII|Radeon(\(TM\))? Pro') { return $true }
        }
        'Intel' {
            # Arc A770 / B580 / Pro A40 are cards. "Arc Graphics" and "Arc 140V" are built into the CPU.
            if (Test-CsMatch $Name '\bArc\b.*\b[AB]\d{2,3}M?\b') { return $true }
            return $false
        }
    }
    $null
}

# Win32_VideoController.AdapterRAM is 32-bit and stops at 4 GB. The driver key holds the real size.
function Get-CsGpuMemoryGB([string]$PnpDeviceId, $AdapterRam) {
    $bytes = $null
    try {
        $key = Get-CsGpuDriverKey $PnpDeviceId
        if ($key) { $bytes = Get-CsRegValue $key 'HardwareInformation.qwMemorySize' }
        if ($bytes -is [byte[]]) { $bytes = if ($bytes.Length -ge 8) { [BitConverter]::ToUInt64($bytes, 0) } else { $null } }
    } catch { Write-Verbose "GPU memory size: $($_.Exception.Message)" }
    if (-not $bytes) { $bytes = $AdapterRam }
    if (-not $bytes) { return $null }
    [math]::Round([double]$bytes / 1GB, 1)
}

# The version as the vendor writes it on its website. $null when it cannot be told.
#   NVIDIA  32.0.15.6094 is 560.94: the last five digits.
#   Intel   32.0.101.6876 is 101.6876 in the release notes.
#   AMD     Windows only has an internal number. The Adrenalin version is in the driver key (RadeonSoftwareVersion).
function ConvertTo-CsVendorVersion([string]$Vendor, [string]$Version, [string]$DriverKey) {
    $p = @($Version -split '\.')
    switch ($Vendor) {
        'NVIDIA' {
            if ($p.Count -ne 4 -or $p[2] -notmatch '^\d+$' -or $p[3] -notmatch '^\d{1,4}$') { return $null }
            $digits = $p[2] + $p[3].PadLeft(4, '0')
            if ($digits.Length -ge 5) { $digits.Substring($digits.Length - 5, 3) + '.' + $digits.Substring($digits.Length - 2) }
        }
        'Intel' { if ($p.Count -eq 4 -and $p[2] -match '^\d{3,5}$') { "$($p[2]).$($p[3])" } }
        'AMD' {
            $v = if ($DriverKey) { Get-CsRegValue $DriverKey 'RadeonSoftwareVersion' }
            if ("$v" -match '^\d+\.\d+(\.\d+)?') { "$v" }
        }
    }
}

# The driver key of a device under Control\Class. Nothing when it has no driver.
function Get-CsGpuDriverKey([string]$PnpDeviceId) {
    $driver = Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Enum\$PnpDeviceId" 'Driver'
    if ($driver) { "HKLM:\SYSTEM\CurrentControlSet\Control\Class\$driver" }
}

function Get-CsGpus {
    <# Real (PCI) GPUs. Empty on a PC that only has the Microsoft basic, Hyper-V, remote or USB display adapter. #>
    [CmdletBinding()] param()
    foreach ($v in @(Get-CimInstance Win32_VideoController -ErrorAction SilentlyContinue)) {
        if (-not $v) { continue }
        $m = [regex]::Match([string]$v.PNPDeviceID, '^PCI\\VEN_([0-9A-F]{4})', [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant')
        if (-not $m.Success) { continue }
        $id = $m.Groups[1].Value.ToUpperInvariant()
        if ($id -eq '1414') { continue }   # Microsoft virtual adapter
        $vendor = if ($script:GpuVendors.ContainsKey($id)) { $script:GpuVendors[$id] } else { 'Other' }
        [pscustomobject]@{
            Name          = [string]$v.Name
            Vendor        = $vendor
            PnpDeviceId   = [string]$v.PNPDeviceID
            DriverVersion = [string]$v.DriverVersion
            VendorVersion = ConvertTo-CsVendorVersion $vendor ([string]$v.DriverVersion) (Get-CsGpuDriverKey ([string]$v.PNPDeviceID))
            DriverDate    = $(if ($v.DriverDate) { ([datetime]$v.DriverDate).ToString('yyyy-MM-dd', [Globalization.CultureInfo]::InvariantCulture) } else { $null })
            DriverAgeDays = $(if ($v.DriverDate) { [int][math]::Max(0, [math]::Floor(((Get-Date) - [datetime]$v.DriverDate).TotalDays)) } else { $null })
            IsDiscrete    = Test-CsGpuDiscrete $vendor ([string]$v.Name)
            AdapterRamGB  = Get-CsGpuMemoryGB ([string]$v.PNPDeviceID) $v.AdapterRAM
        }
    }
}

# Asks the graphics kernel which adapters support GPU scheduling (D3DKMT_WDDM_2_7_CAPS). Read-only.
# Returns nothing when the query is not available; callers treat that as "unknown".
function Get-CsHwSchCaps {
    try {
        if (-not ('ZazzopCs2.GpuCaps' -as [type])) {
            Add-Type -ErrorAction Stop -TypeDefinition @'
using System;
using System.Collections.Generic;
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public class GpuCap { public uint VendorId; public bool Supported; public bool Enabled; public bool EnabledByDefault; }
    public static class GpuCaps {
        [StructLayout(LayoutKind.Sequential)] struct AdapterInfo { public uint Handle; public uint LuidLow; public int LuidHigh; public uint Sources; public int Precise; }
        [StructLayout(LayoutKind.Sequential)] struct EnumAdapters { public uint Count; public IntPtr Adapters; }
        [StructLayout(LayoutKind.Sequential)] struct QueryInfo { public uint Handle; public int Type; public IntPtr Data; public uint Size; }
        [StructLayout(LayoutKind.Sequential)] struct CloseInfo { public uint Handle; }
        [DllImport("gdi32.dll")] static extern int D3DKMTEnumAdapters2(ref EnumAdapters e);
        [DllImport("gdi32.dll")] static extern int D3DKMTQueryAdapterInfo(ref QueryInfo q);
        [DllImport("gdi32.dll")] static extern int D3DKMTCloseAdapter(ref CloseInfo c);
        const int DeviceIds = 31, Wddm27Caps = 70;
        static bool Query(uint handle, int type, int[] data) {
            GCHandle pin = GCHandle.Alloc(data, GCHandleType.Pinned);
            try {
                QueryInfo q = new QueryInfo();
                q.Handle = handle; q.Type = type; q.Data = pin.AddrOfPinnedObject(); q.Size = (uint)(data.Length * 4);
                return D3DKMTQueryAdapterInfo(ref q) == 0;
            } finally { pin.Free(); }
        }
        public static GpuCap[] Get() {
            List<GpuCap> found = new List<GpuCap>();
            EnumAdapters e = new EnumAdapters();
            if (D3DKMTEnumAdapters2(ref e) != 0 || e.Count == 0) return found.ToArray();
            int size = Marshal.SizeOf(typeof(AdapterInfo));
            e.Adapters = Marshal.AllocHGlobal(size * (int)e.Count);
            try {
                if (D3DKMTEnumAdapters2(ref e) != 0) return found.ToArray();
                for (int i = 0; i < e.Count; i++) {
                    AdapterInfo a = (AdapterInfo)Marshal.PtrToStructure(new IntPtr(e.Adapters.ToInt64() + i * size), typeof(AdapterInfo));
                    int[] ids = new int[7]; int[] caps = new int[1];
                    if (Query(a.Handle, DeviceIds, ids) && Query(a.Handle, Wddm27Caps, caps)) {
                        GpuCap c = new GpuCap();
                        c.VendorId = (uint)ids[1];
                        c.Supported = (caps[0] & 1) != 0; c.Enabled = (caps[0] & 2) != 0; c.EnabledByDefault = (caps[0] & 4) != 0;
                        found.Add(c);
                    }
                    CloseInfo ci = new CloseInfo(); ci.Handle = a.Handle; D3DKMTCloseAdapter(ref ci);
                }
            } finally { Marshal.FreeHGlobal(e.Adapters); }
            return found.ToArray();
        }
    }
}
'@
        }
        [ZazzopCs2.GpuCaps]::Get() | Where-Object { $_.VendorId -ne 0x1414 }   # not the Microsoft software renderer
    } catch { Write-Verbose "GPU scheduling query: $($_.Exception.Message)" }
}

function Get-CsGpuState {
    <#
      Read-only state of what the GPU step manages or reports.
      HagsSupported / HagsEnabled: $true, $false, or $null when Windows does not say.
      HwSchMode / OverlayTestMode: the registry values, $null when not set (Windows decides).
    #>
    [CmdletBinding()] param()
    $caps = @(Get-CsHwSchCaps)
    $supported = $null; $enabled = $null
    if ($caps.Count) {
        $supported = [bool]@($caps | Where-Object { $_.Supported }).Count
        $enabled   = [bool]@($caps | Where-Object { $_.Enabled }).Count
    }
    $mpo = Get-CsRegValue 'HKLM:\SOFTWARE\Microsoft\Windows\Dwm' 'OverlayTestMode'
    [pscustomobject]@{
        HagsSupported   = $supported
        HagsEnabled     = $enabled
        HwSchMode       = Get-CsRegValue 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers' 'HwSchMode'
        OverlayTestMode = $mpo
        MpoDisabled     = ($mpo -eq 5)
    }
}

# Get-CsProp: a caller may pass a GPU object without the newer fields.
function Get-CsDriverText($Gpu) {
    $own = Get-CsProp $Gpu 'VendorVersion'
    if ($own) { "$own ($($Gpu.DriverVersion)), $($Gpu.DriverDate)" } else { "$($Gpu.DriverVersion), $($Gpu.DriverDate)" }
}

function Show-CsGpuReport {
    <# Prints the GPUs and their state. Changes nothing. -Gpus: from Get-CsGpus, which can take half a minute on a busy PC. #>
    [CmdletBinding()] param([object[]]$Gpus = @(Get-CsGpus))
    Write-Step 'GPU'
    $gpus = @($Gpus | Where-Object { $_ })
    if (-not $gpus.Count) { Write-Skip 'No NVIDIA, AMD, Intel or other PCI GPU found'; return }
    foreach ($g in $gpus) {
        $kind = if ($null -eq $g.IsDiscrete) { '' } elseif ($g.IsDiscrete) { ', discrete' } else { ', integrated' }
        Write-Host "  $($g.Name) ($($g.Vendor)$kind), driver $(Get-CsDriverText $g)" -ForegroundColor White
    }
    $s = Get-CsGpuState
    $hags = if ($null -eq $s.HagsSupported) { 'unknown (Windows did not report it)' }
            elseif (-not $s.HagsSupported) { 'not supported by this GPU or driver' }
            elseif ($s.HagsEnabled) { 'on' } else { 'off' }
    Write-Host "  Hardware-accelerated GPU scheduling: $hags"
    if ($s.MpoDisabled) { Write-Bad 'Multiplane overlay was turned off on this PC (OverlayTestMode = 5). This tool did not do it and leaves it alone.' }
}

# Read-only, like every step: returns the changes it wants.
function Step-GPU($C, $O) {
    $gpus = @(Get-CsGpus)
    Show-CsGpuReport $gpus
    if (-not $gpus.Count) { return }
    foreach ($s in $C.GPU.Settings) {
        if (-not (Test-CsOption $O $s.Option)) { Write-Skip "$($s.Label): left as it is (opt-in: -$($s.Option))"; continue }
        $now = Get-CsGpuState
        if ($now."$($s.Needs)" -ne $true) { Write-Skip "$($s.Label): this GPU or driver does not report support, not changed"; continue }
        if ($now."$($s.Active)" -eq $true) { Write-Skip "$($s.Label): already on"; continue }
        $change = New-CsRegChange $s.Path $s.Name $s.Kind $s.Value "$($s.Label): on$(if ($s.Reboot) { ' (needs a reboot)' })"
        if ($change) { $change } else { Write-Skip "$($s.Label): already set, waiting for a reboot" }
    }
}
