# Shell, background activity, looks and built-in apps.
@{
    Safe = @{
        Registry = @(
            # --- Search box, web results and search highlights ---
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Search'; Name = 'SearchboxTaskbarMode'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Search'; Name = 'BingSearchEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Policies\Microsoft\Windows\Explorer'; Name = 'DisableSearchBoxSuggestions'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\SearchSettings'; Name = 'IsDynamicSearchBoxEnabled'; Kind = 'DWord'; Value = 0 }

            # --- Edge in the background ---
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'; Name = 'StartupBoostEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'; Name = 'BackgroundModeEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'; Name = 'HubsSidebarEnabled'; Kind = 'DWord'; Value = 0 }

            # --- Windows Update itself is left alone (FACEIT blocks unpatched PCs). Only sharing updates with other PCs is off ---
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization'; Name = 'DODownloadMode'; Kind = 'DWord'; Value = 0 }

            # --- Game Bar / DVR off, Game Mode on ---
            @{ Path = 'HKCU:\System\GameConfigStore'; Name = 'GameDVR_Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\GameDVR'; Name = 'AppCaptureEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\GameDVR'; Name = 'AllowGameDVR'; Kind = 'DWord'; Value = 0; KeepOnX3D = $true }
            @{ Path = 'HKCU:\Software\Microsoft\GameBar'; Name = 'UseNexusForGameBarEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\GameBar'; Name = 'AutoGameModeEnabled'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKCU:\Software\Microsoft\GameBar'; Name = 'AllowAutoGameMode'; Kind = 'DWord'; Value = 1 }

            # --- Mouse: no acceleration (CS2 uses raw input; this fixes the desktop/menus) ---
            @{ Path = 'HKCU:\Control Panel\Mouse'; Name = 'MouseSpeed'; Kind = 'String'; Value = '0' }
            @{ Path = 'HKCU:\Control Panel\Mouse'; Name = 'MouseThreshold1'; Kind = 'String'; Value = '0' }
            @{ Path = 'HKCU:\Control Panel\Mouse'; Name = 'MouseThreshold2'; Kind = 'String'; Value = '0' }

            # --- Keyboard: no "turn on Sticky Keys?" window over the game when a key is pressed repeatedly or held.
            #     The defaults minus the hotkey bit (0x4). Never touched if you use or customised the feature ---
            @{ Path = 'HKCU:\Control Panel\Accessibility\StickyKeys'; Name = 'Flags'; Kind = 'String'; Value = '506'; OnlyIf = @('510', '506') }
            @{ Path = 'HKCU:\Control Panel\Accessibility\Keyboard Response'; Name = 'Flags'; Kind = 'String'; Value = '122'; OnlyIf = @('126', '122') }
            @{ Path = 'HKCU:\Control Panel\Accessibility\ToggleKeys'; Name = 'Flags'; Kind = 'String'; Value = '58'; OnlyIf = @('62', '58') }

            # --- Desktop: no animations / transparency (looks only) ---
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Themes\Personalize'; Name = 'EnableTransparency'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Control Panel\Desktop\WindowMetrics'; Name = 'MinAnimate'; Kind = 'String'; Value = '0' }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'TaskbarAnimations'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'ShowTaskViewButton'; Kind = 'DWord'; Value = 0 }
            # Start layout "More pins" instead of recommendations. Changed only from the default
            # https://learn.microsoft.com/windows/apps/develop/settings/settings-windows-11
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'Start_Layout'; Kind = 'DWord'; Value = 1; OnlyIf = @(0, 1) }
        )
        # Removed for all users and from the image (new users do not get them back).
        # Not restorable; reinstall from Microsoft Store if needed. Apps that can hold your own data, or that people
        # do use, are in Aggressive. Protected apps: modules\FACEIT\FACEIT.psd1 > ProtectedApps. Wildcards are allowed. Whatever
        # is listed here, Get-CsAppPlan keeps frameworks, system apps, and apps that another remaining app depends on.
        Appx = @(
            'Microsoft.BingNews', 'Microsoft.BingSearch', 'Microsoft.BingWeather', 'Microsoft.BingFinance', 'Microsoft.BingSports',
            'Microsoft.Copilot', 'Microsoft.Windows.Copilot', 'Microsoft.Windows.Ai.Copilot.Provider',
            'Microsoft.XboxApp', 'Microsoft.Getstarted', 'Microsoft.Windows.AIHub', 'Microsoft.M365Companions',
            'Microsoft.Microsoft3DViewer', 'Microsoft.MicrosoftOfficeHub', 'Microsoft.MicrosoftSolitaireCollection',
            'Microsoft.MixedReality.Portal', 'Microsoft.People', 'Microsoft.SkypeApp',
            'Microsoft.StartExperiencesApp', 'Microsoft.Wallet', 'Microsoft.Windows.DevHome',
            'Microsoft.WindowsFeedbackHub', 'Microsoft.WindowsMaps', 'Microsoft.ZuneVideo',
            'MicrosoftCorporationII.QuickAssist', 'MSTeams', 'MicrosoftTeams', 'Microsoft.549981C3F5F10',
            'MicrosoftWindows.Client.WebExperience', 'Microsoft.News', 'Microsoft.Messaging', 'Microsoft.OneConnect', 'Microsoft.Print3D',
            'Microsoft.BingFoodAndDrink', 'Microsoft.BingHealthAndFitness', 'Microsoft.BingTravel', 'Microsoft.BingTranslator'
            'Microsoft.3DBuilder', 'Microsoft.NetworkSpeedTest', 'Microsoft.Office.Sway'
            'king.com.CandyCrushSaga', 'king.com.CandyCrushSodaSaga', 'king.com.CandyCrushFriends', 'king.com.FarmHeroesSaga', 'king.com.BubbleWitch3Saga'
        )
        # The Xbox app. Safe keeps it while games are installed with it (Gaming Services is there).
        AppxXbox = @('Microsoft.GamingApp')
    }
    Aggressive = @{
        Registry = @(
            # OneDrive stops syncing: new files stay on this PC only
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\OneDrive'; Name = 'DisableFileSyncNGSC'; Kind = 'DWord'; Value = 1 }
            # Store apps may not run in the background: no notifications or sync from them
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\AppPrivacy'; Name = 'LetAppsRunInBackground'; Kind = 'DWord'; Value = 2; KeepOnX3D = $true }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\BackgroundAccessApplications'; Name = 'GlobalUserDisabled'; Kind = 'DWord'; Value = 1; KeepOnX3D = $true }
            # Explorer keeps no hidden window ready: its first window opens a little later
            # https://learn.microsoft.com/windows/client-management/mdm/policy-csp-fileexplorer
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Explorer'; Name = 'DisableFileExplorerPrelaunch'; Kind = 'DWord'; Value = 1 }
        )
        # Not restorable. These can hold your own data or are used by many people.
        Appx = @(
            'Clipchamp.Clipchamp'                                     # video editor; projects saved only in the app are lost
            'Microsoft.GetHelp'                                       # help and the troubleshooters in Settings
            'Microsoft.MicrosoftStickyNotes'                          # notes that are not synced with your account are lost
            'Microsoft.Office.OneNote'                                # old OneNote app; unsynced notes are lost
            'Microsoft.OutlookForWindows', 'microsoft.windowscommunicationsapps'   # mail and calendar; mail stays on the server
            'Microsoft.PowerAutomateDesktop'                          # desktop automation
            'Microsoft.Todos'                                         # task lists; they stay in your account
            'Microsoft.WindowsAlarms'                                 # clock, alarms, timers
            'Microsoft.WindowsCamera'                                 # webcam app; other programs still use the webcam
            'Microsoft.WindowsSoundRecorder'                          # recordings in its folder are lost
            'Microsoft.ZuneMusic'                                     # Media Player: music and videos need another player
            'Microsoft.YourPhone', 'MicrosoftWindows.CrossDevice'     # Phone Link, phone storage in Explorer
            'Microsoft.WidgetsPlatformRuntime'                        # widgets, also on the lock screen
            'Microsoft.Edge.GameAssist'                               # browser inside Game Bar
            'MicrosoftCorporationII.Windows365'                       # a rented PC in the cloud
            'Microsoft.PCManager', 'Microsoft.MicrosoftPCManager'     # "cleaner" that starts with Windows
            'Microsoft.Whiteboard', 'Microsoft.MicrosoftJournal'      # drawings that are not synced are lost
            # Store apps that PC makers and Windows place in Start. Reinstall the ones you use; accounts are not touched
            '7EE7776C.LinkedInforWindows', '4DF9E0F8.Netflix', 'AmazonVideo.PrimeVideo', 'Disney.37853FC22B2CE', 'BytedancePte.Ltd.TikTok'
            'FACEBOOK.FACEBOOK', 'Facebook.Instagram', 'Facebook.InstagramBeta', 'Amazon.com.Amazon', 'AdobeSystemsIncorporated.AdobeCreativeCloudExpress'
        )
        # Advertising, registration and trial apps of PC makers: you lose offers, tours, warranty reminders and file sharing with a
        # phone. Exact names only. Not here on purpose, because they control fans, power, battery, keys, lights, audio or updates:
        # OMEN Command Center, HP Power Manager, HP System Information, HP Support Assistant, Lenovo Vantage, MyASUS, Armoury Crate,
        # MSI Center, Acer Care Center, Dell SupportAssist, ScreenPad and printer apps, and every GPU, audio and touchpad panel.
        AppxOem = @(
            'AD2F1837.HPJumpStarts', 'AD2F1837.HPRegistration', 'AD2F1837.HPWelcome', 'AD2F1837.HPConnectedMusic', 'AD2F1837.HPConnectedPhotopoweredbySnapfish'
            'AD2F1837.HPWorkWell', 'AD2F1837.HPQuickDrop', 'AD2F1837.HPPrivacySettings', 'AD2F1837.HPFileViewer', 'AD2F1837.HPAIExperienceCenter'
            'AcerIncorporated.AcerRegistration'
            'DellInc.DellDigitalDelivery', 'DellInc.DellMobileConnect'
            'SAMSUNGELECTRONICSCO.LTD.SamsungWelcome', 'SAMSUNGELECTRONICSCO.LTD.PENUP', 'SAMSUNGELECTRONICSCO.LTD.Bixby'
            'C27EB4BA.DropboxOEM'
        )
        # Not restorable, and never removed on a dual-CCD X3D CPU. You lose the Win+G overlay with its recording, and signing in to
        # games from the Xbox app or the Microsoft Store.
        AppxGameBar = @(
            'Microsoft.XboxGamingOverlay', 'Microsoft.XboxGameOverlay', 'Microsoft.XboxSpeechToTextOverlay',
            'Microsoft.XboxIdentityProvider', 'Microsoft.Xbox.TCUI'
        )
    }
    Extreme = @{
        Registry = @()
        Appx = @(
            'Microsoft.Windows.Photos'                                # pictures open in Paint or the browser instead
            'Microsoft.Paint'                                         # with Photos gone too, install a viewer you like first
        )
    }
    # Changed by older versions, Restore still accepts them.
    Retired = @{
        Registry = @(
            # The UCPD driver of Windows 11 refuses this write from PowerShell. The Apps step removes Widgets instead
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Kind = 'DWord'; Value = 0 }
        )
    }
    # Active hours, 08:00 to 02:00 (18 hours is the longest Windows allows): no automatic restart in that time.
    # Documented policy, https://learn.microsoft.com/windows/deployment/update/waas-restart
    # Written only when you have not set active hours yourself.
    ActiveHours = @(
        @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'ActiveHoursStart'; Kind = 'DWord'; Value = 8 }
        @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'ActiveHoursEnd'; Kind = 'DWord'; Value = 2 }
        @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'SetActiveHours'; Kind = 'DWord'; Value = 1 }
    )

    # What the report says about installed Windows features and capabilities (Features.ps1). Nothing is removed, except Recall
    # in modules\Privacy. Advice: Leave, Unneeded (you may remove it in Settings > System > Optional features) or Risk.
    FeatureNotes = @(
        @{ Match = 'SMB1Protocol*'; Advice = 'Risk'; Note = 'outdated file sharing with known holes: remove it unless a very old NAS needs it' }
        @{ Match = 'TelnetClient'; Advice = 'Unneeded'; Note = 'sends everything unencrypted' }
        @{ Match = 'MicrosoftWindowsPowerShellV2*'; Advice = 'Risk'; Note = 'outdated PowerShell without modern protection' }
        @{ Match = 'WorkFolders-Client'; Advice = 'Unneeded'; Note = 'company file sync' }
        @{ Match = 'MSRDC-Infrastructure'; Advice = 'Unneeded'; Note = 'compression for Remote Desktop' }
        @{ Match = 'Printing-XPSServices-Features'; Advice = 'Unneeded'; Note = 'XPS printer' }
        @{ Match = 'Printing-*'; Advice = 'Leave'; Note = 'printing' }
        @{ Match = 'Recall'; Advice = 'Unneeded'; Note = 'pictures of your screen; switched off by Aggressive' }
        @{ Match = 'VirtualMachinePlatform'; Advice = 'Leave'; Note = 'needed by WSL, Docker and some security features' }
        @{ Match = 'Microsoft-Hyper-V*'; Advice = 'Leave'; Note = 'virtual machines; this tool never touches the hypervisor' }
        @{ Match = 'HypervisorPlatform'; Advice = 'Leave'; Note = 'virtual machines; this tool never touches the hypervisor' }
        @{ Match = 'NetFx*'; Advice = 'Leave'; Note = 'many games and tools need .NET Framework' }
        @{ Match = 'DirectPlay'; Advice = 'Leave'; Note = 'old games' }
        @{ Match = 'MediaPlayback'; Advice = 'Leave'; Note = 'games play their videos with it' }
        @{ Match = 'WindowsMediaPlayer'; Advice = 'Leave'; Note = 'old games play their videos with it' }
        @{ Match = 'Media.WindowsMediaPlayer*'; Advice = 'Leave'; Note = 'old games play their videos with it' }
        @{ Match = 'DirectX.Configuration.Database*'; Advice = 'Leave'; Note = 'game settings from Microsoft' }
        @{ Match = 'App.StepsRecorder*'; Advice = 'Unneeded'; Note = 'records steps for support' }
        @{ Match = 'App.Support.QuickAssist*'; Advice = 'Unneeded'; Note = 'remote help; also used by scammers' }
        @{ Match = 'Print.Fax.Scan*'; Advice = 'Unneeded'; Note = 'fax and scan' }
        @{ Match = 'MathRecognizer*'; Advice = 'Unneeded'; Note = 'handwritten formulas' }
        @{ Match = 'OpenSSH.Server*'; Advice = 'Risk'; Note = 'lets others sign in over the network: remove it if you did not install it' }
        @{ Match = 'Hello.Face*'; Advice = 'Leave'; Note = 'face sign-in' }
        @{ Match = 'Language.*'; Advice = 'Leave'; Note = 'language files' }
        @{ Match = '*.Client.*Wifi*'; Advice = 'Leave'; Note = 'driver' }
        @{ Match = '*Ethernet*'; Advice = 'Leave'; Note = 'driver' }
    )
}
