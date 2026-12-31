package netx

import (
	"encoding/json"
	"math/rand/v2"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/cli"
	"github.com/Zazzop/Zazzop-CS2-optimizations/internal/journal"
)

// wobble is a steady line: base ms with a regular spread of ±spread ms.
func wobble(base, spread float64) func(int) float64 {
	steps := []float64{0, 0.8, -0.6, 0.3, -1, 1, -0.3, 0.6, -0.8, 0}
	return func(i int) float64 { return base + spread*steps[i%len(steps)] }
}

func TestCompareSeries(t *testing.T) {
	lossy := func(n int, f func(int) float64) func(int) float64 {
		return func(i int) float64 {
			if i%10 < n {
				return -1
			}
			return f(i)
		}
	}
	for name, tt := range map[string]struct {
		before, after func(int) float64
		want          string
	}{
		"same":                     {wobble(40, 1), wobble(40.2, 1), verdictSame},
		"microseconds are noise":   {wobble(1, 0.05), wobble(0.9, 0.05), verdictSame},
		"faster":                   {wobble(40, 1), wobble(35, 1), verdictBetter},
		"slower":                   {wobble(40, 1), wobble(45, 1), verdictWorse},
		"noisy line hides 3 ms":    {wobble(40, 15), wobble(43, 15), verdictSame},
		"loss appears":             {wobble(40, 1), lossy(1, wobble(40, 1)), verdictWorse},
		"loss beats lower latency": {wobble(40, 1), lossy(2, wobble(30, 1)), verdictWorse},
		"two lost prove nothing": {wobble(40, 1), func(i int) float64 {
			if i == 3 || i == 20 {
				return -1
			}
			return wobble(40, 1)(i)
		}, verdictSame},
		// Seen on a real line where nothing had changed.
		"one spike is no jitter": {func(i int) float64 {
			if i == 7 {
				return 40
			}
			return wobble(1.4, 0.3)(i)
		}, wobble(1.2, 0.3), verdictSame},
		"jitter appears":  {wobble(40, 0.5), wobble(40, 6), verdictWorse},
		"dead afterwards": {wobble(40, 1), constant(-1), verdictWorse},
		"dead before":     {constant(-1), wobble(40, 1), verdictUnknown},
		// The line was already getting slower while the first half was measured.
		"drift is not blamed": {func(i int) float64 { return wobble(40, 1)(i) + float64(i)/5 }, wobble(46, 1), verdictSame},
	} {
		r := compareSeries("x", "host", timed(effectProbes, tt.before), timed(effectProbes, tt.after))
		if r.Verdict != tt.want {
			t.Errorf("%s: %s (%s), want %s", name, r.Verdict, r.Reason, tt.want)
		}
	}
	if r := compareSeries("dns", "dns", nil, nil); r.Verdict != verdictUnknown || r.DeltaMs != nil {
		t.Errorf("nothing measured: %+v", r)
	}
}

// On a line with random delay and spikes nothing may be claimed when nothing
// changed, and a real change of 8 ms must still be found.
func TestCompareSeriesOnRandomLines(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	line := func(base float64) []Sample {
		return timed(effectProbes, func(int) float64 {
			v := base + rng.ExpFloat64()*2
			if rng.Float64() < 0.05 {
				v += 20 + rng.Float64()*80
			}
			if rng.Float64() < 0.005 {
				return -1
			}
			return v
		})
	}
	const n = 3000
	falseClaims, missed := 0, 0
	why := map[string]int{}
	for range n {
		if r := compareSeries("x", "host", line(40), line(40)); r.Verdict != verdictSame {
			falseClaims++
			why[strings.Fields(r.Reason)[1]]++
		}
		if compareSeries("x", "host", line(40), line(48)).Verdict != verdictWorse {
			missed++
		}
	}
	t.Logf("of %d: %d false claims %v, %d missed", n, falseClaims, why, missed)
	if falseClaims > n/50 || missed > n/50 {
		t.Errorf("of %d: %d false claims, %d missed", n, falseClaims, missed)
	}
}

func TestEffectVerdict(t *testing.T) {
	row := func(v string) EffectRow { return EffectRow{Label: "x", Verdict: v, Reason: "r"} }
	for _, tt := range []struct {
		rows     []EffectRow
		want     string
		rollback bool
	}{
		{[]EffectRow{row(verdictBetter), row(verdictWorse)}, verdictWorse, true},
		{[]EffectRow{row(verdictSame), row(verdictBetter)}, verdictBetter, false},
		{[]EffectRow{row(verdictSame), row(verdictUnknown)}, verdictSame, false},
		{[]EffectRow{row(verdictUnknown)}, verdictUnknown, false},
	} {
		e := &Effect{Targets: tt.rows, Verdict: verdictUnknown}
		e.judge("S1")
		if e.Verdict != tt.want || (e.Rollback == "cs2opt rollback S1 --apply") != tt.rollback || e.Summary == "" {
			t.Errorf("%+v", e)
		}
	}
}

// measuredLine answers with a latency that depends on whether the adapter
// property was changed already.
func measuredLine(t *testing.T, before, after time.Duration) *cli.TestCtx {
	t.Helper()
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := nicTestCtx(t, true)
	tc.SetJSON(true)
	sim := tc.Run.(*simNet)
	sys.ICMP = &fakePinger{fn: func(d netip.Addr, _ PingOpts, _ int) Reply {
		if sim.changes > 0 {
			return Reply{OK: true, From: d, RTT: after}
		}
		return Reply{OK: true, From: d, RTT: before}
	}}
	return tc
}

func TestNICTuneReportsMeasuredEffect(t *testing.T) {
	for _, tt := range []struct {
		before, after time.Duration
		want          string
	}{
		{5 * time.Millisecond, 5 * time.Millisecond, verdictSame},
		{5 * time.Millisecond, 25 * time.Millisecond, verdictWorse},
	} {
		tc := measuredLine(t, tt.before, tt.after)
		if err := runNICTune(tc.Ctx, nil); err != nil {
			t.Fatal(err)
		}
		r := readReport(t, tc)
		if r.Effect == nil || r.Effect.Verdict != tt.want || len(r.Effect.Targets) != 2 || !strings.Contains(r.Message, r.Effect.Summary) {
			t.Fatalf("%+v", r)
		}
		// Worse is a recommendation, not an automatic undo: the user decides.
		if want := tt.want == verdictWorse; strings.Contains(r.Effect.Rollback, r.Session) != want || r.Outcome != outcomeOK {
			t.Errorf("outcome %s, rollback %q", r.Outcome, r.Effect.Rollback)
		}
	}
}

func TestMeasureCanBeSwitchedOff(t *testing.T) {
	for _, args := range [][]string{{"--measure=false"}, {"--no-verify"}} {
		tc := measuredLine(t, time.Millisecond, time.Millisecond)
		p := sys.ICMP.(*fakePinger)
		if err := runNICTune(tc.Ctx, args); err != nil {
			t.Fatal(err)
		}
		if r := readReport(t, tc); r.Effect != nil || p.calls > 20 {
			t.Errorf("%v: %d pings, effect %+v", args, p.calls, r.Effect)
		}
	}
}

func TestDNSSetMeasuresLookups(t *testing.T) {
	n := newSwitch()
	withSys(t, func(e *sysEnv) { n.install(e); newClock().install(e) })
	tc := dnsTestCtx(t, true, "10.0.0.53")
	tc.SetJSON(true)
	sim := tc.Run.(*simNet)
	sys.DNS = fakeDNS{fn: func(netip.Addr, string) (DNSAnswer, error) {
		if sim.changes > 0 {
			return DNSAnswer{RTT: 45 * time.Millisecond}, nil
		}
		return DNSAnswer{RTT: 2 * time.Millisecond}, nil
	}}
	if err := runDNSSet(tc.Ctx, []string{"--provider", "google"}); err != nil {
		t.Fatal(err)
	}
	r := readReport(t, tc)
	if r.Effect == nil || r.Effect.Verdict != verdictWorse {
		t.Fatalf("%+v", r.Effect)
	}
	for _, x := range r.Effect.Targets {
		if want := map[bool]string{true: verdictWorse, false: verdictSame}[x.Kind == "dns"]; x.Verdict != want {
			t.Errorf("%s: %s (%s)", x.Label, x.Verdict, x.Reason)
		}
	}
}

func TestRepairEntryCanBeRolledBack(t *testing.T) {
	b, _ := json.Marshal(NICState{GUID: testGUID, Keyword: "*RSS", Value: "0"})
	a, _ := json.Marshal(NICState{GUID: testGUID, Keyword: "*RSS", Value: "1"})
	if err := (nicHandler{}).Validate(&journal.Entry{Before: b, After: a}); err != nil {
		t.Error(err)
	}
}
