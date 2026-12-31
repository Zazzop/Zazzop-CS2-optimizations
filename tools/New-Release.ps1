#requires -Version 7.0
<#
.SYNOPSIS
  Builds all release files into dist\ from a clean clone of the current commit.
.DESCRIPTION
  Nothing is uploaded, tagged or published. The same commit and Go version give byte-identical executables: the clone has no
  local files, paths are trimmed, and the embedded time is the commit time.
    dist\cs2opt.exe                                 the app: everything is inside
    dist\Zazzop-CS2-optimizations-v<version>.zip    the app with license, changelog and documents
    dist\SHA256SUMS.txt
.EXAMPLE
  .\tools\New-Release.ps1                       # tests, build, checksums
  .\tools\New-Release.ps1 -VerifyReproducible   # also builds a second clone and compares
#>
param([string]$Tag, [switch]$SkipTests, [switch]$VerifyReproducible)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Invoke-Checked([string]$What, [scriptblock]$Do) {
    & $Do
    if ($LASTEXITCODE) { throw "$What failed (exit $LASTEXITCODE)" }
}

$goCmd = Get-Command go -ErrorAction SilentlyContinue
$go = if ($goCmd) { $goCmd.Source } else { Join-Path $env:ProgramFiles 'Go\bin\go.exe' }
if (-not (Test-Path $go)) { throw 'Go is required: https://go.dev/dl/' }

$dirty = git status --porcelain --untracked-files=no
if ($dirty) { throw "Uncommitted changes would not be part of the release:`n$($dirty -join "`n")" }
$version = (Get-Content internal\core\VERSION -Raw).Trim()
if ((Get-Content engine\VERSION -Raw).Trim() -ne $version) { throw 'engine\VERSION and internal\core\VERSION differ' }
if ($Tag -and $Tag -cne "v$version") { throw "The tag is $Tag, but the version is $version." }
$commit = (git rev-parse HEAD).Trim()
Write-Host "cs2opt $version  commit $commit  $(& $go version)"

if (-not $SkipTests) {
    Invoke-Checked 'go vet' { & $go vet ./... }
    Invoke-Checked 'unit tests' { & $go test -count=1 ./... }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ('zazzop-release-' + [IO.Path]::GetRandomFileName())
New-Item -ItemType Directory $work | Out-Null

function Build-Clone([string]$Name) {
    $src = Join-Path $work $Name
    # Out-Host: a function returns everything written to the pipeline.
    Invoke-Checked 'git clone' { git clone --quiet --no-hardlinks $root $src 2>&1 | Out-Host }
    Invoke-Checked 'git checkout' { git -C $src checkout --quiet --detach $commit 2>&1 | Out-Host }
    $saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED, $env:GOFLAGS
    Push-Location $src
    try {
        $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'; $env:GOFLAGS = ''
        Invoke-Checked 'build' { & $go build -trimpath -ldflags '-s -w' -o (Join-Path $src 'cs2opt.exe') ./cmd/cs2opt | Out-Host }
    } finally {
        Pop-Location
        $env:GOOS, $env:GOARCH, $env:CGO_ENABLED, $env:GOFLAGS = $saved
    }
    return $src
}

try {
    $first = Build-Clone 'a'
    if ($VerifyReproducible) {
        $second = Build-Clone 'a-second-clone-with-a-longer-path'
        if ((Get-FileHash "$first\cs2opt.exe").Hash -ne (Get-FileHash "$second\cs2opt.exe").Hash) { throw 'cs2opt.exe is not reproducible' }
        Write-Host 'reproducible: two clones gave the same cs2opt.exe'
    }
    $info = (& $go version -m "$first\cs2opt.exe") -join "`n"
    if ($info -notmatch "vcs\.revision=$commit" -or $info -notmatch 'vcs\.modified=false') { throw 'cs2opt.exe does not carry the expected commit' }
    Invoke-Checked 'cs2opt version' { & "$first\cs2opt.exe" version | Out-Host }

    $dist = Join-Path $root 'dist'
    if (Test-Path $dist) { Remove-Item $dist -Recurse -Force }
    New-Item -ItemType Directory $dist | Out-Null
    Copy-Item "$first\cs2opt.exe" $dist
    $name = "Zazzop-CS2-optimizations-v$version"
    $pack = Join-Path $work $name
    New-Item -ItemType Directory $pack | Out-Null
    foreach ($f in 'cs2opt.exe', 'README.md', 'LICENSE', 'CHANGELOG.md', 'SECURITY.md', 'docs', 'assets') { Copy-Item (Join-Path $first $f) $pack -Recurse }
    Compress-Archive -Path $pack -DestinationPath "$dist\$name.zip" -CompressionLevel Optimal

    $sums = Get-ChildItem $dist -File | Sort-Object Name | ForEach-Object { "$((Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower())  $($_.Name)" }
    # LF line ends, so that sha256sum -c works as well.
    [IO.File]::WriteAllText("$dist\SHA256SUMS.txt", ($sums -join "`n") + "`n")
    Get-ChildItem $dist -File | Sort-Object Name | Format-Table Name, Length -AutoSize | Out-Host
    $sums | Out-Host
} finally {
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
