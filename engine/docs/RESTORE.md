# Undoing changes

Before each change, its old value is written to a backup file. Restore reads these files and puts the old values back.

In the app: `cs2opt rollback`. This page is about the script behind it, which also works when the app does not start.

## The normal way

```powershell
.\scripts\Restore.ps1                         # administrator: undo every run, newest first
.\scripts\Restore.ps1 -BackupFile C:\ProgramData\Zazzop-CS2\backup-20261211-100000.json   # only this run
```

Restart afterwards, then run `.\scripts\HealthCheck.ps1`. It changes nothing.

Exit code 0: everything is back. Exit code 1: something is left, and it stays in its backup file. Run Restore again after the restart.

Undo one run alone only if it is the newest one. If a newer run changed the same setting, Restore warns you: undoing the newer run later would bring back the value in between.

## Where the backups are

`C:\ProgramData\Zazzop-CS2`, one `backup-<date>-<time>.json` per run. Only administrators and SYSTEM can open the folder. Finished backups move to the subfolder `restored`, complete, so nothing is lost.

A restore point is made before a run too, when Windows allows it and there is something to change. If System Protection is off for the Windows drive, this turns it on, and Restore leaves it on. It is a second way out, not the first: System Restore also takes back updates and programs installed since.

## What Restore puts back

Registry values (values that did not exist are deleted again), service start types, scheduled tasks, Windows features, adapter settings and bindings, DNS servers (changed by version 1.0.0 only), TCP settings, the QoS policy, the power plan, and the Defender exclusion. The file holds the state from before the run, not Windows' default: what you had changed yourself comes back as you had it.

## What it cannot put back

| | What to do |
|---|---|
| Removed apps | Restore lists them. Install them again from Microsoft Store. Data that was only inside the app is gone |
| CS2 config files | Not part of a run. Copies that `Cs2.ps1` of version 1.0.0 made are ordinary files in `%LOCALAPPDATA%\Zazzop-CS2\cs2-config`: close CS2 and copy them back by hand. New copies: `cs2opt cs2 config backup` |
| Settings of another Windows account | They stay in the backup. Run Restore signed in as that account |
| Settings of an adapter that is not connected | They stay in the backup. Connect it and run Restore again. If you no longer own it, delete the file |
| Settings of a driver, service or task that no longer exists | Counted as "no longer exist", nothing to do |
| Changes this version does not know | A newer version made the backup. They stay in the file: use that version |
| Entries shown as rejected | Not something this tool writes: the file was edited or damaged. They are never applied |

## What happens when it is interrupted

- **While applying:** the backup is on the disk before the first change of each step. Run Restore.
- **While restoring:** nothing is filed away until all runs were read, so run Restore again. Putting back the same value twice does no harm.
- **While a backup is written:** the new file replaces the old one in one move. There is an old or a new one, never half of one. A leftover `.tmp` file can be ignored.

If you copy a backup somewhere else, Restore refuses it when the copy can be changed by others. Copy it back into the backup folder from an administrator prompt.

## Windows starts, but something is broken

1. No internet: `.\scripts\Restore.ps1` needs none. If Restore reports adapter settings as failed, open Settings > Network & internet > Advanced network settings > Network reset.
2. A service is missing: look for `Services` in the backup file. `Start` is the old start type: 2 automatic, 3 manual, 4 disabled. In an administrator prompt: `sc.exe config <name> start= auto` (or `demand`).
3. System files: `DISM /Online /Cleanup-Image /RestoreHealth`, then `sfc /scannow`.

## Windows does not start properly: safe mode

Hold Shift and click Restart, or interrupt the start three times. Then Troubleshoot > Advanced options > Startup Settings > Restart > 4 (or 5 with network). With BitLocker you need the recovery key.

Sign in as the same administrator, open PowerShell as administrator, go to the `engine` folder of the source ZIP (the same one is in the repository) and run:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\Restore.ps1
```

Registry values and service start types are what matters here. Adapter, DNS and Defender entries may fail in safe mode because their services do not run. They stay in the backup: run Restore again after a normal start.

## Not even safe mode: the recovery environment

Troubleshoot > Advanced options:

1. **System Restore**: choose the restore point named "Zazzop CS2 Optimizations". This is the simplest way.
2. **Uninstall Updates**, if the trouble began with a Windows update.
3. **Command Prompt**, to put back a single service by hand. The recovery environment has no PowerShell, so Restore does not run there. Windows may have another drive letter: find it with `dir C:\Windows`, `dir D:\Windows`.

```bat
rem read the old values
type C:\ProgramData\Zazzop-CS2\backup-20261211-100000.json | more

rem load the registry of the installed Windows. Current = 1 means ControlSet001
reg load HKLM\OFFLINE C:\Windows\System32\config\SYSTEM
reg query HKLM\OFFLINE\Select /v Current
reg add "HKLM\OFFLINE\ControlSet001\Services\<name>" /v Start /t REG_DWORD /d 2 /f
reg unload HKLM\OFFLINE
```

Never skip `reg unload`. Change only what the backup file names.

If the backup folder was deleted, only the restore point is left. Look up a service's default in the module's `.psd1` file or on another PC with the same Windows version.

These safe mode and recovery steps were written from the documented behaviour of Windows. They have not been run as a drill for this release.
