<#
.SYNOPSIS
  Builds all release files into dist\ from a clean clone of HEAD.
.DESCRIPTION
  Nothing is uploaded, tagged or published. The same commit and Go version
  always give byte-identical executables: the clone has no local files, paths
  are trimmed, and the embedded time is the commit time.
.EXAMPLE
  .\release.ps1                       # tests, build, checksums
  .\release.ps1 -VerifyReproducible   # also build a second clone and compare
#>
param(
    [switch]$SkipTests,
    [switch]$VerifyReproducible
)
$ErrorActionPreference = 'Stop'
$PSNativeCommandUseErrorActionPreference = $false
Set-Location $PSScriptRoot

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
$commit = (git rev-parse HEAD).Trim()
Write-Host "cs2opt $version  commit $commit  $(& $go version)"

if (-not $SkipTests) {
    Invoke-Checked 'go vet' { & $go vet ./... }
    Invoke-Checked 'unit tests' { & $go test -count=1 ./... }
}

$work = Join-Path ([IO.Path]::GetTempPath()) ("cs2opt-release-" + [IO.Path]::GetRandomFileName())
New-Item -ItemType Directory $work | Out-Null

function Build-Clone([string]$Name) {
    $src = Join-Path $work $Name
    # Out-Host: a function returns everything written to the pipeline.
    Invoke-Checked 'git clone' { git clone --quiet --no-hardlinks $PSScriptRoot $src 2>&1 | Out-Host }
    Invoke-Checked 'git checkout' { git -C $src checkout --quiet --detach $commit 2>&1 | Out-Host }
    $saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED, $env:GOFLAGS
    Push-Location $src
    try {
        $env:GOOS = 'windows'; $env:CGO_ENABLED = '0'; $env:GOFLAGS = ''
        foreach ($t in @(@('amd64', 'cs2opt.exe'), @('arm64', 'cs2opt-arm64.exe'))) {
            $env:GOARCH = $t[0]
            Invoke-Checked "build $($t[0])" { & $go build -trimpath -ldflags '-s -w' -o (Join-Path $src $t[1]) ./cmd/cs2opt | Out-Host }
        }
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
        foreach ($f in 'cs2opt.exe', 'cs2opt-arm64.exe') {
            if ((Get-FileHash "$first\$f").Hash -ne (Get-FileHash "$second\$f").Hash) { throw "$f is not reproducible" }
            Write-Host "reproducible: $f"
        }
    }
    foreach ($f in 'cs2opt.exe', 'cs2opt-arm64.exe') {
        $info = (& $go version -m "$first\$f") -join "`n"
        if ($info -notmatch "vcs\.revision=$commit" -or $info -notmatch 'vcs\.modified=false') { throw "$f does not carry the expected commit" }
    }

    $dist = Join-Path $PSScriptRoot 'dist'
    if (Test-Path $dist) { Remove-Item $dist -Recurse -Force }
    New-Item -ItemType Directory $dist | Out-Null
    Copy-Item "$first\cs2opt.exe", "$first\cs2opt-arm64.exe" $dist
    Invoke-Checked 'source archive' { git archive --format=zip --prefix="cs2opt-$version/" -o "$dist\cs2opt-$version-source.zip" $commit }
    Invoke-Checked 'documentation archive' { git archive --format=zip --prefix="cs2opt-$version-docs/" -o "$dist\cs2opt-$version-docs.zip" $commit README.md CHANGELOG.md LICENSE RELEASE_NOTES.md docs }
    & $go version -m "$dist\cs2opt.exe" | Select-Object -Skip 1 | ForEach-Object { $_.Trim() } | Set-Content "$dist\BUILDINFO.txt" -Encoding utf8NoBOM

    $sums = Get-ChildItem $dist -File | Sort-Object Name | ForEach-Object { "$((Get-FileHash $_.FullName -Algorithm SHA256).Hash.ToLower())  $($_.Name)" }
    # LF line endings, so that sha256sum -c works as well.
    [IO.File]::WriteAllText("$dist\SHA256SUMS.txt", ($sums -join "`n") + "`n")
    Get-ChildItem $dist -File | Sort-Object Name | Format-Table Name, Length -AutoSize | Out-Host
    $sums | Out-Host
} finally {
    Remove-Item $work -Recurse -Force -ErrorAction SilentlyContinue
}
