# Security

Zazzop CS2 Optimizations runs as administrator and changes system settings. This page describes what it trusts, what it protects, and how to report a problem.

## Reporting a vulnerability

Open a [private security advisory](https://github.com/Zazzop/Zazzop CS2 Optimizations/security/advisories/new). Do not file a public issue for a vulnerability.

## Security model

| Threat | Protection |
|---|---|
| A tampered download | Install from a tagged release and check the file's SHA-256 against the release notes before you run it. |
| Scripts edited after download, before elevation | Run Zazzop CS2 Optimizations from a folder only you can write to. The menu asks for elevation once. From outside its own folder it only starts Windows' own tools and winget from its installed package. |
| A planted backup that turns Restore into an arbitrary registry writer | The backup folder `C:\ProgramData\Zazzop CS2 Optimizations` is locked to Administrators and SYSTEM, with inheritance off. Restore skips any backup not owned by Administrators or SYSTEM. It also rejects every entry that Zazzop CS2 Optimizations could not have written: registry paths outside the profile, unknown services or tasks, adapter keywords outside the list. The list includes settings that only older versions changed (`Retired` in `src/profile.psd1`), so those can still be undone. Rejected entries are shown and stay in the backup file. |
| Weakening anti-cheat or kernel integrity | The code never changes boot settings (Audit reads them with `bcdedit /enum`) and never changes VBS, HVCI, Secure Boot, TPM, mitigations or the vulnerable-driver blocklist. `tests/Static.Tests.ps1` enforces this, and CI runs it on every push. |
| Falling behind on patches | Windows Update, Edge and WebView2 keep updating. Windows Update only avoids restarts during active hours. Versions up to 1.1.0 switched the Edge and WebView2 updaters off: undo that with `scripts\Restore.ps1 -Retired`. FACEIT also refuses unpatched systems. |
| Weaker isolation between services | Only `-Extended` groups services into shared `svchost.exe` processes and switches crash reports off. The default set does neither. |
| Antivirus blind spots | Defender stays on, and no exclusion is added by default. `-DefenderExclusion` excludes the CS2 folder. Steam libraries are user-writable, so malware could hide there. Use it only if you accept that. |
| Settings applied to the wrong account | If the signed-in user differs from the elevated account (for example, a parent typed an admin password), Zazzop CS2 Optimizations warns you. Per-user settings would go to the admin profile. |

## What it does not protect against

- **Malware already running as administrator.** It can change anything, including these scripts.
- **App removal.** Removing apps cannot be undone by Restore. Use **Preview ALL** first. Apps that can hold your own data are removed only with `-Extended`.
