package engine

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const (
	sessionPrefix = "engine-"
	stampLayout   = "20060102-150405"
	toolName      = "Zazzop CS2 Optimizations"
	maxBackup     = 32 << 20
)

var backupName = regexp.MustCompile(`^backup-(\d{8}-\d{6})\.json$`)

// sessionID names a run of the engine in the rollback list: the time stamp of
// its backup file, backup-20260101-120000.json.
func sessionID(backupFile string) string {
	return sessionPrefix + strings.TrimSuffix(strings.TrimPrefix(backupFile, "backup-"), ".json")
}

// IsSession tells a session of the engine from one of cs2opt itself.
func IsSession(id string) bool { return strings.HasPrefix(id, sessionPrefix) }

// Backup is one run of the engine, in the form of a rollback session. The
// engine keeps two files: the open backup with what can still be undone, and
// after the first Restore a full copy in the folder "restored".
type Backup struct {
	ID      string
	File    string // the name of the backup file, never a path
	Command string
	Created time.Time
	Entries []*journal.Entry
	index   map[string]int // list and position in the open file -> Seq
	text    map[int]string // Seq -> how the engine names the entry
}

// Pending counts the changes that are still in place.
func (b *Backup) Pending() int {
	n := 0
	for _, e := range b.Entries {
		if e.NeedsRevert() {
			n++
		}
	}
	return n
}

// lists are the kinds of changes of the engine (Register-CsChangeType). Kinds
// that both sides have carry the names of the Go journal, so that the rollback
// can see that a newer session changed the same thing.
var lists = []struct {
	name, kind string
	target     func(rawEntry) string
	text       func(rawEntry) string // the engine's own name; nil: the same as target
}{
	{"Registry", journal.KindRegistry, regTarget, func(e rawEntry) string { return e.str("Path") + `\` + e.str("Name") }},
	{"Services", "service-start", func(e rawEntry) string { return "service " + e.str("Name") }, nil},
	{"Tasks", "schtask", func(e rawEntry) string { return e.str("Path") + e.str("Name") }, func(e rawEntry) string { return "task " + e.str("Path") + e.str("Name") }},
	{"Features", "windows-feature", func(e rawEntry) string { return "Windows feature " + e.value }, nil},
	{"Defender", "defender-exclusion", func(e rawEntry) string { return "Defender exclusion " + e.str("Value") }, nil},
	{"NicDns", "netx-dns", func(e rawEntry) string { return e.str("Adapter") + ": DNS servers" }, nil},
	{"NicProps", "netx-nic", func(e rawEntry) string { return e.str("Adapter") + ": " + e.str("Keyword") }, nil},
	{"NicPower", "netx-nic", func(e rawEntry) string { return e.str("Adapter") + ": power saving" }, nil},
	{"NicBindings", "network-binding", func(e rawEntry) string { return e.str("Adapter") + ": " + e.str("ComponentID") }, nil},
	{"QosPolicies", "qos-policy", func(e rawEntry) string { return "QoS policy " + e.value }, nil},
	{"TcpSettings", "tcp-setting", func(e rawEntry) string { return "TCP " + e.str("Name") }, nil},
	{"TcpRegistry", journal.KindRegistry, regTarget, func(e rawEntry) string { return e.str("Path") + `\` + e.str("Name") }},
	{"PowerPlans", "power-plan-created", func(e rawEntry) string { return "power plan " + e.str("Plan") }, nil},
	{"PowerValues", "power-setting", func(e rawEntry) string { return "power setting " + e.str("Setting") }, nil},
	{"PowerActive", "powerplan", func(rawEntry) string { return "active power scheme" }, func(rawEntry) string { return "active power plan" }},
}

const removedApps = "AppxRemoved"

// rawEntry is an entry of a backup: an object, or only a name.
type rawEntry struct {
	fields map[string]any
	value  string
}

func (e rawEntry) str(name string) string {
	if v, ok := e.fields[name]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

func readEntry(b json.RawMessage) rawEntry {
	var e rawEntry
	if json.Unmarshal(b, &e.fields) != nil {
		_ = json.Unmarshal(b, &e.value)
	}
	return e
}

// regTarget turns HKLM:\Path into HKLM\Path, the form of the Go journal.
func regTarget(e rawEntry) string {
	return strings.Replace(e.str("Path"), `:\`, `\`, 1) + `\` + e.str("Name")
}

type backupFile struct {
	head struct{ Tool, Profile, Tier string }
	raw  map[string]json.RawMessage
}

func readBackupFile(path string) (*backupFile, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxBackup {
		return nil, fmt.Errorf("%d MB is too large for a backup", st.Size()>>20)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF")) // Windows PowerShell writes one
	f := &backupFile{}
	if err := errors.Join(json.Unmarshal(b, &f.head), json.Unmarshal(b, &f.raw)); err != nil {
		return nil, fmt.Errorf("not readable: %w", err)
	}
	if f.head.Tool != toolName || f.raw["Registry"] == nil {
		return nil, fmt.Errorf("this is not a backup of %s", toolName)
	}
	return f, nil
}

func (f *backupFile) entries(list string) []json.RawMessage {
	var out []json.RawMessage
	raw := bytes.TrimSpace(f.raw[list])
	if len(raw) == 0 || raw[0] != '[' || json.Unmarshal(raw, &out) != nil {
		return nil
	}
	return out
}

// unknownLists are kinds of changes this version does not know: a newer
// version made the backup. They are shown, never dropped.
func (f *backupFile) unknownLists() []string {
	var out []string
	for name := range f.raw {
		if name == "Steps" || name == removedApps || len(f.entries(name)) == 0 {
			continue
		}
		known := false
		for _, l := range lists {
			known = known || l.name == name
		}
		if !known {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

func (f *backupFile) command() string {
	for _, p := range profiles {
		if p.engine == f.head.Profile {
			return "windows profile apply " + p.id
		}
	}
	var steps []string
	_ = json.Unmarshal(f.raw["Steps"], &steps)
	return strings.TrimSpace("Windows engine: " + strings.Join(steps, ", "))
}

func canonical(b json.RawMessage) string {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return string(b)
	}
	c, _ := json.Marshal(v)
	return string(c)
}

// newBackup joins the two files of a run. An entry that is only in the full
// copy has been undone.
func newBackup(file string, created time.Time, open, full *backupFile) *Backup {
	src := full
	if src == nil {
		src = open
	}
	b := &Backup{ID: sessionID(file), File: file, Command: src.command(), Created: created, index: map[string]int{}, text: map[int]string{}}
	add := func(list, kind, target, text string, raw json.RawMessage, state journal.State) int {
		e := &journal.Entry{Seq: len(b.Entries) + 1, Kind: kind, Target: target, Before: raw, State: state, Time: created}
		b.Entries = append(b.Entries, e)
		b.text[e.Seq] = list + "|" + text
		return e.Seq
	}
	one := func(list, kind string, target, text func(rawEntry) string) {
		if text == nil {
			text = target
		}
		still := map[string][]int{}
		if open != nil {
			for i, raw := range open.entries(list) {
				k := canonical(raw)
				still[k] = append(still[k], i)
			}
		}
		for _, raw := range src.entries(list) {
			e, state, k := readEntry(raw), journal.Reverted, canonical(raw)
			at := still[k]
			if len(at) > 0 {
				state, still[k] = journal.Applied, at[1:]
			}
			seq := add(list, kind, target(e), text(e), raw, state)
			if len(at) > 0 {
				b.index[fmt.Sprintf("%s|%d", list, at[0])] = seq
			}
		}
	}
	for _, l := range lists {
		one(l.name, l.kind, l.target, l.text)
	}
	for _, name := range src.unknownLists() {
		same := func(rawEntry) string { return name }
		one(name, strings.ToLower(name), same, nil)
	}
	for _, raw := range src.entries(removedApps) {
		name := readEntry(raw).value
		add(removedApps, "appx-remove", "appx "+name, name, raw, journal.NotReversible)
	}
	return b
}

// Backups lists the runs of the engine, newest first, and the backup files
// that cannot be used.
func Backups(c *cli.Ctx) ([]*Backup, []journal.BadSession, error) {
	dir := BackupDir(c)
	open, bad, err := readDir(dir)
	if err != nil {
		return nil, nil, err
	}
	full, badFull, err := readDir(filepath.Join(dir, "restored"))
	if err != nil {
		return nil, nil, err
	}
	names := map[string]bool{}
	for n := range open {
		names[n] = true
	}
	for n := range full {
		names[n] = true
	}
	var out []*Backup
	for n := range names {
		// The local time of the PC that made it. The engine makes sure that a
		// newer run always has a later name, also when the clock was set back.
		at, err := time.ParseInLocation(stampLayout, backupName.FindStringSubmatch(n)[1], time.Local)
		if err != nil {
			bad = append(bad, journal.BadSession{File: filepath.Join(dir, n), Error: "the name holds no valid time"})
			continue
		}
		out = append(out, newBackup(n, at, open[n], full[n]))
	}
	slices.SortFunc(out, func(a, b *Backup) int { return strings.Compare(b.File, a.File) })
	return out, append(bad, badFull...), nil
}

func readDir(dir string) (map[string]*backupFile, []journal.BadSession, error) {
	ents, err := os.ReadDir(dir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil, nil
	case errors.Is(err, fs.ErrPermission):
		return nil, nil, fmt.Errorf("%w: the backups of the Windows engine in %s are readable by administrators only: run this in an elevated terminal", cli.ErrNeedAdmin, dir)
	case err != nil:
		return nil, nil, err
	}
	files := map[string]*backupFile{}
	var bad []journal.BadSession
	for _, e := range ents {
		if e.IsDir() || !backupName.MatchString(e.Name()) {
			continue
		}
		p := filepath.Join(dir, e.Name())
		f, err := readBackupFile(p)
		if err != nil {
			bad = append(bad, journal.BadSession{File: p, Error: err.Error()})
			continue
		}
		files[e.Name()] = f
	}
	return files, bad, nil
}

// whyOpen explains why the engine left an entry in the backup.
var whyOpen = map[string]string{
	"Rejected":  "not a setting of this tool: the backup may have been edited, or a newer version made it",
	"OtherUser": "a per-user setting of another account: run the rollback from that account",
	"Waiting":   "not possible now: is the network adapter connected, is Defender on?",
	"Failed":    "Windows refused it (see the messages above)",
	"Unknown":   "a kind of change this version does not know: use the version that made it",
}

// Restore undoes one run. Every change that was still in place gets a result.
func Restore(c *cli.Ctx, b *Backup) ([]journal.RollbackResult, error) {
	var ans struct {
		Left, Skipped int
		Open          []struct{ List, Text, Why string }
		Problems      []string
	}
	if err := Call(c, Request{Call: "restore", File: b.File}, &ans); err != nil {
		return nil, err
	}
	open := map[string][]string{}
	for _, o := range ans.Open {
		k := o.List + "|" + o.Text
		open[k] = append(open[k], o.Why)
	}
	var out []journal.RollbackResult
	for i := len(b.Entries) - 1; i >= 0; i-- {
		e := b.Entries[i]
		if !e.NeedsRevert() {
			continue
		}
		r := journal.RollbackResult{Seq: e.Seq, Kind: e.Kind, Target: e.Target, OK: true}
		k := b.text[e.Seq]
		switch why := open[k]; {
		case ans.Skipped > 0:
			r.OK, r.Error = false, strings.Join(ans.Problems, "; ")
		case len(why) > 0:
			open[k] = why[1:]
			r.OK, r.Error = false, whyOpen[why[0]]
			if r.Error == "" {
				r.Error = why[0]
			}
		}
		if !r.OK {
			e.Error = r.Error
		} else {
			e.State = journal.Reverted
		}
		out = append(out, r)
	}
	// Never call an entry undone when the engine says that something is left.
	for k, why := range open {
		if len(why) > 0 {
			return out, fmt.Errorf("the Windows engine left a change in place that this version cannot name: %s", k)
		}
	}
	return out, nil
}

// LiveChanged: the original value is not back. The engine records only the
// original, so it cannot tell its own value from one that something else set.
const LiveChanged journal.Drift = "not-original"

// EntryState is the check of one entry that can still be undone.
type EntryState struct {
	journal.EntryCheck
	Live journal.Drift
}

// Verify asks the engine about all open backups: would Restore accept every
// entry, and is the change still in place?
func Verify(c *cli.Ctx, bs []*Backup) ([]EntryState, []journal.BadSession, error) {
	by := map[string]*Backup{}
	for _, b := range bs {
		if b.Pending() > 0 {
			by[b.File] = b
		}
	}
	if len(by) == 0 {
		return nil, nil, nil
	}
	var ans struct {
		Backups []struct {
			File    string
			Ok      bool
			Problem string
			Entries []struct {
				List   string
				Index  int
				Ok     bool
				Live   string
				Detail string
			}
		}
	}
	if err := Call(c, Request{Call: "backups"}, &ans); err != nil {
		return nil, nil, err
	}
	live := map[string]journal.Drift{"applied": LiveChanged, "original": journal.DriftRestored}
	var out []EntryState
	var bad []journal.BadSession
	for _, x := range ans.Backups {
		b := by[x.File]
		if b == nil {
			continue // damaged files are known from Backups
		}
		if !x.Ok {
			bad = append(bad, journal.BadSession{File: filepath.Join(BackupDir(c), x.File), Error: x.Problem})
			continue
		}
		for _, y := range x.Entries {
			seq, ok := b.index[fmt.Sprintf("%s|%d", y.List, y.Index)]
			if !ok {
				continue
			}
			e := b.Entries[seq-1]
			s := EntryState{EntryCheck: journal.EntryCheck{Session: b.ID, Seq: seq, Kind: e.Kind, Target: e.Target, OK: y.Ok, Detail: y.Detail}, Live: live[y.Live]}
			if s.Live == "" {
				s.Live = journal.DriftUnknown
			}
			out = append(out, s)
		}
	}
	return out, bad, nil
}
