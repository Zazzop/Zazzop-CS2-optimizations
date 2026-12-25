# Services that are disabled (Start = 4) by profile. Missing services are skipped. The FACEIT guard refuses any name in
# modules\FACEIT\FACEIT.psd1 > ProtectedServices, whatever this file says.
@{
    Safe = @{
        # Most of these are start-on-demand and not running anyway: they save little, they just cannot be started any more.
        Services = @(
            # Telemetry / compatibility / store demo / Insider
            'DiagTrack', 'dmwappushservice', 'PcaSvc', 'TroubleshootingSvc', 'RetailDemo', 'wisvc', 'WSAIFabricSvc',
            # Xbox network services (CS2 does not use them; XboxGipSvc is in Groups for Xbox pads)
            'XblAuthManager', 'XblGameSave', 'XboxNetApiSvc',
            # Remote access / sharing / legacy network: a smaller attack surface, not FPS
            'RemoteRegistry', 'SessionEnv', 'TermService', 'UmRdpService',
            'WinRM', 'RpcLocator', 'SharedAccess', 'iphlpsvc', 'IpxlatCfgSvc', 'lmhosts', 'LanmanServer',
            'WebClient', 'fdPHost', 'FDResPub', 'SSDPSRV', 'upnphost', 'lltdsvc',
            'PeerDistSvc', 'p2psvc', 'p2pimsvc', 'PNRPsvc', 'PNRPAutoReg', 'NcdAutoSetup', 'NcaSvc',
            'CscService', 'workfolderssvc', 'TrkWks', 'MSiSCSI', 'SNMPTrap', 'ALG', 'icssvc', 'WMPNetworkSvc',
            # Maps / location / phone / wallet
            'MapsBroker', 'lfsvc', 'PhoneSvc', 'SmsRouter', 'WalletService', 'SEMgrSvc',
            # Business deployment and other services a gaming PC does not use
            'AxInstSV', 'AppMgmt', 'EntAppSvc', 'autotimesvc', 'NaturalAuthentication', 'PushToInstall'
        )

        # Per-user service templates: Start = 4 and UserServiceFlags = 0 stop the per-logon copy
        # (<name>_xxxxx) from being created at all.
        UserServices = @('OneSyncSvc', 'PimIndexMaintenanceSvc', 'MessagingService')

        # Hardware-dependent groups. Each one is disabled only when its Detect test says the PC
        # does not need it. If a test cannot run, the group is kept. -KeepPrinter / -KeepBluetooth / -KeepWifi
        # force a group on.
        #   Printer    a real (non-PDF/XPS) printer is installed
        #   Bluetooth  the PC has a Bluetooth radio, or a Bluetooth device is paired
        #   Wifi       the PC has a wireless adapter, or it is a laptop
        #   Laptop     a battery exists (sensors drive auto-brightness / rotation)
        #   Touch      a touch screen or pen digitizer exists
        #   XboxPad    an Xbox controller or wireless adapter is connected
        #   DualCcdX3D a Ryzen 9 X3D whose V-Cache sits on one of two dies: Windows needs Game Bar to pick the right one
        #   Hdd        Windows is on a spinning disk (SysMain prefetch helps there)
        #   SmartCard  a smart card reader or security key is connected
        #   Domain     the PC is joined to a work/school domain
        Groups = @(
            @{ Name = 'Printing';        Detect = 'Printer';    Services = @('Spooler', 'PrintNotify', 'Fax', 'stisvc', 'WiaRpc'); UserServices = @('PrintWorkflowUserSvc') }
            @{ Name = 'Bluetooth';       Detect = 'Bluetooth';  Services = @('bthserv', 'BTAGService', 'BthAvctpSvc'); UserServices = @('BluetoothUserService', 'DeviceAssociationBrokerSvc', 'DevicePickerUserSvc', 'DevicesFlowUserSvc', 'ConsentUxUserSvc') }
            @{ Name = 'Wi-Fi / WWAN';    Detect = 'Wifi';       Services = @('WlanSvc', 'WwanSvc', 'dot3svc', 'wlpasvc', 'WFDSConMgrSvc', 'wcncsvc'); UserServices = @() }
            @{ Name = 'Laptop sensors';  Detect = 'Laptop';     Services = @('SensorService', 'SensrSvc', 'SensorDataService'); UserServices = @() }
            @{ Name = 'Touch / pen';     Detect = 'Touch';      Services = @(); UserServices = @('PenService') }
            @{ Name = 'Xbox controller'; Detect = 'XboxPad';    Services = @('XboxGipSvc'); UserServices = @() }
            @{ Name = 'Game Bar recording'; Detect = 'DualCcdX3D'; Services = @(); UserServices = @('BcastDVRUserService') }
            @{ Name = 'Domain logon';    Detect = 'Domain';     Services = @('Netlogon'); UserServices = @() }
        )
    }
    Aggressive = @{
        Services = @(
            'WSearch',                                                # Start menu, Explorer and Outlook search get slow or incomplete
            'WerSvc', 'wercplsupport',                                # no crash reports when CS2 or a driver crashes
            'CDPSvc'                                                  # Night light, Phone Link, nearby sharing
        )
        UserServices = @(
            'CDPUserSvc',                                             # with CDPSvc
            'cbdhsvc',                                                # clipboard history (Win+V)
            'NPSMSvc',                                                # "now playing" panel for media keys
            'P9RdrService'                                            # Linux files from WSL in Explorer
        )
        Groups = @(
            @{ Name = 'SysMain (HDD)';         Detect = 'Hdd';       Services = @('SysMain'); UserServices = @() }
            @{ Name = 'Smart card';            Detect = 'SmartCard'; Services = @('ScDeviceEnum', 'SCardSvr', 'SCPolicySvc', 'CertPropSvc'); UserServices = @() }
            @{ Name = 'Windows health (laptop)'; Detect = 'Laptop';  Services = @('whesvc'); UserServices = @() }
        )
    }
    Extreme = @{
        Services = @(
            'DPS', 'WdiServiceHost', 'WdiSystemHost'                  # network/audio troubleshooters, boot time record
        )
        Registry = @(
            # svchost grouping: ~70 svchost.exe become ~20. Fewer processes, NOT more FPS: services share a process
            # again, so one crash takes several down and they are less isolated from each other.
            @{ Path = 'HKLM:\SYSTEM\CurrentControlSet\Control'; Name = 'SvcHostSplitThresholdInKB'; Kind = 'DWord'; Value = 0xFFFFFFFF }
        )
    }
    Retired = @{}
}
