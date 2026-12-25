# Installation

There is nothing to install in the usual sense: the project is a folder of PowerShell scripts. "Installing" means letting it
change Windows settings. It leaves no service, no scheduled task and no startup entry behind.

## What you need

| | |
|---|---|
| Windows | Windows 11, x64, a version that still gets security updates. LTSC is fine. Windows 10, Windows Server and ARM64 are refused |
| Account | the one you play with, as an administrator |
| Before you start | close CS2 and the FACEIT client, let Windows Update finish, plug in a laptop |

Why ARM64 is refused: an anti-cheat driver has to be built for ARM64, and FACEIT lists no such version.

## Install from the ZIP (recommended)

1. Open [Releases](https://github.com/Zazzop/Zazzop-CS2-optimizations/releases) and download `Zazzop-CS2-optimizations-v<version>.zip`.
2. Compare its hash with the one on the release page. In PowerShell, in the folder of the download:

   ```powershell
   Get-FileHash .\Zazzop-CS2-optimizations-v1.0.0.zip -Algorithm SHA256
   ```

   A different hash means a damaged or changed file: delete it.
3. Right-click the ZIP, **Extract All...**. Starting `Install.bat` from inside the ZIP does not work, because Windows then extracts only that one file.
4. Start `Install.bat` in the new folder and accept the question for administrator rights.

Windows may show "Windows protected your PC", because the file is not signed. **More info > Run anyway** starts it. Do that only
after step 2.

The installer then goes through 14 steps. Until step 10 nothing about Windows is changed, and every question can be answered with no:

1. Windows version, edition, processor type
2. Administrator rights
3. The right account (settings per user go to the account that runs it)
4. Hardware summary
5. Free space, Windows Update, pending restart, battery, running games
6. FACEIT requirements, with Secure Boot and TPM
7. Profile, with what each one costs. Safe Competitive is the default
8. Audit before the installation, saved to `%LOCALAPPDATA%\Zazzop-CS2`
9. Preview of every change, which you can save as a text file
10. Your confirmation. Apps that would be removed for good are asked about separately
11. Restore point, backup, changes
12. Report
13. Check that every setting reads back as wanted
14. Restart, only when you say yes

It checks its own files against `SHA256SUMS.txt` first and stops when one is missing, changed or added. That finds damaged
downloads. It does not prove who made the files: step 2 above does that.

After the restart, run **[16] System Health Check** in the menu, or `scripts\HealthCheck.ps1`.

## The menu

```powershell
powershell -ExecutionPolicy Bypass -File .\Zazzop-CS2-optimizations.ps1
```

Audit, previews, single areas, benchmark and restore. Reading works without administrator rights; the menu asks for them when a
change needs them.

## With git

```powershell
git clone https://github.com/Zazzop/Zazzop-CS2-optimizations.git
cd Zazzop-CS2-optimizations
.\Install.bat
```

A checkout has no `SHA256SUMS.txt`; the installer says so and goes on. The branch `main` can hold unreleased changes. For a
release: `git checkout v1.0.0`.

## Unattended

From a window with administrator rights, signed in as the account that plays:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\Install.ps1 -Profile SafeCompetitive -AcceptChanges -SkipApps
```

Without `-AcceptChanges` it always asks. With it, warnings are printed and not asked about; checks that refuse the PC still stop
it. It never restarts the PC by itself.

| Parameter | Meaning |
|---|---|
| `-Profile` | `SafeCompetitive` (default), `AggressiveCompetitive`, `ExtremeExperimental` |
| `-Preview` | checks and list of changes only. Works without administrator rights |
| `-AcceptChanges` | no questions |
| `-SkipApps` | removes no built-in apps, the only change that Restore cannot undo |
| `-SkipSteps Network,Startup` | leaves out steps |
| `-Ignore Update` | goes on although this check refuses the PC: `Edition`, `Windows`, `Architecture`, `Disk`, `Update`, `Games`. For test machines, not supported |
| the options of `scripts\Apply.ps1` | for example `-KeepPrinter`, `-KeepOneDrive`, `-KeepStartup Spotify`, `-Hags`, `-PowerProfile Balanced` |

| Exit code | Meaning |
|---|---|
| 0 | done, or nothing to do, or preview finished |
| 1 | a change failed, or an error |
| 2 | a FACEIT check that passed before fails now |
| 3 | this PC or this window is refused |
| 4 | stopped by you |
| 5 | files of the folder are missing or changed |
| 9 | goes on in the administrator window |

## Update

1. Download and check the new release as above, extract it to a new folder.
2. Start its `Install.bat`. Settings that are already right are skipped, only new ones are listed.
3. Delete the old folder. The backups are not in it.

To take over a smaller list of changes, or to start fresh, run `scripts\Restore.ps1` of the old version first.

## Uninstall

1. Undo the changes: **[15] Restore / Rollback** in the menu, or as administrator:

   ```powershell
   powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\Restore.ps1
   ```

   Exit code 1 means that something is left, for example the settings of a network adapter that is not connected. Restart and run it again.
2. Restart Windows.
3. Delete the project folder.
4. Optional: delete `C:\ProgramData\Zazzop-CS2` (backups and logs, administrator rights) and `%LOCALAPPDATA%\Zazzop-CS2` (reports and measurements).
   Only after step 1: without the backups nothing can be undone.

Removed apps do not come back with Restore. Install the ones you miss from Microsoft Store.

## Problems

| What you see | What to do |
|---|---|
| "The other files ... are missing" | extract the whole ZIP, see above |
| "running scripts is disabled on this system" | start `Install.bat`, or add `-ExecutionPolicy Bypass` as in the examples. On a PC managed by a company, its policy decides |
| "... is a network drive" | copy the folder to a disk of the PC: the administrator's session does not have that drive |
| Windows Update is "installing right now" for hours | restart Windows, then try again |
| "This folder is not the release as it was published" | download the ZIP again. Files you edited yourself: type `CHANGED` |
| No administrator window opens | the question of Windows was answered with no, or the account is not an administrator |
