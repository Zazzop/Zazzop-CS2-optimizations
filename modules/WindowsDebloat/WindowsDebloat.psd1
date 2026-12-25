# Shell, background activity, looks and built-in apps.
@{
    Safe = @{
        Registry = @(
            # --- Search, Widgets, Recall ---
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Search'; Name = 'SearchboxTaskbarMode'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Search'; Name = 'BingSearchEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Policies\Microsoft\Windows\Explorer'; Name = 'DisableSearchBoxSuggestions'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Dsh'; Name = 'AllowNewsAndInterests'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsAI'; Name = 'DisableAIDataAnalysis'; Kind = 'DWord'; Value = 1 }

            # --- Edge in the background ---
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'; Name = 'StartupBoostEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'; Name = 'BackgroundModeEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Edge'; Name = 'HubsSidebarEnabled'; Kind = 'DWord'; Value = 0 }

            # --- Windows Update: downloads and installs as usual (FACEIT blocks unpatched PCs), but pushes no drivers ---
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'ExcludeWUDriversInQualityUpdate'; Kind = 'DWord'; Value = 1 }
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
        )
        # Removed for all users and from the image (new users do not get them back).
        # Not restorable; reinstall from Microsoft Store if needed. Apps that can hold your own data, or that people
        # do use, are in Aggressive. Protected apps: modules\FACEIT\FACEIT.psd1 > ProtectedApps.
        Appx = @(
            'Microsoft.BingNews', 'Microsoft.BingSearch', 'Microsoft.BingWeather', 'Microsoft.BingFinance', 'Microsoft.BingSports',
            'Microsoft.Copilot', 'Microsoft.Windows.Copilot', 'Microsoft.Windows.Ai.Copilot.Provider',
            'Microsoft.GamingApp', 'Microsoft.XboxApp', 'Microsoft.Getstarted',
            'Microsoft.Microsoft3DViewer', 'Microsoft.MicrosoftOfficeHub', 'Microsoft.MicrosoftSolitaireCollection',
            'Microsoft.MixedReality.Portal', 'Microsoft.People', 'Microsoft.SkypeApp',
            'Microsoft.StartExperiencesApp', 'Microsoft.Wallet', 'Microsoft.Windows.DevHome',
            'Microsoft.WindowsFeedbackHub', 'Microsoft.WindowsMaps', 'Microsoft.ZuneVideo',
            'MicrosoftCorporationII.QuickAssist', 'MSTeams', 'MicrosoftTeams', 'Microsoft.549981C3F5F10',
            'MicrosoftWindows.Client.WebExperience', 'Microsoft.News', 'Microsoft.Messaging', 'Microsoft.OneConnect', 'Microsoft.Print3D'
        )
    }
    Aggressive = @{
        Registry = @(
            # OneDrive stops syncing
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\OneDrive'; Name = 'DisableFileSyncNGSC'; Kind = 'DWord'; Value = 1 }
            # Store apps may not run in the background: no notifications or sync from them
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\AppPrivacy'; Name = 'LetAppsRunInBackground'; Kind = 'DWord'; Value = 2; KeepOnX3D = $true }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\BackgroundAccessApplications'; Name = 'GlobalUserDisabled'; Kind = 'DWord'; Value = 1; KeepOnX3D = $true }
        )
        # Not restorable. These can hold your own data or are used by many people.
        Appx = @(
            'Clipchamp.Clipchamp', 'Microsoft.GetHelp', 'Microsoft.MicrosoftStickyNotes', 'Microsoft.Office.OneNote',
            'Microsoft.OutlookForWindows', 'microsoft.windowscommunicationsapps', 'Microsoft.PowerAutomateDesktop', 'Microsoft.Todos',
            'Microsoft.WindowsAlarms', 'Microsoft.WindowsCamera', 'Microsoft.WindowsSoundRecorder', 'Microsoft.ZuneMusic',
            'Microsoft.YourPhone', 'MicrosoftWindows.CrossDevice'
        )
        # Not restorable, and never removed on a dual-CCD X3D CPU.
        AppxGameBar = @(
            'Microsoft.XboxGamingOverlay', 'Microsoft.XboxGameOverlay', 'Microsoft.XboxSpeechToTextOverlay',
            'Microsoft.XboxIdentityProvider', 'Microsoft.Xbox.TCUI'
        )
    }
    Extreme = @{ Registry = @(); Appx = @() }
    Retired = @{}
    # Active hours, 08:00 to 02:00 (18 hours is the longest Windows allows): no automatic restart in that time.
    # Documented policy, https://learn.microsoft.com/windows/deployment/update/waas-restart
    # Written only when you have not set active hours yourself.
    ActiveHours = @(
        @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'ActiveHoursStart'; Kind = 'DWord'; Value = 8 }
        @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'ActiveHoursEnd'; Kind = 'DWord'; Value = 2 }
        @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsUpdate'; Name = 'SetActiveHours'; Kind = 'DWord'; Value = 1 }
    )
}
