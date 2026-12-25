# Scheduled tasks: telemetry, feedback, maps, store demo. Restore enables them again.
Register-CsStep 'Tasks' 40 'Disable telemetry and consumer scheduled tasks'

# $Names are full task paths, $Patterns match task names in the root folder.
function Get-CsTaskTargets([string[]]$Names, [string[]]$Patterns) {
    $all = @(Get-ScheduledTask -ErrorAction SilentlyContinue)
    if (-not $all.Count) { throw 'Windows returned no scheduled tasks' }
    foreach ($t in $all) {
        $tn = $t.TaskName
        if ($Names -contains "$($t.TaskPath)$tn" -or ($t.TaskPath -eq '\' -and @($Patterns | Where-Object { $_ -and $tn -like $_ }).Count)) { $t }
    }
}

function Step-Tasks($C, $O) {
    Write-Step 'Scheduled tasks'
    $names = @(Get-CsTierItems $C.ScheduledTasks $O 'Tasks'); $patterns = @(Get-CsTierItems $C.ScheduledTasks $O 'TaskPatterns')
    if (Test-CsKeepOneDrive $O) { $patterns = @($patterns | Where-Object { $_ -notlike 'OneDrive*' }) }
    foreach ($t in Get-CsTaskTargets $names $patterns) {
        if ($t.State -eq 'Disabled') { continue }
        New-CsChange 'Tasks' ([pscustomobject]@{ Path = $t.TaskPath; Name = $t.TaskName }) "disable task $($t.TaskPath)$($t.TaskName)" $null
    }
}
