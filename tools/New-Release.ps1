#requires -Version 5.1
<#
  Builds dist\Zazzop-CS2-optimizations-v<version>.zip from a commit, and dist\SHA256SUMS.txt with its hash. Then verifies it.
    New-Release.ps1                      the current commit
    New-Release.ps1 -Tag v1.0.0          also fails when the tag does not equal the file VERSION
  Only committed files get in, taken from "git archive", so untracked files cannot slip into a release. A changed tree is refused.
  The same commit gives the same ZIP: entries are sorted and carry the time of the commit. Only another .NET version may
  compress differently; the hashes inside stay the same.
#>
[CmdletBinding()] param([string]$Commit = 'HEAD', [string]$Tag, [string]$OutputFolder)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression
$root = Split-Path -Parent $PSScriptRoot
if (-not $OutputFolder) { $OutputFolder = Join-Path $root 'dist' }
$OutputFolder = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($OutputFolder)
# What a user does not need.
$leaveOut = 'tests', 'tools', '.github', '.gitattributes', '.gitignore', 'PSScriptAnalyzerSettings.psd1', 'CONTRIBUTING.md'

function Invoke-Git([string[]]$Arguments) {
    $ErrorActionPreference = 'Continue'   # Windows PowerShell 5.1 turns a warning on stderr into an error under Stop
    $out = & git -C $root @Arguments 2>$null
    if ($LASTEXITCODE) { throw "git $($Arguments -join ' ') failed with code $LASTEXITCODE" }
    $out
}

$dirty = @(Invoke-Git @('status', '--porcelain'))
if ($dirty.Count) { throw "The working tree has changes, so the release would not be what you see here. Commit or remove them first:`n$($dirty -join "`n")" }
$id = "$(Invoke-Git @('rev-parse', '--verify', "$Commit^{commit}"))".Trim()
$version = "$(@(Invoke-Git @('show', "${id}:VERSION"))[0])".Trim()
if ($version -notmatch '^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$') { throw "VERSION is not a version number: '$version'" }
if ($Tag -and $Tag -cne "v$version") { throw "The tag is $Tag, but the file VERSION says $version. They must match." }
$time = [DateTimeOffset]::FromUnixTimeSeconds([long]"$(Invoke-Git @('show', '-s', '--format=%ct', $id))".Trim())

[void][System.IO.Directory]::CreateDirectory($OutputFolder)
$name = "Zazzop-CS2-optimizations-v$version"
$zip = Join-Path $OutputFolder "$name.zip"
$raw = Join-Path ([System.IO.Path]::GetTempPath()) "zazzop-$([guid]::NewGuid()).zip"
$files = New-Object 'System.Collections.Generic.SortedDictionary[string,byte[]]' ([StringComparer]::Ordinal)
try {
    # git archive writes the line ends that .gitattributes asks for: CRLF for scripts.
    [void](Invoke-Git (@('archive', '--format=zip', '-o', $raw, $id, '--', '.') + @($leaveOut | ForEach-Object { ":(exclude,top)$_" })))
    $in = [System.IO.Compression.ZipArchive]::new([System.IO.File]::OpenRead($raw), [System.IO.Compression.ZipArchiveMode]::Read)
    try {
        foreach ($e in $in.Entries) {
            if ($e.FullName.EndsWith('/')) { continue }
            $m = New-Object System.IO.MemoryStream
            $s = $e.Open(); try { $s.CopyTo($m) } finally { $s.Dispose() }
            $files[$e.FullName] = $m.ToArray()
        }
    } finally { $in.Dispose() }
} finally { Remove-Item -LiteralPath $raw -Force -ErrorAction SilentlyContinue }

$sha = [System.Security.Cryptography.SHA256]::Create()
$lines = foreach ($n in @($files.Keys)) { "$([BitConverter]::ToString($sha.ComputeHash($files[$n])).Replace('-', '').ToLowerInvariant())  $n" }
$files['SHA256SUMS.txt'] = [System.Text.Encoding]::UTF8.GetBytes((@($lines) -join "`n") + "`n")

if (Test-Path -LiteralPath $zip) { Remove-Item -LiteralPath $zip -Force }
$out = [System.IO.Compression.ZipArchive]::new([System.IO.File]::Open($zip, [System.IO.FileMode]::CreateNew), [System.IO.Compression.ZipArchiveMode]::Create)
try {
    foreach ($n in $files.Keys) {
        $e = $out.CreateEntry("$name/$n", [System.IO.Compression.CompressionLevel]::Optimal)
        $e.LastWriteTime = $time
        $s = $e.Open(); try { $s.Write($files[$n], 0, $files[$n].Length) } finally { $s.Dispose() }
    }
} finally { $out.Dispose() }
$hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLowerInvariant()
[System.IO.File]::WriteAllText((Join-Path $OutputFolder 'SHA256SUMS.txt'), "$hash  $name.zip`n")

& (Join-Path $PSScriptRoot 'Test-Release.ps1') -Path $zip
if ($LASTEXITCODE) { throw 'The ZIP did not pass Test-Release.ps1. Do not publish it.' }
Write-Host "`n$zip`ncommit $id`nsha256 $hash" -ForegroundColor Green
exit 0
