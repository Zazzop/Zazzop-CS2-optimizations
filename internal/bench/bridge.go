package bench

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cs2"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/gpu"
)

// This file is what other packages use of the benchmarks: the measure, change,
// verify cycle in internal/app and 'cs2 performance'.

func init() {
	cs2.LatestBenchmarkFunc = latestFacts
	cs2.ShaderCachesFunc = shaderCaches
}

// latestRef stands for the newest capture wherever a run can be named.
const latestRef = "latest"

func isGame(s *Summary) bool { return strings.EqualFold(s.Process, "cs2.exe") }

// Real is a capture of cs2.exe taken on this PC, not an imported file.
func (s *Summary) Real() bool {
	return isGame(s) && (s.Source == sourceTimed || s.Source == sourceManual)
}

// latestRuns is the newest capture taken here, with all runs of its group. Only
// when there is none it is the newest import.
func latestRuns(all []*Summary) []*Summary {
	i := slices.IndexFunc(all, (*Summary).Real)
	if i < 0 {
		if len(all) == 0 {
			return nil
		}
		i = 0
	}
	if all[i].Group == "" {
		return []*Summary{all[i]}
	}
	var out []*Summary
	for _, s := range all {
		if s.Group == all[i].Group {
			out = append(out, s)
		}
	}
	slices.Reverse(out) // oldest first
	return out
}

// RunSet is one side of a comparison.
type RunSet struct {
	Ref         string // the group or run id, never "latest"
	Runs        []*Summary
	IDs         []string
	First, Last time.Time // when the first and the last run started
	Real        bool      // every run was captured from cs2.exe on this PC
	Capped      bool      // at least one run hit a frame cap
	P1          float64   // of the typical run (geometric mean)
	Bottleneck  string    // "mixed" when the runs do not agree
}

// Resolve finds runs by id, group, label or "latest".
func Resolve(c *cli.Ctx, ref string) (RunSet, error) {
	runs, err := resolveRuns(c, ref)
	if err != nil {
		return RunSet{}, err
	}
	r := RunSet{Ref: ref, Runs: runs, Real: true, First: runs[0].Started, Last: runs[0].Started, Bottleneck: runs[0].Metrics.Bottleneck}
	if strings.EqualFold(ref, latestRef) {
		if r.Ref = runs[0].Group; r.Ref == "" {
			r.Ref = runs[0].ID
		}
	}
	for _, s := range runs {
		r.IDs = append(r.IDs, s.ID)
		r.Real = r.Real && s.Real()
		r.Capped = r.Capped || s.Metrics.Capped
		if s.Started.Before(r.First) {
			r.First = s.Started
		}
		if s.Started.After(r.Last) {
			r.Last = s.Started
		}
		if s.Metrics.Bottleneck != r.Bottleneck {
			r.Bottleneck = "mixed"
		}
	}
	r.P1 = geoMean(metricValues(runs, func(m Metrics) float64 { return m.P1FPS }))
	return r, nil
}

// noiseLimitPct: "no difference" may only be said when a change of this size
// would have been seen. With more spread between the runs nothing is known.
const noiseLimitPct = 5

// Judge compares before and after. overall is better, worse, noise (no change
// that the runs could have shown) or inconclusive.
func Judge(before, after RunSet) (overall string, reasons []string, detail Comparison) {
	detail = Compare(before.Ref, before.Runs, after.Ref, after.Runs)
	reasons = append([]string{detail.Summary}, detail.Notes...)
	switch detail.Verdict {
	case verdictBetter, verdictWorse:
		return detail.Verdict, reasons, detail
	case verdictUnclear:
		if before.Capped || after.Capped {
			return "inconclusive", append(reasons, "A frame cap hides what the change did."), detail
		}
		for _, d := range detail.Deltas[:2] {
			if d.MinDetectablePct == nil || *d.MinDetectablePct > noiseLimitPct {
				return "inconclusive", append(reasons, fmt.Sprintf("The runs differ too much to rule out a change of %d%%: take more runs.", noiseLimitPct)), detail
			}
		}
		return "noise", reasons, detail
	}
	return "inconclusive", reasons, detail
}

func latestFacts(c *cli.Ctx) (*cs2.BenchmarkFacts, error) {
	all, err := ListSummaries(c)
	if err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(s *Summary) bool { return !s.Real() })
	runs := latestRuns(all)
	if len(runs) == 0 {
		return nil, nil
	}
	mean := func(get func(Metrics) float64) float64 { return geoMean(metricValues(runs, get)) }
	set, err := Resolve(c, latestRef)
	if err != nil {
		return nil, err
	}
	s := runs[len(runs)-1]
	f := &cs2.BenchmarkFacts{ID: set.Ref, Label: s.Label, Time: s.Started, Runs: len(runs), Limit: set.Bottleneck, CapFPS: s.Metrics.CapFPS,
		AvgFPS: mean(func(m Metrics) float64 { return m.AvgFPS }), P1FPS: set.P1, P01FPS: mean(func(m Metrics) float64 { return m.P01FPS }),
		GPUBoundPct: s.Metrics.GPUBoundPct, CPUBoundPct: s.Metrics.CPUBoundPct}
	if s.Env != nil {
		f.CS2Build = s.Env.CS2Build
	}
	return f, nil
}

func shaderCaches(_ *cli.Ctx, libraries []string) []cs2.ShaderCache {
	var out []cs2.ShaderCache
	for _, d := range gpu.KnownCacheDirs(libraries) {
		s := cs2.ShaderCache{Owner: d.Owner, Path: d.Path}
		if ents, err := os.ReadDir(d.Path); err == nil {
			s.Exists, s.Empty = true, len(ents) == 0
			out = append(out, s) // folders of other card makers do not matter here
		}
	}
	return out
}
