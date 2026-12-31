# Test results

What was tested for version 2.0.0, where, and what still needs a real gaming PC. Every commit runs the automatic part again:
[CI](https://github.com/Zazzop/Zazzop-CS2-optimizations/actions/workflows/ci.yml).

## Automatic, on every commit

| Check | What it proves |
|---|---|
| Go unit tests, also with the race detector | Analysis, plans, undo and every refusal, against a simulated Windows |
| Command table test | Every command that can change something is run without `--apply`: no write reaches the system |
| staticcheck, govulncheck | No suspicious code, no known vulnerability in what is used |
| Pester and PSScriptAnalyzer | The Windows engine: what each step plans on given hardware, what its guard refuses |
| Window check | Every page opens in a real browser in English and Turkish without a script error |
| Apply check in the window | Preview, extra confirmation, declined prompt, failure, cancel, undo. Against a simulated command |
| **Real run of the app** | On a throwaway Windows: single settings, CS2 files, TCP reset, a scheduled task and the Safe profile are applied and undone, and the state is compared with the one before |
| **Real run of the engine** | On a throwaway Windows: all profiles are applied and restored, and the state is compared |

The throwaway machines are Windows Server without a graphics card, without CS2 and without a monitor.

## By hand

On a laptop with Windows 11 in Turkish, Intel i7-10750H and NVIDIA T1000. Only analysis and previews: nothing was applied there.
Graphics card values were compared with `nvidia-smi`. The live values of the dashboard cost about 2 % of one processor core, and nothing
is sampled while the window is hidden.

## Not tested yet

Nobody has done these on a real PC. They are built and covered by simulated tests only:

- **CS2 itself:** recording FPS while the game runs, the bottleneck test, live match data, applying configs in the game.
- **The administrator prompt** between the window and a change. The test machines run as administrator all the time.
- **Screen changes:** black bars, stretched, resolution, and the return to the old picture after 15 seconds.
- **NVIDIA profile, GPU scheduling, undervolt limits** on a GeForce card. Everything for AMD cards on an AMD card.
- **Network adapter and DNS changes**, Wi-Fi.
- **Game session:** closing programs, starting CS2, opening them again.
- **A ZOWIE monitor**, and the reference PC (Ryzen 7 5700X3D, RTX 3070, 1024x768 with black bars).

**No FPS gain has been measured for any profile.** Record your own runs before and after.

Results of the older command line version: [history](history/TEST_RESULTS-1.0.0.md).
