# The Windows engine

The part of [Zazzop CS2 Optimizations](../README.md) that changes Windows as a whole: profiles, services, debloat, power plan, adapter power
saving, the FACEIT guard, and its own backups. It is written for Windows PowerShell 5.1 and has no dependencies.

**You normally do not start it yourself.** `cs2opt.exe` contains it and runs it for you, from its window or with
`cs2opt windows ...` on the command line. Download, requirements and first run: [docs/INSTALLATION.md](../docs/INSTALLATION.md).

Measuring, graphics card, connection test, DNS, launch options and game settings are not in here. They are commands of the app:
`cs2opt benchmark`, `gpu`, `network`, `cs2`.

## Running it by hand

Useful when the app does not start, or to read what runs as administrator. In this folder:

```powershell
powershell -NoProfile -ExecutionPolicy Bypass -File .\scripts\Preview.ps1 -Profile SafeCompetitive
```

| Script | Does | Changes Windows |
|---|---|---|
| `Preview.ps1` | lists every change of a profile, or of single steps with `-Steps` | no |
| `Apply.ps1` | makes them. It does not ask again: run the preview first | **yes**, as administrator |
| `Restore.ps1` | undoes all runs, or one | **yes**, as administrator |
| `Audit.ps1` | state of the PC, as text, HTML or JSON | no |
| `FaceitCheck.ps1` | what FACEIT asks for: Secure Boot, TPM, VBS and more | no |
| `HealthCheck.ps1` | is something broken after a run or a Windows update? | no |
| `Services.ps1` | every service, task and app, what each profile does with it, and why | no |

`Apply.ps1` includes the step that removes built-in apps, which Restore cannot bring back. Leave it out by naming the steps you want.
Both ways use the same backups in `C:\ProgramData\Zazzop-CS2`, so `cs2opt rollback` also undoes a run of `Apply.ps1`.
Changes of the engine: [CHANGELOG.md](CHANGELOG.md).

## Documents

| | |
|---|---|
| [FEATURES.md](docs/FEATURES.md) | steps, options, what is never changed |
| [DEBLOAT.md](docs/DEBLOAT.md) | services, tasks, startup apps, built-in apps |
| [CPU_POWER.md](docs/CPU_POWER.md) | power plan and processor, with sources |
| [NETWORK.md](docs/NETWORK.md) | adapter and TCP settings, with sources |
| [FACEIT_COMPATIBILITY.md](docs/FACEIT_COMPATIBILITY.md) | the requirements and the guard |
| [RESTORE.md](docs/RESTORE.md) | undoing changes, also when Windows does not start |
| [TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md) | something stopped working |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | how the engine is built |

Tests: `pwsh -NoProfile -File tests/Invoke-Tests.ps1`. Never run `tests\Integration` on your own PC: it changes Windows for real.
