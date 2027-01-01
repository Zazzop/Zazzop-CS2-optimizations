# Backup files: written before the first change, in a folder only administrators can write to.

# Every user may create a folder in ProgramData, so ours could have been put there first: as a link to somewhere else
# (then the lock below would hit that folder, and backups would land in it) or owned by an account that can undo the lock.
function Assert-CsOwnFolder([string]$Path, [switch]$AnyOwner) {
    if (-not (Test-Path -LiteralPath $Path)) { return }
    $item = Get-Item -LiteralPath $Path -Force
    if (-not $item.PSIsContainer) { throw "$Path is a file, not a folder. Delete it and try again." }
    if ($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) { throw "$Path is a link to another folder. This tool did not make it: delete the link and try again." }
    if (-not $AnyOwner -and -not (Test-CsTrustedOwner $Path)) { throw "$Path was not made by an administrator. Look at what is in it, delete it and try again." }
}

function Initialize-CsBackupDir {
    Assert-CsOwnFolder $script:BackupDir
    Assert-CsOwnFolder (Join-Path $script:BackupDir 'restored') -AnyOwner   # inside the locked folder only we can make it
    if (-not (Test-Path -LiteralPath $script:BackupDir)) { New-Item -ItemType Directory -Path $script:BackupDir | Out-Null }
    # ProgramData lets every user create files in subfolders. Lock ours to Administrators + SYSTEM,
    # without inheritance, so a non-admin cannot plant a backup for Restore to apply.
    $acl = New-Object System.Security.AccessControl.DirectorySecurity
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($sid in $script:SidAdmins, $script:SidSystem) {
        $acl.AddAccessRule((New-Object System.Security.AccessControl.FileSystemAccessRule($sid, 'FullControl', 'ContainerInherit, ObjectInherit', 'None', 'Allow')))
    }
    $acl.SetOwner($script:SidAdmins)
    Set-Acl -Path $script:BackupDir -AclObject $acl
}

function Test-CsTrustedOwner([string]$Path) {
    $owner = (Get-Acl -LiteralPath $Path).GetOwner([System.Security.Principal.SecurityIdentifier])
    $owner -eq $script:SidAdmins -or $owner -eq $script:SidSystem
}

# True when nobody but Administrators and SYSTEM may write to it, delete it or change its permissions.
function Test-CsAclLocked($Acl) {
    $write = 0x500D0156   # write data, append, attributes, extended attributes, delete child, delete, change permissions, take ownership, generic all and write
    foreach ($rule in $Acl.GetAccessRules($true, $true, [System.Security.Principal.SecurityIdentifier])) {
        if ("$($rule.AccessControlType)" -ne 'Allow' -or $rule.IdentityReference -in $script:SidAdmins, $script:SidSystem) { continue }
        if ([int]$rule.FileSystemRights -band $write) { return $false }
    }
    $true
}

# A backup is input for code that runs as administrator. The owner alone does not tell: a copy on the desktop can belong
# to Administrators and still be writable for the user, and so for every program the user runs.
function Test-CsTrustedFile([string]$Path) {
    (Test-CsTrustedOwner $Path) -and (Test-CsAclLocked (Get-Acl -LiteralPath $Path)) -and
    -not ([System.IO.File]::GetAttributes($Path) -band [System.IO.FileAttributes]::ReparsePoint)
}

# Name for a new backup. Restore goes by the names, newest first, so a new one always sorts after all others, also when
# the clock was set back (summer time, a dual boot PC) or two runs start in one second.
function Get-CsBackupName([datetime]$Now = (Get-Date)) {
    $invariant = [Globalization.CultureInfo]::InvariantCulture   # another calendar would give another year
    $stamp = $Now.ToString('yyyyMMdd-HHmmss', $invariant)
    $last = @(foreach ($dir in $script:BackupDir, (Join-Path $script:BackupDir 'restored')) {
            Get-ChildItem -LiteralPath $dir -Filter 'backup-*.json' -ErrorAction SilentlyContinue | ForEach-Object { $_.BaseName.Substring(7) } | Where-Object { $_ -match '^[0-9]{8}-[0-9]{6}\z' }
        }) | Sort-Object -Descending | Select-Object -First 1
    $newest = [datetime]::MinValue
    if ($last -and [string]::CompareOrdinal($last, $stamp) -ge 0 -and [datetime]::TryParseExact($last, 'yyyyMMdd-HHmmss', $invariant, 'None', [ref]$newest)) {
        $stamp = $newest.AddSeconds(1).ToString('yyyyMMdd-HHmmss', $invariant)
    }
    "backup-$stamp.json"
}

function New-CsState([string[]]$Steps, [string]$ProfileName, [string]$Tier) {
    $file = Join-Path $script:BackupDir (Get-CsBackupName)
    $state = [ordered]@{
        File     = $file
        Version  = 1
        Tool     = $script:ToolName
        Created  = (Get-Date).ToString('s')
        Computer = $env:COMPUTERNAME
        User     = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value   # whose HKCU values these are
        Profile  = $ProfileName
        Tier     = $Tier
        Steps    = $Steps
    }
    foreach ($type in $script:ChangeTypes.Keys) { $state[$type] = New-Object System.Collections.ArrayList }
    $state['AppxRemoved'] = New-Object System.Collections.ArrayList
    [pscustomobject]$state
}

# Writes a new file next to the old one, flushes it to the disk and swaps the two. A power cut leaves
# either the old or the new backup, never half of one.
function Write-CsBackupFile([string]$Path, $Content) {
    $tmp = "$Path.tmp"
    # Left over from a power cut, or put there before the folder was locked: an existing file would keep its own permissions.
    if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp -Force }
    $utf8 = New-Object System.Text.UTF8Encoding $true
    [byte[]]$bytes = $utf8.GetPreamble() + $utf8.GetBytes(($Content | ConvertTo-Json -Depth 8))
    $stream = [System.IO.File]::Open($tmp, [System.IO.FileMode]::CreateNew, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
    try { $stream.Write($bytes, 0, $bytes.Length); $stream.Flush($true) } finally { $stream.Dispose() }
    $acl = Get-Acl -LiteralPath $tmp
    $acl.SetOwner($script:SidAdmins)
    Set-Acl -LiteralPath $tmp -AclObject $acl
    if (Test-Path -LiteralPath $Path) { [System.IO.File]::Replace($tmp, $Path, [NullString]::Value) }
    else { [System.IO.File]::Move($tmp, $Path) }
}

function Save-CsState($State) {
    if ($script:Preview) { return }
    Write-CsBackupFile $State.File $State
}

function Read-CsBackup([string]$File) {
    $s = Get-Content -LiteralPath $File -Raw -Encoding UTF8 | ConvertFrom-Json
    if ($null -eq $s -or -not $s.PSObject.Properties['Tool'] -or $s.Tool -ne $script:ToolName -or -not $s.PSObject.Properties['Registry']) { throw "this is not a backup of $script:ToolName" }
    $s
}

# Lists of a backup that belong to no change type of this version: a newer version made it, or a module is missing.
function Get-CsUnknownLists($Backup) {
    $known = @($script:ChangeTypes.Keys) + 'AppxRemoved', 'Steps'
    foreach ($p in $Backup.PSObject.Properties) { if ($known -notcontains $p.Name -and $p.Value -is [array] -and $p.Value.Count) { $p.Name } }
}

# A backup of an older version may not know a type yet, so a missing list is normal.
function Get-CsBackupEntries($Backup, [string]$List) {
    if ($Backup.PSObject.Properties[$List]) { $Backup.$List | Where-Object { $null -ne $_ } }
}

function Get-CsBackupFiles {
    @(Get-ChildItem -LiteralPath $script:BackupDir -Filter 'backup-*.json' -ErrorAction Stop | Where-Object { $_.Extension -eq '.json' } | Sort-Object Name -Descending)
}
