# NVIDIA driver settings for CS2

Researched on 2026-12-31. Test PC: a laptop with a T1000 (driver 621.47) and Intel graphics.

**OBSERVED** means tried on that PC. **NOT TESTED** means exactly that.

## 1. Summary

| Question | Answer |
|---|---|
| Can the app read the driver's CS2 settings? | Yes, with NVIDIA's public NVAPI, without cgo: `gpu nvidia-profile read`. OBSERVED |
| Can it write them? | Yes, in code and in tests with a fake driver: `gpu nvidia-profile apply`. It has never written to a real driver. NOT TESTED |
| Do we need NVIDIA Profile Inspector? | No, see §6. |
| Does a setting here raise FPS in CS2? | We found no measurement that shows it for every PC. So nothing is applied by a profile, only by hand. |

## 2. Sources

| What | Where |
|---|---|
| Functions, structures, status codes, function numbers | [github.com/NVIDIA/nvapi](https://github.com/NVIDIA/nvapi), MIT, commit `51e5aae4` ("R620-Developer SDK"): `nvapi.h`, `nvapi_lite_common.h`, `nvapi_interface.h` |
| Setting numbers and values | same place, `NvApiDriverSettings.h` |
| Low Latency Mode "On" = 1 frame queued | [NVIDIA, Gamescom 2019 driver](https://www.nvidia.com/en-gb/geforce/news/gamescom-2019-game-ready-driver/) |
| Reflex takes precedence over Low Latency Mode | [NVIDIA latency guide](https://www.nvidia.com/en-us/geforce/guides/system-latency-optimization-guide) |

Nothing is reverse engineered. `nvapi64.dll` has one export, `nvapi_QueryInterface(number)`, and NVIDIA publishes the numbers in `nvapi_interface.h`. NVIDIA's own static library uses the same way.

## 3. How the layouts were checked

1. The Go structures are written from the headers. The size is part of each structure's version number, and the build fails when a size is wrong.
2. The driver checks that version and answers `INCOMPATIBLE_STRUCT_VERSION` (-9) when it does not match. OBSERVED: it accepts all that reading needs. Writing uses the same setting structure.
3. A read-only integration test lists all settings of the CS2 profile (18 on the test PC) as one array and then reads each number setting by itself. Value, origin and "set by the user" agree for all of them. A wrong size would shift every row of the array. OBSERVED

## 4. Settings

| id | Setting | Number | Values the app knows | Without `--value` |
|---|---|---|---|---|
| `power` | Power management mode | `0x1057EB71` | adaptive, max-performance, driver-controlled, consistent-performance, min-power, optimal-power | max-performance |
| `low-latency` | Low Latency Mode (Maximum Pre-Rendered Frames) | `0x007BA09E` | off, on | none |
| `vsync` | Vertical sync | `0x00A879CF` | app-controlled, off, on, fast, half-refresh, third-refresh, quarter-refresh | off |
| `gsync` | G-SYNC for this program | `0x10A879CF` | allow, off | none |
| `max-fps` | Max Frame Rate | `0x10835002` | off, 20 to 1000 | none |
| `texture-filtering` | Texture filtering - Quality | `0x00CE2691` | high-quality, quality, performance, high-performance | none |
| `threaded` | Threaded optimization | `0x20C1221E` | auto, on, off | none |
| `shader-cache` | Shader Cache Size | `0x00AC8497` | off, unlimited, a number of MB | none |

"none" means that no value is better for everybody, so the user has to choose one.

- **Power management.** Class C/B. Useful when the clock of the card drops while CS2 runs (`gpu vf` and `gpu bottleneck` show that). It costs heat and power. Only for CS2, never global.
- **Low Latency Mode "Ultra"** has no entry in the public header. The app cannot see it and says so. With Reflex on in CS2 it does not matter.
- **V-Sync off** is wrong for people who play with G-SYNC, V-Sync and Reflex together. The preview shows the old value, and nothing runs without `--apply`.

## 5. How the commands work

`read` asks the driver which profile belongs to the path of `cs2.exe` (or to the name, when CS2 is not found). It shows each value and where it comes from: the CS2 profile, the global settings or the driver default. It needs no administrator rights. OBSERVED

`apply` changes only the CS2 profile:

1. It reads the value now. "The user never set it" is stored as its own state, not as a number.
2. Preview, then `--apply`, then the journal, then the change and `NvAPI_DRS_SaveSettings`.
3. It opens a new session and reads the value again. A session also answers with values that were never saved, so reading in the same one proves nothing.
4. When one change fails, the changes before it are taken back.

Rollback writes the old value, or calls `NvAPI_DRS_RestoreProfileDefaultSetting` when there was none. The journal handler accepts only the eight settings and known values, because the journal is a file that others could edit. When a driver installation has removed the profile, rollback says so.

NOT TESTED: writing to a real driver, and whether the driver asks for administrator rights. If it does (-137), the user gets that message and nothing is changed.

## 6. NVIDIA Profile Inspector: not needed

[Nvidia Profile Inspector](https://github.com/Orbmu2k/nvidiaProfileInspector) is a good tool (MIT) and uses the same NVAPI functions. We do not ship, download or start it:

- For the settings in §4 it adds nothing. The app reads and writes them itself.
- Its extra value is hidden settings. Its README warns that settings may do nothing or cause issues. We have no measurement that one of them helps CS2.
- It imports whole `.nip` files. The app could not record the old value of each setting in its journal, so rollback would not be exact.
- One more program from a third party has to be downloaded, checked and updated.

People who use it already lose nothing: `gpu nvidia-profile read` also shows what was set there, as far as the setting is in §4.

## 7. Scaling and own resolutions

- `NvAPI_DISP_GetDisplayConfig` gives the scaling NVIDIA uses for each monitor. `display scaling` only reads it.
- NVAPI can also set the scaling. We use Microsoft's `SetDisplayConfig` instead, because it works for every maker and has a test mode.
- "Override the scaling mode set by games" and "Perform scaling on: GPU / Display" are not set by the app. `display scaling` gives the path in the control panel.
- The app does not create own resolutions. ZOWIE warns that they can damage the monitor and void the warranty ([ZOWIE FAQ](https://zowie.benq.com/en-us/support/products/monitor/xl2546k/faq.html)).
