# Services that are disabled (Start = 4) by profile, and how every service is classified in the report.
# Missing services are skipped. The FACEIT guard refuses any name in modules\FACEIT\FACEIT.psd1 > ProtectedServices,
# whatever this file says. A service also stays when another service that stays enabled depends on it.
#
# Microsoft's own guidance per service (OK to disable / Don't disable / No guidance), the main source of this file:
#   https://learn.microsoft.com/windows/iot/iot-enterprise/optimize/services
# Where a list below goes further than that page, the comment says so.
@{
    Safe = @{
        # Most of these are start-on-demand and not running anyway: they save little, they just cannot be started any more.
        Services = @(
            # Telemetry, compatibility pop-ups, recommended troubleshooting, store demo, Insider, AI components host (24H2+)
            'DiagTrack', 'dmwappushservice', 'PcaSvc', 'TroubleshootingSvc', 'RetailDemo', 'wisvc', 'WSAIFabricSvc',
            # Xbox network services. They stay while Xbox app games are installed, see InUse. XboxGipSvc is in Groups.
            'XblAuthManager', 'XblGameSave', 'XboxNetApiSvc',
            # Remote access / sharing / legacy network: a smaller attack surface, not FPS. Microsoft lists RemoteRegistry, WinRM and
            # the Remote Desktop services as "Don't disable" because companies manage PCs with them. A gaming PC is not managed;
            # Remote Desktop and shared folders stay when they are in use, see InUse.
            'RemoteRegistry', 'SessionEnv', 'TermService', 'UmRdpService',
            'WinRM', 'RpcLocator', 'SharedAccess', 'iphlpsvc', 'lmhosts', 'LanmanServer',
            'WebClient', 'FDResPub', 'SSDPSRV', 'upnphost', 'lltdsvc',
            'PeerDistSvc', 'p2psvc', 'p2pimsvc', 'PNRPsvc', 'PNRPAutoReg', 'NcdAutoSetup', 'NcaSvc',
            'CscService', 'workfolderssvc', 'TrkWks', 'MSiSCSI', 'SNMPTrap', 'ALG', 'icssvc', 'WMPNetworkSvc',
            # Maps / phone / wallet
            'MapsBroker', 'PhoneSvc', 'SmsRouter', 'WalletService', 'SEMgrSvc',
            # Business deployment and other services a gaming PC does not use
            'AxInstSV', 'AppMgmt', 'EntAppSvc', 'autotimesvc', 'NaturalAuthentication', 'PushToInstall'
        )

        # Per-user service templates: Start = 4 and UserServiceFlags = 0 stop the per-logon copy
        # (<name>_xxxxx) from being created at all.
        # https://learn.microsoft.com/windows/application-management/per-user-services-in-windows
        UserServices = @('OneSyncSvc', 'PimIndexMaintenanceSvc', 'MessagingService')

        # Hardware-dependent groups. Each one is disabled only when its Detect test says the PC
        # does not need it. If a test cannot run, the group is kept. -KeepPrinter / -KeepBluetooth / -KeepWifi
        # force a group on.
        #   Printer    a real (non-PDF/XPS) printer is installed
        #   Bluetooth  the PC has a Bluetooth radio, or a Bluetooth device is paired
        #   Wifi       the PC has a wireless adapter, or it is a laptop
        #   Laptop     a battery exists (sensors drive auto-brightness / rotation)
        #   Touch      a touch screen or pen digitizer exists
        #   DualCcdX3D a Ryzen 9 X3D whose V-Cache sits on one of two dies: Windows needs Game Bar to pick the right one
        #   Hdd        Windows is on a spinning disk (SysMain prefetch helps there)
        #   Domain     the PC is joined to a work/school domain
        Groups = @(
            # fdPHost finds network printers. The last three are the 24H2+ helpers of the spooler (IPP and Universal Print printers)
            @{ Name = 'Printing'; Detect = 'Printer'; Services = @('Spooler', 'PrintNotify', 'Fax', 'fdPHost', 'PrintDeviceConfigurationService', 'PrintScanBrokerService', 'McpManagementService'); UserServices = @('PrintWorkflowUserSvc') }
            @{ Name = 'Bluetooth';       Detect = 'Bluetooth';  Services = @('bthserv', 'BTAGService', 'BthAvctpSvc'); UserServices = @('BluetoothUserService', 'DeviceAssociationBrokerSvc') }
            # McmSvc (24H2+, mobile broadband) depends on wlpasvc and WwanSvc
            @{ Name = 'Wi-Fi / WWAN';    Detect = 'Wifi';       Services = @('WlanSvc', 'WwanSvc', 'wlpasvc', 'McmSvc', 'WFDSConMgrSvc', 'wcncsvc'); UserServices = @() }
            @{ Name = 'Laptop sensors'; Detect = 'Laptop'; Services = @('SensorService', 'SensrSvc', 'SensorDataService'); UserServices = @() }
            @{ Name = 'Touch / pen';     Detect = 'Touch';      Services = @(); UserServices = @('PenService') }
            @{ Name = 'Game Bar recording'; Detect = 'DualCcdX3D'; Services = @(); UserServices = @('BcastDVRUserService') }
            @{ Name = 'Domain logon';    Detect = 'Domain';     Services = @('Netlogon'); UserServices = @() }
        )
    }
    Aggressive = @{
        Services = @(
            'WSearch',                                                # Start menu, Explorer and Outlook search get slow or incomplete
            'WerSvc', 'wercplsupport',                                # no crash reports when CS2 or a driver crashes (Microsoft: "Don't disable", for that reason)
            'CDPSvc',                                                 # Night light, Phone Link, nearby sharing
            'lfsvc',                                                  # no Find my device, no automatic time zone, weather and maps ask for a place
            'ShellHWDetection',                                       # AutoPlay: no window when a USB drive or camera is connected; open it in Explorer
            # Telemetry that PC makers install, each in a process of its own. Not their drivers, hotkeys or fan control
            'ESRV_SVC_QUEENCREEK', 'USER_ESRV_SVC_QUEENCREEK', 'SystemUsageReportSvc_QUEENCREEK', 'IntelTelemetryAgent', 'IntelCollectorService',   # Intel Computing Improvement Program
            'HpTouchpointAnalyticsService',                           # HP
            'DDVDataCollector', 'DDVRulesProcessor', 'DDVCollectorSvcApi',   # Dell Data Vault: SupportAssist loses its history
            'wuqisvc'                                                 # usage and quality insights (24H2+): Windows cannot use them to repair or personalise itself
        )
        UserServices = @(
            'CDPUserSvc',                                             # with CDPSvc
            'cbdhsvc',                                                # clipboard history (Win+V)
            'NPSMSvc',                                                # "now playing" panel for media keys
            'P9RdrService',                                           # Linux files from WSL in Explorer
            'CloudBackupRestoreSvc'                                   # Windows Backup: apps and settings are not saved to your Microsoft account
        )
        Groups = @(
            # Off: Windows does not preload programs any more, so their first start can be slower. Microsoft: "Don't disable"
            @{ Name = 'SysMain (HDD)';         Detect = 'Hdd';       Services = @('SysMain'); UserServices = @() }
            # Off: Windows does not collect performance traces to tune itself (24H2+)
            @{ Name = 'Windows health (laptop)'; Detect = 'Laptop';  Services = @('whesvc'); UserServices = @() }
        )
    }
    Extreme = @{
        Services = @(
            'DPS', 'WdiServiceHost', 'WdiSystemHost',                 # network/audio troubleshooters, boot time record, SRUM app history. Microsoft: "Don't disable"
            'NcbService'                                              # Store apps get no live connection: chat and mail apps from the Store miss messages while closed
        )
        Registry = @(
            # svchost grouping: on two PCs that were looked at, 87 and 92 svchost.exe would become about 45. Fewer processes, NOT more FPS: services share a process
            # again, so one crash takes several down and they are less isolated from each other.
            @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control'; Name = 'SvcHostSplitThresholdInKB'; Kind = 'DWord'; Value = 0xFFFFFFFF }
        )
    }
    # Changed by older versions, Restore still accepts them. They start on demand, so switching them off saved nothing, and each
    # one could break something that is not connected at the moment.
    Retired = @{
        Services     = @(
            'dot3svc',                                                # wired networks with a sign-in (802.1X: dorms, campus)
            'IpxlatCfgSvc',                                           # IPv4 on networks that only have IPv6
            'StiSvc', 'WiaRpc',                                       # scanners and cameras, also without a printer
            'XboxGipSvc',                                             # Xbox controllers plugged in later
            'ScDeviceEnum', 'SCardSvr', 'SCPolicySvc', 'CertPropSvc'  # smart cards and e-signature sticks
        )
        UserServices = @('DevicePickerUserSvc', 'DevicesFlowUserSvc') # connecting to screens and speakers, not only over Bluetooth
    }

    # Kept although a list above names them, because something on this PC shows they are used. If a check cannot run, they stay.
    # MaxTier: from the next tier on they are switched off anyway.
    InUse = @(
        @{ Check = 'Shares';        Why = 'this PC shares a folder or printer'; Services = @('LanmanServer') }
        @{ Check = 'RemoteDesktop'; Why = 'Remote Desktop is switched on';      Services = @('TermService', 'UmRdpService', 'SessionEnv') }
        # Company management uses these, and Microsoft lists most of them as "Don't disable" for that reason.
        @{ Check = 'Managed';       Why = 'an organisation manages this PC';    Services = @('dmwappushservice', 'RemoteRegistry', 'WinRM', 'TermService', 'UmRdpService', 'SessionEnv',
                'AppMgmt', 'EntAppSvc', 'PushToInstall', 'NcaSvc', 'PeerDistSvc', 'CscService', 'workfolderssvc') }
        @{ Check = 'XboxGames';     Why = 'Xbox app games are installed';       Services = @('XblAuthManager', 'XblGameSave', 'XboxNetApiSvc', 'iphlpsvc'); MaxTier = 'Safe' }   # iphlpsvc: Teredo, for party chat and multiplayer
        @{ Check = 'PortProxy';     Why = 'port forwarding (netsh portproxy) is set up'; Services = @('iphlpsvc') }
        # Memory compression is reported to stop with SysMain. Microsoft documents neither that nor the opposite, so a PC that
        # may have to use the page file keeps it.
        @{ Check = 'LowMemory';     Why = 'less than 16 GB RAM'; Services = @('SysMain') }
    )

    # Dependencies that the services do not declare. While Dependent is enabled, Needs stays enabled.
    HiddenDependencies = @(
        # "ICS is a required component of WSL 2. The ICS service is used by the Host Network Service"
        # https://learn.microsoft.com/windows/wsl/troubleshooting . The same network serves Windows Sandbox and Docker.
        @{ Dependent = 'hns'; Needs = @('SharedAccess') }
        # "Set time zone automatically" finds the place through the location service. Off (Start = 4) unless you switched it on.
        @{ Dependent = 'tzautoupdate'; Needs = @('lfsvc') }
    )

    # Classification of services that no list above names. Wildcards are allowed. What is in none of these is Essential when
    # the guard protects it, and Unknown otherwise: never touched. Names in the lists above are Unnecessary (Safe), Optional
    # (Aggressive), Experimental (Extreme) or HardwareDependent (Groups).
    Categories = @{
        SecurityCritical = @(
            'WinDefend', 'WdNisSvc', 'Sense', 'MDCoreSvc', 'SecurityHealthService', 'wscsvc', 'SgrmBroker', 'webthreatdefsvc', 'webthreatdefusersvc',
            'wuauserv', 'UsoSvc', 'WaaSMedicSvc', 'BITS', 'uhssvc', 'DoSvc', 'TrustedInstaller', 'hpatchmon', 'wuappupsvc', 'mpssvc', 'BFE', 'CryptSvc', 'KeyIso',
            'SamSs', 'VaultSvc', 'TBS', 'PlutonQcService', 'HvHost', 'AppIDSvc', 'BDESVC', 'EFS', 'NgcSvc', 'NgcCtnrSvc', 'WbioSrvc', 'LocalKdc', 'W32Time',
            'edgeupdate', 'edgeupdatem', 'MicrosoftEdgeElevationService', 'PolicyAgent', 'IKEEXT', 'ZTHELPER'
        )
        Gaming = @('FACEIT*', 'Steam*', 'GameInputSvc', 'GamingServices', 'GamingServicesNet', 'GraphicsPerfSvc', 'WarpJITSvc', 'vgc', 'vgk', 'EasyAntiCheat*', 'BEService')
        HardwareDependent = @(
            'NVDisplay*', 'nvagent', 'NvContainer*', 'NVWMI', 'AMD *', 'amd*', 'igfx*', 'igcc*', 'cphs', 'cplspcon', 'IntelAudioService', 'RtkAudio*', 'esifsvc',
            'dot3svc', 'StiSvc', 'WiaRpc', 'XboxGipSvc', 'ScDeviceEnum', 'SCardSvr', 'SCPolicySvc', 'CertPropSvc',
            'RmSvc', 'DeviceAssociationService', 'FrameServer', 'FrameServerMonitor', 'WPDBusEnum', 'midisrv', 'ApxSvc', 'DisplayEnhancementService',
            'vmic*', 'vmcompute', 'hns', 'TieringEngineService', 'smphost', 'StorSvc', 'refsdedupsvc'
        )
        # Windows needs these for installing, starting, storing or repairing something.
        Essential = @(
            'COMSysApp', 'defragsvc', 'DsSvc', 'EapHost', 'embeddedmode', 'fhsvc', 'KtmRm', 'LicenseManager', 'LxpSvc', 'MSDTC', 'Netman',
            'NetSetupSvc', 'pla', 'PerfHost', 'SDRSVC', 'seclogon', 'sppsvc', 'svsvc', 'swprv', 'vds', 'VSS', 'wbengine', 'wmiApSrv', 'DusmSvc', 'ConsentUxUserSvc',
            'ADPSvc', 'InventorySvc', 'WManSvc', 'diagsvc', 'IsolationSession', 'IsoSessionCore'
        )
        # Useful to some people, off or idle unless used: left as they are, switching them off gains nothing.
        Optional = @(
            'IpxlatCfgSvc', 'DevicePickerUserSvc', 'DevicesFlowUserSvc', 'WpcMonSvc', 'QWAVE', 'AssignedAccessManagerSvc', 'diagnosticshub.standardcollector.service', 'Wecsvc', 'WEPHOSTSVC', 'cloudidsvc', 'dcsvc', 'DmEnrollmentSvc',
            'AppVClient', 'UevAgentService', 'shpamsvc', 'ssh-agent', 'sshd', 'tzautoupdate', 'RemoteAccess', 'NetTcpPortSharing', 'MsKeyboardFilter', 'DialogBlockingService'
        )
    }
}
