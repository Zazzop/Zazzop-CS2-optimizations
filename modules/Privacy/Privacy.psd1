# Telemetry, ads, suggestions, sync and AI features. HKCU applies to the account that runs the script.
# Optional keys of an entry (OnlyIf, KeepOnX3D, Text): see New-CsRegChanges in src\Core\Changes.ps1.
#
# Policies were checked against the policy templates (PolicyDefinitions) of Windows 11 26H2, per-user values against the
# programs of 26H2: a value whose name no Windows program contains any more is not in this file. See docs\DEBLOAT.md.
#   https://learn.microsoft.com/windows/privacy/manage-connections-from-windows-operating-system-components-to-microsoft-services
#   https://learn.microsoft.com/windows/client-management/mdm/policy-csp-experience   (which editions follow a policy)
@{
    Safe = @{
        Registry = @(
            # --- Telemetry ---
            # 1 = required data only, the lowest level Home and Pro honour (0 works on Enterprise/Education/Server only)
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection'; Name = 'AllowTelemetry'; Kind = 'DWord'; Value = 1; OnlyIf = @(1, 2, 3) }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection'; Name = 'DoNotShowFeedbackNotifications'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKCU:\Software\Microsoft\Siuf\Rules'; Name = 'NumberOfSIUFInPeriod'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Privacy'; Name = 'TailoredExperiencesWithDiagnosticDataEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Input\TIPC'; Name = 'Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\InputPersonalization'; Name = 'RestrictImplicitInkCollection'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKCU:\Software\Microsoft\InputPersonalization'; Name = 'RestrictImplicitTextCollection'; Kind = 'DWord'; Value = 1 }
            # Activity history
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System'; Name = 'PublishUserActivities'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System'; Name = 'UploadUserActivities'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System'; Name = 'EnableActivityFeed'; Kind = 'DWord'; Value = 0 }

            # --- Advertising ID, language list for websites ---
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\AdvertisingInfo'; Name = 'DisabledByGroupPolicy'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\AdvertisingInfo'; Name = 'Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Control Panel\International\User Profile'; Name = 'HttpAcceptLanguageOptOut'; Kind = 'DWord'; Value = 1 }

            # --- Ads, tips and apps that install themselves ---
            # These four act on Enterprise/Education only; the per-user values below do the work elsewhere
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent'; Name = 'DisableWindowsConsumerFeatures'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent'; Name = 'DisableSoftLanding'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent'; Name = 'DisableCloudOptimizedContent'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent'; Name = 'DisableConsumerAccountStateContent'; Kind = 'DWord'; Value = 1 }
            # "Get started" and Copilot pages at sign-in (CloudContent.admx of 26H2)
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent'; Name = 'DisableGetStarted'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CloudContent'; Name = 'DisableCopilotPinScreen'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\PushToInstall'; Name = 'DisablePushToInstall'; Kind = 'DWord'; Value = 1 }
            @{ Path = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Policies\Explorer'; Name = 'AllowOnlineTips'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'PreInstalledAppsEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SystemPaneSuggestionsEnabled'; Kind = 'DWord'; Value = 0 }
            # Settings > System > Notifications > Additional settings: tips, welcome page after updates, "finish setting up"
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SoftLandingEnabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SubscribedContent-338389Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SubscribedContent-310093Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\UserProfileEngagement'; Name = 'ScoobeSystemSettingEnabled'; Kind = 'DWord'; Value = 0 }
            # "Show me suggested content in the Settings app" is these three together
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SubscribedContent-338393Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SubscribedContent-353694Enabled'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\ContentDeliveryManager'; Name = 'SubscribedContent-353696Enabled'; Kind = 'DWord'; Value = 0 }
            # Start: recommendations, account notices, tracking of started apps. Explorer: OneDrive and Microsoft 365 offers
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'Start_IrisRecommendations'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'Start_AccountNotifications'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'Start_TrackProgs'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced'; Name = 'ShowSyncProviderNotifications'; Kind = 'DWord'; Value = 0 }

            # --- Copilot+ PCs: Click to Do takes a picture of the screen when it is opened ---
            # https://learn.microsoft.com/windows/client-management/mdm/policy-csp-windowsai
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsAI'; Name = 'DisableClickToDo'; Kind = 'DWord'; Value = 1 }
        )
    }
    Aggressive = @{
        Registry = @(
            # Windows Error Reporting: no report and no solution lookup when a program or driver crashes
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Windows Error Reporting'; Name = 'Disabled'; Kind = 'DWord'; Value = 1 }
            # Recall: gone, and Windows DELETES the snapshots it had saved. Restore brings the feature back, not the snapshots
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsAI'; Name = 'DisableAIDataAnalysis'; Kind = 'DWord'; Value = 1; Text = 'Recall saves no snapshots, saved ones are deleted' }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsAI'; Name = 'AllowRecallEnablement'; Kind = 'DWord'; Value = 0; Text = 'Recall not available, saved snapshots are deleted' }
            # The search in Settings finds exact words only (Enterprise/Education follow this one)
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\WindowsAI'; Name = 'DisableSettingsAgent'; Kind = 'DWord'; Value = 1 }
            # Store apps cannot use the AI models of Windows: no text and picture generation on this PC
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\AppPrivacy'; Name = 'LetAppsAccessSystemAIModels'; Kind = 'DWord'; Value = 2 }
            # Settings and themes are not synced between your PCs
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync'; Name = 'DisableSettingSync'; Kind = 'DWord'; Value = 2 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\SettingSync'; Name = 'DisableSettingSyncUserOverride'; Kind = 'DWord'; Value = 1 }
            # Phone Link cannot be paired
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\System'; Name = 'EnableMmx'; Kind = 'DWord'; Value = 0 }
            # No "resume from your phone" offers on the taskbar (Settings > Apps > Resume)
            @{ Path = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\CrossDeviceResume\Configuration'; Name = 'IsResumeAllowed'; Kind = 'DWord'; Value = 0 }
            # No push notifications for Store apps (mail, WhatsApp): the standing connection to Microsoft's push server is off.
            # Discord and Steam have their own connections
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\CurrentVersion\PushNotifications'; Name = 'NoCloudApplicationNotification'; Kind = 'DWord'; Value = 1 }
            # Search and Explorer show files of this PC only, not those of OneDrive, Outlook or a work account
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Windows Search'; Name = 'AllowCloudSearch'; Kind = 'DWord'; Value = 0 }
            @{ Path = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Explorer'; Name = 'DisableGraphRecentItems'; Kind = 'DWord'; Value = 1 }
        )
    }
    Extreme = @{ Registry = @() }
    Retired = @{}
}
