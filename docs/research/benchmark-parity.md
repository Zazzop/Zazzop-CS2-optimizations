# Benchmark and CS2 modules: PowerShell engine and Go

> **Done on 2026-12-31:** `engine/modules/Benchmark`, `CS2/Config.ps1`, `CS2/Checks.ps1`, the config template and the scripts `Benchmark.ps1`, `Snapshot.ps1`, `Cs2.ps1` are removed. The gaps went to `windows snapshot` (state of the PC, without a benchmark) and `windows audit` (playback device, `HistoricalCaptureEnabled`, boot and sign-in time, `svchost.exe` count). Dropped for good: `-DisplayedOnly`, P95 frame time, clock and GPU temperature at rest. The rest of this page is the comparison from before.

What the PowerShell engine does in `engine/modules/Benchmark`, `engine/modules/CS2` and their scripts, and the Go
command that does it now. State: 2026-12-31. A row without a Go command says why.

"Same" means the same input gives the same kind of answer. The numbers can differ where the last column says so.

## Frame times (`Frames.ps1`, `Benchmark.ps1`)

| PowerShell | Go | Difference |
|---|---|---|
| `-ImportFrames` PresentMon CSV, 1.x and 2.x | `benchmark import FILE…` | Same |
| CapFrameX CSV with `//Name=Value` lines | `benchmark import` | Same |
| Files saved again by a spreadsheet: `;`, tab, decimal comma | `benchmark import` | Same |
| No frame time column: `CPUBusy + CPUWait` | `benchmark import` | Same |
| CapFrameX record (JSON), several runs in one file | `benchmark import` | Same. Every run becomes a session |
| CS2 console: `[VProf] FPS: Avg=…, P1=…`, from `console.log` or `-ImportText` | `benchmark import console.log`, `benchmark import --text "…"` | Same |
| `-Last n` | `benchmark import --last n` | Same |
| Frames of frame generation are left out | all imports and captures | Same. Counted in `generatedFrames` |
| Frames that never reached the screen are counted | `droppedFrames` in the session | Same |
| `-DisplayedOnly`: adds the time of a frame that never reached the screen to the next one | **not ported** | The count is there. The option gives numbers that cannot be compared with sessions made without it |
| Same run imported twice is refused | stored, with a note that names the first import | Go sessions are single files, not sets, so nothing is counted twice without the user choosing both |
| `-Name`, `-Replace`: a named set of runs | `--label` on import and run; compare takes a label | A set is every run with the label. `-Replace`: use a new label |
| Mixed measurement columns in one set are refused | `benchmark compare` warns | The result is shown with the warning |
| Average FPS | `avgFps` | Same formula: frames ÷ time |
| 1 % and 0.1 % low | `low1AvgFps`, `low01AvgFps` | Both average the slowest frames. The engine takes 1 % of the frames, rounded up; Go takes every frame at or above the R-8 quantile. The engine leaves the 0.1 % low out below 1,000 frames, Go warns below 3,000 |
| P1 as CS2 prints it | `p1Fps`, `p01Fps` | Only for the CS2 console line in the engine; Go calculates it for every run |
| Median, P99, standard deviation | `frameTimeMedianMs`, `frameTimeP99Ms`, `frameTimeStdMs` | P99: nearest rank in the engine, R-8 in Go. The deviation divides by n, not n − 1. With thousands of frames both differences are tiny |
| P95 frame time | **not ported** | The engine shows and compares it. Median, P99 and the histogram of `benchmark frames` cover the same range |
| Stutter: 2.5 × the median of 30 frames and 4 ms longer | `spikes`: 2 × the median of the run and longer than `--spike-ms` (8) | Another rule, kept because stored sessions use it. New next to it: `consistencyPct` |
| `-CompareFrames` with a t interval | `benchmark compare` | Welch interval on the logarithm, one run is one sample, at least 3 runs per side. Go judges average FPS, P1 and input latency only and shows the rest; the engine judged every row |
| `-Html` | `benchmark report ID --against ID --to FILE.html` | Same idea: no scripts, no internet, names taken out |

## Capture (`Capture.ps1`)

| PowerShell | Go | Difference |
|---|---|---|
| Own copy of PresentMon with an Intel signature | `tools fetch presentmon`, or `presentMonPath` in config.json | Go pins one version by SHA-256 |
| `-Capture -Seconds -Delay` | `benchmark run --duration --delay --runs` | Go also samples CPU, GPU and RAM and sends live FPS |
| – | `benchmark start`, `benchmark stop` | Only in Go |

## Load of the PC at rest (`Load.ps1`)

| PowerShell | Go | Difference |
|---|---|---|
| `-Save NAME` | `benchmark background --label NAME` | Performance counters instead of WMI. One value per second, the median is stored |
| `-Compare a,b` | `benchmark background compare a b` | Welch interval, at least 3 measurements per side |
| Processes, threads, running services, startup apps, RAM, commit, CPU busy, GPU busy, context switches, interrupts, DPC and interrupt time, busiest core | same names in `values` | Same |
| `svchost.exe` count | **not ported** | Left out: running services are counted |
| CPU clock while busy, GPU temperature | **not ported** for the PC at rest | Both are measured during `benchmark run`, where they matter |
| The five programs with most CPU time | `system processes` | Another command |
| Router ping, jitter, loss | the `network` commands | Another module |
| Boot time and time from sign-in to desktop | **not ported** | Read from the event log, one value per boot. Belongs to the Windows module |

## State of the PC (`State.ps1`, `Snapshot.ps1`)

| PowerShell | Go | Difference |
|---|---|---|
| Services, startup apps, registry values of the catalog | `pcstate.json` in every session, compared by `benchmark compare` and `benchmark report` | Taken by itself before every capture. Running programs and `cs2_video.txt` are in it too |
| Power plan, Windows build, driver, HAGS | `env` in every session | Same |
| Scheduled tasks, adapter settings, DNS, single power settings, installed apps, Windows features | **not ported** | Not part of a benchmark session so far. Keep `Snapshot.ps1` until the Windows module has a snapshot of its own |
| A record without a benchmark, `-Compare NAME` with now | **not ported** | Go stores the state only together with a run |

## CS2 (`modules/CS2`, `Cs2.ps1`)

| PowerShell | Go | Difference |
|---|---|---|
| Report and checks | `cs2 detect`, `cs2 performance`, `cs2 video analyze` | Findings are ranked and use the newest benchmark |
| Launch options, judged, with a clean line | `cs2 launch analyze`, `cs2 launch set --clean` | Go can also write them |
| Display mode, refresh rate, Reflex, V-Sync | `cs2 performance`, `cs2 resolution` | Same |
| Overlays and recorders that are running | `cs2 performance` | Same list |
| Background recording | `windows tweaks list`: `AppCaptureEnabled` | Another module. `HistoricalCaptureEnabled`, the switch for "Record what happened", is **not read** by any Go package |
| Mouse acceleration | `windows tweaks list` | Another module |
| Steam at sign-in | `system startup` | Another module |
| Format and enhancements of the playback device | **not ported** | Needs the Windows audio COM interface. Belongs to the Windows module |
| `-BackupConfig`, `-ListBackups`, `-RestoreConfig` | `cs2 config backup`, `backups`, `restore` | Files are checked by hash, a restore is in the rollback journal. The engine refuses a backup while CS2 runs; Go makes it and warns that the running session is not in it |
| `-InstallTemplate` | `cs2 config apply autoexec-competitive` | Goes into a file of its own, with one guarded line in `autoexec.cfg` |

## Can the PowerShell files go?

| File | Answer |
|---|---|
| `Benchmark/Frames.ps1`, `Capture.ps1`, `Load.ps1`, frame and load parts of `Report.ps1`, `scripts/Benchmark.ps1` | Yes, if the rows marked "not ported" in the first three tables are accepted |
| `Benchmark/State.ps1`, `scripts/Snapshot.ps1` | Not yet, see above |
| `Report.ps1`: `Export-CsRunReport`, `Hide-CsPersonal`, the page frame | Only when the run report of the engine is replaced |
| `CS2/Config.ps1` | Yes |
| `CS2/Checks.ps1`, `scripts/Cs2.ps1` | Yes, after the audio check and `HistoricalCaptureEnabled` have a new place |
| `CS2/CS2.ps1` (`Step-CS2`) | Not checked here: it is part of the engine's apply run |
