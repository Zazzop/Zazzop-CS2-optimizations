# Finds Steam, its libraries, CS2 and the CS2 files of each Steam account. Only reads files; never opens a process.

# @{} compares keys by the user's culture in Windows PowerShell 5.1: on a Turkish system "INSTALLDIR" is not "installdir".
function New-CsKeyTable {
    [Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSUseLiteralInitializerForHashtable', '')] param()
    New-Object System.Collections.Hashtable ([StringComparer]::OrdinalIgnoreCase)
}

# Reads Valve's KeyValues text (.vdf, .acf, .vcfg, cs2_video.txt) into nested tables with case-insensitive keys.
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

# ...\game\csgo\cfg of the installed game: where autoexec.cfg belongs.
function Get-CsCs2CfgDir {
    $exe = Get-CsCs2Exe
    if ($exe) { [IO.Path]::GetFullPath([IO.Path]::Combine([IO.Path]::GetDirectoryName($exe), '..\..\csgo\cfg')) }
}

# One row per Steam account that has used CS2 on this PC, the one in use first. Id and CfgDir identify a person: they are
# for this tool's own file work and never go into a report.
function Get-CsSteamAccounts {
    $steam = Get-CsSteamPath
    if (-not $steam) { return }
    $root = [IO.Path]::Combine($steam, 'userdata')
    if (-not [IO.Directory]::Exists($root)) { return }
    $active = Get-CsRegValue 'HKCU:\Software\Valve\Steam\ActiveProcess' 'ActiveUser'   # 0 when Steam is not running
    $rows = foreach ($d in [IO.Directory]::GetDirectories($root)) {
        $id = [IO.Path]::GetFileName($d)
        if ($id -notmatch '^[1-9]\d{0,9}$') { continue }
        $cfg = [IO.Path]::Combine($d, '730\local\cfg')
        $local = [IO.Path]::Combine($d, 'config\localconfig.vdf')
        if (-not [IO.Directory]::Exists($cfg) -and -not [IO.File]::Exists($local)) { continue }
        [pscustomobject]@{
            Id = $id; CfgDir = $cfg; LocalConfig = $local; Used = [IO.File]::GetLastWriteTimeUtc($local)
            IsActive = ($active -and "$([uint32]("0x{0:x8}" -f [int]$active))" -eq $id)
        }
    }
    @($rows) | Where-Object { $_ } | Sort-Object @{ Expression = 'IsActive'; Descending = $true }, @{ Expression = 'Used'; Descending = $true }
}

# StateFlags is a bit field: 4 = fully installed, 2 = update required. Valve does not document it.
function ConvertTo-CsInstallState($StateFlags) {
    $n = 0
    if (-not [int]::TryParse("$StateFlags", [ref]$n)) { return 'unknown' }
    if ($n -eq 4) { 'installed' }
    elseif ($n -band 4) { 'installed, an update or a file check is waiting' }
    else { 'not completely installed' }
}

# Text of a report may be posted in public: no profile folder (it holds the Windows user name).
function Hide-CsUserPath([string]$Path) {
    foreach ($v in 'LOCALAPPDATA', 'APPDATA', 'USERPROFILE') {
        $dir = [Environment]::GetEnvironmentVariable($v)
        if ($dir -and ($Path -eq $dir -or $Path.StartsWith("$dir\", [StringComparison]::OrdinalIgnoreCase))) { return "%$v%" + $Path.Substring($dir.Length) }
    }
    $Path
}

# cs2_video.txt to plain values. What the display values mean was derived from the setting names and the options of
# the video menu; Valve does not document the file.
function ConvertFrom-CsVideoConfig([string]$Text) {
    $tree = ConvertFrom-CsVdf $Text
    $v = @($tree.Values | Where-Object { $_ -is [hashtable] }) | Select-Object -First 1
    if (-not $v) { return }
    $int = { param($Name) $n = 0; if ([int]::TryParse("$($v["setting.$Name"])", [ref]$n)) { $n } else { $null } }
    $full = & $int 'fullscreen'
    $num = & $int 'refreshrate_numerator'; $den = & $int 'refreshrate_denominator'
    [pscustomobject]@{
        DisplayMode = $(if ($null -eq $full) { 'unknown' }
            elseif ($full -eq 1 -and (& $int 'coop_fullscreen') -ne 1) { 'fullscreen' }
            elseif ($full -eq 1 -or (& $int 'nowindowborder') -eq 1) { 'fullscreen windowed' }
            else { 'windowed' })
        Width = & $int 'defaultres'; Height = & $int 'defaultresheight'
        RefreshHz = $(if ($num -and $den) { [int][math]::Round($num / $den) } else { $null })
        VSync = $(switch (& $int 'mat_vsync') { 0 { $false } 1 { $true } default { $null } })
        LowLatency = & $int 'r_low_latency'   # 0 off, 1 on, 2 on + boost (NVIDIA only), as the game describes this setting
    }
}

# A variable the game has saved. Nothing when the player never changed it.
function Get-CsSavedCvar([string]$CfgDir, [string]$Name) {
    foreach ($file in 'cs2_machine_convars.vcfg', 'cs2_user_convars_0_slot0.vcfg') {
        foreach ($block in (Read-CsVdf ([IO.Path]::Combine($CfgDir, $file))).Values) {
            $vars = Get-CsVdfValue $block 'convars'
            if ($vars -isnot [hashtable]) { continue }
            foreach ($k in $vars.Keys) { if (($k -split '\$')[0] -eq $Name) { return $vars[$k] } }
        }
    }
}

function Get-CsCs2Info {
    <#
      Steam and CS2 as found on this PC. Safe to share: accounts are only numbered, the launch options are reduced to
      their names and the values that matter here.
    #>
    [CmdletBinding()] param()
    $steam = Get-CsSteamPath
    $exe = Get-CsCs2Exe
    $cfg = Get-CsCs2CfgDir
    $state = 'not installed'; $build = $null
    $libraries = @(foreach ($lib in Get-CsSteamLibraries) {
            $connected = [IO.Directory]::Exists($lib)
            $app = Get-CsVdfValue (Read-CsVdf ([IO.Path]::Combine($lib, 'steamapps\appmanifest_730.acf'))) 'AppState'
            if ($app) { $state = ConvertTo-CsInstallState $app['StateFlags']; $build = $app['buildid'] }
            [pscustomobject]@{ Path = Hide-CsUserPath $lib; Connected = $connected; HasCs2 = [bool]$app }
        })
    if ($exe -and -not $build) { $state = 'cs2.exe found, but Steam does not list it' }
    $n = 0
    $accounts = @(foreach ($a in Get-CsSteamAccounts) {
            $n++
            $options = Get-CsVdfValue (Read-CsVdf $a.LocalConfig) 'UserLocalConfigStore', 'Software', 'Valve', 'Steam', 'apps', '730', 'LaunchOptions'
            $video = [IO.Path]::Combine($a.CfgDir, 'cs2_video.txt')
            [pscustomobject]@{
                Account = $n
                InUse = [bool]$a.IsActive
                Configs = @(if ([IO.Directory]::Exists($a.CfgDir)) { [IO.Directory]::GetFiles($a.CfgDir) | ForEach-Object { [IO.Path]::GetFileName($_) } })
                Video = $(if ([IO.File]::Exists($video)) { try { ConvertFrom-CsVideoConfig ([IO.File]::ReadAllText($video)) } catch { $null } } else { $null })
                FpsMax = Get-CsSavedCvar $a.CfgDir 'fps_max'
                LaunchOptions = @(Split-CsLaunchOptions "$options")
            }
        })
    [pscustomobject]@{
        SteamFound = [bool]$steam
        SteamPath = Hide-CsUserPath "$steam"
        Libraries = $libraries
        InstallState = $state
        BuildId = $build
        Cs2Exe = Hide-CsUserPath "$exe"
        CfgFolder = Hide-CsUserPath "$cfg"
        HasAutoexec = [bool]($cfg -and [IO.File]::Exists([IO.Path]::Combine($cfg, 'autoexec.cfg')))
        Accounts = $accounts
    }
}

# "-high +fps_max 400" to rows of Name and Value. Only values that are plain numbers or an exec file are kept: a
# launch line can also hold a server password or a token.
function Split-CsLaunchOptions([string]$Text) {
    $name = $null; $value = @()
    $rows = foreach ($w in @([regex]::Matches($Text, '"[^"]*"|[^\s"]+') | ForEach-Object { $_.Value.Trim('"') }) + '-') {
        if ($w -match '^[+-][A-Za-z_-]' -or $w -eq '-') {
            if ($name) { [pscustomobject]@{ Name = $name.ToLowerInvariant(); Value = $value -join ' ' } }
            $name = if ($w -eq '-') { $null } else { $w }
            $value = @()
        } else { $value += $w }
    }
    foreach ($r in $rows) {
        if ($r.Value -and $r.Value -notmatch '^-?\d+(\.\d+)?$' -and $r.Name -notin '+exec', '-language') { $r.Value = '(hidden)' }
        $r
    }
}
