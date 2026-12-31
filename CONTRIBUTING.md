# Contributing

Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) first, then [docs/MODULE_GUIDE.md](docs/MODULE_GUIDE.md) for Go code or
[engine/docs/ARCHITECTURE.md](engine/docs/ARCHITECTURE.md) for the PowerShell engine.

## What gets in

- A setting needs a source: vendor documentation or a measurement others can repeat. "Everybody uses it" is not a source.
- No promises about FPS or ping, in code or text. Numbers are measured, or they are not shown.
- Everything can be undone, or the preview says clearly that it cannot.
- It works on any PC and in any Windows language. Do not parse translated text.
- One feature lives on one side only: either in a Go module or in the engine.
- Never: TPM, Secure Boot, VBS, HVCI, Defender, turning off Windows Update, boot settings, kernel drivers, code injection,
  services of FACEIT or Steam, telemetry.

## Set up and test

You need Windows 11, Go (the version in `go.mod`), PowerShell 7 and Node for the window check.

```powershell
Install-Module Pester -MinimumVersion 6.3 -Force -SkipPublisherCheck
Install-Module PSScriptAnalyzer -Force

go vet ./...
go test ./...                                          # the app
pwsh -NoProfile -File engine/tests/Invoke-Tests.ps1    # the engine and the analyzer
.\tools\Build.ps1 -SkipTests                           # bin\cs2opt.exe
node tools/ui-check/check.mjs --exe bin/cs2opt.exe --out ui-check   # every section in a real browser
```

None of these changes your PC. Two scripts do: `tests/RealRun.ps1` and `engine/tests/Integration/RoundTrip.ps1` apply settings
for real and undo them. They are meant for the throwaway machines of GitHub Actions. Do not run them on a PC you need.

## Pull requests

One topic per pull request. Say what it changes for a player, how you checked it and what it costs. Add a line to
`CHANGELOG.md`. CI has to be green. For a security problem see [SECURITY.md](SECURITY.md) instead.

## Release (maintainer)

1. Set the same version in `internal/core/VERSION` and `engine/VERSION`, finish `CHANGELOG.md`, commit, wait for CI.
2. Try it: `pwsh -File tools/New-Release.ps1 -VerifyReproducible`. It needs a clean tree and publishes nothing.
3. Push the tag `v<version>`. `release.yml` refuses a tag that differs from the version, runs the tests, builds and publishes.
