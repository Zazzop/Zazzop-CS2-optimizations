# Finds Steam, its libraries and CS2. Only reads files; never opens a process.

# @{} compares keys by the user's culture in Windows PowerShell 5.1: on a Turkish system "INSTALLDIR" is not "installdir".
function New-CsKeyTable {
    [Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSUseLiteralInitializerForHashtable', '')] param()
    New-Object System.Collections.Hashtable ([StringComparer]::OrdinalIgnoreCase)
}

# Reads Valve's KeyValues text (.vdf) into nested tables with case-insensitive keys.
# Tolerant: comments, [conditions], unquoted words, missing or extra braces. Two blocks with one name are merged; of two
# values with one name the first counts.
function ConvertFrom-CsVdf([string]$Text) {
    $root = New-CsKeyTable
    $stack = New-Object System.Collections.Stack
    $here = $root
    $key = $null
    $pattern = '"(?<q>(?>[^"\\]+|\\.)*)"|(?<b>[{}])|//[^\n]*|\[[^\]\n]*\]|(?<w>[^\s{}"]+)'
    foreach ($m in [regex]::Matches("$Text", $pattern, [Text.RegularExpressions.RegexOptions]::Singleline)) {
        if ($m.Groups['b'].Success) {
            if ($m.Value -eq '}') {
                if ($stack.Count) { $here = $stack.Pop() }
            } else {
                $name = "$key"
                if ($here[$name] -isnot [hashtable]) { $here[$name] = New-CsKeyTable }
                $stack.Push($here)
                $here = $here[$name]
            }
            $key = $null
            continue
        }
        if ($m.Groups['q'].Success) { $word = [regex]::Replace($m.Groups['q'].Value, '\\(["\\])', '$1') }
        elseif ($m.Groups['w'].Success) { $word = $m.Value }
        else { continue }
        if ($null -eq $key) { $key = $word; continue }
        if (-not $here.ContainsKey($key)) { $here[$key] = $word }
        $key = $null
    }
    $root
}

# Get-CsVdfValue $tree 'AppState', 'StateFlags'. Nothing when a part of the path is missing.
function Get-CsVdfValue($Tree, [string[]]$Path) {
    $node = $Tree
    foreach ($p in $Path) {
        if ($node -isnot [hashtable] -or -not $node.ContainsKey($p)) { return $null }
        $node = $node[$p]
    }
    $node
}

# An unreadable file counts as a missing one: Steam may be writing it right now.
function Read-CsVdf([string]$Path) {
    try { if ([IO.File]::Exists($Path)) { return ConvertFrom-CsVdf ([IO.File]::ReadAllText($Path)) } }
    catch { Write-Verbose "$(Split-Path $Path -Leaf): $(Get-CsErrorText $_)" }
    New-CsKeyTable
}

function Get-CsSteamPath {
    $steam = Get-CsRegValue 'HKCU:\Software\Valve\Steam' 'SteamPath'
    if (-not $steam) { $steam = Get-CsRegValue 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam' 'InstallPath' }
    if ($steam) { "$steam".Replace('/', '\').TrimEnd('\') }
}

# Every library Steam knows, also on a drive that is not connected now.
function Get-CsSteamLibraries {
    $steam = Get-CsSteamPath
    if (-not $steam) { return }
    $list = Get-CsVdfValue (Read-CsVdf ([IO.Path]::Combine($steam, 'steamapps\libraryfolders.vdf'))) 'libraryfolders'
    $roots = @($steam) + @(if ($list) {
            foreach ($k in @($list.Keys | Where-Object { $_ -match '^\d+$' } | Sort-Object { [int]$_ })) {
                if ($list[$k] -is [hashtable]) { $list[$k]['path'] } else { $list[$k] }   # before 2021: "1" "D:\\Games"
            }
        })
    $seen = @{}
    foreach ($r in $roots) {
        if (-not $r) { continue }
        $r = "$r".Replace('/', '\').TrimEnd('\')
        if (-not $seen.ContainsKey($r)) { $seen[$r] = $true; $r }
    }
}

function Get-CsCs2Exe {
    foreach ($lib in Get-CsSteamLibraries) {
        # Combine, not Join-Path: Join-Path throws when the drive of an old library is not connected.
        $exe = [System.IO.Path]::Combine($lib, 'steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe')
        if ([System.IO.File]::Exists($exe)) { return $exe }
    }
    $null
}
