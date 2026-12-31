# Architecture

Windows PowerShell 5.1, no build step, no dependencies: everyone can read what runs as administrator.

## Flow of a run

```
cs2opt windows profile apply (through src\Core\Bridge.ps1) or scripts\Apply.ps1
  -> Invoke-CsRun -Profile <name>            src\Core\Engine.ps1
       FACEIT checks (before)
       restore point, log
       for each step:
         Step-<Name> reads the PC and returns the changes it wants      modules\<Module>\*.ps1
         the FACEIT guard drops what is not allowed                     src\Validation\Guard.ps1
         old values are written to the backup, flushed to disk          src\Backup\Backup.ps1
         the changes are made; a failed one is counted and skipped
       FACEIT checks (after), compared with before
       one result object, used for the report
```

`-Preview` stops after the guard. Nothing is written.

## Folders

| Folder | Holds |
|---|---|
| `src\Core` | output, registry access, change types, catalog, engine |
| `src\Detection` | hardware and Steam detection |
| `src\Validation` | the FACEIT guard |
| `src\Backup`, `src\Restore` | backup files and undoing them |
| `src\Audit` | read-only report, and the state of the PC for `cs2opt windows snapshot` |
| `modules\<Module>` | one area: `<Module>.psd1` (data) and `.ps1` files (steps, detection, reports) |
| `profiles\<Name>\profile.psd1` | tier, steps, default options, what it costs, confirmation word |
| `scripts` | the engine without the app |
| `tests` | `Unit`, `Compatibility` (FACEIT), `Restore`, `Static`, `Integration` (changes Windows, CI only) |

## Contracts

**Data.** `modules\<Module>\<Module>.psd1` is loaded into the catalog as `$C.<Module>`. Keys `Safe`, `Aggressive`, `Extreme`
hold what each tier adds. `Get-CsTierItems $C.Services $O 'Services'` returns the list for the chosen tier (Aggressive
includes Safe, Extreme includes both). An entry that is no longer applied moves to `Retired` instead of being deleted, so
that Restore still accepts it from older backups.

**Registry entry.** `@{ Path; Name; Kind; Value }`, plus optional `OnlyIf`, `KeepOnX3D`, `Text`. Any such table anywhere in a
data file is automatically accepted by Restore. `New-CsRegChanges $entries` turns a list into changes.

**Step.** `Register-CsStep '<Name>' <order> '<title>'` and `function Step-<Name>($C, $O)`. A step only reads. It returns
changes, never writes. `$O` holds `Tier` and the switches (`Test-CsOption $O 'Hags'`).

**Change.** `New-CsChange '<Type>' <entry> '<text>' <new value>`. The entry is what goes into the backup: enough to put the
old value back.

**Change type.** `Register-CsChangeType '<Type>' -Apply {} -Restore {} -Validate {} -Text {}`, plus an optional `-View {}` for lists with columns. `Validate` decides whether an
entry of a backup file may be applied; it has to be as narrow as possible, because backups are input.

**Values with PC-dependent paths** (per adapter, per user) are registered with `Register-CsRestorable { param($Entry) ... }`.

**Old backups.** A change type stays even when no step makes that change any more: `NicDns` is only there for backups of versions that
could set DNS servers. `tests\fixtures\backup-v1.0.0.json` holds everything version 1.0.0 could change, and a test restores it.

**CS2 config files** are user files, not system settings. The engine does not touch them; `cs2opt cs2 config` does, with its own backup.

**Guard.** Rules are data in `modules\FACEIT\FACEIT.psd1`. The guard fails closed.

## Pitfalls

- PowerShell variables are case-insensitive: inside `Step-X($C, $O)` never use `$c` or `$o` as a loop variable.
- Matching text from the system: use `Test-CsMatch`, not `-match`. On a Turkish Windows `-match` does not find "FACEIT" with the pattern "faceit".
- Never depend on translated output (service display names, `powercfg` text, `bcdedit` values). Use GUIDs, IDs and registry keywords.
- Strict mode is on: wrap everything that may return one or no object in `@( )`.
- Files are ASCII, or UTF-8 with BOM. Windows PowerShell 5.1 reads anything else wrongly.
- C# helpers for `Add-Type` go into the namespace `ZazzopCs2`.

## Adding things

- A new change type must be listed in `AllowedTypes` of `modules\FACEIT\FACEIT.psd1`; a test compares the two.
- A function name may exist once in `src` and `modules`: the later file would silently win. A test checks that.
- A registry value belongs to one module.
- `src\Validation` also holds the health check (`Health.ps1`).
