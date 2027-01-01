<div align="center">

<img src="assets/banner.svg" alt="Zazzop CS2 Optimizations" width="100%">

**One Windows app for Counter-Strike 2: tune Windows, the game, the graphics card and the network.<br>Measure what it brings, and undo everything.**

[![CI](https://github.com/Zazzop/Zazzop-CS2-optimizations/actions/workflows/ci.yml/badge.svg)](https://github.com/Zazzop/Zazzop-CS2-optimizations/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/license-MIT-ffb400)](LICENSE)

</div>

![Dashboard](docs/images/dashboard.png)

- **Nothing happens without you.** Every change shows the old and the new value first, then asks.
- **Everything can be undone.** Old values are saved before a change. The few steps that cannot be undone, such as removing apps or
  deleting temporary files, are marked in the plan.
- **Measured, not promised.** FPS numbers come from recordings on your PC. The app never shows an estimated gain.
- **Made for FACEIT and VAC rules.** It does not touch Secure Boot, TPM, Defender, core isolation or the game's memory and files.
  Neither Valve nor FACEIT certifies such tools, so this is a design rule, not a guarantee.

## Install

1. Download `cs2opt.exe` from the [latest release](https://github.com/Zazzop/Zazzop-CS2-optimizations/releases/latest).
2. Compare its SHA-256 with `SHA256SUMS.txt` of the release: `Get-FileHash .\cs2opt.exe`
3. Double-click it.

It is one file: no installer, no runtime, no driver. It is not code-signed, so SmartScreen may warn at the first start.
Version 2 is not released yet; until then [build it yourself](docs/INSTALLATION.md#option-b-build-from-source).

**You need** Windows 11 or Windows 10 21H2 and newer, 64-bit. Intel or AMD processor, any graphics card. Some graphics features need NVIDIA.

## How to use it

1. **Measure.** Open *FPS Benchmark* and record a few runs on a practice map.
2. **Choose.** *Windows Optimization* recommends a profile for your PC and shows what it costs.
3. **Apply.** Read the plan, confirm, restart Windows.
4. **Measure again.** The app says better, worse, or no proven difference.
5. **Not better?** *Restore & Recovery*, Undo.

| Profile | For whom |
|---|---|
| **Safe Optimization** | Most players. Switches off what a gaming PC does not use |
| **Performance Optimization** | A PC used only to play. Each change costs a Windows feature, such as search indexing |
| **Aggressive Optimization** | Testing. Adds changes that nobody has shown to help CS2 |

## What is inside

| Section | What it does |
|---|---|
| Dashboard | Live load, temperatures, FPS while recording, ping, and what to do next |
| System Information | Hardware, Windows, FACEIT requirements |
| CS2 Optimization | Launch options, video settings, Reflex, resolution, autoexec |
| Windows Optimization | Profiles, services, tasks, startup, privacy, memory, updates |
| FPS Benchmark | Average, 1 % and 0.1 % low, frame times, history, comparison, report |
| GPU & Performance | Driver, NVIDIA settings for CS2, bottleneck test, undervolt assistant |
| Network Optimization | Server latency, loss, jitter, bufferbloat, DNS, TCP, adapter |
| ZOWIE Monitor | Refresh rate, black bars or stretched, setups, checklist for the monitor menu |
| Game State Integration | Live match data through Valve's official interface |
| Config Manager | Player settings, crosshairs, your own profiles, backups |
| Advanced Tools | Every command with all its options |
| Restore & Recovery | Change history, undo, restore points, SFC and DISM |

<details>
<summary>More screenshots</summary>

![Windows Optimization](docs/images/windows.png)
![FPS Benchmark](docs/images/benchmark.png)
![Config Manager](docs/images/configs.png)

The pictures come from the automatic test machine. It has no graphics card and no CS2, so some values are missing.

</details>

Everything also works in a terminal: `cs2opt --help`, or see [USAGE.md](docs/USAGE.md).

## Questions

**How many FPS will I get?** Nobody can say before measuring. Many popular tweaks do nothing, and the app says so where that is known.

**Can I get banned?** The app does not inject code, read game memory or change game files. It changes Windows settings and the config
files that CS2 offers for that. There is no official approval for any tool. Record benchmarks on a practice map, not in a match.

**Why can it not set DyAc or Black eQualizer?** They exist only in the monitor's own menu. The app gives you a checklist.

**Why is the CPU temperature missing?** Reading it needs a kernel driver, which this app does not ship.

**Does a network setting lower my ping?** Ping depends on the route to the server. The app measures it and undoes what makes it worse.

**How do I undo everything?** *Restore & Recovery*, or `cs2opt rollback --all --apply` in an administrator terminal.

## Before you start

- Close CS2 and Steam, and create a restore point (*Restore & Recovery*).
- On a work or school PC, ask the administrator first.
- Read the costs of a profile. Performance and Aggressive switch off things you may miss.
- Undervolting can make a PC unstable. The app offers it only for cards it knows, within limits, and after you confirm.

## More

[Install](docs/INSTALLATION.md) ·
[Commands](docs/USAGE.md) ·
[Safety and undo](docs/SAFETY_AND_ROLLBACK.md) ·
[How benchmarks work](docs/BENCHMARK_METHODOLOGY.md) ·
[Evidence for every setting](docs/OPTIMIZATION_RESEARCH.md) ·
[Test results](docs/TEST_RESULTS.md) ·
[Architecture](docs/ARCHITECTURE.md) ·
[Roadmap](docs/ROADMAP.md) ·
[Changelog](CHANGELOG.md)

Contributions are welcome: [CONTRIBUTING.md](CONTRIBUTING.md). Security problems: [SECURITY.md](SECURITY.md). License: [MIT](LICENSE).
Not affiliated with Valve, FACEIT, NVIDIA or BenQ ZOWIE.
