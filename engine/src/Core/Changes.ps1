# A change is what a step wants to do. A kind of change ("type") is registered once, with everything the engine and
# Restore need to know about it:
#   Apply     param($Entry, $New)      makes the change. All of it happens, or it throws and the PC is as before.
#   Restore   param($Entry)            puts the old value back. Returns Done, Gone (it no longer exists on this PC) or
#                                      Waiting (not possible now: adapter not connected, Defender not answering).
#   Validate  param($Entry, $Catalog)  $true when the entry of a backup is something this tool may have written.
#   Text      param($Entry)            one line that names the setting.
#   View      param($Entry, $New)      the old and the new value as two short texts, for a list with columns. Without it
#                                      they are $Entry.Value and $New.
function Register-CsChangeType([string]$Name, [scriptblock]$Apply, [scriptblock]$Restore, [scriptblock]$Validate, [scriptblock]$Text, [scriptblock]$View) {
    $script:ChangeTypes[$Name] = @{ Apply = $Apply; Restore = $Restore; Validate = $Validate; Text = $Text; View = $View }
}

function ConvertTo-CsValueText($Value) {
    if ($null -eq $Value) { 'not set' }
    elseif ($Value -is [byte[]]) { (@($Value | ForEach-Object { $_.ToString('X2') }) -join ' ') }
    elseif ($Value -is [array]) { $Value -join '; ' }
    else { "$Value" }
}

# Target, From and To of a change. A type whose view fails still has its name: a list must never stop a run.
function Get-CsChangeView($Change) {
    $view = [pscustomobject]@{ Target = "$($Change.List)"; From = ''; To = ''; Note = "$($Change.Note)" }
    try {
        $type = $script:ChangeTypes[$Change.List]
        $view.Target = "$(& $type.Text $Change.Entry)"
        if ($type.View) { $view.From, $view.To = @(& $type.View $Change.Entry $Change.New) }
        else { $view.From = ConvertTo-CsValueText $Change.Entry.Value; $view.To = ConvertTo-CsValueText $Change.New }
    } catch { Write-Verbose "View of $($Change.List): $($_.Exception.Message)" }
    $view
}

# Registry values whose path or name depends on the PC, so the catalog cannot list them. $Test gets the backup entry.
function Register-CsRestorable([scriptblock]$Test) { [void]$script:Restorables.Add($Test) }

# Runs function Step-<Name>($Catalog, $Options). A step with -Direct runs Invoke-Cs<Name>($State, $Catalog, $Options) and
# does its own work: only for what cannot be undone.
function Register-CsStep([string]$Name, [int]$Order, [string]$Title, [switch]$Direct) {
    $script:Steps[$Name] = [pscustomobject]@{ Name = $Name; Order = $Order; Title = $Title; Direct = [bool]$Direct }
}

function Get-CsSteps { <# All steps in the order they run. #> @($script:Steps.Values | Sort-Object Order) }

# List   the type, and the backup list the old value belongs to
# Entry  what goes into that list: enough to put the old value back
# New    the value to write, for the types that need one
# LosesData  something is gone for good although the setting itself can be put back
# Note   what it is and why, for the plan of the app
function New-CsChange([string]$List, $Entry, [string]$Text, $New, [switch]$Quiet, [switch]$LosesData, [string]$Note) {
    [pscustomobject]@{ List = $List; Entry = $Entry; Text = $Text; New = $New; Quiet = [bool]$Quiet; LosesData = [bool]$LosesData; Note = $Note }
}

# Returns nothing when the value is already right.
function New-CsRegChange([string]$Path, [string]$Name, [string]$Kind, $Value, [string]$Text, [switch]$Quiet) {
    $old = Get-CsRegState $Path $Name
    if (Test-CsRegSame $old $Kind $Value) { return }
    if ($old.Existed -and $script:RegKinds -notcontains $old.Kind) { Write-Skip "$Name has an unusual type ($($old.Kind)) that could not be put back: left alone"; return }
    $entry = [pscustomobject]@{ Path = $Path; Name = $Name; Existed = $old.Existed; Kind = $old.Kind; Value = $old.Value }
    New-CsChange 'Registry' $entry $Text @{ Kind = $Kind; Value = $Value } -Quiet:$Quiet
}

# Changes for a list of registry entries from the catalog. An entry may also hold:
#   OnlyIf     change the value only when it is missing or one of these. Anything else is somebody's choice.
#   KeepOnX3D  leave it alone on a dual-CCD X3D CPU, because Windows finds the game through these parts.
#   Text       shown instead of the path.
function New-CsRegChanges([object[]]$Items) {
    foreach ($r in @($Items | Where-Object { $_ })) {
        if ($r.ContainsKey('KeepOnX3D') -and $r.KeepOnX3D -and (Test-CsHardware 'DualCcdX3D')) { Write-Skip "$($r.Name): not changed on a dual-CCD X3D CPU"; continue }
        if ($r.ContainsKey('OnlyIf')) {
            $cur = Get-CsRegValue $r.Path $r.Name
            if ($null -ne $cur -and $r.OnlyIf -notcontains $cur) { Write-Skip "$($r.Path)\$($r.Name) = ${cur}: your own setting, kept"; continue }
        }
        $text = if ($r.ContainsKey('Text')) { $r.Text } else { "$($r.Path)\$($r.Name) = $($r.Value)" }
        New-CsRegChange $r.Path $r.Name $r.Kind $r.Value $text -Quiet
    }
}

function New-CsServiceChange([string]$Name, [switch]$UserTemplate, [string]$Note) {
    $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$Name"
    $start = Get-CsRegValue $key 'Start'
    if ($null -eq $start) { return }   # not installed
    $flags = Get-CsRegValue $key 'UserServiceFlags'
    if ($start -eq 4 -and (-not $UserTemplate -or $flags -eq 0)) { return }
    $entry = [pscustomobject]@{ Name = $Name; Start = $start; UserTemplate = [bool]$UserTemplate; UserServiceFlags = $flags
        Delayed = (Get-CsRegValue $key 'DelayedAutostart') -eq 1 }
    New-CsChange 'Services' $entry "disable service $Name" $null -Quiet -Note $Note
}

# A few service keys (DPS, TrkWks, WdiServiceHost, WdiSystemHost) are read-only even for administrators.
# The service manager may still accept the change.
function Set-CsServiceStartValue([string]$Name, [int]$Start, [bool]$Delayed) {
    $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$Name"
    try { Write-CsRegValue $key 'Start' 'DWord' $Start }   # leaves DelayedAutostart as it is
    catch {
        $mode = @{ 2 = 'auto'; 3 = 'demand'; 4 = 'disabled' }[$Start]
        if (-not $mode) { throw }
        if ($Start -eq 2 -and $Delayed) { $mode = 'delayed-auto' }   # plain "auto" would clear the delay
        & sc.exe config $Name start= $mode | Out-Null
        if ((Get-CsRegValue $key 'Start') -ne $Start) { throw }
    }
}

function Invoke-CsChange($Change) {
    if (-not $script:ChangeTypes.Contains($Change.List)) { throw "Unknown change type: $($Change.List)" }
    & $script:ChangeTypes[$Change.List].Apply $Change.Entry $Change.New
}

# ---------------------------------------------------------------- the three types every module can use
Register-CsChangeType 'Registry' -Apply {
    param($Entry, $New)
    Write-CsRegValue $Entry.Path $Entry.Name $New.Kind $New.Value
} -Restore {
    param($Entry)
    $now = Get-CsRegState $Entry.Path $Entry.Name
    if (-not $Entry.Existed) {
        if ($now.Existed) { Remove-CsRegValue $Entry.Path $Entry.Name }
    } elseif (-not (Test-CsRegSame $now $Entry.Kind $Entry.Value)) {
        Write-CsRegValue $Entry.Path $Entry.Name $Entry.Kind $Entry.Value
    }
    'Done'
} -Validate {
    param($Entry, $Catalog)
    if ($Entry.Existed -and $script:RegKinds -notcontains $Entry.Kind) { return $false }
    if (-not $Catalog.ContainsKey('_Registry')) { $Catalog['_Registry'] = @(Get-CsCatalogRegistry $Catalog) }
    if ($Catalog['_Registry'] -contains "$($Entry.Path)|$($Entry.Name)") { return $true }
    foreach ($test in $script:Restorables) { if (& $test $Entry) { return $true } }
    $false
} -Text { param($Entry) "$($Entry.Path)\$($Entry.Name)" } -View {
    param($Entry, $New)
    if ($Entry.Existed) { ConvertTo-CsValueText $Entry.Value } else { 'not set' }
    ConvertTo-CsValueText $New.Value
}

Register-CsChangeType 'Services' -Apply {
    param($Entry)
    Set-CsServiceStartValue $Entry.Name 4
    if ($Entry.UserTemplate) {
        try { Write-CsRegValue "HKLM:\SYSTEM\CurrentControlSet\Services\$($Entry.Name)" 'UserServiceFlags' 'DWord' 0 }
        catch { Set-CsServiceStartValue $Entry.Name ([int]$Entry.Start) ([bool]$Entry.Delayed); throw }
    }
} -Restore {
    param($Entry)
    $key = "HKLM:\SYSTEM\CurrentControlSet\Services\$($Entry.Name)"
    if (-not (Test-Path -LiteralPath $key)) { return 'Gone' }
    if ($null -ne $Entry.Start -and (Get-CsRegValue $key 'Start') -ne [int]$Entry.Start) { Set-CsServiceStartValue $Entry.Name ([int]$Entry.Start) ([bool]$Entry.Delayed) }
    if ($Entry.UserTemplate) {
        if ($null -eq $Entry.UserServiceFlags) { Remove-CsRegValue $key 'UserServiceFlags' }
        elseif ((Get-CsRegValue $key 'UserServiceFlags') -ne [int]$Entry.UserServiceFlags) { Write-CsRegValue $key 'UserServiceFlags' 'DWord' ([int]$Entry.UserServiceFlags) }
    }
    'Done'
} -Validate {
    param($Entry, $Catalog)
    $names = @(Get-CsAllItems $Catalog.Services 'Services') + @(Get-CsAllItems $Catalog.Services 'UserServices') +
        @(Get-CsAllItems $Catalog.Services 'Groups' | ForEach-Object { $_.Services; $_.UserServices })
    $names -contains $Entry.Name -and ($null -eq $Entry.Start -or [int]$Entry.Start -in 2..4)   # 0 and 1 are drivers
} -Text { param($Entry) "service $($Entry.Name)" } -View {
    param($Entry)
    if ($Entry.Start -eq 2 -and $Entry.Delayed) { 'automatic (delayed)' } else { @{ 2 = 'automatic'; 3 = 'manual'; 4 = 'disabled' }[[int]$Entry.Start] }
    'disabled'
}

Register-CsChangeType 'Tasks' -Apply {
    param($Entry)
    Disable-ScheduledTask -TaskPath $Entry.Path -TaskName $Entry.Name -ErrorAction Stop | Out-Null
} -Restore {
    param($Entry)
    $task = Get-CsIfExists { Get-ScheduledTask -TaskPath $Entry.Path -TaskName $Entry.Name -ErrorAction Stop }
    if (-not $task) { return 'Gone' }
    if ($task.State -eq 'Disabled') { Enable-ScheduledTask -TaskPath $Entry.Path -TaskName $Entry.Name -ErrorAction Stop | Out-Null }
    'Done'
} -Validate {
    param($Entry, $Catalog)
    if (@(Get-CsAllItems $Catalog.ScheduledTasks 'Tasks') -contains "$($Entry.Path)$($Entry.Name)") { return $true }
    $Entry.Path -eq '\' -and @(Get-CsAllItems $Catalog.ScheduledTasks 'TaskPatterns' | Where-Object { $_ -and $Entry.Name -like $_ }).Count -gt 0
} -Text { param($Entry) "task $($Entry.Path)$($Entry.Name)" } -View { 'enabled'; 'disabled' }
