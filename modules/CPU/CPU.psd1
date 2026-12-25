# Scheduler, timer and memory values that "optimizers" like to change. This tool makes none of these tweaks: none has evidence
# of helping CS2 on Windows 11 (docs\CPU_POWER.md goes through them one by one). The step reports values that differ from
# the default, and -ResetCpuTweaks puts the default back.
@{
    # Default: what a clean Windows 11 client has or treats a missing value as. MissingIsDefault: absent means the same.
    Defaults = @(
        # 20% of the CPU stays available to other threads while MMCSS threads run; below 10 counts as 20.
        # https://learn.microsoft.com/windows/win32/procthread/multimedia-class-scheduler-service
        @{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; Name = 'SystemResponsiveness'; Kind = 'DWord'; Value = 20; SameAs = @(0, 1, 2, 3, 4, 5, 6, 7, 8, 9); Why = 'only applies to threads that register with MMCSS (audio, video)' }
        @{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile'; Name = 'NetworkThrottlingIndex'; Kind = 'DWord'; Value = 10; Why = 'limits network work to 10 packets per ms only while media plays; CS2 needs a fraction of one' }
        # 2 already means short, variable time slices and three times as much time for the program in front.
        # https://learn.microsoft.com/archive/blogs/embedded/master-your-quantum
        @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\PriorityControl'; Name = 'Win32PrioritySeparation'; Kind = 'DWord'; Value = 2; SameAs = @(38); Why = 'the default already favours the program in front; 38 (0x26) means the same' }
        # https://learn.microsoft.com/windows/win32/api/timeapi/nf-timeapi-timebeginperiod
        @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\kernel'; Name = 'GlobalTimerResolutionRequests'; Kind = 'DWord'; Value = 0; MissingIsDefault = $true; Why = 'makes the timer request of any program count for all of them: more wake-ups, and CS2 gets its own request anyway' }
        # https://learn.microsoft.com/windows/win32/procthread/quality-of-service
        @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\Power\PowerThrottling'; Name = 'PowerThrottlingOff'; Kind = 'DWord'; Value = 0; MissingIsDefault = $true; Why = 'plugged in, Windows only slows down programs that ask for it, never the one in front' }
        # https://learn.microsoft.com/previous-versions/windows/it-pro/windows-server-2003/cc757875(v=ws.10)
        @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management'; Name = 'DisablePagingExecutive'; Kind = 'DWord'; Value = 0; MissingIsDefault = $true; Why = 'for driver debugging; keeps kernel code in RAM that Windows would keep there anyway unless RAM is short' }
        @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management'; Name = 'LargeSystemCache'; Kind = 'DWord'; Value = 0; MissingIsDefault = $true; Why = 'for file servers: favours the file cache over programs' }
    )
}
