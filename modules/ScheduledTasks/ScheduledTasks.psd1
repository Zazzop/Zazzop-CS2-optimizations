# Scheduled tasks that are disabled. Tasks: full paths. TaskPatterns: wildcard names in the root folder only.
@{
    Safe = @{
        Tasks = @(
            '\Microsoft\Windows\Application Experience\StartupAppTask'
            '\Microsoft\Windows\Application Experience\PcaPatchDbTask'
            '\Microsoft\Windows\Autochk\Proxy'
            '\Microsoft\Windows\Customer Experience Improvement Program\Consolidator'
            '\Microsoft\Windows\Customer Experience Improvement Program\UsbCeip'
            '\Microsoft\Windows\DiskDiagnostic\Microsoft-Windows-DiskDiagnosticDataCollector'
            '\Microsoft\Windows\Feedback\Siuf\DmClient'
            '\Microsoft\Windows\Feedback\Siuf\DmClientOnScenarioDownload'
            '\Microsoft\Windows\Power Efficiency Diagnostics\AnalyzeSystem'
            '\Microsoft\Windows\Maps\MapsUpdateTask'
            '\Microsoft\Windows\Maps\MapsToastTask'
            '\Microsoft\XblGameSave\XblGameSaveTask'
        )
        TaskPatterns = @()
    }
    Aggressive = @{
        Tasks = @(
            '\Microsoft\Windows\Windows Error Reporting\QueueReporting'
            '\Microsoft\Windows\Device Information\Device'
            '\Microsoft\Windows\Device Information\Device User'
        )
        TaskPatterns = @('OneDrive*')
    }
    Extreme = @{ Tasks = @(); TaskPatterns = @() }
    Retired = @{}
}
