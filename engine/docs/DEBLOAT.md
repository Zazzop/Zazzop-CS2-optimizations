# Debloat

What the profiles switch off or remove, what stays, and what was looked at and left out. The data is in `modules\Services`,
`ScheduledTasks`, `Startup`, `Privacy` and `WindowsDebloat`; every entry of Aggressive and Extreme has a comment there that says
what you lose. This page makes no promise about FPS: most of these services are idle. What you get is fewer background programs,
fewer interruptions and less software that talks to the internet.

## Look before you apply

```
scripts\Services.ps1                      services by category, with the reason
scripts\Services.ps1 -Show Tasks          scheduled tasks
scripts\Services.ps1 -Show Apps           Store and built-in apps
scripts\Services.ps1 -Show Features       optional Windows features
scripts\Services.ps1 -Category Unknown    one or more categories
scripts\Services.ps1 -Json                for scripts
```

The report reads only. It shows for every service what Safe, Aggressive and Extreme would do on this PC, and which services need it.

## The three tiers

Each tier includes the one before it.

| | Safe | Aggressive | Extreme |
|---|---|---|---|
| Services | telemetry, remote access, sharing, retail demo, maps, phone, wallet, company features; printing, Bluetooth, Wi-Fi and others only when the hardware is missing | search index, crash reports, SysMain on SSDs, connected devices, location, AutoPlay, clipboard history, Windows Backup, telemetry services of Intel, HP and Dell | network and audio troubleshooters, live connection of Store apps, fewer svchost processes |
| Tasks | telemetry, feedback, maps, work folders | crash report queue, cloud backup, index upkeep, OneDrive | - |
| Privacy | advertising ID, suggestions, tips, Copilot pin, Click to Do | Recall removed with its snapshots, AI access of apps, settings sync, Resume, push messages of Store apps, cloud search | - |
| Shell | web results, search highlights, Game Bar recording, transparency and animations | background apps, OneDrive sync, Explorer prelaunch | - |
| Startup | everything off except game, voice, driver, peripheral, security, sync, backup, accessibility and browser-update software | as Safe | as Safe |
| Apps | news, weather, Widgets, Office hub, Teams, Feedback Hub, Xbox app without games | mail, notes, clock, camera, media player, Phone Link, Game Bar, streaming apps, offers of PC makers | Photos, Paint |

Which steps a profile runs is in `profiles\<Name>\profile.psd1`. Removed apps come back only from the Microsoft Store; everything
else is undone by Restore. Deleted Recall snapshots do not come back.

## Service categories

| Category | Meaning | What happens |
|---|---|---|
| Essential | Windows needs it to start, install, store, repair, play sound or use the network | never touched |
| SecurityCritical | Defender, firewall, Windows Update, sign-in, encryption, browser updates | never touched |
| Gaming | FACEIT, Steam, other anti-cheat, game input | never touched |
| HardwareDependent | belongs to a device | off only when its device is not in this PC; the others are never touched |
| Unnecessary | not needed to play | off from Safe on |
| Optional | useful to some people | off from Aggressive on when a list names it, otherwise left because it is idle anyway |
| Experimental | Microsoft advises against switching it off | off in Extreme |
| Unknown | other software, drivers, or a service newer than this list | never touched, only listed |

Per-user services (`CDPUserSvc_1a2b3`) count as their template (`CDPUserSvc`).

## What keeps a listed service on

In this order; the reason is shown in the preview and in the report.

1. Its hardware is there, or you gave `-KeepPrinter`, `-KeepBluetooth` or `-KeepWifi`. If a check cannot run, it stays.
2. You named it with `-KeepService`.
3. It is in use: the PC shares a folder, Remote Desktop is on, a company or school manages the PC (domain, Intune), the PC has less than 16 GB RAM
   (SysMain), port forwarding is set up (IP Helper), or Xbox app games are installed (Safe only). A shared folder also keeps
   the sharing protocol of the network adapters.
4. A service that stays enabled depends on it, also when that service belongs to other software. Two dependencies that Windows
   does not declare are listed by hand: the Host Network Service (WSL 2, Docker, Windows Sandbox) needs Internet Connection
   Sharing, and the automatic time zone needs the location service.

## What keeps a listed app

Frameworks, apps that Windows marks as not removable or signs as part of the system, apps on the protected list
(`modules\FACEIT\FACEIT.psd1`), and apps that a remaining app depends on. The Microsoft Store, its purchase app, App Installer,
Gaming Services, codecs, Notepad, Calculator, Snipping Tool, Terminal and all control panels of GPU, audio and touchpad are in no list.

From PC makers only advertising, registration, trial and file-sharing apps are listed, by exact name. Programs that control
fans, power, battery, keys, lights or updates stay: OMEN Command Center, HP Power Manager, Lenovo Vantage, MyASUS, Armoury Crate,
MSI Center, Acer Care Center, Dell SupportAssist and the like. Trial antivirus stays too: removing it is a security decision that is yours.

## Windows features and capabilities

Report only. None of them runs in the background, so removing one frees disk space at most, and adding it again needs a download
from Windows Update, which Restore could not promise. The report marks the outdated ones that are a risk, such as SMB 1. Listing
capabilities needs administrator rights.

## Against Microsoft's advice

Microsoft publishes [service guidance for Windows IoT Enterprise](https://learn.microsoft.com/windows/iot/iot-enterprise/optimize/services).
These services are marked "Don't disable" there and are switched off here all the same:

| Service | Tier | Why here |
|---|---|---|
| RemoteRegistry, WinRM, TermService, SessionEnv, UmRdpService | Safe | remote management, for companies; Remote Desktop stays when it is switched on |
| WerSvc | Aggressive | you lose crash reports |
| SysMain | Aggressive | only on an SSD with 16 GB RAM or more; the first start of programs can be slower |
| DPS, WdiSystemHost | Extreme | you lose the troubleshooters and the app history |

## Looked at and left out

| What | Why not |
|---|---|
| Windows Update, Delivery Optimization (`DoSvc`), update tasks, OneSettings | needed for security updates and their safeguards |
| `InventorySvc`, Compatibility Appraiser and Device Information tasks | they decide whether a feature update suits the PC; the effect of switching them off is not documented |
| Edge and Chrome update services | security updates of the browser |
| Smart card, scanner, wired sign-in (802.1X) and Xbox controller services, `IpxlatCfgSvc` | they start only when something uses them, and off they break a device you connect later. Version 1.0 switched them off; Restore still knows them |
| Windows Time, cryptographic services, BitLocker, TPM, virtualization | security, and FACEIT needs them |
| `DusmSvc`, `diagsvc`, `QWAVE`, `RmSvc`, `DeviceAssociationService` | idle or needed by network settings, voice calls and pairing |
| `WpcMonSvc`, Family Safety tasks | parental control is another person's safeguard |
| RegIdleBackup, MemoryDiagnostic, DiskDiagnosticResolver, System Restore tasks | recovery, and the warning about a failing disk |
| WinSAT, defrag (TRIM) | maintenance; SSDs need TRIM, and WinSAT was already off on the 26H2 PC that was looked at |
| `SilentInstalledAppsEnabled`, `OemPreInstalledAppsEnabled`, `VisualFXSetting`, `AITEnable` | the names are no longer in the files of Windows 26H2 that were searched |
| `SubscribedContent-338388Enabled` | a setting of the Windows 10 Start menu |
| `TurnOffWindowsCopilot` | [deprecated](https://learn.microsoft.com/windows/client-management/mdm/policy-csp-windowsai), and without effect on today's Copilot app, which is removed instead |
| `TaskbarDa`, `ShowCopilotButton`, `TaskbarMn` | protected by Windows or without a button to hide |
| Widgets policy (`AllowNewsAndInterests`) | Windows 11 refuses the change from PowerShell (UCPD driver). The Apps step removes Widgets instead |
| Paint and Notepad AI policies | nothing runs until you click it |
| `StartupDelayInMSec` | undocumented |
| Switching all notifications off | Windows has Do Not Disturb for full-screen games |
| Removing the Store or Edge | the Store repairs and updates apps and codecs; other programs open web content through Edge |
| Services of other software | the tool cannot know what you need. Listed as Unknown |

## Sources

- Services: https://learn.microsoft.com/windows/iot/iot-enterprise/optimize/services
- Per-user services: https://learn.microsoft.com/windows/application-management/per-user-services-in-windows
- WSL and Internet Connection Sharing: https://learn.microsoft.com/windows/wsl/troubleshooting
- Suggestions and tips: https://learn.microsoft.com/windows/client-management/mdm/policy-csp-experience
- Recall and AI: https://learn.microsoft.com/windows/client-management/mdm/policy-csp-windowsai
- Start and taskbar values: https://learn.microsoft.com/windows/apps/develop/settings/settings-windows-11
- Explorer: https://learn.microsoft.com/windows/client-management/mdm/policy-csp-fileexplorer
- Names of apps from PC makers: https://github.com/Raphire/Win11Debloat (a public list, not checked on each PC)

Every policy was also checked against the policy templates of Windows 11 26H2, with the value used here. The list of tasks and
services was read from the same version; on 24H2 and 25H2 entries that do not exist are skipped.
