# Read-only checks around CS2. Everything is guidance: nothing here changes a setting, and no game process is opened.

# One check for each launch option that is not plainly fine.
function Get-CsLaunchOptionChecks($C, [object[]]$Options) {
    foreach ($x in @($Options | Where-Object { $_ })) {
        $known = @($C.CS2.LaunchOptions | Where-Object { $_.Name -eq $x.Name }) | Select-Object -First 1
        $label = "$($x.Name) $($x.Value)".Trim()
        if (-not $known) { New-CsCheck $label 'skip' 'not in the list of this tool' }
        elseif ($known.Status -eq 'harmful') { New-CsCheck $label 'warn' "remove it: $($known.Why)" }
        elseif ($known.Status -eq 'obsolete') { New-CsCheck $label 'warn' "does nothing, remove it: $($known.Why)" }
        elseif ($known.Status -eq 'unproven') { New-CsCheck $label 'skip' "no known effect, can be removed: $($known.Why)" }
        else { New-CsCheck $label 'ok' $known.Why }
    }
}

# What is left when the options that hurt or do nothing are taken out. Unknown ones stay: they may be there for a reason.
function Get-CsCleanLaunchOptions($C, [object[]]$Options) {
    $drop = @($C.CS2.LaunchOptions | Where-Object { $_.Status -in 'harmful', 'obsolete', 'unproven' } | ForEach-Object { $_.Name })
    @($Options | Where-Object { $_ -and $drop -notcontains $_.Name } | ForEach-Object { "$($_.Name) $($_.Value)".Trim() }) -join ' '
}

function Get-CsOverlayChecks($C) {
    $running = @(Get-Process -ErrorAction SilentlyContinue | ForEach-Object { $_.Name })
    $seen = @()
    foreach ($o in $C.CS2.Overlays) {
        if ($running -notcontains $o.Process -or $seen -contains $o.Name) { continue }
        $seen += $o.Name
        # Whether its overlay is on cannot be seen from outside, so this is a hint and not a warning.
        New-CsCheck $o.Name 'skip' "is running. If you do not need its overlay or recording in CS2: $($o.Off)"
    }
    if (-not $seen.Count) { New-CsCheck 'Overlays' 'ok' 'no known overlay or recorder is running' }
}

# The values behind Settings > Gaming > Captures. Missing means off for background recording and on for captures.
function Get-CsCaptureCheck {
    $key = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\GameDVR'
    $policy = Get-CsRegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\GameDVR' 'AllowGameDVR'
    if ($policy -eq 0 -or (Get-CsRegValue $key 'AppCaptureEnabled') -eq 0) { New-CsCheck 'Windows background recording' 'ok' 'off, captures are switched off' }
    elseif ((Get-CsRegValue $key 'HistoricalCaptureEnabled') -eq 1) { New-CsCheck 'Windows background recording' 'warn' 'on: Settings > Gaming > Captures > Record what happened' }
    else { New-CsCheck 'Windows background recording' 'ok' 'off' }
}

function Get-CsMouseCheck {
    $speed = Get-CsRegValue 'HKCU:\Control Panel\Mouse' 'MouseSpeed'
    if ("$speed" -eq '0') { New-CsCheck 'Mouse acceleration in Windows' 'ok' 'off' }
    else { New-CsCheck 'Mouse acceleration in Windows' 'warn' 'on ("Enhance pointer precision"). It changes the desktop and menus; CS2 has no raw input switch, unlike CS:GO, so test your aim after a change' }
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

function Get-CsCs2VideoChecks($Account, $Displays) {
    $v = $Account.Video
    if (-not $v) { return New-CsCheck 'Video settings' 'skip' 'cs2_video.txt not found: start CS2 once with this account' }
    switch ($v.DisplayMode) {
        'fullscreen' { New-CsCheck 'Display mode' 'ok' 'fullscreen' }
        'unknown' { New-CsCheck 'Display mode' 'skip' 'not readable' }
        default { New-CsCheck 'Display mode' 'warn' "$($v.DisplayMode): the desktop sets the refresh rate. Fullscreen is the simplest way to the lowest delay" }
    }
    $max = @($Displays | ForEach-Object { $_.MaxRefreshHz } | Measure-Object -Maximum).Maximum
    if ($v.DisplayMode -eq 'fullscreen' -and $v.RefreshHz -and $max -gt $v.RefreshHz + 1) {
        New-CsCheck 'Refresh rate in CS2' 'warn' "$($v.RefreshHz) Hz saved in the game, a display of this PC can do $max Hz: check Settings > Video > Advanced"
    }
    if ($v.LowLatency -eq 0) { New-CsCheck 'NVIDIA Reflex / AMD Anti-Lag 2' 'warn' 'off in CS2: Settings > Video > Advanced Video' }
    elseif ($v.LowLatency) { New-CsCheck 'NVIDIA Reflex / AMD Anti-Lag 2' 'ok' $(if ($v.LowLatency -eq 2) { 'on + boost' } else { 'on' }) }
    if ($v.VSync -eq $true) { New-CsCheck 'V-Sync' 'skip' 'on: right together with G-SYNC and Reflex, adds delay without them' }
}

function Get-CsCs2Checks {
    <# All checks as rows of Check, Status, Detail. Read-only. #>
    [CmdletBinding()] param($Info = (Get-CsCs2Info))
    $c = Get-CsCatalog
    if (-not $Info.SteamFound) { New-CsCheck 'Steam' 'skip' 'not found for this Windows account' }
    if ($Info.InstallState -eq 'installed') { New-CsCheck 'CS2' 'ok' "installed, build $($Info.BuildId)" }
    else { New-CsCheck 'CS2' $(if ($Info.SteamFound) { 'warn' } else { 'skip' }) $Info.InstallState }
    foreach ($lib in @($Info.Libraries | Where-Object { -not $_.Connected })) { New-CsCheck 'Steam library' 'warn' "$($lib.Path) is not connected" }

    $displays = @(try { Get-CsDisplays } catch { Write-Verbose "Displays not read: $(Get-CsErrorText $_)" })
    if (@($Info.Accounts).Count) {
        $account = @($Info.Accounts)[0]   # the one in use, or the last used
        if (@($account.LaunchOptions).Count) { Get-CsLaunchOptionChecks $c $account.LaunchOptions } else { New-CsCheck 'Launch options' 'ok' 'none: the setup most players use' }
        Get-CsCs2VideoChecks $account $displays
    }
    Get-CsSettingChecks $displays | Where-Object { $_.Check -like 'Display *' -or $_.Check -eq 'Game Mode' }
    Get-CsOverlayChecks $c
    Get-CsCaptureCheck
    Get-CsMouseCheck
    Get-CsAudioCheck
    $steam = @(try { Get-CsStartupEntries | Where-Object { -not $_.Off -and [IO.Path]::GetFileName(("$($_.Target)" -replace '"', '') -replace '(?i)(\.exe).*$', '$1') -eq 'steam.exe' } } catch { Write-Verbose "Startup apps not read: $(Get-CsErrorText $_)" })
    if ($steam.Count) { New-CsCheck 'Steam at sign-in' 'skip' 'starts with Windows. Fine if you always play; else Steam > Settings > Interface' }
}

function Show-CsCs2Report {
    <# Prints what was found and the checks. Changes nothing, names no account. #>
    [CmdletBinding()] param()
    Write-Step 'Counter-Strike 2'
    $info = Get-CsCs2Info
    if ($info.Cs2Exe) { Write-Host "  $($info.Cs2Exe)" -ForegroundColor White }
    foreach ($a in $info.Accounts) {
        Write-Host "  Steam account $($a.Account)$(if ($a.InUse) { ' (in use)' }): $(@($a.Configs).Count) config file(s)$(if ($a.Video) { ", $($a.Video.DisplayMode) $($a.Video.Width)x$($a.Video.Height)" })"
    }
    if ($info.CfgFolder) { Write-Host "  autoexec.cfg: $(if ($info.HasAutoexec) { 'yes' } else { 'none' }) ($($info.CfgFolder))" }
    Write-Step 'Checks'
    foreach ($x in Get-CsCs2Checks $info) { Show-CsCheck $x }
}

function Show-CsLaunchOptions {
    <# Shows the launch options, judges each and prints the line to paste. Does not write them (see docs\CS2.md). #>
    [CmdletBinding()] param()
    $c = Get-CsCatalog
    Write-Step 'Launch options'
    $accounts = @((Get-CsCs2Info).Accounts)
    if (-not $accounts.Count) { Write-Skip 'no Steam account with CS2 found'; return }
    foreach ($a in $accounts) {
        Write-Host "  Steam account $($a.Account)$(if ($a.InUse) { ' (in use)' })" -ForegroundColor White
        if (-not @($a.LaunchOptions).Count) { Write-Host '  [+] none. Nothing to do: no launch option is needed for CS2.' -ForegroundColor Green; continue }
        foreach ($x in Get-CsLaunchOptionChecks $c $a.LaunchOptions) { Show-CsCheck $x }
        $clean = Get-CsCleanLaunchOptions $c $a.LaunchOptions
        Write-Host "  Suggested line: $(if ($clean) { $clean } else { '(empty)' })"
        if ($clean -like '*(hidden)*') { Write-Host '  (hidden) stands for a value of yours that is not printed: keep it as it is.' -ForegroundColor DarkGray }
    }
    Write-Host '  To change it: Steam > Library > right-click Counter-Strike 2 > Properties > Launch Options.'
}
