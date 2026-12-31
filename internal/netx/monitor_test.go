package netx

import (
	"context"
	"encoding/json"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/core"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/store"
)

var monitorTargetsFixed = []Target{
	{Label: "gateway", Kind: "gateway", Addr: netip.MustParseAddr("192.168.1.1")},
	{Label: "cloudflare", Kind: "host", Addr: netip.MustParseAddr("1.1.1.1")},
	{Label: "pop:fra", Kind: "pop", POP: "fra", Note: "Frankfurt", Addr: netip.MustParseAddr("155.133.226.68")},
}

// play feeds rounds of RTTs (-1 = lost) to an event finder.
func play(rounds [][]float64) *eventFinder {
	f := newEventFinder(monitorTargetsFixed[:len(rounds[0])], 15)
	series := make([][]Sample, len(rounds[0]))
	for r, row := range rounds {
		for i, v := range row {
			series[i] = append(series[i], Sample{Seq: r, Time: t0.Add(time.Duration(r) * time.Second), OK: v >= 0, RTT: max(v, 0)})
		}
		f.round(r, series)
	}
	return f
}

func quiet(n int) [][]float64 {
	var out [][]float64
	for range n {
		out = append(out, []float64{1, 20, 40})
	}
	return out
}

func TestMonitorEventPlaces(t *testing.T) {
	for name, tt := range map[string]struct {
		bad   []float64
		where string
		n     int
	}{
		"home":          {[]float64{60, 90, 110}, whereHome, 3},
		"line":          {[]float64{1, 90, 110}, whereLine, 2},
		"target":        {[]float64{1, 20, 110}, whereTarget, 1},
		"router only":   {[]float64{60, 20, 40}, whereRouter, 1},
		"loss at line":  {[]float64{1, -1, -1}, whereLine, 2},
		"loss at relay": {[]float64{1, 20, -1}, whereTarget, 1},
	} {
		ev := play(append(quiet(20), tt.bad)).list()
		if len(ev) != tt.n || ev[len(ev)-1].Where != tt.where {
			t.Errorf("%s: %+v", name, ev)
		}
	}
}

func TestMonitorEventsMergeAndCount(t *testing.T) {
	rounds := append(quiet(20), []float64{1, 20, -1}, []float64{1, 20, -1}, []float64{1, 20, -1})
	rounds = append(rounds, quiet(5)...)
	rounds = append(rounds, []float64{1, 20, 80})
	f := play(rounds)
	ev := f.list()
	if len(ev) != 2 || ev[0].Kind != "loss" || ev[0].Probes != 3 || ev[0].End.Sub(ev[0].Time) != 2*time.Second || ev[1].Kind != "spike" {
		t.Fatalf("%+v", ev)
	}
	if deref(ev[1].PeakMs) != 80 || deref(ev[1].NormalMs) != 40 {
		t.Errorf("%+v", ev[1])
	}
	if f.losses[2] != 1 || f.spikes[2] != 1 {
		t.Errorf("counts %v %v", f.losses, f.spikes)
	}
}

func TestMonitorSilentTargetIsNoLoss(t *testing.T) {
	var rounds [][]float64
	for range 30 {
		rounds = append(rounds, []float64{-1, 20, 40})
	}
	if ev := play(rounds).list(); len(ev) != 0 {
		t.Errorf("a router that never answers ping is not a lost connection: %+v", ev)
	}
	// Without a gateway the place of a problem on every target is not known.
	rounds = append(rounds, []float64{-1, 90, 110})
	if ev := play(rounds).list(); len(ev) != 2 || ev[0].Where != whereUnknown {
		t.Errorf("%+v", ev)
	}
}

func TestTimelineKeepsSpikes(t *testing.T) {
	s := timed(1000, func(i int) float64 {
		if i == 500 {
			return 300
		}
		return 20
	})
	tl := timeline(s, 50)
	peak, sent := 0.0, 0
	for _, p := range tl {
		peak, sent = max(peak, deref(p.Max)), sent+p.Sent
	}
	if len(tl) > 50 || peak != 300 || sent != 1000 {
		t.Errorf("%d points, peak %v, sent %d", len(tl), peak, sent)
	}
}

func monitorCtx(t *testing.T, ping func(d netip.Addr, n int) Reply) *cli.TestCtx {
	t.Helper()
	withSys(t, func(e *sysEnv) {
		newClock().install(e)
		e.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, n int) Reply { return ping(d, n) }}
	})
	tc := testCtx(t, false)
	tc.SetJSON(true)
	rememberFra(t, func() (string, error) { return nearestPath(tc.Ctx) }, testRoute)
	return tc
}

func answer(d netip.Addr) Reply {
	if d.IsPrivate() {
		return Reply{OK: true, RTT: time.Millisecond}
	}
	return Reply{OK: true, RTT: 40 * time.Millisecond}
}

func TestMonitorRunIsStableAndSaved(t *testing.T) {
	tc := monitorCtx(t, func(d netip.Addr, _ int) Reply { return answer(d) })
	rounds := 0
	tc.UI.Sink = func(e core.Event) {
		if r, ok := e.Data.(LiveRound); ok {
			rounds++
			if len(r.Targets) != 3 || r.Targets[2].RTT == nil || r.Targets[2].Place != "Frankfurt" {
				t.Errorf("%+v", r)
			}
		}
	}
	if err := runMonitor(tc.Ctx, []string{"--duration", "60s"}); err != nil {
		t.Fatal(err)
	}
	var r MonitorResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "stable" || r.Stopped || len(r.Targets) != 3 || r.Targets[2].Stats.Sent != 60 || r.HistoryID == "" || r.Adapter == nil {
		t.Errorf("%+v", r)
	}
	if rounds != 60 {
		t.Errorf("%d live rounds", rounds)
	}
	st, err := tc.History()
	if err != nil {
		t.Fatal(err)
	}
	recs, _, err := st.List(store.KindNetwork)
	if err != nil || len(recs) != 1 || recs[0].Type != typeMonitor || strings.Contains(string(recs[0].Data), "timeline") {
		t.Errorf("history: %v %v", recs, err)
	}
}

func TestMonitorCancelStillReports(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	tc := monitorCtx(t, func(d netip.Addr, n int) Reply {
		if n > 120 {
			cancel()
		}
		return answer(d)
	})
	tc.Context = ctx
	if err := runMonitor(tc.Ctx, nil); err != nil {
		t.Fatalf("a run ended by the user is not an error: %v", err)
	}
	var r MonitorResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if !r.Stopped || r.Status != "stable" || r.Targets[1].Stats.LossPct != 0 {
		t.Errorf("%+v", r)
	}
	// Ended before the first answer: nothing to report.
	tc = monitorCtx(t, func(d netip.Addr, _ int) Reply { return Reply{} })
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	tc.Context = ctx
	if err := runMonitor(tc.Ctx, nil); !errors.Is(err, cli.ErrCancelled) {
		t.Errorf("err = %v", err)
	}
}

func TestMonitorBlockedPing(t *testing.T) {
	tc := monitorCtx(t, func(d netip.Addr, _ int) Reply {
		if d.IsPrivate() {
			return answer(d)
		}
		return Reply{}
	})
	if err := runMonitor(tc.Ctx, []string{"--duration", "40s"}); err != nil {
		t.Fatal(err)
	}
	var r MonitorResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "unknown" || !strings.Contains(r.PingBlocked, "blocked on this network") || len(r.Events) != 0 {
		t.Errorf("%+v", r)
	}
	if !strings.Contains(tc.Stdout.String(), `"p50Ms": null`) {
		t.Error("a time that was not measured must be null")
	}
}

func TestMonitorUnstable(t *testing.T) {
	tc := monitorCtx(t, func(d netip.Addr, n int) Reply {
		r := answer(d)
		if !d.IsPrivate() && n%30 < 3 {
			r.OK = false
		}
		return r
	})
	if err := runMonitor(tc.Ctx, []string{"--duration", "2m"}); err != nil {
		t.Fatal(err)
	}
	var r MonitorResult
	if err := json.Unmarshal(tc.Stdout.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	if r.Status != "unstable" || len(r.Events) == 0 {
		t.Errorf("%s %s", r.Status, r.Summary)
	}
}

func TestMonitorNoticesAnotherNetwork(t *testing.T) {
	tc := monitorCtx(t, func(d netip.Addr, n int) Reply {
		if n == 60 {
			sys.Route = fakeRoute{r: Route{IfIndex: 13, NextHop: netip.MustParseAddr("10.0.0.1")}}
		}
		return answer(d)
	})
	if err := runMonitor(tc.Ctx, []string{"--duration", "40s", "--targets", "gateway", "--pops", ""}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(tc.Stdout.String(), `"kind": "route"`); n != 1 {
		t.Errorf("%d route events", n)
	}
}

func TestMonitorUsage(t *testing.T) {
	tc := monitorCtx(t, func(d netip.Addr, _ int) Reply { return answer(d) })
	for _, a := range [][]string{{"--interval", "10ms"}, {"--duration", "48h"}, {"--spike", "0"}} {
		if err := runMonitor(tc.Ctx, a); !errors.Is(err, cli.ErrUsage) {
			t.Errorf("%v: %v", a, err)
		}
	}
}

func TestPingBlockedText(t *testing.T) {
	withSys(t, func(e *sysEnv) { e.Resolve = func(context.Context, string) error { return errors.New("down") } })
	none := make([]Stats, 3)
	for i := range none {
		none[i] = ComputeStats([]Sample{{}})
	}
	if s := pingBlocked(t.Context(), monitorTargetsFixed, none); !strings.Contains(s, "offline") {
		t.Errorf("%q", s)
	}
	none[2] = ComputeStats([]Sample{{OK: true, RTT: 5}})
	if s := pingBlocked(t.Context(), monitorTargetsFixed, none); s != "" {
		t.Errorf("one answer proves that ping works: %q", s)
	}
}
