package app

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

type stepResult struct {
	Step   string `json:"step"`
	Why    string `json:"why,omitempty"`
	Class  string `json:"class,omitempty"`
	Note   string `json:"note,omitempty"` // adaptation to this PC
	Status string `json:"status"`         // ok, skipped, failed
	Error  string `json:"error,omitempty"`
	// Output holds the step's own JSON documents (its plan and result).
	Output []any `json:"output,omitempty"`
}

// OptimizeResult is the single JSON document of `optimize`. (v1.0.0 printed
// one document per step, which no JSON parser accepts.)
type OptimizeResult struct {
	Profile  string       `json:"profile,omitempty"`
	Selected []string     `json:"selected,omitempty"`
	Applied  bool         `json:"applied"`
	Steps    []stepResult `json:"steps"`
	Session  string       `json:"rollbackSession,omitempty"`
	Cycle    string       `json:"cycle,omitempty"`
	Baseline string       `json:"baseline,omitempty"`
	Notes    []string     `json:"notes,omitempty"`
}

func optimizeCommands(a *cli.App) []*cli.Command {
	apply := func(path string) func(c *cli.Ctx, args []string) error {
		return func(c *cli.Ctx, args []string) error { return runOptimize(c, a, path, args) }
	}
	const usage = "Runs each step's own preview. With --apply a restore point is created first,\n" +
		"you confirm once, and every change lands in one rollback session.\n" +
		"  cs2opt optimize --profile low-latency                preview a profile\n" +
		"  cs2opt optimize apply --select ID,ID --apply         apply chosen recommendations\n" +
		"CS2's launch options and video settings are only changed with --cs2-settings.\n" +
		"Not included in any profile on purpose (measure individually): power plan, HAGS, GPU undervolt, server blocker, DNS, process priority."
	return []*cli.Command{
		{Path: "optimize", Summary: "Run a whole optimisation profile (competitive, low-latency, max-fps, stable-frametime, custom)",
			Usage: usage, Mutates: true, Run: apply("optimize")},
		{Path: "optimize apply", Summary: "Apply a profile or selected recommendations (--select), then measure with 'optimize verify'",
			Usage: usage, Mutates: true, Run: apply("optimize apply")},
		{Path: "optimize profiles", Summary: "Profiles with effects, hardware, disadvantages, evidence and rollback; --new creates a custom one", Run: runProfiles(a)},
		{Path: "optimize verify", Summary: "Compare before and after, then advise: keep, roll back or measure again", Run: runVerify},
		{Path: "optimize status", Summary: "Measure-apply-verify cycles and their verdicts", Run: runCycles},
		{Path: "optimize rollback", Summary: "Undo the changes of the latest (or a given) optimisation cycle", Mutates: true,
			Run: func(c *cli.Ctx, args []string) error { return runCycleRollback(c, a, args) }},
	}
}

func runOptimize(c *cli.Ctx, a *cli.App, path string, args []string) error {
	fs := c.Flags(path, "")
	profile := fs.String("profile", "", "competitive (default) | low-latency | max-fps | stable-frametime | a custom profile (see: optimize profiles)")
	sel := fs.String("select", "", "comma list of finding ids from 'cs2opt recommend' to apply instead of a profile")
	exp := fs.Bool("allow-experimental", false, "permit selected class D/E findings (possible regression, experimental)")
	baseline := fs.String("baseline", "latest", "benchmark id, group or label measured before the change; 'none' to skip")
	noRP := fs.Bool("no-restore-point", false, "skip creating a Windows restore point")
	cs2Settings := fs.Bool("cs2-settings", false, "also clean CS2's launch options and apply the matching CS2 video profile (off by default)")
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *profile != "" && *sel != "" {
		return fmt.Errorf("%w: use either --profile or --select", cli.ErrUsage)
	}
	res := OptimizeResult{Steps: []stepResult{}}
	var steps []Step
	title := ""
	if *sel != "" {
		var err error
		if steps, res.Selected, err = selectedSteps(c, a, *sel, *exp); err != nil {
			return err
		}
		title = "Selected recommendations"
	} else {
		if *profile == "" {
			*profile = "competitive"
		}
		p, err := findOptProfile(c, a, *profile)
		if err != nil {
			return err
		}
		steps, title, res.Profile = append([]Step(nil), p.Steps...), "Optimisation profile: "+p.Title, p.ID
		if *cs2Settings {
			steps = append(steps, p.CS2Steps...)
		} else if len(p.CS2Steps) > 0 {
			res.Notes = append(res.Notes, cs2SettingsNote(p.ID))
			c.UI.Info("%s", cs2SettingsNote(p.ID))
		}
	}
	plan, skipped := adapt(steps, readEnv(c))
	res.Steps = append(res.Steps, skipped...)

	c.UI.Header(title)
	for i, s := range plan {
		c.UI.Printf("  %d. %-40s %s %s\n", i+1, "cs2opt "+strings.Join(s.Argv, " "), c.UI.Dim("["+s.Class+"]"), s.Why)
		if s.note != "" {
			c.UI.Printf("     %s\n", c.UI.Dim(s.note))
		}
	}
	for _, s := range skipped {
		c.UI.Info("left out %s: %s", s.Step, s.Error)
	}

	var base *measured
	if *baseline != "none" {
		m, why := findBaseline(c, *baseline)
		if m == nil && *baseline != "latest" {
			return fmt.Errorf("baseline %q: %s", *baseline, why)
		}
		if base = m; m != nil {
			res.Baseline = m.Ref
			c.UI.Info("baseline: %s", m.Ref)
		} else {
			res.Notes = append(res.Notes, "no usable baseline: "+why)
			c.UI.Warn("no usable baseline (%s). Without one the effect cannot be verified. Measure first: cs2opt benchmark run --runs 3 --label baseline", why)
		}
	}

	if c.Opts.Apply && len(plan) > 0 {
		if !c.Elevated {
			return cli.ErrNeedAdmin
		}
		if !c.UI.Confirm(fmt.Sprintf("Apply all %d steps? Each change is journaled and reversible with 'cs2opt optimize rollback --apply'.", len(plan)), c.Opts.Yes) {
			return cli.ErrCancelled
		}
		saved := c.Opts.Yes
		c.Opts.Yes = true // confirmed once for the whole profile
		defer func() { c.Opts.Yes = saved }()
		if !*noRP {
			if _, err := c.UI.CollectJSON(func() error { return a.RunPath(c, []string{"windows", "restorepoint", "create"}) }); err != nil {
				res.Notes = append(res.Notes, "restore point not created: "+err.Error())
				c.UI.Warn("restore point not created: %v", err)
				if !c.UI.Confirm("Continue without a restore point? (cs2opt's own rollback journal still records everything)", false) {
					return cli.ErrCancelled
				}
			}
		}
	}

	mark := 0
	if c.Opts.Apply && c.Elevated {
		if ss, err := c.Session(); err == nil {
			mark = ss.Mark() // the restore point is not part of the cycle
		}
	}
	started := time.Now()
	failed := 0
	var stop error
	for _, s := range plan {
		if c.Err() != nil {
			stop = c.Err()
			break
		}
		name := strings.Join(s.Argv, " ")
		out, err := c.UI.CollectJSON(func() error { return a.RunPath(c, s.Argv) })
		r := stepResult{Step: name, Why: s.Why, Class: s.Class, Note: s.note, Status: "ok", Output: out}
		switch {
		case err == nil:
		case errors.Is(err, cli.ErrCancelled):
			stop = err
			r.Status, r.Error = "failed", err.Error()
		case s.Optional:
			r.Status, r.Error = "skipped", err.Error()
			c.UI.Warn("skipped %s: %v", name, err)
		default:
			r.Status, r.Error = "failed", err.Error()
			failed++
			c.UI.Fail("%s: %v", name, err)
		}
		res.Steps = append(res.Steps, r)
		if stop != nil {
			break
		}
	}
	// Recorded even after a failure or Ctrl+C: what was applied must stay
	// visible and reversible as one unit.
	if c.Opts.Apply && c.Elevated {
		if ss, err := c.Session(); err == nil && ss.Mark() > mark {
			res.Applied, res.Session = true, ss.ID
			cy := Cycle{ID: newCycleID(started), Profile: res.Profile, Selected: res.Selected, State: CycleApplied,
				Session: ss.ID, FirstEntry: mark + 1, LastEntry: ss.Mark(), AppliedAt: time.Now(), CS2Build: cs2Build(c)}
			if base != nil {
				cy.Baseline, cy.BaselineRuns = base.Ref, base.IDs
			}
			if saveCycle(c, cy) {
				res.Cycle = cy.ID
			}
		}
	}
	if err := c.Emit(res, nil); err != nil {
		return err
	}
	switch {
	case stop != nil:
		if res.Applied {
			c.UI.Warn("stopped early; the changes made so far can be undone with: cs2opt optimize rollback --apply")
		}
		return stop
	case !c.Opts.Apply:
		c.UI.Info("this was a preview of all steps. Re-run with --apply to make the changes.")
	case !res.Applied:
		c.UI.OK("nothing was changed: this PC already matches")
	default:
		c.UI.Info("done. Restart if a step asked for it, then measure the same way as before: cs2opt benchmark run --runs 3 --label after")
		c.UI.Info("then let cs2opt judge the result: cs2opt optimize verify --after after")
	}
	if failed > 0 {
		return fmt.Errorf("%d step(s) failed", failed)
	}
	return nil
}

// cs2SettingsNote tells the player that their game settings were left alone.
func cs2SettingsNote(profile string) string {
	return "CS2's own settings (launch options, video settings) are not touched. See them with 'cs2opt cs2 launch analyze' and 'cs2opt cs2 video analyze'; include them with: cs2opt optimize --profile " + profile + " --cs2-settings"
}

type plannedStep struct {
	Step
	note string
}

// adapt applies each step's hardware rule.
func adapt(steps []Step, e env) (plan []plannedStep, skipped []stepResult) {
	for _, s := range steps {
		p := plannedStep{Step: s}
		if s.Adapt != nil {
			argv, note, skip := s.Adapt(e)
			if skip != "" {
				skipped = append(skipped, stepResult{Step: strings.Join(s.Argv, " "), Why: s.Why, Class: s.Class, Status: "skipped", Error: skip})
				continue
			}
			p.note = note
			if argv != nil {
				p.Argv = argv
			}
		}
		plan = append(plan, p)
	}
	return plan, skipped
}

// fixCommand turns a finding's Fix into arguments this App can run. ok is
// false when the fix is advice, read-only, or needs a value from the user.
func fixCommand(a *cli.App, f advice.Finding) ([]string, bool) {
	words := strings.Fields(f.Fix)
	if len(words) < 2 || words[0] != "cs2opt" || strings.ContainsAny(f.Fix, "<>") {
		return nil, false
	}
	// --apply and --yes come from the user's own command line, never from a
	// suggestion.
	_, argv, err := cli.ParseGlobal(words[1:])
	if err != nil {
		return nil, false
	}
	cmd, _ := a.Resolve(argv)
	if cmd == nil || !cmd.Mutates {
		return nil, false
	}
	return argv, true
}

// irreversible commands are never run from a selection: the user must call
// them directly, where their own warnings and confirmations apply.
var irreversible = map[string]bool{"windows debloat": true, "windows cleanup": true, "windows devices": true, "windows repair": true, "network reset": true}

func selectedSteps(c *cli.Ctx, a *cli.App, list string, allowExperimental bool) ([]Step, []string, error) {
	want := map[string]bool{}
	for _, id := range strings.Split(list, ",") {
		if id = strings.ToLower(strings.TrimSpace(id)); id != "" {
			want[id] = true
		}
	}
	if len(want) == 0 {
		return nil, nil, fmt.Errorf("%w: --select needs finding ids (see 'cs2opt recommend')", cli.ErrUsage)
	}
	found := runChecks(c, nil, false).Findings
	var steps []Step
	var ids []string
	have := map[string]bool{}
	for _, f := range found {
		id := strings.ToLower(f.ID)
		if !want[id] {
			continue
		}
		delete(want, id)
		if (f.Class == advice.ClassExperimental || f.Class == advice.ClassRegression) && !allowExperimental {
			return nil, nil, fmt.Errorf("%w: %s is class %s (%s); add --allow-experimental to accept that", cli.ErrUsage, f.ID, f.Class, className(f.Class))
		}
		argv, ok := fixCommand(a, f)
		if !ok {
			return nil, nil, fmt.Errorf("%w: %s has no change cs2opt can apply (%s)", cli.ErrUsage, f.ID, orText(f.Fix, "advice only"))
		}
		if cmd, _ := a.Resolve(argv); irreversible[cmd.Path] {
			return nil, nil, fmt.Errorf("%w: %s cannot be undone automatically; run it yourself: %s", cli.ErrUsage, f.ID, f.Fix)
		}
		ids = append(ids, f.ID)
		if key := strings.Join(argv, " "); !have[key] {
			have[key] = true
			steps = append(steps, Step{Argv: argv, Why: f.Title, Class: string(f.Class)})
		}
	}
	if len(want) > 0 {
		var missing []string
		for id := range want {
			missing = append(missing, id)
		}
		return nil, nil, fmt.Errorf("%w: not among the current findings: %s (see 'cs2opt recommend --all')", cli.ErrUsage, strings.Join(missing, ", "))
	}
	return steps, ids, nil
}

func className(c advice.Class) string {
	return map[advice.Class]string{advice.ClassProven: "proven", advice.ClassHardware: "hardware-dependent", advice.ClassNeutral: "negligible",
		advice.ClassRegression: "possible regression", advice.ClassExperimental: "experimental"}[c]
}

func orText(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}
