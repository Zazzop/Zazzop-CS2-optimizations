# GPU

`scripts\Gpu.ps1` reads and explains. The only thing this module can change is hardware-accelerated GPU scheduling, and
only when you ask for it with `-Hags`. Restore puts it back.

| Command | Does |
|---|---|
| `Gpu.ps1` | report, checks and guidance for your GPUs |
| `Gpu.ps1 -Json` | the same data for a program; no user name, address or serial number in it |
| `Gpu.ps1 -Bottleneck -Seconds 60` | start it, go back to CS2 and play: says what limits the frame rate |

## What is read, and how

| Item | Source | Limits |
|---|---|---|
| Vendor | PCI vendor ID | works in every Windows language |
| Driver version | NVIDIA: last five digits of the Windows version (32.0.15.6094 is 560.94). Intel: last two parts. AMD: `RadeonSoftwareVersion` in the driver key | on AMD only the Windows version is shown when that value is missing |
| Integrated or discrete | vendor and model name | best effort; "unknown" for names it does not know |
| Memory | `HardwareInformation.qwMemorySize` | the WMI value stops at 4 GB and is only the fallback |
| PCIe link | `DEVPKEY_PciDevice_CurrentLinkSpeed`, `...Width`, `Max...` | the generation drops while the GPU is idle. Cards with their own PCIe switch (newer AMD, Intel Arc) are read at the switch port that faces the slot |
| Resizable BAR | largest memory range Windows gave the card: more than 256 MB means on | cannot tell "off" from "not supported" |
| Display on the wrong GPU | adapter that owns the desktop | a warning only on a desktop PC. On a hybrid laptop it is the normal state |
| GPU scheduling (HAGS) | asks the graphics kernel | none |
| Multiplane overlay | `OverlayTestMode` | only reported |
| Windowed optimizations, variable refresh rate | `DirectXUserGlobalSettings` | the switches are documented, this value is not: read, never written |
| Shader caches | size of the known folders | never emptied |

G-SYNC or FreeSync capability of a display and the state of the vendor's own settings are **not** read. That needs the
vendor's SDK, and CS2 itself notices when G-SYNC is on and V-Sync or Reflex is missing.

## Bottleneck

It asks Windows every 2.5 seconds for the 3D load of the game and the load of each CPU thread (the classes
`Win32_PerfFormattedData_GPUPerformanceCounters_GPUEngine` and `..._Counters_ProcessorInformation`) and takes the median.
It never opens the process of the game and does not read its memory. That is by design, because of FACEIT.

| Median | Limit set in CS2 | Verdict |
|---|---|---|
| GPU 92 % or more | any | GPU-bound |
| GPU 85 to 92 % | any | unclear |
| GPU below 85 %, busiest CPU thread 80 % or more | no | CPU-bound |
| GPU below 85 %, busiest CPU thread below 80 % | yes | fps-capped |
| everything else | | unclear, with the reason |

The numbers are a rule of thumb of this project, not a standard. Windows moves the main thread of a game between cores, so a
CPU limit can hide behind a moderate load; then the answer is "unclear" and not a guess. A limit in the driver, RTSS or by Reflex
cannot be seen. GPU load does not say how high the GPU clocks: with a limit, a card can show high load at a low clock.

## Guidance per vendor

The text is data in `modules\GPU\GPU.psd1` with a source for each entry. Checked on 2026-12-25.

**NVIDIA**
- Reflex on. NVIDIA: when Reflex and Ultra Low Latency are both on, Reflex takes over
  ([latency guide](https://www.nvidia.com/en-us/geforce/guides/system-latency-optimization-guide)).
- With a G-SYNC display, Valve recommends G-SYNC, V-Sync and Reflex together. The game then stays slightly below the refresh
  rate by itself ([Steam Support](https://help.steampowered.com/en/faqs/view/418E-7A04-B0DA-9032)).
- Shader cache: the driver offers up to 100 GB or unlimited, and a new driver empties it
  ([Control Panel help](https://www.nvidia.com/content/Control-Panel-Help/vLatest/en-us/mergedProjects/nv3d/Manage_3D_Settings_(reference).htm)).
  "10 GB or more" is our suggestion, not NVIDIA's.
- "Prefer maximum performance" only for `cs2.exe` and only when the clock drops.

**AMD**
- Anti-Lag 2 is part of CS2 and officially supported since Adrenalin 24.6.1
  ([release notes](https://www.amd.com/en/resources/support-articles/release-notes/RN-RAD-WIN-24-6-1.html)). The current game
  still has it in its video menu.
- The old Anti-Lag+ (Adrenalin 23.10.1, October 2023) changed code inside the game and led to VAC bans. Valve reversed them and
  added a check for such drivers ([report](https://www.tomshardware.com/news/counter-strike-2-check-amd-drivers-anti-lag-plus-prevent-bans)).
- FreeSync on, with a limit a little below the refresh rate.

**Intel**
- CS2 has no Xe Low Latency. The driver has its own Low Latency Mode for DirectX 9 and 11 games
  ([Intel Graphics Software](https://www.intel.com/content/www/us/en/products/docs/arc-discrete-graphics/software/arc-control.html)).
  We found no measurement of it in CS2.

## Investigated, not implemented

| Idea | Why not |
|---|---|
| Writing NVIDIA, AMD or Intel driver settings | no documented registry interface; NVIDIA profiles are a binary store behind NVAPI. Guides that write `Class\{4d36e968...}` values (`PerfLevelSrc`, `EnableUlps`, `DisableDynamicPstate`...) use undocumented switches |
| Forcing maximum GPU power for everything | heat, noise and power for no proven gain; hurts laptops |
| Turning multiplane overlay off | a workaround for old driver bugs. Direct presentation of windowed games depends on it |
| Writing `DirectXUserGlobalSettings` | not documented by Microsoft; the switches are in Settings > System > Display > Graphics |
| Turning HAGS off | Microsoft expects no noticeable difference, and frame generation needs it. We found no solid measurement for CS2 |
| `TdrLevel`, `TdrDelay` | debugging values. They hide a crash instead of preventing it |
| Emptying shader caches | causes the stutter it promises to cure |
| nvidia-smi | everything needed is available without it |
| MSI mode for the GPU | the driver decides it at installation; we found no proof that forcing it helps |

More: [HAGS](https://devblogs.microsoft.com/directx/hardware-accelerated-gpu-scheduling/),
[optimizations for windowed games](https://devblogs.microsoft.com/directx/updates-in-graphics-and-gaming/),
[variable refresh rate](https://devblogs.microsoft.com/directx/os-variable-refresh-rate/).
