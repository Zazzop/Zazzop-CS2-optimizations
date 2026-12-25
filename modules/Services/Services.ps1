# Services: disables what this PC does not need. Hardware-dependent groups stay when the hardware is there.
Register-CsStep 'Services' 10 'Disable services a CS2 PC does not need (hardware-aware)'

function Step-Services($C, $O) {
    Write-Step 'Services'
    $data = $C.Services
    $svc = @(Get-CsTierItems $data $O 'Services'); $user = @(Get-CsTierItems $data $O 'UserServices')
    foreach ($g in @(Get-CsTierItems $data $O 'Groups')) {
        if ((Test-CsOption $O "Keep$($g.Detect)") -or (Test-CsHardware $g.Detect)) { Write-Skip "$($g.Name): needed on this PC, kept"; continue }
        $svc += $g.Services; $user += $g.UserServices
        Write-Host "  [*] $($g.Name): not needed on this PC" -ForegroundColor White
    }
    $changes = @(
        foreach ($s in $svc)  { New-CsServiceChange $s }
        foreach ($s in $user) { New-CsServiceChange $s -UserTemplate }
    )
    $running = @(Get-Service -ErrorAction SilentlyContinue | Where-Object { $_.Status -eq 'Running' } | ForEach-Object { $_.Name })
    $active = 0
    foreach ($x in $changes) {
        $n = $x.Entry.Name
        if ($running -contains $n -or @($running -like "${n}_*").Count) { $active++ }
    }
    Write-Host "  $($changes.Count) services to disable. $active of them are running now; the others only start on demand. Active after a reboot." -ForegroundColor White
    $changes
    New-CsRegChanges @(Get-CsTierItems $data $O 'Registry')
}
