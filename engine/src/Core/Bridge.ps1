# The calls of cs2opt.exe. src\Bridge.ps1 hands one request in and one answer out; everything the engine prints on
# the way is only status text. A call returns plain data: the app has to turn it into JSON.

# JSON objects become PSCustomObjects, the engine wants a hashtable.
function ConvertTo-CsHashtable($Object) {
    $h = @{}
    if ($Object) { foreach ($p in $Object.PSObject.Properties) { $h[$p.Name] = $p.Value } }
    $h
}

function Get-CsRequestValue($Request, [string]$Name, $Default) {
    if ($Request.PSObject.Properties[$Name] -and $null -ne $Request.$Name) { $Request.$Name } else { $Default }
}

function Invoke-CsBridgeRun($Request) {
    $preview = [bool](Get-CsRequestValue $Request 'preview' $true)
    $options = ConvertTo-CsHashtable (Get-CsRequestValue $Request 'options' $null)
    $steps = @(Get-CsRequestValue $Request 'steps' @())
    $only = @{}; if ($steps.Count) { $only['Steps'] = $steps }
    # A preview shows them as well: better to read "close CS2 first" now than after typing the password.
    # Never ignored: the wrong kind of process and missing rights.
    $skip = @(Get-CsRequestValue $Request 'ignore' @() | Where-Object { $_ -notin 'Process', 'Admin' })
    $checks = @(Test-CsPrerequisites)
    $warnings = @($checks | Where-Object { $_.Status -eq 'warn' })
    $refused = @($checks | Where-Object { $_.Status -eq 'fail' -and $skip -notcontains $_.Id -and -not ($preview -and $_.Id -eq 'Admin') })
    if ($refused.Count -and -not $preview) {
        foreach ($c in $refused) { Write-Bad "$($c.Check): $($c.Detail)" }
        return [pscustomobject]@{ Refused = $refused; Warnings = $warnings; Run = $null }
    }
    [pscustomobject]@{ Refused = $refused; Warnings = $warnings; Run = (Invoke-CsRun -Profile "$($Request.profile)" @only -Options $options -Preview:$preview) }
}

# Every open backup with the state of its entries, for "rollback verify". Live: applied, original or unknown.
function Get-CsBackupCheck {
    [CmdletBinding()] param()
    $script:HwCache = @{}
    if (-not (Test-Path -LiteralPath $script:BackupDir)) { return }
    $catalog = Get-CsCatalog
    $me = [Security.Principal.WindowsIdentity]::GetCurrent().User.Value
    $seen = @{}
    foreach ($f in @(Get-CsBackupFiles)) {   # newest first: an older entry of the same setting says nothing about now
        $row = [pscustomobject]@{ File = $f.Name; Ok = $true; Problem = ''; Entries = @() }
        try {
            if (-not (Test-CsTrustedFile $f.FullName)) { throw 'it does not belong to Administrators or SYSTEM, or others may change it' }
            $backup = Read-CsBackup $f.FullName
        } catch { $row.Ok = $false; $row.Problem = Get-CsErrorText $_; $row; continue }
        $foreign = "$(Get-CsRequestValue $backup 'User' '')" -notin '', $me
        $row.Entries = @(foreach ($list in $script:ChangeTypes.Keys) {
                $entries = @(Get-CsBackupEntries $backup $list)
                for ($i = $entries.Count - 1; $i -ge 0; $i--) {
                    $e = $entries[$i]; $live = 'unknown'; $detail = ''
                    $valid = Test-CsRestoreEntry $list $e $catalog
                    $key = "$list|$(Get-CsEntryKey $list $e)"
                    if (-not $valid) { $detail = 'not a setting of this tool: Restore will refuse it' }
                    elseif ($seen.ContainsKey($key)) { $detail = 'changed again by a newer run' }
                    elseif ($foreign -and $list -eq 'Registry' -and "$($e.Path)" -like 'HKCU:*') { $detail = 'belongs to another account' }
                    else {
                        $back = try { Test-CsReverted $list $e } catch { $null }
                        if ($null -ne $back) { $live = if ($back) { 'original' } else { 'applied' } }
                    }
                    $seen[$key] = $true
                    [pscustomobject]@{ List = $list; Index = $i; Text = (Get-CsEntryText $list $e); Ok = $valid; Live = $live; Detail = $detail }
                }
            })
        $row
    }
}

function Get-CsBridgeExplain($Request) {
    $o = ConvertTo-CsHashtable (Get-CsRequestValue $Request 'options' $null)
    $wanted = @(Get-CsRequestValue $Request 'show' @('Services', 'Tasks', 'Apps', 'Features'))
    $r = [ordered]@{}
    foreach ($part in 'Services', 'Tasks', 'Apps', 'Features') { $r[$part] = @(if ($wanted -contains $part) { Get-CsDebloatReport -Show $part -Options $o }) }
    [pscustomobject]$r
}

function Invoke-CsBridge($Request) {
    <# Runs one request of the app and returns its answer. Unknown calls are refused. #>
    $dir = "$(Get-CsRequestValue $Request 'backupDir' '')"
    if ($dir) { $script:BackupDir = $dir }
    $script:StopFile = "$(Get-CsRequestValue $Request 'stopFile' '')"
    switch ("$($Request.call)") {
        'faceit'  { Get-CsFaceitReport }
        'health'  { Get-CsHealth }
        'audit'   { Get-CsAuditData }
        'state'   { Get-CsState }
        'explain' { Get-CsBridgeExplain $Request }
        'run'     { Invoke-CsBridgeRun $Request }
        'backups' { [pscustomobject]@{ Backups = @(Get-CsBackupCheck) } }
        'restore' {
            # A name, never a path: the request must not be able to point Restore at another folder.
            $name = "$($Request.file)"
            if ($name -notmatch '^backup-[0-9]{8}-[0-9]{6}\.json\z') { throw "Not the name of a backup: $name" }
            Invoke-CsRestore -BackupFile ([System.IO.Path]::Combine($script:BackupDir, $name))
        }
        default   { throw "Unknown call '$($Request.call)'" }
    }
}
