# GPU: PowerShell module and Go command

> **Done on 2026-12-31:** `GPU/Report.ps1`, `Bottleneck.ps1`, `Detect.ps1` and `scripts/Gpu.ps1` are removed; `Get-CsGpus` and the step for GPU scheduling stay. The advice for AMD and Intel (§3) is now in `windows audit`, with new sources. Dropped: the note about the shader cache size. The rest of this page is the comparison from before.

Compared on 2026-12-31: `engine/modules/GPU/*.ps1` with `internal/gpu`, `internal/hw`, `internal/display`.

**Result:** Go covers everything the module measures and changes. What is left in PowerShell is advice text for AMD and Intel (§3). The module cannot be deleted yet, because other parts of the engine call it (§4).

## 1. Feature by feature

| PowerShell | What it does | Go | State |
|---|---|---|---|
| `Get-CsGpus`, `Test-CsGpuDiscrete`, `Get-CsGpuMemoryGB` | cards, maker, kind, memory | `hardware analyze`, `gpu analyze` | same |
| `ConvertTo-CsVendorVersion`, `Get-CsGpuDriverKey` | driver version as the maker writes it | `gpu analyze`, `gpu driver` | same for NVIDIA and AMD. Intel: Go shows the full Windows version |
| driver older than a year | check | `gpu analyze` (`gpu.driver-age`); `gpu driver` compares with NVIDIA's newest | Go does more |
| `Get-CsHwSchCaps`, `Get-CsGpuState` | is GPU scheduling supported and on | `gpu hags`, `gpu analyze` | same source (graphics kernel), per card |
| `Step-GPU` (`-Hags`) | turn GPU scheduling on | `gpu hags --enable` | same, also refused without driver support |
| `OverlayTestMode` | reports disabled multiplane overlays | `gpu analyze` (`gpu.mpo`) | same, only reported |
| `Get-CsGraphicsSettings` | windowed games, variable refresh rate | `gpu hwaccel`, `gpu hags`, `gpu analyze` | same; Go can also set the first one |
| `Get-CsGpuLink`, `Get-CsSlotDevice` | PCIe lanes and generation | `gpu analyze` (`gpu.pcie`) | same, also behind the switch on newer AMD and Intel cards |
| `Test-CsResizableBar` | Resizable BAR | `gpu analyze` (`gpu.rebar`) | same |
| `Get-CsDesktopAdapters`, `Get-CsMonitorCheck` | monitor plugged into the mainboard | `gpu analyze` (`gpu.display-path`) | same |
| `Get-CsShaderCaches` | size of the shader caches | `gpu shadercache` | Go knows all these folders and more, and can empty them |
| `Get-CsLoadSample`, `Get-CsBottleneckVerdict`, `Get-CsBottleneck` | what limits the frame rate | `gpu bottleneck` | Go does more, see §2 |
| `Get-CsFrameLimits` | limits in CS2's settings | `gpu bottleneck` | same, plus the limits in NVIDIA's driver |
| `Show-CsGpuGuidance` | advice text per maker | `gpu nvidia-profile` for NVIDIA | **gap** for AMD and Intel, see §3 |

Only in Go: live values, undervolt assistant, clock and power sampling, reading and changing NVIDIA's CS2 profile, scaling and resolution, `hardware profile`.

## 2. Why `gpu bottleneck` is not a one-to-one port

The PowerShell version looks at the busiest processor core. Windows moves a busy thread between cores, so one core seldom looks full. In our test one thread kept itself busy all the time: its own load read 96 to 100 %, the busiest core only 40 to 75 %.

The Go version reads the load of each thread of `cs2.exe` from the list that Task Manager uses too (`NtQuerySystemInformation`). It does not open the game process. One sample costs about 6 ms of processor time on the test PC.

NOT TESTED: a run with CS2 itself. The test PC is a work laptop without the game.

## 3. Gap: advice text for AMD and Intel

`GPU.psd1` has ten texts for AMD, Intel and all cards (Anti-Lag 2, FreeSync, shader cache, Intel's Low Latency Mode and others). They were not copied, because their sources could not be confirmed on 2026-12-31:

- Intel's Arc Control page now leads to a "not found" page. The link in `GPU.psd1` needs a new one.
- The AMD pages did not answer.
- Valve's page needs JavaScript, so only its title could be read.

Anti-Lag 2 is mentioned in `hardware profile` when an AMD card is found.

## 4. Before the PowerShell module can go

These files call it:

| File | Uses |
|---|---|
| `engine/scripts/Gpu.ps1` | report, bottleneck |
| `engine/modules/CPU/Report.ps1` | `Get-CsGpus` |
| `engine/src/Audit/Audit.ps1` | `Get-CsGpus` |
| `engine/src/Core/Prerequisites.ps1` | `Get-CsGpus` |
| `engine/tests/Unit/GPU.Tests.ps1`, `CPU.Tests.ps1`, `engine/tests/Integration/RoundTrip.ps1` | tests |

`Get-CsGpus` has to stay as long as the engine's audit and requirements check run in PowerShell. `Report.ps1`, `Bottleneck.ps1` and `Detect.ps1` are only used by `scripts/Gpu.ps1` and tests: they are duplicates now.

One difference in advice: the PowerShell text calls "Prefer maximum performance" experimental and only useful when the clock drops in the game. `gpu nvidia-profile` calls it optional (class C/B) and never sets it without being asked.
