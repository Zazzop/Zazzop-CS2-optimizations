# Contributing

Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) first. Its contracts are binding.

## What gets in

- A setting needs a source: vendor documentation or a measurement others can repeat. Put the URL next to the entry. "Everybody
  uses it" is not a source, and a tweak without effect is not harmless: it is one more thing to undo.
- No promises about FPS or ping, in code or text.
- Everything can be undone, or it says clearly that it cannot. Changes go through a step and a change type; a step never writes.
- FACEIT compatibility comes before everything else. The guard in `modules/FACEIT/FACEIT.psd1` is not loosened to make a tweak pass.
- Never: TPM, Secure Boot, VBS, HVCI, Defender protections, Windows Update, driver signing, `bcdedit` writes, services of FACEIT or
  Steam, downloads that are run, telemetry.
- It has to work on any PC and in any Windows language. Do not parse translated text.

## Set up

Windows 11, PowerShell 7 for the tests, Windows PowerShell 5.1 as the target.

```powershell
Install-Module Pester -MinimumVersion 5.5 -Force -SkipPublisherCheck
Install-Module PSScriptAnalyzer -Force
```

## Test

```powershell
pwsh -NoProfile -File tests/Invoke-Tests.ps1                                    # all tests and the analyzer: 0 findings
pwsh -NoProfile -File tests/Invoke-Tests.ps1 -Path tests/Unit/GPU.Tests.ps1     # one file
powershell -NoProfile -ExecutionPolicy Bypass -File tests/ci/Parse.ps1          # syntax in 5.1
powershell -NoProfile -ExecutionPolicy Bypass -File tests/ci/Preview.ps1        # every read-only command
```

None of these changes your PC. `tests/Integration/RoundTrip.ps1` does: it applies all profiles for real. It runs in GitHub
Actions and refuses to start elsewhere. Do not work around that on a PC you need.

Tests check behaviour: what a step plans on given hardware, what a change type rejects. Mock every command that could change the PC.

## Style

- PowerShell 5.1 syntax: no ternary, no `??`, no `&&`.
- ASCII, or UTF-8 with BOM. `.gitattributes` sets the line ends.
- Compact code. A comment says why, not what.
- Plain English, short sentences.

The menu is data in `src/UI/MenuData.ps1`, apart from the drawing in `Menu.ps1`. A new entry names a script and its parameters; a
missing script or parameter is reported to the user, not a crash.

## Pull requests

One topic per pull request. Say what it changes for a player, how you checked it, and what it costs. Add a line to `CHANGELOG.md`.
CI has to be green: tests, 5.1, round trip, release build. For a security problem see [SECURITY.md](SECURITY.md) instead.

## Release (maintainer)

1. Set `VERSION`, finish the entry in `CHANGELOG.md`, commit, wait for CI.
2. Try it: `powershell -NoProfile -ExecutionPolicy Bypass -File tools/New-Release.ps1`. It needs a clean tree and writes the ZIP and its hash to `dist`.
   `tools/Test-Release.ps1 -Path <zip> -Run` verifies any ZIP and starts the installer preview from it.
3. `git tag v<version>` and push the tag. `release.yml` refuses a tag that differs from `VERSION`, runs the tests, builds, verifies and
   publishes the ZIP with `SHA256SUMS.txt`.
