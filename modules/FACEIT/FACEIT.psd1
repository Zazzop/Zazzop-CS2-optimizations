# FACEIT compatibility rules: what is checked, and what no module may change. Update this file when the requirements
# change; no code needs to change. Try an edited copy first: scripts\FaceitCheck.ps1 -RequirementsFile <file>
# This project is not affiliated with FACEIT, and FACEIT has not reviewed or approved it.
@{
    # When the rules below were last reviewed (from quotes of the FACEIT articles in search results: the site refuses automated reading).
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

    # The Windows versions FACEIT accepts. Windows 10 needs Extended Security Updates from EsuFrom and stops being
    # accepted after October 2027. https://support.faceit.com/hc/en-us/articles/23117181142556
    Windows = @{ MinBuild = 19045; EsuFrom = '2026-10-14'; Windows11From = '2027-11-01' }

    # What Get-CsFaceitChecks looks at.
    #   Level     required      not met = fail
    #             rollout       FACEIT asks more and more players for it: not met = warn. Change it to required when all need it.
    #             recommended   not met = warn
    #   Source    the article the entry is based on.
    #   Confirmed $true when FACEIT itself states this requirement. $false: this project's own caution, or Microsoft's advice.
    #   Reviewed  when the source was last looked at. support.faceit.com refuses automated reading, so on this date the
    #             FACEIT articles were read as quoted by a search index, not on the page itself. See docs\FACEIT_COMPATIBILITY.md.
    #   Services  the services this entry covers. Optional: fine when they are not installed.
    Requirements = @(
        @{ Id = 'windows-version'; Title = 'Windows support'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'build number and edition, compared with Windows and WindowsSupport in this file'
            Source = 'https://support.faceit.com/hc/en-us/articles/23117181142556' }
        @{ Id = 'windows-insider'; Title = 'Windows Insider'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'the Insider channel in the registry'
            Source = 'https://support.faceit.com/hc/en-us/articles/360015781019' }
        @{ Id = 'uefi'; Title = 'UEFI'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'GetFirmwareType. Secure Boot exists only with UEFI'
            Source = 'https://support.faceit.com/hc/en-us/articles/4406281700370' }
        @{ Id = 'secure-boot'; Title = 'Secure Boot'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'Confirm-SecureBootUEFI, or the state Windows keeps in the registry when not elevated'
            Source = 'https://support.faceit.com/hc/en-us/articles/4406281700370' }
        @{ Id = 'tpm'; Title = 'TPM'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'Tbsi_GetDeviceInfo: version 2.0'
            Source = 'https://support.faceit.com/hc/en-us/articles/4407006362002' }
        @{ Id = 'tpm-ready'; Title = 'TPM ready'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'Get-Tpm (administrator)'
            Source = 'https://support.faceit.com/hc/en-us/articles/4407006362002' }
        @{ Id = 'vbs'; Title = 'VBS'; Level = 'rollout'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'Win32_DeviceGuard: VirtualizationBasedSecurityStatus is 2 (running)'
            Source = 'https://support.faceit.com/hc/en-us/articles/23117181142556' }
        @{ Id = 'iommu'; Title = 'IOMMU / DMA protection'; Level = 'rollout'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'Win32_DeviceGuard: AvailableSecurityProperties holds 3 (DMA protection is available)'
            Source = 'https://support.faceit.com/hc/en-us/articles/19590307650588' }
        @{ Id = 'hvci'; Title = 'Memory Integrity (HVCI)'; Level = 'rollout'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'Win32_DeviceGuard: SecurityServicesRunning holds 2, or the code integrity options of the kernel'
            Source = 'https://support.faceit.com/hc/en-us/articles/8546882512284' }
        @{ Id = 'core-isolation-next'; Title = 'Core isolation after a restart'; Level = 'recommended'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'VBS or HVCI is running although the registry says off, so a later start may lose it'
            Source = 'https://learn.microsoft.com/windows/security/hardware-security/enable-virtualization-based-protection-of-code-integrity' }
        @{ Id = 'hypervisor'; Title = 'bcdedit hypervisorlaunchtype'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'options of this start, and bcdedit for the next one (administrator)'
            Source = 'https://support.faceit.com/hc/en-us/articles/23117181142556' }
        @{ Id = 'testsigning'; Title = 'bcdedit testsigning'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'code integrity options of the kernel, options of this start, bcdedit (administrator)'
            Source = 'https://support.faceit.com/hc/en-us/articles/360017243239' }
        @{ Id = 'nointegritychecks'; Title = 'bcdedit nointegritychecks'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'options of this start, and bcdedit for the next one (administrator)'
            Source = 'https://learn.microsoft.com/windows-hardware/drivers/devtest/bcdedit--set' }
        @{ Id = 'debug'; Title = 'bcdedit debug'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'options of this start, and bcdedit for the next one (administrator)'
            Source = 'https://learn.microsoft.com/windows-hardware/drivers/devtest/bcdedit--debug' }
        @{ Id = 'dep'; Title = 'DEP (nx)'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'Win32_OperatingSystem, options of this start, bcdedit for the next one (administrator)'
            Source = 'https://support.faceit.com/hc/en-us/articles/360017192040' }
        @{ Id = 'driver-signing'; Title = 'Driver signature enforcement'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'code integrity options of the running kernel (NtQuerySystemInformation)'
            Source = 'https://learn.microsoft.com/windows/win32/api/winternl/nf-winternl-ntquerysysteminformation' }
        @{ Id = 'driver-blocklist'; Title = 'Vulnerable driver blocklist'; Level = 'recommended'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'Control\CI\Config\VulnerableDriverBlocklistEnable is not 0. FACEIT also blocks vulnerable drivers itself (article 360014237259)'
            Source = 'https://learn.microsoft.com/windows/security/application-security/application-control/app-control-for-business/design/microsoft-recommended-driver-block-rules' }
        @{ Id = 'update-services'; Title = 'Windows Update services'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'start type in the registry is not 4 (disabled)'
            Services = @('wuauserv', 'UsoSvc', 'BITS', 'WaaSMedicSvc', 'TrustedInstaller')
            Source = 'https://support.faceit.com/hc/en-us/articles/360014237719' }
        @{ Id = 'update-policy'; Title = 'Windows Update settings'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'no policy switches updates off, and they are not paused'
            Source = 'https://support.faceit.com/hc/en-us/articles/360014237719' }
        @{ Id = 'update-recent'; Title = 'Last Windows update'; Level = 'recommended'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'date of the newest installed update is at most MaxDays old. FACEIT does not publish a number of days'
            MaxDays = 60
            Source = 'https://support.faceit.com/hc/en-us/articles/360014237719' }
        @{ Id = 'update-restart'; Title = 'Windows Update restart'; Level = 'recommended'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'Windows Update is not waiting for a restart'
            Source = 'https://support.faceit.com/hc/en-us/articles/360014237719' }
        @{ Id = 'antivirus'; Title = 'Antivirus'; Level = 'recommended'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'WscGetSecurityProviderHealth: Defender or another antivirus is on'
            Source = 'https://learn.microsoft.com/windows/win32/api/wscapi/nf-wscapi-wscgetsecurityproviderhealth' }
        @{ Id = 'faceit-service'; Title = 'FACEIT service and driver'; Level = 'required'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'start type in the registry is not 4. FACEIT asks for Manual'
            Services = @('FACEITService', 'FACEIT'); Optional = $true
            Source = 'https://support.faceit.com/hc/en-us/articles/360014177880' }
        @{ Id = 'steam-service'; Title = 'Steam service'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'start type in the registry is not 4. Steam installs and repairs games and VAC through it'
            Services = @('Steam Client Service'); Optional = $true
            Source = 'https://help.steampowered.com/en/faqs/view/22C0-03D0-AE4B-04E8' }
        @{ Id = 'system-services'; Title = 'Security and time services'; Level = 'required'; Confirmed = $false; Reviewed = '2026-12-25'
            How = 'start type in the registry is not 4: signatures, clock, WMI, firewall, Security Center'
            Services = @('CryptSvc', 'W32Time', 'Winmgmt', 'BFE', 'mpssvc', 'wscsvc')
            Source = 'https://support.faceit.com/hc/en-us/articles/360014174740' }
        @{ Id = 'root-certificates'; Title = 'Root certificate updates'; Level = 'recommended'; Confirmed = $true; Reviewed = '2026-12-25'
            How = 'no policy switches the automatic update off (DisableRootAutoUpdate)'
            Source = 'https://support.faceit.com/hc/en-us/articles/360014174740' }
    )

    # What scripts\HealthCheck.ps1 looks at besides the list above.
    Health = @{
        # Always running on a healthy Windows 11.
        RunningServices = @('RpcSs', 'DcomLaunch', 'EventLog', 'ProfSvc', 'PlugPlay', 'Power', 'Schedule', 'SamSs', 'CoreMessagingRegistrar',
            'Winmgmt', 'CryptSvc', 'BFE', 'mpssvc', 'Dnscache', 'nsi', 'Audiosrv', 'AudioEndpointBuilder')
        # Events of the System log since the last start. Levels: 1 critical, 2 error, 3 warning.
        Events = @(
            @{ Provider = 'Microsoft-Windows-WHEA-Logger'; Levels = @(1, 2, 3); Meaning = 'hardware errors: unstable CPU, RAM or PCIe, often from an overclock' }
            @{ Provider = 'Display'; Levels = @(2, 3); Meaning = 'the graphics driver stopped and was restarted' }
            @{ Provider = 'disk'; Levels = @(1, 2, 3); Meaning = 'a drive reported errors' }
            @{ Provider = 'Microsoft-Windows-Ntfs'; Levels = @(1, 2); Meaning = 'file system errors' }
            @{ Provider = 'Microsoft-Windows-Kernel-Power'; Levels = @(1); Meaning = 'the last session ended without a clean shutdown' }
            @{ Provider = 'Service Control Manager'; Levels = @(1, 2); Meaning = 'services that did not start or crashed' }
        )
        MinFreeGB = 10
    }

    # What no module may do. Every change is checked against this before it is made (src\Validation\Guard.ps1).
    # Patterns are case-insensitive regular expressions.
    Guard = @{
        # The kinds of changes that exist. A change of any other type is blocked until it is added here and the guard has
        # a rule for it, or somebody has decided that it needs none. BlockedTypes wins over AllowedTypes.
        AllowedTypes = @('Registry', 'Services', 'Tasks', 'Features', 'Capabilities', 'NicProps', 'NicPower', 'NicBindings', 'QosPolicies',
            'Defender', 'NicDns', 'TcpSettings', 'TcpRegistry', 'PowerPlans', 'PowerValues', 'PowerActive')
        BlockedTypes = @()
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
            'UnistoreSvc', 'UserDataSvc',
            # Restore points and backups, BitLocker, activation, 802.1X and Wi-Fi sign-in, device pairing
            'VSS', 'swprv', 'SDRSVC', 'wbengine', 'BDESVC', 'EFS', 'sppsvc', 'Eaphost', 'DeviceAssociationService'
        )
        ProtectedServicePatterns = @('^FACEIT', '^Steam', '^vg[ck]$', '^EasyAntiCheat', '^BEService', '^BEDaisy', '^nv', '^amd', '^igfx')
        # Drivers may never be disabled. The guard sees that from the registry; these are named so that it also holds on a PC
        # where the entry cannot be read. Storage, file system, network, input, USB, graphics, crypto, Defender, TPM.
        ProtectedDrivers = @(
            'ACPI', 'pci', 'disk', 'partmgr', 'volmgr', 'volsnap', 'mountmgr', 'storahci', 'stornvme', 'iaStor*', 'Ntfs', 'FltMgr', 'fvevol',
            'Tcpip', 'Tcpip6', 'AFD', 'NDIS', 'NetBT', 'nsiproxy', 'HTTP', 'WFPLWFS', 'KSecDD', 'KSecPkg', 'CNG', 'CI', 'Tpm', 'hvservice', 'vmbus',
            'WdFilter', 'WdBoot', 'WdNisDrv', 'mssecflt', 'SgrmAgent', 'HidUsb', 'kbdclass', 'kbdhid', 'mouclass', 'mouhid', 'USBXHCI', 'USBHUB3',
            'DXGKrnl', 'BasicDisplay', 'HDAudBus', 'usbaudio*', 'ksthunk', 'intelppm', 'amdppm', 'Wof', 'bindflt', 'vgk'
        )
        # Matched against path\name, written as HKLM:\... or HKCU:\..., without WOW6432Node. Only HKLM:\SOFTWARE,
        # HKLM:\SYSTEM\CurrentControlSet and HKCU can be written at all. Services keys have their own rules in Guard.ps1.
        ForbiddenRegistry = @(
            # Core isolation, Secure Boot, code integrity, logon, safe mode, DMA protection, TLS, system files, hypervisor
            '\\Control\\(DeviceGuard|SecureBoot|CI|Lsa|LsaExtensionConfig|SafeBoot|IntegrityServices|Tpm|DmaSecurity|SecurityProviders|Cryptography|BitLocker|FeatureManagement|hivelist|ServiceGroupOrder|GroupOrderList|BootVerificationProgram)(\\|$)'
            '\\Policies\\Microsoft\\(Windows\\DeviceGuard|Windows\\Kernel DMA Protection|Windows Defender|FVE|TPM|WindowsFirewall|Cryptography|Windows NT\\(Driver Signing|DNSClient\\DnsPolicyConfig|SystemRestore))(\\|$)'
            '\\Microsoft\\(Windows Defender|Windows Defender Security Center|Windows Security Health|Security Center|SystemCertificates|EnterpriseCertificates|Cryptography|Driver Signing|WindowsSelfHost)(\\|$)'
            '\\Windows NT\\CurrentVersion\\(Virtualization|Winlogon|Schedule|SystemRestore|SilentProcessExit)(\\|$)'
            # Mitigations, boot programs, known DLLs, page file
            '\\Session Manager\\(kernel|Memory Management)\\(MitigationOptions|MitigationAuditOptions|FeatureSettings|MoveImages|PagingFiles|ExistingPageFiles|DisableExceptionChainValidation|KernelSEHOPEnabled|ProtectionMode)'
            '\\Session Manager\\(BootExecute|SetupExecute|PlatformExecute|PendingFileRenameOperations|KnownDLLs|SubSystems|ProtectionMode|SafeDllSearchMode|CWDIllegalInDllSearch|AppCertDlls|Environment)'
            '\\Image File Execution Options\\'
            # Windows Update: no restarts in active hours and no drivers through quality updates, nothing else
            '\\WindowsUpdate\\(?!(ActiveHoursStart|ActiveHoursEnd|SetActiveHours)$)'
            '\\(NoAutoUpdate|AUOptions|DisableWindowsUpdateAccess|NoWindowsUpdate|DoNotConnectToWindowsUpdateInternetLocations)$'
            # User Account Control, SmartScreen, Defender, blocklist, certificates
            '\\CurrentVersion\\Policies\\System\\'
            '\\(EnableLUA|EnableSmartScreen|ShellSmartScreenLevel|SmartScreenEnabled|SaveZoneInformation|DisableAntiSpyware|DisableAntiVirus|DisableRealtimeMonitoring|VulnerableDriverBlocklistEnable|DisableRootAutoUpdate|DisableTaskMgr)$'
            # Drivers: DMA remapping (IOMMU), filters, switching devices off
            '\\(DMA Management|DmaRemappingCompatible|DmaRemappingOnHiberPath|RemappingSupported|RemappingFlags)(\\|$)'
            '\\(Enum|Control\\Class|Control\\DeviceClasses)\\.*\\(UpperFilters|LowerFilters|ConfigFlags|Service|ClassGUID)$'
            '\\Hardware Profiles\\'
            # Event logs that Defender and the kernel write to
            '\\WMI\\Autologger\\(Defender|EventLog)'
            # Programs that start by themselves, and code loaded into every process
            '\\CurrentVersion\\(Run|RunOnce|RunOnceEx|RunServices)\\'
            '\\(AppInit_DLLs|LoadAppInit_DLLs|RequireSignedAppInit_DLLs|ServiceDll|SymbolicLinkValue)$'
            '\\Command Processor\\AutoRun$'
            # FACEIT itself: its keys, compatibility flags for its programs, its start with Windows
            '^HK(LM|CU):\\SOFTWARE\\(Policies\\|Classes\\)?FACEIT'
            '\\FACEIT[^\\]*\\[^\\]+\.(exe|sys|dll)$'
            '\\(faceit|steam)[^\\]*\.exe$'
            '\\StartupApproved\\[^\\]+\\(FACEIT|SecurityHealth|Windows Defender)'
        )
        # Matched against the full path of the task.
        ForbiddenTasks = @('FACEIT', 'Steam', '\\Windows Defender\\', '\\WindowsUpdate\\', '\\UpdateOrchestrator\\', '\\WaaSMedic\\', '\\InstallService\\', '\\Defrag\\', '\\TPM\\', '\\PI\\', '\\CertificateServicesClient\\', '\\Time Synchronization\\', '\\Time Zone\\', '\\SystemRestore\\', '\\Servicing\\', '\\EDP\\', '\\ExploitGuard\\', '\\DeviceGuard', '\\BitLocker\\', '\\SoftwareProtectionPlatform\\', '\\TextServicesFramework\\', '\\Plug and Play\\', '\\Registry\\', '\\SecureBoot', 'Secure-Boot')
        # Exact names. Turning anything else off is blocked: Hyper-V and VBS parts, Defender and .NET are features too.
        AllowedFeatures = @('Recall')
        # Name before the "~~~~". Legacy tools that nothing else in Windows needs.
        AllowedCapabilities = @('App.StepsRecorder', 'App.Support.QuickAssist', 'Browser.InternetExplorer', 'MathRecognizer', 'Media.WindowsMediaPlayer',
            'Microsoft.Windows.WordPad', 'Print.Fax.Scan', 'XPS.Viewer', 'OneCoreUAP.OneSync', 'Hello.Face.18967', 'Hello.Face.20134')
        # The MAC address and what kind of device the adapter says it is. FACEIT must see the real hardware.
        ForbiddenNicKeywords = @('^NetworkAddress$', '^\*?(NdisDeviceType|IfType|MediaType|PhysicalMediaType|IfConnectorPresent|ConnectionType|DirectionType)$', 'DmaRemapping')
        # The internet itself, the firewall layer and Wi-Fi. Parts that are not from Windows (VPN, antivirus) are blocked in code.
        ForbiddenNicBindings = @('^ms_tcpip6?$', '^ms_wfplwf', '^ms_nativewifip$', '^ms_ndisuio$', '^ms_pppoe$', '^ms_vwifi$')
        AllowedQosPolicies = @('Zazzop-CS2')
        # Folders that may be excluded from Defender (full path). Only the game, and only when the user asks for it.
        AllowedExclusions = @('^[A-Z]:\\([^\\]+\\)*steamapps\\common\\Counter-Strike Global Offensive$')
        # Name servers this project may offer by name: Cloudflare, Google, Quad9 (each with and without filtering). The user can
        # still enter any other address.
        AllowedDns = @('1.1.1.1', '1.0.0.1', '1.1.1.2', '1.0.0.2', '2606:4700:4700::1111', '2606:4700:4700::1001', '2606:4700:4700::1112', '2606:4700:4700::1002',
            '8.8.8.8', '8.8.4.4', '2001:4860:4860::8888', '2001:4860:4860::8844',
            '9.9.9.9', '149.112.112.112', '9.9.9.10', '149.112.112.10', '2620:fe::fe', '2620:fe::9', '2620:fe::10', '2620:fe::fe:10')
        # Power settings no plan may contain: processor idle off, deepest idle state, most cores that may be unparked.
        # GUIDs from "powercfg /aliasesh".
        # The only power plan that may be created, written to or deleted: the one of this tool (modules\PowerPlan\PowerPlan.psd1).
        WritablePowerPlans = @('f68def3d-5921-4cc4-a535-9e824b43e1b1')
        ForbiddenPower = @('5d76a2ca-e8c0-402f-a133-2158492d58ad', '9943e905-9a30-4ec1-9b99-44dd3b76f7a2', 'ea062031-0e34-4ff1-9b6d-eb1059334028', 'ea062031-0e34-4ff1-9b6d-eb1059334029', 'IDLEDISABLE', 'IDLESTATEMAX', 'CPMAXCORES')
        # Never removed, even if a list names them (wildcards).
        ProtectedApps = @(
            'Microsoft.VCLibs*', 'Microsoft.UI.Xaml*', 'Microsoft.NET.*', 'Microsoft.WindowsAppRuntime*',
            'Microsoft.DesktopAppInstaller', 'Microsoft.WindowsStore', 'Microsoft.StorePurchaseApp',
            'Microsoft.SecHealthUI', 'windows.immersivecontrolpanel', 'Microsoft.Windows.ShellExperienceHost',
            'Microsoft.Windows.StartMenuExperienceHost', 'MicrosoftWindows.Client.CBS', 'MicrosoftWindows.Client.Core',
            'Microsoft.AAD.BrokerPlugin', 'Microsoft.Windows.Apprep.ChxApp', 'Microsoft.Windows.CloudExperienceHost', 'Microsoft.CredDialogHost', 'Microsoft.GamingServices',
            'Microsoft.AccountsControl', 'Microsoft.LockApp', '*Extension',
            'NVIDIACorp.*', 'AdvancedMicroDevicesInc*', 'RealtekSemiconductorCorp.*'
        )
    }
}
