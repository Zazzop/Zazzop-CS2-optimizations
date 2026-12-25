# Scheduled tasks that are disabled. Tasks: full paths. TaskPatterns: wildcard names in the root folder only.
# Which tasks exist and what they start was read from Windows 11 26H2; tasks another version does not have are skipped.
@{
    Safe = @{
        Tasks = @(
            # Telemetry and customer experience program
            '\Microsoft\Windows\Application Experience\StartupAppTask'
            '\Microsoft\Windows\Application Experience\PcaPatchDbTask'
            '\Microsoft\Windows\Autochk\Proxy'
            '\Microsoft\Windows\Customer Experience Improvement Program\Consolidator'
            '\Microsoft\Windows\Customer Experience Improvement Program\UsbCeip'
            # Sends disk data to Microsoft. DiskDiagnosticResolver, which warns you about a failing disk, stays.
            '\Microsoft\Windows\DiskDiagnostic\Microsoft-Windows-DiskDiagnosticDataCollector'
            '\Microsoft\Windows\DiskFootprint\Diagnostics'
            # Reports which Windows features are used. The tasks next to them that apply feature settings and update safeguards stay.
            '\Microsoft\Windows\Flighting\FeatureConfig\UsageDataReporting'
            '\Microsoft\Windows\Flighting\FeatureConfig\BootstrapUsageDataReporting'
            '\Microsoft\Windows\Sustainability\SustainabilityTelemetry'
            '\Microsoft\Windows\Sustainability\PowerGridForecastTask'
            '\Microsoft\Windows\Power Efficiency Diagnostics\AnalyzeSystem'
            # Feedback requests
            '\Microsoft\Windows\Feedback\Siuf\DmClient'
            '\Microsoft\Windows\Feedback\Siuf\DmClientOnScenarioDownload'
            '\Microsoft\Windows\PerformanceTrace\ShowFeedbackToast'
            # Features whose service is off in this profile
            '\Microsoft\Windows\Maps\MapsUpdateTask'
            '\Microsoft\Windows\Maps\MapsToastTask'
            '\Microsoft\Windows\RetailDemo\CleanupOfflineContent'
            '\Microsoft\Windows\Diagnosis\RecommendedTroubleshootingScanner'
            '\Microsoft\Windows\Windows Media Sharing\UpdateLibrary'
            '\Microsoft\Windows\Work Folders\Work Folders Logon Synchronization'
            '\Microsoft\Windows\Work Folders\Work Folders Maintenance Work'
            '\Microsoft\Windows\Printing\EduPrintProv'
            '\Microsoft\XblGameSave\XblGameSaveTask'                         # stays while Xbox app games are installed
        )
        TaskPatterns = @()
    }
    Aggressive = @{
        Tasks = @(
            '\Microsoft\Windows\Windows Error Reporting\QueueReporting'      # crash reports are not sent later either
            '\Microsoft\Windows\Device Information\Device'                   # hardware inventory for Microsoft: nothing you see
            '\Microsoft\Windows\Device Information\Device User'              # the same, per user
            '\Microsoft\Windows\Application Experience\MareBackup'           # Windows Backup does not list your desktop programs on a new PC
            '\Microsoft\Windows\AppListBackup\Backup'                        # Windows Backup does not list your Store apps on a new PC
            '\Microsoft\Windows\AppListBackup\BackupNonMaintenance'          # the same, daily
            '\Microsoft\Windows\CloudRestore\Backup'                         # settings are not saved to your Microsoft account
            '\Microsoft\Windows\AccountHealth\RecoverabilityToastTask'       # no reminder to add a recovery phone or mail to your Microsoft account
            '\Microsoft\Windows\Shell\IndexerAutomaticMaintenance'           # search index upkeep: the index is off with WSearch
        )
        TaskPatterns = @(
            'OneDrive*'                                                      # OneDrive does not start or update itself (stays with -KeepOneDrive)
        )
    }
    Extreme = @{ Tasks = @(); TaskPatterns = @() }
    Retired = @{}

    # Classification for the report, first match wins. Wildcards on the full path.
    # Keep = $true: no list above may name such a task (tests\Unit\Debloat.Tests.ps1).
    Categories = @(
        @{ Name = 'AntiCheat'; Keep = $true; Match = @('*FACEIT*', '*Steam*', '*EasyAntiCheat*') }
        @{ Name = 'Security'; Keep = $true; Match = @(
                '*\Windows Defender\*', '*\ExploitGuard\*', '*\BitLocker\*', '*\CertificateServicesClient\*', '*\AppID\*', '*\EDP\*', '*\TPM\*', '*\PI\*', '*\PCRPF\*'
                '*\Kernel\La57Cleanup', '*\FamilySafety*', '*\Windows Filtering Platform\*', '*\Time Synchronization\*') }
        @{ Name = 'Update'; Keep = $true; Match = @(
                '*\WindowsUpdate\*', '*\UpdateOrchestrator\*', '*\WaaSMedic\*', '*\InstallService\*', '*\Servicing\*', '*\Hotpatch\*', '*\Flighting\OneSettings\*'
                '*\Flighting\FeatureConfig\Reconcile*', '*\Flighting\FeatureConfig\Safeguards*', '*\Flighting\FeatureConfig\Governed*', '*Compatibility Appraiser*'
                '*\Application Experience\SdbinstMergeDbTask', '*\MicrosoftEdgeUpdate*') }
        @{ Name = 'Recovery'; Keep = $true; Match = @(
                '*\SystemRestore\*', '*\RecoveryEnvironment\*', '*\Setup\*', '*\Registry\RegIdleBackup', '*\FileHistory\*', '*\Chkdsk\*', '*\Data Integrity Scan\*'
                '*\MemoryDiagnostic\*', '*DiskDiagnosticResolver') }
        @{ Name = 'Driver'; Keep = $true; Match = @(
                '*\Plug and Play\*', '*\Device Setup\*', '*\DirectX\*', '*\USB\*', '*\Bluetooth\*', '*\WlanSvc\*', '*\WwanSvc\*', '*\WCM\*', '*\NlaSvc\*', '*\SpacePort\*'
                '*\Multimedia\*', '*\WindowsColorSystem\*', '\Nv*', '\NVIDIA*', '\AMD*', '\Rtk*', '\Intel*') }
        @{ Name = 'Feedback'; Keep = $false; Match = @('*\Feedback\*', '*FeedbackToast') }
        @{ Name = 'Telemetry'; Keep = $false; Match = @(
                '*\Customer Experience Improvement Program\*', '*\Autochk\Proxy', '*\Device Information\*', '*\Flighting\FeatureConfig\*UsageData*', '*\Sustainability\*'
                '*DiskDiagnosticDataCollector', '*\DiskFootprint\Diagnostics', '*\Application Experience\StartupAppTask', '*\Application Experience\PcaPatchDbTask'
                '*\Windows Error Reporting\*') }
        @{ Name = 'Diagnostics'; Keep = $false; Match = @('*\Diagnosis\*', '*\Power Efficiency Diagnostics\*', '*\PerformanceTrace\*', '*\WDI\*', '*\Maintenance\WinSAT') }
        @{ Name = 'Sync'; Keep = $false; Match = @(
                '*\AppListBackup\*', '*\CloudRestore\*', '*\MareBackup', '*\input\*', '*\Work Folders\*', '*\Offline Files\*', '*\Shell\ThemesSynced*', '*\International\*'
                '\OneDrive*', '*\XblGameSave\*') }
        @{ Name = 'ConsumerExperience'; Keep = $false; Match = @(
                '*\Maps\*', '*\RetailDemo\*', '*\Windows Media Sharing\*', '*\Printing\EduPrintProv', '*\AccountHealth\*', '\SoftLanding\*', '*\CloudExperienceHost\*') }
        @{ Name = 'Maintenance'; Keep = $false; Match = @('\Microsoft\Windows\*') }
    )
}
