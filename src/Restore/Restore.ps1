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
    # The kinds of changes backwards too, so that the last thing done is the first one undone.
    $types = @($script:ChangeTypes.Keys); [array]::Reverse($types)
    foreach ($list in $types) {
        # Reverse order, so a value set twice ends at its first (original) state.
        $entries = @(Get-CsBackupEntries $Backup $list); [array]::Reverse($entries)
        $n = 0; $gone = 0
        foreach ($e in $entries) {
            $text = Get-CsEntryText $list $e
            $item = [pscustomobject]@{ List = $list; Entry = $e; Text = $text; Key = $text; Why = '' }
            # Two adapters can have had the same name at different times.
            if ($list -like 'Nic*' -and $e.PSObject.Properties['Guid']) { $item.Key = "$text $($e.Guid)" }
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
    if (-not (Test-Path -LiteralPath $copy)) { Copy-Item -LiteralPath $Result.File -Destination $copy }
    if (-not $Left.Count) { Remove-Item -LiteralPath $Result.File -Force; return }
    foreach ($list in $script:ChangeTypes.Keys) {
        if (-not $Result.Backup.PSObject.Properties[$list]) { continue }
        $items = New-Object System.Collections.ArrayList
        foreach ($l in $Left) { if ($l.List -eq $list) { $items.Insert(0, $l.Entry) } }   # back to the original order
        $Result.Backup.$list = $items
    }
    Write-CsBackupFile $Result.File $Result.Backup
}

function Invoke-CsRestore {
    <#
      Undoes every run, newest first, then moves the finished backups to .\restored.
      Returns one object: Restored (finished backups), Left (entries still to do), Skipped (unreadable files).
    #>
    [CmdletBinding()]
    param([string]$BackupFile)
    $result = [pscustomobject]@{ Restored = 0; Left = 0; Skipped = 0 }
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
                if (-not (Test-CsTrustedFile $f.FullName)) { throw 'not owned by Administrators or SYSTEM' }
                Restore-CsBackup $f.FullName (Read-CsBackup $f.FullName) $catalog
            } catch {
                $result.Skipped++
                Write-Bad "Skipped $($f.Name): $(Get-CsErrorText $_). The other backups are still restored."
            }
        })

    # Filed away only now, so a crash in between just means running Restore again.
    for ($i = 0; $i -lt $runs.Count; $i++) {
        # What an older backup has put back after this one failed is at its original value: nothing left to do.
        $later = @(for ($k = $i + 1; $k -lt $runs.Count; $k++) { $runs[$k].Done })
        $left = @($runs[$i].Left | Where-Object { $later -notcontains "$($_.List)|$($_.Key)" })
        try { Complete-CsBackup $runs[$i] $left } catch { $result.Skipped++; Write-Bad "$(Split-Path $runs[$i].File -Leaf) could not be updated: $(Get-CsErrorText $_)"; continue }
        if ($left.Count) {
            $result.Left += $left.Count
            Write-Bad "$(Split-Path $runs[$i].File -Leaf): $($left.Count) entries are left and stay in the backup. Run Restore again after a reboot."
            if (@($left | Where-Object { $_.Why -eq 'Rejected' }).Count) { Write-Bad 'Rejected entries were not written by this tool: the file may have been edited, or a newer version made it.' }
            if (@($left | Where-Object { $_.Why -eq 'Waiting' }).Count) { Write-Bad 'If you no longer have that adapter, you can delete the backup file.' }
        } else { $result.Restored++ }
    }
    Write-Host "`n  Restored $($result.Restored) of $($files.Count) run(s). Reboot to finish." -ForegroundColor Green
    $result
}
