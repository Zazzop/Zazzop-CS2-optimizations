# TCP/IP settings: a report, and with -ResetTcp the way back to the Windows defaults. CS2 match traffic is UDP: none of this
# changes the ping in a match. It matters for downloads, Steam and the web, and because tweak guides break it.

$script:TcpipKey = 'HKLM:\SYSTEM\CurrentControlSet\Services\Tcpip\Parameters'

function Get-CsTcpSettings {
    $tcp = Get-NetTCPSetting -SettingName 'Internet' -ErrorAction Stop | Select-Object -First 1
    $global = Get-NetOffloadGlobalSetting -ErrorAction Stop
    [pscustomobject]@{
        AutoTuning = "$($tcp.AutoTuningLevelLocal)"; AutoTuningByPolicy = "$(Get-CsProp $tcp 'AutoTuningLevelEffective')" -eq 'GroupPolicy'
        CongestionProvider = "$($tcp.CongestionProvider)"
        ReceiveSideScaling = "$($global.ReceiveSideScaling)"; ReceiveSegmentCoalescing = "$($global.ReceiveSegmentCoalescing)"; TaskOffload = "$($global.TaskOffload)"
        Ecn = "$(Get-CsProp $tcp 'EcnCapability')"; Timestamps = "$(Get-CsProp $tcp 'Timestamps')"
    }
}

# Values that Windows does not have by default. The interfaces come from the registry, so removed adapters count too.
function Get-CsTcpLeftovers($Data) {
    $places = @(@{ Path = $script:TcpipKey; Names = $Data.GlobalNames })
    $root = "$script:TcpipKey\Interfaces"
    if (Test-Path -LiteralPath $root) {
        foreach ($k in @(Get-ChildItem -LiteralPath $root)) {
            if ($k.PSChildName -match '^\{[0-9A-Fa-f-]{36}\}$') { $places += @{ Path = "$root\$($k.PSChildName)"; Names = $Data.InterfaceNames } }
        }
    }
    foreach ($p in $places) {
        foreach ($n in $p.Names) {
            $s = Get-CsRegState $p.Path $n
            if ($s.Existed) { [pscustomobject]@{ Path = $p.Path; Name = $n; Kind = $s.Kind; Value = $s.Value } }
        }
    }
}

function Get-CsTcpChecks {
    <# Read-only: TCP settings compared with the Windows defaults. #>
    [CmdletBinding()] param()
    $data = (Get-CsCatalog).Network.Tcp
    try {
        $now = Get-CsTcpSettings
        foreach ($s in $data.Settings) {
            $v = $now.($s.Name)
            if ($v -eq $s.Default) { New-CsCheck $s.Name 'ok' "$v (Windows default)" }
            elseif ($s.Name -eq 'AutoTuning' -and $now.AutoTuningByPolicy) { New-CsCheck $s.Name 'warn' "$v, set by a group policy: $($s.Why)" }
            elseif (-not $v -or $s.Allowed -notcontains $v) { New-CsCheck $s.Name 'skip' "'$v': not a value this tool knows" }
            else { New-CsCheck $s.Name 'warn' "$v, the Windows default is $($s.Default): $($s.Why). -ResetTcp puts it back" }
        }
        New-CsCheck 'ECN and timestamps' 'skip' "ECN $($now.Ecn), timestamps $($now.Timestamps). Defaults differ between Windows versions, so this is only shown"
    } catch { New-CsCheck 'TCP settings' 'skip' "could not be read ($(Get-CsErrorText $_))" }

    $left = @(Get-CsTcpLeftovers $data)
    foreach ($g in @($left | Group-Object Name)) {
        New-CsCheck $g.Name 'warn' "set in $($g.Count) place(s), value $(@($g.Group | ForEach-Object { $_.Value } | Select-Object -Unique) -join ', '). Windows does not have it by default, and it does nothing for CS2. -ResetTcp removes it"
    }
    if (-not $left.Count) { New-CsCheck 'Nagle and other TCP registry values' 'ok' 'none set' }

    $t = Get-CsRegValue $data.Throttling.Path $data.Throttling.Name
    if ($null -eq $t -or $t -eq $data.Throttling.Value) { New-CsCheck 'NetworkThrottlingIndex' 'ok' '10 (Windows default)' }
    else {
        $shown = if ($t -eq -1) { 'off (0xFFFFFFFF)' } else { "$t" }
        New-CsCheck 'NetworkThrottlingIndex' 'warn' "$shown, the Windows default is 10 packets per millisecond while audio or video plays. CS2 needs far fewer. -ResetTcp puts it back"
    }
    if ($null -ne (Get-CsRegValue 'HKLM:\SOFTWARE\Policies\Microsoft\Windows\Psched' 'NonBestEffortLimit')) {
        New-CsCheck 'QoS reserved bandwidth' 'skip' 'NonBestEffortLimit is set. It frees nothing: Windows reserves bandwidth only for programs that ask for it'
    }
}

function Set-CsTcpValue([string]$Name, [string]$Value) {
    switch ($Name) {
        # netsh takes these words in every Windows language. Set-NetTCPSetting cannot change the congestion provider on client Windows.
        'AutoTuning'               { Invoke-CsNative 'netsh.exe' @('interface', 'tcp', 'set', 'global', "autotuninglevel=$($Value.ToLowerInvariant())") | Out-Null }
        'CongestionProvider'       { Invoke-CsNative 'netsh.exe' @('interface', 'tcp', 'set', 'supplemental', 'template=internet', "congestionprovider=$($Value.ToLowerInvariant())") | Out-Null }
        'ReceiveSideScaling'       { Set-NetOffloadGlobalSetting -ReceiveSideScaling $Value -ErrorAction Stop }
        'ReceiveSegmentCoalescing' { Set-NetOffloadGlobalSetting -ReceiveSegmentCoalescing $Value -ErrorAction Stop }
        'TaskOffload'              { Set-NetOffloadGlobalSetting -TaskOffload $Value -ErrorAction Stop }
        default { throw "Unknown TCP setting: $Name" }
    }
    $now = (Get-CsTcpSettings).$Name
    if ($now -ne $Value) { throw "$Name is '$now' after setting it to '$Value'" }
}

Register-CsChangeType 'TcpSettings' -Apply { param($Entry, $New) Set-CsTcpValue $Entry.Name $New } -Restore {
    param($Entry)
    if ((Get-CsTcpSettings).($Entry.Name) -ne $Entry.Value) { Set-CsTcpValue $Entry.Name $Entry.Value }
    'Done'
} -Validate {
    param($Entry, $Catalog)
    $s = @($Catalog.Network.Tcp.Settings | Where-Object { $_.Name -eq $Entry.Name })
    $s.Count -eq 1 -and $s[0].Allowed -contains $Entry.Value
} -Text { param($Entry) "TCP $($Entry.Name)" }

# Deletes a value that a tweak guide added. Only names from the catalog, only in these keys.
Register-CsChangeType 'TcpRegistry' -Apply { param($Entry) Remove-CsRegValue $Entry.Path $Entry.Name } -Restore {
    param($Entry)
    if (-not (Test-Path -LiteralPath $Entry.Path)) { return 'Gone' }   # the adapter was removed
    Write-CsRegValue $Entry.Path $Entry.Name $Entry.Kind $Entry.Value
    'Done'
} -Validate {
    param($Entry, $Catalog)
    $tcp = $Catalog.Network.Tcp
    $names = if ($Entry.Path -eq $script:TcpipKey) { $tcp.GlobalNames }
    elseif ($Entry.Path -match '^HKLM:\\SYSTEM\\CurrentControlSet\\Services\\Tcpip\\Parameters\\Interfaces\\\{[0-9A-Fa-f-]{36}\}\z') { $tcp.InterfaceNames }
    @($names) -contains $Entry.Name -and $Entry.Kind -in 'DWord', 'QWord', 'String' -and "$($Entry.Value)" -match '^-?[0-9]{1,10}\z'
} -Text { param($Entry) "$($Entry.Path)\$($Entry.Name)" } -View { param($Entry) "$($Entry.Value)"; 'not set' }

# The changes of -ResetTcp.
function Get-CsTcpRepairs($Data) {
    $now = Get-CsTcpSettings
    foreach ($s in $Data.Settings) {
        $v = $now.($s.Name)
        if ($v -eq $s.Default -or $s.Allowed -notcontains $v) { continue }
        if ($s.Name -eq 'AutoTuning' -and $now.AutoTuningByPolicy) { Write-Skip 'AutoTuning is set by a group policy: not changed'; continue }
        New-CsChange 'TcpSettings' ([pscustomobject]@{ Name = $s.Name; Value = $v }) "TCP $($s.Name): $v -> $($s.Default) (Windows default)" $s.Default
    }
    foreach ($e in @(Get-CsTcpLeftovers $Data)) {
        if ($e.Kind -notin 'DWord', 'QWord', 'String' -or "$($e.Value)" -notmatch '^-?[0-9]{1,10}\z') { Write-Skip "$($e.Name) holds something unusual: left alone"; continue }
        New-CsChange 'TcpRegistry' $e "remove $($e.Name) = $($e.Value) from $(Split-Path $e.Path -Leaf)" $null
    }
    if ($null -ne (Get-CsRegValue $Data.Throttling.Path $Data.Throttling.Name)) { New-CsRegChanges $Data.Throttling }
}
