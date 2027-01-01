# Scheduled tasks: telemetry, feedback, maps, store demo, cloud backup. Restore enables them again.
Register-CsStep 'Tasks' 40 'Disable telemetry and consumer scheduled tasks'

# $Names are full task paths, $Patterns match task names in the root folder.
function Get-CsTaskTargets([string[]]$Names, [string[]]$Patterns) {
    $all = @(Get-ScheduledTask -ErrorAction SilentlyContinue)
    if (-not $all.Count) { throw 'Windows returned no scheduled tasks' }
    foreach ($t in $all) { if (Test-CsTaskListed $t $Names $Patterns) { $t } }
}

function Test-CsTaskListed($Task, [string[]]$Names, [string[]]$Patterns) {
    $tn = $Task.TaskName
    $Names -contains "$($Task.TaskPath)$tn" -or ($Task.TaskPath -eq '\' -and @($Patterns | Where-Object { $_ -and $tn -like $_ }).Count -gt 0)
}

# The names and patterns of the chosen tier, without those for something this PC uses.
function Get-CsTaskLists($C, $O) {
    $names = @(Get-CsTierItems $C.ScheduledTasks $O 'Tasks'); $patterns = @(Get-CsTierItems $C.ScheduledTasks $O 'TaskPatterns')
    if (Test-CsKeepOneDrive $O) { $patterns = @($patterns | Where-Object { $_ -notlike 'OneDrive*' }) }
    if (-not (Test-CsTier $O 'Aggressive') -and (Test-CsServiceInUse 'XboxGames')) { $names = @($names | Where-Object { $_ -notlike '*\XblGameSave\*' }) }
    @{ Names = $names; Patterns = $patterns }
}

function Step-Tasks($C, $O) {
    Write-Step 'Scheduled tasks'
    $lists = Get-CsTaskLists $C $O
    foreach ($t in Get-CsTaskTargets $lists.Names $lists.Patterns) {
        if ($t.State -eq 'Disabled') { continue }
        New-CsChange 'Tasks' ([pscustomobject]@{ Path = $t.TaskPath; Name = $t.TaskName }) "disable task $($t.TaskPath)$($t.TaskName)" $null -Note (Get-CsTaskPurpose (Get-CsTaskCategory "$($t.TaskPath)$($t.TaskName)" $C) $C)
    }
}

# Category of a task by its path. Tasks of other software are ThirdParty: only drivers, anti-cheat and updaters are told apart.
function Get-CsTaskCategory([string]$FullName, $Catalog) {
    foreach ($k in $Catalog.ScheduledTasks.Categories) { if (@($k.Match | Where-Object { $FullName -like $_ }).Count) { return $k.Name } }
    'ThirdParty'
}

function Get-CsTaskPurpose([string]$Category, $Catalog) {
    foreach ($k in $Catalog.ScheduledTasks.Categories) { if ($k.Name -eq $Category) { return $k.Why } }
    'belongs to other software: never touched'
}

function Get-CsTaskReport {
    <# One object per scheduled task: category, state and what each profile would do. Read-only. #>
    [CmdletBinding()] param([hashtable]$Options = @{})
    $cat = Get-CsCatalog
    $lists = @{}
    foreach ($t in $script:Tiers) { $lists[$t] = Get-CsTaskLists $cat (Get-CsTierOptions $Options $t) }
    foreach ($task in @(Get-ScheduledTask -ErrorAction SilentlyContinue | Sort-Object TaskPath, TaskName)) {
        $full = "$($task.TaskPath)$($task.TaskName)"
        $row = [ordered]@{ Name = $full; Category = Get-CsTaskCategory $full $cat; State = "$($task.State)" }
        foreach ($t in $script:Tiers) { $row[$t] = if (-not (Test-CsTaskListed $task $lists[$t].Names $lists[$t].Patterns)) { 'Leave' } elseif ("$($task.State)" -eq 'Disabled') { 'Off' } else { 'Disable' } }
        $row['Why'] = Get-CsTaskPurpose $row.Category $cat
        [pscustomobject]$row
    }
}

function Show-CsTaskReport([object[]]$Rows) {
    Write-Step 'Scheduled tasks by category (S A E: what Safe, Aggressive and Extreme do. x = disable, . = leave, - = off already)'
    $mark = @{ Disable = 'x'; Off = '-'; Leave = '.' }
    foreach ($g in @($Rows | Group-Object Category | Sort-Object Name)) {
        Write-Host "`n  $($g.Name) ($($g.Count))" -ForegroundColor Cyan
        foreach ($r in $g.Group) { Write-Host ('    {0} {1} {2}  {3,-9} {4}' -f $mark[$r.Safe], $mark[$r.Aggressive], $mark[$r.Extreme], $r.State, $r.Name) }
    }
}
