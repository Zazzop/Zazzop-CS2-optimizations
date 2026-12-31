# Where everything came from

This repository joins the CS2 projects of [Zazzop](https://github.com/Zazzop). None of the source repositories was changed or
deleted. Looked at on 2026-12-31: code, all branches, pull requests, issues, releases and CI.

| Repository | What it is | State used | What went in |
|---|---|---|---|
| [Zazzop-CS2-optimizations](https://github.com/Zazzop/Zazzop-CS2-optimizations) | PowerShell toolkit, v1.0.0 | `main` | Everything. It is the Windows engine in `engine/`, with its history |
| [CS2-Competitive-Optimizer](https://github.com/Zazzop/CS2-Competitive-Optimizer) | Go command line tool, v1.0.0 | `main` + open PR #1 + four branches that were never published | Everything. It is the app core (`cmd/`, `internal/`), with its history |
| [CS-FPS-OS](https://github.com/Zazzop/CS-FPS-OS) | PowerShell debloat for CS2, v1.6.0 | `main` | The engine started from v1.2.0. What came after that was compared and ported where it was missing |
| [CS2-Windows-Boost](https://github.com/Zazzop/CS2-Windows-Boost) | PowerShell profiles with a small window | `main`, `extreme`, `gui`, PR #2 | Compared. Its tweaks were already covered by the engine; ideas that were missing were ported |
| [Csgo-Config-Autoexec](https://github.com/Zazzop/Csgo-Config-Autoexec) | autoexec, crosshairs, player configs | PR #1 (corrected values) | The config library in `configs/` |
| [CS2-Knowledgebase](https://github.com/Zazzop/CS2-Knowledgebase) | web page: crosshair maker, player data | PR #1 (new crosshair format, dated data) | Player data and crosshair rules in `configs/` and `internal/cs2` |
| [CS2-Optimizer-Pro](https://github.com/Zazzop/CS2-Optimizer-Pro) | AI Studio web app | `main` | Nothing. Its `src/` folder was never uploaded, so there is no code to take |
| CS2-OS | builds a Windows image, private | not used | Nothing. The repository is private and this one is public. See below |

Not CS2: `Apex-Legends` (another game), `zaz-vulny`, `zportscanner`, `fcx-study-tr`, `threat-lookup` and the forks.

## Bugs that the merge fixed

They were fixed on branches that never reached a release:

- **Rollback found nothing on the second start as administrator.** CS2-Competitive-Optimizer v1.0.0 locked its own backups away
  and then said there was nothing to undo. Old locked backups can be read again.
- `rollback --last` stopped at entries that cannot be undone (a restore point, deleted temp files) and never reached older ones.
- `windows cleanup` could have deleted personal files when `%TEMP%` pointed to a drive root or a user folder.
- A change cut off with Ctrl+C is undone at once.
- Benchmarks compare whole runs, at least three on each side, not the halves of one recording.

## Left out on purpose

- **CS2-OS** (image builder, playbooks, its window). Publishing private code is the owner's decision. The window here was
  written from scratch.
- The three old menus as separate programs. There is one window and one command line now.
