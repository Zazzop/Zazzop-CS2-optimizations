# Processor detection. Everything comes from numbers Windows reports (topology, vendor ID, chassis type), nothing from
# translated text, and nothing needs administrator rights. Cached per run like the rest of the hardware detection.

# The raw answer of GetLogicalProcessorInformationEx(RelationAll): cores with their efficiency class, caches, NUMA nodes.
# https://learn.microsoft.com/windows/win32/api/sysinfoapi/nf-sysinfoapi-getlogicalprocessorinformationex
function Read-CsTopologyBytes {
    if (-not ('ZazzopCs2.Topology' -as [type])) {
        Add-Type -ErrorAction Stop -TypeDefinition @"
using System;
using System.ComponentModel;
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public static class Topology {
        [DllImport("kernel32.dll", SetLastError = true)]
        static extern bool GetLogicalProcessorInformationEx(int relation, byte[] buffer, ref uint length);
        public static byte[] Read() {
            uint size = 0;
            GetLogicalProcessorInformationEx(0xffff, null, ref size);
            byte[] data = new byte[size];
            if (size == 0 || !GetLogicalProcessorInformationEx(0xffff, data, ref size)) throw new Win32Exception(Marshal.GetLastWin32Error());
            return data;
        }
    }
}
"@
    }
    , [ZazzopCs2.Topology]::Read()
}

# Turns that answer into cores, L3 caches and NUMA nodes. Offsets: SYSTEM_LOGICAL_PROCESSOR_INFORMATION_EX in winnt.h.
function ConvertFrom-CsTopology([byte[]]$Bytes, [int]$PointerSize = [IntPtr]::Size) {
    $cores = New-Object System.Collections.ArrayList
    $l3 = New-Object System.Collections.ArrayList
    $numa = 0; $packages = 0
    $maskSize = $PointerSize + 8   # GROUP_AFFINITY: mask, group, 3 reserved words

    # The logical processors of a relation as "group:index" texts, which also work with more than 64 of them.
    $readMask = {
        param([int]$At, [int]$Count)
        for ($g = 0; $g -lt [math]::Max(1, $Count); $g++) {
            $p = $At + $g * $maskSize
            $group = [BitConverter]::ToUInt16($Bytes, $p + $PointerSize)
            for ($b = 0; $b -lt $PointerSize * 8; $b++) {
                if ($Bytes[$p + [math]::Floor($b / 8)] -band (1 -shl ($b % 8))) { "${group}:$b" }
            }
        }
    }
    $at = 0
    while ($at + 8 -le $Bytes.Length) {
        $kind = [BitConverter]::ToInt32($Bytes, $at)
        $size = [BitConverter]::ToInt32($Bytes, $at + 4)
        if ($size -lt 8 -or $at + $size -gt $Bytes.Length) { break }
        switch ($kind) {
            0 { [void]$cores.Add([pscustomobject]@{ Class = [int]$Bytes[$at + 9]; Threads = @(& $readMask ($at + 32) ([BitConverter]::ToUInt16($Bytes, $at + 30))) }) }
            1 { $numa++ }
            2 {
                if ($Bytes[$at + 8] -eq 3) {
                    [void]$l3.Add([pscustomobject]@{ SizeMB = [math]::Round([BitConverter]::ToUInt32($Bytes, $at + 12) / 1MB, 1); Threads = @(& $readMask ($at + 40) ([BitConverter]::ToUInt16($Bytes, $at + 38))) })
                }
            }
            3 { $packages++ }
        }
        $at += $size
    }
    [pscustomobject]@{ Cores = @($cores); L3 = @($l3); NumaNodes = $numa; Packages = $packages }
}

# Desktop or laptop. Win32_Battery alone is not enough: a UPS on a desktop shows up as a battery, and a laptop may run without one.
# SMBIOS chassis types: https://learn.microsoft.com/windows/win32/cimwin32prov/win32-systemenclosure
# In doubt it is a laptop, because the power plan of a laptop is left alone.
function Get-CsFormFactor {
    if (-not $script:HwCache.ContainsKey('_FormFactor')) {
        $script:HwCache['_FormFactor'] = try {
            $type = [int](Get-CimInstance Win32_ComputerSystem -ErrorAction Stop).PCSystemType
            $chassis = @(Get-CimInstance Win32_SystemEnclosure -ErrorAction Stop | ForEach-Object { $_.ChassisTypes })
            if ($type -eq 2 -or @($chassis | Where-Object { $_ -in 8, 9, 10, 11, 12, 14, 30, 31, 32 }).Count) { 'Laptop' }
            elseif (@($chassis | Where-Object { $_ -in 3, 4, 5, 6, 7, 13, 15, 16, 17, 23, 24, 35, 36 }).Count) { 'Desktop' }
            elseif (Test-CsHardware 'Laptop') { 'Laptop' } else { 'Desktop' }
        } catch { Write-Verbose "Chassis: $($_.Exception.Message)"; 'Laptop' }
    }
    $script:HwCache['_FormFactor']
}

# Runs inside a virtual machine. HypervisorPresent is no help: it is also true on a real PC with Core Isolation.
function Test-CsVirtualMachine {
    try { $m = Get-CimInstance Win32_ComputerSystem -ErrorAction Stop } catch { return $false }
    Test-CsMatch "$($m.Manufacturer) $($m.Model)" 'VMware|VirtualBox|innotek|QEMU|KVM|Xen|Parallels|Bochs|Microsoft Corporation Virtual Machine|Amazon EC2|Google Compute'
}

function Get-CsCpu {
    <#
      The processor as numbers. Vendor: Intel, AMD, Other. PCores / ECores: 0 ECores on a CPU with one kind of core.
      Classes: number of efficiency classes, 0 when Windows did not tell.
      L3: one entry per cache with SizeMB and Cores. On AMD every L3 is a CCD (a CCX on Zen 2 and older).
      DualCcdX3D: extra cache on one of two dies, so Windows has to park the other one while a game runs.
      VendorParking: AMD's chipset driver parks cores on this CPU, so parking must stay under its control.
      PowerLimits: always 'not readable'. PL1/PL2/PPT are in registers only a kernel driver can read.
    #>
    [CmdletBinding()] param()
    if ($script:HwCache.ContainsKey('_Cpu')) { return $script:HwCache['_Cpu'] }
    $name = Get-CsCpuName
    $id = "$(Get-CsRegValue 'HKLM:\HARDWARE\DESCRIPTION\System\CentralProcessor\0' 'VendorIdentifier')".Trim()
    $vendor = switch ($id) { 'GenuineIntel' { 'Intel' } 'AuthenticAMD' { 'AMD' } default { 'Other' } }
    $t = $null
    try { $t = ConvertFrom-CsTopology (Read-CsTopologyBytes) } catch { Write-Verbose "CPU topology: $(Get-CsErrorText $_)" }
    $cores = @(if ($t) { $t.Cores })
    $classes = @($cores | ForEach-Object { $_.Class } | Sort-Object -Unique)
    $l3 = @(if ($t) {
            foreach ($cache in $t.L3) {
                $n = @($cores | Where-Object { $cache.Threads -contains $_.Threads[0] }).Count
                [pscustomobject]@{ SizeMB = $cache.SizeMB; Cores = $n }
            }
        })
    # A CCD without extra cache has at most 48 MB, one with it at least 96 MB.
    $x3d = $vendor -eq 'AMD' -and ((Test-CsMatch $name 'X3D') -or @($l3 | Where-Object { $_.SizeMB -ge 96 }).Count -gt 0)
    $uneven = @($l3 | ForEach-Object { $_.SizeMB } | Sort-Object -Unique).Count -gt 1
    $driver = @('amd3dvcacheSvc', 'AmdPpkgSvc' | Where-Object { Test-Path -LiteralPath "HKLM:\SYSTEM\CurrentControlSet\Services\$_" })
    $cpu = [pscustomobject]@{
        Name          = $name
        Vendor        = $vendor
        Cores         = $cores.Count
        Threads       = @($cores | ForEach-Object { $_.Threads }).Count
        PCores        = @($cores | Where-Object { $_.Class -eq $classes[-1] }).Count
        ECores        = @($cores | Where-Object { $_.Class -ne $classes[-1] }).Count
        Hybrid        = $classes.Count -gt 1
        Classes       = $classes.Count
        L3            = $l3
        NumaNodes     = $(if ($t) { $t.NumaNodes } else { $null })
        Packages      = $(if ($t) { $t.Packages } else { $null })
        X3D           = $x3d
        DualCcdX3D    = $x3d -and ((Test-CsDualCcdX3D $name) -or ($l3.Count -gt 1 -and $uneven))
        VendorParking = $vendor -eq 'AMD' -and $l3.Count -gt 1 -and $cores.Count -ge 12 -and $driver.Count -gt 0
        AmdDriver     = $driver
        Laptop        = (Get-CsFormFactor) -eq 'Laptop'
        Virtual       = Test-CsVirtualMachine
        PowerLimits   = 'not readable without a kernel driver'
    }
    $script:HwCache['_Cpu'] = $cpu
    $cpu
}
