# Measuring before and after

This project promises no FPS. It gives you the tools to measure on your own PC, and it says "unclear" when the numbers do not
show anything. That will happen often: most Windows settings change FPS in CS2 by less than two runs of the same benchmark
differ from each other.

There are two separate measurements. Do not mix them up.

| | What it measures | What it does not tell |
|---|---|---|
| Background load, `Benchmark.ps1 -Save` | what Windows does while nobody uses it | FPS, frame times, input latency |
| Frame times, `Benchmark.ps1 -ImportFrames` | how evenly and how fast CS2 delivers frames | why |

Fewer processes and less RAM in use are not a goal by themselves. A process that sleeps costs no CPU time. If the background
load goes down and the frame times stay the same, the game did not get faster.

## A fair comparison of CS2

1. Use something that repeats exactly. We suggest the workshop map
   [CS2 FPS BENCHMARK DUST2](https://steamcommunity.com/sharedfiles/filedetails/?id=3240880604). Its author says that its
   results should only be compared with itself, not with matches: offline, your PC also simulates the whole game.
2. **Measure offline, never in a FACEIT match.** We found no statement of FACEIT on whether PresentMon, CapFrameX or RTSS are allowed
   (searched in December 2026). Close them before you play there. The result that CS2 prints itself needs no extra program.
3. Change one thing at a time. A driver, game or Windows update in between makes the comparison worthless.
4. Same resolution, same video settings, same power mode, no FPS limit (`fps_max 0`) and V-Sync off for the test. With a limit you measure the limit.
5. Restart, wait 5 minutes, close the browser and everything else that updates itself.
6. Run the benchmark once and throw the result away: shaders and files are loaded in the first run.
7. Do **at least 3 runs, better 5**, of at least 30 seconds each, 60 or more is better.
8. Apply the change, restart, and repeat from step 5 in the same way.
9. If the result matters to you, undo the change and measure a third time. If the numbers do not go back, something else
   changed: temperature, an update, the time of day.

### With what CS2 prints

After the benchmark map the console shows a line like `[VProf] FPS: Avg=517.3, P1=183.5`. Copy it:

```powershell
.\scripts\Benchmark.ps1 -ImportText "[VProf] FPS: Avg=517.3, P1=183.5" -Name before
```

If you start CS2 with `-condebug`, it writes its console to `console.log` in `game\csgo`. That file also gets the summaries of your matches, so
take only the last ones: `-ImportFrames "<path>\console.log" -Last 3 -Name before`.

### With PresentMon or CapFrameX

```powershell
.\scripts\Benchmark.ps1 -ImportFrames run1.csv,run2.csv,run3.csv -Name before
.\scripts\Benchmark.ps1 -ImportFrames run4.csv,run5.csv,run6.csv -Name after
.\scripts\Benchmark.ps1 -CompareFrames before,after -Html
```

CSV files of PresentMon 1.x and 2.x, and CSV and JSON files of CapFrameX are read. Files with several programs are filtered to `cs2.exe`.

If you have PresentMon 2.x ([releases](https://github.com/GameTechDev/PresentMon/releases)), the script can start it for you:

```powershell
.\scripts\Benchmark.ps1 -Capture -PresentMonPath C:\Tools\PresentMon-2.6.1-x64.exe -Name before -Seconds 60 -Delay 10
```

It is started only when it has a valid signature of Intel Corporation. This tool does not download it. PresentMon needs administrator rights, or an
account in the group Performance Log Users.

## Definitions

`t` is the list of frame times of one run in milliseconds, `N` their number. Frame time is `MsBetweenPresents`, the time from
one Present call to the next. If a file does not have it: `FrameTime`, `MsBetweenAppStart`, or CPU busy + CPU wait. These differ slightly, so
runs with different sources cannot be put into one set.

| Value | Definition |
|---|---|
| Average FPS | `1000 * N / sum(t)`: frames divided by time. Not the average of FPS values, which is always too high |
| Median frame time | half of the frames were faster |
| P95, P99 frame time | nearest rank: the smallest frame time that at least 95 % (99 %) of the frames did not exceed |
| 1 % low, 0.1 % low | the slowest 1 % (0.1 %) of all **frames**, rounded up to whole frames; their average frame time, written as FPS |
| Frame time deviation | sample standard deviation of `t` |
| Stutter | a frame that took more than 2.5 times the median of the 30 frames before it, **and** at least 4 ms longer than that median |
| Never displayed | frames that PresentMon reports as dropped |
| P1 | printed by CS2. Valve has not published how it is computed. It is compared only with itself |

- "1 % low" has no standard. CapFrameX's "1% low average" is the same idea as ours; MSI Afterburner and others count the slowest
  frames until they make up 1 % of the *time*, or show the P99 frame time as FPS. Compare only numbers of the same tool.
- The two limits of the stutter definition are our choice. They ignore a slow change of the scene and differences that are too small to see.
- Frames that were never displayed count, because every FPS counter counts them. Without V-Sync that is normal. With `-DisplayedOnly` their time is
  added to the next displayed frame. Deleting them would delete time, and the FPS would come out wrong.
- Frames made by frame generation are left out, and the run is marked: it should not be used for a comparison.
- A run below 30 seconds or 1,000 frames gets a warning. The 0.1 % low is not given below 1,000 frames, and below 10,000 frames
  it rests on fewer than 10 frames.

## When is a difference real?

One run is one measurement, however many frames it has. The comparison takes one value per run (for the background load: one per
boot) and computes the change in percent with a 95 % range (Welch's interval on the logarithms).

- The whole range above or below 0: "higher" or "lower".
- The range includes 0, or fewer than 3 runs on one side: "unclear". This does not mean "no effect". It means that these runs do not show one.

Limits:

- "Better" says nothing about size. +0.4 % can be real and still not matter.
- The report shows up to nine values. If nothing changed, a 95 % range is still wrong about once in 20 values. One lonely "better" among
  eight "unclear" is weak evidence.
- The range covers chance between runs. It does not cover mistakes that hit one side only, like an update or a hotter room.

## Background load

```powershell
.\scripts\Benchmark.ps1 -Save before        # after a restart and 5 minutes of waiting; repeat after 2 more restarts
.\scripts\Benchmark.ps1 -Save after
.\scripts\Benchmark.ps1 -Compare before,after -Html
```

| Value | Meaning and limits |
|---|---|
| Processes, services, threads | a count, not a cost |
| RAM in use, committed memory | Windows uses free RAM as cache on purpose. Matters only when RAM runs out |
| CPU busy, DPC and interrupt time, context switches | averages of 12 windows of 5 seconds. The script itself causes a small part, on both sides |
| CPU clock while busy | the average clock of the moments when the CPU was not idle, for all cores together |
| GPU busy | the busiest engine of the busiest graphics card, all programs together |
| GPU temperature | only NVIDIA (`nvidia-smi` in System32), and not on laptops, where asking wakes up the graphics card |
| Router round trip, jitter, loss | 50 pings to your router. Jitter is the average difference between two answers in a row. It shows a bad Wi-Fi link, not your ping to a game server. Routers answer pings when they have time |
| Boot time, sign-in to desktop | from Windows' own event log, if it recorded this boot |

A value that cannot be read is "not available", never 0.

**CPU temperature is left out.** Windows has no general way to read it. The value many scripts show (`MSAcpi_ThermalZoneTemperature`)
is a thermal zone that the board maker defines, often not the CPU and sometimes a constant. Real sensors need a kernel driver, and this tool installs none.

**DPC time is not latency.** A single long DPC can cause a stutter without changing the average. LatencyMon or Windows Performance Recorder show that.

## State snapshots

`Snapshot.ps1` is not a benchmark. It records the configuration (services, tasks, startup apps, registry values of this project, adapters, DNS,
power plan, apps, features) so that you can see what is different later, for example after a Windows update: `Snapshot.ps1 -Compare before`.
Restore does not use these files. It uses the backups in `%ProgramData%\Zazzop-CS2`, which only administrators can change.

## Files

Everything is stored in `%LOCALAPPDATA%\Zazzop-CS2`: `load`, `frames`, `snapshots` and `reports`. Nothing is sent anywhere. The files hold no computer
or user name, no SID and no MAC or IP address. They do hold names of programs, tasks and apps: look through a file before you post it.
