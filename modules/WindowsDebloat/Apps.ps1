# Built-in apps: the one step that cannot be undone. It always runs last.
Register-CsStep 'Apps' 900 'Remove built-in apps (NOT undoable)' -Direct

# Desktop, Documents or Pictures inside the OneDrive folder: uninstalling OneDrive would leave the user with
# files that exist only online.
function Test-CsOneDriveBackup {
    if (-not $env:OneDrive) { return $false }
    foreach ($folder in 'Desktop', 'MyDocuments', 'MyPictures') {
        $path = [Environment]::GetFolderPath($folder)
        if ($path -and $path.StartsWith($env:OneDrive, [StringComparison]::OrdinalIgnoreCase)) { return $true }
    }
    $false
}

# When another account is signed in, its folders cannot be checked from here, so OneDrive stays.
function Test-CsKeepOneDrive($O) { -not (Test-CsTier $O 'Aggressive') -or (Test-CsOption $O 'KeepOneDrive') -or (Test-CsOneDriveBackup) -or [bool](Get-CsUserMismatch) }

function Uninstall-CsOneDrive {
    $exe = @("$env:LOCALAPPDATA\Microsoft\OneDrive\OneDrive.exe", "$env:ProgramFiles\Microsoft OneDrive\OneDrive.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
    $running = @(Get-Process OneDrive -ErrorAction SilentlyContinue)
    if (-not $exe -and -not $running.Count) { Write-Skip 'not installed'; return $false }
    if ($script:Preview) { Write-Ok 'uninstall OneDrive'; return $true }
    # /shutdown finishes what it is writing, unlike killing it. Never start the copy in LOCALAPPDATA:
    # every program of the user can replace that file, and this process has administrator rights.
    $machineWide = "$env:ProgramFiles\Microsoft OneDrive\OneDrive.exe"
    if ($running.Count -and (Test-Path -LiteralPath $machineWide)) {
        Start-CsAndWait $machineWide '/shutdown'
        Start-Sleep -Seconds 3
    }
    Get-Process OneDrive -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    # From the installed package, not from PATH: that leads to a folder the user can write to.
    $package = Get-AppxPackage Microsoft.DesktopAppInstaller -ErrorAction SilentlyContinue | Select-Object -Last 1
    $winget = if ($package) { Join-Path $package.InstallLocation 'winget.exe' }
    if ($winget -and (Test-Path -LiteralPath $winget)) { Start-CsAndWait $winget 'uninstall --id Microsoft.OneDrive -e --silent --disable-interactivity --accept-source-agreements' }
    $setup = @("$env:SystemRoot\System32\OneDriveSetup.exe", "$env:SystemRoot\SysWOW64\OneDriveSetup.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
    if ($setup) { Start-CsAndWait $setup '/uninstall' }
    if ($exe -and (Test-Path $exe)) { throw 'OneDrive is still installed: remove it in Settings > Apps' }
    Write-Ok 'OneDrive uninstalled'
    $true
}

function Get-CsAppTargets($Data, $O) {
    Get-CsTierItems $Data $O 'Appx'
    $gameBar = @(Get-CsTierItems $Data $O 'AppxGameBar')
    if (-not $gameBar.Count) { return }
    if (Test-CsHardware 'DualCcdX3D') { Write-Skip 'Xbox Game Bar: kept. Windows uses it on this CPU to run games on the V-Cache cores' }
    else { $gameBar }
}

function Invoke-CsApps($State, $C, $O) {
    $clock = [System.Diagnostics.Stopwatch]::StartNew()
    $items = New-Object System.Collections.ArrayList
    function Add-Item([string]$Text, [string]$Status, [string]$Detail) { [void]$items.Add((New-CsResultItem 'Apps' $Text $Status $Detail)) }
    if (Test-CsTier $O 'Aggressive') {
        Write-Step 'OneDrive (files that are already on this PC stay in the OneDrive folder)'
        if (Test-CsKeepOneDrive $O) {
            Write-Skip $(if (Test-CsOneDriveBackup) { 'kept: your Desktop, Documents or Pictures are inside it. Stop the backup in the OneDrive settings first' } else { 'kept' })
        } else {
            try { if (Uninstall-CsOneDrive) { Add-Item 'uninstall OneDrive' $(if ($script:Preview) { 'Planned' } else { 'Done' }) '' } } catch { Add-Item 'uninstall OneDrive' 'Failed' (Get-CsErrorText $_); Write-Bad "OneDrive: $(Get-CsErrorText $_)" }
        }
    }

    Write-Step 'Built-in apps (not restorable; reinstall from Microsoft Store)'
    # Both cmdlets throw terminating errors without admin rights (preview): fall back to the current user.
    $installed = try { @(Get-AppxPackage -AllUsers -ErrorAction Stop) } catch { @(Get-AppxPackage -ErrorAction SilentlyContinue) }
    $prov = try { @(Get-AppxProvisionedPackage -Online -ErrorAction Stop) } catch { @() }
    foreach ($name in @(Get-CsAppTargets $C.WindowsDebloat $O)) {
        if (Test-CsAppProtected $name $C) { Add-Item "remove $name" 'Blocked' 'protected app'; Write-Bad "blocked by the FACEIT guard: $name"; continue }
        $pkgs = @($installed | Where-Object { $_.Name -eq $name }); $pps = @($prov | Where-Object { $_.DisplayName -eq $name })
        if (-not ($pkgs.Count + $pps.Count)) { continue }
        if ($script:Preview) { Write-Ok "remove $name"; Add-Item "remove $name" 'Planned' ''; continue }
        $hit = $false
        foreach ($pkg in $pkgs) {
            try { Remove-AppxPackage -Package $pkg.PackageFullName -AllUsers -ErrorAction Stop; $hit = $true }
            catch {
                try { Remove-AppxPackage -Package $pkg.PackageFullName -ErrorAction Stop; $hit = $true }
                catch { Add-Item "remove $name" 'Failed' (Get-CsErrorText $_); Write-Bad "$name : $(Get-CsErrorText $_)" }
            }
        }
        foreach ($pp in $pps) {
            try { Remove-AppxProvisionedPackage -Online -PackageName $pp.PackageName -ErrorAction Stop | Out-Null; $hit = $true }
            catch { Add-Item "remove $name (copy for new users)" 'Failed' (Get-CsErrorText $_); Write-Bad "$name (copy for new users): $(Get-CsErrorText $_)" }
        }
        if ($hit) { [void]$State.AppxRemoved.Add($name); Add-Item "remove $name" 'Done' ''; Write-Ok "removed $name" }
    }
    if ($State.AppxRemoved.Count) { Save-CsState $State }
    Write-CsDuration 'Apps' $clock.Elapsed.TotalSeconds 0
    $items
}
