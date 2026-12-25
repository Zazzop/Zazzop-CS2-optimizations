# Hardware report: what this PC is, what holds it back, and which power profile fits. Read-only, no administrator rights needed.

# The speed printed on the module, as far as its part number tells ("F5-6000J3038F16G" -> 6000). $null when it does not.
function Get-CsMemoryKitSpeed([string]$PartNumber) {
    $known = 2666, 2933, 3000, 3200, 3333, 3466, 3600, 3733, 3800, 4000, 4133, 4266, 4400, 4600, 4800, 5000, 5200, 5600, 6000, 6200, 6400, 6600, 6800, 7000, 7200, 7600, 7800, 8000, 8200, 8400, 8600, 8800, 9000, 9200, 9600
    # Four digits on their own: "CMK32GX5M2B6000C30" -> 6000. Others write it in a way that would be a guess ("KF560C36"): none.
    $hits = @([regex]::Matches($PartNumber, '(?<!\d)\d{4}(?!\d)') | ForEach-Object { [int]$_.Value } | Where-Object { $known -contains $_ })
    if ($hits.Count) { $hits[0] } else { $null }
}

function Get-CsMemory {
    <#
      Modules, size, configured speed (MT/s) and the speed the modules are rated for.
      BelowRated: $true when they run slower than their own data or part number says, which usually means XMP/EXPO is off in
      the BIOS; $null when Windows does not say. A CPU or board that cannot go faster looks the same.
    #>
    [CmdletBinding()] param()
    $m = @(Get-CimInstance Win32_PhysicalMemory -ErrorAction SilentlyContinue | Where-Object { $_ })
    $configured = @($m | ForEach-Object { [int]$_.ConfiguredClockSpeed } | Where-Object { $_ -gt 0 } | Sort-Object)
    # Speed is the top speed in SMBIOS. Many boards put the JEDEC speed there instead of the XMP/EXPO one, so the part number counts too.
    $rated = @($m | ForEach-Object { [int]$_.Speed; Get-CsMemoryKitSpeed "$($_.PartNumber)" } | Where-Object { $_ -gt 0 } | Sort-Object)
    $type = switch ([int]$(if ($m.Count) { $m[0].SMBIOSMemoryType } else { 0 })) { 24 { 'DDR3' } 26 { 'DDR4' } 30 { 'LPDDR4' } 34 { 'DDR5' } 35 { 'LPDDR5' } default { 'RAM' } }
    [pscustomobject]@{
        Modules    = $m.Count
        SizeGB     = [math]::Round(($m | ForEach-Object { [double]$_.Capacity } | Measure-Object -Sum).Sum / 1GB)
        Type       = $type
        Configured = $(if ($configured.Count) { $configured[0] } else { $null })
        Rated      = $(if ($rated.Count) { $rated[-1] } else { $null })
        # 1 MT/s of rounding between SMBIOS fields is normal (2133/2134).
        BelowRated = $(if ($configured.Count -and $rated.Count) { $configured[0] + 10 -lt $rated[-1] } else { $null })
        Parts      = @($m | ForEach-Object { "$($_.PartNumber)".Trim() } | Where-Object { $_ } | Select-Object -Unique)
    }
}

function Get-CsHardwareReport {
    <# Everything Show-CsHardwareReport prints, as one object. A part that cannot be read is empty. #>
    [CmdletBinding()] param()
    $try = { param([scriptblock]$Get) try { @(& $Get) } catch { Write-Verbose "Hardware report: $(Get-CsErrorText $_)"; @() } }
    $cpu = Get-CsCpu
    [pscustomobject]@{
        FormFactor = $(if ($cpu.Virtual) { 'Virtual machine' } else { Get-CsFormFactor })
        Cpu        = $cpu
        Isolation  = Get-CsCoreIsolation
        Gpus       = @(& $try { Get-CsGpus })
        Memory     = Get-CsMemory
        Disks      = @(& $try {
                $os = (Get-Partition -DriveLetter $env:SystemDrive[0] -ErrorAction Stop).DiskNumber
                Get-PhysicalDisk -ErrorAction Stop | ForEach-Object { [pscustomobject]@{ Name = $_.FriendlyName; Media = "$($_.MediaType)"; Bus = "$($_.BusType)"; SizeGB = [math]::Round($_.Size / 1e9); Windows = "$($_.DeviceId)" -eq "$os" } }
            })
        Displays   = @(& $try { Get-CsDisplays })
        Adapters   = @(& $try { Get-CsPhysicalAdapters | ForEach-Object { [pscustomobject]@{ Name = $_.Name; Description = $_.InterfaceDescription; Status = "$($_.Status)"; LinkSpeed = "$($_.LinkSpeed)"; Wireless = [bool](Test-CsWireless $_) } } })
        Profiles   = @(foreach ($t in $script:Tiers) { $p = Select-CsPowerProfile $cpu @{ Tier = $t; PowerPlanOnLaptop = $true }; [pscustomobject]@{ Tier = $t; Name = $p.Name; Why = $p.Why } })
    }
}

function Show-CsHardwareReport {
    <# Prints the hardware report. Changes nothing. #>
    [CmdletBinding()] param()
    $r = Get-CsHardwareReport
    $c = $r.Cpu
    Write-Step "Processor ($($r.FormFactor))"
    Write-Host "  $($c.Name)" -ForegroundColor White
    if (-not $c.Cores) { Write-Skip 'Windows did not report the core layout' }
    elseif ($c.Hybrid) { Write-Host "  $($c.PCores) fast cores + $($c.ECores) efficient cores, $($c.Threads) threads" }
    else { Write-Host "  $($c.Cores) cores, $($c.Threads) threads" }
    $n = 0
    foreach ($l in $c.L3) { Write-Host "  L3 cache $n`: $($l.SizeMB) MB for $($l.Cores) cores$(if ($c.X3D -and $l.SizeMB -ge 96) { ' (3D V-Cache)' })"; $n++ }
    if ($c.NumaNodes -gt 1) { Write-Host "  NUMA nodes: $($c.NumaNodes)" }
    if ($c.DualCcdX3D -and -not $c.AmdDriver.Count) { Write-Bad 'This CPU needs the AMD chipset driver (3D V-Cache Performance Optimizer) and Game Mode to keep games on the right die. The driver was not found.' }
    Write-Host "  Power limits: $($c.PowerLimits)"
    if ($r.Isolation) { Write-Host "  Memory integrity: $(if ($r.Isolation.MemoryIntegrity) { 'on. It costs some CPU time and stays on: it is a security feature that FACEIT can require' } else { 'off' })" }

    Write-Step 'Graphics and displays'
    if (-not $r.Gpus.Count) { Write-Skip 'No PCI GPU found' }
    foreach ($g in $r.Gpus) { Write-Host "  $($g.Name)$(if ($g.AdapterRamGB) { ", $($g.AdapterRamGB) GB" }), driver $($g.DriverVersion) $($g.DriverDate)" }
    foreach ($d in $r.Displays) {
        $mode = "Display $($d.Display): $($d.Width)x$($d.Height) at $($d.RefreshHz) Hz"
        if ($d.RefreshHz -gt 1 -and $d.MaxRefreshHz -gt $d.RefreshHz + 1) { Write-Bad "$mode, but it can do $($d.MaxRefreshHz) Hz: Settings > System > Display > Advanced display" } else { Write-Host "  $mode" }
    }

    Write-Step 'Memory'
    $m = $r.Memory
    if (-not $m.Modules) { Write-Skip 'Windows did not report the modules' }
    else {
        Write-Host "  $($m.SizeGB) GB $($m.Type), $($m.Modules) module(s)$(if ($m.Configured) { ", running at $($m.Configured) MT/s" })"
        if ($m.BelowRated -and $c.Laptop) { Write-Host "  The modules can do $($m.Rated) MT/s; in a laptop the CPU or the maker usually sets the limit." }
        elseif ($m.BelowRated) { Write-Bad "The modules are rated for $($m.Rated) MT/s. Check that XMP (Intel) or EXPO (AMD) is on in the BIOS. A CPU or board that cannot go faster is the other explanation." }
        if ($m.Modules -eq 1 -and $m.Type -in 'DDR3', 'DDR4', 'DDR5') { Write-Bad 'Only one module: a second one of the same kind doubles the memory bandwidth.' }
    }

    Write-Step 'Storage and network'
    foreach ($d in $r.Disks) { Write-Host "  $($d.Name): $($d.Media), $($d.Bus), $($d.SizeGB) GB$(if ($d.Windows) { ' (Windows)' })" }
    foreach ($a in $r.Adapters) { Write-Host "  $($a.Name): $($a.Description) [$($a.Status), $($a.LinkSpeed)]$(if ($a.Wireless) { ' wireless' })" }

    Write-Step 'Fitting power profile'
    foreach ($p in $r.Profiles) { Write-Host "  $($p.Tier): $($p.Name) ($($p.Why))" }
    if ($c.Laptop -and -not $c.Virtual) { Write-Host '  Laptop: the power plan is only changed with -PowerPlanOnLaptop.' }
}
