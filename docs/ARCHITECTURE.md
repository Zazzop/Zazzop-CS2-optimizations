# Architecture

One Windows executable, `cs2opt.exe`: app window, command line and rollback engine. No installer, no runtime, no kernel driver.

```
            browser window (internal/webui/static)          terminal
                        |  JSON over 127.0.0.1                 |
                internal/webui (jobs, events)                  |
                        |                                      |
                        +------------> internal/cli <----------+
                                   one command table
   cs2  bench  gpu  display  netx  win  system  power  hw  engine
                        |
   internal/journal     every change is recorded before it is made
   internal/engine      runs the embedded PowerShell engine (engine/)
```

**Every button is a command.** The window has no features of its own. It runs the same commands as the terminal and
shows their JSON. What cannot be done with a command cannot be done in the window, so there is one implementation, one set of
tests and one rollback for both.

## Folders

| Folder | Holds |
|---|---|
| `cmd/cs2opt` | entry point |
| `internal/core` | processes, registry, output, paths, elevation |
| `internal/cli` | command framework, the preview-apply-confirm gate |
| `internal/journal` | record and undo changes |
| `internal/webui` | local server, jobs, elevated helper; `static/` is the window |
| `internal/live` | samples for the dashboard |
| `internal/app` | wires the modules; scan, recommend, optimize, rollback, doctor, data |
| `internal/cs2`, `bench`, `gpu`, `display`, `netx`, `win`, `system`, `power`, `hw` | one module each |
| `internal/engine` | bridge to the PowerShell engine |
| `engine/` | the Windows engine: profiles, services, debloat, FACEIT guard, its own backups. Embedded in the executable, usable alone |
| `configs/` | CS2 configs, crosshairs and viewmodels. Embedded |

Go wants packages that nobody else may import under `internal/`, so there is no `src/`. The PowerShell engine stays one
folder because it also works without the executable.

## Why two languages

The Go modules measure, analyse and change single settings. The PowerShell engine applies whole Windows profiles: 160
services, tasks, apps and policies with dependency rules and a FACEIT guard, proven by a round trip on a real Windows in CI
(apply everything, restore, compare). Rewriting it would throw that evidence away.

They do not overlap: a feature lives on one side only. Both keep a journal of old values. `cs2opt rollback` shows both and
undoes them together, newest first.

## A change, step by step

1. The command reads the PC and builds a plan (`cli.Plan`). Without `--apply` it stops here.
2. In the window: the plan is shown, the user confirms. The server accepts `apply` only with the id of a finished preview with
   exactly the same arguments.
3. The window itself never has administrator rights. Windows shows its prompt, and a second, hidden `cs2opt` runs this one
   command. It takes the command from its command line only; over the connection it accepts nothing but "cancel".
4. The old value is written to the journal and flushed to disk, then the change is made. If it fails, it is undone at once.

## Window API

All answers are JSON. `POST` needs the header `X-CS2OPT: 1`. The session cookie comes from the single-use start address.

| Request | Answer |
|---|---|
| `GET /api/state` | build, elevated, folders, saved preferences |
| `GET /api/commands` | every command: path, group, summary, mutates, aliasOf, noAdmin (changes only the app's own data) |
| `GET /api/commands?path=gpu hags` | one command with its flags |
| `POST /api/run` `{argv, apply, preview, admin}` | 202 and the job. 409: no preview yet, or another change is running |
| `GET /api/jobs`, `GET /api/jobs/{id}` | jobs; one job with `result` (the command's JSON) and `log` |
| `POST /api/run` `{argv, confirm}` | answers "yes" to the `question` of the finished job `confirm`, for commands that change no setting (a download, a test that uses data) |
| `POST /api/jobs/{id}/cancel` | stops it like Ctrl+C |
| `GET /api/events` | server-sent events: `job` `{id, state, event}`, `live` (see `internal/live`). `?stream=jobs` or `?stream=live` asks for one of them; the hidden window closes `live`, so nothing is sampled during a match |
| `POST /api/prefs` | saves the language of the window |
| `POST /api/open` | opens one of the app's own folders in Explorer |

`event.kind` is `info`, `ok`, `warn`, `fail`, `step`, `progress` (`done`, `total`) or `data` (live samples of a running
measurement: `c.UI.Live(v)`).

## Rules for modules

- A command analyses with `advice.Finding`, changes through `c.Gate` and `journal.Session.Do`, and emits one JSON document with `c.Emit`.
- System access only through `c.Run`, `c.Reg` and small interfaces, so tests need no real system. Tests never change the PC.
- Never parse translated text (`netsh`, `powercfg`, service display names). Use CIM, Win32, GUIDs, SIDs.
- Never show a number that was not measured. A value that cannot be read is absent, with the reason.
- A new command appears in the window under Advanced Tools without extra work.

More detail for contributors: [MODULE_GUIDE.md](MODULE_GUIDE.md). The engine has its own [ARCHITECTURE.md](../engine/docs/ARCHITECTURE.md).
