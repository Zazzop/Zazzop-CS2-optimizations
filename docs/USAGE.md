# Usage

## The window

Start `cs2opt.exe` with a double-click, or run `cs2opt ui`. The window opens in Microsoft Edge without address bar; if Edge is
missing, in your default browser. Closing the window ends the program.

Every button runs one of the commands below. Nothing changes before you have seen the plan and confirmed it. Then Windows asks for
administrator rights, for this one change.

## The command line

```
cs2opt <group> [subcommand] [flags]   run a command
cs2opt help [group]                   list the commands
cs2opt <command> --help               flags of one command
cs2opt menu                           numbered menu for the terminal
```

### A good order

```powershell
# 1. Look. No administrator rights needed, changes nothing
cs2opt scan
cs2opt hardware profile                          # which profile and options fit this PC

# 2. Measure first (administrator terminal, CS2 running on a practice map)
cs2opt tools fetch presentmon                    # once
cs2opt benchmark run --runs 5 --label before

# 3. Preview, then apply one thing
cs2opt windows profile apply --profile safe
cs2opt windows profile apply --profile safe --apply

# 4. Restart Windows, measure again, compare
cs2opt benchmark run --runs 5 --label after
cs2opt benchmark compare before after            # better, worse, or no proven difference

# 5. Not better? Undo it
cs2opt rollback --last --apply
```

### Flags for every command

| Flag | Effect |
|---|---|
| `--apply` | Make the change. Without it a command only shows its plan |
| `--yes`, `-y` | Answer the question with yes. Still needs `--apply` and administrator rights |
| `--json` | One JSON document on stdout; messages go to stderr |
| `--out FILE.json`, `--out FILE.csv` | Write the result to a file |
| `--no-color` | Plain output |
| `--verbose`, `-v` / `--quiet`, `-q` | More or less output |

Exit codes: `0` ok, `1` error, `2` wrong usage, `3` administrator rights required, `4` cancelled.

## Examples

### Windows

```powershell
cs2opt windows profile list                              # the three profiles, what they cost, which one fits
cs2opt windows profile apply --profile performance       # preview: every change with old and new value
cs2opt windows profile apply --profile safe --steps GPU,Startup --keep-printer
cs2opt windows explain                                   # every service, task and app: what happens to it and why
cs2opt windows faceit                                    # what FACEIT needs, and what this PC has
cs2opt windows memory
cs2opt windows healthcheck                               # after a profile or a Windows update
cs2opt windows repair --sfc --apply
```

Built-in apps are removed only with `--remove-apps`. That is the one step that cannot be undone.

### CS2

```powershell
cs2opt cs2 performance                                   # settings, launch options and the last benchmark in one answer
cs2opt cs2 config list
cs2opt cs2 config compare current player-zywoo
cs2opt cs2 config backup --note "before trying"
cs2opt cs2 config apply player-zywoo --apply
cs2opt cs2 config remove --all --apply
cs2opt cs2 resolution set --width 1024 --height 768 --apply     # CS2 closed
cs2opt cs2 launch analyze
cs2opt cs2 gsi install --apply
```

### Screen

```powershell
cs2opt display profiles                                  # complete setups for 4:3, also for ZOWIE monitors
cs2opt display scaling set --mode black-bars --apply     # goes back after 15 seconds unless you confirm
cs2opt display mode                                      # what the monitor supports
```

### Graphics card

```powershell
cs2opt gpu analyze
cs2opt gpu driver                                        # installed and newest driver
cs2opt gpu nvidia-profile read                           # the driver's settings for CS2
cs2opt gpu nvidia-profile apply --id power --apply
cs2opt gpu bottleneck                                    # while CS2 runs: CPU or GPU limit
cs2opt gpu undervolt --recommend
```

### Network

```powershell
cs2opt network servers                                   # latency to every Valve relay
cs2opt network monitor --duration 10m
cs2opt network bufferbloat                               # uses data, asks first
cs2opt network usage                                     # which programs load the line now
cs2opt network dns test
cs2opt network tcp
```

In the CS2 console, `net_print_sdr_ping_times` shows the game's own measurement of every relay and the route it picked.

### Undo

```powershell
cs2opt rollback                                          # everything that can be undone, newest first
cs2opt rollback --last --apply
cs2opt rollback <id> --apply
cs2opt rollback --all --apply
```

## Good to know

- `optimize` also changes Windows, with single settings instead of a whole profile. It leaves launch options and video settings
  alone unless you add `--cs2-settings`.
- The "High performance" plan is refused on X3D processors with two core groups, which need the Balanced plan. `--force` overrides it.
- Snap Tap and similar keyboard functions: since August 2024 Valve can kick players for automated movement
  ([Valve's text](https://gamingonlinux.com/2024/08/valve-bans-keyboard-automation-in-counter-strike-2-update)). Turn it off before you join.
- Every external program has a time limit: 60 seconds for reading, 10 minutes for changes, 30 minutes for the search for Windows
  updates, 4 hours for SFC and DISM.

## Configuration

`%LOCALAPPDATA%\CS2Optimizer\config.json`, created on the first run:

```json
{
  "benchmarkSeconds": 60,
  "pingCount": 20,
  "pingTargets": ["1.1.1.1", "8.8.8.8"],
  "preferredPops": [],
  "presentMonPath": "",
  "steamPath": ""
}
```

The environment variable `CS2OPT_HOME` moves all data to another folder.

## Command reference

<!-- commands: written by go test ./internal/app -run TestUsage -update-docs -->

### benchmark

Measured frame times: record, import, history, compare, report.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt benchmark` | Same as 'benchmark run' |  |
| `cs2opt benchmark background` | Load of the PC at rest: processes, services, RAM, interrupts (is a debloated PC really quieter?) |  |
| `cs2opt benchmark background compare` | Compare two sets of background measurements: benchmark background compare <before> <after> |  |
| `cs2opt benchmark background list` | List the stored background measurements |  |
| `cs2opt benchmark compare` | Compare two sets of runs by label or id, with a 95% range: benchmark compare <before> <after> |  |
| `cs2opt benchmark export` | Export a session: benchmark export <id> --to DIR (raw CSV + summary + telemetry) |  |
| `cs2opt benchmark frames` | Frame time series and histogram of one session for a chart: benchmark frames <id> |  |
| `cs2opt benchmark history` | All sessions in time order with the changes and updates in between (for a trend chart) |  |
| `cs2opt benchmark import` | Analyse a PresentMon CSV, a CapFrameX record or the [VProf] result of the CS2 benchmark map: benchmark import <file> |  |
| `cs2opt benchmark list` | List saved benchmark sessions |  |
| `cs2opt benchmark report` | One HTML file with charts to keep or share: benchmark report <id> [--against <id>] --to FILE.html |  |
| `cs2opt benchmark run` | Timed PresentMon capture of cs2.exe (+ telemetry), saved and analysed |  |
| `cs2opt benchmark show` | Show one session's statistics: benchmark show <id> |  |
| `cs2opt benchmark start` | Start a manual background capture (stop with 'benchmark stop') |  |
| `cs2opt benchmark stop` | Stop the manual capture and analyse it |  |

### cs2

CS2 settings, config library, launch options, resolution, autoexec, GSI.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt cs2 autoexec` | Show autoexec.cfg or set allowlisted convars (fps cap, HUD telemetry) | with `--apply` |
| `cs2opt cs2 config apply` | Use configs: writes cs2opt_config.cfg and one marked block in autoexec.cfg | with `--apply` |
| `cs2opt cs2 config backup` | Copy all CS2 setting files (video, settings, keys, own .cfg files) of every account |  |
| `cs2opt cs2 config backups` | List the config backups and check them |  |
| `cs2opt cs2 config compare` | Compare two configs, or one with what you use now |  |
| `cs2opt cs2 config list` | Config library: players, crosshairs, weapon positions, autoexec bases and your own profiles |  |
| `cs2opt cs2 config remove` | Stop using an applied config, or remove one of your own profiles | with `--apply` |
| `cs2opt cs2 config restore` | Put the files of a config backup back; CS2 must be closed | with `--apply` |
| `cs2opt cs2 config save` | Save your current settings, a library entry or a crosshair code as your own profile |  |
| `cs2opt cs2 config show` | Every command of one config with its meaning, source and crosshair code |  |
| `cs2opt cs2 detect` | Find Steam, libraries, CS2 install, users and config files |  |
| `cs2opt cs2 gsi install` | Write the official Game State Integration config (read-only telemetry) | with `--apply` |
| `cs2opt cs2 gsi monitor` | Listen for GSI snapshots and log match/round/bomb/player events |  |
| `cs2opt cs2 gsi remove` | Remove the Game State Integration config of cs2opt | with `--apply` |
| `cs2opt cs2 gsi status` | Is Game State Integration installed, and does anything listen to it |  |
| `cs2opt cs2 integrity` | Check CS2 config files for corruption, foreign keys, read-only flags and commands CS2 no longer has |  |
| `cs2opt cs2 launch analyze` | Classify current launch options: useful / deprecated / redundant / harmful |  |
| `cs2opt cs2 launch catalog` | Show the launch-option evidence catalog |  |
| `cs2opt cs2 launch set` | Write cleaned or custom launch options to Steam (Steam must be closed) | with `--apply` |
| `cs2opt cs2 performance` | One answer from video settings, launch options, Reflex, fps_max, shader cache and the newest benchmark |  |
| `cs2opt cs2 resolution` | CS2's resolution, format, window mode and refresh rate, and what the monitor offers |  |
| `cs2opt cs2 resolution set` | Write another resolution to cs2_video.txt; CS2 must be closed | with `--apply` |
| `cs2opt cs2 video analyze` | Compare cs2_video.txt with a competitive profile (performance vs preference) |  |

### data

cs2opt's own history and settings: status, check, export, import, backup, restore.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt data backup` | Zip history, benchmarks, profiles, reports and settings: data backup --to FILE.zip |  |
| `cs2opt data check` | Verify the checksum of every history record |  |
| `cs2opt data export` | Export the history as one JSON file: data export --to FILE.json |  |
| `cs2opt data import` | Merge an exported history: data import FILE.json |  |
| `cs2opt data repair` | Move damaged history lines aside (needs --apply; nothing is deleted) |  |
| `cs2opt data restore` | Restore a data backup; the replaced files are kept (needs --apply) |  |
| `cs2opt data status` | cs2opt's own history and settings: schema, record counts, sizes, damage |  |

### display

Monitors, resolution, refresh rate, black bars or stretched, ZOWIE setups.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt display analyze` | Monitors, current mode vs max refresh, supported rates, DPI scaling, ZOWIE/BenQ detection, DDC/CI probe |  |
| `cs2opt display mode` | All resolutions and refresh rates of each monitor |  |
| `cs2opt display mode keep` | Confirm a display mode change that is waiting |  |
| `cs2opt display mode set` | Set resolution and refresh rate; goes back by itself unless you confirm | with `--apply` |
| `cs2opt display profile show` | The steps of one display profile |  |
| `cs2opt display profiles` | Setups for competitive play (4:3 black bars, stretched, ZOWIE menu) and if this monitor can do them |  |
| `cs2opt display scaling` | Black bars or stretched: how each monitor shows a 4:3 picture, and who scales it |  |
| `cs2opt display scaling keep` | Confirm a scaling change that is waiting |  |
| `cs2opt display scaling set` | Choose black bars, stretched or centered; goes back by itself unless you confirm | with `--apply` |

### doctor

Self-check of cs2opt: folders, settings, history, backups, tools.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt doctor` | Check cs2opt itself: folders, settings, history, backups, helper tools |  |

### gpu

Graphics card, driver, NVIDIA settings for CS2, bottleneck, undervolt assistant.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt gpu analyze` | GPU summary: adapters, driver, live nvidia-smi state, Windows graphics settings, findings |  |
| `cs2opt gpu bottleneck` | While CS2 runs: does the GPU, the CPU or a frame limit decide the frame rate |  |
| `cs2opt gpu driver` | Installed vs latest driver (NVIDIA lookup; AMD/Intel: official page). Never installs |  |
| `cs2opt gpu gamemode` | Windows Game Mode state; --enable/--disable | with `--apply` |
| `cs2opt gpu hags` | Hardware-accelerated GPU scheduling state; --enable/--disable (reboot) | with `--apply` |
| `cs2opt gpu hwaccel` | HAGS, Game Mode, windowed-games optimization, cs2.exe GPU preference, per-process GPU use | with `--apply` |
| `cs2opt gpu nvidia-profile` | Evidence-ranked NVIDIA App (or Control Panel) settings for CS2 (read-only guidance) |  |
| `cs2opt gpu nvidia-profile apply` | Change settings in the driver's CS2 profile (--id power, vsync, ...) | with `--apply` |
| `cs2opt gpu nvidia-profile read` | What NVIDIA's driver is set to for CS2 right now, next to the recommendation |  |
| `cs2opt gpu shadercache` | Shader cache sizes; --clear (troubleshooting, not a tweak) | with `--apply` |
| `cs2opt gpu telemetry` | Live GPU telemetry (nvidia-smi; PDH 3D utilisation for AMD/Intel) |  |
| `cs2opt gpu undervolt` | Efficiency profiles (clock cap + power limit via nvidia-smi), stability monitor, Afterburner guide | with `--apply` |
| `cs2opt gpu vf` | Sample clock/power/temp/P-state/throttle reasons and summarise (voltage is not readable) |  |

### hardware

What is in this PC, and which profile and options fit it.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt hardware analyze` | Detect OS, CPU (X3D), GPUs (hybrid), RAM (DDR4/5, channels, XMP heuristic), board, Modern Standby |  |
| `cs2opt hardware profile` | Which optimisation profile and options fit the parts of this PC, and why |  |

### health

System health check.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt health` | System health check (Windows, drivers, thermals, services, disk) |  |

### network

Ping, monitor, servers, bufferbloat, DNS, TCP, MTU, adapter, background traffic.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt network adapter` | Same as `cs2opt network nic` |  |
| `cs2opt network analyze` | Adapter, link, Wi-Fi, gateway, DNS, WARP, blocker and NIC analysis with A–E findings |  |
| `cs2opt network blocker block` | Block exact relay IPs of chosen POPs (outbound UDP firewall rules) | with `--apply` |
| `cs2opt network blocker list` | Server blocker: POPs, relay counts and active CS2OPT-Block rules |  |
| `cs2opt network blocker unblock` | Remove CS2OPT-Block rules (one POP or --all) | with `--apply` |
| `cs2opt network bufferbloat` | Latency under load (Waveform-style grade) using Cloudflare speed endpoints |  |
| `cs2opt network dns set` | Set DNS servers of one adapter (journaled; DNS does not change in-match ping) | with `--apply` |
| `cs2opt network dns test` | Benchmark current, Cloudflare, Google and Quad9 resolvers (cached + cache-busting) |  |
| `cs2opt network monitor` | Watch the connection: ping, jitter, loss and spikes with their time, until Ctrl+C |  |
| `cs2opt network mtu` | Largest packet that reaches 1.1.1.1 and the nearest Valve relay in one piece |  |
| `cs2opt network nic` | NIC advanced properties by RegistryKeyword with evidence classes |  |
| `cs2opt network nic tune` | Adapter profile: Energy-Efficient Ethernet and power saving off, measured before and after | with `--apply` |
| `cs2opt network ping` | ICMP latency/jitter/loss to gateway, 1.1.1.1 and Valve SDR POPs (+DNS time) |  |
| `cs2opt network plot` | Live latency graph (sparklines) for several targets, CSV export of samples |  |
| `cs2opt network reset` | Repair actions: DNS cache flush, DHCP renew, adapter restart, winsock/IP reset | with `--apply` |
| `cs2opt network route` | Native traceroute / pathping (per-hop RTT and loss) to a POP or host |  |
| `cs2opt network servers` | CS2 server plotter: every SDR POP with relays, latency, loss and jitter |  |
| `cs2opt network tcp` | TCP settings and tweak leftovers compared with the Windows defaults (no effect on in-match ping) |  |
| `cs2opt network tcp reset` | Put changed TCP settings back to the Windows defaults | with `--apply` |
| `cs2opt network usage` | Which programs use the network now (per program as administrator) |  |
| `cs2opt network warp` | Cloudflare WARP detection and honest before/after latency comparison |  |

### optimize

Measure, apply, verify, keep or roll back: profiles and selected recommendations.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt optimize` | Run a whole optimisation profile (competitive, low-latency, max-fps, stable-frametime, custom) | with `--apply` |
| `cs2opt optimize apply` | Apply a profile or selected recommendations (--select), then measure with 'optimize verify' | with `--apply` |
| `cs2opt optimize profiles` | Profiles with effects, hardware, disadvantages, evidence and rollback; --new creates a custom one |  |
| `cs2opt optimize recommend` | Same as `cs2opt recommend` |  |
| `cs2opt optimize rollback` | Undo the changes of the latest (or a given) optimisation cycle | with `--apply` |
| `cs2opt optimize status` | Measure-apply-verify cycles and their verdicts |  |
| `cs2opt optimize verify` | Compare before and after, then advise: keep, roll back or measure again |  |

### power

Power plan analysis and opt-in switching.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt power set` | Opt-in: switch to high\|ultimate\|balanced\|amd-balanced (rollback restores the previous plan) | with `--apply` |
| `cs2opt power show` | Active power plan (by GUID), available plans, Modern Standby (S0) check |  |

### pro

Competitive profiles (low latency, max FPS, stable frametime, balanced).

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt pro apply` | Apply a profile to cs2_video.txt (+ optional fps cap); CS2 must be closed | with `--apply` |
| `cs2opt pro list` | List competitive profiles (built-in and custom) |  |
| `cs2opt pro new` | Create a custom profile file from a built-in profile |  |
| `cs2opt pro show` | Show a profile's settings with impact classification |  |
| `cs2opt pro trends` | Aggregate pro-player setting trends with sources |  |

### recommend

Evidence-ranked optimisation recommendations.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt recommend` | Actionable, evidence-ranked recommendations with the command to apply each |  |

### report

Export a full report (JSON) of the current system state.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt report` | Write a full JSON + Markdown report of hardware, CS2 and findings |  |
| `cs2opt report generate` | Same as `cs2opt report` |  |

### rollback

Undo any change this tool made.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt rollback` | Undo recorded changes: a session id, --last, --all, or single entries with --entry | with `--apply` |
| `cs2opt rollback export` | Export the backup metadata (sessions, entries, old and new values) as JSON |  |
| `cs2opt rollback list` | List rollback sessions and their entries |  |
| `cs2opt rollback verify` | Check every backup (present, unmodified, revertable) and whether the live state still matches |  |

### scan

One-shot system + CS2 scan with prioritised recommendations.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt scan` | Run every read-only check and list findings by severity and evidence |  |

### system

Startup, scheduled tasks, services, processes, USB.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt system info` | Inventory: Windows, CPU, GPU, RAM, board/BIOS, disks, network, drivers; shows what changed since the last run |  |
| `cs2opt system mousetest` | Measure mouse report rate via Raw Input in a foreground test window |  |
| `cs2opt system processes` | CPU/GPU/RAM/I-O per process; cs2.exe priority (live or experimental persist) | with `--apply` |
| `cs2opt system services` | Services: start type (delayed/trigger), dependents, curated changes, protected list | with `--apply` |
| `cs2opt system startup` | Startup apps (Run keys, folders) with Task Manager state and publisher; reversible disable | with `--apply` |
| `cs2opt system tasks` | Scheduled tasks (COM API) with curated safe-to-disable / never-touch lists | with `--apply` |
| `cs2opt system usb` | USB controllers, hubs and input devices; per-device power saving | with `--apply` |

### tools

Helper tools (PresentMon) status and download.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt tools fetch presentmon` | Download the pinned PresentMon 2.6.1 (SHA-256 verified) into Data\tools |  |
| `cs2opt tools status` | PresentMon location, pinned hash check and capture rights |  |

### ui

The app window: dashboard and all modules.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt ui` | Open the app window (dashboard, optimisation, benchmark, recovery) |  |

### version

Show version and build information.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt version` | Show version, commit, build time and toolchain |  |

### windows

Tweaks, debloat, cleanup, restore point, SFC/DISM, devices, updates.

| Command | What it does | Changes the PC |
|---|---|---|
| `cs2opt windows analyze` | Windows version, pending reboot, disk, System Protection, FACEIT prerequisites (read-only), tweak status |  |
| `cs2opt windows audit` | Report about this Windows: load, hardware, start-up, power plan, sound, interrupts, network adapters, FACEIT |  |
| `cs2opt windows background` | Software of other companies that starts with Windows: memory, processor time, switch off by name | with `--apply` |
| `cs2opt windows chipset` | Board, CPU and chipset driver detection with official download links |  |
| `cs2opt windows cleanup` | Temp/cache size report; deletes with --apply (never follows links) | with `--apply` |
| `cs2opt windows debloat` | Remove optional Store apps for the current user (protected list enforced) | with `--apply` |
| `cs2opt windows devices` | Ghost (non-present) devices; safe removal with pnputil | with `--apply` |
| `cs2opt windows explain` | Every service, scheduled task and app: what each profile does with it, and why |  |
| `cs2opt windows faceit` | Does this PC meet the published requirements of FACEIT Anti-Cheat? Read-only |  |
| `cs2opt windows gamesession` | Close programs you do not need, start CS2, open them again after the game |  |
| `cs2opt windows healthcheck` | Health of Windows after a change: services, network, audio, devices, updates, errors, drift |  |
| `cs2opt windows memory` | RAM, standby list, page file, compression and the largest programs; why no RAM cleaner is needed |  |
| `cs2opt windows processes` | Same as `cs2opt system processes` | with `--apply` |
| `cs2opt windows profile apply` | Preview or apply a Windows profile: services, privacy, tasks, startup, power plan, network, apps | with `--apply` |
| `cs2opt windows profile list` | The three Windows profiles: what they do, what they cost, which one fits this PC |  |
| `cs2opt windows repair` | SFC / DISM checks and repairs with CBS.log summary (admin) | with `--apply` |
| `cs2opt windows restorepoint create` | Create a restore point (handles the 24 h frequency limit, verifies) | with `--apply` |
| `cs2opt windows restorepoint list` | List System Restore points and System Protection state (admin) |  |
| `cs2opt windows services` | Same as `cs2opt system services` | with `--apply` |
| `cs2opt windows snapshot` | Record the configuration of Windows, to see later what changed |  |
| `cs2opt windows snapshot compare` | What differs between a snapshot and now, or between two snapshots |  |
| `cs2opt windows snapshot list` | List the snapshots |  |
| `cs2opt windows startup` | Same as `cs2opt system startup` | with `--apply` |
| `cs2opt windows tasks` | Same as `cs2opt system tasks` | with `--apply` |
| `cs2opt windows tweaks apply` | Apply catalog tweaks by profile/class or id (journaled, reversible) | with `--apply` |
| `cs2opt windows tweaks defaults` | Reset known placebo tweaks (SystemResponsiveness, NetworkThrottlingIndex, MMCSS Games, ...) to Windows defaults | with `--apply` |
| `cs2opt windows tweaks list` | Registry tweak catalog with class, evidence, risk and current state |  |
| `cs2opt windows update` | Windows Update status; driver-exclusion and Delivery Optimization policies | with `--apply` |

<!-- /commands -->
