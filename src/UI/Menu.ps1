# The console menu: draws the data of MenuData.ps1 and runs what is chosen, each script in its own process.
# Made for a classic 80x25 console, ASCII only.
$script:MenuWidth = 78

function Limit-CsText([string]$Text, [int]$Width) { if ($Text.Length -le $Width) { $Text } else { $Text.Substring(0, $Width - 2) + '..' } }

function Get-CsMenuHeader([string]$Version) {
    $inner = $script:MenuWidth - 2
    $title = 'ZAZZOP CS2 OPTIMIZATIONS'; $v = "v$Version"
    $left = [int][math]::Floor(($inner - $title.Length) / 2)
    $line = '+' + ('-' * $inner) + '+'
    $line
    '|' + (' ' * $left) + $title + $v.PadLeft($inner - $left - $title.Length - 2) + '  |'
    $line
}

# The names without what every name has, so that the line fits.
function Get-CsShortName([string]$Name) {
    $n = $Name -replace '\((R|TM|C)\)', '' -replace '\b\d+-Core\b', '' -replace '\b(NVIDIA|GeForce|AMD|Intel|Core|Graphics|CPU|Processor|Laptop GPU)\b', '' -replace '@.*$', '' -replace '\bwith\b.*$', ''
    ($n -replace '\s+', ' ').Trim()
}

function Format-CsMenuStatus($Status) {
    $tail = " | admin: $(if ($Status.Admin) { 'yes' } else { 'no' }) | backups: $($Status.Backups)"
    $head = "  Win $($Status.Windows)"
    $room = $script:MenuWidth - $tail.Length - $head.Length - 6
    $cpu = Limit-CsText (Get-CsShortName $Status.Cpu) ([int][math]::Floor($room / 2))
    $gpu = Limit-CsText (Get-CsShortName $Status.Gpu) ($room - $cpu.Length)
    "$head | $cpu | $gpu$tail"
}

function Get-CsMenuStatus {
    $s = Get-CsPcState
    $gpu = @(Get-CsPcSummary | ForEach-Object { $_.Gpu })
    # Only administrators can look into the folder.
    $backups = if (-not (Test-Path -LiteralPath $script:BackupDir)) { 'none' } elseif ($s.Admin) { "$(@(Get-CsBackupFiles).Count)" } else { 'present' }
    [pscustomobject]@{ Windows = "$($s.Build).$($s.Revision)"; Cpu = Get-CsCpuName; Gpu = $(if ($gpu.Count) { $gpu[0] } else { 'no GPU' }); Admin = $s.Admin; Backups = $backups }
}

# The lines of one menu page as text. $Title is empty for the main menu.
function Format-CsMenuPage([object[]]$Items, [string]$Version, $Status, [string]$Title) {
    Get-CsMenuHeader $Version
    Format-CsMenuStatus $Status
    if ($Title) { ''; "  $Title" }
    ''
    foreach ($i in $Items) { "  $("[$($i.Key)]".PadLeft(4)) $($i.Title)" }
    "  $('[0]'.PadLeft(4)) $(if ($Title) { 'Back' } else { 'Exit' })"
}

function Show-CsMenuPage([string[]]$Lines) {
    try { Clear-Host } catch { Write-Verbose 'No console to clear' }
    for ($n = 0; $n -lt $Lines.Count; $n++) {
        $color = if ($n -lt 3) { 'Cyan' } elseif ($n -eq 3) { 'DarkGray' } else { 'Gray' }
        Write-Host $Lines[$n] -ForegroundColor $color
    }
}

# Why a script does not take these parameters, or an empty text. Reads its param block without running it.
function Get-CsParameterProblem([string]$Path, [hashtable]$Parameters) {
    $ast = [System.Management.Automation.Language.Parser]::ParseFile($Path, [ref]$null, [ref]$null)
    $known = @(if ($ast.ParamBlock) {
            foreach ($p in $ast.ParamBlock.Parameters) {
                $p.Name.VariablePath.UserPath
                foreach ($a in $p.Attributes) { if ($a.TypeName.Name -eq 'Alias') { foreach ($x in $a.PositionalArguments) { $x.SafeGetValue() } } }
            }
        })
    $strange = @($Parameters.Keys | Where-Object { $known -notcontains $_ })
    if ($strange.Count) { "$(Split-Path $Path -Leaf) does not know -$($strange -join ', -'): the files of this copy do not belong together. Download the project again." } else { '' }
}

# Script path and parameters an item runs, or why it cannot run. Mode: Preview or Apply for the items of an area.
function Resolve-CsMenuAction($Item, [string]$Mode, [string]$ProfileName) {
    $parameters = @{}
    foreach ($k in $Item.Arguments.Keys) { $parameters[$k] = $Item.Arguments[$k] }
    $file = switch ($Item.Kind) { 'Install' { 'Install.ps1' } 'Script' { "scripts\$($Item.Script)" } 'Change' { "scripts\$($Item.Script)" } 'Restore' { "scripts\$($Item.Script)" } default { "scripts\$Mode.ps1" } }
    if ($ProfileName) { $parameters['Profile'] = $ProfileName }
    $path = Join-Path $script:RepoRoot $file
    $action = [pscustomobject]@{ Path = $path; Parameters = $parameters; Problem = '' }
    if (-not (Test-Path -LiteralPath $path)) { $action.Problem = "$file is missing: this copy is not complete. Download the project again."; return $action }
    $action.Problem = Get-CsParameterProblem $path $parameters
    $action
}

# $Report: the script only reads. Its exit code is a result (FaceitCheck: not ready), not an error.
function Invoke-CsMenuScript($Action, [switch]$Report) {
    if ($Action.Problem) { Write-Bad $Action.Problem; return $null }
    $code = try { Invoke-CsScript $Action.Path $Action.Parameters } catch { Write-Bad "Could not be started: $(Get-CsErrorText $_)"; return $null }
    if ($code -and -not $Report -and -not ($code -eq 4 -and $Action.Path -like "*\Install.ps1")) { Write-Bad "$(Split-Path $Action.Path -Leaf) ended with code $code. See the lines above." }
    $code
}

# Preview, costs, confirmation word, then the change.
function Invoke-CsMenuApply($Item) {
    $refused = @(Test-CsPrerequisites | Where-Object { $_.Status -eq 'fail' })
    if ($refused.Count) { Write-Bad 'Not now:'; foreach ($c in $refused) { Show-CsCheck $c }; return }
    Write-Host '  Which profile decides how far this goes?'
    $def = Read-CsProfile
    if (-not $def) { return }
    $apply = Resolve-CsMenuAction $Item 'Apply' $def.Name
    if ($apply.Problem) { Write-Bad $apply.Problem; return }
    if ((Invoke-CsMenuScript (Resolve-CsMenuAction $Item 'Preview' $def.Name)) -ne 0) { Write-Bad 'The preview did not work, so nothing is changed.'; return }
    if ($def.Costs.Count) { Write-Host "`n  The whole profile has these costs; the list above shows what applies to this area:"; foreach ($c in $def.Costs) { Write-Host "    - $c" -ForegroundColor Yellow } }
    if ($Item.Cost) { Write-Host "`n  Cost: $($Item.Cost)" -ForegroundColor Yellow }
    if (-not $def.Costs.Count -and -not $Item.Cost) { Write-Host "`n  Costs: nothing you are likely to notice" }
    if (-not (Confirm-CsWord 'Make these changes now?' $def.Confirm)) { Write-Host '  Nothing was changed.'; return }
    [void](Invoke-CsMenuScript $apply)
}

# One script that changes something by itself: its own preview, the cost, the confirmation.
function Invoke-CsMenuChange($Item) {
    $action = Resolve-CsMenuAction $Item '' ''
    if ($action.Problem) { Write-Bad $action.Problem; return }
    $look = Resolve-CsMenuAction $Item '' ''
    $look.Parameters['Preview'] = $true
    if (-not (Get-CsParameterProblem $look.Path $look.Parameters) -and (Invoke-CsMenuScript $look) -ne 0) { Write-Bad 'The preview did not work, so nothing is changed.'; return }
    Write-Host "`n  Cost: $(if ($Item.Cost) { $Item.Cost } else { 'nothing you are likely to notice' })" -ForegroundColor Yellow
    if (-not (Confirm-CsWord 'Do this now?' 'YES')) { Write-Host '  Nothing was changed.'; return }
    [void](Invoke-CsMenuScript $action)
}

function Format-CsBackupLine($Backup, [int]$Number) {
    $n = "[$Number]".PadLeft(4)
    if (-not $Backup.Readable) { return Limit-CsText "  $n $($Backup.Name)  $($Backup.Profile)" $script:MenuWidth }
    $apps = if ($Backup.Apps) { ", $($Backup.Apps) apps not restorable" }
    Limit-CsText "  $n $($Backup.Created)  $($Backup.Changes) changes$apps  $($Backup.Profile)" $script:MenuWidth
}

function Invoke-CsMenuRestore($Item) {
    $list = @(Get-CsBackupList)
    if (-not $list.Count) { Write-Skip 'There is no backup: nothing to undo.'; return }
    Write-Host "  Runs that can be undone, newest first:`n"
    $page = @($list | Select-Object -First 9)
    for ($i = 0; $i -lt $page.Count; $i++) { Write-Host (Format-CsBackupLine $page[$i] ($i + 1)) }
    if ($list.Count -gt $page.Count) { Write-Host "       and $($list.Count - $page.Count) older ones (scripts\Restore.ps1 -BackupFile <path>)" -ForegroundColor DarkGray }
    Write-Host "   [A] Undo all of them, back to how Windows was before`n   [0] Back"
    $a = Read-CsLine '  Choice'
    $action = Resolve-CsMenuAction $Item '' ''
    if (Test-CsWord $a 'A') { $what = "Undo all $($list.Count) run(s)?" }
    elseif ($a -match '^[1-9]$' -and [int]$a -le $page.Count) {
        $one = $page[[int]$a - 1]
        if (-not $one.Readable) { Write-Bad 'This file cannot be read, so it cannot be restored.'; return }
        $action.Parameters['BackupFile'] = $one.File
        $what = "Undo the run of $($one.Created)?"
        if ([int]$a -gt 1) { Write-Bad 'Newer runs may have changed the same settings again. Undoing all is the safer way back.' }
    } else { return }
    if (-not (Confirm-CsWord $what 'YES')) { Write-Host '  Nothing was changed.'; return }
    [void](Invoke-CsMenuScript $action)
}

# Runs one item. Returns 'Leave' when the menu goes on in an administrator window.
function Invoke-CsMenuItem($Item, [string]$Path, [string]$MenuScript) {
    Write-Host "`n  $($Item.Title)" -ForegroundColor White
    if ($Item.Admin -eq 'Yes' -and -not (Test-CsAdmin)) {
        Write-Host '  This needs administrator rights. The menu can go on in a new administrator window.'
        if (-not (Confirm-CsYes 'Open it?')) { return }
        if (Start-CsElevated $MenuScript @{ Open = $Path }) { return 'Leave' }
        Write-Bad 'No permission, so nothing was changed.'
        return
    }
    if ($Item.Admin -eq 'Better' -and -not (Test-CsAdmin)) { Write-Skip 'Without administrator rights some checks are skipped' }
    switch ($Item.Kind) {
        'Script'  { [void](Invoke-CsMenuScript (Resolve-CsMenuAction $Item '' '') -Report) }
        'Change'  { Invoke-CsMenuChange $Item }
        'Install' { [void](Invoke-CsMenuScript (Resolve-CsMenuAction $Item '' '')) }
        'Preview' { $def = Read-CsProfile; if ($def) { [void](Invoke-CsMenuScript (Resolve-CsMenuAction $Item 'Preview' $def.Name)) } }
        'Apply'   { Invoke-CsMenuApply $Item }
        'Restore' { Invoke-CsMenuRestore $Item }
    }
}

# $Open: keys to press first, for example "9.4". Set when the menu restarts itself as administrator.
function Show-CsMenu {
    [CmdletBinding()] param([Parameter(Mandatory)][string]$MenuScript, [string]$Open)
    $version = (Get-CsCatalog).Version
    Write-Host '  Reading this PC ...'
    $status = Get-CsMenuStatus
    $keys = New-Object System.Collections.Queue
    foreach ($k in @($Open -split '\.' | Where-Object { $_ })) { $keys.Enqueue($k) }
    $area = $null
    while ($true) {
        $items = @(if ($area) { $area.Items } else { Get-CsMenu })
        Show-CsMenuPage @(Format-CsMenuPage $items $version $status $(if ($area) { $area.Title }))
        $a = if ($keys.Count) { $keys.Dequeue() } else { Read-CsLine "`n  Choice" }
        if ($null -eq $a) { return }
        if ($a -eq '0') { if ($area) { $area = $null; continue }; return }
        $item = $items | Where-Object { $_.Key -eq $a } | Select-Object -First 1
        if (-not $item) { continue }
        if ($item.Kind -eq 'Menu') { $area = $item; continue }
        try { $r = Invoke-CsMenuItem $item $(if ($area) { "$($area.Key).$($item.Key)" } else { $item.Key }) $MenuScript }
        catch { $r = ''; Write-Bad (Get-CsErrorText $_) }
        if ($r -eq 'Leave') { return }
        if ($null -eq (Read-CsLine "`n  Press Enter to go back")) { return }
        if ($item.Kind -in 'Install', 'Apply', 'Restore') { $status = Get-CsMenuStatus }
    }
}
