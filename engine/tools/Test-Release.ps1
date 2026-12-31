#requires -Version 5.1
<#
  Verifies a release ZIP: extracts it to a temporary folder and compares it with the SHA256SUMS.txt inside and, when there is
  one, next to it. Also: nothing in it that only developers need, line ends, version, syntax. Exit code 1 on any problem.
    Test-Release.ps1 -Path dist\Zazzop-CS2-optimizations-v1.0.0.zip
  -Run also starts Install.bat -Preview from the extracted copy, in a folder with difficult characters. That changes nothing.
#>
[CmdletBinding()] param([Parameter(Mandatory)][string]$Path, [switch]$Run)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem
$Path = (Get-Item -LiteralPath $Path).FullName
$leaf = [System.IO.Path]::GetFileNameWithoutExtension($Path)
$problems = New-Object System.Collections.ArrayList
function Add-Problem([string]$Text) { [void]$problems.Add($Text); Write-Host "[FAIL] $Text" -ForegroundColor Red }

$sums = Join-Path (Split-Path -Parent $Path) 'SHA256SUMS.txt'
if (Test-Path -LiteralPath $sums) {
    $line = @([System.IO.File]::ReadAllLines($sums) | Where-Object { $_ -like "*  $leaf.zip" })
    if ($line.Count -ne 1) { Add-Problem "SHA256SUMS.txt next to the ZIP does not name $leaf.zip once" }
    elseif ($line[0].Substring(0, 64) -ne (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash) { Add-Problem 'the ZIP does not have the hash of SHA256SUMS.txt' }
}

# Spaces, &, brackets, !, %, an apostrophe and Turkish letters: what a real download folder may have in its name.
$odd = "zcs2 a&b (1) [2] 100% it's! " + [char]0x131 + [char]0x15F + [char]0x11F
$temp = Join-Path ([System.IO.Path]::GetTempPath()) "$([guid]::NewGuid().ToString('N').Substring(0, 8)) $odd"
try {
    $zip = [System.IO.Compression.ZipFile]::OpenRead($Path)
    try { $names = @($zip.Entries | ForEach-Object { $_.FullName }) } finally { $zip.Dispose() }
    foreach ($n in $names) {
        if (-not $n.StartsWith("$leaf/", [StringComparison]::Ordinal)) { Add-Problem "not in the folder ${leaf}: $n" }
        if ($n -match '\\|:|(^|/)\.\.(/|$)|^/') { Add-Problem "unsafe path: $n" }
        if ($n -match '^[^/]+/(tests|tools|\.git[^/]*)(/|$)') { Add-Problem "does not belong in a release: $n" }
    }
    if (@($names | Group-Object | Where-Object { $_.Count -gt 1 }).Count) { Add-Problem 'a path is in the ZIP twice' }
    if ($problems.Count) { throw 'The ZIP was not extracted.' }
    [System.IO.Compression.ZipFile]::ExtractToDirectory($Path, $temp)
    $dir = Join-Path $temp $leaf

    foreach ($n in 'Install.bat', 'Install.ps1', 'Zazzop-CS2-optimizations.ps1', 'VERSION', 'LICENSE', 'README.md', 'SHA256SUMS.txt', 'src\ZazzopCS2.psm1',
        'modules\FACEIT\FACEIT.psd1', 'profiles\SafeCompetitive\profile.psd1', 'scripts\Apply.ps1', 'scripts\Restore.ps1') {
        if (-not (Test-Path -LiteralPath (Join-Path $dir $n))) { Add-Problem "missing: $n" }
    }
    # The same check the user gets, by the code inside the ZIP.
    $check = & { . (Join-Path $dir 'src\Core\Prerequisites.ps1'); Test-CsReleaseFiles $dir }
    if (-not $check.HasList -or -not $check.Ok) { Add-Problem "files do not match SHA256SUMS.txt: $(@($check.Modified) + $check.Missing + $check.Added -join ', ')" }
    $all = @(Get-ChildItem -LiteralPath $dir -Recurse -File -Force)
    if ($all.Count -ne $check.Checked + 1) { Add-Problem "$($all.Count) files, but SHA256SUMS.txt lists $($check.Checked)" }

    $version = [System.IO.File]::ReadAllText((Join-Path $dir 'VERSION')).Trim()
    if ($leaf -cne "Zazzop-CS2-optimizations-v$version") { Add-Problem "the file name does not fit version $version" }
    foreach ($f in $all) {
        if ($f.Extension -notin '.ps1', '.psm1', '.psd1', '.bat') { continue }
        $text = [System.IO.File]::ReadAllText($f.FullName)
        if ($text -match '(?<!\r)\n') { Add-Problem "no CRLF line ends: $($f.Name)" }
        if ($f.Extension -eq '.bat') { continue }
        $errs = $null
        [void][System.Management.Automation.Language.Parser]::ParseFile($f.FullName, [ref]$null, [ref]$errs)
        foreach ($e in $errs) { Add-Problem "$($f.Name):$($e.Extent.StartLineNumber): $($e.Message)" }
    }

    if ($Run -and -not $problems.Count) {
        Write-Host "Starting Install.bat -Preview in $dir"
        # The path goes through the environment, the way Explorer keeps it away from cmd's own parsing.
        $old = $env:ZAZZOP_TEST_BAT; $env:ZAZZOP_TEST_BAT = Join-Path $dir 'Install.bat'
        try {
            $p = Start-Process -FilePath "$env:SystemRoot\System32\cmd.exe" -ArgumentList '/d /s /v:off /c ""%ZAZZOP_TEST_BAT%" -Preview"' -NoNewWindow -PassThru
            [void]$p.Handle; $p.WaitForExit()
            if ($p.ExitCode) { Add-Problem "Install.bat -Preview ended with code $($p.ExitCode)" }
        } finally { $env:ZAZZOP_TEST_BAT = $old }
    }
} catch { Add-Problem $_.Exception.Message }
finally { if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force } }

if ($problems.Count) { Write-Host "$leaf.zip: $($problems.Count) problem(s)" -ForegroundColor Red; exit 1 }
Write-Host "[ OK ] $leaf.zip: $($check.Checked) files, all hashes match" -ForegroundColor Green
exit 0
