<#
.SYNOPSIS
  Builds cs2opt.exe (and optionally runs tests) reproducibly.
.EXAMPLE
  .\tools\Build.ps1            # test + build bin\cs2opt.exe
  .\tools\Build.ps1 -SkipTests
  .\tools\Build.ps1 -Integration   # also run read-only integration tests on this PC
#>
param(
    [switch]$SkipTests,
    [switch]$Integration,
    [switch]$Fast   # skip vet (already done by the caller)
)
$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$Version = (Get-Content internal\core\VERSION -Raw).Trim()   # single source of truth, embedded by the binary

$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) {
    $candidate = Join-Path $env:ProgramFiles 'Go\bin\go.exe'
    if (Test-Path $candidate) { $go = Get-Item $candidate } else { throw "Go 1.26+ is required: https://go.dev/dl/ (or: winget install GoLang.Go)" }
}
$goExe = if ($go -is [System.Management.Automation.CommandInfo]) { $go.Source } else { $go.FullName }

if (-not $Fast) {
    & $goExe vet ./...
    if ($LASTEXITCODE) { throw "go vet failed" }
}
if (-not $SkipTests) {
    & $goExe test ./...
    if ($LASTEXITCODE) { throw "unit tests failed" }
    if ($Integration) {
        & $goExe test -tags integration ./...
        if ($LASTEXITCODE) { throw "integration tests failed" }
    }
}
New-Item -ItemType Directory -Force bin | Out-Null
$env:CGO_ENABLED = '0'
& $goExe build -trimpath -ldflags "-s -w" -o bin\cs2opt.exe ./cmd/cs2opt
if ($LASTEXITCODE) { throw "build failed" }
$hash = (Get-FileHash bin\cs2opt.exe -Algorithm SHA256).Hash
Write-Host "built bin\cs2opt.exe  v$Version  SHA-256 $hash"
