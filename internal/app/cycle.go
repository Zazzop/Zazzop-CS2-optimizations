package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/steam"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// A Cycle follows one set of changes through measure, apply, verify and
// keep-or-rollback. Every state change appends a record with the same ID, so
// the history stays append-only; the newest record is the current state.
type Cycle struct {
	ID           string    `json:"id"`
	Profile      string    `json:"profile,omitempty"`
	Selected     []string  `json:"selected,omitempty"`
	State        string    `json:"state"`
	Session      string    `json:"rollbackSession"`
	FirstEntry   int       `json:"firstEntry"`
	LastEntry    int       `json:"lastEntry"`
	AppliedAt    time.Time `json:"appliedAt"`
	CS2Build     string    `json:"cs2Build,omitempty"`
	Baseline     string    `json:"baseline,omitempty"`
	BaselineRuns []string  `json:"baselineRuns,omitempty"`
	After        string    `json:"after,omitempty"`
	AfterRuns    []string  `json:"afterRuns,omitempty"`
	Overall      string    `json:"overall,omitempty"`
	Advice       string    `json:"advice,omitempty"`
	Reasons      []string  `json:"reasons,omitempty"`
}

// Cycle states.
const (
	CycleApplied    = "applied"     // waiting for the after-measurement
	CycleVerified   = "verified"    // judged; see Advice
	CycleRolledBack = "rolled-back" // changes undone
)

// Advice values.
const (
	AdviceKeep     = "keep"
	AdviceRollback = "roll back"
	AdviceNoEffect = "no measurable effect"
	AdviceRetest   = "measure again"
)

const recordCycle = "cycle"

func newCycleID(t time.Time) string {
	b := make([]byte, 2)
	_, _ = rand.Read(b)
	return t.Format("20060102-150405") + "-" + hex.EncodeToString(b)
}

func saveCycle(c *cli.Ctx, cy Cycle) bool {
	return c.Remember(store.KindOptimization, recordCycle, cy) != ""
}

// cycles returns the current state of every cycle, newest first.
func cycles(c *cli.Ctx) ([]Cycle, error) {
	st, err := c.History()
	if err != nil {
		return nil, err
	}
	rs, probs, err := st.List(store.KindOptimization)
	if err != nil {
		return nil, err
	}
	if len(probs) > 0 {
		c.UI.Warn("%d damaged history line(s) ignored (see 'cs2opt data check')", len(probs))
	}
	pos := map[string]int{}
	var out []Cycle
	for i := len(rs) - 1; i >= 0; i-- { // newest record first
		var cy Cycle
		if rs[i].Type != recordCycle || rs[i].Decode(&cy) != nil {
			continue
		}
		if _, seen := pos[cy.ID]; seen {
			continue
		}
		pos[cy.ID] = len(out)
		out = append(out, cy)
	}
	// Order by when the changes were applied, not by when they were judged.
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j].AppliedAt.After(out[j-1].AppliedAt); j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out, nil
}

// pickCycle returns the requested cycle, or the newest one not rolled back.
func pickCycle(c *cli.Ctx, id string) (Cycle, error) {
	cs, err := cycles(c)
	if err != nil {
		return Cycle{}, err
	}
	for _, cy := range cs {
		if cy.ID == id || (id == "" && cy.State != CycleRolledBack) {
			return cy, nil
		}
	}
	if id != "" {
		return Cycle{}, fmt.Errorf("%w: no optimisation cycle %q (see 'cs2opt optimize status')", cli.ErrUsage, id)
	}
	return Cycle{}, errors.New("no applied optimisation to work on: run 'cs2opt optimize --profile competitive --apply' first")
}

// ---------------------------------------------------------------- measurements

// measured is a set of benchmark runs as the engine sees it.
type measured struct {
	Ref         string
	IDs         []string
	First, Last time.Time
	Real        bool // captured live from cs2.exe (not imported)
	Capped      bool
	P1          float64
	Bottleneck  string
	raw         any
}

type verdict struct {
	Overall string // better | worse | noise | inconclusive
	Reasons []string
	Detail  any
}

// benchAPI is the part of the benchmark module the engine needs (a variable
// so tests can use fixed measurements).
type benchAPI struct {
	Resolve func(c *cli.Ctx, ref string) (measured, error)
	Compare func(a, b measured) verdict
}

const baselineMaxAge = 7 * 24 * time.Hour

// findBaseline returns a measurement usable as "before", or why there is none.
func findBaseline(c *cli.Ctx, ref string) (*measured, string) {
	m, err := benchmarks.Resolve(c, ref)
	if err != nil {
		return nil, err.Error()
	}
	if !m.Real {
		return nil, m.Ref + " is not a live cs2.exe capture"
	}
	if age := time.Since(m.Last); age > baselineMaxAge {
		return nil, fmt.Sprintf("%s is %d days old; game, driver or Windows updates may have changed performance since", m.Ref, int(age.Hours()/24))
	}
	return &m, ""
}

// judge turns a comparison into advice. Pure, so the rules are testable.
func judge(cy Cycle, before, after measured, v verdict, build string) Cycle {
	cy.State, cy.After, cy.AfterRuns, cy.Overall = CycleVerified, after.Ref, after.IDs, v.Overall
	cy.Reasons = append([]string(nil), v.Reasons...)
	if cy.CS2Build != "" && build != "" && cy.CS2Build != build {
		cy.Overall = "inconclusive"
		cy.Reasons = append(cy.Reasons, "CS2 was updated between the change and this measurement: the difference cannot be attributed to the change")
	}
	switch cy.Overall {
	case "better":
		cy.Advice = AdviceKeep
	case "worse":
		cy.Advice = AdviceRollback
	case "noise":
		cy.Advice = AdviceNoEffect
	default:
		cy.Overall, cy.Advice = "inconclusive", AdviceRetest
	}
	if len(before.IDs) < 3 || len(after.IDs) < 3 {
		cy.Reasons = append(cy.Reasons, fmt.Sprintf("%d run(s) before and %d after: 3 each give a more reliable answer (benchmark run --runs 3)", len(before.IDs), len(after.IDs)))
	}
	return cy
}

func runVerify(c *cli.Ctx, args []string) error {
	fs := c.Flags("optimize verify", "Compares the baseline of a cycle with a benchmark captured after the change.\nRead-only: it advises, you decide.")
	after := fs.String("after", "latest", "benchmark id, group or label measured after the change")
	before := fs.String("before", "", "override the baseline recorded with the cycle")
	id := fs.String("cycle", "", "cycle id (default: the latest one)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	cy, err := pickCycle(c, *id)
	if err != nil {
		return err
	}
	if cy.State == CycleRolledBack {
		return fmt.Errorf("cycle %s was already rolled back", cy.ID)
	}
	ref := cy.Baseline
	if *before != "" {
		ref = *before
	}
	if ref == "" {
		return errors.New("this cycle has no baseline, so there is nothing to compare with. Give one with --before ID, or roll back, measure, and apply again")
	}
	b, err := benchmarks.Resolve(c, ref)
	if err != nil {
		return fmt.Errorf("baseline: %w", err)
	}
	a, err := benchmarks.Resolve(c, *after)
	if err != nil {
		return fmt.Errorf("after: %w", err)
	}
	switch {
	case !a.Real || !b.Real:
		return errors.New("both measurements must be live cs2.exe captures; imported files cannot judge a change on this PC")
	case !b.Last.Before(cy.AppliedAt):
		return fmt.Errorf("baseline %s was captured after the change (%s); it must come from before", b.Ref, cy.AppliedAt.Format("2006-01-02 15:04"))
	case !a.First.After(cy.AppliedAt):
		return fmt.Errorf("%s was captured before the change (%s). Measure again now: cs2opt benchmark run --runs 3 --label after", a.Ref, cy.AppliedAt.Format("2006-01-02 15:04"))
	}
	v := benchmarks.Compare(b, a)
	cy = judge(cy, b, a, v, cs2Build(c))
	cy.Baseline, cy.BaselineRuns = b.Ref, b.IDs
	saveCycle(c, cy)
	return c.Emit(struct {
		Cycle      Cycle `json:"cycle"`
		Comparison any   `json:"comparison,omitempty"`
	}{cy, v.Detail}, func() { renderVerdict(c, cy) })
}

func renderVerdict(c *cli.Ctx, cy Cycle) {
	u := c.UI
	u.Header("Verification of cycle " + cy.ID)
	adv := strings.ToUpper(cy.Advice)
	switch cy.Advice {
	case AdviceKeep:
		adv = u.Green(adv)
	case AdviceRollback:
		adv = u.Red(adv)
	default:
		adv = u.Yellow(adv)
	}
	u.KV([][2]string{
		{"Changes", orText(cy.Profile, strings.Join(cy.Selected, ", "))},
		{"Before", cy.Baseline}, {"After", cy.After},
		{"Result", cy.Overall}, {"Advice", adv},
	})
	for _, r := range cy.Reasons {
		u.Info("%s", r)
	}
	switch cy.Advice {
	case AdviceRollback:
		u.Info("undo it with: cs2opt optimize rollback --cycle %s --apply", cy.ID)
	case AdviceNoEffect:
		u.Info("keeping the change is safe but does not improve performance on this PC; undo it with: cs2opt optimize rollback --cycle %s --apply", cy.ID)
	case AdviceRetest:
		u.Info("details: cs2opt benchmark compare %s %s", cy.Baseline, cy.After)
	}
}

type cycleList []Cycle

func (l cycleList) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, cy := range l {
		rows = append(rows, []string{cy.ID, cy.AppliedAt.Format(time.RFC3339), orText(cy.Profile, strings.Join(cy.Selected, " ")), cy.State, cy.Baseline, cy.After, cy.Overall, cy.Advice, cy.Session})
	}
	return []string{"cycle", "applied", "changes", "state", "before", "after", "result", "advice", "rollback_session"}, rows
}

func runCycles(c *cli.Ctx, args []string) error {
	fs := c.Flags("optimize status", "")
	limit := fs.Int("limit", 20, "show at most this many cycles")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	cs, err := cycles(c)
	if err != nil {
		return err
	}
	if *limit > 0 && len(cs) > *limit {
		cs = cs[:*limit]
	}
	return c.Emit(append(cycleList{}, cs...), func() {
		c.UI.Header("Optimisation cycles")
		if len(cs) == 0 {
			c.UI.Info("none yet. Start: cs2opt benchmark run --runs 3 --label baseline, then cs2opt optimize --profile competitive --apply")
			return
		}
		var rows [][]string
		for _, cy := range cs {
			rows = append(rows, []string{cy.ID, orText(cy.Profile, strconv.Itoa(len(cy.Selected))+" selected"), cy.State, orText(cy.Baseline, "-"), orText(cy.After, "-"), orText(cy.Advice, "-")})
		}
		c.UI.Table([]string{"CYCLE", "CHANGES", "STATE", "BEFORE", "AFTER", "ADVICE"}, rows)
		if cs[0].State == CycleApplied {
			c.UI.Info("next: measure, then 'cs2opt optimize verify'")
		}
	})
}

func runCycleRollback(c *cli.Ctx, a *cli.App, args []string) error {
	fs := c.Flags("optimize rollback", "Without --apply this only shows what would be reverted.")
	id := fs.String("cycle", "", "cycle id (default: the latest one not rolled back)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	cy, err := pickCycle(c, *id)
	if err != nil {
		return err
	}
	if cy.State == CycleRolledBack {
		return fmt.Errorf("cycle %s was already rolled back", cy.ID)
	}
	var nums []string
	for n := cy.FirstEntry; n <= cy.LastEntry; n++ {
		nums = append(nums, strconv.Itoa(n))
	}
	if err := a.RunPath(c, []string{"rollback", cy.Session, "--entry", strings.Join(nums, ",")}); err != nil || !c.Opts.Apply {
		return err
	}
	cy.State = CycleRolledBack
	saveCycle(c, cy)
	return nil
}

// ---------------------------------------------------------------- environment

// readEnv collects what profiles adapt to; unknown parts stay empty.
func readEnv(c *cli.Ctx) env {
	var e env
	if in, err := hw.Detect(c); err == nil {
		e.HW = in
	}
	if m, err := benchmarks.Resolve(c, "latest"); err == nil && m.Real && !m.Capped {
		e.P1, e.P1Ref = m.P1, m.Ref
	}
	return e
}

func cs2Build(c *cli.Ctx) string {
	in, err := steam.Detect(c.Reg, c.Cfg.SteamPath)
	if in == nil || err != nil {
		return ""
	}
	return in.BuildID
}
