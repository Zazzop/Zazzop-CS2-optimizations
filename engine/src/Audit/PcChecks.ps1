# Checks of the audit that need more than one registry value: recording, sound, interrupts, power plan, start-up time and
# advice for graphics drivers. Read-only. Nothing in cs2opt.exe covers these, so they are part of "cs2opt windows audit".

# The values behind Settings > Gaming > Captures. Missing means off for background recording and on for captures.
function Get-CsCaptureCheck {
    $key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\GameDVR'
    $policy = Get-CsRegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\GameDVR' 'AllowGameDVR'
    if ($policy -eq 0 -or (Get-CsRegValue $key 'AppCaptureEnabled') -eq 0) { New-CsCheck 'Windows background recording' 'ok' 'off, captures are switched off' }
    elseif ((Get-CsRegValue $key 'HistoricalCaptureEnabled') -eq 1) { New-CsCheck 'Windows background recording' 'warn' 'on: Settings > Gaming > Captures > Record what happened' }
    else { New-CsCheck 'Windows background recording' 'ok' 'off' }
}

# Format, enhancements and spatial sound of the default playback device, from the documented endpoint properties
# PKEY_AudioEngine_DeviceFormat and PKEY_AudioEndpoint_Disable_SysFx. Nothing without a playback device.
function Get-CsAudioDevice {
    try {
        if (-not ('ZazzopCs2.Audio' -as [type])) {
            Add-Type -ErrorAction Stop -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
namespace ZazzopCs2 {
    public static class Audio {
        [ComImport, Guid("BCDE0395-E52F-467C-8E3D-C4579291692E")] class Enumerator { }
        [ComImport, Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        interface IEnumerator {
            [PreserveSig] int EnumAudioEndpoints(int flow, int mask, out IntPtr devices);
            [PreserveSig] int GetDefaultAudioEndpoint(int flow, int role, out IDevice device);
        }
        [ComImport, Guid("D666063F-1587-4E43-81F1-B948E807363F"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        interface IDevice {
            [PreserveSig] int Activate(ref Guid id, int context, IntPtr parameters, out IntPtr result);
            [PreserveSig] int OpenPropertyStore(int access, out IStore store);
        }
        [ComImport, Guid("886D8EEB-8CF2-4446-8D02-CDBA1DBDCF99"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
        interface IStore {
            [PreserveSig] int GetCount(out int count);
            [PreserveSig] int GetAt(int index, out Key key);
            [PreserveSig] int GetValue(ref Key key, out Variant value);
        }
        [StructLayout(LayoutKind.Sequential, Pack = 4)] struct Key { public Guid Format; public int Id; }
        [StructLayout(LayoutKind.Sequential)] struct Variant { public ushort Type, R1, R2, R3; public IntPtr A; public IntPtr B; }
        [DllImport("ole32.dll")] static extern int PropVariantClear(ref Variant v);

        // Sample rate, bits, channels, enhancements disabled (1, 0, or -1 when not set). Null when there is no device.
        public static int[] Read() {
            IDevice device; IStore store;
            if (((IEnumerator)new Enumerator()).GetDefaultAudioEndpoint(0, 0, out device) != 0 || device == null) return null;
            if (device.OpenPropertyStore(0, out store) != 0) return null;
            var r = new int[] { 0, 0, 0, -1 };
            Variant v;
            var key = new Key { Format = new Guid("f19f064d-082c-4e27-bc73-6882a1bb8e4c"), Id = 0 };
            if (store.GetValue(ref key, out v) == 0) {
                if (v.Type == 0x41 && (v.A.ToInt64() & 0xFFFFFFFF) >= 16) {                  // VT_BLOB holding a WAVEFORMATEX
                    r[2] = Marshal.ReadInt16(v.B, 2); r[0] = Marshal.ReadInt32(v.B, 4); r[1] = Marshal.ReadInt16(v.B, 14);
                }
                PropVariantClear(ref v);
            }
            key = new Key { Format = new Guid("1da5d803-d492-4edd-8c23-e0c0ffee7f0e"), Id = 5 };
            if (store.GetValue(ref key, out v) == 0) {
                if (v.Type == 0x13) r[3] = (int)(v.A.ToInt64() & 0xFFFFFFFF) != 0 ? 1 : 0;   // VT_UI4
                PropVariantClear(ref v);
            }
            return r;
        }
    }
}
'@
        }
        $r = [ZazzopCs2.Audio]::Read()
        if ($r) { [pscustomobject]@{ SampleRate = $r[0]; Bits = $r[1]; Channels = $r[2]; EnhancementsOff = $(if ($r[3] -lt 0) { $null } else { $r[3] -eq 1 }) } }
    } catch { Write-Verbose "Audio device: $(Get-CsErrorText $_)" }
}

function Get-CsAudioCheck {
    $a = Get-CsAudioDevice
    if (-not $a -or -not $a.SampleRate) { return New-CsCheck 'Audio' 'skip' 'the format of the default playback device could not be read' }
    $text = "default device: $($a.SampleRate) Hz, $($a.Bits) bit, $($a.Channels) channels"
    # 8 or 16 kHz is a Bluetooth headset in call mode: no usable footsteps.
    if ($a.SampleRate -lt 44100) { New-CsCheck 'Audio' 'warn' "$text. That is call quality: choose the stereo device of the headset, not its hands-free one" }
    else { New-CsCheck 'Audio' 'ok' $text }
    if ($a.EnhancementsOff -eq $true) { New-CsCheck 'Audio enhancements' 'ok' 'off' }
    else { New-CsCheck 'Audio enhancements' 'skip' 'not switched off for this device. CS2 does its own 3D sound: use one or the other, not Windows Sonic, Dolby or DTS on top (Settings > System > Sound > device)' }
}

# ---------------------------------------------------------------- interrupts
# Devices with their interrupts. Windows reports message-signaled interrupts (MSI) as IRQ numbers from 0x80000000 up.
function Get-CsInterruptDevices {
    <# InstanceId, Name, Mode (MSI or Line), Count, Irqs, SharedWith (number of other devices on the same line). #>
    [CmdletBinding()] param()
    $rows = @(Get-CimInstance Win32_PnPAllocatedResource -ErrorAction Stop | Where-Object { $_.Antecedent.CimClass.CimClassName -eq 'Win32_IRQResource' } |
            ForEach-Object { [pscustomobject]@{ Id = "$($_.Dependent.DeviceID)"; Irq = [long]$_.Antecedent.IRQNumber } })
    $names = @{}
    foreach ($d in @(Get-CsDevices)) { $names["$($d.InstanceId)"] = $d }
    foreach ($g in $rows | Group-Object Id) {
        $irqs = @($g.Group | ForEach-Object { $_.Irq } | Sort-Object -Unique)
        $line = @($irqs | Where-Object { $_ -lt 2147483648 })
        $device = $names[$g.Name]
        [pscustomobject]@{
            InstanceId = $g.Name
            Name       = $(if ($device) { $device.FriendlyName } else { $g.Name })
            Class      = $(if ($device) { $device.Class } else { '' })
            Mode       = $(if ($line.Count) { 'Line' } else { 'MSI' })
            Count      = $irqs.Count
            Irqs       = $irqs
            SharedWith = @($rows | Where-Object { $_.Id -ne $g.Name -and $line -contains $_.Irq } | ForEach-Object { $_.Id } | Sort-Object -Unique).Count
        }
    }
}

# MSISupported in the device's hardware key: what the driver asked for. $null when the driver does not say.
# https://learn.microsoft.com/windows-hardware/drivers/kernel/enabling-message-signaled-interrupts-in-the-registry
function Get-CsMsiRequest([string]$InstanceId) {
    Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Enum\$InstanceId\Device Parameters\Interrupt Management\MessageSignaledInterruptProperties" 'MSISupported'
}

# How the graphics cards and network adapters interrupt the CPU. What a driver does in its interrupt (DPC/ISR time per
# driver) is only visible in a kernel trace; docs\CPU_POWER.md explains how to record one. No interrupt setting is changed.
function Get-CsInterruptChecks {
    try { $all = @(Get-CsInterruptDevices) } catch { return New-CsCheck 'Interrupts' 'skip' "Windows did not list them: $(Get-CsErrorText $_)" }
    # Class names of Get-PnpDevice are setup class names from the driver INF, not translated.
    foreach ($d in @($all | Where-Object { $_.Class -in 'Display', 'Net' })) {
        if ($d.Mode -eq 'MSI') { New-CsCheck "Interrupts: $($d.Name)" 'ok' "message-signaled, $($d.Count)"; continue }
        $why = switch (Get-CsMsiRequest $d.InstanceId) { 1 { 'asked for MSI and did not get it' } 0 { 'has MSI turned off' } default { 'does not ask for MSI' } }
        New-CsCheck "Interrupts: $($d.Name)" 'warn' "line-based$(if ($d.SharedWith) { ", shared with $($d.SharedWith) other device(s)" }). The driver $why. A newer driver is the fix; do not force it in the registry"
    }
}

# ---------------------------------------------------------------- power plan
function Get-CsPowerCheck($Power) {
    if (-not $Power) { return New-CsCheck 'Processor idle states' 'skip' 'the power plan could not be read' }
    if (@($Power.Values | Where-Object { $_.Setting -eq 'IDLEDISABLE' -and $_.PluggedIn }).Count) {
        New-CsCheck 'Processor idle states' 'warn' 'off in the active power plan. That costs boost clock and a lot of power, and this tool did not do it'
    } else { New-CsCheck 'Processor idle states' 'ok' 'on' }
}

# ---------------------------------------------------------------- start-up time
# Boot time as Windows measured it. $null when there is no record of THIS boot: after Extreme Experimental the service that
# writes it is off, and the last record would be the one from before.
function Select-CsBootMs($Records, [datetime]$BootedAt) {
    $r = $Records | Where-Object { $_ -and $_.Time -gt $BootedAt } | Sort-Object Time | Select-Object -Last 1
    if ($r) { [int]$r.BootMs } else { $null }
}

function Get-CsBootMs([datetime]$BootedAt) {
    try {
        $records = foreach ($e in @(Get-WinEvent -FilterHashtable @{ LogName = 'Microsoft-Windows-Diagnostics-Performance/Operational'; Id = 100 } -MaxEvents 3 -ErrorAction Stop)) {
            $data = @(([xml]$e.ToXml()).Event.EventData.Data | Where-Object { $_.Name -eq 'BootTime' })
            if ($data.Count) { [pscustomobject]@{ Time = $e.TimeCreated; BootMs = $data[0].'#text' } }
        }
        Select-CsBootMs $records $BootedAt
    } catch { Write-Verbose "Boot time: $($_.Exception.Message)"; $null }
}

# Seconds from the sign-in to the start of the desktop.
function Get-CsLogonSeconds([datetime]$BootedAt) {
    try {
        $logon = Get-WinEvent -FilterHashtable @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-Winlogon'; Id = 7001; StartTime = $BootedAt } -MaxEvents 1 -ErrorAction Stop
        $shell = Get-CimInstance Win32_Process -Filter "Name='explorer.exe'" -ErrorAction Stop | Sort-Object CreationDate | Select-Object -First 1
        $s = ($shell.CreationDate - $logon.TimeCreated).TotalSeconds
        if ($s -ge 0 -and $s -lt 300) { return [math]::Round($s, 1) }   # outside that, Explorer was restarted later
    } catch { Write-Verbose "Sign-in time: $($_.Exception.Message)" }
    $null
}

# ---------------------------------------------------------------- graphics driver
# Advice for the makers in this PC, from modules\GPU\GPU.psd1. NVIDIA is not in there: "cs2opt gpu nvidia-profile" reads
# the driver settings themselves.
function Get-CsGpuAdvice($C, $Gpus) {
    foreach ($v in @($Gpus | ForEach-Object { "$($_.Vendor)" } | Where-Object { $_ -and $C.GPU.Advice.ContainsKey($_) } | Select-Object -Unique)) {
        foreach ($x in $C.GPU.Advice[$v]) { [pscustomobject]@{ Vendor = $v; Level = $x.Level; Title = $x.Title; Text = $x.Text; Source = $x.Source } }
    }
}
