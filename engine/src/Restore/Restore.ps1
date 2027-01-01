# Restore: puts back what the backups hold, newest first, and nothing else. An entry is applied only when its change
# type confirms that this tool may have written it, so an edited or planted backup cannot be used to write settings.

function Test-CsRestoreEntry([string]$List, $Entry, $Catalog) {
    if (-not $script:ChangeTypes.Contains($List)) { return $false }
    try { return @(& $script:ChangeTypes[$List].Validate $Entry $Catalog)[-1] -eq $true }
    catch { Write-Verbose "Unreadable entry in ${List}: $($_.Exception.Message)" }
    $false
}

function Get-CsEntryText([string]$List, $Entry) {
    try { "$(& $script:ChangeTypes[$List].Text $Entry)" } catch { "$List $Entry" }
}

# Tells the settings of one type apart. Two adapters can have had the same name at different times, so their GUID counts too.
function Get-CsEntryKey([string]$List, $Entry) {
    $text = Get-CsEntryText $List $Entry
    if ($List -like 'Nic*' -and $Entry.PSObject.Properties['Guid']) { "$text $($Entry.Guid)" } else { $text }
}

# Returns Done, Gone or Waiting (see Register-CsChangeType). Throws when it could not be done.
function Restore-CsEntry([string]$List, $Entry) { @(& $script:ChangeTypes[$List].Restore $Entry)[-1] }

# Restores one backup. Returns the entries that could not be restored and the ones that were.
function Restore-CsBackup([string]$File, $Backup, $Catalog) {
    Write-Step "Restoring $(Split-Path $File -Leaf) ($(if ($Backup.PSObject.Properties['Created']) { $Backup.Created }))"
    $left = New-Object System.Collections.ArrayList
    $done = New-Object System.Collections.ArrayList
    # HKCU here is the account that runs this. The values of another account would end up in the wrong profile.
    $user = if ($Backup.PSObject.Properties['User']) { "$($Backup.User)" } else { '' }
    $foreign = $user -and $user -ne [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $foreignCount = 0
    if ($Backup.PSObject.Properties['Computer'] -and "$($Backup.Computer)" -ne $env:COMPUTERNAME) { Write-Bad "This backup was made on a PC named $($Backup.Computer). Go on only if that is this PC and it was renamed." }
    # The kinds of changes backwards too, so that the last thing done is the first one undone.
    $types = @($script:ChangeTypes.Keys); [array]::Reverse($types)
    foreach ($list in $types) {
        # Reverse order, so a value set twice ends at its first (original) state.
        $entries = @(Get-CsBackupEntries $Backup $list); [array]::Reverse($entries)
        $n = 0; $gone = 0
        foreach ($e in $entries) {
            $text = Get-CsEntryText $list $e
            $item = [pscustomobject]@{ List = $list; Entry = $e; Text = $text; Key = (Get-CsEntryKey $list $e); Why = '' }
            if (-not (Test-CsRestoreEntry $list $e $Catalog)) { $item.Why = 'Rejected'; Write-Bad "rejected (not a setting of this tool): $text" }
            elseif ($foreign -and $list -eq 'Registry' -and $e.Path -like 'HKCU:*') { $item.Why = 'OtherUser'; $foreignCount++ }
            else {
                try {
                    $how = Restore-CsEntry $list $e
                    if ($how -eq 'Waiting') { $item.Why = 'Waiting'; Write-Bad "not possible now (is the adapter connected, is Defender on?): $text" }
                    elseif ($how -eq 'Gone') { $gone++ }
                    else { $n++ }
                } catch { $item.Why = 'Failed'; Write-Bad "failed: $text ($(Get-CsErrorText $_))" }
            }
            if ($item.Why) { [void]$left.Add($item); continue }
            # The original value of this setting is back, so a later change to it that failed above no longer matters.
            foreach ($x in @($left | Where-Object { $_.List -eq $list -and $_.Key -eq $item.Key })) { $left.Remove($x) }
            [void]$done.Add("$list|$($item.Key)")
        }
        if ($n -or $gone) { Write-Ok "${list}: $n restored$(if ($gone) { ", $gone no longer exist on this PC" })" }
    }
    # Never dropped: a newer version of this tool can still undo them.
    foreach ($list in @(Get-CsUnknownLists $Backup)) {
        $entries = @($Backup.$list)
        foreach ($e in $entries) { [void]$left.Add([pscustomobject]@{ List = $list; Entry = $e; Text = $list; Key = $list; Why = 'Unknown' }) }
        Write-Bad "${list}: $($entries.Count) change(s) this version does not know. They stay in the backup: restore them with the version that made it."
    }
    if ($foreignCount) {
        $name = try { (New-Object Security.Principal.SecurityIdentifier $user).Translate([Security.Principal.NTAccount]).Value } catch { $user }
        Write-Bad "$foreignCount per-user settings belong to $name and stay in the backup. Run Restore from that account to undo them."
    }
    $apps = @(Get-CsBackupEntries $Backup 'AppxRemoved')
    if ($apps.Count) { Write-Bad ('Removed apps are not restored. Reinstall the ones you want from Microsoft Store: ' + ($apps -join ', ')) }
    [pscustomobject]@{ File = $File; Backup = $Backup; Left = $left; Done = $done }
}

# Files a finished backup away. An unfinished one stays in place with only the entries that are left;
# the full original goes to .\restored either way.
function Complete-CsBackup($Result, $Left) {
    $dir = Join-Path $script:BackupDir 'restored'
    if (-not (Test-Path -LiteralPath $dir)) { New-Item -ItemType Directory -Path $dir | Out-Null }
    $copy = Join-Path $dir (Split-Path $Result.File -Leaf)
    if ($copy -eq $Result.File) { return }   # somebody restored a filed backup by hand: keep it
    if (-not (Test-Path -LiteralPath $copy)) {
        # Under another name first: a power cut must not leave half a file that looks like the whole original.
        Copy-Item -LiteralPath $Result.File -Destination "$copy.tmp" -Force
        Move-Item -LiteralPath "$copy.tmp" -Destination $copy
    }
    if (-not $Left.Count) { Remove-Item -LiteralPath $Result.File -Force; return }
    foreach ($list in $script:ChangeTypes.Keys) {
        if (-not $Result.Backup.PSObject.Properties[$list]) { continue }
        $items = New-Object System.Collections.ArrayList
        foreach ($l in $Left) { if ($l.List -eq $list) { $items.Insert(0, $l.Entry) } }   # back to the original order
        $Result.Backup.$list = $items
    }
    Write-CsBackupFile $Result.File $Result.Backup
}

# How many settings of this backup were changed again by a newer run. Undoing only the older run brings back its original
# values, but a later Restore of the newer run would then put the values in between on top of them.
function Get-CsNewerChanges([string]$File, $Backup) {
    $mine = @{}
    foreach ($list in $script:ChangeTypes.Keys) { foreach ($e in @(Get-CsBackupEntries $Backup $list)) { $mine["$list|$(Get-CsEntryKey $list $e)"] = $true } }
    $again = @{}
    $name = Split-Path $File -Leaf
    foreach ($f in @(Get-CsBackupFiles | Where-Object { [string]::CompareOrdinal($_.Name, $name) -gt 0 })) {
        try { $newer = Read-CsBackup $f.FullName } catch { continue }   # Restore of that file says what is wrong with it
        foreach ($list in $script:ChangeTypes.Keys) { foreach ($e in @(Get-CsBackupEntries $newer $list)) { $key = "$list|$(Get-CsEntryKey $list $e)"; if ($mine.ContainsKey($key)) { $again[$key] = $true } } }
    }
    $again.Count
}

# After an older run alone was undone, the PC has its original values. A newer backup still holds the value in between for
# the same settings, and undoing that run later would bring it back. So those entries leave the newer backups.
function Remove-CsSupersededEntries([string]$File, [string[]]$Done) {
    $name = Split-Path $File -Leaf
    foreach ($f in @(Get-CsBackupFiles | Where-Object { [string]::CompareOrdinal($_.Name, $name) -gt 0 })) {
        try {
            if (-not (Test-CsTrustedFile $f.FullName)) { continue }
            $newer = Read-CsBackup $f.FullName
            $left = New-Object System.Collections.ArrayList; $dropped = 0
            foreach ($list in $script:ChangeTypes.Keys) {
                $entries = @(Get-CsBackupEntries $newer $list); [array]::Reverse($entries)
                foreach ($e in $entries) { if ($Done -contains "$list|$(Get-CsEntryKey $list $e)") { $dropped++ } else { [void]$left.Add([pscustomobject]@{ List = $list; Entry = $e }) } }
            }
            foreach ($list in @(Get-CsUnknownLists $newer)) { foreach ($e in @($newer.$list)) { [void]$left.Add([pscustomobject]@{ List = $list; Entry = $e }) } }
            if (-not $dropped) { continue }
            Complete-CsBackup ([pscustomobject]@{ File = $f.FullName; Backup = $newer }) $left
            Write-Skip "$($f.Name): $dropped setting(s) have their original value now and are no longer part of it"
        } catch { Write-Bad "$($f.Name) could not be updated: $(Get-CsErrorText $_)" }
    }
}

function Invoke-CsRestore {
    <#
      Undoes every run, newest first, then moves the finished backups to .\restored. -BackupFile: only this run.
      Returns one object: Restored (finished backups), Left (entries still to do), Skipped (unreadable files),
      Open (the entries still to do, with the reason) and Problems (why a file was skipped).
    #>
    [CmdletBinding()]
    param([string]$BackupFile)
    $result = [pscustomobject]@{ Restored = 0; Left = 0; Skipped = 0; Open = @(); Problems = @() }
    if (-not (Test-CsAdmin)) { throw 'Administrator rights are required.' }
    if (-not (Test-Path $script:BackupDir)) { Write-Skip "Nothing to restore (no $script:BackupDir)"; return $result }
    Initialize-CsBackupDir
    $script:HwCache = @{}
    # @() must wrap the whole "if": it unrolls a single file, and .Count on that throws in strict mode.
    $files = @(if ($BackupFile) { Get-Item -LiteralPath $BackupFile } else { Get-CsBackupFiles })
    if (-not $files.Count) { Write-Skip "Nothing to restore (no backups in $script:BackupDir)"; return $result }
    $other = Get-CsUserMismatch
    if ($other) { Write-Bad "Signed-in user is $other, but this runs as $([Environment]::UserDomainName)\$([Environment]::UserName). Per-user settings of the other account stay in the backup." }
    $catalog = Get-CsCatalog

    $runs = @(foreach ($f in $files) {
            try {
                if (-not (Test-CsTrustedFile $f.FullName)) { throw 'it does not belong to Administrators or SYSTEM, or others may change it' }
                $backup = Read-CsBackup $f.FullName
                $again = if ($BackupFile) { Get-CsNewerChanges $f.FullName $backup } else { 0 }
                if ($again) { Write-Bad "$again setting(s) of this run were changed again by a newer run. To undo everything, run Restore without -BackupFile instead." }
                Restore-CsBackup $f.FullName $backup $catalog
            } catch {
                $result.Skipped++
                $result.Problems += "$($f.Name): $(Get-CsErrorText $_)"
                Write-Bad "Skipped $($f.Name): $(Get-CsErrorText $_)$(if ($files.Count -gt 1) { '. The other backups are still restored' })."
            }
        })

    # Filed away only now, so a crash in between just means running Restore again.
    for ($i = 0; $i -lt $runs.Count; $i++) {
        # What an older backup has put back after this one failed is at its original value: nothing left to do.
        $later = @(for ($k = $i + 1; $k -lt $runs.Count; $k++) { $runs[$k].Done })
        $left = @($runs[$i].Left | Where-Object { $later -notcontains "$($_.List)|$($_.Key)" })
        try { Complete-CsBackup $runs[$i] $left } catch {
            $result.Skipped++
            $result.Problems += "$(Split-Path $runs[$i].File -Leaf) could not be updated: $(Get-CsErrorText $_)"
            Write-Bad $result.Problems[-1]
            continue
        }
        if ($BackupFile) { Remove-CsSupersededEntries $runs[$i].File @($runs[$i].Done) }
        $result.Open += @($left | ForEach-Object { [pscustomobject]@{ List = $_.List; Text = $_.Text; Why = $_.Why } })
        if ($left.Count) {
            $result.Left += $left.Count
            Write-Bad "$(Split-Path $runs[$i].File -Leaf): $($left.Count) entries are left and stay in the backup. Run Restore again after a reboot."
            if (@($left | Where-Object { $_.Why -eq 'Rejected' }).Count) { Write-Bad 'Rejected entries were not written by this tool: the file may have been edited, or a newer version made it.' }
            if (@($left | Where-Object { $_.Why -eq 'Waiting' }).Count) { Write-Bad 'If you no longer have that adapter, you can delete the backup file.' }
        } else { $result.Restored++ }
    }
    Write-Host "`n  Restored $($result.Restored) of $($files.Count) run(s). Choose Restart to finish (Shut down is not enough when Fast Startup is on)." -ForegroundColor Green
    $result
}
