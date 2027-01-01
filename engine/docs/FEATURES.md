# Features

What each step does, and where the details are. `scripts\Preview.ps1 -Profile <name>` shows the exact list for your PC.

## Steps

They run in this order. Every step only reads; the engine asks the guard, saves the old values and makes the changes.

| Step | Does | Details |
|---|---|---|
| Services | switches off services a CS2 PC does not need. Hardware, use and dependencies decide | [DEBLOAT.md](DEBLOAT.md) |
| Privacy | telemetry level, advertising ID, suggestions, tips; from Aggressive on Recall and settings sync | [DEBLOAT.md](DEBLOAT.md) |
| Shell | web search, Game Bar recording, mouse acceleration, Sticky Keys window, animations, active hours; Game Mode on | [DEBLOAT.md](DEBLOAT.md) |
| Tasks | scheduled tasks for telemetry, feedback, maps and similar | [DEBLOAT.md](DEBLOAT.md) |
| Startup | startup apps off, except game, voice, driver, peripheral, security, backup and accessibility software | [DEBLOAT.md](DEBLOAT.md) |
| CPU | reports scheduler and timer tweaks of other tools. Changes nothing without `-ResetCpuTweaks` | [CPU_POWER.md](CPU_POWER.md) |
| PowerPlan | the power profile that fits the processor. Nothing on laptops without `-PowerPlanOnLaptop` | [CPU_POWER.md](CPU_POWER.md) |
| GPU | reports. Changes only GPU scheduling, and only with `-Hags` | [below](#looked-at-and-left-out) |
| Network | power saving and discovery protocols of the adapters | [NETWORK.md](NETWORK.md) |
| CS2 | fast GPU for cs2.exe; two options on request | [below](#looked-at-and-left-out) |
| Apps | removes built-in apps. The only step that Restore cannot undo | [DEBLOAT.md](DEBLOAT.md) |

Single steps: `Apply.ps1 -Profile SafeCompetitive -Steps Network,GPU`.

## Options

For `Preview.ps1` and `Apply.ps1`. `cs2opt windows profile apply` has the same ones in small letters, for example `--keep-printer`.

| Option | Effect |
|---|---|
| `-KeepPrinter`, `-KeepBluetooth`, `-KeepWifi` | keep the services even when the hardware is not there now |
| `-KeepOneDrive` | OneDrive is not removed (Aggressive, Extreme) |
| `-KeepStartup <names>` | these startup apps stay on |
| `-KeepService <names>` | these services stay as they are |
| `-PowerProfile <name>` | `Auto` (default), `Balanced`, `LowLatency`, `MaxPerformance`, `IntelHybrid`, `AmdX3D`, `WindowsBalanced`, `None` |
| `-PowerPlanOnLaptop` | the power plan also changes on a laptop, plugged-in values only |
| `-ResetCpuTweaks` | scheduler and timer values back to the Windows defaults |
| `-ResetTcp` | TCP settings back to the Windows defaults |
| `-Hags` | hardware-accelerated GPU scheduling on. Can help or hurt: measure |
| `-QosDscp` | marks CS2 traffic for your own router. Useless when the router ignores it |
| `-PreferWifi5GHz` | Intel Wi-Fi adapters prefer 5 GHz |
| `-NoFullscreenOptimizations` | compatibility flag for cs2.exe. No proven gain |
| `-DefenderExclusion` | Defender does not scan the CS2 folder. A security cost: malware in that folder is not found |

## Reports that change nothing

| Script | In the app | Shows |
|---|---|---|
| `Audit.ps1` | `windows audit` | processes, memory, hardware, power plan, sound, interrupts, start-up time, driver advice for AMD and Intel |
| `Services.ps1` | `windows services` | every service, task or app, what each profile would do with it, and why |
| `FaceitCheck.ps1` | `windows faceit` | FACEIT requirements ([FACEIT_COMPATIBILITY.md](FACEIT_COMPATIBILITY.md)) |
| `HealthCheck.ps1` | `windows healthcheck` | FACEIT requirements, essential services, network, sound, drivers, updates, recent errors |
| | `windows snapshot` | saves services, tasks, startup, adapters, power settings, apps and features, and compares two such states |

## Never changed

Secure Boot, TPM, VBS, hypervisor, Memory Integrity, IOMMU, Windows Security, driver signing, the
vulnerable driver blocklist, root certificates, Windows Time, cryptographic services, FACEIT and Steam services, boot settings
(`bcdedit`), C-states, CPU affinity, HPET and tick settings, processor mitigations.

Defender and Windows Update stay on. Set are only the active hours, no sharing of updates with other PCs, and, if you ask with
`-DefenderExclusion`, an exclusion for the CS2 folder.

## Looked at and left out

Tweaks without a documented effect, settings that cannot be restored correctly, and advice that makes things worse:
[processor](CPU_POWER.md#the-cpu-step), [power](CPU_POWER.md#power-settings-that-were-rejected), [network](NETWORK.md#myths),
[debloat](DEBLOAT.md#looked-at-and-left-out). For the graphics card and the game:

| Idea | Why not |
|---|---|
| Driver settings of AMD and Intel | no documented registry interface. Guides that write `Class\{4d36e968...}` values (`PerfLevelSrc`, `EnableUlps`, `DisableDynamicPstate`...) use undocumented switches. For NVIDIA see `cs2opt gpu nvidia-profile` |
| Maximum GPU power for everything | heat, noise and power for no proven gain; hurts laptops |
| Turning multiplane overlay off | a workaround for old driver bugs. Direct presentation of windowed games depends on it |
| Turning GPU scheduling off | Microsoft expects [no noticeable difference](https://devblogs.microsoft.com/directx/hardware-accelerated-gpu-scheduling/), and frame generation needs it |
| `TdrLevel`, `TdrDelay` | debugging values. They hide a crash instead of preventing it |
| Emptying shader caches as routine | causes the stutter it promises to cure |
| MSI mode for the graphics card | the driver decides it at installation; we found no proof that forcing it helps |
| Priority, affinity or a wrapper around `cs2.exe` | the engine never touches the process of the game |

The step `CS2` assigns the fast GPU to `cs2.exe`. If you have named a GPU for the game in Windows yourself, that stays.
