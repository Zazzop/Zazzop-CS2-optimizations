package bench

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cs2"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/system"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/win/winsvc"
)

const stateFile = "pcstate.json"

// PCState is what ran and how the PC was set just before a capture. It is kept
// in the session folder, so that two sessions can be compared later: "what
// changed on the PC between the runs?". Reading it needs no administrator
// rights and happens before the recording starts, never during it.
type PCState struct {
	Taken     time.Time         `json:"taken"`
	Services  map[string]string `json:"services"`  // name -> start type, "running" added when it ran
	Startup   []string          `json:"startup"`   // enabled programs that start with Windows
	Processes []string          `json:"processes"` // names, each once
	Settings  map[string]string `json:"settings"`  // registry values of the tweak catalog
	Video     map[string]string `json:"video"`     // cs2_video.txt
	Missing   []string          `json:"missing,omitempty"`
}

const notSet = "not set"

func readPCState(c *cli.Ctx, game cs2.GameFacts, now time.Time) *PCState {
	s := &PCState{Taken: now, Services: map[string]string{}, Startup: []string{}, Processes: []string{}, Settings: map[string]string{}, Video: game.Video}
	if l, err := winsvc.Default.List(); err != nil {
		s.Missing = append(s.Missing, "services: "+err.Error())
	} else {
		for _, x := range l {
			if x.PerUserInstance {
				continue // the name holds a number that changes at every sign-in
			}
			v := x.Start
			if x.State == "running" {
				v += ", running"
			}
			s.Services[x.Name] = v
		}
	}
	for _, e := range system.ReadStartup(c.Reg) {
		if e.Enabled && !e.ReadOnly && !slices.Contains(s.Startup, e.Name) {
			s.Startup = append(s.Startup, e.Name)
		}
	}
	if ps, err := processLister(); err != nil {
		s.Missing = append(s.Missing, "processes: "+err.Error())
	} else {
		for _, p := range ps {
			if p.Name != "" && !slices.Contains(s.Processes, p.Name) {
				s.Processes = append(s.Processes, p.Name)
			}
		}
		slices.Sort(s.Processes)
	}
	for _, t := range win.Catalog() {
		for _, r := range t.Registry {
			v, err := c.Reg.Get(r.Hive, r.Path, r.Name)
			if err != nil {
				continue
			}
			s.Settings[t.Title+": "+r.Name] = regText(v)
		}
	}
	return s
}

func regText(v core.RegValue) string {
	switch {
	case !v.Exists:
		return notSet
	case v.Type == "DWORD" || v.Type == "QWORD":
		return fmt.Sprint(v.Num)
	}
	return v.Str
}

func savePCState(c *cli.Ctx, id string, s *PCState) {
	dir, err := sessionDir(c, id)
	if err == nil {
		err = core.WriteJSONFile(filepath.Join(dir, stateFile), s)
	}
	if err != nil {
		c.UI.Warn("the state of the PC was not saved with the run: %v", err)
	}
}

func loadPCState(c *cli.Ctx, id string) *PCState {
	dir, err := sessionDir(c, id)
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(filepath.Join(dir, stateFile))
	if err != nil {
		return nil
	}
	var s PCState
	if json.Unmarshal(b, &s) != nil {
		return nil
	}
	return &s
}

// PCChange is one difference between two PC states.
type PCChange struct {
	Kind   string `json:"kind"` // service, startup, process, windows, video
	Name   string `json:"name"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// The names a process list always differs in without meaning anything.
var noisyProcesses = []string{"cs2opt.exe", "PresentMon*", "nvidia-smi.exe", "conhost.exe", "dllhost.exe", "SearchProtocolHost.exe", "SearchFilterHost.exe",
	"WmiPrvSE.exe", "backgroundTaskHost.exe", "RuntimeBroker.exe", "smartscreen.exe", "audiodg.exe", "consent.exe", "TrustedInstaller.exe", "TiWorker.exe"}

func noisy(name string) bool {
	return slices.ContainsFunc(noisyProcesses, func(n string) bool {
		if p, ok := strings.CutSuffix(n, "*"); ok {
			return len(name) >= len(p) && strings.EqualFold(name[:len(p)], p)
		}
		return strings.EqualFold(n, name)
	})
}

// diffStates lists what is different in b, the settings first.
func diffStates(a, b *PCState) []PCChange {
	out := []PCChange{}
	maps := func(kind string, x, y map[string]string, missing string) {
		if len(x) == 0 || len(y) == 0 {
			return // not known on one side
		}
		names := keys(x)
		for n := range y {
			if _, ok := x[n]; !ok {
				names = append(names, n)
			}
		}
		slices.Sort(names)
		for _, n := range names {
			va, oka := x[n]
			vb, okb := y[n]
			if !oka {
				va = missing
			}
			if !okb {
				vb = missing
			}
			if va == vb || (kind == "service" && startOf(va) == startOf(vb) && startOf(va) == winsvc.StartManual) {
				continue // Windows starts and stops manual services as it likes
			}
			out = append(out, PCChange{kind, n, va, vb})
		}
	}
	lists := func(kind string, x, y []string, there, gone string) {
		for _, n := range x {
			if !slices.Contains(y, n) && !noisy(n) {
				out = append(out, PCChange{kind, n, there, gone})
			}
		}
		for _, n := range y {
			if !slices.Contains(x, n) && !noisy(n) {
				out = append(out, PCChange{kind, n, gone, there})
			}
		}
	}
	maps("video", a.Video, b.Video, notSet)
	maps("windows", a.Settings, b.Settings, notSet)
	maps("service", a.Services, b.Services, "not installed")
	lists("startup", a.Startup, b.Startup, "starts with Windows", "off")
	lists("process", a.Processes, b.Processes, "running", "not running")
	return out
}

func startOf(v string) string { s, _, _ := strings.Cut(v, ","); return s }

// pcChanges compares the newest run of a with the oldest run of b that kept
// their state, and says why when that is not possible.
func pcChanges(c *cli.Ctx, a, b []*Summary) ([]PCChange, string) {
	find := func(ss []*Summary, newest bool) *PCState {
		ss = slices.Clone(ss)
		slices.SortFunc(ss, func(x, y *Summary) int { return x.Started.Compare(y.Started) })
		if newest {
			slices.Reverse(ss)
		}
		for _, s := range ss {
			if st := loadPCState(c, s.ID); st != nil {
				return st
			}
		}
		return nil
	}
	sa, sb := find(a, true), find(b, false)
	if sa == nil || sb == nil {
		return []PCChange{}, "What changed on the PC between the runs is not known: imported runs and runs of older versions did not keep the state of the PC."
	}
	return diffStates(sa, sb), ""
}
