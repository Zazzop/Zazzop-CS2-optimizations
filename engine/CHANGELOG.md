# Changelog

## Unreleased

Compared with CS-FPS-OS v1.6.0 and CS2-Windows-Boost.

### Fixed

- **"Allow the computer to turn off this device":** the command was called with a parameter that does not exist, so this change failed on every
  PC. A test now compares every Windows command in the scripts with the parameters it really has.
- Built-in apps: the copy for new users is removed first. Removing the app for all users takes that copy along, and the second step then failed.
- A Windows account named like a hardware brand ("Asus") kept every startup app on.
- An unknown kind of system disk (RAID, virtual machine) counts as a hard disk: SysMain stays.
- Printing stays when the printers belong to another account and cannot be seen.

### Changed

- **Left on now, because they start on demand and switching them off saved nothing:** smart card, scanner, wired sign-in (802.1X) and Xbox
  controller services, `IpxlatCfgSvc`, the device picker, the Device Information tasks. Restore still undoes them from older backups.
- PCs managed by a company or school (domain, Intune) keep the services that management needs, and the checks before a run say so.
- The audit shows how many `svchost.exe` run, how many would be left when they are grouped, and whether a restart is still missing.
- The Widgets policy is no longer written: Windows 11 refuses it from PowerShell. The Apps step removes Widgets.
- Aggressive: telemetry services of Intel, HP and Dell off, five more apps. Safe: four more apps.

## 1.0.0

First release. Started from [CS-FPS-OS](https://github.com/Zazzop/CS-FPS-OS) v1.2.0.

### New

- **Installer and menu:** `Install.bat` with checks, preview, confirmation, report and a check afterwards; a menu with 16 entries.
- **Profiles:** Safe Competitive, Aggressive Competitive, Extreme Experimental, each with its costs. They replace the Default and Extended sets.
- **FACEIT guard:** every change is checked against rules kept as data before it is made. Requirements are checked before and after every run and compared.
- **Services:** every service gets a category, and nothing is switched off that a remaining service needs.
- **Power plan:** five profiles for different processors, in a plan of its own. Processor detection for hybrid, X3D and multi-die CPUs.
- **GPU:** PCIe link, Resizable BAR, display on the wrong GPU, bottleneck test.
- **Network:** connection test with latency under load, MTU and route; DNS comparison and change; `-ResetTcp` undoes TCP tweaks of other tools.
- **CS2:** checks of video settings and launch options, backup of the config files, an optional config template.
- **Benchmark:** frame times from PresentMon, CapFrameX or the CS2 benchmark map; background load; saved states of the PC to compare.
- **Health check** after a run or a Windows update.

### Changed from CS-FPS-OS

- Split into a small engine and one module per area.
- Internet Connection Sharing stays on when WSL 2, Docker or Windows Sandbox needs it.
- Xbox sign-in stays on in Safe Competitive when Xbox app games are installed.
- Drivers come through Windows Update again.
- `SystemResponsiveness` is no longer changed: no benefit for CS2 was found.
- The 32-bit Windows PowerShell is refused: it sees other registry keys, so its backups would be wrong.
- `Apply.ps1` refuses unsupported PCs, running games and a running Windows Update. A restore point is made only before a real change.
- Backups must belong to administrators, and are refused when others can change them.

Backups of CS-FPS-OS are not read. Run its own Restore first.
