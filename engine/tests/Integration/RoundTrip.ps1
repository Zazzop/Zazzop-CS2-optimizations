#requires -Version 5.1
<#
  Applies the three profiles for real, one on top of the other, restores them and compares the PC before and after. Then
  damaged, foreign and tampered backups, the scripts Apply.ps1 and Restore.ps1, and a DNS change of an older version.
  Only for throwaway machines: it refuses to run outside CI. Left out: the network adapters themselves, because that can
  drop the runner's connection, and Apps, because it cannot be undone.
#>
$ErrorActionPreference = 'Stop'
if ($env:CI -ne 'true') { throw 'This test changes Windows for real. It only runs in CI.' }

$root = Split-Path -Parent (Split-Path -Parent $PSScriptRoot)
Import-Module (Join-Path $root 'src\ZazzopCS2.psm1') -Force -DisableNameChecking
$module = Get-Module ZazzopCS2
. (Join-Path $PSScriptRoot 'Snapshot.ps1')
$catalog = Get-CsCatalog
$backups = "$env:ProgramData\Zazzop-CS2"
$test = 'ZazzopCs2Test'

# --------------------------------------------------------------- stand-ins
# The network step still runs, for its registry values and QoS policy, but sees no adapter, however it asks.
& $module {
    function script:Get-CsPhysicalAdapters { @() }
    function script:Get-NetAdapter { }
    # A runner has no real GPU. Pretend there is one that supports GPU scheduling; it stays off until a reboot.
    function script:Get-CsGpus { [pscustomobject]@{ Name = 'Test GPU'; Vendor = 'NVIDIA'; PnpDeviceId = 'PCI\VEN_10DE&DEV_0000'; IsDiscrete = $true; DriverVersion = '1'; DriverDate = '2026-01-01'; AdapterRamGB = 8 } }
    $script:RealGpuState = ${function:Get-CsGpuState}
    function script:Get-CsGpuState { $s = & $script:RealGpuState; $s.HagsSupported = $true; $s.HagsEnabled = $false; $s }
}

# --------------------------------------------------------------- helpers
function Set-Value([string]$Path, [string]$Name, [string]$Kind, $Value) {
    [Microsoft.Win32.Registry]::SetValue(($Path -replace '^HKCU:', 'HKEY_CURRENT_USER' -replace '^HKLM:', 'HKEY_LOCAL_MACHINE'), $Name, $Value, [Microsoft.Win32.RegistryValueKind]$Kind)
}
function Assert([bool]$Condition, [string]$What) { if (-not $Condition) { throw "FAILED: $What" }; Write-Host "ok: $What" -ForegroundColor Green }
function Assert-Same($A, $B, [string]$What) {
    $left = @(Compare-Snapshot $A $B)
    foreach ($k in $left) { Write-Host "DIFFERENT $k : $($A[$k]) -> $($B[$k])" }
    Assert (-not $left.Count) $What
}
# Runs with the error preference a normal PC has. CI sets Stop for the whole session, which would hide errors
# that go unnoticed for users.
function Invoke-AsUser([scriptblock]$Code) {
    $old = $global:ErrorActionPreference
    $global:ErrorActionPreference = 'Continue'
    try { & $Code } finally { $global:ErrorActionPreference = $old }
}
$steps = @(Get-CsSteps | Where-Object { -not $_.Direct } | ForEach-Object { $_.Name })   # Direct: cannot be undone (Apps)
Write-Host "Steps: $($steps -join ', ')"
function Invoke-Apply([hashtable]$Options, [switch]$Preview) {
    $r = @(Invoke-AsUser { Invoke-CsRun -Steps $steps -Options $Options -Preview:$Preview })
    Assert ($r.Count -eq 1) 'the run returns exactly one object'
    Write-Host "changed $($r[0].Changed), failed $($r[0].Failed), blocked $($r[0].Blocked), stopped steps: $($r[0].FailedSteps -join ', ')"
    foreach ($i in @($r[0].Items | Where-Object { $_.Status -in 'Failed', 'Blocked' })) { Write-Host "  $($i.Status): $($i.Text) ($($i.Detail))" }
    Assert (-not $r[0].FailedSteps.Count) 'no step stopped early'
    Assert (-not $r[0].Blocked) 'the guard had nothing to block'
    Assert (-not @($r[0].FaceitWorse).Count) 'no FACEIT check got worse'
    $r[0]
}
function Get-OpenBackups { @(Get-ChildItem "$backups\backup-*.json" -ErrorAction SilentlyContinue) }

# --------------------------------------------------------------- things a real gaming PC has and a runner does not
# A Steam library with cs2.exe in it, in a folder with characters PowerShell treats as wildcards.
$steam = Join-Path ([System.IO.Path]::GetTempPath()) 'steam [test]'
$cs2 = Join-Path $steam 'steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe'
$layers = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'
$gpu = 'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences'
[void][System.IO.Directory]::CreateDirectory([System.IO.Path]::GetDirectoryName($cs2))
[System.IO.File]::WriteAllText($cs2, 'not a program')
Set-Value 'HKCU:\Software\Valve\Steam' 'SteamPath' 'String' ($steam -replace '\\', '/')
Set-Value $layers $cs2 'String' '~ RUNASADMIN'
Set-Value $gpu $cs2 'String' 'SwapEffectUpgradeEnable=1;'
# One startup app per place: Run key, already switched on once; Startup folder, never touched.
$approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved'
Set-Value 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' $test 'String' "C:\x\$test.exe"
Set-Value "$approved\Run" $test 'Binary' ([byte[]](2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0))
$startup = [Environment]::GetFolderPath('Startup')
[void][System.IO.Directory]::CreateDirectory($startup)
$link = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $startup "$test.lnk"))
$link.TargetPath = "$env:SystemRoot\System32\notepad.exe"; $link.Save()
# One of the scheduled tasks of Safe, in case this image has none that is enabled.
$tasks = @(Get-CsTierItems $catalog.ScheduledTasks @{ Tier = 'Safe' } 'Tasks')
$fakeTask = $null
if (-not @(Get-ScheduledTask | Where-Object { $tasks -contains "$($_.TaskPath)$($_.TaskName)" -and $_.State -ne 'Disabled' }).Count) {
    $fakeTask = @{ TaskPath = $tasks[0].Substring(0, $tasks[0].LastIndexOf('\') + 1); TaskName = $tasks[0].Substring($tasks[0].LastIndexOf('\') + 1) }
    Register-ScheduledTask @fakeTask -Action (New-ScheduledTaskAction -Execute 'cmd.exe' -Argument '/c exit') -Force | Out-Null
}
# Sticky Keys at its default, Filter Keys in use.
Set-Value 'HKCU:\Control Panel\Accessibility\StickyKeys' 'Flags' 'String' '510'
Set-Value 'HKCU:\Control Panel\Accessibility\Keyboard Response' 'Flags' 'String' '127'
# What a tweak guide leaves behind: a Nagle value, for -ResetTcp.
$tcpKey = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters'
Set-Value $tcpKey 'TcpAckFrequency' 'DWord' 1
$ownPlan = $catalog.PowerPlan.Plan.Guid

Write-Host "`n######## 1. Safe" -ForegroundColor Cyan
$before = Get-Snapshot $catalog $cs2
[void](Invoke-Apply @{ Tier = 'Safe' })
$changed = @(Compare-Snapshot $before (Get-Snapshot $catalog $cs2))
foreach ($kind in 'reg', 'svc', 'task') {
    $n = @($changed | Where-Object { $_ -like "$kind|*" }).Count
    Write-Host "changed ${kind}: $n"
    Assert ($n -gt 0) "Apply changed $kind entries"
}
$safeServices = @(Get-TierServices $catalog 'Safe'); $safeValues = @(Get-TierValues $catalog 'Safe')
$forbidden = @(Get-AllServices $catalog | Where-Object { $safeServices -notcontains $_ } | ForEach-Object { "svc|$_" }) +
    @(@(Get-TierValues $catalog 'Aggressive', 'Extreme', 'Retired') + @(Get-CsCatalogRegistry $catalog.GPU) | Where-Object { $safeValues -notcontains $_ } | ForEach-Object { "reg|$_" }) +
    'qos|Zazzop-CS2' + 'defender|exclusions'
$hit = @($changed | Where-Object { $forbidden -contains $_ })
Assert (-not $hit.Count) "Safe leaves the settings of the other tiers alone $($hit -join ', ')"
Assert ((Get-Value $layers $cs2) -eq 'String:~ RUNASADMIN') 'Safe leaves compatibility flags alone'
Assert ((Get-Value $gpu $cs2) -like 'String:SwapEffectUpgradeEnable=1;*GpuPreference=2;*') 'GPU preference merged with your own setting'
Assert ((Get-Value "$approved\Run" $test) -like 'Binary:3,*') 'startup app from the Run key switched off'
Assert ((Get-Value "$approved\StartupFolder" "$test.lnk") -like 'Binary:3,*') 'startup app from the Startup folder switched off'
Assert ((Get-Value 'HKCU:\Control Panel\Accessibility\StickyKeys' 'Flags') -eq 'String:506') 'Sticky Keys hotkey off'
Assert ((Get-Value 'HKCU:\Control Panel\Accessibility\Keyboard Response' 'Flags') -eq 'String:127') 'Filter Keys in use: left alone'

Write-Host "`n######## 2. Aggressive on top" -ForegroundColor Cyan
[void](Invoke-Apply @{ Tier = 'Aggressive'; PowerProfile = 'Balanced'; PowerPlanOnLaptop = $true })   # by name: "Auto" leaves virtual machines alone
Assert ((& $module { Get-CsActivePowerPlan }) -eq $ownPlan) 'the own power plan is active'
$mayChange = @(Get-TierServices $catalog 'Aggressive')
$hit = @(Compare-Snapshot $before (Get-Snapshot $catalog $cs2) | Where-Object { $_ -like 'svc|*' -and $mayChange -notcontains $_.Substring(4) })
Assert (-not $hit.Count) "Aggressive leaves the services of Extreme alone $($hit -join ', ')"

Write-Host "`n######## 3. Extreme with every switch on top" -ForegroundColor Cyan
$all = @{ Tier = 'Extreme'; Hags = $true; QosDscp = $true; NoFullscreenOptimizations = $true; DefenderExclusion = $true; ResetTcp = $true; PowerProfile = 'LowLatency'; PowerPlanOnLaptop = $true }
$third = Invoke-Apply $all
$now = Get-Snapshot $catalog $cs2
$changed = @(Compare-Snapshot $before $now)
Assert ((Get-Value $layers $cs2) -eq 'String:~ RUNASADMIN DISABLEDXMAXIMIZEDWINDOWEDMODE') 'compatibility flag added, yours kept'
Assert ($now['qos|Zazzop-CS2'] -eq 'True') 'QoS policy exists'
Assert ((Get-Value 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers' 'HwSchMode') -eq 'DWord:2') 'GPU scheduling set with -Hags'
$hit = @($changed | Where-Object { $_ -like 'other|*' })
Assert (-not $hit.Count) "no service outside the catalog, protected ones included, was switched on or off $($hit -join ', ')"
$retired = @(Get-TierValues $catalog 'Retired' | ForEach-Object { "reg|$_" })
$hit = @($changed | Where-Object { $retired -contains $_ })
Assert (-not $hit.Count) "retired settings are left alone $($hit -join ', ')"
$epp = @($catalog.PowerPlan.Settings | Where-Object { $_.Alias -eq 'PERFEPP' })[0]
Assert ((& $module { param($P, $S) Get-CsPowerValue $P $S.Subgroup $S.Guid } $ownPlan $epp) -eq 0) 'the own power plan switched to LowLatency'
Assert ((Get-Value $tcpKey 'TcpAckFrequency') -eq 'absent') 'the leftover TCP value is gone'
Write-Host "power plan: $($before['power|active']) -> $($now['power|active'])"

Write-Host "`n######## 4. The same again changes nothing" -ForegroundColor Cyan
$n = (Get-OpenBackups).Count
# What this image refused before is tried again; everything else must be as wanted.
$refused = @($third.Items | Where-Object { $_.Status -eq 'Failed' } | ForEach-Object { $_.Text })
$again = Invoke-Apply $all -Preview
$new = @($again.Items | Where-Object { $_.Status -eq 'Planned' -and $refused -notcontains $_.Text } | ForEach-Object { $_.Text })
Assert (-not $new.Count) "a second run plans nothing $($new -join ', ')"
Assert ((Invoke-Apply $all).Changed -eq 0) 'and changes nothing'
Assert ((Get-OpenBackups).Count -eq $n) 'and writes no backup'

Write-Host "`n######## 5. Restore" -ForegroundColor Cyan
$r = Invoke-AsUser { Invoke-CsRestore }
Assert-Same $before (Get-Snapshot $catalog $cs2) 'everything is back as it was'
Assert ((Get-Value $tcpKey 'TcpAckFrequency') -eq 'DWord:1') 'your own TCP value is back'
Assert (-not (& $module { param($P) Test-CsPowerPlan $P } $ownPlan)) 'the own power plan is deleted'
Assert ($r.Left -eq 0 -and $r.Skipped -eq 0 -and $r.Restored -eq $n) "$n backups restored completely"
Assert (-not (Get-OpenBackups).Count) 'no backup left behind'

Write-Host "`n######## 6. Damaged, foreign and tampered backups" -ForegroundColor Cyan
$admins = New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-32-544'
$me = [Security.Principal.WindowsIdentity]::GetCurrent().User
function Save-Backup([string]$Name, $Content, $Owner = $admins) {
    $file = "$backups\backup-$Name.json"
    $text = if ($Content -is [string]) { $Content } else { $Content | ConvertTo-Json -Depth 6 }
    [System.IO.File]::WriteAllText($file, $text)
    $acl = Get-Acl -LiteralPath $file; $acl.SetOwner($Owner); Set-Acl -LiteralPath $file -AclObject $acl
    $file
}
function New-Entry([string]$Path, [string]$Name) {
    $key = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
    if ($key -and $key.GetValueNames() -contains $Name) { @{ Path = $Path; Name = $Name; Existed = $true; Kind = $key.GetValueKind($Name).ToString(); Value = $key.GetValue($Name) } }
    else { @{ Path = $Path; Name = $Name; Existed = $false; Kind = $null; Value = $null } }
}
function New-Backup([string]$Created, $Registry, $Services = @(), [string]$Tool = 'Zazzop CS2 Optimizations') {
    [ordered]@{ Version = 1; Tool = $Tool; Created = $Created; Computer = $env:COMPUTERNAME; User = $me.Value; Steps = @('Privacy'); Registry = @($Registry); Services = @($Services) }
}
$policy = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection'
$good = New-Entry $policy 'DoNotShowFeedbackNotifications'
Set-Value $policy 'DoNotShowFeedbackNotifications' 'DWord' 1
$run = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run'
$defender = 'HKLM:\SYSTEM\CurrentControlSet\Services\WinDefend'
$defenderStart = Get-Value $defender 'Start'
$mixed = Save-Backup '20260102-100000' (New-Backup '2026-01-02T10:00:00' @(
        $good
        @{ Path = $run; Name = $test; Existed = $true; Kind = 'String'; Value = 'C:\x\planted.exe' }
        @{ Path = $policy; Name = 'AllowTelemetry'; Existed = $true; Kind = 'NoSuchKind'; Value = 1 }
    ) @(@{ Name = 'WinDefend'; Start = 4; UserTemplate = $false; UserServiceFlags = $null }))
$damaged = Save-Backup '20260103-100000' '{ "Registry": [ { "Path": "HKLM'
$empty = Save-Backup '20260104-100000' ''
$foreign = Save-Backup '20260105-100000' (New-Backup '2026-01-05T10:00:00' $good @() 'Another tool')
$planted = Save-Backup '20260106-100000' (New-Backup '2026-01-06T10:00:00' $good) $me   # not owned by Administrators
$r = Invoke-AsUser { Invoke-CsRestore }
Assert ($r.Skipped -eq 4) "damaged, empty, foreign and wrongly owned files are skipped ($($r.Skipped))"
Assert ($r.Left -eq 3 -and $r.Restored -eq 0) "three entries that are not ours are rejected ($($r.Left))"
Assert-Same $before (Get-Snapshot $catalog $cs2) 'the good entry was restored all the same'
Assert ((Get-Value $defender 'Start') -eq $defenderStart) 'Defender was not touched'
Assert ((Get-Value $run $test) -eq 'absent') 'the planted startup entry was not written'
foreach ($f in $mixed, $damaged, $empty, $foreign, $planted) { Assert (Test-Path -LiteralPath $f) "$(Split-Path $f -Leaf) stays in place"; Remove-Item -LiteralPath $f }

Write-Host "`n######## 7. A backup made by another account" -ForegroundColor Cyan
Set-Value $policy 'DoNotShowFeedbackNotifications' 'DWord' 1
$other = New-Backup '2026-01-07T10:00:00' @($good, @{ Path = 'HKCU:\Control Panel\Mouse'; Name = 'MouseSpeed'; Existed = $true; Kind = 'String'; Value = '77' })
$other.User = 'S-1-5-21-1-2-3-1001'
$file = Save-Backup '20260107-100000' $other
$r = Invoke-AsUser { Invoke-CsRestore }
Assert-Same $before (Get-Snapshot $catalog $cs2) 'the machine setting is back, and this account keeps its own mouse setting'
$rest = Get-Content -LiteralPath $file -Raw | ConvertFrom-Json
Assert ($r.Left -eq 1 -and @($rest.Registry).Count -eq 1 -and $rest.User -eq $other.User) 'the setting of the other account waits in the backup'
Remove-Item -LiteralPath $file

Write-Host "`n######## 8. scripts\Apply.ps1, then scripts\Restore.ps1" -ForegroundColor Cyan
function Invoke-Script([string]$Name, [string]$Arguments) {
    Write-Host "> $Name $Arguments"
    $p = Start-Process "$env:SystemRoot\System32\WindowsPowerShell\v1.0\powershell.exe" -ArgumentList "-NoProfile -ExecutionPolicy Bypass -File `"$(Join-Path $root $Name)`" $Arguments" -NoNewWindow -PassThru
    [void]$p.Handle; $p.WaitForExit()
    $p.ExitCode
}
# Without Network: in its own process the stand-ins for the adapters do not exist.
$apply = "-Profile SafeCompetitive -Steps $(@($steps | Where-Object { $_ -ne 'Network' }) -join ',')"
# A runner is Windows Server, which the engine refuses. That is worth a test of its own.
Assert ((Invoke-Script 'scripts\Apply.ps1' $apply) -eq 3) 'Apply.ps1 refuses Windows Server'
Assert-Same $before (Get-Snapshot $catalog $cs2) 'and changes nothing'
Assert (-not (Get-OpenBackups).Count) 'and writes no backup'
# A runner may be busy with an update.
$code = Invoke-Script 'scripts\Apply.ps1' "$apply -Ignore Edition,Update"
Assert ($code -in 0, 1) "Apply.ps1 ran to the end (code $code; 1: this image refused some changes, see above)"
Assert (@(Compare-Snapshot $before (Get-Snapshot $catalog $cs2)).Count -gt 20) 'and applied the profile'
$list = @(Get-OpenBackups)
Assert ($list.Count -eq 1) 'and left one backup'
$saved = Get-Content -LiteralPath $list[0].FullName -Raw | ConvertFrom-Json
Assert (@($saved.Registry).Count + @($saved.Services).Count -gt 20) 'with the old values in it'
Assert ((Invoke-Script 'scripts\Restore.ps1' '') -eq 0) 'Restore.ps1 ends without an error'
Assert-Same $before (Get-Snapshot $catalog $cs2) 'everything is back as it was'

Write-Host "`n######## 9. A DNS change of an older version, on the real adapter" -ForegroundColor Cyan
# This version changes no DNS servers any more, but the backups of older ones must still be undone.
function Get-DnsState {
    @(foreach ($a in @(Get-NetAdapter -Physical | Where-Object Status -EQ 'Up')) {
            if (-not @(Get-NetIPInterface -InterfaceIndex $a.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue).Count) { Write-Host "$($a.Name): no IPv4 on it"; continue }
            "$($a.Name)=$((Get-DnsClientServerAddress -InterfaceIndex $a.ifIndex -AddressFamily IPv4).ServerAddresses -join ',')"
        }) -join ';'
}
Remove-Item function:script:Get-NetAdapter -ErrorAction SilentlyContinue
$dns = Get-DnsState
Write-Host "before: $dns"
if ($dns) {
    $entries = @(foreach ($a in @(Get-NetAdapter -Physical | Where-Object Status -EQ 'Up')) {
            if (-not @(Get-NetIPInterface -InterfaceIndex $a.ifIndex -AddressFamily IPv4 -ErrorAction SilentlyContinue).Count) { continue }
            $static = Get-CsStaticDns "$($a.InterfaceGuid)"
            @{ Adapter = $a.Name; Guid = "$($a.InterfaceGuid)"; IPv4 = @($static.IPv4); IPv6 = @($static.IPv6) }
            Set-DnsClientServerAddress -InterfaceIndex $a.ifIndex -ServerAddresses '1.1.1.1', '1.0.0.1'
        })
    $old = New-Backup '2026-01-09T10:00:00' @()
    $old['NicDns'] = $entries
    [void](Save-Backup '20260109-100000' $old)
    Assert ((Get-DnsState) -like '*1.1.1.1*') 'other servers are set'
    Assert ((Invoke-Script 'scripts\Restore.ps1' '') -eq 0) 'Restore.ps1 ends without an error'
    Assert ((Get-DnsState) -eq $dns) 'the old servers are back'
} else { Write-Host 'no physical adapter on this image: skipped' }

# Leave the runner as it was.
Remove-ItemProperty $tcpKey 'TcpAckFrequency'
if ($fakeTask) { Unregister-ScheduledTask @fakeTask -Confirm:$false }
Remove-Item -LiteralPath (Join-Path $startup "$test.lnk")
Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' $test
Remove-Item -LiteralPath $steam -Recurse
Write-Host "`nRound trip clean: $($changed.Count) changes applied and undone." -ForegroundColor Green
exit 0   # sc.exe may have left another exit code behind
