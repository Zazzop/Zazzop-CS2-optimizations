# Security

This app changes Windows settings as administrator. This page says what it trusts, what it protects, and how to report a problem.
How undo works is described in [docs/SAFETY_AND_ROLLBACK.md](docs/SAFETY_AND_ROLLBACK.md).

## Reporting a vulnerability

Use **Security > Report a vulnerability** in this repository. If the button is not there, open an issue that only asks for a
private contact. Do not put the details in a public issue.

## Security model

| Threat | Protection |
|---|---|
| A tampered download | Every release has `SHA256SUMS.txt`. The executable is not code-signed, so compare the hash before the first start. The same commit and Go version build the same file again. |
| A web page that talks to the app window | The window's server listens on 127.0.0.1 only. The start address works once and is exchanged for a strict session cookie. Host, Origin and Sec-Fetch-Site are checked, and every change needs an extra header that other pages cannot send. |
| Script injected into the window | The content security policy allows only the app's own files: no inline scripts, nothing from the internet. |
| A change nobody confirmed | A command changes nothing without a preview. The window's server accepts "apply" only for a finished preview with exactly the same arguments. |
| Another program that uses the administrator process | The window has no administrator rights. Windows asks for each change, and a hidden process runs that one command and ends. It takes the command from its command line and accepts only the word "cancel" afterwards. |
| A forged backup that turns undo into a way to write any setting | Both backup folders below `C:\ProgramData` belong to Administrators and SYSTEM. Every entry is checked against a list of what this app may write before it is restored. |
| A harmful change to a profile | The guard of the PowerShell engine judges every change before it is made and blocks what it does not know. |
| A fake tool with the name of a Windows tool | Windows tools are started from System32, not from `PATH`. |
| Weaker protection of the PC | Defender, SmartScreen, VBS, HVCI, Secure Boot, TPM, driver signing and boot settings are never changed. Windows Update keeps working. |

## Connections to the internet

The app has no telemetry and no account. It connects only when a command needs it:

| Where | When |
|---|---|
| `api.steampowered.com` and Valve's relays | server list, ping and connection tests |
| `speed.cloudflare.com` | the bufferbloat test and server comparison |
| public DNS servers | the DNS test |
| `nvidia.com`, `gfwsl.geforce.com` | the driver check, which sends the card model and Windows version |
| `github.com/GameTechDev/PresentMon` | only after you confirm the download. One fixed version, checked by SHA-256 |

## What it does not protect against

- **Malware that already runs as administrator.** It can change anything, including this app and its backups.
- **Malware that runs as you, before you confirm the Windows prompt.** It can replace a file in a folder you can write to. Keep
  the executable in a folder that only administrators can change if that worries you.
- **Steps that cannot be undone.** Removed Store apps and deleted temporary files do not come back. The preview marks them.
- **A changed copy.** The guards stop mistakes and bad data, not somebody who rewrites them. Read a fork before you run it.
