# Changelog

## 2.0.0 (not released yet)

One app instead of several projects. [docs/SOURCES.md](docs/SOURCES.md) lists where every part came from.

### New

- **App window** with 13 sections, English and Turkish. Live values, every change with a preview, a confirmation and an undo button.
- **Three Windows profiles in the app:** Safe, Performance and Aggressive, each with its costs, and a recommendation for your PC.
- **One undo list** for everything the app changes, newest first.
- **CS2 configs:** a library of player settings, crosshairs, weapon positions and autoexec bases with source and date. Compare, apply,
  save your own, back up and restore. Setting the resolution. A summary of everything that affects performance.
- **Screen:** black bars, stretched or centered; resolution and refresh rate. A change goes back after 15 seconds unless you confirm it.
  Complete setups for 4:3 and for ZOWIE monitors, with a list of what has to be set on the monitor by hand.
- **Graphics card:** the NVIDIA driver settings of the CS2 profile can be read and changed. A bottleneck test. PCIe link and Resizable BAR.
- **Network:** connection monitor, background traffic, TCP settings, MTU test. Changes to the adapter or DNS are measured before and after.
- **Benchmark:** history, frame time charts, HTML report, consistency, import from CapFrameX and from the CS2 benchmark map.
- **Hardware profile:** which profile and options fit this PC, and why.
- **Windows snapshot:** save the state of services, tasks, adapters and settings, and compare it later.
- Memory report, background software, and a game session that closes programs and opens them again after the game.

### Changed

- Built-in apps are removed only with `--remove-apps`. Until now the profiles did it by themselves, and it cannot be undone.
- The PowerShell scripts, their menu and `Install.bat` are replaced by the app. The engine behind the profiles is part of `cs2opt.exe`.
- The app starts without administrator rights. Windows asks for each change.

### Fixed

- **Undo did not find older changes** in CS2-Competitive-Optimizer 1.0.0 after the second start as administrator. They can be undone again.
- Switching off "Allow the computer to turn off this device" for network adapters failed on every PC in the PowerShell version.
- `rollback --last` got stuck at entries that cannot be undone.
- `windows cleanup` could have deleted personal files when `%TEMP%` pointed to a drive or a user folder.
- A stuck Windows service no longer freezes the app: every external program has a time limit.

## Older versions

- [PowerShell version 1.0.0 of this repository](engine/CHANGELOG.md)
- [CS2-Competitive-Optimizer](docs/history/CS2-Competitive-Optimizer.md)
