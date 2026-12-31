package bench

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

// SYNTHETIC sessions.
func putRuns(t *testing.T, c *cli.Ctx, group, source string, day int, build string, avg ...float64) {
	t.Helper()
	for i, v := range avg {
		at := time.Date(2026, 12, day, 18, i, 0, 0, time.Local)
		s := &Summary{ID: at.Format("20060102-150405") + "-" + group, Label: group, Group: at.Format("20060102") + "-180000-" + group, Run: i + 1, Source: source, Process: "cs2.exe", Started: at,
			Metrics: Metrics{Frames: 24000, DurationS: 60, AvgFPS: v, P1FPS: v / 2, Bottleneck: "CPU-bound"}, Env: &Env{CS2Build: build, App: "2.0.0"}}
		if err := saveSummary(c, s); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHistory(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	tc.SetJSON(true)
	read := func(args ...string) (h History) {
		t.Helper()
		tc.Stdout.Reset()
		if err := runHistory(tc.Ctx, args); err != nil {
			t.Fatal(err)
		}
		if err := jsonUnmarshal(tc.Stdout.Bytes(), &h); err != nil {
			t.Fatal(err)
		}
		return h
	}
	if h := read(); h.Sessions == nil || h.Events == nil || h.Notes == nil {
		t.Errorf("empty lists must be [], not null: %+v", h)
	}
	putRuns(t, tc.Ctx, "before", sourceTimed, 10, "100", 400, 402, 404)
	putRuns(t, tc.Ctx, "after", sourceTimed, 12, "101", 440, 442)
	applied := time.Date(2026, 12, 11, 9, 0, 0, 0, time.Local)
	for _, state := range []string{"applied", "verified"} {
		tc.Remember(store.KindOptimization, "cycle", map[string]any{"id": "c1", "profile": "competitive", "state": state, "advice": map[string]string{"verified": "keep"}[state], "appliedAt": applied, "rollbackSession": "s1"})
	}
	dir := filepath.Join(tc.Paths.State, "journal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	change := fmt.Sprintf(`{"id":"20261213-090000-aaaaaa","command":"cs2 video set","created":%q,"entries":[{"seq":1,"kind":"file","target":"x","state":"applied"}]}`, time.Date(2026, 12, 13, 9, 0, 0, 0, time.Local).Format(time.RFC3339))
	if err := os.WriteFile(filepath.Join(dir, "20261213-090000-aaaaaa.json"), []byte(change), 0o644); err != nil {
		t.Fatal(err)
	}
	h := read()
	if len(h.Sessions) != 5 || h.Sessions[0].Label != "before" || *h.Sessions[4].AvgFPS != 442 || h.Sessions[0].P01FPS != nil || h.Sessions[0].Consistency != nil {
		t.Errorf("sessions = %+v", h.Sessions)
	}
	if len(h.Events) != 3 {
		t.Fatalf("events = %+v", h.Events)
	}
	if e := h.Events[0]; e.Kind != "optimization" || e.State != "verified: keep" || e.Before != h.Sessions[3].ID {
		t.Errorf("cycle = %+v", e)
	}
	if e := h.Events[1]; e.Kind != "update" || e.Title != "CS2 build 100 → 101" || e.Before != h.Sessions[3].ID {
		t.Errorf("update = %+v", e)
	}
	if e := h.Events[2]; e.Kind != "change" || e.Title != "cs2 video set" || e.Before != "" {
		t.Errorf("journal = %+v", e)
	}
	if h := read("--label", "after", "--limit", "1"); len(h.Sessions) != 1 || *h.Sessions[0].AvgFPS != 442 {
		t.Errorf("filtered = %+v", h.Sessions)
	}
	tc.SetJSON(false)
	if err := runHistory(tc.Ctx, nil); err != nil || !strings.Contains(tc.Stdout.String(), "optimisation profile competitive") {
		t.Errorf("%v\n%s", err, tc.Stdout.String())
	}
}

func TestThinKeepsEveryPeak(t *testing.T) {
	ft := make([]float64, 50000)
	for i := range ft {
		ft[i] = 2 + float64(i%7)*0.01
	}
	peaks := map[int]float64{0: 33, 777: 21, 25000: 60, 49999: 18}
	for i, v := range peaks {
		ft[i] = v
	}
	pts, sampled := thin(ft, 2000)
	if !sampled || len(pts) > 2000 {
		t.Fatalf("%d points, sampled %v", len(pts), sampled)
	}
	found := 0
	for i, p := range pts {
		for _, v := range peaks {
			if p[1] == v {
				found++
			}
		}
		if i > 0 && p[0] < pts[i-1][0] {
			t.Fatal("time runs backwards")
		}
	}
	if found != len(peaks) {
		t.Errorf("%d of %d peaks left", found, len(peaks))
	}
	if pts, sampled := thin(ft[:100], 2000); sampled || len(pts) != 100 {
		t.Errorf("a short capture must stay complete: %d", len(pts))
	}
}

func TestHistogram(t *testing.T) {
	var ft []float64
	for i := range 4000 {
		ft = append(ft, 2+float64(i%100)*0.01)
	}
	ft = append(ft, 80)
	slices.Sort(ft)
	bins := histogram(ft)
	total, pct := 0, 0.0
	for i, b := range bins {
		total += b.Frames
		pct += b.Pct
		if i > 0 && bins[i-1].ToMs != nil && *bins[i-1].ToMs != b.FromMs {
			t.Errorf("gap before bar %d", i)
		}
	}
	if total != len(ft) || math.Abs(pct-100) > 0.1 || len(bins) > 45 || bins[len(bins)-1].ToMs != nil || bins[len(bins)-1].Frames > len(ft)/50 {
		t.Errorf("%d frames in %d bars, %.2f%%, last %+v", total, len(bins), pct, bins[len(bins)-1])
	}
	if b := histogram([]float64{5, 5, 5}); len(b) != 1 || b[0].Frames != 3 {
		t.Errorf("all alike: %+v", b)
	}
}

func TestFramesCommand(t *testing.T) {
	tc := setupRun(t)
	tc.Elevated = true
	if err := runBenchmark(tc.Ctx, []string{"--duration", "5", "--delay", "0", "--no-telemetry"}); err != nil {
		t.Fatal(err)
	}
	ss, _ := ListSummaries(tc.Ctx)
	tc.SetJSON(true)
	tc.Stdout.Reset()
	if err := runFrames(tc.Ctx, []string{ss[0].ID}); err != nil {
		t.Fatal(err)
	}
	var fr FrameSeries
	if err := jsonUnmarshal(tc.Stdout.Bytes(), &fr); err != nil {
		t.Fatal(err)
	}
	if fr.Frames != 3000 || !fr.Sampled || len(fr.Series) > 2000 || fr.MedianMs != 2.8 || fr.SpikeMs != 8 || len(fr.Histogram) == 0 {
		t.Errorf("%d frames, %d points, median %v, spike %v", fr.Frames, len(fr.Series), fr.MedianMs, fr.SpikeMs)
	}
	dir, _ := sessionDir(tc.Ctx, ss[0].ID)
	_ = os.Remove(filepath.Join(dir, "presentmon.csv"))
	if err := runFrames(tc.Ctx, []string{ss[0].ID}); err == nil || !strings.Contains(err.Error(), "only its statistics are left") {
		t.Errorf("no frame file: %v", err)
	}
	if err := runImport(tc.Ctx, []string{"--text", "[VProf] FPS: Avg=300, P1=150", "--label", "map"}); err != nil {
		t.Fatal(err)
	}
	if err := runFrames(tc.Ctx, []string{"map"}); err == nil || !strings.Contains(err.Error(), "CS2 printed") {
		t.Errorf("console result: %v", err)
	}
}

func TestResolveAndJudgeForTheCycle(t *testing.T) {
	tc := cli.NewTestCtx(t.TempDir(), "", false)
	if _, err := Resolve(tc.Ctx, "latest"); err == nil {
		t.Error("nothing measured yet")
	}
	if f, err := latestFacts(tc.Ctx); f != nil || err != nil {
		t.Errorf("%+v %v", f, err)
	}
	putRuns(t, tc.Ctx, "before", sourceTimed, 10, "100", 400, 402, 404)
	putRuns(t, tc.Ctx, "after", sourceTimed, 12, "100", 440, 442, 441)
	putRuns(t, tc.Ctx, "file", sourceImport, 14, "", 900)
	a, err := Resolve(tc.Ctx, "before")
	if err != nil || !a.Real || len(a.IDs) != 3 || a.Ref != "before" || !a.First.Before(a.Last) {
		t.Fatalf("%+v %v", a, err)
	}
	b, err := Resolve(tc.Ctx, "latest")
	if err != nil || b.Ref != "20261212-180000-after" || len(b.IDs) != 3 || !b.Real || math.Abs(b.P1-220.5) > 0.1 {
		t.Fatalf("latest must be the newest real capture with its whole group: %+v %v", b, err)
	}
	if f, err := Resolve(tc.Ctx, "file"); err != nil || f.Real {
		t.Errorf("an import is not real: %+v %v", f, err)
	}
	judge := func(a, b RunSet) string { o, _, _ := Judge(a, b); return o }
	if judge(a, b) != "better" || judge(b, a) != "worse" {
		t.Errorf("verdicts %s, %s", judge(a, b), judge(b, a))
	}
	one := b
	one.Runs = one.Runs[:1]
	if judge(a, one) != "inconclusive" {
		t.Error("too few runs")
	}
	putRuns(t, tc.Ctx, "same", sourceTimed, 16, "100", 401, 403, 402)
	putRuns(t, tc.Ctx, "wild", sourceTimed, 17, "100", 300, 402, 540)
	same, _ := Resolve(tc.Ctx, "same")
	wild, _ := Resolve(tc.Ctx, "wild")
	if judge(a, same) != "noise" || judge(a, wild) != "inconclusive" {
		t.Errorf("close runs = %s, wild runs = %s", judge(a, same), judge(a, wild))
	}
	same.Capped = true
	if judge(a, same) != "inconclusive" {
		t.Error("a cap hides the change")
	}
	f, err := latestFacts(tc.Ctx)
	if err != nil || f.ID != "20261217-180000-wild" || f.Runs != 3 || f.Limit != "CPU-bound" || f.CS2Build != "100" {
		t.Errorf("%+v %v", f, err)
	}
}
