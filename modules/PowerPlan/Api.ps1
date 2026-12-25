# Windows power plan API (powrprof.dll). Plans and settings are GUIDs and every call returns an error code, so nothing
# depends on the language of Windows, unlike the output of powercfg.
# https://learn.microsoft.com/windows/win32/power/power-policy-settings

function Initialize-CsPowerApi {
    if ('ZazzopCs2.Power' -as [type]) { return }
    Add-Type -ErrorAction Stop -TypeDefinition @"
using System;
using System.Collections.Generic;
using System.ComponentModel;
using System.Runtime.InteropServices;
using System.Text;
namespace ZazzopCs2 {
    public static class Power {
        [DllImport("powrprof.dll")] static extern uint PowerGetActiveScheme(IntPtr root, out IntPtr scheme);
        [DllImport("powrprof.dll")] static extern uint PowerSetActiveScheme(IntPtr root, ref Guid scheme);
        [DllImport("powrprof.dll")] static extern uint PowerEnumerate(IntPtr root, IntPtr scheme, IntPtr sub, uint what, uint index, byte[] buffer, ref uint size);
        [DllImport("powrprof.dll")] static extern uint PowerReadFriendlyName(IntPtr root, ref Guid scheme, IntPtr sub, IntPtr setting, byte[] buffer, ref uint size);
        [DllImport("powrprof.dll")] static extern uint PowerWriteFriendlyName(IntPtr root, ref Guid scheme, IntPtr sub, IntPtr setting, byte[] buffer, uint size);
        [DllImport("powrprof.dll")] static extern uint PowerWriteDescription(IntPtr root, ref Guid scheme, IntPtr sub, IntPtr setting, byte[] buffer, uint size);
        [DllImport("powrprof.dll")] static extern uint PowerReadACValueIndex(IntPtr root, ref Guid scheme, ref Guid sub, ref Guid setting, out uint value);
        [DllImport("powrprof.dll")] static extern uint PowerReadDCValueIndex(IntPtr root, ref Guid scheme, ref Guid sub, ref Guid setting, out uint value);
        [DllImport("powrprof.dll")] static extern uint PowerWriteACValueIndex(IntPtr root, ref Guid scheme, ref Guid sub, ref Guid setting, uint value);
        [DllImport("powrprof.dll")] static extern uint PowerDuplicateScheme(IntPtr root, ref Guid source, ref IntPtr target);
        [DllImport("powrprof.dll")] static extern uint PowerDeleteScheme(IntPtr root, ref Guid scheme);
        [DllImport("powrprof.dll")] static extern uint PowerSettingAccessCheck(uint what, IntPtr setting);
        [DllImport("powrprof.dll")] static extern uint PowerGetEffectiveOverlayScheme(out Guid mode);
        [DllImport("powrprof.dll")] static extern byte GetPwrCapabilities(byte[] caps);
        [DllImport("kernel32.dll")] static extern IntPtr LocalFree(IntPtr p);

        static void Check(uint error) { if (error != 0) throw new Win32Exception((int)error); }

        public static Guid GetActive() {
            IntPtr p; Check(PowerGetActiveScheme(IntPtr.Zero, out p));
            try { return (Guid)Marshal.PtrToStructure(p, typeof(Guid)); } finally { LocalFree(p); }
        }
        public static void SetActive(Guid scheme) { Check(PowerSetActiveScheme(IntPtr.Zero, ref scheme)); }
        public static Guid[] List() {
            List<Guid> found = new List<Guid>();
            for (uint i = 0; ; i++) {
                byte[] b = new byte[16]; uint size = 16;
                uint e = PowerEnumerate(IntPtr.Zero, IntPtr.Zero, IntPtr.Zero, 16, i, b, ref size);
                if (e == 259) return found.ToArray();   // ERROR_NO_MORE_ITEMS
                Check(e);
                found.Add(new Guid(b));
            }
        }
        public static string GetName(Guid scheme) {
            uint size = 0;
            PowerReadFriendlyName(IntPtr.Zero, ref scheme, IntPtr.Zero, IntPtr.Zero, null, ref size);
            if (size == 0) return "";
            byte[] b = new byte[size];
            return PowerReadFriendlyName(IntPtr.Zero, ref scheme, IntPtr.Zero, IntPtr.Zero, b, ref size) == 0 ? Encoding.Unicode.GetString(b).TrimEnd('\0') : "";
        }
        // -1 when this Windows does not know the setting or the plan.
        public static long Read(Guid scheme, Guid sub, Guid setting, bool battery) {
            uint v;
            uint e = battery ? PowerReadDCValueIndex(IntPtr.Zero, ref scheme, ref sub, ref setting, out v) : PowerReadACValueIndex(IntPtr.Zero, ref scheme, ref sub, ref setting, out v);
            if (e == 2) return -1;   // ERROR_FILE_NOT_FOUND
            Check(e);
            return v;
        }
        public static void WriteAc(Guid scheme, Guid sub, Guid setting, uint value) { Check(PowerWriteACValueIndex(IntPtr.Zero, ref scheme, ref sub, ref setting, value)); }
        public static void Copy(Guid source, Guid target, string name, string text) {
            IntPtr p = Marshal.AllocHGlobal(16);
            try {
                Marshal.StructureToPtr(target, p, false);
                IntPtr given = p;   // not NULL: the copy gets this GUID
                Check(PowerDuplicateScheme(IntPtr.Zero, ref source, ref given));
            } finally { Marshal.FreeHGlobal(p); }
            byte[] n = Encoding.Unicode.GetBytes(name + "\0"), d = Encoding.Unicode.GetBytes(text + "\0");
            Check(PowerWriteFriendlyName(IntPtr.Zero, ref target, IntPtr.Zero, IntPtr.Zero, n, (uint)n.Length));
            Check(PowerWriteDescription(IntPtr.Zero, ref target, IntPtr.Zero, IntPtr.Zero, d, (uint)d.Length));
        }
        public static void Delete(Guid scheme) { Check(PowerDeleteScheme(IntPtr.Zero, ref scheme)); }
        // ACCESS_ACTIVE_SCHEME = 19: an error means that a policy chooses the plan.
        public static bool MayActivate() { return PowerSettingAccessCheck(19, IntPtr.Zero) == 0; }
        public static Guid GetMode() { Guid g; Check(PowerGetEffectiveOverlayScheme(out g)); return g; }
        // SYSTEM_POWER_CAPABILITIES.AoAc
        public static bool ModernStandby() { byte[] c = new byte[256]; return GetPwrCapabilities(c) != 0 && c[20] != 0; }
    }
}
"@
}

function ConvertTo-CsGuid($Value) { ([guid]"$Value").ToString() }   # always lower case, no braces

function Get-CsActivePowerPlan { Initialize-CsPowerApi; [ZazzopCs2.Power]::GetActive().ToString() }

# From the registry: Windows hides some plans from the list on a Modern Standby PC, but they are there and can be activated.
function Test-CsPowerPlan([string]$Plan) {
    Test-Path -LiteralPath "HKLM:\SYSTEM\CurrentControlSet\Control\Power\User\PowerSchemes\$(ConvertTo-CsGuid $Plan)"
}

# The value for plugged-in operation, or with -Battery the other one. $null when this Windows does not have the setting.
function Get-CsPowerValue([string]$Plan, [string]$Subgroup, [string]$Setting, [switch]$Battery) {
    Initialize-CsPowerApi
    $v = [ZazzopCs2.Power]::Read([guid]$Plan, [guid]$Subgroup, [guid]$Setting, [bool]$Battery)
    if ($v -lt 0) { $null } else { $v }
}

function Set-CsActivePowerPlan([string]$Plan) {
    Initialize-CsPowerApi
    [ZazzopCs2.Power]::SetActive([guid]$Plan)
    if ([ZazzopCs2.Power]::GetActive() -ne [guid]$Plan) { throw "Windows did not switch to the power plan $Plan" }
}

function Set-CsPowerValue([string]$Plan, [string]$Subgroup, [string]$Setting, [uint32]$Value) {
    Initialize-CsPowerApi
    [ZazzopCs2.Power]::WriteAc([guid]$Plan, [guid]$Subgroup, [guid]$Setting, $Value)
    # Windows reads the values of the active plan when it is activated.
    if ([ZazzopCs2.Power]::GetActive() -eq [guid]$Plan) { [ZazzopCs2.Power]::SetActive([guid]$Plan) }
}

function Copy-CsPowerPlan([string]$Source, [string]$Target, [string]$Name, [string]$Text) {
    Initialize-CsPowerApi
    [ZazzopCs2.Power]::Copy([guid]$Source, [guid]$Target, $Name, $Text)
}

function Remove-CsPowerPlan([string]$Plan) { Initialize-CsPowerApi; [ZazzopCs2.Power]::Delete([guid]$Plan) }

# $false when group policy decides which plan is active.
function Test-CsPowerPlanFree { Initialize-CsPowerApi; [ZazzopCs2.Power]::MayActivate() }

function Get-CsPowerPlans {
    <# All plans Windows lists, plus the active one. Name is what Windows shows, in its language. #>
    [CmdletBinding()] param()
    Initialize-CsPowerApi
    $active = Get-CsActivePowerPlan
    foreach ($g in @(@([ZazzopCs2.Power]::List() | ForEach-Object { $_.ToString() }) + $active | Select-Object -Unique)) {
        [pscustomobject]@{ Guid = $g; Name = [ZazzopCs2.Power]::GetName([guid]$g); Active = $g -eq $active }
    }
}

# The power mode of Settings > System > Power ("Best performance" ...), and Modern Standby. $null when Windows does not say.
function Get-CsPowerMode {
    Initialize-CsPowerApi
    $mode = $null; $standby = $null
    try { $mode = [ZazzopCs2.Power]::GetMode().ToString() } catch { Write-Verbose "Power mode: $(Get-CsErrorText $_)" }
    try { $standby = [ZazzopCs2.Power]::ModernStandby() } catch { Write-Verbose "Modern Standby: $(Get-CsErrorText $_)" }
    [pscustomobject]@{ Mode = $mode; ModernStandby = $standby }
}
