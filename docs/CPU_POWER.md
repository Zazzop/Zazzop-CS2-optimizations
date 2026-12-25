# CPU and power plan

What the `CPU` and `PowerPlan` steps do, why, and what was looked at and left out. No FPS numbers are promised: measure on
your own PC. All power data is in `modules\PowerPlan\PowerPlan.psd1`, all CPU data in `modules\CPU\CPU.psd1`.

```
scripts\Hardware.ps1                      what this PC is and which profile fits
scripts\Hardware.ps1 -Interrupts          how the GPU and network adapters interrupt the CPU
scripts\PowerPlan.ps1                     plans and current values (read-only)
scripts\PowerPlan.ps1 -Set Auto -Preview  what would change
scripts\PowerPlan.ps1 -Set LowLatency     apply one profile, with backup
scripts\Restore.ps1                       old plan active again, our plan deleted
```

## How the power plan works

- One plan is created: `Zazzop CS2`, a copy of **your** Balanced plan under the fixed GUID
  `f68def3d-5921-4cc4-a535-9e824b43e1b1`. It is the only plan this tool writes to or deletes. Your own plans are never edited,
  so there is nothing to export: the backup holds the GUID of the plan you used and the old values of our plan.
- It is a copy of Balanced and not of High performance, on every PC:
  - Modern Standby PCs usually show only Balanced. A copy of it works there too.
  - A setting nobody changed is not stored in a plan. Windows takes it from the plan the copy descends from (observed on Windows 11 with copies of Ultimate Performance, not documented), so the tuning that
    Intel and AMD deliver for Balanced keeps applying to everything a profile does not name.
  - Your own display and sleep timeouts come along.
- Only plugged-in (AC) values are written. Battery values stay those of your Balanced plan.
- The old plan is reactivated before our plan is deleted. If the old plan is gone by then, Balanced is activated.
- Plans and settings are addressed by GUID through `powrprof.dll`, which returns error codes. No translated text is read.

### Who gets what (`PowerProfile = Auto`)

| PC | Safe | Aggressive | Extreme |
|---|---|---|---|
| Laptop | nothing | nothing | nothing |
| Laptop with `-PowerPlanOnLaptop` | as below, but at most Balanced | same | same |
| Virtual machine | nothing | nothing | nothing |
| AMD X3D with extra cache on one of two dies | AmdX3D | AmdX3D | AmdX3D |
| Other two-die AMD with 12 or more cores and AMD's provisioning or V-Cache service | AmdX3D | AmdX3D | AmdX3D |
| Intel with P- and E-cores | IntelHybrid | IntelHybrid | IntelHybrid |
| Another CPU with two kinds of cores, or an unreadable layout | Balanced | Balanced | Balanced |
| Desktop with one kind of core | Balanced | LowLatency | MaxPerformance |

On Safe a plan other than Balanced is somebody's choice and is kept (except for AmdX3D). A policy that sets the plan always wins.
`PowerProfile` can also be `None`, the name of a profile, or `WindowsBalanced`: back to the unchanged Balanced plan of Windows.

## Every setting that is written

"Windows" is what the Balanced and High performance plans of Windows 11 (26H2) hold for plugged-in operation; vendors change
some of it. A dash means: the value of your Balanced plan. The AmdX3D profile writes nothing at all.

| Setting (powercfg name, GUID) | Windows: Balanced / High perf. | Balanced | LowLatency | MaxPerformance | IntelHybrid |
|---|---|---|---|---|---|
| Energy performance preference (`PERFEPP`, `36687f9e-e3a5-4dbf-b1dc-15eb381c6863`) | 33 / 0 | 25 | 0 | 0 | 25 |
| The same for efficiency class 1 and 2 (`PERFEPP1` `...6864`, `PERFEPP2` `...6865`) | 33 / 0 | 25 | 0 | 0 | 25 |
| Turbo mode (`PERFBOOSTMODE`, `be337238-0d82-4146-a960-4f3749d470c7`) | 2 / 2 | - | 2 | 2 | - |
| Minimum processor state (`PROCTHROTTLEMIN`, `893dee8e-2bef-41e0-89c6-b55d0929964c`, class 1 `...964d`) | 5 / 100 | - | - | 100 | - |
| Maximum processor state (`PROCTHROTTLEMAX`, `bc5038f7-23e0-4960-96da-33abaf5935ec`, class 1 `...35ed`) | 100 / 100 | 100 | 100 | 100 | 100 |
| Cores that are never parked (`CPMINCORES`, `0cc5b647-c1df-4637-891a-dec35c318583`), only on a CPU with one kind of core | 100 / 100 | - | 100 | 100 | - |
| PCI Express link power saving (`ASPM`, `ee12f906-d277-404b-b6da-e5fa1a576df5`) | 1 / 0 | - | 0 | 0 | 0 |

Subgroups: processor `54533251-82be-4824-96c1-47b60b740d00`, PCI Express `501a4d13-42af-4429-9fd1-a8218c268e20`.
All GUIDs were compared with `powercfg /qh` on Windows 11 build 26300.

| Setting | Why, and what it can do | Source |
|---|---|---|
| Energy preference | A hint to the CPU's own clock control: 0 asks for speed, 100 for saving. It decides how fast clocks rise under changing load, which is what a frame limiter or a CPU-bound game produces. 0 is the High performance value, 25 is what Windows' "Best performance" power mode uses on an Intel PC (Microsoft's own example uses 30). Costs some watts. | [PerfEnergyPreference](https://learn.microsoft.com/windows-hardware/customize/power-settings/options-for-perf-state-engine-perfenergypreference), [server tuning guide](https://learn.microsoft.com/windows-server/administration/performance-tuning/hardware/power/power-performance-tuning), [power modes](https://learn.microsoft.com/windows-hardware/customize/desktop/customize-power-slider) |
| Turbo mode | 2 is already the default. Set only to undo a plan in which somebody turned turbo off. No effect on CPUs that control their clock themselves (HWP). | [PerfBoostMode](https://learn.microsoft.com/windows-hardware/customize/power-settings/options-for-perf-state-engine-perfboostmode) |
| Minimum state 100 | Clocks never drop on purpose. Microsoft names it for "ultra-low latency" and fixed-clock tests. More heat all the time, and heat can lower the turbo clock, so only MaxPerformance has it. Idle states keep working. | [server tuning guide](https://learn.microsoft.com/windows-server/administration/performance-tuning/hardware/power/power-performance-tuning) |
| Maximum state 100 | Undoes the "99% to turn turbo off" advice for laptops. | [MaxPerformance](https://learn.microsoft.com/windows-hardware/customize/power-settings/options-for-perf-state-engine-maxperformance) |
| No parked cores | A parked core has to be woken first. 100 turns the parking algorithm off. On most desktop CPUs plugged-in Balanced already has 100, so usually nothing changes. Not set where parking has a job: see below. | [CPMinCores](https://learn.microsoft.com/windows-hardware/customize/power-settings/options-for-core-parking-cpmincores) |
| Link power saving off | An idle PCI Express link otherwise sleeps and has to wake up for the next transfer. Matters after pauses, not while the GPU is busy. | [Link state power management](https://learn.microsoft.com/windows-hardware/customize/power-settings/pci-express-settings-link-state-power-management) |

### Why X3D CPUs with two dies get plain Balanced

On a 7950X3D, 9950X3D and their siblings the game has to stay on the die with the extra cache. AMD's chipset driver and Game Mode
do that by parking the other die. A plan that forbids parking (High performance, Ultimate Performance, many "gaming" plans)
works against it. AMD delivers its values as a tuning package for Balanced, so this profile leaves the plan exactly as Windows and AMD made
it. It only switches back to Balanced if another plan is active. You also need the AMD chipset driver and Game Mode on.
Sources: Microsoft on [vendor tuning and the Game Mode profile](https://learn.microsoft.com/windows-hardware/customize/power-settings/configure-processor-power-management-options),
[PC Games Hardware](https://www.pcgameshardware.de/Ryzen-9-7950X3D-CPU-279466/News/Bug-bei-AMD-3D-V-Cache-Optimizer-1414574/) on the parking of the second die.
No official AMD page was found that names Balanced as a requirement. That part rests on user reports such as [this one](https://community.amd.com/t5/pc-processors/upgrading-from-7800x3d-to-7950x3d/m-p/701470).

### Why hybrid Intel CPUs keep scheduling and parking

Windows uses Thread Director and Intel's tuning package (PPM) to place threads. Intel measured its largest gains from that package on the
Balanced plan and names core parking and clock ramping as things it controls ([Intel field update](https://cdrdv2-public.intel.com/845102/Intel-Core-Ultra-200S-Field-Update-2.pdf)).
The heterogeneous policies (`HETEROPOLICY`, `SCHEDPOLICY`, `SHORTSCHEDPOLICY`) are "automatic" by default, and Microsoft asks
not to change processor settings without the CPU vendor.

## The CPU step

It changes nothing by default. It lists values that differ from the Windows default, usually left by another tool, and with the
option `ResetCpuTweaks` it puts the defaults back (with backup).

| Tweak | What it really does | Verdict |
|---|---|---|
| `SystemResponsiveness` 0 or 10 | MMCSS keeps 20% of the CPU for other threads while threads that registered with it (audio, video) run hot. Values below 10 count as 20, so the popular 0 is the default. 10 is real, but only registered threads gain; no sign was found that CS2's game threads are registered. An earlier version set 10 in Extreme; it is no longer applied. [Microsoft](https://learn.microsoft.com/windows/win32/procthread/multimedia-class-scheduler-service) | rejected |
| `NetworkThrottlingIndex` 0xFFFFFFFF | While media plays, network processing is limited to 10 packets per millisecond. CS2 needs a few hundred packets per second. The old Microsoft article (KB 948066) is offline; this rests on secondary sources. `-ResetTcp` puts it back. | rejected |
| MMCSS `Games` task (`GPU Priority`, `SFIO Priority`, `Priority`) | Only for programs that register as "Games". Microsoft: GPU Priority "is not yet used", SFIO Priority "is not used". [Microsoft](https://learn.microsoft.com/windows/win32/procthread/multimedia-class-scheduler-service) | placebo |
| `Win32PrioritySeparation` 0x26, 0x2A, 0x18 ... | The default 2 already means short, variable time slices with 3:1 for the program in front. 0x26 is the same thing written out. The others are worse or different without evidence for a gain. [Microsoft](https://learn.microsoft.com/archive/blogs/embedded/master-your-quantum) | rejected |
| `GlobalTimerResolutionRequests` 1 | Since Windows 10 2004 a timer request counts for the program that made it. This value brings back the old behaviour where every program gets the finest one. CS2's own request works without it; the others only wake up more often. Not documented by Microsoft. [timeBeginPeriod](https://learn.microsoft.com/windows/win32/api/timeapi/nf-timeapi-timebeginperiod) | rejected |
| Timer resolution tools (0.5 ms) | Same reason: they cannot change the timer of another process. | rejected |
| `PowerThrottlingOff` 1 | The program in front is never throttled. Plugged in, only programs that ask for it (EcoQoS) are. Turning that off gives background work more CPU. [Microsoft](https://learn.microsoft.com/windows/win32/procthread/quality-of-service) | rejected, counterproductive |
| `DisablePagingExecutive` 1 | For debugging drivers. With enough RAM kernel code is not paged out anyway. [Microsoft](https://learn.microsoft.com/previous-versions/windows/it-pro/windows-server-2003/cc757875(v=ws.10)) | rejected |
| `LargeSystemCache` 1 | For file servers: takes memory from programs. | rejected, harmful |
| Memory compression off | It only works when RAM gets short, and then the alternative is the page file, which is slower. No measurement for CS2 found. More RAM or fewer programs is the fix. | rejected |
| Game Mode | On by default and documented; needed on two-die X3D. The `Shell` step makes sure that it is on. | done elsewhere |
| Core Isolation (VBS, memory integrity) | Microsoft says it can cost performance in some games ([support article](https://support.microsoft.com/topic/a255f612-2949-4373-a566-ff6f3f474613)). It is a security feature and FACEIT can require it. | only reported, never changed |
| CPU affinity, disabled E-cores, SMT or C-states off, HPET and tick settings, process priority of cs2.exe | Break scheduling, turbo or anti-cheat expectations. | never |

## Power settings that were rejected

| Setting | Why not |
|---|---|
| USB selective suspend off | "Microsoft strongly recommends not disabling selective suspend" ([USB drivers](https://learn.microsoft.com/windows-hardware/drivers/usbcon/usb-selective-suspend)). A device sleeps only when its driver reports it idle, and High performance leaves it on as well. If one device drops out, turn it off for that device in Device Manager. |
| Wireless adapter power saving | Plugged-in Balanced already is at "maximum performance". |
| Idle states off (`IDLEDISABLE`) | Heat goes up and boost clock down. Never written; `PowerPlan.ps1` warns when another tool did it. |
| High performance / Ultimate Performance as they are | They differ from Balanced in the settings above, plus disk and sleep settings. They lose vendor tuning, are hidden on Modern Standby PCs, and disturb two-die X3D CPUs. On the test PC Ultimate Performance had the same energy preference, turbo mode, minimum state and parking values as High performance. |
| Performance check interval, increase and decrease thresholds and policies | Only for CPUs without their own clock control. Microsoft: "only applies to Non-HWP systems". |
| Display and sleep timeouts | Not a performance setting, and a personal choice. |
| Hibernation off (`powercfg /h off`) | Frees disk space, no effect on latency. Turning it on again does not bring back the size and type of the hibernation file or Fast Startup as they were, so it could not be restored correctly. |
| Turning Modern Standby off (`PlatformAoAcOverride`) | Undocumented, and Microsoft does not support switching the sleep model without reinstalling Windows. |
| CPU power limits (PL1, PL2, PPT) | Only a kernel driver can read or write them. This tool loads none. Use the BIOS. |

Power mode: Windows may still show its "Power mode" list for our plan, because it descends from Balanced. A power mode other than
"Balanced" brings its own energy preference, which can take the place of the one in the plan. `PowerPlan.ps1` shows the mode.

## Interrupts

`Hardware.ps1 -Interrupts` shows whether the GPU and network adapters use message-signaled interrupts (MSI), read from the interrupt numbers
Windows assigned, and which devices share an old-style interrupt line. Current drivers use MSI on their own. This tool does not write
`MSISupported`: [Microsoft documents it](https://learn.microsoft.com/windows-hardware/drivers/kernel/enabling-message-signaled-interrupts-in-the-registry) for driver installation files,
and forcing it on a device that does not support it can stop the PC from starting. The same goes for interrupt affinity and priority.

### Finding a driver with high DPC times

While a driver handles an interrupt (ISR and DPC), no program runs on that CPU core. Windows does not show per driver how long that takes; a trace does.

1. `scripts\Benchmark.ps1 -Save idle` shows DPC and interrupt time per CPU. If one CPU is far above the others while the PC idles, go on.
2. Close the game and the FACEIT client. In a terminal as administrator (WPR is part of Windows 11):
   ```
   wpr -start GeneralProfile -filemode
   (wait for the problem, one minute at most)
   wpr -stop "%USERPROFILE%\Desktop\dpc.etl"
   ```
   The built-in `CPU` profile does not record DPCs and interrupts. `GeneralProfile` does.
3. Open the file in Windows Performance Analyzer ([Windows ADK](https://learn.microsoft.com/windows-hardware/get-started/adk-install)):
   Computation > DPC/ISR > "DPC/ISR Duration by CPU, Module, Function". Sort by the longest single duration. Background: [CPU analysis](https://learn.microsoft.com/windows-hardware/test/wpt/cpu-analysis).
4. Update or roll back the driver of that file. Usual names: `ndis.sys` with a network driver, `nvlddmkm.sys` (NVIDIA), `amdkmdag.sys` (AMD),
   `dxgkrnl.sys` (graphics), `USBXHCI.SYS` (USB), `storport.sys` (storage), `ACPI.sys` (BIOS).

The trace contains names of programs and files. Do not post it in public.

## CPU detection

`Get-CsCpu` uses `GetLogicalProcessorInformationEx`: cores with their efficiency class, every L3 cache with its size, NUMA nodes. X3D with
one fast die is recognised by the caches, or by the name if Windows does not report them. A desktop with a UPS counts as a desktop, although
the UPS shows up as a battery. When the type of PC is unclear it counts as a laptop, and its plan is left alone.
Memory below its rated speed is found from the module data and the part number. Some makers encode the speed differently; then the report says nothing.
