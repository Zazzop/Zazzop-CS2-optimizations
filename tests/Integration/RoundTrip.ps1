#requires -Version 5.1
<#
  Applies the default and then the Extended set for real, restores both, and compares the PC before and after.
  Then restores backups written the way version 1.1.0 wrote them.
  Only for throwaway machines: it refuses to run outside CI. Left out: the network adapters themselves, because
  that can drop the runner's connection, and Apps, because it cannot be undone.
#>
$ErrorActionPreference = 'Stop'
if ($env:CI -ne 'true') { throw 'This test changes Windows for real. It only runs in CI.' }

$root = Split-Path -Parent $PSScriptRoot
Import-Module (Join-Path $root 'src\CSFPSOS.psm1') -Force -DisableNameChecking
$module = Get-Module CSFPSOS
# The network step still runs, for its registry value and QoS policy, but sees no adapter.
& $module { function script:Get-CsPhysicalAdapters { @() } }
# A runner has no real GPU. Pretend there is one that supports GPU scheduling; it stays off until a reboot.
& $module {
    function script:Get-CsGpus { [pscustomobject]@{ Name = 'Test GPU'; Vendor = 'NVIDIA'; IsDiscrete = $true; DriverVersion = '1'; DriverDate = '2026-01-01' } }
    function script:Get-CsGpuState { [pscustomobject]@{ HagsSupported = $true; HagsEnabled = $false; HwSchMode = $null; OverlayTestMode = $null; MpoDisabled = $false } }
}

$cfg = Get-CsProfile
$x = $cfg.Extended
$backups = "$env:ProgramData\CS-FPS-OS"
$groups = @($cfg.Groups) + $x.Groups
$defaultServices = @($cfg.Services) + $cfg.UserServices + @($cfg.Groups | ForEach-Object { $_.Services; $_.UserServices })
$otherServices = @($x.Services) + $x.UserServices + @($x.Groups | ForEach-Object { $_.Services; $_.UserServices }) + $cfg.Retired.Services
$defaultValues = @(@($cfg.Registry) + $cfg.ActiveHours | ForEach-Object { "$($_.Path)|$($_.Name)" })
$otherValues = @($x.Registry | ForEach-Object { "$($_.Path)|$($_.Name)" }) + $cfg.Retired.Registry + 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\QoS|Do not use NLA' +
    @($cfg.Gpu.Settings | ForEach-Object { "$($_.Path)|$($_.Name)" })

function Set-Value([string]$Path, [string]$Name, [string]$Kind, $Value) {
    if (-not (Test-Path -LiteralPath $Path)) { New-Item $Path -Force | Out-Null }
    [Microsoft.Win32.Registry]::SetValue(($Path -replace '^HKCU:', 'HKEY_CURRENT_USER' -replace '^HKLM:', 'HKEY_LOCAL_MACHINE'), $Name, $Value, [Microsoft.Win32.RegistryValueKind]$Kind)
}

function Get-Value([string]$Path, [string]$Name) {
    $key = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
    if ($key -and $key.GetValueNames() -contains $Name) { "$($key.GetValueKind($Name)):$(@($key.GetValue($Name, $null, 'DoNotExpandEnvironmentNames')) -join ',')" } else { 'absent' }
}

# --- things a real gaming PC has and a runner does not
# A Steam library with cs2.exe in it, in a folder with characters PowerShell treats as wildcards.
$steam = Join-Path ([System.IO.Path]::GetTempPath()) 'steam [test]'
$cs2 = Join-Path $steam 'steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe'
[void][System.IO.Directory]::CreateDirectory([System.IO.Path]::GetDirectoryName($cs2))
[System.IO.File]::WriteAllText($cs2, 'not a program')
Set-Value 'HKCU:\Software\Valve\Steam' 'SteamPath' 'String' ($steam -replace '\\', '/')
$layers = 'HKCU:\Software\Microsoft\Windows NT\CurrentVersion\AppCompatFlags\Layers'
$gpu = 'HKCU:\Software\Microsoft\DirectX\UserGpuPreferences'
Set-Value $layers $cs2 'String' '~ RUNASADMIN'
Set-Value $gpu $cs2 'String' 'SwapEffectUpgradeEnable=1;'
# One startup app per place: Run key, already switched on once; Startup folder, never touched.
$approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved'
Set-Value 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' 'CsFpsOsTest' 'String' 'C:\x\CsFpsOsTest.exe'
Set-Value "$approved\Run" 'CsFpsOsTest' 'Binary' ([byte[]](2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0))
$startup = [Environment]::GetFolderPath('Startup')
[void][System.IO.Directory]::CreateDirectory($startup)
$link = (New-Object -ComObject WScript.Shell).CreateShortcut((Join-Path $startup 'CsFpsOsTest.lnk'))
$link.TargetPath = "$env:SystemRoot\System32\notepad.exe"; $link.Save()
# An Edge updater task, in case this image has none that is enabled.
Register-ScheduledTask -TaskPath '\' -TaskName 'MicrosoftEdgeUpdateTaskCsFpsOsTest' -Action (New-ScheduledTaskAction -Execute 'cmd.exe' -Argument '/c exit') -Force | Out-Null
# Sticky Keys at its default, Filter Keys in use.
Set-Value 'HKCU:\Control Panel\Accessibility\StickyKeys' 'Flags' 'String' '510'
Set-Value 'HKCU:\Control Panel\Accessibility\Keyboard Response' 'Flags' 'String' '127'

function Get-Snapshot {
    $snap = [ordered]@{}
    foreach ($id in $defaultValues + $otherValues) {
        $path, $name = $id -split '\|', 2
        $snap["reg|$id"] = Get-Value $path $name
    }
    $snap["reg|$layers|cs2"] = Get-Value $layers $cs2
    $snap["reg|$gpu|cs2"] = Get-Value $gpu $cs2
    $startupKeys = foreach ($hive in 'HKCU:', 'HKLM:') { foreach ($sub in 'Run', 'Run32', 'StartupFolder') { "$($approved -replace '^HKCU:', $hive)\$sub" } }
    foreach ($key in $startupKeys) {
        $item = Get-Item -LiteralPath $key -ErrorAction SilentlyContinue
        if ($item) { foreach ($n in $item.GetValueNames()) { $snap["reg|$key|$n"] = Get-Value $key $n } }
    }
    $snap["reg|$approved\StartupFolder|CsFpsOsTest.lnk"] = Get-Value "$approved\StartupFolder" 'CsFpsOsTest.lnk'
    foreach ($s in $defaultServices + $otherServices | Select-Object -Unique) {
        $key = Get-Item "HKLM:\SYSTEM\CurrentControlSet\Services\$s" -ErrorAction SilentlyContinue
        $snap["svc|$s"] = if ($key) { "$($key.GetValue('Start'))/$($key.GetValue('UserServiceFlags'))" } else { 'absent' }
    }
    foreach ($t in Get-ScheduledTask) { $snap["task|$($t.TaskPath)$($t.TaskName)"] = [string]($t.State -ne 'Disabled') }
    $snap['qos|CS-FPS-OS CS2'] = [string][bool](Get-NetQosPolicy -Name 'CS-FPS-OS CS2' -ErrorAction SilentlyContinue)
    $snap
}

# Tasks that Windows itself adds in the meantime do not count.
function Compare-Snapshot($A, $B) { @(@($A.Keys) + @($B.Keys | Where-Object { $_ -notlike 'task|*' }) | Sort-Object -Unique | Where-Object { $A[$_] -ne $B[$_] }) }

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

function Invoke-Apply([hashtable]$Options) {
    $r = @(Invoke-AsUser { Invoke-CsRun -Steps Services, Tweaks, Tasks, Network, CS2, Gpu -Options $Options })
    Assert ($r.Count -eq 1) 'the run returns exactly one object'
    Write-Host "changed $($r[0].Changed), failed $($r[0].Failed), stopped steps: $($r[0].FailedSteps -join ', ')"
    Assert (-not $r[0].FailedSteps.Count) 'no step stopped early'
    $r[0]
}

function Get-OpenBackups { @(Get-ChildItem "$backups\backup-*.json" -ErrorAction SilentlyContinue) }

Write-Host "`n######## 1. Default set" -ForegroundColor Cyan
$before = Get-Snapshot
[void](Invoke-Apply @{})
$default = Get-Snapshot
$changed = @(Compare-Snapshot $before $default)
foreach ($kind in 'reg', 'svc', 'task') {
    $n = @($changed | Where-Object { $_ -like "$kind|*" }).Count
    Write-Host "changed ${kind}: $n"
    if (-not $n) { throw "Apply changed no $kind entry" }
}
$forbidden = @($otherServices | Where-Object { $defaultServices -notcontains $_ } | ForEach-Object { "svc|$_" }) + @($otherValues | ForEach-Object { "reg|$_" }) + 'qos|CS-FPS-OS CS2'
$hit = @($changed | Where-Object { $forbidden -contains $_ })
Assert (-not $hit.Count) "the default set leaves Extended and retired settings alone $($hit -join ', ')"
Assert ((Get-Value $layers $cs2) -eq 'String:~ RUNASADMIN') 'the default set leaves compatibility flags alone'
Assert ((Get-Value $gpu $cs2) -eq 'String:SwapEffectUpgradeEnable=1;GpuPreference=2;') 'GPU preference merged with your own setting'
Assert ((Get-Value "$approved\Run" 'CsFpsOsTest') -like 'Binary:3,*') 'startup app from the Run key switched off'
Assert ((Get-Value "$approved\StartupFolder" 'CsFpsOsTest.lnk') -like 'Binary:3,*') 'startup app from the Startup folder switched off'
Assert ((Get-Value 'HKCU:\Control Panel\Accessibility\StickyKeys' 'Flags') -eq 'String:506') 'Sticky Keys hotkey off'
Assert ((Get-Value 'HKCU:\Control Panel\Accessibility\Keyboard Response' 'Flags') -eq 'String:127') 'Filter Keys in use: left alone'
$protected = @($cfg.Protected | Where-Object { $s = Get-Service -Name $_ -ErrorAction SilentlyContinue; $s -and $s.StartType -eq 'Disabled' })
Write-Host "protected services that are disabled on this image: $($protected -join ', ')"

Write-Host "`n######## 2. Extended set on top" -ForegroundColor Cyan
[void](Invoke-Apply @{ Extended = $true; Hags = $true })
$extended = Get-Snapshot
$changed = @(Compare-Snapshot $before $extended)
Assert ((Get-Value $layers $cs2) -eq 'String:~ RUNASADMIN DISABLEDXMAXIMIZEDWINDOWEDMODE') 'compatibility flag added, yours kept'
Assert ($extended['qos|CS-FPS-OS CS2'] -eq 'True') 'QoS policy exists'
Assert ((Get-Value 'HKLM:\SYSTEM\CurrentControlSet\Control' 'SvcHostSplitThresholdInKB') -eq 'DWord:-1') 'svchost grouping set'
Assert ((Get-Value 'HKLM:\SYSTEM\CurrentControlSet\Control\GraphicsDrivers' 'HwSchMode') -eq 'DWord:2') 'GPU scheduling set with -Hags'
$hit = @($changed | Where-Object { ($cfg.Retired.Services | ForEach-Object { "svc|$_" }) + ($cfg.Retired.Registry | ForEach-Object { "reg|$_" }) -contains $_ })
Assert (-not $hit.Count) "Extended leaves retired settings alone $($hit -join ', ')"

Write-Host "`n######## 3. The same again changes nothing" -ForegroundColor Cyan
$n = (Get-OpenBackups).Count
$again = Invoke-Apply @{ Extended = $true; Hags = $true }
Assert ($again.Changed -eq 0) 'a second run finds nothing to change'
Assert ((Get-OpenBackups).Count -eq $n) 'and writes no backup'

Write-Host "`n######## 4. Restore" -ForegroundColor Cyan
$r = Invoke-AsUser { Invoke-CsRestore }
Assert-Same $before (Get-Snapshot) 'everything is back as it was'
Assert ($r.Left -eq 0 -and $r.Skipped -eq 0 -and $r.Restored -eq $n) "$n backups restored completely"
Assert (-not (Get-OpenBackups).Count) 'no backup left behind'

Write-Host "`n######## 5. A backup from version 1.1.0 with settings this version no longer changes" -ForegroundColor Cyan
function Save-OldBackup([string]$Name, $Content) {
    $file = "$backups\backup-$Name.json"
    $Content | ConvertTo-Json -Depth 6 | Set-Content $file -Encoding UTF8
    $acl = Get-Acl $file; $acl.SetOwner((New-Object System.Security.Principal.SecurityIdentifier 'S-1-5-32-544')); Set-Acl $file $acl
    $file
}
function New-OldEntry([string]$Path, [string]$Name) {
    $key = Get-Item -LiteralPath $Path -ErrorAction SilentlyContinue
    if ($key -and $key.GetValueNames() -contains $Name) { @{ Path = $Path; Name = $Name; Existed = $true; Kind = $key.GetValueKind($Name).ToString(); Value = $key.GetValue($Name) } }
    else { @{ Path = $Path; Name = $Name; Existed = $false; Kind = $null; Value = $null } }
}
$old = [ordered]@{
    File = 'x'; Version = 2; Created = '2026-12-11T10:00:00'; Computer = $env:COMPUTERNAME; Steps = @('Services', 'Tweaks', 'Tasks', 'Network')
    Registry = @(); Services = @(); Tasks = @(); Defender = @(); NicProps = @(); NicBindings = @(); NicPower = @(); QosPolicies = @(); Features = @(); AppxRemoved = @('Microsoft.BingNews')
}
foreach ($id in $cfg.Retired.Registry) {
    $path, $name = $id -split '\|', 2
    $old.Registry += New-OldEntry $path $name
    Set-Value $path $name 'DWord' 1
}
$telemetry = 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\DataCollection'
$old.Registry += New-OldEntry $telemetry 'AllowTelemetry'
Set-Value $telemetry 'AllowTelemetry' 'DWord' 0
foreach ($s in $cfg.Retired.Services) {
    $path = "HKLM:\SYSTEM\CurrentControlSet\Services\$s"
    $key = Get-Item $path -ErrorAction SilentlyContinue
    if (-not $key -or $null -eq $key.GetValue('Start') -or $key.GetValue('Start') -eq 4) { continue }
    $start = $key.GetValue('Start')
    try { Set-Value $path 'Start' 'DWord' 4 } catch { Write-Host "$s cannot be changed on this image, left out"; continue }
    $old.Services += @{ Name = $s; Start = $start; UserTemplate = $false; UserServiceFlags = $null }
}
foreach ($t in Get-ScheduledTask) {
    $retired = $cfg.Retired.Tasks -contains "$($t.TaskPath)$($t.TaskName)" -or ($t.TaskPath -eq '\' -and $t.TaskName -like 'MicrosoftEdgeUpdateTask*')
    if (-not $retired -or $t.State -eq 'Disabled') { continue }
    $old.Tasks += @{ Path = $t.TaskPath; Name = $t.TaskName }
    Disable-ScheduledTask -TaskPath $t.TaskPath -TaskName $t.TaskName | Out-Null
}
# A retired adapter setting on the real adapter, at the value it already has: accepted, and nothing to write.
foreach ($p in @(Get-NetAdapter | Get-NetAdapterAdvancedProperty -ErrorAction SilentlyContinue | Where-Object { $cfg.Retired.NicProperties -contains $_.RegistryKeyword } | Select-Object -First 1)) {
    $old.NicProps += @{ Adapter = $p.Name; Guid = "$((Get-NetAdapter -Name $p.Name).InterfaceGuid)"; Keyword = $p.RegistryKeyword; Value = "$(@($p.RegistryValue)[0])" }
}
Write-Host "old backup: $($old.Registry.Count) values, $($old.Services.Count) services, $($old.Tasks.Count) tasks, $($old.NicProps.Count) adapter settings"
Assert ($old.Services.Count -gt 0 -and $old.Tasks.Count -gt 0) 'this image has retired services and tasks to test with'
$file = Save-OldBackup '20261211-100000' $old

$r = Invoke-AsUser { Invoke-CsRestore -Retired }
Assert ($r.Left -eq 0) 'every retired entry could be restored'
$rest = Get-Content $file -Raw | ConvertFrom-Json
Assert (@($rest.Registry).Count -eq 1 -and @($rest.Services).Count -eq 0 -and @($rest.Tasks).Count -eq 0) 'the backup now holds only what is still in use'
Assert ((Get-Value $telemetry 'AllowTelemetry') -eq 'DWord:0') '-Retired leaves the rest alone'
$r = Invoke-AsUser { Invoke-CsRestore }
Assert-Same $before (Get-Snapshot) 'the old backup is undone completely'
Assert ($r.Restored -eq 1 -and -not (Get-OpenBackups).Count) 'and filed away'

Write-Host "`n######## 6. A damaged backup, and one with an entry that is not ours" -ForegroundColor Cyan
Set-Value $telemetry 'AllowTelemetry' 'DWord' 0
$mixed = [ordered]@{ Version = 2; Created = '2026-12-12T10:00:00'; Registry = @($old.Registry | Where-Object { $_.Name -eq 'AllowTelemetry' }); Services = @(@{ Name = 'WinDefend'; Start = 4; UserTemplate = $false; UserServiceFlags = $null }) }
$file = Save-OldBackup '20261212-100000' $mixed
$defenderStart = Get-Value 'HKLM:\SYSTEM\CurrentControlSet\Services\WinDefend' 'Start'
$damaged = "$backups\backup-20261213-100000.json"
Set-Content $damaged '{ "Registry": [ { "Path": "HKLM'
$r = Invoke-AsUser { Invoke-CsRestore }
Assert ($r.Skipped -eq 1 -and $r.Left -eq 1 -and $r.Restored -eq 0) 'damaged file skipped, foreign entry rejected'
Assert-Same $before (Get-Snapshot) 'the good entry was restored all the same'
Assert ((Get-Value 'HKLM:\SYSTEM\CurrentControlSet\Services\WinDefend' 'Start') -eq $defenderStart) 'the foreign entry was not applied'
Assert ((Test-Path $file) -and (Test-Path $damaged)) 'both files stay in place'
Remove-Item $file, $damaged

Write-Host "`n######## 7. A backup made by another account" -ForegroundColor Cyan
Set-Value $telemetry 'AllowTelemetry' 'DWord' 0
$mouse = 'HKCU:\Control Panel\Mouse'
$other = [ordered]@{
    Version = 3; Created = '2026-12-14T10:00:00'; User = 'S-1-5-21-1-2-3-1001'; Services = @()
    Registry = @($mixed.Registry) + @(@{ Path = $mouse; Name = 'MouseSpeed'; Existed = $true; Kind = 'String'; Value = '77' })
}
$file = Save-OldBackup '20261214-100000' $other
$r = Invoke-AsUser { Invoke-CsRestore }
Assert-Same $before (Get-Snapshot) 'the machine setting is back, and this account keeps its own mouse setting'
$rest = Get-Content $file -Raw | ConvertFrom-Json
Assert ($r.Left -eq 1 -and @($rest.Registry).Count -eq 1 -and $rest.User -eq $other.User) 'the setting of the other account waits in the backup'
Remove-Item $file

# Leave the runner as it was.
Remove-Item (Join-Path $startup 'CsFpsOsTest.lnk')
Remove-ItemProperty 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run' 'CsFpsOsTest'
Remove-Item -LiteralPath $steam -Recurse
Unregister-ScheduledTask -TaskName 'MicrosoftEdgeUpdateTaskCsFpsOsTest' -Confirm:$false
Write-Host "`nRound trip clean: $($changed.Count) changes applied and undone." -ForegroundColor Green
exit 0   # sc.exe may have left another exit code behind
