# Zazzop CS2 Optimizations

![Zazzop CS2: Windows 11 optimizations for competitive play](../assets/banner.svg)

[![CI](https://github.com/Zazzop/Zazzop-CS2-optimizations/actions/workflows/ci.yml/badge.svg)](https://github.com/Zazzop/Zazzop-CS2-optimizations/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Zazzop/Zazzop-CS2-optimizations)](https://github.com/Zazzop/Zazzop-CS2-optimizations/releases)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](../LICENSE)
![Windows 11 x64](https://img.shields.io/badge/Windows%2011-x64-0078D4)
![PowerShell 5.1](https://img.shields.io/badge/PowerShell-5.1-5391FE)

A Windows 11 toolkit for competitive Counter-Strike 2. It switches off what a gaming PC does not need, sets power, network and
GPU options that have a documented reason, and shows you every change before it makes it.

- **Preview first.** Every change is listed, and nothing happens before you confirm.
- **Backup for every setting.** The old value is on the disk before the new one is written. Two things cannot come back
  with Restore: removed apps (Microsoft Store has them) and, from Aggressive on, deleted Recall snapshots.
- **FACEIT comes first.** A guard checks every change. Secure Boot, TPM, VBS, Memory Integrity, IOMMU and driver
  signing are never touched. Defender and Windows Update stay on: only active hours and update sharing with other PCs are set.
- **No FPS promises.** It measures before and after, and says "unclear" when the numbers do not prove anything.

> [!IMPORTANT]
> This project is not made, certified or endorsed by FACEIT, Valve or Microsoft. It was not tested with a running FACEIT
> Anti-Cheat. See [what was tested](#what-was-tested).

## Quick start

1. Download the ZIP from [Releases](https://github.com/Zazzop/Zazzop-CS2-optimizations/releases) and compare its SHA-256 with the
   one on the release page:

   ```powershell
   Get-FileHash .\Zazzop-CS2-optimizations-v1.0.0.zip -Algorithm SHA256
   ```

2. Right-click the ZIP, **Extract All...**
3. Start `Install.bat` in the new folder. Sign in with the account you play with.

To only look, without administrator rights and without changing anything:

```powershell
.\Install.bat -Preview -Profile SafeCompetitive
```

Details, unattended use, updating and uninstalling: [docs/INSTALLATION.md](docs/INSTALLATION.md).

## Requirements

| | |
|---|---|
| Windows | Windows 11 x64, any edition including LTSC, in a version that still gets security updates. Any display language |
| Not supported | Windows 10, Windows Server, ARM64 |
| PowerShell | Windows PowerShell 5.1, part of Windows |
| Rights | administrator to change something, none to look |

## What it looks like

The preview (Safe Competitive, shortened):

```text
  PREVIEW: nothing will be changed.
  Profile: SafeCompetitive, tier: Safe

== Services
  [*] Printing and scanning: not needed on this PC
  [-] kept: WlanSvc, WwanSvc, dot3svc, ... (Wi-Fi / WWAN: needed on this PC)
  [-] kept: SharedAccess (hns depends on it and stays enabled)
  59 services to disable. 15 of them are running now; the others only start on demand. Active after a reboot.
  [~] would: disable service Spooler
  [~] would: disable service RemoteRegistry
  ...
== GPU
  Hardware-accelerated GPU scheduling: on
  [-] Hardware-accelerated GPU scheduling: left as it is (opt-in: -Hags)
```

The FACEIT check:

```text
== FACEIT readiness
  [+] UEFI: Windows starts in UEFI mode
  [X] Secure Boot: off: turn it on in the UEFI setup of your board
  [+] TPM: version 2.0
  [+] VBS: running
  [!] Memory Integrity (HVCI): off: some players must turn it on (Windows Security > Device security > Core isolation)
  [+] Vulnerable driver blocklist: on
```

## Profiles

Each profile includes the one before it. The installer shows what a profile costs before it asks.

| | Safe Competitive (default) | Aggressive Competitive | Extreme Experimental |
|---|---|---|---|
| For | most players | a PC that is only used to play | testing with your own benchmarks |
| Services | telemetry, remote access, file sharing, and those of missing hardware | + search index, crash reports, clipboard history, location | + troubleshooters |
| Apps removed | news, weather, Office hub, Teams, Feedback Hub and similar | + OneDrive, mail, notes, camera, Game Bar, offers of PC makers | + Photos, Paint |
| Power, desktop with one kind of core | Balanced, faster clock ramp | + no parked cores, PCIe power saving off | + clocks never drop |
| Power, Intel with E-cores / X3D with two dies | Windows schedules the cores | the same | the same |
| Network | adapter power saving off, discovery protocols off | + Wi-Fi antennas always on | + interrupt moderation off |
| You lose | most startup apps, Game Bar clips, hotspot, Remote Desktop, sharing **from** this PC, printing when no printer is installed | Windows Search speed, Night light, Win+V history, app notifications and more | the same, and Windows troubleshooting |
| Evidence that it helps CS2 | less background activity, measurable | less background activity, measurable | none: that is why it is separate |
| To start it, type | `Y` | `YES` | `EXTREME` |

Hardware decides too: a Bluetooth headset, a printer, Wi-Fi, a touchscreen or a dual-CCD X3D processor keeps what it needs.
Everything a profile does: [docs/FEATURES.md](docs/FEATURES.md).

## The menu

```powershell
powershell -ExecutionPolicy Bypass -File .\Zazzop-CS2-optimizations.ps1
```

```text
  [1]  System Audit                        [9]  GPU Optimization
  [2]  Hardware Detection                  [10] Network Optimization
  [3]  Preview All Optimizations           [11] Power Plan Manager
  [4]  Apply Safe Competitive Profile      [12] CS2 Optimization
  [5]  Apply Aggressive Competitive        [13] FACEIT Compatibility Check
  [6]  Extreme Experimental Profile        [14] Benchmark
  [7]  Windows Debloat                     [15] Restore / Rollback
  [8]  CPU Optimization                    [16] System Health Check
```

Everything in the menu is also a script in `scripts\`:

| Script | Does | Changes Windows |
|---|---|---|
| `Preview.ps1`, `Apply.ps1` | show or make the changes of a profile, or of single areas with `-Steps` | `Apply.ps1` |
| `Restore.ps1` | undoes all runs, or one | yes |
| `Audit.ps1`, `HealthCheck.ps1`, `FaceitCheck.ps1` | state of the PC, problems, FACEIT requirements | no |
| `Hardware.ps1`, `Gpu.ps1`, `PowerPlan.ps1`, `Services.ps1` | what is there, and what would be done with it | `PowerPlan.ps1 -Set` |
| `NetworkTest.ps1`, `Dns.ps1` | latency, jitter, loss, MTU, route; compare and set DNS servers | `Dns.ps1 -Set` |
| `Cs2.ps1` | game settings, launch options, backup of the config files | CS2 files, when asked |
| `Benchmark.ps1`, `Snapshot.ps1` | background load, frame times, saved states to compare | no |

## Areas

**Debloat.** Every installed service gets a category, and the reason why it stays or goes is shown. Nothing is switched off that a
remaining service needs. [docs/DEBLOAT.md](docs/DEBLOAT.md)

**CPU and power.** Reads the core layout (P- and E-cores, X3D cache, dies) and picks one of five power profiles, in a plan of its own that
Restore deletes again. Your own plans are never edited. On laptops the plan stays as it is unless you ask. C-states, core affinity,
timer and scheduler tweaks are left alone, with the reason for each. [docs/CPU_POWER.md](docs/CPU_POWER.md)

**GPU.** NVIDIA, AMD and Intel: driver, PCIe link, Resizable BAR, display on the wrong GPU, and what limits your frame rate while you
play. It explains the settings of the vendor's own panel and writes no driver settings. [docs/GPU.md](docs/GPU.md)

**Network.** Adapter power saving, connection test with latency under load, DNS comparison. DNS does not change your ping in a
match, and the tool says so. [docs/NETWORK.md](docs/NETWORK.md)

**CS2.** Finds the game in every Steam library, checks video settings and launch options, backs up your configs. Your config is
never overwritten. [docs/CS2.md](docs/CS2.md)

**Benchmark.** Average, 1 % and 0.1 % low, and frame time spread from PresentMon, CapFrameX or the CS2 benchmark map. Fewer than three
runs on a side is always "unclear". [docs/BENCHMARKING.md](docs/BENCHMARKING.md)

## FACEIT

```powershell
.\scripts\FaceitCheck.ps1
```

checks Secure Boot, TPM 2.0, VBS, Memory Integrity, IOMMU, boot settings, driver signing, required services and updates. The same
checks run before and after every run, and the tool reports each one that got worse. Run it again after the restart: many
settings take effect only then.

The rules are data in `modules\FACEIT\FACEIT.psd1`, so they can be updated without new code. FACEIT's support site refuses automated
reading, so they come from published quotes of its articles. FACEIT may ask some accounts for more.
[docs/FACEIT_COMPATIBILITY.md](docs/FACEIT_COMPATIBILITY.md)

## Undo

```powershell
.\scripts\Restore.ps1      # as administrator, then restart
```

Your own earlier values come back, not the defaults of Windows. Not included: removed apps, deleted Recall snapshots, and CS2 config files, which have
their own backup (`Cs2.ps1 -RestoreConfig`). Also for a PC that does not start: [docs/RESTORE.md](docs/RESTORE.md)

## What was tested

| | How |
|---|---|
| Applying all three profiles, applying again, restoring, power plan, TCP repair, DNS, damaged and forged backups, the installer | for real, on a fresh GitHub Actions machine for every change. It runs **Windows Server 2025**, not Windows 11, with a simulated graphics card |
| Previews, reports and audits | for real, on one Windows 11 Enterprise laptop (Turkish) |
| Rules, detection, calculations, file formats | automated tests with simulated hardware |
| **Not tested** | a real apply and restore on Windows 11 Home or Pro, a running FACEIT Anti-Cheat or CS2, AMD and Intel Arc graphics cards, X3D processors, removing apps for real, changing the power saving settings of a network adapter for real |

If something behaves differently on your PC, an [issue](https://github.com/Zazzop/Zazzop-CS2-optimizations/issues) with the output
of `Audit.ps1` helps.

## Limits

- No FPS gain is promised. On a clean, fast PC the difference can be zero; background load is where it shows most.
- The tool does not change the BIOS, driver settings, overclocks or fan curves.
- Steam launch options are checked, not written.
- A feature update of Windows can bring services and apps back. Run the preview again afterwards.
- The files are not code signed, so Windows SmartScreen may warn. Compare the hash.

## Questions

**Can this get me banned?** It changes ordinary Windows settings, touches neither the game nor the anti-cheat, and never weakens
the security features FACEIT asks for. Only FACEIT decides about its rules.

**Why not disable VBS, Memory Integrity or C-states like other tools do?** FACEIT may refuse to start without the first two.
Switching off C-states takes away the headroom that boost clocks need.

**Which profile should I take?** Safe Competitive. Take Aggressive after you have read its costs.

**Can I run it on my work PC?** No. It switches off remote access, sharing and more.

More: [docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md)

## Security

No network access except the tests and downloads you start yourself, no telemetry, no scheduled task, no service, no remote
scripts. Security model and how to report a problem: [SECURITY.md](SECURITY.md).

## Contributing

Tests, analyzer and rules for new settings (each one needs a source): [CONTRIBUTING.md](CONTRIBUTING.md). How it is built:
[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md). Changes: [CHANGELOG.md](CHANGELOG.md).

## License

[MIT](../LICENSE). Built on [CS-FPS-OS](https://github.com/Zazzop/CS-FPS-OS) v1.2.0 (MIT), which stays a project of its own.
