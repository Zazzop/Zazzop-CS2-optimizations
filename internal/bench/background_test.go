package bench

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/hw"
)

func TestBackground(t *testing.T) {
	tc := setupRun(t)
	oldEvery, oldBoot := backgroundEvery, sinceBoot
	backgroundEvery = time.Millisecond
	defer func() { backgroundEvery, sinceBoot = oldEvery, oldBoot }()
	sinceBoot = func() time.Duration { return time.Hour }
	if err := runBackground(tc.Ctx, nil); err == nil || !strings.Contains(err.Error(), "close it first") {
		t.Fatalf("CS2 runs: %v", err)
	}
	processLister = func() ([]core.Proc, error) { return nil, nil }
	gpu := ctrGPUEngines + "|pid_%d_luid_0x0_0x1_phys_0_eng_%d_engtype_3D"
	n := 0.0
	hw.OpenCounters = func(paths []string) (hw.Counters, error) { // SYNTHETIC counter values
		v := map[string]float64{fmt.Sprintf(gpu, 1, 0): 3, fmt.Sprintf(gpu, 2, 0): 4, fmt.Sprintf(gpu, 1, 1): 5,
			`\Processor(*)\% DPC Time|0`: 0.5, `\Processor(*)\% DPC Time|1`: 2.5, `\Processor(*)\% DPC Time|_Total`: 9}
		for _, p := range paths {
			if !strings.Contains(p, "(*)") {
				v[p] = 100 + n
			}
		}
		n++
		return &hw.FakeCounters{Samples: []map[string]float64{v}}, nil
	}
	for range 3 {
		if err := runBackground(tc.Ctx, []string{"--label", "before", "--seconds", "10"}); err != nil {
			t.Fatal(err)
		}
	}
	n = 50
	for range 3 {
		if err := runBackground(tc.Ctx, []string{"--label", "after", "--seconds", "10"}); err != nil {
			t.Fatal(err)
		}
	}
	l, err := listBackground(tc.Ctx)
	if err != nil || len(l) != 6 {
		t.Fatalf("%d stored, %v", len(l), err)
	}
	if v := l[0].Values; v["gpuBusyPct"] != 7 || v["dpcWorstCorePct"] != 2.5 || v["runningServices"] != 1 || v["processes"] != 100 {
		t.Errorf("values = %v", v)
	}
	if ss, _ := ListSummaries(tc.Ctx); len(ss) != 0 {
		t.Error("background measurements are no benchmark sessions")
	}
	tc.SetJSON(true)
	tc.Stdout.Reset()
	if err := runBackgroundCompare(tc.Ctx, []string{"before", "after"}); err != nil {
		t.Fatal(err)
	}
	var res BackgroundComparison
	if err := jsonUnmarshal(tc.Stdout.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if r := res.Rows[0]; r.Metric != "processes" || r.Verdict != "more" || math.Abs(r.Delta-50) > 0.1 {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(strings.Join(res.Notes, " "), "single boot") {
		t.Errorf("notes = %v", res.Notes)
	}
}
