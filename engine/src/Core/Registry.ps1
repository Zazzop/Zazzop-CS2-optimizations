# Registry access. Every failure throws.
$script:RegKinds = @('String', 'ExpandString', 'Binary', 'DWord', 'QWord', 'MultiString')

function Get-CsRegValue([string]$Path, [string]$Name) {
    if (-not (Test-Path -LiteralPath $Path)) { return $null }
    (Get-Item -LiteralPath $Path).GetValue($Name, $null)
}

function Get-CsRegState([string]$Path, [string]$Name) {
    $state = @{ Existed = $false; Kind = $null; Value = $null }
    if (Test-Path -LiteralPath $Path) {
        $key = Get-Item -LiteralPath $Path
        if ($key.GetValueNames() -contains $Name) {
            $state.Existed = $true
            $state.Kind = $key.GetValueKind($Name).ToString()
            $value = $key.GetValue($Name, $null, 'DoNotExpandEnvironmentNames')
            if ($value -is [byte[]]) { $value = [int[]]$value }   # plain numbers in the JSON
            $state.Value = $value
        }
    }
    $state
}

# "Registry value $Name of kind $Kind and content $Value" as one comparable text.
function Get-CsRegText([string]$Kind, $Value) {
    if ($Kind -eq 'DWord' -and $null -ne $Value) { $Value = ConvertTo-CsDWord $Value }
    "${Kind}:$(@($Value) -join ',')"
}

function Test-CsRegSame($State, [string]$Kind, $Value) {
    $State.Existed -and (Get-CsRegText $State.Kind $State.Value) -ceq (Get-CsRegText $Kind $Value)
}

function ConvertTo-CsDWord($Value) {
    $n = [long]$Value
    if ($n -gt [int]::MaxValue) { $n -= 4294967296 }   # 0xFFFFFFFF and -1 are the same DWORD
    [int]$n
}

function Open-CsRegKey([string]$Path, [switch]$Create) {
    $hive, $sub = $Path -split ':\\', 2
    $root = switch ($hive) {
        'HKLM' { [Microsoft.Win32.Registry]::LocalMachine }
        'HKCU' { [Microsoft.Win32.Registry]::CurrentUser }
        default { throw "Unsupported registry path: $Path" }
    }
    $key = $root.OpenSubKey($sub, $true)
    if (-not $key -and $Create) { $key = $root.CreateSubKey($sub) }
    $key
}

function Write-CsRegValue([string]$Path, [string]$Name, [string]$Kind, $Value) {
    $items = @(@($Value) | Where-Object { $null -ne $_ })
    if ($Kind -eq 'Binary') { $data = [byte[]]$items }
    elseif ($Kind -eq 'MultiString') { $data = [string[]]$items }
    elseif ($Kind -eq 'DWord') { $data = ConvertTo-CsDWord $Value }
    elseif ($Kind -eq 'QWord') { $data = [long]$Value }
    else { $data = [string]$Value }
    $key = Open-CsRegKey $Path -Create
    try { $key.SetValue($Name, $data, [Microsoft.Win32.RegistryValueKind]$Kind) } finally { $key.Dispose() }
}

function Remove-CsRegValue([string]$Path, [string]$Name) {
    $key = Open-CsRegKey $Path
    if (-not $key) { return }
    try { $key.DeleteValue($Name, $false) } finally { $key.Dispose() }
}
