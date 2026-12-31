package engine

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const profileApplyUsage = "Without --apply this shows every change and changes nothing.\n" +
	"  cs2opt windows profile apply --profile safe                          preview\n" +
	"  cs2opt windows profile apply --profile safe --apply                  apply, after a question\n" +
	"  cs2opt windows profile apply --profile performance --remove-apps     also remove built-in apps\n" +
	"  cs2opt windows profile apply --profile safe --steps Network,GPU      only these steps\n" +
	"Everything except removed apps can be undone: cs2opt rollback --last --apply"

// Check is one line of a report of the engine.
type Check struct {
	ID     string `json:"id,omitempty"`
	Check  string `json:"check"`
	Status string `json:"status"` // ok, warn, fail or skip
	Detail string `json:"detail"`
	Level  string `json:"level,omitempty"` // FACEIT: required or recommended
}

// RunItem is one change of a run as the engine reports it.
type RunItem struct {
	Step   string `json:"step"`
	Text   string `json:"text"`
	Status string `json:"status"` // Planned, Done, Failed or Blocked
	Detail string `json:"detail,omitempty"`
}

// ProfileChange is a line of the plan. Irreversible changes are not undone by
// a rollback: removed apps, and data that a feature deletes when it goes.
type ProfileChange struct {
	cli.Change
	Step         string `json:"step"`
	Irreversible bool   `json:"irreversible"`
}

// EngineRun is what the engine did or would do.
type EngineRun struct {
	Version     string    `json:"version"`
	Profile     string    `json:"profile"`
	Items       []RunItem `json:"items"`
	Changed     int       `json:"changed"`
	Failed      int       `json:"failed"`
	Blocked     int       `json:"blocked"`
	Stopped     bool      `json:"stopped"`
	FailedSteps []string  `json:"failedSteps"`
	Backup      string    `json:"backup"`
	Log         string    `json:"log,omitempty"`
	FaceitWorse []Check   `json:"faceitWorse"`
	Refused     []Check   `json:"refused"`    // why this PC cannot apply it right now
	Warnings    []Check   `json:"pcWarnings"` // what to know about this PC before applying
}

// ProfileRun is the result of `windows profile apply`, for preview and apply.
type ProfileRun struct {
	Title        string          `json:"title"`
	Profile      string          `json:"profile"`
	Changes      []ProfileChange `json:"changes"`
	Applied      bool            `json:"applied"`
	Session      string          `json:"rollbackSession,omitempty"`
	Warning      string          `json:"warning"`
	Costs        []string        `json:"costs"`
	Irreversible int             `json:"irreversible"`
	Engine       EngineRun       `json:"engine"`
}

func (r ProfileRun) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, x := range r.Changes {
		rows = append(rows, []string{x.Step, x.Target, x.From, x.To, strconv.FormatBool(x.Irreversible), x.Note})
	}
	return []string{"step", "target", "from", "to", "irreversible", "note"}, rows
}

// runAnswer is the answer of the engine to the call "run".
type runAnswer struct {
	Refused  []Check
	Warnings []Check
	Run      *struct {
		Profile                  string
		Changed, Failed, Blocked int
		Stopped                  bool
		FailedSteps              []string
		Items                    []struct {
			Step, Text, Status, Detail, Target, From, To, Note string
			Permanent                                          bool
		}
		Backup, Log string
		FaceitWorse []Check
	}
}

func runProfileApply(c *cli.Ctx, args []string) error {
	fs := c.Flags("windows profile apply", profileApplyUsage)
	id := fs.String("profile", "", "profile: "+profileIDs())
	steps := fs.String("steps", "", "only these steps of the profile, with commas in between (see: cs2opt windows profile list)")
	ignore := fs.String("ignore", "", "for test machines: go on although these checks refuse the PC (Edition,Windows,Architecture,Disk,Update,Games)")
	given := optionFlags(fs)
	if err := cli.Parse(fs, args, false); err != nil {
		return err
	}
	if *id == "" {
		return fmt.Errorf("%w: --profile is missing, choose one of: %s", cli.ErrUsage, profileIDs())
	}
	p, err := readProfile(*id)
	if err != nil {
		return err
	}
	opts, err := given()
	if err != nil {
		return err
	}
	picked, err := pickSteps(p, *steps, fs.Lookup("remove-apps").Value.String() == "true")
	if err != nil {
		return err
	}
	req := Request{Call: "run", Profile: p.EngineProfile, Steps: picked, Options: opts, Ignore: splitList(*ignore)}
	return applyProfile(c, p, req)
}

func splitList(s string) []string {
	out := []string{}
	for _, x := range strings.Split(s, ",") {
		if x = strings.TrimSpace(x); x != "" {
			out = append(out, x)
		}
	}
	return out
}

// pickSteps returns the steps to run. All of them are named, so the engine
// never falls back to "everything". Apps are removed only when that is asked
// for: it is the one step a rollback cannot undo.
func pickSteps(p Profile, only string, removeApps bool) ([]string, error) {
	out := slices.Clone(p.Steps)
	if wanted := splitList(only); len(wanted) > 0 {
		out = nil
		for _, w := range wanted {
			i := slices.IndexFunc(p.Steps, func(s string) bool { return strings.EqualFold(s, w) })
			if i < 0 {
				return nil, fmt.Errorf("%w: the profile %s has no step %q, it has: %s", cli.ErrUsage, p.ID, w, strings.Join(p.Steps, ", "))
			}
			out = append(out, p.Steps[i])
		}
	}
	if !removeApps {
		if only != "" && slices.Contains(out, appsStep) {
			return nil, fmt.Errorf("%w: the step Apps cannot be undone, so it also needs --remove-apps", cli.ErrUsage)
		}
		out = slices.DeleteFunc(out, func(s string) bool { return s == appsStep })
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("%w: no step is left to run", cli.ErrUsage)
	}
	return out, nil
}

func applyProfile(c *cli.Ctx, p Profile, req Request) error {
	preview, apply := true, false
	req.Preview = &preview
	var a runAnswer
	c.UI.Info("reading this PC: nothing is changed yet")
	if err := Call(c, req, &a); err != nil {
		return err
	}
	if a.Run == nil {
		return errors.New("the Windows engine returned no plan")
	}
	doc := newRun(p, req, a)
	plan := cli.Plan{Title: doc.Title, Warning: doc.Warning, PerUserProfile: true}
	for _, x := range doc.Changes {
		plan.Changes = append(plan.Changes, x.Change)
	}
	if len(plan.Changes) > 0 && !c.Opts.JSON {
		c.UI.Header("What " + p.Title + " costs")
		for _, x := range doc.Costs {
			c.UI.Println("  - " + x)
		}
	}
	// The gate prints the plan as JSON by itself, without the engine's part.
	// This command prints one document with both instead.
	var ss *journal.Session
	if _, err := c.UI.CollectJSON(func() (err error) {
		ss, err = c.Gate(plan)
		return err
	}); err != nil {
		return err
	}
	if ss == nil {
		return c.Emit(doc, nil)
	}
	req.Preview = &apply
	var done runAnswer
	if err := Call(c, req, &done); err != nil {
		return fmt.Errorf("%w. What had been changed until then is in the backup: cs2opt rollback list", err)
	}
	if done.Run == nil {
		return fmt.Errorf("nothing was changed. %s", refusedText(done.Refused))
	}
	res := newRun(p, req, done)
	res.Applied = res.Engine.Changed > 0
	if res.Engine.Backup != "" {
		res.Session = sessionID(filepath.Base(res.Engine.Backup))
	}
	if err := c.Emit(res, nil); err != nil {
		return err
	}
	return outcome(c, res)
}

// outcome turns a finished run into the exit code: a change that failed or a
// FACEIT check that got worse must not look like success.
func outcome(c *cli.Ctx, r ProfileRun) error {
	e := r.Engine
	var bad []string
	if e.Failed > 0 {
		bad = append(bad, fmt.Sprintf("%d change(s) failed", e.Failed))
	}
	if len(e.FailedSteps) > 0 {
		bad = append(bad, "these steps stopped early: "+strings.Join(e.FailedSteps, ", "))
	}
	if len(e.FaceitWorse) > 0 {
		var names []string
		for _, x := range e.FaceitWorse {
			names = append(names, x.Check+" ("+x.Detail+")")
		}
		bad = append(bad, "FACEIT checks are worse than before: "+strings.Join(names, ", ")+". Undo this run with: cs2opt rollback "+r.Session+" --apply")
	}
	if e.Stopped {
		return fmt.Errorf("stopped after %d change(s) because you cancelled. Undo them with: cs2opt rollback --last --apply", e.Changed)
	}
	if len(bad) > 0 {
		return fmt.Errorf("%d change(s) made, but %s", e.Changed, strings.Join(bad, "; "))
	}
	c.UI.OK("%d change(s) made. Restart Windows, then run: cs2opt windows healthcheck", e.Changed)
	return nil
}

func refusedText(cs []Check) string {
	var out []string
	for _, x := range cs {
		out = append(out, x.Check+": "+x.Detail)
	}
	return strings.Join(out, ". ")
}

func newRun(p Profile, req Request, a runAnswer) ProfileRun {
	r := a.Run
	out := ProfileRun{Title: p.Title, Profile: p.ID, Changes: []ProfileChange{}, Costs: p.Costs,
		Engine: EngineRun{Version: engineVersion(), Profile: p.EngineProfile, Items: []RunItem{}, Changed: r.Changed, Failed: r.Failed, Blocked: r.Blocked,
			Stopped: r.Stopped, FailedSteps: orEmpty(r.FailedSteps), Backup: r.Backup, Log: r.Log, FaceitWorse: orEmpty(r.FaceitWorse), Refused: orEmpty(a.Refused), Warnings: orEmpty(a.Warnings)}}
	switch all := slices.DeleteFunc(slices.Clone(p.Steps), func(s string) bool { return s == appsStep }); {
	case !slices.Contains(req.Steps, appsStep):
		if len(req.Steps) != len(all) {
			out.Title += ": " + strings.Join(req.Steps, ", ")
		}
	case len(req.Steps) == len(p.Steps):
		out.Title += " and app removal"
		out.Costs = slices.Concat(p.Costs, p.AppCosts)
	default:
		out.Title += ": " + strings.Join(req.Steps, ", ")
		out.Costs = slices.Concat(p.Costs, p.AppCosts)
	}
	apps := 0
	for _, x := range r.Items {
		out.Engine.Items = append(out.Engine.Items, RunItem{x.Step, appWords(x.Text), x.Status, appWords(x.Detail)})
		if x.Status != "Planned" && x.Status != "Done" {
			continue
		}
		ch := ProfileChange{Change: cli.Change{Target: x.Target, From: x.From, To: x.To, Note: cmp.Or(appWords(x.Note), noteOf(x.Target, x.Text))}, Step: x.Step, Irreversible: x.Permanent}
		if x.Permanent {
			out.Irreversible++
			ch.Note = strings.TrimSuffix("CANNOT BE UNDONE. "+ch.Note, " ")
			if x.Step == appsStep {
				apps++
				ch.Note = "CANNOT BE UNDONE here: only Microsoft Store brings it back"
			}
		}
		out.Changes = append(out.Changes, ch)
	}
	var warn []string
	if apps > 0 {
		warn = append(warn, fmt.Sprintf("%d built-in app(s) are removed for good; rollback does not bring them back. Leave out --remove-apps to keep them.", apps))
	}
	if n := out.Irreversible - apps; n > 0 {
		warn = append(warn, fmt.Sprintf("%d more change(s) delete data for good, see the notes.", n))
	}
	if len(a.Refused) > 0 {
		warn = append(warn, "It cannot be applied right now. "+refusedText(a.Refused))
	}
	for _, x := range a.Warnings {
		warn = append(warn, x.Check+": "+appWords(x.Detail))
	}
	if r.Blocked > 0 {
		warn = append(warn, fmt.Sprintf("%d change(s) are blocked by the FACEIT guard and are not made.", r.Blocked))
	}
	if req.Preview != nil && *req.Preview && len(r.FailedSteps) > 0 {
		warn = append(warn, "These steps could not be read and are missing in the plan: "+strings.Join(r.FailedSteps, ", "))
	}
	out.Warning = strings.Join(warn, "\n")
	return out
}

// noteOf keeps the engine's description when it says more than the target.
func noteOf(target, text string) string {
	text = appWords(text)
	short := target
	for _, p := range []string{"service ", "task ", "app "} {
		short = strings.TrimPrefix(short, p)
	}
	if strings.HasPrefix(text, short) || strings.HasSuffix(text, short) {
		return ""
	}
	return text
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
