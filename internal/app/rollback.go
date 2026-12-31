package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/engine"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// Who made a session. The Windows engine keeps its own backups; the rollback
// treats them as sessions like any other.
const (
	sourceGo     = "cs2opt"
	sourceEngine = "engine"
)

type sessionView struct {
	ID      string           `json:"id"`
	Source  string           `json:"source,omitempty"`
	Command string           `json:"command"`
	Created string           `json:"created"`
	Pending int              `json:"pendingReverts"`
	Entries []*journal.Entry `json:"entries,omitempty"`
}

type sessionViews []sessionView

func (v sessionViews) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, s := range v {
		if len(s.Entries) == 0 {
			rows = append(rows, []string{s.ID, s.Created, strconv.Itoa(s.Pending), s.Command, "", "", "", ""})
		}
		for _, e := range s.Entries {
			rows = append(rows, []string{s.ID, s.Created, strconv.Itoa(s.Pending), s.Command, strconv.Itoa(e.Seq), e.Kind, string(e.State), e.Target})
		}
	}
	return []string{"session", "created", "to_revert", "command", "entry", "kind", "state", "target"}, rows
}

// session is one entry of the common rollback list: a session of the journal
// or a run of the Windows engine. Exactly one of the two is set.
type session struct {
	id      string
	command string
	created time.Time
	journal *journal.Session
	engine  *engine.Backup
}

func (s *session) source() string {
	if s.engine != nil {
		return sourceEngine
	}
	return sourceGo
}

func (s *session) entries() []*journal.Entry {
	if s.engine != nil {
		return s.engine.Entries
	}
	return s.journal.Entries
}

func (s *session) pending() int {
	if s.engine != nil {
		return s.engine.Pending()
	}
	return s.journal.Pending()
}

func (s *session) find(seq int) *journal.Entry {
	for _, e := range s.entries() {
		if e.Seq == seq {
			return e
		}
	}
	return nil
}

func (s *session) view(detail bool) sessionView {
	v := sessionView{ID: s.id, Source: s.source(), Command: s.command, Created: s.created.Format("2006-01-02 15:04:05"), Pending: s.pending()}
	if detail {
		v.Entries = s.entries()
	}
	return v
}

// mergeSessions joins the two lists, newest first. Both are in the right order
// already and stay in it: the engine's order comes from its file names, which
// are right even when the clock was set back.
func mergeSessions(js []*journal.Session, bs []*engine.Backup) []*session {
	out := make([]*session, 0, len(js)+len(bs))
	for len(js) > 0 || len(bs) > 0 {
		if len(bs) == 0 || len(js) > 0 && !js[0].Created.Before(bs[0].Created) {
			out = append(out, &session{id: js[0].ID, command: js[0].Command, created: js[0].Created, journal: js[0]})
			js = js[1:]
			continue
		}
		out = append(out, &session{id: bs[0].ID, command: bs[0].Command, created: bs[0].Created, engine: bs[0]})
		bs = bs[1:]
	}
	return out
}

// changeKey names the thing an entry changed, the same way for both sources.
// Network adapters are known by their GUID: the journal uses the description
// in its target, the engine the name of the connection.
func changeKey(e *journal.Entry) string {
	target := strings.ToLower(e.Target)
	var nic struct{ GUID, Keyword string }
	if strings.HasPrefix(e.Kind, "netx-") && json.Unmarshal(e.Before, &nic) == nil && nic.GUID != "" {
		target = strings.ToLower(strings.Trim(nic.GUID, "{}") + " " + nic.Keyword)
	}
	return e.Kind + "|" + target
}

// newerSession returns the newest session above all[i] that changed the same
// thing and is still in place.
func newerSession(all []*session, i int, e *journal.Entry) string {
	key := changeKey(e)
	for _, s := range all[:i] {
		for _, x := range s.entries() {
			if x.NeedsRevert() && changeKey(x) == key {
				return s.id
			}
		}
	}
	return ""
}

func rollbackCommands() []*cli.Command {
	return []*cli.Command{
		{
			Path:    "rollback",
			Summary: "Undo recorded changes: a session id, --last, --all, or single entries with --entry",
			Usage: "Without --apply this only shows what would be reverted. The list also holds the runs of the Windows engine\n" +
				"(windows profile apply); their ids start with engine- and they are undone as a whole.\n" +
				"  cs2opt rollback                            list sessions\n" +
				"  cs2opt rollback --last --apply             undo the most recent session\n" +
				"  cs2opt rollback <id> --apply               undo one session\n" +
				"  cs2opt rollback <id> --entry 2,5 --apply   undo only these entries (numbers: rollback list --detail)\n" +
				"  cs2opt rollback --all --apply              undo everything, newest first",
			Mutates: true,
			Run:     runRollback,
		},
		{
			Path:    "rollback list",
			Summary: "List rollback sessions and their entries",
			Run: func(c *cli.Ctx, args []string) error {
				fs := c.Flags("rollback list", "")
				detail := fs.Bool("detail", false, "show every entry")
				if err := cli.Parse(fs, args, false); err != nil {
					return err
				}
				return listSessions(c, *detail)
			},
		},
		{
			Path:    "rollback verify",
			Summary: "Check every backup (present, unmodified, revertable) and whether the live state still matches",
			Run:     runRollbackVerify,
		},
		{
			Path:    "rollback export",
			Summary: "Export the backup metadata (sessions, entries, old and new values) as JSON",
			Run:     runRollbackExport,
		},
	}
}

// warnBad reports session files that cannot be used, instead of hiding them.
func warnBad(c *cli.Ctx, bad []journal.BadSession) {
	for _, b := range bad {
		c.UI.Warn("rollback session file %s is damaged and cannot be used: %s", b.File, b.Error)
	}
}

// readSessions loads the sessions of both sources, newest first, and names the
// files that cannot be read: without this, "nothing to roll back" would hide
// changes that are still in place.
func readSessions(c *cli.Ctx) ([]*session, []journal.BadSession, error) {
	st, err := c.Journal()
	if err != nil {
		return nil, nil, err
	}
	js, bad, err := st.AllSessions()
	if errors.Is(err, journal.ErrNotReadable) {
		return nil, nil, fmt.Errorf("%w: %v", cli.ErrNeedAdmin, err)
	}
	if err != nil {
		return nil, nil, err
	}
	bs, badBackups, err := engine.Backups(c)
	if err != nil {
		return nil, nil, err
	}
	bad = append(bad, badBackups...)
	return mergeSessions(js, bs), bad, nil
}

func listSessions(c *cli.Ctx, detail bool) error {
	ss, bad, err := readSessions(c)
	if err != nil {
		return err
	}
	warnBad(c, bad)
	views := sessionViews{}
	for _, s := range ss {
		views = append(views, s.view(detail))
	}
	return c.Emit(views, func() {
		c.UI.Header("Rollback sessions")
		if len(views) == 0 {
			c.UI.Info("no changes have been recorded yet")
			return
		}
		var rows [][]string
		for _, v := range views {
			rows = append(rows, []string{v.ID, v.Created, strconv.Itoa(v.Pending), v.Command})
			for _, e := range v.Entries {
				rows = append(rows, []string{"", fmt.Sprintf("  #%d %s", e.Seq, e.Kind), string(e.State), e.Target})
			}
		}
		c.UI.Table([]string{"SESSION", "CREATED", "TO REVERT", "COMMAND"}, rows)
	})
}

func parseEntries(s string) ([]int, error) {
	var out []int
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 {
			return nil, fmt.Errorf("%w: --entry needs entry numbers such as 2,5 (see 'cs2opt rollback list --detail')", cli.ErrUsage)
		}
		out = append(out, n)
	}
	return out, nil
}

// sessionResult is the result of undoing one entry.
type sessionResult struct {
	Session string `json:"session"`
	Source  string `json:"source"`
	journal.RollbackResult
}

func runRollback(c *cli.Ctx, args []string) error {
	fs := c.Flags("rollback", "")
	last := fs.Bool("last", false, "revert the most recent session that still has changes")
	all := fs.Bool("all", false, "revert every session, newest first")
	entry := fs.String("entry", "", "only these entry numbers of the session, e.g. 2,5")
	if err := cli.Parse(fs, args, true); err != nil {
		return err
	}
	picked, err := parseEntries(*entry)
	if err != nil {
		return err
	}
	modes := 0
	for _, on := range []bool{fs.NArg() > 0, *all, *last} {
		if on {
			modes++
		}
	}
	switch {
	case modes > 1 || fs.NArg() > 1:
		return fmt.Errorf("%w: give one session id, or --last, or --all", cli.ErrUsage)
	case len(picked) > 0 && (*all || modes == 0):
		return fmt.Errorf("%w: --entry needs a session id or --last", cli.ErrUsage)
	case modes == 0:
		return listSessions(c, false)
	}
	sessions, bad, err := readSessions(c)
	if err != nil {
		return err
	}
	warnBad(c, bad)
	var targets []*session
	switch {
	case fs.NArg() > 0:
		for _, s := range sessions {
			if s.id == fs.Arg(0) {
				targets = append(targets, s)
			}
		}
		if len(targets) == 0 {
			return fmt.Errorf("%w: session %q not found", cli.ErrUsage, fs.Arg(0))
		}
	case *all:
		targets = sessions
	default: // --last
		for _, s := range sessions {
			if s.pending() > 0 {
				targets = append(targets, s)
				break
			}
		}
	}
	if len(picked) > 0 && len(targets) > 0 && targets[0].engine != nil {
		return fmt.Errorf("%w: %s is a run of the Windows engine, which is undone as a whole: leave out --entry", cli.ErrUsage, targets[0].id)
	}
	for _, n := range picked {
		if len(targets) == 0 || targets[0].find(n) == nil {
			return fmt.Errorf("%w: no entry #%d in that session", cli.ErrUsage, n)
		}
	}
	selected := func(e *journal.Entry) bool {
		if len(picked) == 0 {
			return true
		}
		for _, n := range picked {
			if n == e.Seq {
				return true
			}
		}
		return false
	}
	plan := cli.Plan{Title: "Rollback"}
	var warn []string
	for _, s := range targets {
		at := slices.Index(sessions, s)
		var apps []string
		for i := len(s.entries()) - 1; i >= 0; i-- {
			e := s.entries()[i]
			if s.engine != nil && e.State == journal.NotReversible && s.pending() > 0 {
				apps = append(apps, strings.TrimPrefix(e.Target, "appx "))
			}
			if !e.NeedsRevert() || !selected(e) {
				continue
			}
			note := fmt.Sprintf("%s #%d (%s)", s.id, e.Seq, e.Kind)
			if newer := newerSession(sessions, at, e); newer != "" && !*all {
				note += "; also changed later by " + newer
				warn = append(warn, fmt.Sprintf("%s was changed again by session %s. Roll that one back first, or its value is overwritten now.", e.Target, newer))
			} else if newer == "" && s.journal != nil && s.journal.LatestFor(e) && s.journal.Inspect(c, e) == journal.DriftChanged {
				note += "; changed since by something else"
				w := e.Target + " was changed after cs2opt set it; rollback replaces that newer value."
				if e.Kind == journal.KindFile {
					w += " The current file is kept next to the backup."
				}
				warn = append(warn, w)
			}
			plan.Changes = append(plan.Changes, cli.Change{
				Target: e.Target, From: string(e.State), To: "restore previous state", Note: note})
		}
		if len(apps) > 0 {
			warn = append(warn, fmt.Sprintf("%s: %d removed app(s) do not come back. Install the ones you want from the Microsoft Store: %s", s.id, len(apps), strings.Join(apps, ", ")))
		}
	}
	plan.Warning = strings.Join(warn, "\n")
	ss, err := c.Gate(plan)
	if err != nil || ss == nil {
		return err
	}
	results := []sessionResult{}
	reverted, permanent, failed := 0, 0, 0
	var stopped error
	for _, s := range targets {
		var rs []journal.RollbackResult
		switch {
		case s.pending() == 0:
			continue
		case c.Err() != nil:
			stopped = fmt.Errorf("stopped before session %s; what is left stays listed", s.id)
		case s.engine != nil:
			if rs, err = engine.Restore(c, s.engine); err != nil {
				// An older session must not be undone over a newer one that is
				// still in place: the newer one would bring its values back later.
				stopped = fmt.Errorf("session %s: %w", s.id, err)
			}
		case len(picked) > 0:
			rs = s.journal.RollbackEntries(c, picked...)
		default:
			rs = s.journal.Rollback(c)
		}
		if stopped != nil {
			break
		}
		for _, r := range rs {
			results = append(results, sessionResult{s.id, s.source(), r})
			switch {
			case r.OK:
				reverted++
				c.UI.OK("reverted %s", r.Target)
			case r.NotReversible:
				permanent++
				c.UI.Warn("not reversible: %s: %s", r.Target, r.Error)
			default:
				failed++
				c.UI.Fail("could not revert %s: %s", r.Target, r.Error)
			}
		}
	}
	if err := c.Emit(results, nil); err != nil {
		return err
	}
	if stopped != nil {
		return stopped
	}
	if failed > 0 {
		return fmt.Errorf("%d change(s) could not be reverted; they remain listed for retry", failed)
	}
	if permanent > 0 {
		c.UI.Info("%d entry(ies) cannot be undone (see above) and will not be listed again", permanent)
	}
	c.UI.OK("rollback complete (%d change(s) reverted); some settings need a reboot or a CS2 restart to take effect", reverted)
	return nil
}

// VerifyReport is the result of `rollback verify`.
type VerifyReport struct {
	Sessions int                  `json:"sessions"`
	Checked  int                  `json:"entriesChecked"`
	Failed   int                  `json:"failed"`
	Entries  []VerifiedEntry      `json:"entries"`
	Damaged  []journal.BadSession `json:"damagedSessions,omitempty"`
}

// VerifiedEntry adds the live state to a backup check.
type VerifiedEntry struct {
	journal.EntryCheck
	Source string        `json:"source,omitempty"`
	Live   journal.Drift `json:"live"`
}

func (r VerifyReport) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, e := range r.Entries {
		rows = append(rows, []string{e.Session, strconv.Itoa(e.Seq), e.Kind, e.Target, strconv.FormatBool(e.OK), string(e.Live), e.Detail})
	}
	return []string{"session", "entry", "kind", "target", "backup_ok", "live", "detail"}, rows
}

// verifyJournal checks the sessions of the journal only: doctor uses it, and
// asking the Windows engine takes some seconds.
func verifyJournal(c *cli.Ctx) (VerifyReport, error) {
	r := VerifyReport{Entries: []VerifiedEntry{}}
	st, err := c.Journal()
	if err != nil {
		return r, err
	}
	sessions, bad, err := st.AllSessions()
	if err != nil {
		return r, err
	}
	r.Sessions, r.Damaged = len(sessions), bad
	for _, s := range sessions {
		for _, ck := range s.Verify() {
			v := VerifiedEntry{EntryCheck: ck, Source: sourceGo, Live: journal.DriftUnknown}
			e := s.Find(ck.Seq)
			if journal.NewerOwner(sessions, s, e) == "" && s.LatestFor(e) {
				v.Live = s.Inspect(c, e)
			}
			r.Checked++
			if !ck.OK {
				r.Failed++
			}
			r.Entries = append(r.Entries, v)
		}
	}
	return r, nil
}

// verifyAll adds the backups of the Windows engine to verifyJournal.
func verifyAll(c *cli.Ctx) (VerifyReport, error) {
	all, _, err := readSessions(c)
	if err != nil {
		return VerifyReport{}, err
	}
	r, err := verifyJournal(c)
	if err != nil {
		return r, err
	}
	bs, bad, err := engine.Backups(c)
	if err != nil {
		return r, err
	}
	r.Sessions += len(bs)
	r.Damaged = append(r.Damaged, bad...)
	states, bad, err := engine.Verify(c, bs)
	if err != nil {
		return r, err
	}
	r.Damaged = append(r.Damaged, bad...)
	for _, s := range states {
		r.Checked++
		if !s.OK {
			r.Failed++
		}
		r.Entries = append(r.Entries, VerifiedEntry{EntryCheck: s.EntryCheck, Source: sourceEngine, Live: s.Live})
	}
	// The live state belongs to the newest session that changed the thing.
	at := map[string]int{}
	for i, s := range all {
		at[s.id] = i
	}
	for k := range r.Entries {
		v := &r.Entries[k]
		if i, ok := at[v.Session]; ok {
			if newer := newerSession(all, i, all[i].find(v.Seq)); newer != "" {
				v.Live = journal.DriftUnknown
				if v.Detail == "" {
					v.Detail = "changed again by " + newer
				}
			}
		}
	}
	slices.SortStableFunc(r.Entries, func(a, b VerifiedEntry) int { return cmp.Compare(at[a.Session], at[b.Session]) })
	return r, nil
}

func runRollbackVerify(c *cli.Ctx, args []string) error {
	if err := cli.Parse(c.Flags("rollback verify", "Read-only. 'live' compares the current system with what cs2opt set. The Windows engine records only the original value, so its entries are 'already-original' or 'not-original'."), args, false); err != nil {
		return err
	}
	r, err := verifyAll(c)
	if err != nil {
		return err
	}
	if err := c.Emit(r, func() {
		c.UI.Header("Rollback backups")
		if r.Checked == 0 {
			c.UI.Info("nothing to verify: no change is waiting for a possible rollback")
		} else {
			var rows [][]string
			for _, e := range r.Entries {
				ok := c.UI.Green("ok")
				if !e.OK {
					ok = c.UI.Red("FAILED")
				}
				rows = append(rows, []string{e.Session, "#" + strconv.Itoa(e.Seq), ok, string(e.Live), e.Target, e.Detail})
			}
			c.UI.Table([]string{"SESSION", "ENTRY", "BACKUP", "LIVE STATE", "TARGET", "DETAIL"}, rows)
		}
	}); err != nil {
		return err
	}
	warnBad(c, r.Damaged)
	if n := r.Failed + len(r.Damaged); n > 0 {
		return fmt.Errorf("%d backup problem(s): those changes cannot be rolled back automatically", n)
	}
	return nil
}

func runRollbackExport(c *cli.Ctx, args []string) error {
	fs := c.Flags("rollback export", "Writes old and new values of every recorded change. File backups themselves stay in the admin-only journal folder.")
	to := fs.String("to", "", "target file (.json)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if !strings.EqualFold(filepath.Ext(*to), ".json") {
		return fmt.Errorf("%w: rollback export --to FILE.json", cli.ErrUsage)
	}
	ss, bad, err := readSessions(c)
	if err != nil {
		return err
	}
	warnBad(c, bad)
	doc := struct {
		Tool     string               `json:"tool"`
		Version  string               `json:"version"`
		Exported time.Time            `json:"exported"`
		Sessions sessionViews         `json:"sessions"`
		Damaged  []journal.BadSession `json:"damagedSessions,omitempty"`
	}{Tool: "cs2opt", Version: core.Version, Exported: time.Now(), Sessions: sessionViews{}, Damaged: bad}
	for _, s := range ss {
		doc.Sessions = append(doc.Sessions, s.view(true))
	}
	if _, err := os.Stat(*to); err == nil && !c.UI.Confirm(*to+" exists. Overwrite it?", c.Opts.Yes) {
		return cli.ErrCancelled
	}
	if err := core.WriteJSONFile(*to, doc); err != nil {
		return err
	}
	c.UI.OK("exported %d session(s) to %s", len(doc.Sessions), *to)
	return c.Emit(map[string]any{"file": *to, "sessions": len(doc.Sessions)}, nil)
}
