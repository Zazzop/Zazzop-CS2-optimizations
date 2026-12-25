# Backup files: written before the first change, in a folder only administrators can write to.

function Initialize-CsBackupDir {
    if (-not (Test-Path $script:BackupDir)) { New-Item -ItemType Directory -Path $script:BackupDir | Out-Null }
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

function Test-CsTrustedFile([string]$Path) {
    $owner = (Get-Acl -LiteralPath $Path).GetOwner([System.Security.Principal.SecurityIdentifier])
    $owner -eq $script:SidAdmins -or $owner -eq $script:SidSystem
}

function New-CsState([string[]]$Steps) {
    $file = Join-Path $script:BackupDir ("backup-{0}.json" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
    while ([System.IO.File]::Exists($file)) {   # two runs in one second: never overwrite a backup
        Start-Sleep -Milliseconds 300
        $file = Join-Path $script:BackupDir ("backup-{0}.json" -f (Get-Date -Format 'yyyyMMdd-HHmmss'))
    }
    $state = [ordered]@{
        File     = $file
        Version  = 1
        Tool     = $script:ToolName
        Created  = (Get-Date).ToString('s')
        Computer = $env:COMPUTERNAME
        User     = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value   # whose HKCU values these are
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
    $utf8 = New-Object System.Text.UTF8Encoding $true
    [byte[]]$bytes = $utf8.GetPreamble() + $utf8.GetBytes(($Content | ConvertTo-Json -Depth 8))
    $stream = [System.IO.File]::Open($tmp, [System.IO.FileMode]::Create, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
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

# A backup of an older version may not know a type yet, so a missing list is normal.
function Get-CsBackupEntries($Backup, [string]$List) {
    if ($Backup.PSObject.Properties[$List]) { $Backup.$List | Where-Object { $null -ne $_ } }
}

function Get-CsBackupFiles {
    @(Get-ChildItem $script:BackupDir -Filter 'backup-*.json' -ErrorAction SilentlyContinue | Where-Object { $_.Extension -eq '.json' } | Sort-Object Name -Descending)
}
