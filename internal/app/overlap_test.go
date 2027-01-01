package app

import (
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/system"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win"
)

// The Windows engine (windows profile apply) and the Go commands can change
// the same registry value, service, task or app. These tests read both
// catalogs and fail when the two want different things without a reason that
// is written down here. The result is docs/research/engine-overlap.md:
//
//	go test ./internal/app -run TestEngineOverlap -update-overlap

var updateOverlap = flag.Bool("update-overlap", false, "write docs/research/engine-overlap.md")

const overlapDoc = "../../docs/research/engine-overlap.md"

const (
	noDetection = "The Go command changes one service by name and does not look at the PC, so it refuses. The engine disables it only when its test shows that the PC does not use it (hardware, shares, Remote Desktop, Xbox games)."
	broadApps   = "The Go command protects everything that starts with this name, because it does not check what depends on an app. The engine reads the dependencies and the system flag of every package first."
	extremeOnly = "Only in the aggressive profile, which names the cost. The Go command is for single apps and stays careful."
)

// reasons: why the two sides may differ. A reason nobody needs any more fails
// the test too.
var reasons = map[string]string{
	"service:wsearch": "The Go command proposes manual: Windows can still start the index. The aggressive engine profiles trade search for fewer processes and say so.",
	"service:sysmain": "As WSearch. The engine also keeps it with a hard disk, less than 16 GB RAM or an unknown disk.",

	"service:lanmanserver": noDetection, "service:sharedaccess": noDetection, "service:iphlpsvc": noDetection, "service:lmhosts": noDetection,
	"service:wlansvc": noDetection, "service:bthserv": noDetection, "service:btagservice": noDetection,
	"service:bthavctpsvc": noDetection, "service:bluetoothuserservice": noDetection, "service:xblauthmanager": noDetection,
	"service:xblgamesave": noDetection, "service:xboxnetapisvc": noDetection, "service:bcastdvruserservice": noDetection,
	"service:ncbservice": "Only in the aggressive profile, with its cost: Store apps get no live connection. The Go command refuses all network services.",

	`task:\microsoft\xblgamesave\xblgamesavetask`: "The engine disables it only when no Xbox app games are installed. The Go command does not check that and refuses.",

	"app:microsoft.gamingapp":                   "The engine's safe profile keeps the Xbox app while games are installed with it. The Go command does not check that and refuses.",
	"app:microsoft.xboxgamingoverlay":           extremeOnly + " Never removed on a dual-CCD X3D CPU.",
	"app:microsoft.xboxidentityprovider":        extremeOnly,
	"app:microsoft.xbox.tcui":                   extremeOnly,
	"app:microsoft.paint":                       extremeOnly,
	"app:microsoft.windows.photos":              extremeOnly,
	"app:microsoft.edge.gameassist":             broadApps,
	"app:microsoft.windows.aihub":               broadApps,
	"app:microsoft.windows.ai.copilot.provider": broadApps,
	"app:microsoft.windows.copilot":             broadApps,
	"app:microsoftwindows.client.webexperience": broadApps,
	"app:microsoftwindows.crossdevice":          broadApps,
}

type overlapRow struct {
	key, name, goSide, engineSide string
	conflict                      bool
}

func list(v any) []any { l, _ := v.([]any); return l }

func str(v any) string { s, _ := v.(string); return s }

// profileOf names the first profile of cs2opt that includes a tier.
var profileOf = map[string]string{"Safe": "safe", "Aggressive": "performance", "Extreme": "aggressive"}

var tiers = []string{"Safe", "Aggressive", "Extreme"}

type engineValue struct {
	where, kind, value string
	missingIsDefault   bool
}

func engineRegistry(cat map[string]map[string]any) map[string]engineValue {
	out := map[string]engineValue{}
	var walk func(where string, v any)
	walk = func(where string, v any) {
		switch x := v.(type) {
		case []any:
			for _, y := range x {
				walk(where, y)
			}
		case map[string]any:
			if str(x["Path"]) != "" && str(x["Name"]) != "" && x["Kind"] != nil {
				key := strings.ToLower(strings.Replace(str(x["Path"]), `:\`, `\`, 1) + `\` + str(x["Name"]))
				mid, _ := x["MissingIsDefault"].(bool)
				out[key] = engineValue{where, map[string]string{"DWord": "DWORD", "String": "SZ"}[str(x["Kind"])], fmt.Sprint(x["Value"]), mid}
				return
			}
			for k, y := range x {
				switch {
				case k == "Retired":
				case profileOf[k] != "":
					walk(profileOf[k], y)
				default:
					walk(where, y)
				}
			}
		}
	}
	for _, m := range cat {
		walk("on request", m)
	}
	return out
}

func registryRows(t *testing.T, cat map[string]map[string]any) []overlapRow {
	eng := engineRegistry(cat)
	var out []overlapRow
	add := func(hive, path, name, source string, want core.RegValue, also []core.RegValue) {
		e, ok := eng[strings.ToLower(hive+`\`+path+`\`+name)]
		if !ok {
			return
		}
		same := func(v core.RegValue) bool {
			return v.Type == e.kind && (v.Type == "DWORD" && fmt.Sprint(v.Num) == e.value || v.Type == "SZ" && v.Str == e.value)
		}
		// "Missing" and a value that means the same as missing agree, when both
		// sides know it: otherwise one side reports what the other one wrote.
		agree := same(want) || !want.Exists && e.missingIsDefault && slices.ContainsFunc(also, same)
		text := want.String()
		if !want.Exists {
			text = "not set"
		}
		out = append(out, overlapRow{"registry:" + strings.ToLower(hive+`\`+path+`\`+name), hive + `\` + path + `\` + name,
			text + ", " + source, e.value + " (" + e.kind + "), " + e.where, !agree})
	}
	for _, tw := range win.Catalog() {
		for _, r := range tw.Registry {
			v, err := r.Desired()
			if err != nil {
				t.Fatal(err)
			}
			add(r.Hive, r.Path, r.Name, "tweak `"+tw.ID+"` ("+tw.Profile+")", v, nil)
		}
	}
	for _, p := range win.PlaceboDefaults() {
		add(p.Hive, p.Path, p.Name, "`windows tweaks defaults`", p.Default, p.Also)
	}
	return out
}

func serviceRows(cat map[string]map[string]any) []overlapRow {
	where := map[string]string{}
	for _, tier := range tiers {
		set, _ := cat["Services"][tier].(map[string]any)
		add := func(l any, note string) {
			for _, x := range list(l) {
				if where[str(x)] == "" {
					where[str(x)] = profileOf[tier] + note
				}
			}
		}
		add(set["Services"], "")
		add(set["UserServices"], "")
		for _, g := range list(set["Groups"]) {
			m := g.(map[string]any)
			add(m["Services"], ", group "+str(m["Name"]))
			add(m["UserServices"], ", group "+str(m["Name"]))
		}
	}
	var out []overlapRow
	for name, w := range where {
		row := overlapRow{key: "service:" + strings.ToLower(name), name: name, engineSide: "disabled, " + w}
		if g := system.ServiceGroup(name); g != "" {
			row.goSide, row.conflict = "refused ("+g+")", true
			out = append(out, row)
			continue
		}
		for _, c := range system.CuratedServices() {
			if strings.EqualFold(c.Name, name) {
				row.goSide, row.conflict = c.Proposed+" ("+c.Profile+")", c.Proposed != "disabled"
				out = append(out, row)
			}
		}
	}
	return out
}

func taskRows(cat map[string]map[string]any) []overlapRow {
	safe := system.SafeTasks()
	var out []overlapRow
	for _, tier := range tiers {
		set, _ := cat["ScheduledTasks"][tier].(map[string]any)
		for _, x := range list(set["Tasks"]) {
			p := str(x)
			row := overlapRow{key: "task:" + strings.ToLower(p), name: p, engineSide: "disabled, " + profileOf[tier]}
			switch {
			case system.TaskProtected(p):
				row.goSide, row.conflict = "refused", true
			case safe[p] != "":
				// The careful side may be the Go command, never the other way round:
				// "safe" must not cost something that the engine warns about.
				row.goSide, row.conflict = "disabled ("+safe[p]+")", safe[p] == "safe" && tier != "Safe"
			default:
				continue
			}
			out = append(out, row)
		}
	}
	return out
}

func appRows(cat map[string]map[string]any) []overlapRow {
	goSide := map[string]string{}
	for _, a := range win.RemovableApps() {
		goSide[strings.ToLower(a.Name)] = a.Profile
	}
	var out []overlapRow
	for _, tier := range tiers {
		set, _ := cat["WindowsDebloat"][tier].(map[string]any)
		for k, v := range set {
			if !strings.HasPrefix(k, "Appx") {
				continue
			}
			for _, x := range list(v) {
				n := str(x)
				row := overlapRow{key: "app:" + strings.ToLower(n), name: n, engineSide: "removed, " + profileOf[tier]}
				if p := goSide[strings.ToLower(n)]; p != "" {
					row.goSide, row.conflict = "removed ("+p+")", p == "safe" && tier != "Safe"
				} else if win.ProtectedApp(n) {
					row.goSide, row.conflict = "refused", true
				} else {
					continue
				}
				out = append(out, row)
			}
		}
	}
	return out
}

const overlapIntro = `# Settings that both the Windows engine and the Go commands can change

Made by a test, do not edit: ` + "`go test ./internal/app -run TestEngineOverlap -update-overlap`" + `.

` + "`windows profile apply`" + ` runs the PowerShell engine with a whole profile. The other commands (` + "`windows tweaks`, `windows debloat`, `system services`, `system tasks`" + `, ...)
change one thing at a time. Both can meet the same registry value, service, task or app. The test fails when the two sides want
different values and no reason is written down.

## Undo order

- Both sides save the value they find before they change it, each in its own store. ` + "`cs2opt rollback`" + ` merges the two lists by time and
  undoes the newest session first, so a value that both changed ends at the one from before the first change.
- If only an older session is picked, the plan warns that a newer session changed the same value, also when the two come from
  different sides.
- When ` + "`--all`" + ` cannot undo a run of the engine, it stops there. An older session undone over a newer one would come back later.
- After an older run of the engine was undone alone, the engine takes the same settings out of its newer backups.
- Setting a value that is already right is no change on both sides: it is not saved, and undoing does not touch it.

## Values a command leaves to you

These commands write what you ask for, so there is no fixed value to compare. The same undo rules hold.

| Setting | Go command | Engine |
|---|---|---|
| Hardware-accelerated GPU scheduling (HwSchMode) | ` + "`gpu hags --enable` or `--disable`" + ` | on, only with ` + "`--hags`" + ` |
| Game Mode (AutoGameModeEnabled) | ` + "`gpu gamemode`" + ` | on, safe |
| Startup apps (StartupApproved) | one entry by name | all that are not on the keep list |
| Power plan | ` + "`power set`" + ` | per profile; a laptop keeps its plan unless ` + "`--power-plan-on-laptop`" + ` is given |
| Update sharing (DODownloadMode) | ` + "`windows update`" + ` | off, safe |
| Network adapter: Energy Efficient Ethernet, selective suspend, "turn off this device" | ` + "`network nic tune`" + `, off | off, safe |
| Network adapter: power saving of the maker, interrupt moderation | ` + "`network nic tune`" + `, off, each only with its own option | off, safe; interrupt moderation only in aggressive |
| TCP settings and NetworkThrottlingIndex of other tools | ` + "`network tcp reset`" + `, back to the Windows defaults; ` + "`windows tweaks defaults`" + ` resets NetworkThrottlingIndex to the same 10 | the same defaults, only with ` + "`--reset-tcp`" + ` |
| Graphics card for cs2.exe (UserGpuPreferences) | ` + "`gpu hwaccel`" + ` | the fast one, safe |
| DNS servers | ` + "`network dns set`" + ` | only with ` + "`--dns`" + ` |
`

func TestEngineOverlap(t *testing.T) {
	cat, err := engine.Catalog()
	if err != nil {
		t.Fatal(err)
	}
	used := map[string]bool{}
	var doc strings.Builder
	doc.WriteString(overlapIntro)
	for _, part := range []struct {
		title, note string
		rows        []overlapRow
		min         int
	}{
		{"Registry values", "Safe, performance and aggressive are the profiles of `windows profile apply`; each one includes the ones before it.", registryRows(t, cat), 30},
		{"Services", "", serviceRows(cat), 20},
		{"Scheduled tasks", "The Go list may be more careful than the engine (a wider profile), not less.", taskRows(cat), 15},
		{"Apps", "As for tasks. Removed apps do not come back with a rollback, on both sides.", appRows(cat), 40},
	} {
		if len(part.rows) < part.min {
			t.Errorf("%s: only %d rows. Was a catalog renamed?", part.title, len(part.rows))
		}
		slices.SortFunc(part.rows, func(a, b overlapRow) int { return strings.Compare(a.key, b.key) })
		fmt.Fprintf(&doc, "\n## %s\n\n", part.title)
		if part.note != "" {
			doc.WriteString(part.note + "\n\n")
		}
		doc.WriteString("| Name | Go command | Engine | Difference |\n|---|---|---|---|\n")
		for _, r := range part.rows {
			why := ""
			if r.conflict {
				why = reasons[r.key]
				used[r.key] = true
				if why == "" {
					t.Errorf("%s: Go wants %q, the engine %q. Make them agree, or write the reason into `reasons`", r.key, r.goSide, r.engineSide)
				}
			}
			fmt.Fprintf(&doc, "| `%s` | %s | %s | %s |\n", r.name, r.goSide, r.engineSide, why)
		}
	}
	for k := range reasons {
		if !used[k] {
			t.Errorf("%s has a reason but no difference any more: delete it", k)
		}
	}
	if *updateOverlap {
		if err := os.WriteFile(overlapDoc, []byte(doc.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(overlapDoc)
	if err != nil {
		t.Fatal(err)
	}
	if strings.ReplaceAll(string(b), "\r\n", "\n") != doc.String() {
		t.Errorf("%s is out of date: run the command in its first lines", overlapDoc)
	}
}
