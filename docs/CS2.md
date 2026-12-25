# Counter-Strike 2

| Command | Does | Changes |
|---|---|---|
| `Cs2.ps1` | finds Steam, all libraries, the game, its video settings and runs the checks | nothing |
| `Cs2.ps1 -Json` | the same as data | nothing |
| `Cs2.ps1 -LaunchOptions` | judges your launch options and prints the line to paste | nothing |
| `Cs2.ps1 -BackupConfig` | copies your CS2 config files into a new folder | adds a folder |
| `Cs2.ps1 -ListBackups` | lists them | nothing |
| `Cs2.ps1 -RestoreConfig <name>` | puts one back, after a backup of the present state | CS2 config files |
| `Cs2.ps1 -InstallTemplate` | puts `zazzop_competitive.cfg` next to `autoexec.cfg` | adds one file |

No administrator rights are needed. Reports number the Steam accounts and never print a name or ID; values of launch options that are
not plain numbers are shown as `(hidden)`, because a password or token can be among them.

The step `CS2` of a profile assigns the fast GPU to `cs2.exe`. If you have named a GPU for the game in Windows yourself, that
stays. `-NoFullscreenOptimizations` and `-DefenderExclusion` are only on request; neither has a proven gain in FPS.

## Launch options

None is needed. Every known option is judged in `modules\CS2\CS2.psd1`. The facts come from CS2 build 2000955 (16 December 2026),
through the public [dump of the game files](https://github.com/SteamTracking/GameTracking-CS2).

| Option | Verdict | Why |
|---|---|---|
| `-insecure` | remove | starts without VAC |
| `-allow_third_party_software` | remove | FACEIT AC adds it by itself ([FACEIT](https://support.faceit.com/hc/en-us/articles/360015781379)). By hand only for a test |
| `-high`, `-threads` | remove | priority and thread count belong to Windows and the engine; no documented benefit in CS2 |
| `-tickrate` | does nothing | the server decides ([Valve wiki](https://developer.valvesoftware.com/wiki/Command_line_options_(Source_2))) |
| `-d3d9ex`, `-dxlevel`... | does nothing | CS2 has only DirectX 11 and Vulkan |
| `+cl_updaterate`, `+cl_cmdrate`, `+mat_queue_mode`, `+m_rawinput`, `+cl_forcepreload` | does nothing | these variables do not exist in CS2 |
| `+cl_interp`, `+cl_interp_ratio` | does nothing useful | the first only shows a value; the game says the second is set by `cl_net_buffer_ticks` and should not be changed |
| `-nojoy`, `-softparticlesdefaultoff`, `-limitvsconst`, `-forcenovsync`, `-noreflex` | no known effect | from CS:GO lists; we found no proof for or against |
| `-novid`, `-console`, `+fps_max`, `+exec` | fine | your choice |

An option this tool does not know is reported as unknown, not as wrong.

**Why the tool does not write them.** They are in `userdata\<account>\config\localconfig.vdf`, together with friends, chat and
library settings. Valve does not document the file, Steam rewrites it when it closes, and we could not test a write against a real Steam
client. Pasting one line in Steam takes ten seconds and cannot damage anything.

## Checks

| Check | Source |
|---|---|
| Display mode, refresh rate, V-Sync, Reflex / Anti-Lag 2 | `cs2_video.txt`. The meaning of the values is derived from their names, Valve does not document them |
| Display below its highest refresh rate, Game Mode | same as the audit |
| Overlays and recorders | names of running processes. Whether the overlay is switched on cannot be seen, so these are hints. FACEIT also names overlays as a cause of FPS drops |
| Windows background recording | values behind Settings > Gaming > Captures |
| Mouse acceleration | `MouseSpeed`. CS2 has no `m_rawinput`: there is nothing to switch on |
| Audio | format of the default device and whether its enhancements are off, from the documented endpoint properties. Use one 3D effect only: that of CS2, or Windows Sonic / Dolby / DTS |

## Config backup

Copied are `.cfg`, `.vcfg` and `.txt` files from `userdata\<account>\730\local\cfg` and your own files from `game\csgo\cfg`, with subfolders. Files that
come with the game are left out. Backups are in `%LOCALAPPDATA%\Zazzop-CS2\cs2-config\<date-time>`; the folder names inside hold your Steam
account number, so do not share them.

- Every backup is a new folder. Nothing deletes one.
- Backup and restore refuse to run while `cs2.exe` is running: the game writes its files when it closes.
- Restore first makes a backup, then copies back only files that are in the chosen one.
- Steam Cloud may bring newer settings back. Turn it off for CS2 before you restore, if that happens.
- These are files of a game, not Windows settings: `scripts\Restore.ps1` does not touch them.

## Template

`modules\CS2\zazzop_competitive.cfg` sets few things and explains each: full bandwidth, console on, warnings on the HUD, no music over
footsteps. The rest is commented out and your choice. It holds no binds and no aliases: since August 2024 Valve ignores binds that do several
things at once on its servers, and may kick for automated input
([PC Gamer](https://www.pcgamer.com/games/fps/valve-says-weve-decided-to-draw-a-clear-line-and-bans-snap-tap-keyboard-automation-from-counter-strike-2)).
FACEIT lists config changes as safe ([FACEIT](https://support.faceit.com/hc/en-us/articles/360015788779)).

Every variable was checked in the dump named above: it exists, the game saves it, it needs no `sv_cheats`. A test keeps the file and the
checked list in step. To use it, type `exec zazzop_competitive` in the console or add that line to `autoexec.cfg`. The game keeps the
values afterwards, so make a config backup first.

## Left out on purpose

- **Process priority, affinity, a wrapper around `cs2.exe`.** Not compatible with the rules of this project.
- **`engine_low_latency_sleep_after_client_tick`.** Exists and is often recommended. Valve describes what it does but not when it helps, and we have no measurement.
- **`r_low_latency` and other developer variables.** Hidden from the normal console.
- **`rate 1000000`.** The highest value in the game menu is 786432 ("Unrestricted").
- **Crosshair, viewmodel, sensitivity, radar.** Taste, not optimization.
