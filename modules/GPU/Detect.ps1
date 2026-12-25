# Read-only hardware details of the GPUs: PCIe link, memory window (Resizable BAR), which GPU a display hangs on,
# per-user graphics settings, shader caches. Nothing here depends on the Windows language or on a vendor tool.

# Reads device properties and resources through the Configuration Manager. Get-PnpDeviceProperty gives the same values,
# but takes minutes on a busy PC.
function Initialize-CsDevNode {
    if ('ZazzopCs2.DevNode' -as [type]) { return }
    Add-Type -ErrorAction Stop -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using System.Text;
namespace ZazzopCs2 {
    public static class DevNode {
        [StructLayout(LayoutKind.Sequential)] struct PropKey { public Guid Format; public uint Id; }
        [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Locate_DevNodeW(out uint node, string id, uint flags);
        [DllImport("cfgmgr32.dll", CharSet = CharSet.Unicode)] static extern int CM_Get_Device_IDW(uint node, StringBuilder id, int length, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_Parent(out uint parent, uint node, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_DevNode_PropertyW(uint node, ref PropKey key, out uint type, byte[] data, ref uint size, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_First_Log_Conf(out IntPtr conf, uint node, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Free_Log_Conf_Handle(IntPtr conf);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_Next_Res_Des(out IntPtr next, IntPtr from, uint wanted, out uint type, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Free_Res_Des_Handle(IntPtr res);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_Res_Des_Data_Size(out uint size, IntPtr res, uint flags);
        [DllImport("cfgmgr32.dll")] static extern int CM_Get_Res_Des_Data(IntPtr res, byte[] data, uint size, uint flags);

        public static string Parent(string id) {
            uint node, parent;
            if (CM_Locate_DevNodeW(out node, id, 0) != 0 || CM_Get_Parent(out parent, node, 0) != 0) return null;
            var text = new StringBuilder(400);
            return CM_Get_Device_IDW(parent, text, text.Capacity, 0) == 0 ? text.ToString() : null;
        }
        // A number out of the PCI properties (DEVPKEY_PciDevice_*, pciprop.h), or -1.
        public static long Pci(string id, uint property) {
            uint node, type, size = 8;
            if (CM_Locate_DevNodeW(out node, id, 0) != 0) return -1;
            var key = new PropKey { Format = new Guid("3ab22e31-8264-4b4e-9af5-a8d2d8e33e62"), Id = property };
            var data = new byte[8];
            if (CM_Get_DevNode_PropertyW(node, ref key, out type, data, ref size, 0) != 0 || type != 7) return -1;   // DEVPROP_TYPE_UINT32
            return BitConverter.ToUInt32(data, 0);
        }
        // Size in bytes of the largest memory range Windows gave the device. 0 when unknown.
        public static ulong LargestMemory(string id) {
            uint node; IntPtr conf;
            if (CM_Locate_DevNodeW(out node, id, 0) != 0 || CM_Get_First_Log_Conf(out conf, node, 2) != 0) return 0;   // ALLOC_LOG_CONF
            ulong best = 0; IntPtr at = conf, next; uint type;
            try {
                while (CM_Get_Next_Res_Des(out next, at, 0, out type, 0) == 0) {
                    if (at != conf) CM_Free_Res_Des_Handle(at);
                    at = next;
                    if (type != 1 && type != 7) continue;   // ResType_Mem, ResType_MemLarge: count, type, first, last
                    uint size;
                    if (CM_Get_Res_Des_Data_Size(out size, at, 0) != 0 || size < 24) continue;
                    var data = new byte[size];
                    if (CM_Get_Res_Des_Data(at, data, size, 0) != 0) continue;
                    ulong first = BitConverter.ToUInt64(data, 8), last = BitConverter.ToUInt64(data, 16);
                    if (last > first && last - first + 1 > best) best = last - first + 1;
                }
            } finally { if (at != conf) CM_Free_Res_Des_Handle(at); CM_Free_Log_Conf_Handle(conf); }
            return best;
        }
    }
}
'@
}

# DEVPKEY_PciDevice_*: 1 DeviceType, 9 CurrentLinkSpeed, 10 CurrentLinkWidth, 11 MaxLinkSpeed, 12 MaxLinkWidth.
function Get-CsPciNumber([string]$Id, [int]$Property) { Initialize-CsDevNode; $n = [ZazzopCs2.DevNode]::Pci($Id, $Property); if ($n -ge 0) { $n } }
function Get-CsDeviceParent([string]$Id) { Initialize-CsDevNode; [ZazzopCs2.DevNode]::Parent($Id) }
function Get-CsDeviceMemoryMB([string]$Id) { Initialize-CsDevNode; [double][ZazzopCs2.DevNode]::LargestMemory($Id) / 1MB }

# The device whose link is the one in the slot. Newer AMD and Intel cards carry a PCIe switch: the GPU itself then
# reports the short link on the card, always at full width, and the upstream port of the switch the real one.
function Get-CsSlotDevice([string]$Id) {
    $vendor = [regex]::Match($Id, 'VEN_[0-9A-F]{4}', [Text.RegularExpressions.RegexOptions]'IgnoreCase, CultureInvariant').Value
    $down = Get-CsDeviceParent $Id
    if ($vendor -and $down -and (Test-CsMatch $down $vendor) -and (Get-CsPciNumber $down 1) -eq 10) {   # downstream switch port
        $up = Get-CsDeviceParent $down
        if ($up -and (Test-CsMatch $up $vendor) -and (Get-CsPciNumber $up 1) -eq 9) { return $up }      # upstream switch port
    }
    $Id
}

function Get-CsGpuLink([string]$PnpDeviceId) {
    <# PCIe link of a card: Generation, Width, MaxGeneration, MaxWidth. Nothing when Windows does not report it. #>
    try {
        $id = Get-CsSlotDevice $PnpDeviceId
        $r = [pscustomobject]@{
            Generation = Get-CsPciNumber $id 9; Width = Get-CsPciNumber $id 10
            MaxGeneration = Get-CsPciNumber $id 11; MaxWidth = Get-CsPciNumber $id 12
        }
        if ($r.Width -and $r.MaxWidth) { $r }
    } catch { Write-Verbose "PCIe link: $(Get-CsErrorText $_)" }
}

# Resizable BAR / Smart Access Memory: the CPU sees more than the classic 256 MB window of a card.
# $null for integrated graphics and when Windows does not list the memory.
function Test-CsResizableBar($Gpu) {
    if ($Gpu.IsDiscrete -ne $true) { return $null }
    try { $mb = Get-CsDeviceMemoryMB $Gpu.PnpDeviceId } catch { return $null }
    if ($mb -le 0) { return $null }
    $mb -gt 256
}

# One row per GPU that drives a part of the desktop: its PCI ID without the instance part, and whether it has the main display.
function Get-CsDesktopAdapters {
    if (-not ('ZazzopCs2.DesktopAdapter' -as [type])) {
        Add-Type -ErrorAction Stop -TypeDefinition @'
using System.Collections.Generic;
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public static class DesktopAdapter {
        [StructLayout(LayoutKind.Sequential, CharSet = CharSet.Unicode)]
        struct DISPLAY_DEVICE {
            public int Size;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 32)] public string Name;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string Text;
            public int State;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string Id;
            [MarshalAs(UnmanagedType.ByValTStr, SizeConst = 128)] public string Key;
        }
        [DllImport("user32.dll", CharSet = CharSet.Unicode)] static extern bool EnumDisplayDevices(string device, uint index, ref DISPLAY_DEVICE info, uint flags);
        public static List<string[]> Read() {
            var rows = new List<string[]>();
            var d = new DISPLAY_DEVICE(); d.Size = Marshal.SizeOf(typeof(DISPLAY_DEVICE));
            for (uint i = 0; EnumDisplayDevices(null, i, ref d, 0); i++)
                if ((d.State & 1) != 0) rows.Add(new[] { d.Id, (d.State & 4) != 0 ? "1" : "" });
            return rows;
        }
    }
}
'@
    }
    foreach ($r in [ZazzopCs2.DesktopAdapter]::Read()) { [pscustomobject]@{ Id = $r[0]; Primary = [bool]$r[1] } }
}

function Test-CsSameGpu($Adapter, $Gpu) { [bool]$Adapter.Id -and $Gpu.PnpDeviceId.StartsWith($Adapter.Id, [StringComparison]::OrdinalIgnoreCase) }

function Get-CsMonitorCheck([object[]]$Gpus, [object[]]$Adapters, [bool]$Laptop) {
    $card = @($Gpus | Where-Object { $_.IsDiscrete -eq $true })
    $slow = @($Gpus | Where-Object { $_.IsDiscrete -eq $false })
    if (-not $card.Count -or -not $slow.Count -or -not @($Adapters).Count) { return }   # one kind of GPU only: nothing to mix up
    $wrong = @(foreach ($a in $Adapters) { foreach ($g in $slow) { if (Test-CsSameGpu $a $g) { $a } } })
    if (-not $wrong.Count) { New-CsCheck 'Display connection' 'ok' "connected to $($card[0].Name)" }
    elseif ($Laptop) { New-CsCheck 'Display connection' 'skip' 'a display runs through the integrated GPU. Normal for the panel of a hybrid laptop; some have a MUX switch or Advanced Optimus to connect the fast GPU directly (tool of the maker)' }
    else { New-CsCheck 'Display connection' 'warn' "a monitor is plugged into the mainboard, so every frame takes a detour. Plug it into $($card[0].Name)" }
}

# "SwapEffectUpgradeEnable=1;VRROptimizeEnable=0;" behind Settings > Display > Graphics. Microsoft documents the
# switches but not this value: it is read for the report and never written. $null: not set, Windows decides.
function Get-CsGraphicsSettings {
    $text = "$(Get-CsRegValue 'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences' 'DirectXUserGlobalSettings')"
    $on = { param($Name) $m = [regex]::Match($text, "(?:^|;)\s*$Name=(\d)"); if ($m.Success) { $m.Groups[1].Value -eq '1' } else { $null } }
    [pscustomobject]@{ WindowedOptimizations = & $on 'SwapEffectUpgradeEnable'; VariableRefreshRate = & $on 'VRROptimizeEnable' }
}

function Get-CsShaderCaches($C) {
    $places = @($C.GPU.ShaderCaches) + @(foreach ($lib in Get-CsSteamLibraries) { @{ Name = 'Steam, CS2'; Folder = [IO.Path]::Combine($lib, 'steamapps\shadercache\730') } })
    foreach ($p in $places) {
        $dir = [Environment]::ExpandEnvironmentVariables($p.Folder)
        if (-not [IO.Directory]::Exists($dir)) { continue }
        $size = 0.0
        foreach ($f in @(Get-ChildItem -LiteralPath $dir -Recurse -File -Force -ErrorAction SilentlyContinue)) { $size += $f.Length }
        [pscustomobject]@{ Name = $p.Name; Path = $(if ($p.Folder -like '%*') { $p.Folder } else { Hide-CsUserPath $p.Folder }); MB = [math]::Round($size / 1MB, 1) }
    }
}
