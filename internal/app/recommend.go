package app

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/advice"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
)

// Recommendation is a finding plus what the engine knows about applying it.
type Recommendation struct {
	advice.Finding
	// Applicable means 'optimize apply --select ID' can apply it.
	Applicable bool `json:"applicable"`
	// Relevant is set when the latest benchmark points to this area.
	Relevant string `json:"relevant,omitempty"`
}

// RecommendResult is the result of `recommend`.
type RecommendResult struct {
	Bottleneck string            `json:"bottleneck,omitempty"`
	Benchmark  string            `json:"benchmark,omitempty"`
	Hidden     int               `json:"hiddenByClass"`
	Findings   []Recommendation  `json:"findings"`
	Errors     map[string]string `json:"errors,omitempty"`
}

func (r RecommendResult) CSV() ([]string, [][]string) {
	var rows [][]string
	for _, f := range r.Findings {
		rows = append(rows, []string{f.Module, f.ID, string(f.Severity), string(f.Class), f.Title, f.Current, f.Expected, f.Fix, f.Effect, f.Risk, f.Confidence, f.Reversal})
	}
	return []string{"module", "id", "severity", "class", "title", "current", "expected", "fix", "effect", "risk", "confidence", "reversal"}, rows
}

// relevance says whether a measured bottleneck makes a finding more
// important. It only reorders findings of equal severity and evidence.
func relevance(f advice.Finding, bottleneck string) string {
	has := func(words ...string) bool {
		id := strings.ToLower(f.ID)
		for _, w := range words {
			if strings.Contains(id, w) {
				return true
			}
		}
		return false
	}
	switch bottleneck {
	case "GPU-bound":
		if f.Module == "gpu" || has("video", "pro.") {
			return "the latest benchmark was GPU-bound"
		}
	case "CPU-bound":
		if f.Module == "hardware" || f.Module == "power" || has("startup", "process", "gamemode", "service", "xmp", "ram", "mem") {
			return "the latest benchmark was CPU-bound"
		}
	case "frame-capped":
		if has("bench.latest", "fps", "video", "launch", "refresh") {
			return "the latest benchmark was frame-capped"
		}
	}
	return ""
}

func runRecommend(a *cli.App) func(c *cli.Ctx, args []string) error {
	return func(c *cli.Ctx, args []string) error {
		fs := c.Flags("recommend", "Only findings with a remedy are listed. Class C/D/E items are hidden unless --all.")
		quick := fs.Bool("quick", false, "skip slow checks")
		all := fs.Bool("all", false, "include negligible (C), regression-risk (D) and experimental (E) items")
		if err := cli.Parse(fs, args, false); err != nil {
			return err
		}
		out := recommend(c, a, *quick, *all)
		return c.Emit(out, func() { renderRecommend(c, out) })
	}
}

func recommend(c *cli.Ctx, a *cli.App, quick, all bool) RecommendResult {
	res := runChecks(c, nil, quick)
	out := RecommendResult{Findings: []Recommendation{}, Errors: res.Errors}
	if m, err := benchmarks.Resolve(c, "latest"); err == nil && m.Real {
		out.Bottleneck, out.Benchmark = m.Bottleneck, m.Ref
	}
	for _, f := range res.Findings {
		if f.Severity == advice.OK || f.Severity == advice.Info || f.Fix == "" {
			continue
		}
		if !all && (f.Class == advice.ClassNeutral || f.Class == advice.ClassRegression || f.Class == advice.ClassExperimental) {
			out.Hidden++
			continue
		}
		r := Recommendation{Finding: f, Relevant: relevance(f, out.Bottleneck)}
		if argv, ok := fixCommand(a, f); ok {
			cmd, _ := a.Resolve(argv)
			r.Applicable = !irreversible[cmd.Path]
			if r.Reversal == "" && r.Applicable {
				r.Reversal = "cs2opt rollback --last --apply"
			}
		}
		out.Findings = append(out.Findings, r)
	}
	// RunAll already ranked by severity, then evidence.
	sort.SliceStable(out.Findings, func(i, j int) bool {
		x, y := out.Findings[i], out.Findings[j]
		return x.Severity == y.Severity && x.Class == y.Class && x.Relevant != "" && y.Relevant == ""
	})
	return out
}

func renderRecommend(c *cli.Ctx, r RecommendResult) {
	u := c.UI
	u.Header("Recommendations (most important first)")
	if r.Benchmark != "" {
		u.Printf("  Latest benchmark %s: %s\n", r.Benchmark, r.Bottleneck)
	}
	if len(r.Findings) == 0 {
		u.OK("nothing to recommend — measure with 'cs2opt benchmark run' to look for bottlenecks")
	}
	var ids []string
	for i, f := range r.Findings {
		u.Printf("\n  %s %s %s\n", u.Bold(fmt.Sprintf("%2d.", i+1)), f.Title, u.Dim("["+f.ID+" · class "+string(f.Class)+" · "+f.Module+"]"))
		if f.Current != "" || f.Expected != "" {
			u.Printf("      %s → %s\n", orText(f.Current, "?"), u.Green(orText(f.Expected, "see fix")))
		}
		if f.Detail != "" {
			u.Printf("      %s\n", u.Dim(f.Detail))
		}
		for _, kv := range [][2]string{{"effect", f.Effect}, {"risk", strings.TrimPrefix(f.Risk+": "+f.RiskNote, ": ")}, {"confidence", f.Confidence}, {"relevant", f.Relevant}, {"undo", f.Reversal}} {
			if v := strings.TrimSuffix(kv[1], ": "); v != "" {
				u.Printf("      %s %s\n", u.Dim(kv[0]+":"), v)
			}
		}
		u.Printf("      %s %s\n", u.Cyan("fix:"), f.Fix)
		if f.Applicable && (f.Class == advice.ClassProven || f.Class == advice.ClassHardware) {
			ids = append(ids, f.ID)
		}
	}
	if len(r.Errors) > 0 {
		u.Warn("%d check(s) could not run; details: cs2opt scan", len(r.Errors))
	}
	if r.Hidden > 0 {
		u.Printf("\n  %s\n", u.Dim(fmt.Sprintf("%d item(s) of class C/D/E are hidden; show them with --all.", r.Hidden)))
	}
	if len(ids) > 0 {
		u.Printf("\n  %s\n", u.Dim("Apply several at once: cs2opt optimize apply --select "+strings.Join(ids, ",")))
	}
	u.Printf("  %s\n", u.Dim("Every fix previews first; add --apply to change, and 'cs2opt rollback --last --apply' undoes it."))
}
