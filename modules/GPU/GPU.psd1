# GPU settings, all opt-in. Option: the switch that asks for it. Needs / Active: Get-CsGpuState
# properties that must be true before it is set, and that say it is already on.
# HAGS: 2 = on, 1 = off, missing = Windows decides.
@{
    Settings = @(
        @{ Label = 'Hardware-accelerated GPU scheduling'; Option = 'Hags'; Needs = 'HagsSupported'; Active = 'HagsEnabled'; Reboot = $true
           Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers'; Name = 'HwSchMode'; Kind = 'DWord'; Value = 2 }
    )
}
