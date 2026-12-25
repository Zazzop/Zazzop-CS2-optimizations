# Features

What each step does, and where the details are. `scripts\Preview.ps1 -Profile <name>` shows the exact list for your PC.

## Steps

They run in this order. Every step only reads; the engine asks the guard, saves the old values and makes the changes.

| Step | Does | Details |
|---|---|---|
| Services | switches off services a CS2 PC does not need. Hardware, use and dependencies decide | [DEBLOAT.md](DEBLOAT.md) |
| Privacy | telemetry level, advertising ID, suggestions, tips; from Aggressive on Recall and settings sync | [DEBLOAT.md](DEBLOAT.md) |
| Shell | web search, Widgets, Game Bar recording, mouse acceleration, Sticky Keys window, animations, active hours; Game Mode on | [DEBLOAT.md](DEBLOAT.md) |
| Tasks | scheduled tasks for telemetry, feedback, maps and similar | [DEBLOAT.md](DEBLOAT.md) |
| Startup | startup apps off, except game, voice, driver, peripheral, security, backup and accessibility software | [DEBLOAT.md](DEBLOAT.md) |
| CPU | reports scheduler and timer tweaks of other tools. Changes nothing without `-ResetCpuTweaks` | [CPU_POWER.md](CPU_POWER.md) |
| PowerPlan | the power profile that fits the processor. Nothing on laptops without `-PowerPlanOnLaptop` | [CPU_POWER.md](CPU_POWER.md) |
| GPU | reports. Changes only GPU scheduling, and only with `-Hags` | [GPU.md](GPU.md) |
| Network | power saving and discovery protocols of the adapters | [NETWORK.md](NETWORK.md) |
| Dns | name servers. In no profile, only with `scripts\Dns.ps1 -Set` | [NETWORK.md](NETWORK.md#dns) |
| CS2 | fast GPU for cs2.exe; two options on request | [CS2.md](CS2.md) |
| Apps | removes built-in apps. The only step that Restore cannot undo | [DEBLOAT.md](DEBLOAT.md) |

Single steps: `Apply.ps1 -Profile SafeCompetitive -Steps Network,GPU`.

## Options

For `Preview.ps1`, `Apply.ps1` and `Install.ps1`.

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
| `-DefenderExclusion` | Defender does not scan the CS2 folder. A security cost, see [SECURITY.md](../SECURITY.md) |

## Tools that change nothing

| Script | Shows |
|---|---|
| `Audit.ps1` | state of the PC as text, HTML or JSON, and the difference between two reports |
| `Hardware.ps1` | processor layout, graphics, memory speed, storage, network; with `-Interrupts` how devices interrupt the CPU |
| `Services.ps1` | every service, task or app, what each profile would do with it, and why |
| `FaceitCheck.ps1` | FACEIT requirements ([FACEIT_COMPATIBILITY.md](FACEIT_COMPATIBILITY.md)) |
| `HealthCheck.ps1` | FACEIT requirements, essential services, network, sound, drivers, updates, recent errors |
| `NetworkTest.ps1` | latency, jitter, loss, latency under load, MTU, route |
| `Gpu.ps1 -Bottleneck` | what limits the frame rate while you play |
| `Benchmark.ps1`, `Snapshot.ps1` | measurements and saved states, compared ([BENCHMARKING.md](BENCHMARKING.md)) |

## Never changed

Secure Boot, TPM, VBS, hypervisor, Memory Integrity, IOMMU, Windows Security, driver signing, the
vulnerable driver blocklist, root certificates, Windows Time, cryptographic services, FACEIT and Steam services, boot settings
(`bcdedit`), C-states, CPU affinity, HPET and tick settings, processor mitigations.

Defender and Windows Update stay on. Set are only the active hours, no sharing of updates with other PCs, and, if you ask with
`-DefenderExclusion`, an exclusion for the CS2 folder.

## Looked at and left out

Each document has a list with reasons: tweaks without a documented effect, settings that cannot be restored correctly, and
advice that makes things worse. See [CPU_POWER.md](CPU_POWER.md#the-cpu-step), [NETWORK.md](NETWORK.md#myths),
[GPU.md](GPU.md#investigated-not-implemented), [DEBLOAT.md](DEBLOAT.md#looked-at-and-left-out) and [CS2.md](CS2.md#left-out-on-purpose).
