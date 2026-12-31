# Settings that both the Windows engine and the Go commands can change

Made by a test, do not edit: `go test ./internal/app -run TestEngineOverlap -update-overlap`.

`windows profile apply` runs the PowerShell engine with a whole profile. The other commands (`windows tweaks`, `windows debloat`, `system services`, `system tasks`, ...)
change one thing at a time. Both can meet the same registry value, service, task or app. The test fails when the two sides want
different values and no reason is written down.

## Undo order

- Both sides save the value they find before they change it, each in its own store. `cs2opt rollback` merges the two lists by time and
  undoes the newest session first, so a value that both changed ends at the one from before the first change.
- If only an older session is picked, the plan warns that a newer session changed the same value, also when the two come from
  different sides.
- When `--all` cannot undo a run of the engine, it stops there. An older session undone over a newer one would come back later.
- After an older run of the engine was undone alone, the engine takes the same settings out of its newer backups.
- Setting a value that is already right is no change on both sides: it is not saved, and undoing does not touch it.

## Values a command leaves to you

These commands write what you ask for, so there is no fixed value to compare. The same undo rules hold.

| Setting | Go command | Engine |
|---|---|---|
| Hardware-accelerated GPU scheduling (HwSchMode) | `gpu hags --enable` or `--disable` | on, only with `--hags` |
| Game Mode (AutoGameModeEnabled) | `gpu gamemode` | on, safe |
| Startup apps (StartupApproved) | one entry by name | all that are not on the keep list |
| Power plan | `power set` | per profile; a laptop keeps its plan unless `--power-plan-on-laptop` is given |
| Update sharing (DODownloadMode) | `windows update` | off, safe |
| Network adapter: Energy Efficient Ethernet, selective suspend, interrupt moderation | `network nic tune`, value 0 for all | the same value 0; interrupt moderation only in aggressive |
| Graphics card for cs2.exe (UserGpuPreferences) | `gpu hwaccel` | the fast one, safe |
| DNS servers | `network dns set` | only with `--dns` |

## Registry values

Safe, performance and aggressive are the profiles of `windows profile apply`; each one includes the ones before it.

| Name | Go command | Engine | Difference |
|---|---|---|---|
| `HKCU\Control Panel\Accessibility\Keyboard Response\Flags` | "122", tweak `filter-keys-hotkey-off` (safe) | 122 (SZ), safe |  |
| `HKCU\Control Panel\Accessibility\StickyKeys\Flags` | "506", tweak `sticky-keys-hotkey-off` (safe) | 506 (SZ), safe |  |
| `HKCU\Control Panel\Accessibility\ToggleKeys\Flags` | "58", tweak `toggle-keys-hotkey-off` (safe) | 58 (SZ), safe |  |
| `HKCU\Control Panel\Mouse\MouseSpeed` | "0", tweak `mouse-acceleration-off` (safe) | 0 (SZ), safe |  |
| `HKCU\Control Panel\Mouse\MouseThreshold1` | "0", tweak `mouse-acceleration-off` (safe) | 0 (SZ), safe |  |
| `HKCU\Control Panel\Mouse\MouseThreshold2` | "0", tweak `mouse-acceleration-off` (safe) | 0 (SZ), safe |  |
| `HKCU\Software\Microsoft\GameBar\AutoGameModeEnabled` | 1 (DWORD), tweak `game-mode-on` (safe) | 1 (DWORD), safe |  |
| `HKCU\Software\Microsoft\GameBar\UseNexusForGameBarEnabled` | 0 (DWORD), tweak `gamebar-controller-button-off` (safe) | 0 (DWORD), safe |  |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager\SubscribedContent-338389Enabled` | 0 (DWORD), tweak `suggested-content-autoinstall-off` (safe) | 0 (DWORD), safe |  |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager\SubscribedContent-353694Enabled` | 0 (DWORD), tweak `suggested-content-autoinstall-off` (safe) | 0 (DWORD), safe |  |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager\SubscribedContent-353696Enabled` | 0 (DWORD), tweak `suggested-content-autoinstall-off` (safe) | 0 (DWORD), safe |  |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager\SystemPaneSuggestionsEnabled` | 0 (DWORD), tweak `suggested-content-autoinstall-off` (safe) | 0 (DWORD), safe |  |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\GameDVR\AppCaptureEnabled` | 0 (DWORD), tweak `game-dvr-background-recording-off` (safe) | 0 (DWORD), safe |  |
| `HKCU\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize\EnableTransparency` | 0 (DWORD), tweak `transparency-effects-off` (advanced) | 0 (DWORD), safe |  |
| `HKCU\Software\Policies\Microsoft\Windows\Explorer\DisableSearchBoxSuggestions` | 1 (DWORD), tweak `start-web-search-off` (moderate) | 1 (DWORD), safe |  |
| `HKCU\System\GameConfigStore\GameDVR_Enabled` | 0 (DWORD), tweak `game-dvr-background-recording-off` (safe) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\NetworkThrottlingIndex` | 10 (DWORD), `windows tweaks defaults` | 10 (DWORD), on request |  |
| `HKLM\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile\SystemResponsiveness` | 20 (DWORD), `windows tweaks defaults` | 20 (DWORD), on request |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Dsh\AllowNewsAndInterests` | 0 (DWORD), tweak `widgets-news-off` (safe) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Edge\BackgroundModeEnabled` | 0 (DWORD), tweak `edge-background-mode-off` (safe) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Edge\StartupBoostEnabled` | 0 (DWORD), tweak `edge-startup-boost-off` (safe) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\AdvertisingInfo\DisabledByGroupPolicy` | 1 (DWORD), tweak `advertising-id-off` (safe) | 1 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\AppPrivacy\LetAppsRunInBackground` | 2 (DWORD), tweak `background-store-apps-deny` (moderate) | 2 (DWORD), performance |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\DataCollection\AllowTelemetry` | 1 (DWORD), tweak `telemetry-required-only` (moderate) | 1 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\DataCollection\DoNotShowFeedbackNotifications` | 1 (DWORD), tweak `feedback-notifications-off` (safe) | 1 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization\DODownloadMode` | 0 (DWORD), tweak `delivery-optimization-no-peering` (moderate) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\GameDVR\AllowGameDVR` | 0 (DWORD), tweak `game-dvr-policy-off` (moderate) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\System\PublishUserActivities` | 0 (DWORD), tweak `activity-history-off` (safe) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\System\UploadUserActivities` | 0 (DWORD), tweak `activity-history-off` (safe) | 0 (DWORD), safe |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\Windows Error Reporting\Disabled` | 1 (DWORD), tweak `windows-error-reporting-off` (advanced) | 1 (DWORD), performance |  |
| `HKLM\SOFTWARE\Policies\Microsoft\Windows\WindowsAI\DisableAIDataAnalysis` | 1 (DWORD), tweak `recall-snapshots-off` (safe) | 1 (DWORD), performance |  |
| `HKLM\SYSTEM\CurrentControlSet\Control\Power\PowerThrottling\PowerThrottlingOff` | not set, `windows tweaks defaults` | 0 (DWORD), on request |  |
| `HKLM\SYSTEM\CurrentControlSet\Control\PriorityControl\Win32PrioritySeparation` | 2 (DWORD), `windows tweaks defaults` | 2 (DWORD), on request |  |
| `HKLM\SYSTEM\CurrentControlSet\Control\Session Manager\kernel\GlobalTimerResolutionRequests` | not set, `windows tweaks defaults` | 0 (DWORD), on request |  |

## Services

| Name | Go command | Engine | Difference |
|---|---|---|---|
| `BcastDVRUserService` | refused (gaming/anti-cheat) | disabled, safe, group Game Bar recording | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `BluetoothUserService` | refused (audio/Bluetooth) | disabled, safe, group Bluetooth | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `BTAGService` | refused (audio/Bluetooth) | disabled, safe, group Bluetooth | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `BthAvctpSvc` | refused (audio/Bluetooth) | disabled, safe, group Bluetooth | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `bthserv` | refused (audio/Bluetooth) | disabled, safe, group Bluetooth | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `DiagTrack` | disabled (moderate) | disabled, safe |  |
| `dmwappushservice` | disabled (moderate) | disabled, safe |  |
| `dot3svc` | refused (networking) | disabled, safe, group Wi-Fi / WWAN | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `Fax` | disabled (moderate) | disabled, safe, group Printing and scanning |  |
| `iphlpsvc` | refused (networking) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `LanmanServer` | refused (networking) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `lmhosts` | refused (networking) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `MapsBroker` | disabled (safe) | disabled, safe |  |
| `MessagingService` | disabled (advanced) | disabled, safe |  |
| `NcbService` | refused (networking) | disabled, aggressive | Only in the aggressive profile, with its cost: Store apps get no live connection. The Go command refuses all network services. |
| `PimIndexMaintenanceSvc` | disabled (advanced) | disabled, safe |  |
| `RetailDemo` | disabled (safe) | disabled, safe |  |
| `SharedAccess` | refused (networking) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `Spooler` | disabled (advanced) | disabled, safe, group Printing and scanning |  |
| `SysMain` | manual (advanced) | disabled, performance, group SysMain (HDD) | As WSearch. The engine also keeps it with a hard disk, less than 16 GB RAM or an unknown disk. |
| `TrkWks` | disabled (advanced) | disabled, safe |  |
| `WlanSvc` | refused (networking) | disabled, safe, group Wi-Fi / WWAN | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `WSearch` | manual (advanced) | disabled, performance | The Go command proposes manual: Windows can still start the index. The aggressive engine profiles trade search for fewer processes and say so. |
| `XblAuthManager` | refused (gaming/anti-cheat) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `XblGameSave` | refused (gaming/anti-cheat) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `XboxGipSvc` | refused (gaming/anti-cheat) | disabled, safe, group Xbox controller | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |
| `XboxNetApiSvc` | refused (gaming/anti-cheat) | disabled, safe | The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games). |

## Scheduled tasks

The Go list may be more careful than the engine (a wider profile), not less.

| Name | Go command | Engine | Difference |
|---|---|---|---|
| `\Microsoft\Windows\Application Experience\MareBackup` | disabled (moderate) | disabled, performance |  |
| `\Microsoft\Windows\Application Experience\PcaPatchDbTask` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Application Experience\StartupAppTask` | disabled (moderate) | disabled, safe |  |
| `\Microsoft\Windows\Autochk\Proxy` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Customer Experience Improvement Program\Consolidator` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Customer Experience Improvement Program\UsbCeip` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Device Information\Device` | disabled (moderate) | disabled, performance |  |
| `\Microsoft\Windows\Device Information\Device User` | disabled (moderate) | disabled, performance |  |
| `\Microsoft\Windows\DiskDiagnostic\Microsoft-Windows-DiskDiagnosticDataCollector` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Feedback\Siuf\DmClient` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Feedback\Siuf\DmClientOnScenarioDownload` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Maps\MapsToastTask` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Maps\MapsUpdateTask` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Power Efficiency Diagnostics\AnalyzeSystem` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\RetailDemo\CleanupOfflineContent` | disabled (safe) | disabled, safe |  |
| `\Microsoft\Windows\Windows Error Reporting\QueueReporting` | disabled (advanced) | disabled, performance |  |
| `\Microsoft\XblGameSave\XblGameSaveTask` | refused | disabled, safe | The engine disables it only when no Xbox app games are installed. The Go command does not check that and refuses. |

## Apps

As for tasks. Removed apps do not come back with a rollback, on both sides.

| Name | Go command | Engine | Difference |
|---|---|---|---|
| `Clipchamp.Clipchamp` | removed (moderate) | removed, performance |  |
| `Microsoft.549981C3F5F10` | removed (safe) | removed, safe |  |
| `Microsoft.BingNews` | removed (safe) | removed, safe |  |
| `Microsoft.BingSearch` | removed (safe) | removed, safe |  |
| `Microsoft.BingWeather` | removed (safe) | removed, safe |  |
| `Microsoft.Copilot` | removed (moderate) | removed, safe |  |
| `Microsoft.Edge.GameAssist` | refused | removed, performance | The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first. |
| `Microsoft.GamingApp` | refused | removed, safe | The engine's safe profile keeps the Xbox app while games are installed with it. The Go command does not check that and refuses. |
| `Microsoft.GetHelp` | removed (moderate) | removed, performance |  |
| `Microsoft.Getstarted` | removed (advanced) | removed, safe |  |
| `Microsoft.MicrosoftOfficeHub` | removed (moderate) | removed, safe |  |
| `Microsoft.MicrosoftSolitaireCollection` | removed (advanced) | removed, safe |  |
| `Microsoft.MicrosoftStickyNotes` | removed (advanced) | removed, performance |  |
| `Microsoft.MixedReality.Portal` | removed (safe) | removed, safe |  |
| `Microsoft.OutlookForWindows` | removed (advanced) | removed, performance |  |
| `Microsoft.Paint` | refused | removed, aggressive | Only in the aggressive profile, which names the cost. The Go command is for single apps and stays careful. |
| `Microsoft.People` | removed (safe) | removed, safe |  |
| `Microsoft.PowerAutomateDesktop` | removed (moderate) | removed, performance |  |
| `Microsoft.SkypeApp` | removed (safe) | removed, safe |  |
| `Microsoft.Todos` | removed (moderate) | removed, performance |  |
| `Microsoft.Windows.Ai.Copilot.Provider` | refused | removed, safe | The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first. |
| `Microsoft.Windows.AIHub` | refused | removed, safe | The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first. |
| `Microsoft.Windows.Copilot` | refused | removed, safe | The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first. |
| `Microsoft.Windows.DevHome` | removed (safe) | removed, safe |  |
| `Microsoft.Windows.Photos` | refused | removed, aggressive | Only in the aggressive profile, which names the cost. The Go command is for single apps and stays careful. |
| `Microsoft.WindowsAlarms` | removed (moderate) | removed, performance |  |
| `Microsoft.WindowsCamera` | removed (advanced) | removed, performance |  |
| `microsoft.windowscommunicationsapps` | removed (moderate) | removed, performance |  |
| `Microsoft.WindowsFeedbackHub` | removed (safe) | removed, safe |  |
| `Microsoft.WindowsMaps` | removed (safe) | removed, safe |  |
| `Microsoft.WindowsSoundRecorder` | removed (advanced) | removed, performance |  |
| `Microsoft.Xbox.TCUI` | refused | removed, performance | Only in the aggressive profile, which names the cost. The Go command is for single apps and stays careful. |
| `Microsoft.XboxGamingOverlay` | refused | removed, performance | Only in the aggressive profile, which names the cost. The Go command is for single apps and stays careful. Never removed on a dual-CCD X3D CPU. |
| `Microsoft.XboxIdentityProvider` | refused | removed, performance | Only in the aggressive profile, which names the cost. The Go command is for single apps and stays careful. |
| `Microsoft.XboxSpeechToTextOverlay` | removed (advanced) | removed, performance |  |
| `Microsoft.YourPhone` | removed (moderate) | removed, performance |  |
| `Microsoft.ZuneMusic` | removed (moderate) | removed, performance |  |
| `Microsoft.ZuneVideo` | removed (safe) | removed, safe |  |
| `MicrosoftCorporationII.QuickAssist` | removed (moderate) | removed, safe |  |
| `MicrosoftTeams` | removed (safe) | removed, safe |  |
| `MicrosoftWindows.Client.WebExperience` | refused | removed, safe | The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first. |
| `MicrosoftWindows.CrossDevice` | refused | removed, performance | The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first. |
| `MSTeams` | removed (moderate) | removed, safe |  |
