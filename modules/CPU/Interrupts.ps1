# Read-only: which devices interrupt the CPU and how. What a driver does in its interrupt (DPC/ISR time per driver) is only
# visible in a kernel trace; docs\CPU_POWER.md explains how to record one. Interrupt settings are never changed.

# Devices with their interrupts. Windows reports message-signaled interrupts (MSI) as IRQ numbers from 0x80000000 up.
function Get-CsInterruptDevices {
    <# InstanceId, Name, Mode (MSI or Line), Count, Irqs, SharedWith (number of other devices on the same line). #>
    [CmdletBinding()] param()
    $rows = @(Get-CimInstance Win32_PnPAllocatedResource -ErrorAction Stop | Where-Object { $_.Antecedent.CimClass.CimClassName -eq 'Win32_IRQResource' } |
            ForEach-Object { [pscustomobject]@{ Id = "$($_.Dependent.DeviceID)"; Irq = [long]$_.Antecedent.IRQNumber } })
    $names = @{}
    foreach ($d in @(Get-CsDevices)) { $names["$($d.InstanceId)"] = $d }
    foreach ($g in $rows | Group-Object Id) {
        $irqs = @($g.Group | ForEach-Object { $_.Irq } | Sort-Object -Unique)
        $line = @($irqs | Where-Object { $_ -lt 2147483648 })
        $device = $names[$g.Name]
        [pscustomobject]@{
            InstanceId = $g.Name
            Name       = $(if ($device) { $device.FriendlyName } else { $g.Name })
            Class      = $(if ($device) { $device.Class } else { '' })
            Mode       = $(if ($line.Count) { 'Line' } else { 'MSI' })
            Count      = $irqs.Count
            Irqs       = $irqs
            SharedWith = @($rows | Where-Object { $_.Id -ne $g.Name -and $line -contains $_.Irq } | ForEach-Object { $_.Id } | Sort-Object -Unique).Count
        }
    }
}

# MSISupported in the device's hardware key: what the driver asked for. $null when the driver does not say.
# https://learn.microsoft.com/windows-hardware/drivers/kernel/enabling-message-signaled-interrupts-in-the-registry
function Get-CsMsiRequest([string]$InstanceId) {
    Get-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Enum\$InstanceId\Device Parameters\Interrupt Management\MessageSignaledInterruptProperties" 'MSISupported'
}

function Show-CsInterruptReport {
    <# Prints the interrupt mode of the GPUs and network adapters, and which devices share a line. Changes nothing. #>
    [CmdletBinding()] param()
    Write-Step 'Interrupts'
    try { $all = @(Get-CsInterruptDevices) } catch { Write-Skip "Windows did not list them: $(Get-CsErrorText $_)"; return }
    # Class names of Get-PnpDevice are setup class names from the driver INF, not translated.
    foreach ($d in @($all | Where-Object { $_.Class -in 'Display', 'Net' })) {
        $request = Get-CsMsiRequest $d.InstanceId
        if ($d.Mode -eq 'MSI') { Write-Host "  $($d.Name): message-signaled, $($d.Count) interrupt(s). This is how it should be." }
        else {
            Write-Bad "$($d.Name): line-based interrupt $($d.Irqs -join ', ')$(if ($d.SharedWith) { ", shared with $($d.SharedWith) other device(s)" })"
            Write-Host "      The driver $(if ($request -eq 1) { 'asked for MSI and did not get it' } elseif ($request -eq 0) { 'has MSI turned off' } else { 'does not ask for MSI' }). A newer driver is the fix; do not force it in the registry."
        }
    }
    $shared = @($all | Where-Object { $_.SharedWith })
    if ($shared.Count) {
        Write-Host '  Devices that share an interrupt line (normal for slow chipset devices):'
        foreach ($d in $shared) { Write-Host "    IRQ $(@($d.Irqs | Where-Object { $_ -lt 2147483648 }) -join ', '): $($d.Name)" }
    }
    Write-Host '  Interrupt load per CPU: scripts\Benchmark.ps1 -Save <name>. Which driver causes it: docs\CPU_POWER.md, "Finding a driver with high DPC times".'
}
