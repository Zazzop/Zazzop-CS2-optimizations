# Startup apps: Run keys and Startup folders, switched off the way Task Manager does it.
Register-CsStep 'Startup' 50 'Switch off startup apps (game, voice, driver, security and peripheral software is kept)'

Register-CsRestorable {
    param($Entry)
    $keys = @(Get-CsRunKeys | ForEach-Object { $_.Approved }) + @(Get-CsStartupFolders | ForEach-Object { $_.Approved })
    $keys -contains $Entry.Path -and (-not $Entry.Existed -or $Entry.Kind -eq 'Binary')
}

function Get-CsRunKeys {
    @(
        @{ Run = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'; Approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run' }
        @{ Run = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Run'; Approved = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run' }
        @{ Run = 'HKLM:\SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Run'; Approved = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run32' }
    )
}

function Get-CsStartupFolders {
    @(
        @{ Folder = [Environment]::GetFolderPath('Startup'); Approved = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder' }
        @{ Folder = [Environment]::GetFolderPath('CommonStartup'); Approved = 'HKLM:\SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\StartupFolder' }
    )
}

# Everything that starts at sign-in from the Run keys and the Startup folders, and the value that switches it
# on and off (the same one Task Manager uses: an odd first byte means off).
function Get-CsStartupEntries {
    $found = @(
        foreach ($r in Get-CsRunKeys) {
            if (-not (Test-Path -LiteralPath $r.Run)) { continue }
            $key = Get-Item -LiteralPath $r.Run
            foreach ($name in $key.GetValueNames()) {
                if ($name) { @{ Name = $name; Target = "$($key.GetValue($name))"; Approved = $r.Approved } }
            }
        }
        foreach ($f in Get-CsStartupFolders) {
            if (-not $f.Folder -or -not (Test-Path -LiteralPath $f.Folder)) { continue }
            foreach ($file in @(Get-ChildItem -LiteralPath $f.Folder -File | Where-Object { $_.Name -ne 'desktop.ini' })) {
                @{ Name = $file.Name; Target = Get-CsShortcutTarget $file.FullName; Approved = $f.Approved }
            }
        }
    )
    foreach ($e in $found) {
        $flag = @(Get-CsRegValue $e.Approved $e.Name)
        $off = $flag.Count -gt 0 -and $flag[0] -is [byte] -and ($flag[0] -band 1) -eq 1
        [pscustomobject]@{ Name = $e.Name; Target = $e.Target; Approved = $e.Approved; Off = $off }
    }
}

function Get-CsShortcutTarget([string]$Path) {
    if ($Path -notlike '*.lnk') { return '' }
    try { "$((New-Object -ComObject WScript.Shell).CreateShortcut($Path).TargetPath)" }
    catch { Write-Verbose "Shortcut $Path : $($_.Exception.Message)"; '' }
}

function Step-Startup($C, $O) {
    Write-Step 'Startup apps (kept: game, voice, drivers, peripherals, security/VPN, OEM tools)'
    $keep = '\b(?:' + ($C.Startup.StartupKeep -join '|') + $(if (Test-CsKeepOneDrive $O) { '|onedrive' }) + ')'   # word start only: "rog" must not match "Program Files"
    $mine = @(if (Test-CsOption $O 'KeepStartup') { $O['KeepStartup'] -split ',' | ForEach-Object { $_.Trim() } | Where-Object { $_ } })
    $off = [byte[]](3, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
    foreach ($e in Get-CsStartupEntries) {
        if ($e.Off) { continue }
        $text = "$($e.Name) $($e.Target)"
        # Without the profile folder: "C:\Users\Asus\..." must not keep every app of a user called Asus.
        $plain = $text -replace '[A-Za-z]:\\Users\\[^\\"]+\\', '\'
        if ((Test-CsMatch $plain $keep) -or @($mine | Where-Object { Test-CsMatch $text ([regex]::Escape($_)) }).Count) { Write-Skip "kept: $($e.Name)"; continue }
        New-CsRegChange $e.Approved $e.Name 'Binary' $off "startup off: $($e.Name)"
    }
}
