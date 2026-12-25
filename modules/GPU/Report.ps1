# The full GPU report of scripts\Gpu.ps1. The GPU step of a run prints only the short one (Show-CsGpuReport).

function Get-CsGpuDetails {
    <# Everything the report shows, as one object. Read-only; holds no name, address or serial number. #>
    [CmdletBinding()] param([object[]]$Gpus = @(Get-CsGpus))
    $c = Get-CsCatalog
    $gpus = @($Gpus | Where-Object { $_ })
    $laptop = Test-CsHardware 'Laptop'
    $adapters = @(try { Get-CsDesktopAdapters } catch { Write-Verbose "Displays: $(Get-CsErrorText $_)" })
    $rows = @(foreach ($g in $gpus) {
            [pscustomobject]@{
                Name = $g.Name; Vendor = $g.Vendor; DriverVersion = $g.DriverVersion; VendorVersion = $g.VendorVersion
                DriverDate = $g.DriverDate; DriverAgeDays = $g.DriverAgeDays; IsDiscrete = $g.IsDiscrete; MemoryGB = $g.AdapterRamGB
                PcieLink = $(if ($g.IsDiscrete -ne $false) { Get-CsGpuLink $g.PnpDeviceId } else { $null })
                ResizableBar = Test-CsResizableBar $g
                HasMainDisplay = [bool]@($adapters | Where-Object { $_.Primary -and (Test-CsSameGpu $_ $g) }).Count
            }
        })
    [pscustomobject]@{
        Gpus = $rows
        Laptop = $laptop
        Hybrid = [bool](@($gpus | Where-Object { $_.IsDiscrete -eq $true }).Count -and @($gpus | Where-Object { $_.IsDiscrete -eq $false }).Count)
        State = Get-CsGpuState
        Settings = Get-CsGraphicsSettings
        ShaderCaches = @(Get-CsShaderCaches $c)
        Checks = @(Get-CsGpuChecks $rows) + @(Get-CsMonitorCheck $gpus $adapters $laptop)
    }
}

function Get-CsGpuChecks([object[]]$Rows) {
    foreach ($g in @($Rows | Where-Object { $_ })) {
        if ($null -ne $g.DriverAgeDays) {
            if ($g.DriverAgeDays -gt 365) { New-CsCheck "$($g.Name): driver" 'warn' "from $($g.DriverDate), more than a year old. Get the current one from the vendor, on a laptop from its maker" }
            else { New-CsCheck "$($g.Name): driver" 'ok' "from $($g.DriverDate)" }
        }
        $l = $g.PcieLink
        if ($l) {
            # The generation falls while the card is idle to save power, the width normally does not.
            $text = "x$($l.Width) of x$($l.MaxWidth), generation $($l.Generation) now of $($l.MaxGeneration) (it drops when the GPU is idle)"
            if ($l.Width -lt $l.MaxWidth) { New-CsCheck "$($g.Name): PCIe link" 'warn' "$text. Fewer lanes than the card has: use the top slot, check the seating, the riser cable and M.2 drives that share lanes. Normal on many laptops and external GPUs" }
            else { New-CsCheck "$($g.Name): PCIe link" 'ok' $text }
        }
        if ($g.ResizableBar -eq $true) { New-CsCheck "$($g.Name): Resizable BAR" 'ok' 'the CPU sees more than 256 MB of the memory' }
        elseif ($g.ResizableBar -eq $false) { New-CsCheck "$($g.Name): Resizable BAR" 'skip' 'off or not supported. Whether it helps CS2 is not proven; it is a firmware setting (Above 4G Decoding, Re-Size BAR)' }
    }
}

function Show-CsGpuGuidance([string[]]$Vendors) {
    <# Prints the driver guidance for these vendors. Only text: this tool writes no driver setting. #>
    $c = Get-CsCatalog
    foreach ($v in @($Vendors | Where-Object { $_ -and $_ -ne 'All' -and $c.GPU.Guidance.ContainsKey($_) } | Select-Object -Unique) + 'All') {
        Write-Step $(if ($v -eq 'All') { 'Guidance for every GPU' } else { "Guidance for $v (set it yourself, this tool does not)" })
        foreach ($level in 'Recommended', 'Optional', 'Experimental') {
            foreach ($x in @($c.GPU.Guidance[$v] | Where-Object { $_.Level -eq $level })) {
                Write-Host "  [$level] $($x.Title)" -ForegroundColor White
                Write-Host "      $($x.Text)"
                Write-Host "      $($x.Source)" -ForegroundColor DarkGray
            }
        }
    }
}

function Show-CsGpuDetails {
    <# Prints the full report and the guidance. Changes nothing. #>
    [CmdletBinding()] param()
    $gpus = @(Get-CsGpus)
    Show-CsGpuReport $gpus
    $d = Get-CsGpuDetails $gpus
    foreach ($g in $d.Gpus) { if ($g.MemoryGB) { Write-Host "  Memory of $($g.Name): $($g.MemoryGB) GB$(if ($g.IsDiscrete -eq $false) { ' (part of the system memory)' })" } }
    if ($d.Hybrid) { Write-Host "  Two kinds of GPU$(if ($d.Laptop) { ' in a laptop' }): the CS2 step gives cs2.exe the fast one" }
    $say = { param($Value) if ($null -eq $Value) { 'not set, Windows decides' } elseif ($Value) { 'on' } else { 'off' } }
    Write-Host "  Optimizations for windowed games: $(& $say $d.Settings.WindowedOptimizations)"
    Write-Host "  Variable refresh rate for games without own support: $(& $say $d.Settings.VariableRefreshRate)"
    if ($d.ShaderCaches.Count) {
        Write-Host '  Shader caches (keep them: they prevent stutter):'
        foreach ($s in $d.ShaderCaches) { Write-Host ('    {0,-28} {1,9:N1} MB  {2}' -f $s.Name, $s.MB, $s.Path) -ForegroundColor DarkGray }
    }
    Write-Step 'Checks'
    foreach ($x in $d.Checks) { Show-CsCheck $x }
    Show-CsGpuGuidance @($d.Gpus | ForEach-Object { $_.Vendor })
}
