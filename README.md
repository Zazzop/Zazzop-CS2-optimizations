<p align="center">
  <img src="https://cdn.simpleicons.org/counterstrike/FFB400" width="88" alt="Counter-Strike icon">
</p>

<p align="center">
  <img src="assets/banner.svg" alt="CS-FPS-OS">
</p>

<p align="center">
  <img src="https://img.shields.io/badge/Counter--Strike%202-only-FFB400?logo=counterstrike&logoColor=white&style=for-the-badge" alt="CS2">
  <img src="https://img.shields.io/badge/FACEIT%20AC-safe-FF5500?logo=faceit&logoColor=white&style=for-the-badge" alt="FACEIT AC safe">
  <img src="https://img.shields.io/badge/Windows-11-0078D4?style=for-the-badge" alt="Windows 11">
  <a href="https://github.com/Zazzop/CS-FPS-OS/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/Zazzop/CS-FPS-OS/ci.yml?branch=main&label=safety%20tests&style=for-the-badge" alt="CI"></a>
  <img src="https://img.shields.io/badge/license-MIT-39FF88?style=for-the-badge" alt="MIT">
</p>

<p align="center"><b>English</b> · <a href="README.tr.md">Türkçe</a></p>

---

**CS-FPS-OS** turns a normal Windows 11 install into a machine that does one job: **CS2 on Steam with FACEIT AC**.
It goes as far as the AtlasOS / Tiny11 school of debloating, but it stops where FACEIT starts checking.
Stripped builds such as AtlasOS, ReviOS and Tiny11 fail FACEIT with *"missing security updates"*, TPM or HVCI errors. CS-FPS-OS does not.

**What it buys you:** fewer background processes, less RAM in use, no pop-ups over the game, more privacy and a smaller attack surface.
**What it does not promise:** FPS. No source we found has measured a CS2 FPS or latency gain from switching off any of these services, tasks or apps. Measure your own PC with **Snapshot** (below) and a CS2 benchmark.

| | Stock Windows 11 | Default | With `-Extended` |
|---|---|---|---|
| `svchost.exe` | [about 67-74](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring) | a few less | [about 17-21](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring) |
| All processes at idle | 130-160 | not measured yet | typically 35-45 (Defender on) |
| FACEIT AC | works | **works** | **works** |

*The process counts are typical, not guaranteed: GPU, audio and peripheral software adds its own. A lower number is tidier, it is not a faster game.*

## ⚡ Install

PowerShell, **as administrator**:

```powershell
$v='v1.2.0'; $sha='4C3D8D596A7028E7733215999CD2BCA5689ECE29D6FA0929E32DA2DB5A02114C'; $z="$env:TEMP\CS-FPS-OS-$v.zip"; $d="$env:TEMP\CS-FPS-OS-$v"
iwr "https://github.com/Zazzop/CS-FPS-OS/releases/download/$v/CS-FPS-OS-$v.zip" -OutFile $z -UseBasicParsing
if ((Get-FileHash $z -Algorithm SHA256).Hash -ne $sha) { Remove-Item $z; throw 'SHA-256 mismatch: download not trusted' }
Expand-Archive $z $d -Force; powershell -ExecutionPolicy Bypass -File "$d\CS-FPS-OS.ps1"
```

What is new: see the [changelog](CHANGELOG.md). **Coming from v1.1.0 or older?** Read [No longer changed](#no-longer-changed) first.

The command installs a pinned release and refuses to run it if the SHA-256 does not match ([release notes](https://github.com/Zazzop/CS-FPS-OS/releases/latest)).

Or download the ZIP from [Releases](https://github.com/Zazzop/CS-FPS-OS/releases/latest), check its SHA-256, extract it, right-click **`CS-FPS-OS.ps1`** and choose **Run with PowerShell**. The menu asks for administrator rights once.

```
[1] Audit         process count, RAM, hardware, GPU, displays, startup, network, FACEIT readiness (read-only)
[H] Audit report  same, and saves it to the Desktop as HTML + JSON
[S] Snapshot      measure the background load, before and after (read-only, 1 minute)
[P] Preview ALL   show every change Apply ALL would make (changes nothing)
[2] Apply ALL     every step below (3-8)
[3] Services      disable services a CS2 PC does not need (hardware-aware)
[4] Tweaks        telemetry, suggestions, Widgets, Game Bar recording, mouse, Sticky Keys prompt, looks
[5] Tasks         scheduled tasks + startup apps
[6] Network       adapter power saving off, NetBIOS/discovery/file sharing off
[7] CS2           high-performance GPU (for PCs with two GPUs)
[G] GPU           turn on hardware-accelerated GPU scheduling if supported (optional, reboot)
[8] Apps          remove ~30 built-in apps (NOT undoable)
[9] Restore       undo everything CS-FPS-OS changed (except removed apps)
[R] Restore old   undo only what older versions changed and this one no longer does
[E] Extended set  on/off: adds changes that are unproven or cost a feature
```

Each menu entry runs one script from [`scripts/`](scripts). Every step makes its own backup, so you can run them one at a time.

**Order:** Audit → **Preview ALL** → Apply ALL (or the steps you want) → **reboot** → Audit.

Every step script also takes `-Preview`. It runs the same detection and prints each change it would make, without writing anything.

### Audit reports

Audit changes nothing. It can also save its result and compare two results:

```powershell
.\scripts\Audit.ps1 -Html -Json                    # saves to the Desktop; -OutputFolder <folder> for another place
.\scripts\Audit.ps1 -Compare before.json           # before.json against the PC as it is now
.\scripts\Audit.ps1 -Compare before.json -With after.json
```

- The comparison shows background load (processes, services, RAM) and the checks that changed. It does not measure FPS.
- Audit also warns when a monitor runs below its highest refresh rate, when Game Mode is off, and when your Windows version no longer gets security updates.
- The files contain no computer name, user name or address. Process, startup app and adapter names are in them, so look before you share.
- Run it as administrator. Without that, Secure Boot, TPM and boot settings are skipped.

## 🧩 Default and Extended

**Default** is the set with little to lose. **Extended** (`-Extended`, or **[E]** in the menu) is everything that is reversible but unproven, or that costs you a feature or some isolation. It has no measured FPS gain in CS2 either: that is why it is not the default.

| Area | Default | Extended adds | What Extended costs you |
|---|---|---|---|
| **Services** | Up to 84, most of them start-on-demand and not running anyway: telemetry (DiagTrack), Xbox network services, Remote Desktop and remote registry, WinRM, file sharing server, UPnP/SSDP, IP Helper, hotspot, P2P, maps, location, phone, wallet, plus the hardware groups below | Up to 17: Search indexer, SysMain, crash reports (WER), diagnostics (DPS), connected devices, clipboard history, media flyout, smart card, WSL file access | Search in Start, Explorer and Outlook gets slower or misses files. No crash reports when CS2 or a driver crashes. Troubleshooters stop working. No Night light, Phone Link, `Win+V` history or smart card sign-in |
| **Registry** | Telemetry at "required only", no ads or suggestions, no Search box, Widgets, Recall data or Game DVR; Game Mode on; mouse acceleration off; no Sticky Keys prompt; active hours; no animations or transparency | svchost grouping (`SvcHostSplitThresholdInKB`), Store apps may not run in the background, `SystemResponsiveness = 10`, OneDrive sync off | **Less isolation between services** (one crash takes several down): Microsoft split them for [reliability and security](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring). No notifications from Store apps |
| **Scheduled tasks** | 12: CEIP, feedback, disk diagnostics, maps, startup statistics | Crash report queue, device census, OneDrive tasks | See above |
| **Startup apps** | Run keys and Startup folders are switched off the way Task Manager does it, except: Steam, FACEIT, voice apps, GPU/audio/headset/peripheral software, touchpad drivers, OEM fan and power tools, antivirus, VPNs, password managers, streaming tools and OneDrive. `-KeepStartup 'Spotify,Notion'` keeps more | OneDrive too | OneDrive does not start |
| **Network adapter** | Energy saving off, RSS on, discovery, file sharing and NetBIOS off | Interrupt moderation off, DSCP 46 for `cs2.exe` | More CPU time during downloads. Some network devices [handle tagged packets badly](https://learn.microsoft.com/en-us/gaming/gdk/_content/gc/networking/overviews/qos-packet-tagging) |
| **CS2** | High-performance GPU | Fullscreen optimizations off | Slower Alt-Tab, no overlays on top |
| **Apps (NOT undoable)** | About 30 without data of yours: Copilot, Widgets, Teams, Bing apps, Solitaire, Office hub, Xbox app, Maps, Dev Home, Feedback Hub, Quick Assist... | OneDrive, Xbox Game Bar, Outlook, Mail, Sticky Notes, OneNote, To Do, Clipchamp, Power Automate, Camera, Clock, Sound Recorder, Media Player, Phone Link, Get Help | **Notes, mail accounts, recordings and projects kept only in these apps can be lost** |

With `-Extended`, add `-KeepOneDrive` to keep OneDrive. It is kept anyway when your Desktop, Documents or Pictures are backed up to it.
The policies that block consumer app installs (`CloudContent`) only act on Enterprise and Education; on Home and Pro the per-user values do the work.

### No longer changed

Older versions (up to v1.1.0) also changed the settings below. This version leaves them alone, and Restore can still undo them. **If you used an older version**, run `scripts\Restore.ps1 -Retired` (**[R]** in the menu): it undoes only these and leaves the rest, which older versions applied without asking (most of Extended). To get today's Default set: full Restore, reboot, then apply again.

| Setting | Why it was dropped |
|---|---|
| Edge and WebView2 updaters off | WebView2 is inside many apps and gets its security fixes this way. Microsoft: [don't disable](https://learn.microsoft.com/en-us/windows/iot/iot-enterprise/optimize/services) |
| Compatibility Appraiser tasks, InventorySvc off | Windows uses them to decide whether it can offer you the next version, and FACEIT needs a supported one |
| File History, Windows Backup, parental controls off | Your backups and family settings are not ours to stop |
| Defender tray icon hidden | It is the quickest way to see that protection is off |
| "No restart while signed in" policy | [Does not apply to Windows 11](https://learn.microsoft.com/windows/deployment/update/waas-restart). Replaced by active hours |
| Large Send Offload off, Flow Control off | Microsoft's low-latency advice is to [leave send offload on](https://learn.microsoft.com/en-us/windows-server/networking/technologies/network-subsystem/net-sub-performance-tuning-nics). Without flow control a full queue drops packets |
| `StartupDelayInMSec`, `VisualFXSetting`, Cortana, Chat, Copilot policies, mixed reality services, tasks without a trigger | No effect on current Windows, or gone from it |

### Built for every gaming PC, not one

Service groups switch off only when the PC does not need them. **Audit** shows what was detected.

| Group | Kept when |
|---|---|
| Printing | a real printer is installed (PDF/XPS printers do not count) |
| Bluetooth | the PC has a Bluetooth radio, so a headset you buy later works too |
| Wi-Fi / WWAN | the PC has a wireless adapter that is not disabled, **or** it is a laptop |
| Sensors | the PC is a laptop (auto-brightness, rotation) |
| Pen service | a touch screen or pen exists |
| Xbox accessory service | an Xbox controller or wireless adapter is plugged in |
| Game Bar, its recording service and policies | the CPU is a dual-CCD X3D (below) |
| SysMain (Extended) | Windows is on a hard disk (prefetch helps HDDs) |
| Smart card (Extended) | a smart card reader or security key is plugged in |
| Netlogon, NetBIOS | the PC is joined to a work/school domain |

If a check cannot run, the group is kept.

**Ryzen 9 X3D with two dies** (7900X3D, 7950X3D, 9900X3D, 9950X3D and the HX3D laptop chips): only one die has the V-Cache, and Windows has to put the game there. AMD's guide for the 7000 series asks for the chipset driver, Game Mode and an up-to-date [Xbox Game Bar app](https://www.tomshardware.com/news/amd-ryzen-7000x3d-install-guide); [XDA](https://www.xda-developers.com/your-high-performance-power-plan-might-be-hurting-your-cpus-gaming-performance/) adds the Balanced power plan. The newer chips are treated the same way. On these CPUs CS-FPS-OS refuses to remove Game Bar, even with `-Extended`, and **Audit** checks all four.

Detection works whatever the Windows language. Adapter settings use driver registry keywords, not translated names.
Name matching is culture-invariant: Turkish `I/ı`, for example, cannot break it.
To force a group on: `scripts\Services.ps1 -KeepWifi -KeepBluetooth -KeepPrinter`.

## 🌐 Network adapter tuning

Applied to every physical adapter, wired or wireless, from any vendor (Intel, Realtek, Killer, Marvell, ASIX and others).
A setting is changed only if the driver has it **and** accepts the value.

| Setting | Value | Set | Why |
|---|---|---|---|
| Energy-Efficient Ethernet, Green Ethernet, Advanced EEE, GigaLite, Power Saving Mode, Auto Disable Gigabit, ULP, SIPS, Reduce Speed On Power Down | off | Default | Reliability: Intel suggests switching EEE off as a [mitigation for I225-V speed drops](https://www.intel.com/content/www/us/en/support/articles/000093989/ethernet-products.html). No in-game latency gain has been measured |
| Selective Suspend (USB adapters) | off | Default | A suspended USB NIC needs time to wake |
| Allow the computer to turn off this device | off | Default | Same, at the Windows level |
| Receive Side Scaling | on | Default | Windows default; switched back on if something turned it off |
| Link-Layer Topology Discovery, LLDP, File and Printer Sharing bindings | off | Default | Quieter and safer LAN. Other PCs cannot open files or printers shared from this one, and it disappears from network maps |
| NetBIOS over TCP/IP | off | Default | Legacy broadcasts (kept on domain PCs) |
| Interrupt Moderation | off | Extended | Each packet raises an interrupt at once. The gain is microseconds; the price is [more CPU time](https://learn.microsoft.com/en-us/windows-server/networking/technologies/network-subsystem/net-sub-performance-tuning-nics) while something downloads |
| QoS policy: `cs2.exe` → DSCP 46 | on | Extended | Helps only if **your own** router prioritises it; your provider is free to ignore or erase the mark. On Wi-Fi the default mapping is the [Video queue, not Voice](https://www.rfc-editor.org/rfc/rfc8325.html). It also makes every other QoS policy on the PC apply on every network. Whether Windows 11 really marks the packets on a PC without a domain is unverified |

Not changed: TCP auto-tuning, Nagle/`TcpNoDelay`, send offload, flow control and receive buffers. CS2 traffic is UDP (Steam Datagram Relay), so the classic TCP tweaks do nothing for it.

**None of this fixes lag while someone downloads or streams.** That queue is in your router: test it with any "bufferbloat" test, and fix it with SQM (fq_codel or CAKE) on the router, or a cable instead of Wi-Fi.

## 🎯 What it tunes for CS2

- `cs2.exe` is found in every Steam library. It gets the **high-performance GPU**, which matters only on a PC with two GPUs. Your other graphics settings for the game stay.
- Extended also switches **fullscreen optimizations off** for it. No measurement shows a gain in CS2. Your other compatibility flags stay.
- Defender stays on with no exclusions. `-DefenderExclusion` adds one for the CS2 folder: see [Security](#-security).
- **Game Mode on**, Game Bar recording off. The Game Bar app itself stays by default.
- Mouse acceleration off on the desktop (CS2 itself uses raw input).
- Pressing Shift five times no longer opens the Sticky Keys window over the game. If you use Sticky, Filter or Toggle Keys, or changed its options, that one is not touched.
- Windows Update keeps downloading and installing (FACEIT blocks unpatched PCs), but pushes no drivers: update GPU, chipset and Wi-Fi drivers yourself. Active hours are set to 08:00-02:00, so Windows does not restart by itself in that time. If you chose active hours yourself, they stay. Settings may show "managed by your organization".
- Delivery Optimization P2P is off.
- **The power plan is not touched.** Keep yours, or the one your vendor ships.

## 🖥️ GPU

GPUs are recognised by PCI vendor ID (NVIDIA, AMD, Intel), including laptops with two GPUs.
By default this step **only reports** the GPU, its driver and the state below. Apply ALL changes no GPU setting.

| Setting | What CS-FPS-OS does | Why |
|---|---|---|
| Hardware-accelerated GPU scheduling (HAGS) | Opt-in: menu **[G]** or `-Hags`. Set only if the GPU and driver report support. Needs a reboot. Restore undoes it. | Microsoft says users "should not notice any significant changes". Try it and measure on your PC. |
| Multiplane overlay (MPO) | Reported if someone turned it off, never changed | Turning it off is a workaround for flicker, not an FPS setting |

Not changed: GPU drivers, driver control panel settings, driver timeouts (TDR), and "Optimizations for windowed games". The last one is for DirectX 10/11 games in a window; you can set it in Windows Settings.

## 🛡️ What it never touches

FACEIT AC checks most of these, and Windows needs the rest. `tests/Static.Tests.ps1` stops the code from ever changing them.

| Kept | Why |
|---|---|
| **TPM 2.0, Secure Boot** | Mandatory for every FACEIT player since Nov 2025 |
| **VBS, hypervisor, IOMMU** | FACEIT requires VBS and IOMMU [in waves](https://support.faceit.com/hc/en-us/articles/23117181142556), starting with high Elo |
| **Memory Integrity (HVCI)** | FACEIT may ask for it, and it keeps vulnerable drivers out of the kernel. Leave it on |
| **bcdedit**: no `testsigning`, `nointegritychecks`, `debug`, `nx AlwaysOff`, `hypervisorlaunchtype off` | Each one causes *"Your Windows kernel has been modified"* or a test-signing block |
| **Edge and WebView2 updates** | Security fixes for a browser engine that many apps embed |
| **Windows Update stack** (wuauserv, UsoSvc, WaaSMedic, BITS, CryptSvc, TrustedInstaller) | FACEIT blocks unpatched systems: *"missing important Windows security updates"* |
| **FACEIT service + driver, Steam Client Service** | Without them: *"The service cannot be started"*, VAC errors |
| **W32Time, CryptSvc, root certificates** | A wrong clock breaks signature checks and TPM attestation |
| **Defender, Windows Security UI** | It is the switch for Memory Integrity. Ripping Defender out breaks servicing. |
| **RasMan, SstpSvc, TapiSrv, RasAuto** | PPPoE internet (DSL/fibre in many countries) needs them |
| **UnistoreSvc, UserDataSvc** | Taskbar calendar, Start and Settings |
| **Mitigations, vulnerable driver blocklist** | Kernel-integrity checks |
| **Audio, network, firewall, WMI, TextInput, camsvc, CaptureService** | Sound, internet, login screen, Discord mic and screen share |
| **Power plan** | Left as it is |

## 🚫 Myths it skips on purpose

| Tweak | Reality |
|---|---|
| `SystemResponsiveness = 0` | Values under 10 are clamped to 20. [Microsoft documents this](https://learn.microsoft.com/windows/win32/procthread/multimedia-class-scheduler-service). Even 10 has no measured effect on CS2, so it is in Extended |
| `bcdedit useplatformclock true` (HPET) | Slows down every time query. FACEIT has [an article on undoing it](https://support.faceit.com/hc/en-us/articles/14605964372124). **Audit** warns if it is set |
| `disabledynamictick` / `tscsyncpolicy` | Debugging options, no measured gain |
| Timer resolution tools ("0.5 ms") | Since Windows 10 2004 a program's request [counts only for itself](https://learn.microsoft.com/en-us/windows/win32/api/timeapi/nf-timeapi-timebeginperiod), and CS2's own files contain that call |
| `NetworkThrottlingIndex = 0xFFFFFFFF` | The limit is about 10,000 packets per second, and only while media plays. CS2 stays far below |
| `TcpAckFrequency` / `TCPNoDelay` (Nagle) | CS2 uses UDP, so it is unaffected |
| TCP auto-tuning disabled | Slower downloads, no game benefit |
| `Win32PrioritySeparation = 0x26` | Same behaviour as the client default (2) |
| "GPU Priority = 8" in MMCSS | Documented as *not used* |
| HAGS as a big FPS boost | Microsoft expects no noticeable change, so it is opt-in here |
| `MouseDataQueueSize` / `KeyboardDataQueueSize` | Buffer lengths, not delays. Smaller ones can only lose input |
| MPO off (`OverlayTestMode`) | An undocumented switch for flicker bugs. It can make borderless mode slower |
| MSI mode tools, forced Resizable BAR | No measured gain in CS2 |
| Memory compression or page file off | More disk writes, and crashes when memory runs out |
| Process Lasso, CPU affinity | CS2 places its own threads. A CS2 developer [asked players not to use it](https://cybersport.metaratings.ru/news/razrabotchik-cs2-prosit-igrokov-ne-ispolzovat-programmu-process-lasso-386276/) |
| Disabling VBS/HVCI "for FPS" | About 2-3 % average FPS in the two CS2 tests from 2026 we found, less security, and FACEIT can stop letting you play |

## ↩️ Undo

Menu → **[9] Restore**. It undoes every run, newest first, and puts back each:

- service start type
- registry value
- scheduled task
- startup entry
- network adapter setting, binding and QoS policy
- Defender exclusion (if you added one)
- the Recall feature (if it was on)
- everything older versions changed, even if this version no longer does. One exception: the very first version switched hibernation off, and Restore only tells you so. Switch it on with `powercfg -h on`

Each run writes `C:\ProgramData\CS-FPS-OS\backup-<time>.json` **before** it changes anything, and creates a System Restore point (one per hour is enough, so a second step in the same hour makes none). For that moment only, a Windows limit of one restore point a day is lifted and put back.
Finished backups move to `C:\ProgramData\CS-FPS-OS\restored\`. If something cannot be restored, for example because a USB network adapter is unplugged, that entry stays in its backup and Restore tells you. Run it again later.
Restore checks every backup before using it: see [Security](#-security).

**Removed apps are not restored.** Reinstall the ones you want from Microsoft Store (Xbox Game Bar: `9NZKPSTSNW4P`).

## 📏 Before and after

`Audit` shows what is there now. A **snapshot** measures the background load for a minute, so you can compare:

```powershell
.\scripts\Audit.ps1 -Save before      # reboot, wait 5 minutes, close everything first
# apply, reboot, wait 5 minutes
.\scripts\Audit.ps1 -Save after
.\scripts\Audit.ps1 -Compare before,after
```

It shows processes, running services, RAM, CPU load, context switches, interrupts, DPC time and boot time, using only what Windows has built in. **It is background load, not FPS.** One boot on each side shows those two boots and proves nothing; from three boots on each side it also prints a 95 % range. Files: `%LOCALAPPDATA%\CS-FPS-OS\snapshots`.

## ⚙️ Scripts

| Script | Does |
|---|---|
| `CS-FPS-OS.ps1` | Menu (self-elevates) |
| `scripts\Audit.ps1 [-Html] [-Json] [-OutputFolder <folder>]` | Read-only report |
| `scripts\Audit.ps1 -Compare <before.json> [-With <after.json>]` | Compare two reports |
| `scripts\Audit.ps1 -Save <name>`, `-Compare <a>,<b>` | Measure the background load, compare two measurements |
| `scripts\All.ps1 [-Extended] [-KeepWifi] [-KeepBluetooth] [-KeepPrinter] [-KeepOneDrive] [-KeepStartup <names>] [-DefenderExclusion] [-Hags] [-SkipApps] [-Preview]` | Every step |
| `scripts\Services.ps1 [-Extended] [-KeepWifi] [-KeepBluetooth] [-KeepPrinter]` | Services |
| `scripts\Tweaks.ps1 [-Extended] [-KeepOneDrive]` | Registry tweaks |
| `scripts\Tasks.ps1 [-Extended] [-KeepOneDrive] [-KeepStartup <names>]` | Scheduled tasks + startup apps |
| `scripts\Network.ps1 [-Extended]` | Network adapters |
| `scripts\CS2.ps1 [-Extended] [-DefenderExclusion]` | cs2.exe; optional Defender exclusion |
| `scripts\GPU.ps1 [-Hags]` | GPU report; optional GPU scheduling |
| `scripts\Apps.ps1 [-Extended] [-KeepOneDrive]` | App removal |
| `scripts\Restore.ps1 [-Retired] [-BackupFile <path>]` | Undo |

Run any of them from an elevated `powershell -ExecutionPolicy Bypass -File ...`. Every step script also accepts `-Preview`, which works without admin rights. Exit code 1 means that a change failed; the `[!]` lines say which.
All the lists live in [`src/profile.psd1`](src/profile.psd1). Edit them to make it yours, but move entries to `Retired` instead of deleting them: Restore undoes only what is on a list.
Run the safety tests with `Invoke-Pester .\tests`. CI runs them on every push, together with PSScriptAnalyzer and a full preview run. It also applies the default and the Extended set on a throwaway Windows machine (without app removal and adapter settings), restores them, undoes a backup made the way v1.1.0 made it, and fails if anything differs.

Each run also writes a log next to its backup: `C:\ProgramData\CS-FPS-OS\log-<time>.txt`.

## 🔒 Security

CS-FPS-OS runs as administrator, so it is built to be safe to run and safe to undo. The full threat model is in [SECURITY.md](SECURITY.md).

- **Hardened backups.** `C:\ProgramData\CS-FPS-OS` is locked to Administrators and SYSTEM. Restore checks each backup's owner. It applies only entries that CS-FPS-OS itself could have written. A planted backup cannot be used to change other settings.
- **No antivirus blind spots by default.** Defender stays on with no exclusions. `-DefenderExclusion` excludes the CS2 folder. Steam libraries are user-writable, so that folder would be a place malware could hide from Defender. The gain is only faster loading.
- **Patches keep flowing.** Windows Update, Edge and WebView2 keep updating. Windows Update is not paused; it only avoids a restart during active hours.
- **Extended has a price.** svchost grouping puts services back into shared processes, which weakens the isolation between them. Crash reports and diagnostics are off.
- **Kernel integrity untouched.** There is no `bcdedit`, no VBS/HVCI/Secure Boot/TPM change and no mitigation change. Tests and CI enforce it.
- **Right account.** If the elevated account is not the signed-in gamer, you get a warning before per-user settings go to the wrong profile.

## ⚠️ Read before you run

- **This PC becomes a CS2 machine.** With the default set you lose:
  - Remote Desktop to this PC, and remote management
  - file and printer sharing from this PC
  - mobile hotspot, and casting/discovery over UPnP
  - location and "find my device"
  - Xbox network sign-in (Game Pass, Minecraft and others need it)
  - Widgets, Copilot, Teams and the other removed apps
  - startup of apps that are not on the keep list
- With `-Extended` you also lose what the [table above](#-default-and-extended) lists.
- **Not supported:** Windows Insider builds (FACEIT does not support them).
- **Windows version:** FACEIT still accepts Windows 10, but [only 22H2 with Extended Security Updates, and only until October 2027](https://support.faceit.com/hc/en-us/articles/23117181142556). Windows 11 **24H2 Home and Pro** [no longer get updates](https://learn.microsoft.com/windows/release-health/windows11-release-information): install 25H2 or 26H2. **Audit** checks this.
- **Work or school PCs:** domain logon is detected and kept, but ask your IT department first.
- **Keep installing the monthly Windows update**: FACEIT checks it.
- **Forbidden drivers are still forbidden.** Old MSI Afterburner (RTCore64), WinRing0-based RGB and fan tools, and Interception trigger FACEIT's *Forbidden driver* error. FACEIT says that the [latest MSI Afterburner is fine](https://support.faceit.com/hc/en-us/articles/360014237259). CS-FPS-OS does not install or remove drivers.
- Use at your own risk. Make sure the restore point exists before you rely on it.

## Sources

- FACEIT: [Windows requirements](https://support.faceit.com/hc/en-us/articles/23117181142556), [security requirements](https://support.faceit.com/hc/en-us/articles/12452232454940-Enabling-Security-Requirements), [missing updates](https://support.faceit.com/hc/en-us/articles/360014237719), [kernel modified](https://support.faceit.com/hc/en-us/articles/360014174880), [forbidden drivers](https://support.faceit.com/hc/en-us/articles/360014237259), [service cannot be started](https://support.faceit.com/hc/en-us/articles/360014177880)
- Microsoft: [Windows 11 releases](https://learn.microsoft.com/windows/release-health/windows11-release-information), [supported Windows versions](https://learn.microsoft.com/windows/release-health/supported-versions-windows-client), [Home/Pro lifecycle](https://learn.microsoft.com/lifecycle/products/windows-11-home-and-pro), [Enterprise lifecycle](https://learn.microsoft.com/lifecycle/products/windows-11-enterprise-and-education), [display modes](https://learn.microsoft.com/windows/win32/api/winuser/nf-winuser-enumdisplaysettingsw), [svchost grouping](https://learn.microsoft.com/windows/application-management/svchost-service-refactoring), [per-user services](https://learn.microsoft.com/windows/application-management/per-user-services-in-windows), [service guidance](https://learn.microsoft.com/windows/iot/iot-enterprise/optimize/services), [MMCSS](https://learn.microsoft.com/windows/win32/procthread/multimedia-class-scheduler-service), [GPU scheduling](https://devblogs.microsoft.com/directx/hardware-accelerated-gpu-scheduling/), [GPU scheduling support flags](https://learn.microsoft.com/windows-hardware/drivers/ddi/d3dkmdt/ns-d3dkmdt-d3dkmt_wddm_2_7_caps), [windowed game optimizations](https://support.microsoft.com/topic/3f006843-2c7e-4ed0-9a5e-f9389e535952)
- Community research: [valleyofdoom/PC-Tuning](https://github.com/valleyofdoom/PC-Tuning), [ChrisTitusTech/winutil](https://github.com/ChrisTitusTech/winutil), [ntdevlabs/tiny11builder](https://github.com/ntdevlabs/tiny11builder), [Raphire/Win11Debloat](https://github.com/Raphire/Win11Debloat)

<sub>Not affiliated with Valve or FACEIT. Counter-Strike is a trademark of Valve Corporation. The icon comes from Simple Icons.</sub>
