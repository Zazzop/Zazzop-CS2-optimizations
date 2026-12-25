# Security

Zazzop CS2 Optimizations runs as administrator and changes system settings. This page says what it trusts, what it protects, and how to report a problem.

## Reporting a vulnerability

Open a private security advisory: the Security tab of this repository, "Report a vulnerability". Do not open a public issue for it.

## Security model

| Threat | Protection |
|---|---|
| A tampered download | Install from a tagged release and compare the SHA-256 of the file with the release notes before you run it. |
| Scripts changed after the download, before you confirm the administrator prompt | Keep the project in a folder only you can write to. A program running as you can still edit it there: the project cannot prevent that. |
| A planted or edited backup that turns Restore into a way to write any setting as administrator | The backup folder `C:\ProgramData\Zazzop-CS2` is locked to Administrators and SYSTEM, without inherited permissions. If it is a link, or somebody without administrator rights made it, the tool stops. Restore skips a file that others own or can change. It checks every entry: registry values, services, tasks and adapter settings that this tool does not write are shown, refused and kept in the file. |
| A careless or hostile change to a module | The guard (`src/Validation/Guard.ps1`) judges every change of every module before it is made. It blocks types it does not know, second spellings of a registry path, and everything in `Guard` of `modules/FACEIT/FACEIT.psd1`. |
| Damaged or weakened guard rules | They are tested against a fixed list in the code. If one no longer protects what it must, nothing is changed. |
| Weaker anti-cheat or kernel protection | Boot settings are only read (`bcdedit /enum`). VBS, HVCI, Secure Boot, TPM, IOMMU, driver signing, mitigations and the vulnerable driver blocklist are never changed. `tests/Compatibility` checks this in the code and the data. See [FACEIT_COMPATIBILITY.md](docs/FACEIT_COMPATIBILITY.md). |
| Falling behind on patches | Windows Update keeps working. The tool only sets active hours, and whether drivers come with quality updates. |
| Antivirus blind spots | Defender stays on and no exclusion is made by default. `-DefenderExclusion` excludes the CS2 folder, and the guard accepts no other folder. Every program you run can write to a Steam library, so malware could hide there. Use it only if you accept that. |
| Manipulated name servers | DNS changes only when you ask for it. The providers offered by name must be on a fixed list. An address you type yourself is your decision. |
| Settings that end up in the wrong account | The tool warns when the signed-in user is not the account it runs as. Restore leaves the per-user settings of another account in the backup. |
| Private data in reports | `FaceitCheck.ps1` and `HealthCheck.ps1` print no computer name, account name or serial number of their own accord, and send nothing. The name of a setting can contain a folder path, so read the output before you post it. Backups hold the computer name and the account's SID, and stay on the PC. |

## What it does not protect against

- **Malware that already runs as administrator.** It can change anything, including these scripts and the backups.
- **Somebody who edits the code.** The guard stops mistakes and bad data, not a rewritten guard. Read a fork before you run it.
- **App removal.** Restore cannot bring apps back. Run Preview first.
