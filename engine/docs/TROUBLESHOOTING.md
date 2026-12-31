# Troubleshooting

First run `.\scripts\HealthCheck.ps1`. It changes nothing and names what is wrong. To undo everything: `.\scripts\Restore.ps1`
as administrator, then restart.
In the app these are `cs2opt windows healthcheck` and `cs2opt rollback --all --apply`.

## Something stopped working

| What is missing | Cause | Way back without undoing everything |
|---|---|---|
| Printing or scanning | no printer was found when you applied | `Apply.ps1` does not switch services on. Restore, connect the printer, apply again with `-KeepPrinter` |
| A new Bluetooth device or Wi-Fi adapter | the PC had none before | Restore, then apply with `-KeepBluetooth` or `-KeepWifi` |
| Other PCs cannot open my shared folders | Safe switches sharing off unless a folder is shared at that moment | Restore, share the folder, apply again |
| Remote Desktop to this PC | Safe switches it off unless it is turned on | Restore, turn Remote Desktop on, apply again |
| A program no longer starts with Windows | the Startup step switches off what it does not know | Task Manager > Startup apps > Enable. Next time: `-KeepStartup <name>` |
| Start or Explorer finds files slowly | Aggressive: search index off | Restore, then apply Safe, or `-KeepService WSearch` |
| Night light, Win+V history, Phone Link | Aggressive | Restore, then apply Safe |
| An app is gone | the Apps step | Microsoft Store. The app removes them only with `--remove-apps`; for `Apply.ps1`, name the other steps with `-Steps` |
| Location, automatic time zone | Aggressive | Restore, then apply Safe |

Any service can be kept by name: `-KeepService Name1,Name2`. Which name belongs to what: `.\scripts\Services.ps1`.

## No internet

1. Restart once more: adapter settings apply after a restart.
2. `cs2opt network analyze` shows whether the router, the internet or only DNS fails.
3. DNS servers changed? `cs2opt network dns set --provider auto --apply` as administrator.
4. `.\scripts\Restore.ps1`. It needs no internet.

## FACEIT Anti-Cheat does not start

Run `.\scripts\FaceitCheck.ps1`. The lines with `[X]` are requirements this PC does not meet; most are BIOS settings this tool
never changes. If the check is clean, see [FACEIT_COMPATIBILITY.md](FACEIT_COMPATIBILITY.md#faceit-ac-does-not-start).

Do not follow guides that switch off Secure Boot, VBS or Memory Integrity.

## CS2 runs worse than before

1. The first match after a driver or game update compiles shaders. Play one map before you judge.
2. Measure three runs before and three after: `cs2opt benchmark`. One run proves nothing.
3. `cs2opt gpu bottleneck` while you play says whether processor, graphics card or a frame limit holds the game back.
4. Undo single options first: `-Hags`, the power plan, Extreme.

## Messages

| Message | Meaning |
|---|---|
| `blocked by the FACEIT guard` | a change would have touched something protected. It was not made. In an unchanged release this is a bug: please report it |
| `The FACEIT guard rules ... are damaged` | `modules\FACEIT\FACEIT.psd1` was edited or damaged. Download the release again |
| `No restore point` | System Restore is off or not allowed. The backup file still covers every change |
| `Could not check '...': treated as present` | a hardware query failed, so everything that hardware may need is kept |
| `Signed-in user is ..., but this runs as ...` | you confirmed the administrator prompt with another account. Settings per user would go to that one |
| `kept: ... depends on it and stays enabled` | normal: another service needs it |

## Reporting a problem

Add the output of `.\scripts\Audit.ps1` and the log of the run (`C:\ProgramData\Zazzop-CS2\log-....txt`). The log holds your
computer name, account name and adapter names: remove what you do not want to publish.
