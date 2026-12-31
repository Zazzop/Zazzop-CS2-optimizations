package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
)

// Snapshot is a record of the configuration to compare with later. It holds no
// computer or user name and no address. Nothing is ever restored from it: that
// is what the backups of a run are for.
type Snapshot struct {
	Name        string `json:"name"`
	Created     string `json:"created"`
	ToolVersion string `json:"toolVersion"` // of the engine: another one may read other registry values
	Windows     string `json:"windows"`
	// Sections: what -> value. A section that could not be read is null and
	// has a reason in Missing; it is never empty instead.
	Sections map[string]map[string]string `json:"sections"`
	Missing  map[string]string            `json:"missing"`
}

const snapshotUsage = "Records services, tasks, startup apps, registry values, adapters, DNS, power plan, apps and (as administrator)\n" +
	"Windows features, to see later what changed. It changes nothing, and nothing is restored from it.\n" +
	"  cs2opt windows snapshot --name before        save one\n" +
	"  cs2opt windows snapshot compare before       what is different now\n" +
	"  cs2opt windows snapshot compare before after what differs between two"

var snapshotName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,40}$`)

func snapshotFile(c *cli.Ctx, name string) (string, error) {
	if !snapshotName.MatchString(name) {
		return "", fmt.Errorf("%w: %q is not a usable name: letters, digits, _ and - only", cli.ErrUsage, name)
	}
	return filepath.Join(c.Paths.Data, "snapshots", name+".json"), nil
}

func takeSnapshot(c *cli.Ctx, name string) (Snapshot, error) {
	c.UI.Info("reading the configuration of Windows")
	var s Snapshot
	err := Call(c, Request{Call: "state"}, &s)
	s.Name = name
	if s.Missing == nil {
		s.Missing = map[string]string{}
	}
	return s, err
}

func readSnapshot(c *cli.Ctx, name string) (Snapshot, error) {
	var s Snapshot
	p, err := snapshotFile(c, name)
	if err != nil {
		return s, err
	}
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return s, fmt.Errorf("there is no snapshot %q, see 'cs2opt windows snapshot list'", name)
	} else if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil || len(s.Sections) == 0 {
		return s, fmt.Errorf("not a snapshot: %s", p)
	}
	s.Name = name
	return s, nil
}

func runSnapshot(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows snapshot", snapshotUsage)
	name := fs.String("name", "", "name of the snapshot (default: date and time)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *name == "" {
		*name = "state-" + time.Now().Format("20060102-150405")
	}
	p, err := snapshotFile(c, *name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(p); err == nil {
		return fmt.Errorf("there is already a snapshot %q: choose another name, or delete %s", *name, p)
	}
	s, err := takeSnapshot(c, *name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := core.WriteJSONFile(p, s); err != nil {
		return err
	}
	return c.Emit(s, func() {
		c.UI.Header("Snapshot " + s.Name)
		var rows [][]string
		for _, k := range slices.Sorted(maps.Keys(s.Sections)) {
			n := fmt.Sprint(len(s.Sections[k]))
			if s.Sections[k] == nil {
				n = "not available: " + s.Missing[k]
			}
			rows = append(rows, []string{k, n})
		}
		c.UI.Table([]string{"SECTION", "ENTRIES"}, rows)
		c.UI.OK("saved: %s", p)
		c.UI.Info("a record to compare with; to undo changes use cs2opt rollback")
	})
}

// SnapshotInfo is one row of `windows snapshot list`.
type SnapshotInfo struct {
	Name    string `json:"name"`
	Created string `json:"created"`
	Windows string `json:"windows"`
}

func runSnapshotList(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("windows snapshot list", "Read-only."), args, false); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(c.Paths.Data, "snapshots", "*.json"))
	if err != nil {
		return err
	}
	list := []SnapshotInfo{}
	for _, f := range files {
		if s, err := readSnapshot(c, strings.TrimSuffix(filepath.Base(f), ".json")); err == nil {
			list = append(list, SnapshotInfo{s.Name, s.Created, s.Windows})
		} else {
			c.UI.Warn("%v", err)
		}
	}
	slices.SortStableFunc(list, func(a, b SnapshotInfo) int { return strings.Compare(a.Created, b.Created) })
	return c.Emit(list, func() {
		if len(list) == 0 {
			c.UI.Info("no snapshot yet: cs2opt windows snapshot --name before")
			return
		}
		var rows [][]string
		for _, s := range list {
			rows = append(rows, []string{s.Name, s.Created, s.Windows})
		}
		c.UI.Table([]string{"NAME", "CREATED", "WINDOWS"}, rows)
	})
}

// Difference is one entry that differs between two snapshots. An entry that
// one side does not have is "not there".
type Difference struct {
	Section string `json:"section"`
	Entry   string `json:"entry"`
	Before  string `json:"before"`
	After   string `json:"after"`
}

// SnapshotComparison is the result of `windows snapshot compare`.
type SnapshotComparison struct {
	Before      SnapshotInfo `json:"before"`
	After       SnapshotInfo `json:"after"`
	Differences []Difference `json:"differences"`
	Notes       []string     `json:"notes"`
}

func (r SnapshotComparison) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, d := range r.Differences {
		rows = append(rows, []string{d.Section, d.Entry, d.Before, d.After})
	}
	return []string{"section", "entry", "before", "after"}, rows
}

func compareSnapshots(a, b Snapshot) SnapshotComparison {
	r := SnapshotComparison{Before: SnapshotInfo{a.Name, a.Created, a.Windows}, After: SnapshotInfo{b.Name, b.Created, b.Windows}, Differences: []Difference{}, Notes: []string{}}
	keys := func(x, y map[string]string) []string {
		all := maps.Clone(x)
		maps.Copy(all, y)
		return slices.Sorted(maps.Keys(all))
	}
	sections := map[string]bool{}
	for _, s := range []Snapshot{a, b} {
		for k := range s.Sections {
			sections[k] = true
		}
	}
	const gone = "not there"
	for _, section := range slices.Sorted(maps.Keys(sections)) {
		x, y := a.Sections[section], b.Sections[section]
		if x == nil || y == nil {
			// Not a difference: reading it failed, usually without administrator rights.
			if x != nil || y != nil {
				r.Notes = append(r.Notes, section+" is not compared: only one of the two could read it (administrator rights?)")
			}
			continue
		}
		for _, k := range keys(x, y) {
			before, ok1 := x[k]
			after, ok2 := y[k]
			if !ok1 {
				before = gone
			}
			if !ok2 {
				after = gone
			}
			if ok1 != ok2 || before != after {
				r.Differences = append(r.Differences, Difference{section, k, before, after})
			}
		}
	}
	if a.Windows != b.Windows {
		r.Notes = append(r.Notes, fmt.Sprintf("Windows was updated in between (%s -> %s): some differences come from that", a.Windows, b.Windows))
	}
	if a.ToolVersion != b.ToolVersion {
		r.Notes = append(r.Notes, `made by two versions of this tool: registry values that only one of them knows show up as "not there"`)
	}
	return r
}

func runSnapshotCompare(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows snapshot compare", "Read-only. Usage: cs2opt windows snapshot compare <before> [after]. Without the second name: this PC now.")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	if fs.NArg() < 1 || fs.NArg() > 2 {
		return fmt.Errorf("%w: windows snapshot compare <before> [after]: names from 'cs2opt windows snapshot list'", cli.ErrUsage)
	}
	a, err := readSnapshot(c, fs.Arg(0))
	if err != nil {
		return err
	}
	var b Snapshot
	if fs.NArg() == 2 {
		b, err = readSnapshot(c, fs.Arg(1))
	} else {
		b, err = takeSnapshot(c, "now")
	}
	if err != nil {
		return err
	}
	r := compareSnapshots(a, b)
	return c.Emit(r, func() {
		c.UI.Header(fmt.Sprintf("%s (%s) -> %s (%s)", r.Before.Name, r.Before.Created, r.After.Name, r.After.Created))
		if len(r.Differences) == 0 {
			c.UI.OK("no difference")
		} else {
			_, rows := r.CSV()
			c.UI.Table([]string{"SECTION", "ENTRY", "BEFORE", "AFTER"}, rows)
		}
		for _, n := range r.Notes {
			c.UI.Warn("%s", n)
		}
	})
}
