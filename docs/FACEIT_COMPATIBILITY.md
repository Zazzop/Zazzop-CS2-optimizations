# FACEIT compatibility

This project is not affiliated with FACEIT. FACEIT has not reviewed, approved or certified it, and nobody but FACEIT can say what its anti-cheat accepts tomorrow. This page says what the project checks, what it never touches, and where each rule comes from.

## Check your PC

```powershell
.\scripts\FaceitCheck.ps1          # read-only. As administrator for the full answer
.\scripts\FaceitCheck.ps1 -Json
```

| Exit code | Meaning |
|---|---|
| 0 | pass: every requirement below was checked and is met (there can be warnings) |
| 1 | fail: at least one `required` entry is not met |
| 2 | the file given with `-RequirementsFile` cannot be used |
| 3 | incomplete: nothing failed, but something could not be read. Usually it needs administrator rights |

"Pass" means that the requirements this tool knows are met. It does not mean that FACEIT Anti-Cheat will start.

Apply runs the same checks before and after its changes and names every check that got worse.

## What is checked

The list is data: `Requirements` in `modules/FACEIT/FACEIT.psd1`, with the way each entry is checked. `required` that is not met is a fail. `rollout` (FACEIT asks more and more players for it) and `recommended` are warnings.

| Check | Level | FACEIT says so | Source |
|---|---|---|---|
| Windows version: Windows 11 with support, or Windows 10 22H2 | required | yes | [23117181142556](https://support.faceit.com/hc/en-us/articles/23117181142556) |
| No Windows Insider build | required | yes | [360015781019](https://support.faceit.com/hc/en-us/articles/360015781019) |
| UEFI and Secure Boot | required | yes | [4406281700370](https://support.faceit.com/hc/en-us/articles/4406281700370) |
| TPM 2.0 | required | yes | [4407006362002](https://support.faceit.com/hc/en-us/articles/4407006362002) |
| TPM ready for use | required | no, our reading of the TPM article | same |
| VBS | rollout | yes | [23117181142556](https://support.faceit.com/hc/en-us/articles/23117181142556) |
| IOMMU / DMA protection | rollout | yes | [19590307650588](https://support.faceit.com/hc/en-us/articles/19590307650588) |
| Memory Integrity (HVCI) | rollout | yes, for some players | [8546882512284](https://support.faceit.com/hc/en-us/articles/8546882512284) |
| Core isolation is still on after a restart | recommended | no | [Microsoft](https://learn.microsoft.com/windows/security/hardware-security/enable-virtualization-based-protection-of-code-integrity) |
| Hypervisor not switched off | required | no, but VBS needs it | [23117181142556](https://support.faceit.com/hc/en-us/articles/23117181142556) |
| Test signing off | required | yes | [360017243239](https://support.faceit.com/hc/en-us/articles/360017243239) |
| `nointegritychecks` and kernel debugging off | required | no | [Microsoft](https://learn.microsoft.com/windows-hardware/drivers/devtest/bcdedit--set) |
| DEP on | required | yes | [360017192040](https://support.faceit.com/hc/en-us/articles/360017192040) |
| Driver signature enforcement on | required | no, only the test signing part | [Microsoft](https://learn.microsoft.com/windows/win32/api/winternl/nf-winternl-ntquerysysteminformation) |
| Vulnerable driver blocklist on | recommended | no. FACEIT has [its own list](https://support.faceit.com/hc/en-us/articles/360014237259) | [Microsoft](https://learn.microsoft.com/windows/security/application-security/application-control/app-control-for-business/design/microsoft-recommended-driver-block-rules) |
| Windows Update services usable, not switched off by a policy | required | yes: missing updates stop it | [360014237719](https://support.faceit.com/hc/en-us/articles/360014237719) |
| Last update at most 60 days old | recommended | updates yes, the 60 days are ours | same |
| No restart pending for updates | recommended | no | same |
| An antivirus is on | recommended | no | [Microsoft](https://learn.microsoft.com/windows/win32/api/wscapi/nf-wscapi-wscgetsecurityproviderhealth) |
| FACEIT service and driver not disabled, if installed | required | yes: startup type Manual | [360014177880](https://support.faceit.com/hc/en-us/articles/360014177880) |
| Steam service not disabled, if installed | required | no | [Steam](https://help.steampowered.com/en/faqs/view/22C0-03D0-AE4B-04E8) |
| Cryptographic, time, WMI, firewall and Security Center services not disabled | required | no | [360014174740](https://support.faceit.com/hc/en-us/articles/360014174740) covers certificates |
| Root certificates may update | recommended | yes | [360014174740](https://support.faceit.com/hc/en-us/articles/360014174740) |

Dates that matter, as FACEIT gave them: TPM 2.0 is mandatory since 25 November 2025. Windows 10 needs Extended Security Updates from 14 October 2026 and is no longer accepted after October 2027. VBS and IOMMU are required in waves, starting with the highest rated players, until everybody needs them.

### How sure this is

- Reviewed on 25 December 2026. **support.faceit.com refused automated reading (HTTP 403), so the FACEIT articles were read as quoted by a search index, not on the page.** Wording may have changed since. Open the linked article before you change anything in your UEFI.
- Entries without "yes" above have `Confirmed = $false` in the data. They are this project's caution or Microsoft's advice.
- Not checked: whether a certain driver is on FACEIT's block list, the clock offset (only that the time service may run), and the UEFI's own settings where Windows does not report them.
- Without administrator rights the TPM's readiness, the FACEIT and Steam services and the boot settings for the next start are skipped or only seen for the current start.

## What is preserved, and why

No module may change these. The list is in `Guard` of `modules/FACEIT/FACEIT.psd1`, and `src/Validation/Guard.ps1` compares every change with it before the change reaches the backup, let alone the PC. Tests hold the guard to it.

| Never changed | Why |
|---|---|
| Secure Boot, TPM, VBS, HVCI, hypervisor, IOMMU and DMA remapping | FACEIT requires them or is rolling them out |
| Boot settings. `bcdedit` is only read, with `/enum` | test signing, debugging and switched-off integrity checks stop anti-cheats |
| Driver signing, vulnerable driver blocklist, process and CPU mitigations, DEP | they keep cheat drivers and exploits out of the kernel |
| FACEIT, Steam, Vanguard, EasyAntiCheat and BattlEye services, their settings, and whatever the FACEIT and Steam services depend on | an anti-cheat that cannot start means no match |
| Drivers: none is ever disabled | storage, input and network stop, or the anti-cheat sees a manipulated system |
| Defender, firewall, SmartScreen, User Account Control, Security Center | protection stays on. The only exclusion that can be asked for is the CS2 folder |
| Windows Update: services, tasks, policies. Allowed are only active hours and drivers in quality updates | FACEIT refuses PCs without current updates |
| Cryptographic services, root certificates, Windows Time | signatures and logins fail without them |
| The MAC address and what an adapter says it is | hardware identity must be real |
| `cs2.exe` priority, processor idle states, core count | no evidence of a benefit, and a risk of instability |
| Store, runtimes, Security app, graphics driver apps | other programs need them |

The guard is strict by design:

- A type of change it does not know is blocked until it is added to `AllowedTypes`.
- Registry paths must be plain. `ControlSet001`, doubled or trailing backslashes, forward slashes, wildcards and letters that only look like ASCII are refused. `WOW6432Node` is judged like the normal key.
- `Start` of a service in the registry is judged like a change of the service.
- The rules themselves are tested when they are loaded. If one stops protecting something from a fixed sample list in the code, every change is blocked and no app is removed.

What it cannot do: it judges the changes this project makes. It does not stop another program, and it does not stop somebody who edits the code.

## When FACEIT changes its requirements

1. Copy `modules/FACEIT/FACEIT.psd1` and edit `Requirements`: the level, `Windows`, `MaxDays`, the source, and `Reviewed`.
2. Try it: `.\scripts\FaceitCheck.ps1 -RequirementsFile .\my.psd1`. The file is read as data, never run. Misspelled levels, missing entries, wrong dates and a weakened guard are refused with a message.
3. Replace the original and open a pull request with a link to the article.

A new `Id` without a check in the code is shown as "skip" and makes the verdict incomplete, so nobody overlooks it.

## FACEIT AC does not start

1. Run `FaceitCheck.ps1` as administrator and fix what fails. Secure Boot, TPM and IOMMU are UEFI settings. Have your BitLocker recovery key at hand before you change them.
2. Install all Windows updates, the optional driver updates too, and restart.
3. If it worked before a run of this tool, undo the run ([RESTORE.md](RESTORE.md)), restart and try again. Then open an issue with the output of `FaceitCheck.ps1`.
4. Otherwise ask [FACEIT support](https://support.faceit.com/hc/en-us). Only they can read the anti-cheat's own error.
