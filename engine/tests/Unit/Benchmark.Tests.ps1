# Measurements: background load, frame time import and statistics, capture, reports. Run: tests\Invoke-Tests.ps1 -Path <this file>

BeforeAll {
    $root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
    Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
    InModuleScope ZazzopCS2 -Parameters @{ Dir = "$TestDrive\user" } { param($Dir) $script:UserDir = $Dir }   # never the real folder
    $v1 = 'Application,ProcessID,SwapChainAddress,Runtime,SyncInterval,PresentFlags,Dropped,TimeInSeconds,msInPresentAPI,msBetweenPresents'
    function New-File([string]$Name, [string[]]$Lines) { $f = Join-Path $TestDrive $Name; [IO.File]::WriteAllLines($f, $Lines); $f }
    function New-V1File([string]$Name, [double[]]$Ms) {
        New-File $Name (@($v1) + @($Ms | ForEach-Object { "cs2.exe,10,0xA,DXGI,0,0,0,1.5,0.1,$($_.ToString([Globalization.CultureInfo]::InvariantCulture))" }))
    }
    function Read-Frames([string]$File, [switch]$DisplayedOnly) {
        InModuleScope ZazzopCS2 -Parameters @{ F = $File; D = [bool]$DisplayedOnly } { param($F, $D) @(Read-CsFrameFile $F -DisplayedOnly:$D 6>$null) }
    }
    function Get-Output([scriptblock]$Run) { (& $Run 6>&1 | ForEach-Object { "$_" }) -join "`n" }
}

Describe 'Background load: clock, GPU, network' {
    It 'computes the clock from the raw counter and its base' {
        InModuleScope ZazzopCS2 {
            $a = [pscustomobject]@{ PercentProcessorPerformance = [uint64]1000; PercentProcessorPerformance_Base = [uint32]4294967290; ProcessorFrequency = 3000 }
            $b = [pscustomobject]@{ PercentProcessorPerformance = [uint64]3000; PercentProcessorPerformance_Base = [uint32]10; ProcessorFrequency = 3000 }
            $r = Measure-CsCpuClock $a $b   # the base started again from 0: 16 steps
            $r.PerfPct | Should -Be 125; $r.MHz | Should -Be 3750
            (Measure-CsCpuClock $null $b).MHz | Should -BeNullOrEmpty
        }
    }
    It 'adds up the processes of one GPU engine and takes the busiest engine' {
        InModuleScope ZazzopCS2 {
            function New-Engine($Name, $Used, $At) { [pscustomobject]@{ Name = $Name; UtilizationPercentage = [uint64]$Used; Timestamp_Sys100NS = [uint64]$At } }
            $a = @((New-Engine 'pid_1_luid_0x0_0x1_phys_0_eng_0_engtype_3D' 0 0), (New-Engine 'pid_2_luid_0x0_0x1_phys_0_eng_0_engtype_3D' 0 0), (New-Engine 'pid_1_luid_0x0_0x1_phys_0_eng_1_engtype_Copy' 0 0))
            $b = @((New-Engine 'pid_1_luid_0x0_0x1_phys_0_eng_0_engtype_3D' 100 1000), (New-Engine 'pid_2_luid_0x0_0x1_phys_0_eng_0_engtype_3D' 50 1000), (New-Engine 'pid_1_luid_0x0_0x1_phys_0_eng_1_engtype_Copy' 120 1000),
                (New-Engine 'pid_9_luid_0x0_0x1_phys_0_eng_0_engtype_3D' 900 1000))   # started in between: no first value
            Measure-CsGpuBusy $a $b | Should -Be 15
            Measure-CsGpuBusy $a $a | Should -BeNullOrEmpty
            Measure-CsGpuBusy $null $null | Should -BeNullOrEmpty
        }
    }
    It 'reads the GPU temperature, and nothing when there is none or the PC is a laptop' {
        InModuleScope ZazzopCS2 {
            ConvertFrom-CsGpuTemperature @('41', ' 55 ') | Should -Be 55
            ConvertFrom-CsGpuTemperature @('[N/A]') | Should -BeNullOrEmpty
            ConvertFrom-CsGpuTemperature @() | Should -BeNullOrEmpty
            Mock Test-Path { $true }; Mock Test-CsHardware { $true }; Mock Invoke-CsNative { '50' }
            Get-CsGpuTemperature | Should -BeNullOrEmpty
            Should -Invoke Invoke-CsNative -Times 0 -Exactly
            Mock Test-CsHardware { $false }
            Get-CsGpuTemperature | Should -Be 50
        }
    }
    It 'computes round trip, jitter and loss' {
        InModuleScope ZazzopCS2 {
            $r = Measure-CsPing @(1.0, 3.0, $null, 2.0)
            $r.Ms | Should -Be 2; $r.JitterMs | Should -Be 1.5; $r.LossPct | Should -Be 25
            (Measure-CsPing @(1.0, 1.0)).LossPct | Should -Be 0
        }
    }
    It 'knows nothing when the router answers no ping, instead of 100 % loss' {
        InModuleScope ZazzopCS2 {
            $r = Measure-CsPing @($null, $null); $r.Ms | Should -BeNullOrEmpty; $r.LossPct | Should -BeNullOrEmpty
            Mock Get-NetRoute { throw 'none' }; (Test-CsGateway).Ms | Should -BeNullOrEmpty
        }
    }
    It 'takes the best default route and never one without a router' {
        InModuleScope ZazzopCS2 {
            Mock Get-NetRoute { @(@{ NextHop = '0.0.0.0'; RouteMetric = 0; InterfaceMetric = 1 }, @{ NextHop = '10.0.0.2'; RouteMetric = 0; InterfaceMetric = 50 }, @{ NextHop = '10.0.0.1'; RouteMetric = 0; InterfaceMetric = 25 }) | ForEach-Object { [pscustomobject]$_ } }
            Get-CsGateway | Should -Be '10.0.0.1'
        }
    }
    It 'saves one entry per boot, keeps a measured 0 and stores no address' {
        InModuleScope ZazzopCS2 {
            Mock Start-Sleep { }; Mock Get-CsCounterSample { [pscustomobject]@{ Cpu = $null; System = $null; Process = $null } }
            Mock Get-CsClockGpuSample { [pscustomobject]@{ Cpu = $null; Gpu = $null } }; Mock Get-CsGpuTemperature { $null }; Mock Get-CsGateway { '192.0.2.77' }; Mock Send-CsRouterPing { 1.0 }
            Mock Get-CsStartupCount { 0 }; Mock Get-CsBootMs { $null }; Mock Get-CsLogonSeconds { $null }
            Save-CsSnapshot -Name 'unit' -Windows 1 -Seconds 1 6>$null
            Save-CsSnapshot -Name 'unit' -Windows 1 -Seconds 1 6>$null
            $s = Read-CsSnapshot 'unit'
            @($s.Sessions).Count | Should -Be 1
            Get-Content (Get-CsSnapshotFile 'unit') -Raw | Should -Not -Match '192\.0\.2'
            Format-CsSnapshotRow (Get-CsSnapshotRow $s 'StartupApps') 'N0' | Should -Be '0'
            Format-CsSnapshotRow (Get-CsSnapshotRow $s 'PingLossPct') 'N1' | Should -Be '0.0'
            Format-CsSnapshotRow (Get-CsSnapshotRow $s 'GpuPct') 'N1' | Should -Be 'not available'
            Format-CsSnapshotRow (Get-CsSnapshotRow $s 'CpuBusyPct') 'N1' | Should -Be 'not available'
        }
    }
    It 'compares files of an older version that lack the new values' {
        InModuleScope ZazzopCS2 {
            $old = '{"Name":"old","Sessions":[{"Boot":"a","Taken":"b","UptimeMin":9,"Windows":"1","Processes":100,"Metrics":{"CpuBusyPct":[2]},"TopCpu":[]}]}'
            [void][IO.Directory]::CreateDirectory((Get-CsSnapshotDir)); [IO.File]::WriteAllText((Get-CsSnapshotFile 'old'), $old)
            $html = Join-Path $TestDrive 'load.html'
            $out = (Compare-CsSnapshot old old -Html $html 6>&1 | ForEach-Object { "$_" }) -join "`n"
            $out | Should -Match 'Processes\s+100\s+100'
            $out | Should -Match 'GPU busy \(%\)\s+not available\s+not available'
            $out | Should -Match 'proves nothing'
            [IO.File]::ReadAllText($html) | Should -Match 'not FPS'
        }
    }
}

Describe 'Frame time statistics' {
    It 'computes every value by its definition' {
        InModuleScope ZazzopCS2 {
            # 980 frames of 2 ms, 19 of 10 ms and one of 50 ms = 2200 ms
            $m = Measure-CsFrameTimes ([double[]](@(2.0) * 980 + @(10.0) * 19 + @(50.0)))
            $m.Frames | Should -Be 1000; $m.Seconds | Should -Be 2.2
            $m.AvgFps | Should -Be 454.55          # 1000 frames in 2.2 s, not the mean of 500, 100 and 20 FPS
            $m.MedianMs | Should -Be 2
            $m.P95Ms | Should -Be 2; $m.P99Ms | Should -Be 10
            $m.Low1Fps | Should -Be 71.43          # the 10 slowest: 9 x 10 + 50 = 140 ms, 14 ms on average
            $m.Low01Fps | Should -Be 20            # the slowest one
            $m.StdDevMs | Should -Be 1.866         # sqrt((980 x 0.2^2 + 19 x 7.8^2 + 47.8^2) / 999)
        }
    }
    It 'uses the nearest rank for percentiles and gives no 0.1 % low below 1000 frames' {
        InModuleScope ZazzopCS2 {
            $s = [double[]](1..100)
            Get-CsFramePercentile $s 95 | Should -Be 95; Get-CsFramePercentile $s 99 | Should -Be 99; Get-CsFramePercentile ([double[]](7)) 99 | Should -Be 7
            (Measure-CsFrameTimes $s).Low01Fps | Should -BeNullOrEmpty
            { Measure-CsFrameTimes @() } | Should -Throw
        }
    }
    It 'counts a stutter only when it is relative and visible: <Case>' -ForEach @(
        @{ Case = 'one long frame'; Base = 3.0; Spike = 9.0; Expected = 1 }
        @{ Case = 'three times as long, but 2 ms'; Base = 1.0; Spike = 3.0; Expected = 0 }
        @{ Case = '6 ms longer, but not 2.5 times'; Base = 10.0; Spike = 16.0; Expected = 0 }
    ) {
        InModuleScope ZazzopCS2 -Parameters $_ { Get-CsStutterCount ([double[]](@($Base) * 40 + $Spike + @($Base) * 40)) | Should -Be $Expected }
    }
    It 'stops counting when a slower scene lasts' {
        InModuleScope ZazzopCS2 { Get-CsStutterCount ([double[]](@(3.0) * 100 + @(9.0) * 1000)) | Should -Be 15 }   # until the median has followed
    }
    It 'finds the median of odd and even counts, and of a single 0' {
        InModuleScope ZazzopCS2 { Get-CsMedian @(3, 1, 2) | Should -Be 2; Get-CsMedian @(4, 1, 2, 3) | Should -Be 2.5; Get-CsMedian @(0) | Should -Be 0; Get-CsMedian @() | Should -BeNullOrEmpty }
    }
}

Describe 'Frame files' {
    It 'reads PresentMon 1.x and keeps only cs2.exe and its main swap chain' {
        $f = New-File 'v1.csv' @($v1, 'cs2.exe,10,0xA,DXGI,0,0,0,0.1,0.1,2.5', 'dwm.exe,4,0xD,DXGI,1,0,0,0.1,0.1,6.94', 'CS2.EXE,10,0xA,DXGI,0,0,1,0.2,0.1,3.5',
            'cs2.exe,10,0xB,DXGI,0,0,0,0.2,0.1,16.6', 'cs2.exe,10,0xA,DXGI,0,0,0,0.2,0.1,NA', 'cs2.exe,10,0xA,DXGI,0,0,0,0.2,0.1,4', 'cs2.exe,10,0xA,DX')
        $r = Read-Frames $f
        $r.FrameTimes | Should -Be '2.5 3.5 4'; $r.Frames | Should -Be 3; $r.Dropped | Should -Be 1; $r.Skipped | Should -Be 2; $r.Metric | Should -Be 'MsBetweenPresents'
    }
    It 'gives the time of a frame that was never displayed to the next one' {
        $f = New-File 'drop.csv' @($v1, 'cs2.exe,1,0xA,DXGI,0,0,0,0,0,2', 'cs2.exe,1,0xA,DXGI,0,0,1,0,0,2', 'cs2.exe,1,0xA,DXGI,0,0,0,0,0,3')
        (Read-Frames $f -DisplayedOnly).FrameTimes | Should -Be '2 5'
        (Read-Frames $f).FrameTimes | Should -Be '2 2 3'
    }
    It 'reads the columns of PresentMon <Version>' -ForEach @(
        @{ Version = '2.0'; Head = 'Application,ProcessID,SwapChainAddress,PresentRuntime,CPUStartTime,CPUBusy,CPUWait,DisplayedTime'; Rows = @('cs2.exe,1,0xA,DXGI,0,2.5,0.5,3', 'cs2.exe,1,0xA,DXGI,3,1.5,0.5,0'); Times = '3 2'; Metric = 'CPUBusy + CPUWait'; Dropped = 1; Generated = 0 }
        @{ Version = '2.x with --v2_metrics'; Head = 'Application,ProcessID,SwapChainAddress,PresentRuntime,CPUStartTime,FrameTime,CPUBusy,CPUWait,DisplayedTime'; Rows = @('cs2.exe,1,0xA,DXGI,0,3.25,2,1,NA'); Times = '3.25'; Metric = 'FrameTime'; Dropped = 1; Generated = 0 }
        @{ Version = '2.6'; Head = 'Application,ProcessID,SwapChainAddress,PresentRuntime,FrameType,TimeInSeconds,MsBetweenSimulationStart,MsBetweenPresents,MsUntilDisplayed'; Rows = @('cs2.exe,1,0xA,DXGI,Application,0,NA,2.25,5', 'cs2.exe,1,0xA,DXGI,AMD AFMF,0,NA,1,5'); Times = '2.25'; Metric = 'MsBetweenPresents'; Dropped = 0; Generated = 1 }
    ) {
        $r = Read-Frames (New-File 'v2.csv' (@($Head) + $Rows))
        $r.FrameTimes | Should -Be $Times; $r.Metric | Should -Be $Metric; $r.Dropped | Should -Be $Dropped; $r.Generated | Should -Be $Generated
    }
    It 'reads a file saved again by a spreadsheet, with ; and decimal commas' {
        (Read-Frames (New-File 'semi.csv' @('"Application";"MsBetweenPresents"', '"cs2.exe";"2,5"', '"cs2.exe";"1.234e1"'))).FrameTimes | Should -Be '2.5 12.34'
    }
    It 'reads and writes the same numbers under the region <_>' -ForEach 'tr-TR', 'de-DE', 'ar-SA' {
        InModuleScope ZazzopCS2 -Parameters @{ F = New-V1File 'culture.csv' @(2.5, 3.75); Name = $_ } {
            param($F, $Name)
            $old = [Threading.Thread]::CurrentThread.CurrentCulture
            try {
                [Threading.Thread]::CurrentThread.CurrentCulture = $Name
                $r = Read-CsFrameFile $F
                $r.FrameTimes | Should -Be '2.5 3.75'
                @(Get-CsRunTimes $r) | Should -Be @(2.5, 3.75)
                Format-CsNumber 1234.5 'N1' | Should -Be '1,234.5'
            } finally { [Threading.Thread]::CurrentThread.CurrentCulture = $old }
        }
    }
    It 'reads a CapFrameX CSV with its header lines' {
        $r = Read-Frames (New-File 'cx.csv' @('//GameName=Counter-Strike 2', '//ProcessName=cs2.exe', '//Processor=x', $v1, 'cs2.exe,1,0xA,DXGI,0,0,0,0,0,2'))
        $r.Source | Should -Be 'CapFrameX'; $r.FrameTimes | Should -Be '2'
    }
    It 'reads every run of a CapFrameX JSON record and keeps nothing else of it' {
        $j = '{"Hash":"x","Info":{"ProcessName":"cs2.exe","DeviceName":"SECRET-PC"},"Runs":[{"CaptureData":{"MsBetweenPresents":[2.5,3.0,"NaN"],"Dropped":[false,true,false]}},{"CaptureData":{"MsBetweenPresents":[4,5]}}]}'
        $r = @(Read-Frames (New-File 'cx.json' @($j)))
        $r.Count | Should -Be 2
        $r[0].FrameTimes | Should -Be '2.5 3'; $r[0].Dropped | Should -Be 1; $r[0].Skipped | Should -Be 1
        $r[1].FrameTimes | Should -Be '4 5'; $r[1].Dropped | Should -BeNullOrEmpty
        $r | ConvertTo-Json | Should -Not -Match 'SECRET'
    }
    It 'refuses <Case>' -ForEach @(
        @{ Case = 'a capture of another game'; Lines = @('Application,MsBetweenPresents', 'dota2.exe,2'); Message = '*no frame of cs2.exe*dota2.exe*' }
        @{ Case = 'a JSON record of another game'; Lines = @('{"Info":{"ProcessName":"dota2.exe"},"Runs":[{"CaptureData":{"MsBetweenPresents":[4,5]}}]}'); Message = '*dota2.exe, not of cs2.exe*' }
        @{ Case = 'another JSON file'; Lines = @('{"a":1}'); Message = '*not a CapFrameX record*' }
        @{ Case = 'another CSV file'; Lines = @('a,b', '1,2'); Message = '*not a frame file*' }
        @{ Case = 'an empty file'; Lines = @(''); Message = '*not a frame file*' }
        @{ Case = 'a capture without a single usable frame'; Lines = @('Application,MsBetweenPresents', 'cs2.exe,NA'); Message = '*no usable frame times*' }
    ) {
        $f = New-File 'bad.txt' $Lines
        { Read-Frames $f } | Should -Throw $Message
    }
    It 'refuses -DisplayedOnly when the file does not know' {
        $f = New-File 'nodrop.csv' @('Application,MsBetweenPresents', 'cs2.exe,2')
        { Read-Frames $f -DisplayedOnly } | Should -Throw '*without -DisplayedOnly*'
    }
    It 'reads what CS2 prints, with and without a time in front' {
        InModuleScope ZazzopCS2 {
            $r = @(Read-CsVProf "12/25 10:00:00 [VProf] Summary of 54846 frames.  (0 frames excluded from analysis.)`r`n12/25 10:00:00 [VProf] FPS: Avg=187.5, P1=104.7`n[VProf] FPS: Avg=517.3, P1=183.5")
            $r.Count | Should -Be 2
            $r[0].Frames | Should -Be 54846; $r[0].AvgFps | Should -Be 187.5; $r[0].P1Fps | Should -Be 104.7; $r[0].Seconds | Should -Be 292.51
            $r[1].Frames | Should -BeNullOrEmpty; $r[1].Low1Fps | Should -BeNullOrEmpty   # P1 is not our 1 % low
        }
    }
}

Describe 'Sets of runs' {
    It 'adds runs, skips one it already has, and starts again with -Replace' {
        $a = New-V1File 'r1.csv' @(2, 3); $b = New-V1File 'r2.csv' @(2, 4)
        Import-CsFrames -File $a, $b -Name set1 6>$null
        Get-Output { Import-CsFrames -File $a -Name set1 } | Should -Match 'already in the set'
        InModuleScope ZazzopCS2 { @((Read-CsFrameSet 'set1').Runs).Count | Should -Be 2; Get-Content (Get-CsFrameSetFile 'set1') -Raw | Should -Not -Match 'r1\.csv' }
        Import-CsFrames -File $a -Name set1 -Replace 6>$null
        InModuleScope ZazzopCS2 { @((Read-CsFrameSet 'set1').Runs).Count | Should -Be 1 }
    }
    It 'does not mix two kinds of measurement in one set' {
        Import-CsFrames -File (New-V1File 'm.csv' @(2, 3)) -Name mixed 6>$null
        { Import-CsFrames -Text '[VProf] FPS: Avg=517.3, P1=183.5' -Name mixed 6>$null } | Should -Throw '*Use another name*'
    }
    It 'takes only the last runs of a console log' {
        $log = New-File 'console.log' @(1..5 | ForEach-Object { "[VProf] FPS: Avg=$($_)00.0, P1=50.0" })
        Import-CsFrames -File $log -Last 2 -Name last 6>$null
        InModuleScope ZazzopCS2 { @((Read-CsFrameSet 'last').Runs | ForEach-Object { $_.AvgFps }) | Should -Be @(400, 500) }
    }
    It 'warns about a short run' { Get-Output { Import-CsFrames -File (New-V1File 'short.csv' @(2, 3)) -Name short } | Should -Match 'short run: 2 frames' }
    It 'refuses a missing file, a missing set and a bad name' {
        { Import-CsFrames -File (Join-Path $TestDrive 'no.csv') -Name x 6>$null } | Should -Throw '*not found*'
        { Compare-CsFrames -Before nope1 -After nope2 } | Should -Throw "*No frame runs named 'nope1'*"
        { Import-CsFrames -Text 'x' -Name '..\evil' 6>$null } | Should -Throw '*not a usable name*'
        { Import-CsFrames -Text 'nothing in here' -Name x 6>$null } | Should -Throw '*No run found*'
    }
}

Describe 'Comparison of runs' {
    BeforeAll {
        function New-Set([string]$Name, [double[]]$Avg, [double[]]$P1) {
            $lines = for ($i = 0; $i -lt $Avg.Count; $i++) { "[VProf] FPS: Avg=$($Avg[$i]), P1=$($P1[$i])" }
            Import-CsFrames -Text ($lines -join "`n") -Name $Name -Replace 6>$null
        }
        function Get-Rows([string]$A, [string]$B) { InModuleScope ZazzopCS2 -Parameters @{ A = $A; B = $B } { param($A, $B) @(Get-CsFrameComparison (Read-CsFrameSet $A) (Read-CsFrameSet $B)) } }
        New-Set 'slow' @(400, 404, 396, 402) @(150, 165, 140, 155); New-Set 'fast' @(420, 424, 416, 422) @(158, 150, 171, 149); New-Set 'two' @(420, 424) @(150, 151)
    }
    It 'says better, worse and unclear' {
        $r = Get-Rows slow fast
        ($r | Where-Object Label -EQ 'Average FPS').Better | Should -Be 'better'
        ($r | Where-Object Label -Like 'P1*').Better | Should -Be 'unclear'
        ((Get-Rows fast slow) | Where-Object Label -EQ 'Average FPS').Better | Should -Be 'worse'
    }
    It 'shows only values that one side has' { @(Get-Rows slow fast).Count | Should -Be 2 }
    It 'concludes nothing from two runs' {
        $r = (Get-Rows slow two) | Where-Object Label -EQ 'Average FPS'
        $r.Better | Should -Be 'unclear'; $r.Note | Should -Match 'needs 3 runs'
        Get-Output { Compare-CsFrames slow two } | Should -Match 'nothing can be concluded'
    }
    It 'treats a longer frame time as worse' {
        InModuleScope ZazzopCS2 {
            $set = { param($Ms) [pscustomobject]@{ Runs = @($Ms | ForEach-Object { [pscustomobject]@{ P99Ms = $_ } }) } }
            (Get-CsFrameComparison (& $set @(5, 5.1, 4.9)) (& $set @(9, 9.1, 8.9))).Better | Should -Be 'worse'
        }
    }
    It 'warns when the two sides were measured differently' {
        Import-CsFrames -File (New-V1File 'other.csv' @(2, 3)) -Name other 6>$null
        Get-Output { Compare-CsFrames slow other } | Should -Match 'measured differently'
    }
}

Describe 'Capture with PresentMon' {
    BeforeAll {
        $exe = Join-Path $TestDrive 'Present Mon.exe'; [IO.File]::WriteAllText($exe, 'not a program')
        InModuleScope ZazzopCS2 {
            function script:New-FakeSignature($Status, $Name) {
                $cert = [pscustomobject]@{ Name = $Name } | Add-Member -MemberType ScriptMethod -Name GetNameInfo -Value { $this.Name } -PassThru
                [pscustomobject]@{ Status = $Status; SignerCertificate = $cert }
            }
        }
    }
    It 'does not start a file that is <Case>' -ForEach @(
        @{ Case = 'unsigned'; Status = 'NotSigned'; Signer = '' }
        @{ Case = 'changed after signing'; Status = 'HashMismatch'; Signer = 'Intel Corporation' }
        @{ Case = 'signed by somebody else'; Status = 'Valid'; Signer = 'Somebody' }
    ) {
        InModuleScope ZazzopCS2 -Parameters @{ Exe = $exe; Status = $Status; Signer = $Signer } {
            param($Exe, $Status, $Signer)
            $script:FakeSignature = New-FakeSignature $Status $Signer
            Mock Get-AuthenticodeSignature { $script:FakeSignature }; Mock Start-Process { }; Mock Get-Process { [pscustomobject]@{ Name = 'cs2' } }
            { Start-CsFrameCapture -PresentMonPath $Exe -Name cap 6>$null } | Should -Throw '*not started*'
            Should -Invoke Start-Process -Times 0 -Exactly
        }
    }
    It 'does not start without CS2, and not from a path that is no program' {
        InModuleScope ZazzopCS2 -Parameters @{ Exe = $exe } {
            param($Exe)
            Mock Get-AuthenticodeSignature { New-FakeSignature 'Valid' 'Intel Corporation' }; Mock Start-Process { }; Mock Get-Process { }
            { Start-CsFrameCapture -PresentMonPath $Exe -Name cap 6>$null } | Should -Throw '*not running*'
            { Start-CsFrameCapture -PresentMonPath 'C:\nope\pm.exe' -Name cap 6>$null } | Should -Throw '*not found*'
            Should -Invoke Start-Process -Times 0 -Exactly
        }
    }
    It 'captures cs2.exe for the given time, imports the file and deletes it' {
        InModuleScope ZazzopCS2 -Parameters @{ Exe = $exe; Head = $v1 } {
            param($Exe, $Head)
            $script:FakeHead = $Head
            Mock Get-AuthenticodeSignature { New-FakeSignature 'Valid' 'Intel Corporation' }; Mock Get-Process { [pscustomobject]@{ Name = 'cs2' } }
            Mock Start-Process {
                $script:FakeArguments = "$ArgumentList"
                $script:FakeCsv = [regex]::Match("$ArgumentList", '--output_file "([^"]+)"').Groups[1].Value
                [IO.File]::WriteAllLines($script:FakeCsv, [string[]]@($script:FakeHead, 'cs2.exe,1,0xA,DXGI,0,0,0,0,0,2', 'cs2.exe,1,0xA,DXGI,0,0,0,0,0,3'))
                [pscustomobject]@{ Handle = 1; ExitCode = 0 } | Add-Member -MemberType ScriptMethod -Name WaitForExit -Value { $true } -PassThru
            }
            Start-CsFrameCapture -PresentMonPath $Exe -Name cap -Seconds 20 -Delay 5 6>$null
            foreach ($a in '--process_name cs2.exe', '--timed 20', '--delay 5', '--terminate_after_timed') { $script:FakeArguments | Should -Match ([regex]::Escape($a)) }
            (Read-CsFrameSet 'cap').Runs[0].Frames | Should -Be 2
            $script:FakeCsv | Should -Not -Exist
        }
    }
    It 'stops a PresentMon that hangs, and its trace session' {
        InModuleScope ZazzopCS2 -Parameters @{ Exe = $exe } {
            param($Exe)
            $script:Killed = 0
            Mock Get-AuthenticodeSignature { New-FakeSignature 'Valid' 'Intel Corporation' }; Mock Get-Process { [pscustomobject]@{ Name = 'cs2' } }
            Mock Start-Process {
                [pscustomobject]@{ Handle = 1; ExitCode = $null } | Add-Member -MemberType ScriptMethod -Name WaitForExit -Value { $false } -PassThru | Add-Member -MemberType ScriptMethod -Name Kill -Value { $script:Killed++ } -PassThru
            }
            { Start-CsFrameCapture -PresentMonPath $Exe -Name hang 6>$null } | Should -Throw '*was stopped*'
            Should -Invoke Start-Process -Times 1 -Exactly -ParameterFilter { "$ArgumentList" -like '--terminate_existing_session*' }
        }
    }
}

Describe 'Reports' {
    BeforeAll {
        $evil = '<script>alert(1)</script>'
        function New-Result([hashtable]$With = @{}) {
            $check = { param($Status, $Detail) [pscustomobject]@{ Check = 'VBS'; Status = $Status; Detail = $Detail } }
            $r = @{
                Profile = 'SafeCompetitive'; Tier = 'Safe'; Preview = $false; Started = '2026-12-25T10:00:00'; Changed = 2; Failed = 1; Blocked = 1; FailedSteps = @('GPU')
                Backup = 'C:\ProgramData\Zazzop-CS2\backup-1.json'; Log = 'C:\ProgramData\Zazzop-CS2\log-1.txt'
                Items = @(@('Services', 'disable service A', 'Done', ''), @('Startup', "startup off: $evil", 'Done', ''), @('Privacy', 'value P', 'Failed', "denied $env:USERPROFILE\x $evil"), @('Services', 'disable service F', 'Blocked', 'protected') |
                        ForEach-Object { [pscustomobject]@{ Step = $_[0]; Text = $_[1]; Status = $_[2]; Detail = $_[3] } })
                FaceitBefore = @(& $check 'ok' 'running'); FaceitAfter = @(& $check 'fail' 'off'); FaceitWorse = @(& $check 'fail' 'off')
            }
            foreach ($k in $With.Keys) { $r[$k] = $With[$k] }
            [pscustomobject]$r
        }
    }
    It 'writes the run report: blocked and failed first, checks before and after, how to undo' {
        $p = Export-CsRunReport (New-Result) -Folder (Join-Path $TestDrive 'rep')
        $html = [IO.File]::ReadAllText($p.Html)
        $html | Should -Not -Match '<script|src=|href=|url\(|@import'
        $html | Should -Match '&lt;script&gt;'
        $html.IndexOf('Blocked by the FACEIT guard, not changed') | Should -BeLessThan $html.IndexOf('disable service A')
        $html.IndexOf('Failed, not changed') | Should -BeLessThan $html.IndexOf('disable service A')
        $html | Should -Match '<td>VBS</td><td>ok</td><td>fail</td><td>WORSE\. off</td>'
        $html | Should -Match 'Restore\.ps1 -BackupFile &quot;C:\\ProgramData\\Zazzop-CS2\\backup-1\.json'
        $html | Should -Match 'verdict fail'
        $html | Should -Not -Match ([regex]::Escape($env:USERPROFILE))
        $j = [IO.File]::ReadAllText($p.Json) | ConvertFrom-Json
        $j.Changed | Should -Be 2; @($j.Items).Count | Should -Be 4; $j.FailedSteps | Should -Be 'GPU'
        "$($j.Items.Detail)" | Should -Not -Match ([regex]::Escape($env:USERPROFILE))
    }
    It 'reports a preview and an empty run without claiming a change, and never overwrites a report' {
        $empty = @{ Preview = $true; Items = @(); FailedSteps = @(); Changed = 0; Failed = 0; Blocked = 0; Backup = $null; Log = $null; FaceitBefore = @(); FaceitAfter = @(); FaceitWorse = @(); Profile = '' }
        $a = Export-CsRunReport (New-Result $empty); $b = Export-CsRunReport (New-Result $empty)
        $a.Html | Should -Not -Be $b.Html
        $a.Html | Should -BeLike '*\user\reports\run-*'
        $html = [IO.File]::ReadAllText($a.Html)
        $html | Should -Match 'Nothing was changed'; $html | Should -Match 'Nothing to undo'; $html | Should -Match 'single steps'
        $empty.Preview = $false
        [IO.File]::ReadAllText((Export-CsRunReport (New-Result $empty)).Html) | Should -Match 'No backup: nothing was changed'
    }
    It 'takes the result of a real preview' {
        InModuleScope ZazzopCS2 {
            Mock Get-CsUserMismatch { }; Mock Step-Privacy { New-CsChange 'Registry' ([pscustomobject]@{ Path = 'HKCU:\Software\X'; Name = 'Y'; Existed = $false; Kind = $null; Value = $null }) 'X = 1' @{ Kind = 'DWord'; Value = 1 } }
            $r = Invoke-CsRun -Steps Privacy -Preview 6>$null
            [IO.File]::ReadAllText((Export-CsRunReport $r).Html) | Should -Match '<td>X = 1</td>'
        }
    }
    It 'draws the frame time plot with labelled axes, and marks frames above the axis' {
        Import-CsFrames -File (New-V1File 'p1.csv' (@(3.0) * 2000 + 200.0 + @(3.5) * 2000)) -Name plot1 6>$null
        Import-CsFrames -File (New-V1File 'p2.csv' (@(4.0) * 1500)) -Name plot2 6>$null
        $f = Join-Path $TestDrive 'frames.html'
        Compare-CsFrames plot1 plot2 -Html $f 6>$null
        $html = [IO.File]::ReadAllText($f)
        ([regex]::Matches($html, '<svg ')).Count | Should -Be 2
        $html | Should -Match 'Frame time \(ms\)'; $html | Should -Match 'Seconds since the start of the run'; $html | Should -Match 'role="img" aria-label="Frame time over time, plot1'
        $html | Should -Match 'Triangles: 1 frame\(s\) above the axis, the slowest took 200 ms'
        $html | Should -Not -Match '<script|NaN|src=|href=|@import'
    }
    It 'says so when there is nothing to plot' {
        Import-CsFrames -Text '[VProf] FPS: Avg=500.0, P1=200.0' -Name console 6>$null
        $f = Join-Path $TestDrive 'console.html'
        Compare-CsFrames console console -Html $f 6>$null
        [IO.File]::ReadAllText($f) | Should -Match 'No plot'
    }
    It 'chooses a round axis for <Max>' -ForEach @(@{ Max = 17.9; Top = 20 }, @{ Max = 69; Top = 80 }, @{ Max = 5; Top = 5 }, @{ Max = 0.9; Top = 1 }) {
        InModuleScope ZazzopCS2 -Parameters $_ { $a = Get-CsAxis $Max; $a.Max | Should -Be $Top; [math]::Round($a.Max / $a.Step, 6) | Should -BeLessOrEqual 5 }
    }
    It 'puts every frame into the slice it began in' {
        InModuleScope ZazzopCS2 {
            $b = @(Get-CsPlotBins ([double[]](1, 1, 1, 1, 8)) 3)   # 12 ms in 3 slices; the last frame covers two of them
            $b.Count | Should -Be 2; $b[0].Slot | Should -Be 0; $b[0].Max | Should -Be 1; $b[1].Slot | Should -Be 1; $b[1].Max | Should -Be 8
        }
    }
}

Describe 'Benchmark.ps1' {
    BeforeAll { $script = Join-Path $root 'scripts\Benchmark.ps1'; $keep = $env:LOCALAPPDATA; $env:LOCALAPPDATA = Join-Path $TestDrive 'local' }
    AfterAll { $env:LOCALAPPDATA = $keep }
    It 'imports, compares and lists from the command line, also with "a,b" as one text' {
        $a = New-V1File 'c1.csv' @(2, 3); $b = New-V1File 'c2.csv' @(2, 5)
        & $script -ImportFrames "$a,$b" -Name one 6>$null
        & $script -ImportText '[VProf] FPS: Avg=500.0, P1=200.0' -Name con 6>$null
        Get-Output { & $script -CompareFrames 'one,one' -Html } | Should -Match 'Report: .+frames-\d{8}-\d{6}\.html'
        Get-Output { & $script } | Should -Match 'one: 2 run\(s\)'
        { & $script -CompareFrames one } | Should -Throw '*two names*'
        { & $script -Compare 'no-a,no-b' } | Should -Throw "*No snapshot 'no-a'*"
    }
}
