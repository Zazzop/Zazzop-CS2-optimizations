@{
    Safe = @{ Registry = @() }
    Aggressive = @{ Registry = @() }
    Extreme = @{
        Registry = @(
            # MMCSS: 10 is the real minimum (lower values count as 20). No effect on CS2 has been measured
            @{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; Name = 'SystemResponsiveness'; Kind = 'DWord'; Value = 10 }
        )
    }
    Retired = @{}
}
