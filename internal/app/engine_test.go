package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

const engineKey = `Software\CS2OptEngineTest`

func init() { journal.AllowRegistry("HKCU", engineKey) }

// engineApp has the real engine and rollback commands, but its steps only
// write to the fake registry. The real step commands can reach live Windows
// APIs after the gate, so tests never run them with --apply.
func engineApp(t *testing.T) *cli.App {
	t.Helper()
	a := cli.NewApp()
	set := func(name string, v uint32) func(*cli.Ctx, []string) error {
		return func(c *cli.Ctx, _ []string) error {
			cur, _ := c.Reg.Get("HKCU", engineKey, name)
			p := cli.Plan{Title: name}
			if !cur.Equal(core.Dword(v)) {
				p.Changes = []cli.Change{{Target: name, From: cur.String(), To: "x"}}
			}
			ss, err := c.Gate(p)
			if err != nil || ss == nil {
				return err
			}
			_, err = journal.SetRegistry(c, ss, c.Reg, "HKCU", engineKey, name, core.Dword(v))
			return err
		}
	}
	a.Add(&cli.Command{Path: "t one", Summary: "x", Mutates: true, Run: set("one", 1)},
		&cli.Command{Path: "t two", Summary: "x", Mutates: true, Run: set("two", 2)},
		&cli.Command{Path: "t broken", Summary: "x", Mutates: true, Run: func(*cli.Ctx, []string) error { return errors.New("broken step") }},
		&cli.Command{Path: "windows restorepoint create", Summary: "x", Mutates: true, Run: func(c *cli.Ctx, _ []string) error {
			return c.UI.EmitJSON("restore point")
		}})
	a.Add(rollbackCommands()...)
	a.Add(optimizeCommands(a)...)
	saved := optProfiles
	optProfiles = append(append([]OptProfile(nil), saved...),
		OptProfile{ID: "t", Title: "T", Steps: []Step{{Argv: []string{"t", "one"}}, {Argv: []string{"t", "two"}}}},
		OptProfile{ID: "t-broken", Title: "T", Steps: []Step{{Argv: []string{"t", "one"}}, {Argv: []string{"t", "broken"}}}})
	t.Cleanup(func() { optProfiles = saved })
	return a
}

// fakeBench replaces the benchmark module with fixed measurements.
func fakeBench(t *testing.T, sets map[string]measured, overall string) {
	t.Helper()
	saved := benchmarks
	benchmarks = benchAPI{
		Resolve: func(_ *cli.Ctx, ref string) (measured, error) {
			if m, ok := sets[ref]; ok {
				return m, nil
			}
			return measured{}, errors.New("benchmark not found")
		},
		Compare: func(_, _ measured) verdict { return verdict{Overall: overall, Reasons: []string{"test"}} },
	}
	t.Cleanup(func() { benchmarks = saved })
}

func set3(ref string, at time.Time) measured {
	return measured{Ref: ref, IDs: []string{"a", "b", "c"}, First: at, Last: at, Real: true}
}

func val(c *cli.TestCtx, name string) uint64 {
	v, _ := c.FReg.Get("HKCU", engineKey, name)
	return v.Num
}

func TestOptimizeCycleEndToEnd(t *testing.T) {
	a := engineApp(t)
	dir := t.TempDir()
	past, future := time.Now().Add(-time.Hour), time.Now().Add(time.Hour)
	sets := map[string]measured{"latest": set3("base", past), "base": set3("base", past), "after": set3("after", future)}
	fakeBench(t, sets, "worse")
	reg := core.NewFakeRegistry()
	run := func(argv ...string) (*cli.TestCtx, int) {
		tc := cli.NewTestCtx(dir, "", false)
		tc.Reg, tc.FReg = reg, reg
		tc.Elevated = true
		tc.SetJSON(true)
		o, rest, err := cli.ParseGlobal(argv)
		if err != nil {
			t.Fatal(err)
		}
		o.JSON = true
		tc.Opts = o
		return tc, a.Execute(tc.Ctx, rest)
	}
	decode := func(tc *cli.TestCtx, v any) {
		t.Helper()
		d := json.NewDecoder(tc.Stdout)
		if err := d.Decode(v); err != nil {
			t.Fatalf("%v: %s", err, tc.Stderr)
		}
		if d.More() {
			t.Fatal("more than one JSON document on stdout")
		}
	}

	// Preview: nothing changes, one document.
	tc, code := run("optimize", "--profile", "t")
	var res OptimizeResult
	decode(tc, &res)
	if code != 0 || res.Applied || len(res.Steps) != 2 || len(reg.Data) != 0 || res.Baseline != "base" {
		t.Fatalf("preview: code %d %+v", code, res)
	}
	if tc, _ := run("optimize", "verify"); !strings.Contains(tc.Stderr.String(), "no applied optimisation") {
		t.Error("verify without a cycle: " + tc.Stderr.String())
	}

	// Apply.
	tc, code = run("optimize", "apply", "--profile", "t", "--apply", "--yes")
	decode(tc, &res)
	if code != 0 || !res.Applied || res.Cycle == "" || val(tc, "one") != 1 || val(tc, "two") != 2 {
		t.Fatalf("apply: code %d %+v %s", code, res, tc.Stderr)
	}

	// Verify refuses a measurement taken before the change.
	if tc, code = run("optimize", "verify", "--after", "latest"); code == 0 || !strings.Contains(tc.Stderr.String(), "before the change") {
		t.Errorf("old measurement accepted: %s", tc.Stderr)
	}
	tc, code = run("optimize", "verify", "--after", "after")
	var v struct{ Cycle Cycle }
	decode(tc, &v)
	if code != 0 || v.Cycle.Advice != AdviceRollback || v.Cycle.Overall != "worse" {
		t.Fatalf("verify: %d %+v", code, v)
	}

	// Rollback: preview first, then for real.
	if tc, code = run("optimize", "rollback"); code != 0 || val(tc, "one") != 1 {
		t.Fatalf("rollback preview changed something (%d): %s", code, tc.Stderr)
	}
	tc, code = run("optimize", "rollback", "--apply", "--yes")
	if code != 0 || val(tc, "one") != 0 || val(tc, "two") != 0 {
		t.Fatalf("rollback: %d %s", code, tc.Stderr)
	}
	tc, _ = run("optimize", "status")
	var cs []Cycle
	decode(tc, &cs)
	if len(cs) != 1 || cs[0].State != CycleRolledBack || cs[0].Advice != AdviceRollback {
		t.Errorf("status %+v", cs)
	}
	if _, code = run("optimize", "rollback", "--cycle", cs[0].ID, "--apply", "--yes"); code == 0 {
		t.Error("second rollback of the same cycle accepted")
	}
}

// Changes made before a failing step stay recorded as a reversible cycle.
func TestOptimizePartialFailureIsReversible(t *testing.T) {
	a := engineApp(t)
	fakeBench(t, nil, "")
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.Elevated = true
	tc.Opts = cli.Options{Apply: true, Yes: true}
	if code := a.Execute(tc.Ctx, []string{"optimize", "--profile", "t-broken"}); code != cli.ExitError {
		t.Fatalf("exit %d", code)
	}
	if val(tc, "one") != 1 {
		t.Fatal("first step not applied")
	}
	cs, err := cycles(tc.Ctx)
	if err != nil || len(cs) != 1 || cs[0].State != CycleApplied || cs[0].Baseline != "" {
		t.Fatalf("cycles %+v %v", cs, err)
	}
}

func TestOptimizeNeedsAdminAndConfirmation(t *testing.T) {
	a := engineApp(t)
	fakeBench(t, nil, "")
	tc := cli.NewTestCtx(t.TempDir(), "n\n", true)
	tc.Opts.Apply = true
	if code := a.Execute(tc.Ctx, []string{"optimize", "--profile", "t"}); code != cli.ExitNeedAdmin {
		t.Errorf("not elevated: exit %d", code)
	}
	tc.Elevated = true
	if code := a.Execute(tc.Ctx, []string{"optimize", "--profile", "t"}); code != cli.ExitCancelled || len(tc.FReg.Data) != 0 {
		t.Errorf("declined: exit %d, registry %v", code, tc.FReg.Data)
	}
}

func TestJudge(t *testing.T) {
	m3, m1 := set3("x", time.Now()), measured{IDs: []string{"a"}}
	for _, x := range []struct {
		overall, build, want string
	}{{"better", "", AdviceKeep}, {"worse", "", AdviceRollback}, {"noise", "", AdviceNoEffect}, {"inconclusive", "", AdviceRetest},
		{"", "", AdviceRetest}, {"better", "200", AdviceRetest}, {"better", "100", AdviceKeep}} {
		if got := judge(Cycle{CS2Build: "100"}, m3, m3, verdict{Overall: x.overall}, x.build); got.Advice != x.want {
			t.Errorf("%+v: %s", x, got.Advice)
		}
	}
	if got := judge(Cycle{}, m1, m3, verdict{Overall: "better"}, ""); len(got.Reasons) != 1 {
		t.Errorf("too few runs not mentioned: %v", got.Reasons)
	}
}

func TestBaselineRules(t *testing.T) {
	old, imp := set3("old", time.Now().Add(-30*24*time.Hour)), set3("imp", time.Now())
	imp.Real = false
	fakeBench(t, map[string]measured{"old": old, "imp": imp, "ok": set3("ok", time.Now())}, "")
	for ref, want := range map[string]bool{"old": false, "imp": false, "missing": false, "ok": true} {
		if m, why := findBaseline(nil, ref); (m != nil) != want || (m == nil && why == "") {
			t.Errorf("%s: %v %q", ref, m, why)
		}
	}
}

func TestProfilesAdaptToHardware(t *testing.T) {
	step := func(id string) Step {
		for _, p := range optProfiles {
			if p.ID == id {
				return p.CS2Steps[1]
			}
		}
		t.Fatal(id)
		return Step{}
	}
	laptop := env{HW: &hw.Info{Laptop: true}}
	if p, _ := adapt([]Step{step("low-latency")}, laptop); !strings.HasSuffix(strings.Join(p[0].Argv, " "), "--reflex on") || p[0].note == "" {
		t.Errorf("laptop: %+v", p)
	}
	if p, _ := adapt([]Step{step("low-latency")}, env{}); strings.Join(p[0].Argv, " ") != "pro apply low-latency" {
		t.Errorf("unknown hardware must keep the default: %+v", p)
	}
	// The cap is derived from a measurement, never invented.
	if p, _ := adapt([]Step{step("stable-frametime")}, env{P1: 287, P1Ref: "b"}); !strings.HasSuffix(strings.Join(p[0].Argv, " "), "--fps-cap 285") {
		t.Errorf("cap: %+v", p)
	}
	if p, _ := adapt([]Step{step("stable-frametime")}, env{}); strings.Contains(strings.Join(p[0].Argv, " "), "cap") {
		t.Errorf("cap without a benchmark: %+v", p)
	}
}

func TestEveryProfileIsDocumented(t *testing.T) {
	for _, p := range optProfiles {
		if len(p.Effects) == 0 || len(p.Hardware) == 0 || len(p.Disadvantages) == 0 || p.Evidence == "" || p.Rollback == "" {
			t.Errorf("%s lacks effects, hardware, disadvantages, evidence or rollback", p.ID)
		}
	}
}

func TestCustomProfiles(t *testing.T) {
	a := Build()
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	if code := a.Execute(tc.Ctx, []string{"optimize", "profiles", "--new", "mine", "--from", "max-fps"}); code != 0 {
		t.Fatalf("create: %d %s", code, tc.Stderr)
	}
	p, err := findOptProfile(tc.Ctx, a, "mine")
	if err != nil || !p.Custom || len(p.Steps) != 4 {
		t.Fatalf("%+v %v", p, err)
	}
	for name, run := range map[string]string{
		"hidden-apply": "gpu gamemode --enable --apply", "irreversible": "windows debloat --profile advanced",
		"unknown": "format c:", "read-only": "scan", "nested": "optimize --profile mine",
	} {
		b, _ := json.Marshal(map[string]any{"id": name, "title": "x", "steps": []map[string]string{{"run": run}}})
		f := filepath.Join(customDir(tc.Ctx), name+".json")
		_ = os.WriteFile(f, b, 0o644)
		if _, err := loadCustom(a, f); err == nil {
			t.Errorf("%s accepted: %s", name, run)
		}
	}
}

func TestFixCommand(t *testing.T) {
	a := Build()
	for fix, want := range map[string]string{
		"cs2opt gpu gamemode --enable":                     "gpu gamemode --enable",
		"cs2opt network blocker unblock --all --apply":     "network blocker unblock --all",
		"cs2opt network warp --compare --pop <your POP>":   "",
		"cs2opt network dns test":                          "",
		"Buy a cable":                                      "",
		"cs2opt pro apply balanced --apply --yes":          "pro apply balanced",
		"cs2opt windows tweaks apply --id mouse-accel-off": "windows tweaks apply --id mouse-accel-off",
	} {
		argv, ok := fixCommand(a, advice.Finding{Fix: fix})
		if ok != (want != "") || strings.Join(argv, " ") != want {
			t.Errorf("%q -> %q %v", fix, argv, ok)
		}
	}
}

func TestRelevance(t *testing.T) {
	if relevance(advice.Finding{Module: "gpu"}, "GPU-bound") == "" || relevance(advice.Finding{Module: "network"}, "GPU-bound") != "" ||
		relevance(advice.Finding{ID: "xmp"}, "CPU-bound") == "" || relevance(advice.Finding{Module: "gpu"}, "") != "" {
		t.Error("relevance rules")
	}
}
