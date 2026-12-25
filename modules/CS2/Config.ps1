# Copies of the CS2 config files: backup, list, restore, and the optional config template.
#  * Only config files are touched, never the rest of userdata and never a file Steam ships.
#  * A backup is a new folder every time. Restore makes one of the present state first.
#  * The folders carry the Steam account number, because Restore needs it. They stay on this PC.

function Get-CsConfigBackupRoot { Join-Path $script:UserDir 'cs2-config' }

function Test-CsRunning([string]$Name) { @(Get-Process -Name $Name -ErrorAction SilentlyContinue).Count -gt 0 }

function Assert-CsCs2Closed { if (Test-CsRunning 'cs2') { throw 'CS2 is running. Close it first: it writes its config files when it ends.' } }

# Where config files live: a short name for the backup folder, and the real folder.
function Get-CsConfigPlaces {
    foreach ($a in Get-CsSteamAccounts) { if ([IO.Directory]::Exists($a.CfgDir)) { [pscustomobject]@{ Name = "account-$($a.Id)"; Dir = $a.CfgDir } } }
    $game = Get-CsCs2CfgDir
    if ($game -and [IO.Directory]::Exists($game)) { [pscustomobject]@{ Name = 'game'; Dir = $game } }
}

# A plain config file of the user: right extension, not a link, not one of Valve's.
function Test-CsUserConfig([IO.FileInfo]$File, $C) {
    $File.Extension -in '.cfg', '.vcfg', '.txt' -and -not ($File.Attributes -band [IO.FileAttributes]::ReparsePoint) -and
        -not @($C.CS2.ShippedConfigs | Where-Object { $File.Name -like $_ }).Count
}

# File, and Path: its place below $Dir. With subfolders ("exec practice/nades"), but never through a link.
function Get-CsUserConfigs([string]$Dir, $C, [string]$Below = '', [int]$Depth = 0) {
    $here = New-Object IO.DirectoryInfo ([IO.Path]::Combine($Dir, $Below))
    foreach ($f in $here.GetFiles()) { if (Test-CsUserConfig $f $C) { [pscustomobject]@{ File = $f; Path = [IO.Path]::Combine($Below, $f.Name) } } }
    if ($Depth -ge 5) { return }
    foreach ($d in $here.GetDirectories()) {
        if (-not ($d.Attributes -band [IO.FileAttributes]::ReparsePoint)) { Get-CsUserConfigs $Dir $C ([IO.Path]::Combine($Below, $d.Name)) ($Depth + 1) }
    }
}

# True when a folder between $Dir and the file is a link: writing there would end up somewhere else.
function Test-CsLinkedFolder([string]$Dir, [string]$Path) {
    $at = [IO.Path]::GetDirectoryName($Path)
    while ($at) {
        $d = New-Object IO.DirectoryInfo ([IO.Path]::Combine($Dir, $at))
        if ($d.Exists -and ($d.Attributes -band [IO.FileAttributes]::ReparsePoint)) { return $true }
        $at = [IO.Path]::GetDirectoryName($at)
    }
    $false
}

function Backup-CsCs2Config {
    <# Copies the CS2 config files of every account into a new folder. Returns its name, or nothing when there is nothing to copy. #>
    [CmdletBinding()] param()
    Assert-CsCs2Closed
    $c = Get-CsCatalog
    $jobs = @(foreach ($p in Get-CsConfigPlaces) { foreach ($f in Get-CsUserConfigs $p.Dir $c) { [pscustomobject]@{ Place = $p.Name; File = $f.File; Path = $f.Path } } })
    if (-not $jobs.Count) { Write-Skip 'No CS2 config files found'; return }
    $root = Get-CsConfigBackupRoot
    $base = Get-Date -Format 'yyyyMMdd-HHmmss'; $name = $base; $n = 1
    while ([IO.Directory]::Exists([IO.Path]::Combine($root, $name)) -or [IO.Directory]::Exists([IO.Path]::Combine($root, "$name.part"))) { $n++; $name = "$base-$n" }
    # Under another name until it is complete, so that a half copy never looks like a backup.
    $part = [IO.Path]::Combine($root, "$name.part")
    try {
        foreach ($j in $jobs) {
            $target = [IO.Path]::Combine($part, $j.Place, $j.Path)
            [void][IO.Directory]::CreateDirectory([IO.Path]::GetDirectoryName($target))
            [IO.File]::Copy($j.File.FullName, $target)
        }
        [IO.Directory]::Move($part, [IO.Path]::Combine($root, $name))
    } catch {
        if ([IO.Directory]::Exists($part)) { [IO.Directory]::Delete($part, $true) }
        throw
    }
    Write-Ok "$($jobs.Count) config file(s) copied to backup $name"
    $name
}

function Get-CsCs2ConfigBackups {
    <# The config backups, newest first: Name, Created, Files. #>
    [CmdletBinding()] param()
    $root = Get-CsConfigBackupRoot
    if (-not [IO.Directory]::Exists($root)) { return }
    foreach ($d in @((New-Object IO.DirectoryInfo $root).GetDirectories() | Where-Object { $_.Name -match '^\d{8}-\d{6}(-\d+)?$' } | Sort-Object Name -Descending)) {
        [pscustomobject]@{
            Name = $d.Name
            Created = [datetime]::ParseExact($d.Name.Substring(0, 15), 'yyyyMMdd-HHmmss', [Globalization.CultureInfo]::InvariantCulture)
            Files = @($d.GetFiles('*', [IO.SearchOption]::AllDirectories)).Count
        }
    }
}

function Restore-CsCs2Config {
    <#
      Puts the files of a config backup back, after a backup of the present state. Files that are not in the backup stay.
      A file goes only to a config folder that exists on this PC now, whatever the backup folder contains.
    #>
    [CmdletBinding()] param([Parameter(Mandatory)][string]$Name)
    Assert-CsCs2Closed
    if (@(Get-CsCs2ConfigBackups | ForEach-Object { $_.Name }) -notcontains $Name) { throw "There is no config backup '$Name'. See -ListBackups." }
    $c = Get-CsCatalog
    $from = [IO.Path]::Combine((Get-CsConfigBackupRoot), $Name)
    $places = @(Get-CsConfigPlaces)
    $jobs = @(); $gone = 0
    foreach ($d in (New-Object IO.DirectoryInfo $from).GetDirectories()) {
        if ($d.Attributes -band [IO.FileAttributes]::ReparsePoint) { continue }
        $place = @($places | Where-Object { $_.Name -eq $d.Name })
        if (-not $place.Count) { $gone++; continue }
        foreach ($f in Get-CsUserConfigs $d.FullName $c) {
            $target = New-Object IO.FileInfo ([IO.Path]::Combine($place[0].Dir, $f.Path))
            if (($target.Exists -and ($target.Attributes -band [IO.FileAttributes]::ReparsePoint)) -or (Test-CsLinkedFolder $place[0].Dir $f.Path)) { Write-Bad "$($f.Path) is a link now: left alone"; continue }
            $jobs += [pscustomobject]@{ From = $f.File; To = $target }
        }
    }
    if ($gone) { Write-Skip "$gone folder(s) of this backup belong to an account or a game folder that is not on this PC any more" }
    if (-not $jobs.Count) { Write-Skip 'Nothing to put back'; return }
    $before = Backup-CsCs2Config
    try {
        foreach ($j in $jobs) {
            if ($j.To.Exists -and $j.To.IsReadOnly) { $j.To.IsReadOnly = $false }   # some players write-protect their config
            [void][IO.Directory]::CreateDirectory($j.To.DirectoryName)
            [IO.File]::Copy($j.From.FullName, $j.To.FullName, $true)
        }
    } catch { throw "Restore stopped: $(Get-CsErrorText $_).$(if ($before) { " The state before it is in backup $before." })" }
    Write-Ok "$($jobs.Count) config file(s) put back from $Name$(if ($before) { ". The state before it: $before" })"
    if (Test-CsRunning 'steam') { Write-Host '  Steam is running. If Steam Cloud brings the old settings back, turn it off for CS2 and restore again.' }
}

function Install-CsCs2Template {
    <# Puts zazzop_competitive.cfg next to autoexec.cfg as its own file. Never replaces a file, never edits autoexec.cfg. #>
    [CmdletBinding()] param()
    $dir = Get-CsCs2CfgDir
    if (-not $dir -or -not [IO.Directory]::Exists($dir)) { throw 'CS2 was not found on this PC.' }
    $source = Join-Path $script:RepoRoot 'modules\CS2\zazzop_competitive.cfg'
    $target = [IO.Path]::Combine($dir, 'zazzop_competitive.cfg')
    if (-not [IO.File]::Exists($target)) {
        [IO.File]::Copy($source, $target)
        Write-Ok 'zazzop_competitive.cfg copied into the config folder of the game'
    } elseif ([IO.File]::ReadAllText($source) -ceq [IO.File]::ReadAllText($target)) { Write-Skip 'zazzop_competitive.cfg is already there' }
    else { Write-Skip 'zazzop_competitive.cfg is there and differs (your changes, or an older version): kept. Delete it first to get the new one' }
    Write-Host "  $(Hide-CsUserPath $target)"
    Write-Host '  The game does not use it yet. Read it, make a config backup (-BackupConfig), then type this in the console:'
    Write-Host '    exec zazzop_competitive' -ForegroundColor White
    Write-Host '  or add that line to autoexec.cfg in the same folder.'
}
