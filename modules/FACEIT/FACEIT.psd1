# FACEIT compatibility rules. Update this file when the requirements change; no code needs to change.
@{
    # When the rules below were last compared with the official FACEIT articles.
    Reviewed = '2026-12-25'

    # Last day of security updates per Windows 11 build (Audit warns after it). Source:
    # https://learn.microsoft.com/windows/release-health/supported-versions-windows-client
    # HomePro: Home, Pro, Pro Education, Pro for Workstations. Enterprise: Enterprise, Education, IoT Enterprise.
    WindowsSupport = @(
        @{ Build = 22000; Version = '21H2'; HomePro = '2023-10-10'; Enterprise = '2024-10-08' }
        @{ Build = 22621; Version = '22H2'; HomePro = '2024-10-08'; Enterprise = '2025-10-14' }
        @{ Build = 22631; Version = '23H2'; HomePro = '2025-11-11'; Enterprise = '2026-11-10' }
        @{ Build = 26100; Version = '24H2'; HomePro = '2026-10-13'; Enterprise = '2027-10-12' }
        @{ Build = 26200; Version = '25H2'; HomePro = '2027-10-12'; Enterprise = '2028-10-10' }
        @{ Build = 28000; Version = '26H1'; HomePro = '2028-03-14'; Enterprise = '2029-03-13' }
        @{ Build = 26300; Version = '26H2'; HomePro = '2028-10-10'; Enterprise = '2029-10-09' }
    )

    # What no module may do. Every change is checked against this before it is made (src\Validation\Guard.ps1).
    # Patterns are case-insensitive regular expressions.
    Guard = @{
        # Disabling any of these breaks FACEIT AC, Steam/VAC, boot, logon, audio, network, Windows Update or Core Isolation.
        ProtectedServices = @(
            'FACEIT', 'FACEITService', 'Steam Client Service',
            'RpcSs', 'RpcEptMapper', 'DcomLaunch', 'BrokerInfrastructure', 'LSM', 'SamSs', 'ProfSvc',
            'UserManager', 'StateRepository', 'CoreMessagingRegistrar', 'PlugPlay', 'Power', 'EventLog',
            'EventSystem', 'SENS', 'SystemEventsBroker', 'TimeBrokerSvc', 'Schedule', 'Winmgmt',
            'Appinfo', 'AppXSvc', 'ClipSVC', 'AppReadiness', 'AppIDSvc', 'CryptSvc', 'KeyIso',
            'Dhcp', 'Dnscache', 'nsi', 'NlaSvc', 'netprofm', 'Wcmsvc', 'BFE', 'mpssvc',
            'LanmanWorkstation', 'WinHttpAutoProxySvc', 'Audiosrv', 'AudioEndpointBuilder', 'MMCSS',
            'TextInputManagementService', 'TabletInputService', 'camsvc', 'CaptureService',
            'DispBrokerDesktopSvc', 'DisplayEnhancementService', 'FontCache', 'DeviceInstall', 'DsmSvc',
            'DevQueryBroker', 'hidserv', 'gpsvc', 'msiserver', 'TrustedInstaller', 'wuauserv', 'UsoSvc',
            'WaaSMedicSvc', 'BITS', 'uhssvc', 'W32Time', 'TBS', 'SecurityHealthService', 'wscsvc',
            'WinDefend', 'WdNisSvc', 'Sense', 'MDCoreSvc', 'SgrmBroker', 'HvHost', 'vmcompute',
            'AarSvc', 'CredentialEnrollmentManagerUserSvc', 'UdkUserSvc', 'WpnService', 'WpnUserService',
            'TokenBroker', 'wlidsvc', 'NgcSvc', 'NgcCtnrSvc', 'WbioSrvc', 'Themes', 'DoSvc',
            'InstallService', 'VaultSvc', 'StorSvc', 'webthreatdefsvc', 'webthreatdefusersvc',
            # PPPoE / dial-up internet (common for DSL/fibre worldwide) needs the RAS + telephony chain
            'RasMan', 'RasAuto', 'SstpSvc', 'TapiSrv',
            # Taskbar calendar flyout, Start and Settings read user data through these
            'UnistoreSvc', 'UserDataSvc'
        )
        ProtectedServicePatterns = @('^FACEIT', '^Steam', '^vgk?c?$', '^nv', '^amd', '^igfx')
        # Matched against path\name.
        ForbiddenRegistry = @(
            '\\Control\\(DeviceGuard|SecureBoot|CI|Lsa|SafeBoot|IntegrityServices|Tpm)(\\|$)'
            '\\Policies\\Microsoft\\(Windows\\DeviceGuard|Windows Defender|FVE|TPM)(\\|$)'
            '\\Microsoft\\(Windows Defender|Windows Defender Security Center|SystemCertificates|EnterpriseCertificates)(\\|$)'
            '\\Session Manager\\(kernel|Memory Management)\\(MitigationOptions|FeatureSettings|MoveImages)'
            '\\(NoAutoUpdate|AUOptions|DisableWindowsUpdateAccess|DoNotConnectToWindowsUpdateInternetLocations|DisableAntiSpyware|DisableRealtimeMonitoring|VulnerableDriverBlocklistEnable|EnableLUA)$'
            '\\Image File Execution Options\\'
            '\\Services\\(FACEIT|Steam|WinDefend|TPM|TBS|wuauserv|CryptSvc|W32Time|BFE|mpssvc)[^\\]*\\'
        )
        ForbiddenTasks = @('FACEIT', 'Steam', '\\Windows Defender\\', '\\WindowsUpdate\\', '\\UpdateOrchestrator\\', '\\WaaSMedic\\', '\\Defrag\\', '\\TPM\\', '\\PI\\', '\\CertificateServicesClient\\', '\\Time Synchronization\\', '\\SystemRestore\\', '\\Servicing\\', '\\EDP\\')
        AllowedFeatures = @('Recall')
        BlockedTypes = @()
        # Never removed, even if a list names them (wildcards).
        ProtectedApps = @(
            'Microsoft.VCLibs*', 'Microsoft.UI.Xaml*', 'Microsoft.NET.*', 'Microsoft.WindowsAppRuntime*',
            'Microsoft.DesktopAppInstaller', 'Microsoft.WindowsStore', 'Microsoft.StorePurchaseApp',
            'Microsoft.SecHealthUI', 'windows.immersivecontrolpanel', 'Microsoft.Windows.ShellExperienceHost',
            'Microsoft.Windows.StartMenuExperienceHost', 'MicrosoftWindows.Client.CBS', 'MicrosoftWindows.Client.Core',
            'Microsoft.AAD.BrokerPlugin', 'Microsoft.AccountsControl', 'Microsoft.LockApp', '*Extension',
            'NVIDIACorp.*', 'AdvancedMicroDevicesInc*', 'RealtekSemiconductorCorp.*'
        )
    }
}
