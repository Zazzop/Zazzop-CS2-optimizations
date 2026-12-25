# What may be changed is data: every modules\<Module>\<Module>.psd1. The catalog holds them by module name.
# Most of them have the keys Safe, Aggressive, Extreme (what each profile adds) and Retired (what an older version
# changed and this one does not: Restore still accepts it).

function Get-CsCatalog {
    $c = @{ Version = (Get-Content -LiteralPath (Join-Path $script:RepoRoot 'VERSION') -TotalCount 1).Trim() }
    foreach ($f in Get-ChildItem -LiteralPath (Join-Path $script:RepoRoot 'modules') -Recurse -File -Filter '*.psd1') {
        $c[$f.BaseName] = Import-PowerShellDataFile -LiteralPath $f.FullName
    }
    if (-not $c.ContainsKey('FACEIT')) { throw 'modules\FACEIT\FACEIT.psd1 is missing: without the guard nothing may run. Download the project again.' }
    $c
}

function Test-CsOption($O, [string]$Name) { [bool]($O.ContainsKey($Name) -and $O[$Name]) }

function Get-CsTier($O) { 
    if (-not (Test-CsOption $O 'Tier')) { return 'Safe' }
    $known = @($script:Tiers | Where-Object { $_ -eq "$($O['Tier'])" })   # "extreme" is Extreme
    if ($known.Count) { $known[0] } else { "$($O['Tier'])" }
 }

# True when the chosen profile includes this tier. Aggressive includes Safe, Extreme includes both.
function Test-CsTier($O, [ValidateSet('Safe', 'Aggressive', 'Extreme')][string]$Tier) {
    [array]::IndexOf($script:Tiers, (Get-CsTier $O)) -ge [array]::IndexOf($script:Tiers, $Tier)
}

# Everything under $Data.<Tier>.$Key for the tiers the profile includes, as one list.
function Get-CsTierItems($Data, $O, [string]$Key) {
    foreach ($t in $script:Tiers) {
        if ((Test-CsTier $O $t) -and $Data.ContainsKey($t) -and $Data[$t].ContainsKey($Key)) { $Data[$t][$Key] }
    }
}

# Everything under $Key in every tier and in Retired: what Restore may meet in a backup.
function Get-CsAllItems($Data, [string]$Key) {
    foreach ($t in $script:Tiers + 'Retired') {
        if ($Data.ContainsKey($t) -and $Data[$t].ContainsKey($Key)) { $Data[$t][$Key] }
    }
}

# Every registry value named anywhere in the catalog, as "path|name": any table with a Path, a Name and a Kind.
function Get-CsCatalogRegistry($Node) {
    if ($Node -is [System.Collections.IDictionary]) {
        if ($Node.Contains('Path') -and $Node.Contains('Name') -and $Node.Contains('Kind')) { "$($Node['Path'])|$($Node['Name'])" }
        else { foreach ($v in @($Node.Values)) { Get-CsCatalogRegistry $v } }
    } elseif ($Node -is [array]) { foreach ($v in $Node) { Get-CsCatalogRegistry $v } }
}

function Get-CsRunProfile {
    <# Reads profiles\<Name>\profile.psd1, or all of them, mildest first. #>
    [CmdletBinding()] param([string]$Name)
    $all = @(Get-ChildItem -LiteralPath (Join-Path $script:RepoRoot 'profiles') -Recurse -File -Filter 'profile.psd1' |
            ForEach-Object { Import-PowerShellDataFile -LiteralPath $_.FullName } | Sort-Object { [array]::IndexOf($script:Tiers, $_.Tier) })
    if (-not $Name) { return $all }
    $hit = @($all | Where-Object { $_.Name -eq $Name })
    if (-not $hit.Count) { throw "Unknown profile '$Name'. There are: $(($all | ForEach-Object { $_.Name }) -join ', ')" }
    $hit[0]
}
