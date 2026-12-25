# Finds Steam libraries and cs2.exe.

function Get-CsSteamLibraries {
    $roots = @()
    $steam = Get-CsRegValue 'HKCU:\Software\Valve\Steam' 'SteamPath'
    if (-not $steam) { $steam = Get-CsRegValue 'HKLM:\SOFTWARE\WOW6432Node\Valve\Steam' 'InstallPath' }
    if ($steam) {
        $steam = $steam -replace '/', '\'
        $roots += $steam
        $vdf = Join-Path $steam 'steamapps\libraryfolders.vdf'
        if (Test-Path -LiteralPath $vdf) {
            foreach ($m in [regex]::Matches((Get-Content -LiteralPath $vdf -Raw -Encoding UTF8), '"path"\s+"([^"]+)"')) {
                $roots += ($m.Groups[1].Value -replace '\\\\', '\')
            }
        }
    }
    $roots | Select-Object -Unique
}

function Get-CsCs2Exe {
    foreach ($lib in Get-CsSteamLibraries) {
        # Combine, not Join-Path: Join-Path throws when the drive of an old library is not connected.
        $exe = [System.IO.Path]::Combine($lib, 'steamapps\common\Counter-Strike Global Offensive\game\bin\win64\cs2.exe')
        if ([System.IO.File]::Exists($exe)) { return $exe }
    }
    $null
}
