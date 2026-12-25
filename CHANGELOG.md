# Changelog

## 1.2.0 (2026-12-24)

### If you used version 1.1.0 or older
Run `scripts\Restore.ps1 -Retired` (or **[R]** in the menu). It undoes only what this version no longer changes, above all the disabled Edge and WebView2 updaters. A full Restore still undoes everything.

### Added
- **Default and Extended sets.** Changes that are unproven, or that cost a feature or isolation, now need `-Extended` or **[E]** in the menu: svchost grouping, Search indexer, SysMain, crash reports, diagnostics, connected devices, clipboard history, smart card, background Store apps, `SystemResponsiveness`, interrupt moderation, DSCP 46, fullscreen optimizations, OneDrive, Xbox Game Bar and apps that can hold your data.
- Sticky, Filter and Toggle Keys hotkeys off, unless you use or customised them.
- Active hours 08:00-02:00, unless you chose your own.
- Startup apps in the Startup folders are handled too, not only the Run keys. `-KeepStartup` keeps the ones you name.
- `Audit.ps1 -Save` and `-Compare`: background load before and after.
- Audit: unsupported Windows versions, display refresh rate below the maximum, forced platform clock, Secure Boot certificate status, Defender idle scans, startup apps including Store apps (read-only), and the four things a dual-CCD X3D CPU needs.
- GPU step: reports the GPU, its driver, GPU scheduling (HAGS) and multiplane overlay. It changes nothing unless you ask: `-Hags` or **[G]** turns GPU scheduling on when the GPU and driver support it, and Restore undoes it.
- Audit reports: `Audit.ps1 -Html -Json` or **[H]** saves the result, `-Compare before.json [-With after.json]` shows what changed. The files hold no computer name, user name or address.
- Audit: end of security updates per Windows version and edition, GPU and driver, Game Mode, number of backups.
- Exit code 1 when a change or a restore failed. Duration of each step.

### Changed
- The old values are on the disk before the first change of a step, and the file is replaced in one go. A crash no longer loses them.
- A backup remembers whose per-user settings it holds. Restore from another account leaves those in the backup instead of writing them to the wrong profile.
- OneDrive stays when another account is signed in. Nothing is started from a folder that a normal program can write to.
- A failed or stopped step is counted and reported, and the next step still runs.
- Restore keeps what it could not put back in the backup instead of filing the backup away. A damaged backup no longer stops the others. A network adapter that is not connected is waited for.
- `cs2.exe`: your other compatibility flags and graphics settings are kept. `HIGHDPIAWARE` is no longer added.
- Xbox Game Bar is never removed on dual-CCD X3D CPUs, and stays by default on all others.
- OneDrive stays by default, and always when Desktop, Documents or Pictures are backed up to it.
- Bluetooth and Wi-Fi services stay when the PC has the radio, even if nothing is paired or connected.
- Telemetry policy is 1 ("required only"), the lowest level Home and Pro honour.
- One restore point per hour instead of one per step.
- FACEIT text: Windows 10 22H2 with ESU is accepted until October 2027. DSCP 46 lands in the Wi-Fi Video queue, not Voice.

### No longer changed (Restore still undoes them)
- Edge and WebView2 updaters, Compatibility Appraiser and InventorySvc, File History and Windows Backup, parental controls, Defender tray icon.
- Large Send Offload and Flow Control.
- `NoAutoRebootWithLoggedOnUsers`, `StartupDelayInMSec`, `VisualFXSetting`, and Cortana, Chat, Copilot and Teams policies that do nothing on current Windows.
- Services and tasks that are gone from Windows, disabled by default or without a trigger.

### Fixed
- Restore stopped with an error when there was exactly one backup.
- The menu printed an error under its last line.
- The error preference of a normal PC hid refused writes: they were counted as done.
- Printer detection no longer depends on the Spooler, the service it decides about.
- The Phone Link component had a wrong package name.

## 1.1.0 (2026-12-11)
See the [release notes](https://github.com/Zazzop/CS-FPS-OS/releases/tag/v1.1.0).
